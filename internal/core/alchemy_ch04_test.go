package core_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

// 新作 4 章「灯の消えた家」（#239、DES-NG-06・25〜29）の検査。
// 期待値は制作記録 docs/iterations/it09/map-ng-ch04.md の座標の表と、設計書の式から手で写し・計算した。

// ch04Plan は 4 章の測定の作戦。門の前 (8, 12) に集まり、封じられた装置を動かしてから広間の守将へ進む（制作記録 4.1 節）。
func ch04Plan() autoPlan {
	return autoPlan{
		Order:    []string{"dain", "tori", "nazira", "nemu", "aoi", "haru"},
		Routes:   [][]tactics.Pos{{{X: 8, Y: 12}, {X: 8, Y: 6}, {X: 8, Y: 3}}},
		Fixtures: []fixtureStep{{ID: "inner_gate"}},
	}
}

// ch04Features は 4 章の測定の打ち手。1〜3 章の測定（TC-DES-NG-23-03・09）の条件に、仕掛けと一撃離脱の工夫を足す。
func ch04Features(bomb bool) smartFeatures {
	f := smartAll
	f.Hold, f.Bait, f.HealItems, f.Bomb = false, true, true, bomb
	f.Fixtures, f.HitAndRun = true, true
	return f
}

// ch04Start は 4 章から始め、prepare があれば準備をしてから、without のキャラを除いた名簿で出撃する。
func ch04Start(t *testing.T, cat *defs.Catalog, seed uint64, without string, prepare ...func(*core.Campaign)) (*core.Campaign, *core.Sortie, []string) {
	t.Helper()
	c, err := core.NewCampaignAt(cat, core.Withdraw, "ch04")
	if err != nil {
		t.Fatal(err)
	}
	for k := range c.Roster {
		if c.Roster[k].Character == without {
			c.Roster[k].Alive = false
		}
	}
	for _, f := range prepare {
		f(c)
	}
	s, ids, err := autoCampaignBattle(c, seed, 6)
	if err != nil {
		t.Fatal(err)
	}
	return c, s, ids
}

// ch04BossRing は、石畳の守将のまわりに出撃する 6 人（アオイ・ダイン・トーリ・ネム・ハル・ナジラ）を置いた盤。
const ch04BossRing = `
[[maps]]
id = "ng09"
name = "守将"
rows = [
  "########",
  "#......#",
  "#......#",
  "#......#",
  "#......#",
  "#......#",
  "########",
]
slots = [{ x = 3, y = 4 }, { x = 3, y = 2 }, { x = 2, y = 3 }, { x = 5, y = 3 }, { x = 3, y = 5 }, { x = 4, y = 3 }]

[[maps.enemies]]
class = "captain"
weapon = "relic_lance"
level = 6
bonus = { hp = 2, str = 2, skl = 1, spd = 1 }
ai = "hold"
boss = true
x = 3
y = 3
`

func TestAlchemyCh04(t *testing.T) {
	cat := alchemyCatalog(t)
	m, ok := cat.Map("ch04")
	if !ok {
		t.Fatal("4 章のマップがない")
	}

	t.Run("TC-DES-NG-06-20 4 章は 18×21 で、地図・仕掛け 4 つ・枠・敵 23 体と増援 2 体が制作記録の表のとおり", func(t *testing.T) {
		// 制作記録 2 章の地図を 1 行ずつ。門 G は閉じ、扉 D は家の扉。
		wantRows := []string{
			"##################",
			"#..#....TT....####",
			"#..D..........####",
			"#..#..........####",
			"#..##........#####",
			"#..#..........####",
			"#..#..........####",
			"#..#..........####",
			"#F.#..........####",
			"##G#####GG########",
			"#................#",
			"#....R......F....#",
			"#................#",
			"#..##........##..#",
			"#..#..........#..#",
			"#................#",
			"#...F........F...#",
			"#................#",
			"#................#",
			"#................#",
			"##################",
		}
		if !slices.Equal(m.Rows, wantRows) {
			t.Fatalf("地図\n%s", strings.Join(m.Rows, "\n"))
		}
		wantSlots := []defs.Slot{{X: 8, Y: 19}, {X: 7, Y: 18}, {X: 9, Y: 18}, {X: 8, Y: 18}, {X: 7, Y: 19}, {X: 9, Y: 19}}
		if !slices.Equal(m.Slots, wantSlots) {
			t.Errorf("枠 %v", m.Slots)
		}
		var fixtures []string
		for _, f := range m.Fixtures {
			fixtures = append(fixtures, fmt.Sprintf("%s %s (%d,%d) %v %d %s", f.ID, f.Kind, f.X, f.Y, f.Opens, f.Turns, f.Item))
		}
		wantFixtures := []string{
			"inner_gate sealed_device (11,10) [{8 9} {9 9}] 0 ",
			"side_gate broken_device (3,11) [{2 9}] 1 ",
			"house_door door (3,2) [{3 2}] 0 ",
			"house_chest chest (4,1) [] 0 tonic_power",
		}
		if !slices.Equal(fixtures, wantFixtures) {
			t.Errorf("仕掛け\n%s\n期待\n%s", strings.Join(fixtures, "\n"), strings.Join(wantFixtures, "\n"))
		}
		// 名前・兵種・動き・座標・武器・能力の上乗せ（制作記録 2.2 節）。
		describe := func(e defs.EnemyPlacement) string {
			return fmt.Sprintf("%s %s %s Lv%d (%d,%d) %s %+v", e.Name, e.Class, e.AI, e.Level, e.X, e.Y, strings.Join(e.Weapons, "・"), e.Bonus)
		}
		plus := defs.Stats{Str: 1, Skl: 1}
		kit := map[string]struct {
			weapon string
			bonus  defs.Stats
		}{
			"公国の若い兵":  {"crude_sword", defs.Stats{}},
			"公国の剣士":   {"iron_sword", plus},
			"公国の重装砕き": {"armor_breaker", defs.Stats{}},
			"公国の魔道士":  {"fire", defs.Stats{}},
			"公国の槍兵":   {"iron_lance", plus},
			"公国の射手":   {"iron_bow", plus},
			"内門の守将":   {"relic_lance", defs.Stats{HP: 2, Str: 2, Skl: 1, Spd: 1}},
		}
		var got []string
		boss := 0
		for _, e := range m.Enemies {
			got = append(got, describe(e))
			if e.Boss {
				boss++
			}
		}
		for _, r := range m.Reinforcements {
			got = append(got, fmt.Sprintf("%d ターン目 %s", r.Turn, describe(r.EnemyPlacement)))
		}
		want := []string{
			"公国の若い兵 rabble charge Lv1 (6,8)", "公国の若い兵 rabble charge Lv1 (7,8)", "公国の若い兵 rabble charge Lv1 (8,8)",
			"公国の若い兵 rabble charge Lv1 (9,8)", "公国の若い兵 rabble charge Lv1 (10,8)",
			"公国の剣士 swordsman charge Lv3 (6,7)", "公国の剣士 swordsman charge Lv3 (10,7)", "公国の剣士 swordsman charge Lv3 (8,6)",
			"公国の重装砕き spearman charge Lv3 (7,7)", "公国の重装砕き spearman charge Lv3 (9,7)",
			"公国の魔道士 mage charge Lv3 (8,7)", "公国の魔道士 mage charge Lv3 (7,6)", "公国の魔道士 mage charge Lv3 (9,6)",
			"公国の魔道士 mage charge Lv3 (8,5)", "公国の魔道士 mage charge Lv3 (8,4)",
			"公国の槍兵 spearman hold Lv3 (6,3)", "公国の射手 bowman hold Lv3 (11,2)",
			"公国の射手 bowman hold Lv3 (1,5)", "公国の槍兵 spearman hold Lv3 (2,6)",
			"内門の守将 captain hold Lv6 (8,3)",
			"公国の槍兵 spearman charge Lv3 (1,13)", "公国の槍兵 spearman charge Lv3 (16,13)", "公国の射手 bowman charge Lv3 (16,15)",
			"7 ターン目 公国の槍兵 spearman charge Lv3 (16,18)", "7 ターン目 公国の槍兵 spearman charge Lv3 (1,18)",
		}
		for i, line := range want {
			turn := ""
			if k := strings.Index(line, "公国"); k > 0 {
				turn, line = line[:k], line[k:]
			}
			w := kit[strings.Fields(line)[0]]
			want[i] = fmt.Sprintf("%s%s %s %+v", turn, line, w.weapon, w.bonus)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) || boss != 1 {
			t.Errorf("敵（ボス %d 体）\n%s\n期待\n%s", boss, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("TC-DES-NG-06-21 敵の HP は 1〜3 章と同じ兵種の値で、能力の上乗せは +2 まで", func(t *testing.T) {
		_, s, _ := ch04Start(t, cat, 1, "")
		wantHP := map[string]int{"公国の若い兵": 10, "公国の剣士": 12, "公国の射手": 12, "公国の槍兵": 16, "公国の重装砕き": 16, "公国の魔道士": 16, "内門の守将": 26}
		for _, u := range s.Battle.Units() {
			if u.Side == tactics.Enemy && u.Stats.HP != wantHP[u.Name] {
				t.Errorf("%s の HP %d（%d のはず）", u.Name, u.Stats.HP, wantHP[u.Name])
			}
		}
		check := func(name string, b defs.Stats) {
			for _, v := range []int{b.HP, b.Str, b.Skl, b.Spd, b.Def, b.Mov, b.Lck, b.Mag, b.Res} {
				if v < 0 || v > 2 {
					t.Errorf("%s の上乗せ %+v", name, b)
				}
			}
		}
		for _, e := range m.Enemies {
			check(e.Name, e.Bonus)
		}
		for _, r := range m.Reinforcements {
			check(r.Name, r.Bonus)
		}
	})

	t.Run("TC-DES-NG-06-22 ナジラは 4 章の準備から加わり、決めた能力と一撃離脱を持って出撃できる", func(t *testing.T) {
		before, err := core.NewCampaignAt(cat, core.Withdraw, "ch03")
		if err != nil {
			t.Fatal(err)
		}
		for _, mem := range before.Roster {
			if mem.Character == "nazira" {
				t.Fatal("3 章の名簿にナジラがいる")
			}
		}
		_, s, ids := ch04Start(t, cat, 1, "")
		k := slices.Index(ids, "nazira")
		if k < 0 {
			t.Fatal("ナジラが出撃していない")
		}
		u := s.Battle.Units()[k]
		// 兵種の軽歩兵（HP16・力3・技7・速さ10・守備2・移動6・幸運5・魔力0・魔防2）に bonus（HP・力・技・速さ・幸運に +1）を足した値。
		want := tactics.Stats{HP: 17, Str: 4, Skl: 8, Spd: 11, Def: 2, Mov: 6, Lck: 6, Mag: 0, Res: 2}
		if u.Stats != want || u.Level != 3 || u.Skill.Effect != tactics.HitAndRun || !u.Aptitude.UnlockAdjacent || u.Aptitude.Repair {
			t.Errorf("ナジラ %+v Lv%d %+v %+v", u.Stats, u.Level, u.Skill, u.Aptitude)
		}
		// 成長率（制作記録 3 章の表）と、装備の鉄の剣・回復薬 1。
		def, _ := cat.Character("nazira")
		if def.Growth != (defs.Growth{HP: 45, Str: 30, Skl: 55, Spd: 60, Def: 10, Lck: 45, Mag: 0, Res: 20}) {
			t.Errorf("成長率 %+v", def.Growth)
		}
		var items []string
		for _, it := range u.Items {
			items = append(items, fmt.Sprintf("%s×%d", it.Item.Name, it.Count))
		}
		if len(u.Weapons) != 1 || u.Weapons[0].Name != "鉄の剣" || !slices.Equal(items, []string{"回復薬×1"}) {
			t.Errorf("装備 %+v %v", u.Weapons, items)
		}
	})

	t.Run("TC-DES-NG-06-23 門の前 (8,10) から閉じた門の向こうの (8,7) へ、大きな爆弾で 12 体を巻き込み 6 体を倒せる", func(t *testing.T) {
		// 初めの位置からは届かないので、枠の 1 番目を門の前へ移したマップで予想を見る。
		_, s, ids := ch04Start(t, ng09Catalog(t, duel("captain", "iron_lance", "."), [3]string{"maps.toml", "slots = [{ x = 8, y = 19 },", "slots = [{ x = 8, y = 10 },"}), 1, "")
		near, aoi := s.Battle, slices.Index(ids, "aoi")
		slot := slices.IndexFunc(near.Units()[aoi].Items, func(it tactics.ItemStack) bool { return it.Item.BlastRadius == 2 })
		center := tactics.Pos{X: 8, Y: 7}
		f, err := near.BlastForecast(tactics.Command{Unit: aoi, To: tactics.Pos{X: 8, Y: 10}, Action: tactics.UseItem, Item: slot, Blast: &center})
		if err != nil {
			t.Fatal(err)
		}
		falls := 0
		for _, tg := range f.Targets {
			if near.Units()[tg.Unit].Side != tactics.Enemy {
				t.Errorf("味方 %d を巻き込む", tg.Unit)
			}
			if tg.Falls {
				falls++
			}
		}
		// 半径 2 の 13 マスのうち、門 (8,9) を除く 12 マスに 1 体ずついる。HP 12 以下は若い兵 3・剣士 3。
		if len(f.Targets) != 12 || falls != 6 {
			t.Errorf("巻き込む %d 体・倒れる %d 体", len(f.Targets), falls)
		}
		if near.TerrainAt(tactics.Pos{X: 8, Y: 9}).Cost != 0 || near.TerrainAt(tactics.Pos{X: 9, Y: 9}).Cost != 0 {
			t.Error("初めから内門が開いている")
		}
	})

	t.Run("TC-DES-NG-06-24 1 ターン目は枠にいるだれも攻撃されず、門が閉じている間は裏の 15 体が動かない", func(t *testing.T) {
		_, s, _ := ch04Start(t, cat, 1, "")
		b := s.Battle
		inside := func() (out []tactics.Pos) {
			for _, u := range b.Units() {
				if u.Side == tactics.Enemy && u.AI == tactics.Charge && u.Alive && u.Pos.Y <= 8 {
					out = append(out, u.Pos)
				}
			}
			return out
		}
		start := inside()
		if len(start) != 15 {
			t.Fatalf("門の裏の隊 %d 体", len(start))
		}
		if _, err := b.EndPhase(); err != nil {
			t.Fatal(err)
		}
		for _, u := range b.Units() {
			if u.Side == tactics.Player && u.HP != u.Stats.HP {
				t.Errorf("%s が 1 ターン目に攻撃された", u.Name)
			}
		}
		for b.Result == tactics.Ongoing && b.Turn < 4 {
			if _, err := b.EndPhase(); err != nil {
				t.Fatal(err)
			}
		}
		if !slices.Equal(inside(), start) {
			t.Error("門が閉じているのに隊が動いた")
		}
	})

	t.Run("TC-DES-NG-06-28 初めは装置 (11,10) に炎が届き、門の正面と (8,11)・(11,11) は届かない。若い兵が倒れると門の正面にも届く", func(t *testing.T) {
		// 敵が次の番に攻撃できるマス（移動できるマスから武器の射程）。
		danger := func(b *tactics.Battle) map[tactics.Pos]bool {
			out := map[tactics.Pos]bool{}
			for i, u := range b.Units() {
				if u.Side != tactics.Enemy || !u.Alive {
					continue
				}
				for from := range b.Reachable(i) {
					for k := range u.Weapons {
						for _, p := range b.WeaponRange(i, from, k) {
							out[p] = true
						}
					}
				}
			}
			return out
		}
		_, s, ids := ch04Start(t, ng09Catalog(t, duel("captain", "iron_lance", "."), [3]string{"maps.toml", "slots = [{ x = 8, y = 19 },", "slots = [{ x = 8, y = 10 },"}), 1, "")
		b := s.Battle
		front := []tactics.Pos{{X: 6, Y: 10}, {X: 7, Y: 10}, {X: 8, Y: 10}, {X: 9, Y: 10}, {X: 10, Y: 10}}
		at := danger(b)
		if !at[tactics.Pos{X: 11, Y: 10}] {
			t.Error("装置 (11,10) に届かない")
		}
		for _, p := range append(front, tactics.Pos{X: 8, Y: 11}, tactics.Pos{X: 11, Y: 11}) {
			if at[p] {
				t.Errorf("初めから %v に届く", p)
			}
		}
		// 大きな爆弾で若い兵を倒すと、空いたマスに魔道士が入れる。
		aoi := slices.Index(ids, "aoi")
		slot := slices.IndexFunc(b.Units()[aoi].Items, func(it tactics.ItemStack) bool { return it.Item.BlastRadius == 2 })
		center := tactics.Pos{X: 8, Y: 7}
		if _, err := b.Act(tactics.Command{Unit: aoi, To: tactics.Pos{X: 8, Y: 10}, Action: tactics.UseItem, Item: slot, Blast: &center}); err != nil {
			t.Fatal(err)
		}
		if after := danger(b); !after[tactics.Pos{X: 8, Y: 10}] {
			t.Error("若い兵が倒れても門の正面 (8,10) に届かない")
		}
	})

	t.Run("TC-DES-NG-06-25 守将に、出撃できる 6 人の武器と魔法がすべて通る", func(t *testing.T) {
		// 石畳の守将（守備 5・魔防 3）のまわりに 6 人を置いた盤。守将の兵種・Lv・bonus・武器は 4 章の定義から写す。
		_, s, _ := ch04Start(t, ng09Catalog(t, ch04BossRing, [3]string{"chapters.toml", `map = "ch04"`, `map = "ng09"`}), 1, "")
		b := s.Battle
		orig := m.Enemies[slices.IndexFunc(m.Enemies, func(e defs.EnemyPlacement) bool { return e.Boss })]
		if orig.Class != "captain" || !slices.Equal(orig.Weapons, []string{"relic_lance"}) || orig.Bonus != (defs.Stats{HP: 2, Str: 2, Skl: 1, Spd: 1}) || []rune(m.Rows[orig.Y])[orig.X] != '.' {
			t.Fatalf("4 章の守将が盤の守将と違う: %+v", orig)
		}
		// 力（魔力）＋ 威力 ＋ 相性 − 守備（魔防）。アオイ 4+5−3、ダイン 7+7−5、トーリ 6+7−5、ネム 5+6−5、ハル 4+5−3、
		// ナジラ 4+5−1−5（剣は槍に不利）。トーリの隣には味方を置かず、連携（+2）を入れない。
		want := map[string]int{"アオイ": 6, "ダイン": 9, "トーリ": 8, "ネム": 6, "ハル": 6, "ナジラ": 3}
		units := b.Units()
		boss := slices.IndexFunc(units, func(u tactics.Unit) bool { return u.Boss })
		for i, u := range units {
			if u.Side != tactics.Player {
				continue
			}
			f, err := b.Forecast(tactics.Command{Unit: i, To: u.Pos, Action: tactics.Attack, Target: boss})
			if err != nil {
				t.Fatalf("%s: %v", u.Name, err)
			}
			if f.Attacker.Damage != want[u.Name] {
				t.Errorf("%s の 1 撃 %d（%d のはず）", u.Name, f.Attacker.Damage, want[u.Name])
			}
		}
	})

	t.Run("TC-DES-NG-06-26 ナジラなしでも、大きな爆弾を調合して持ち込めば、主人公が内門の装置を動かして勝てる", func(t *testing.T) {
		// 勝ちやすい条件にする: 主人公の手持ちの回復薬と小さな爆弾を在庫に戻し、大きな爆弾を 2 個調合して計 3 個持たせる。
		withBombs := func(c *core.Campaign) {
			c.Materials["ore"], c.Materials["catalyst"] = 4, 4
			lord := slices.IndexFunc(c.Roster, func(mem core.Member) bool { return mem.Character == "aoi" })
			for _, id := range []string{"potion", "bomb_small"} {
				if err := c.StoreItem(lord, id); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				if err := c.Craft("bomb_large"); err != nil {
					t.Fatal(err)
				}
				if err := c.TakeItem(lord, "bomb_large"); err != nil {
					t.Fatal(err)
				}
			}
		}
		won := false
		for seed := uint64(1); seed <= 8 && !won; seed++ {
			_, s, ids := ch04Start(t, cat, seed, "nazira", withBombs)
			if slices.Contains(ids, "nazira") {
				t.Fatal("ナジラが出撃している")
			}
			r := smartPlay(s.Battle, ids, ch04Plan(), ch04Features(true), 40)
			t.Logf("seed %d: %v %d ターン", seed, r.Result, r.Turns)
			if r.Result != tactics.Won {
				continue
			}
			won = true
			by := ""
			for _, h := range s.Battle.History() {
				if h.Action == tactics.Operate && h.FixtureName == "古代の装置" {
					by = ids[h.Unit]
				}
			}
			if by != "aoi" {
				t.Errorf("内門の装置を動かしたのは %q", by)
			}
		}
		if !won {
			t.Error("seed 1〜8 で 1 度も勝てない")
		}
	})

	t.Run("TC-DES-NG-29-04 新作の仲間 6 人が、それぞれ別の固有スキルを 1 つずつ持つ", func(t *testing.T) {
		_, s, ids := ch04Start(t, cat, 1, "")
		// DES-NG10 1 章の割り当て。
		want := map[string]tactics.SkillEffect{"aoi": tactics.LongThrow, "dain": tactics.Pavise, "tori": tactics.Teamwork, "nemu": tactics.Snipe, "haru": tactics.ReachOut, "nazira": tactics.HitAndRun}
		seen := 0
		for i, u := range s.Battle.Units() {
			if u.Side != tactics.Player {
				continue
			}
			seen++
			if u.Skill.Name == "" || u.Skill.Effect != want[ids[i]] {
				t.Errorf("%s: %+v", ids[i], u.Skill)
			}
			if zoc := slices.ContainsFunc(u.ClassSkills, func(sk tactics.Skill) bool { return sk.Effect == tactics.ZOC }); zoc != (ids[i] == "dain") {
				t.Errorf("%s の兵種スキル %+v", ids[i], u.ClassSkills)
			}
		}
		if seen != len(want) {
			t.Errorf("出撃 %d 人", seen)
		}
	})
}
