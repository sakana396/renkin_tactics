package core_test

import (
	"slices"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

// 新作 5 章「夜明け前の荷道」（#255、DES-NG-06・23・26）の検査。
// 期待値は制作記録 docs/iterations/it10/map-ng-ch05.md の図と表、設計書の式から手で写し・計算した。
// 配置と章の定義の照合は TC-DES-NG-06-29（alchemy_placement_test.go）にある。

// ch05Plan は 5 章の測定の作戦。装置の前の広場 (10, 11) に集まり、守りを置けた番に直し始め、
// 門が開いても向かってくる敵を迎え撃ってから、(9, 7) → 隊長の (9, 2) へ進む（制作記録 3.1 節）。
func ch05Plan() autoPlan {
	return autoPlan{
		Order:    []string{"dain", "tori", "nazira", "nemu", "aoi", "haru"},
		Routes:   [][]tactics.Pos{{{X: 10, Y: 11}, {X: 9, Y: 7}, {X: 9, Y: 2}}},
		Fixtures: []fixtureStep{{ID: "road_gate", Stand: true}},
	}
}

// ch05Features は 5 章の測定の打ち手。4 章の測定の条件に、何ターンもかかる装置を守りながら直す工夫 Guard を足す。
func ch05Features(bomb bool) smartFeatures {
	f := ch04Features(bomb)
	f.Guard = true
	return f
}

// ch05Start は 5 章から始め、without のキャラを除いた名簿で出撃する。
func ch05Start(t *testing.T, cat *defs.Catalog, seed uint64, without string) (*core.Sortie, []string) {
	t.Helper()
	c, err := core.NewCampaignAt(cat, core.Withdraw, "ch05")
	if err != nil {
		t.Fatal(err)
	}
	for k := range c.Roster {
		if c.Roster[k].Character == without {
			c.Roster[k].Alive = false
		}
	}
	s, ids, err := autoCampaignBattle(c, seed, 6)
	if err != nil {
		t.Fatal(err)
	}
	return s, ids
}

// ch05Steps は、from から to までの、閉じた門を通らない道のり（石畳は 1、瓦礫は 2）。道がなければ -1。
func ch05Steps(rows []string, from, to tactics.Pos) int {
	cost := map[byte]int{'.': 1, 'R': 2}
	best := map[tactics.Pos]int{from: 0}
	for queue := []tactics.Pos{from}; len(queue) > 0; queue = queue[1:] {
		cur := queue[0]
		for _, d := range []tactics.Pos{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
			n := tactics.Pos{X: cur.X + d.X, Y: cur.Y + d.Y}
			c := cost[rows[n.Y][n.X]]
			if old, ok := best[n]; c == 0 || ok && old <= best[cur]+c {
				continue
			}
			best[n] = best[cur] + c
			queue = append(queue, n)
		}
	}
	if n, ok := best[to]; ok {
		return n
	}
	return -1
}

func TestAlchemyCh05(t *testing.T) {
	cat := alchemyCatalog(t)
	m, ok := cat.Map("ch05")
	if !ok {
		t.Fatal("5 章のマップがない")
	}
	device := tactics.Pos{X: 8, Y: 9}
	west := func(u tactics.Unit) bool { return u.Side == tactics.Enemy && u.Pos.X <= 2 }
	east := func(u tactics.Unit) bool { return u.Side == tactics.Enemy && u.Group == "hill_east" }
	count := func(b *tactics.Battle, group func(tactics.Unit) bool, ai tactics.AI) (n int) {
		for _, u := range b.Units() {
			if group(u) && u.AI == ai {
				n++
			}
		}
		return n
	}

	t.Run("TC-DES-NG-06-30 敵は 1〜4 章と同じ兵種だけで、HP は同じ値、上乗せは 0〜+2、増援を含めて 39 体まで", func(t *testing.T) {
		if n := len(m.Enemies) + len(m.Reinforcements); len(m.Enemies) != 26 || n != 30 {
			t.Errorf("初めの敵 %d 体、増援を含めて %d 体", len(m.Enemies), n)
		}
		used := map[string]bool{}
		for _, ch := range []string{"ch01", "ch02", "ch03", "ch04"} {
			old, _ := cat.Map(ch)
			for _, e := range old.Enemies {
				used[e.Class+"/"+e.Weapons[0]] = true
			}
		}
		all := slices.Clone(m.Enemies)
		for _, r := range m.Reinforcements {
			all = append(all, r.EnemyPlacement)
		}
		for _, e := range all {
			b := e.Bonus
			for _, v := range []int{b.HP, b.Str, b.Skl, b.Spd, b.Def, b.Mov, b.Lck, b.Mag, b.Res} {
				if v < 0 || v > 2 {
					t.Errorf("%s の上乗せ %+v", e.Name, b)
				}
			}
			if !used[e.Class+"/"+e.Weapons[0]] {
				t.Errorf("%s: 新しい兵種か武器 %s %s", e.Name, e.Class, e.Weapons[0])
			}
		}
		s, _ := ch05Start(t, cat, 1, "")
		wantHP := map[string]int{"公国の若い兵": 10, "公国の剣士": 12, "公国の兵": 12, "公国の射手": 12, "公国の槍兵": 16, "公国の重装砕き": 16, "公国の魔道士": 16, "補給所の隊長": 26}
		for _, u := range s.Battle.Units() {
			if u.Side == tactics.Enemy && u.Stats.HP != wantHP[u.Name] {
				t.Errorf("%s の HP %d（%d のはず）", u.Name, u.Stats.HP, wantHP[u.Name])
			}
		}
	})

	t.Run("TC-DES-NG-06-31 1 ターン目の敵の番に、装置にも出撃の枠にもだれも届かない。道のりは西の本隊が 28、東の隊が 11", func(t *testing.T) {
		s, _ := ch05Start(t, cat, 1, "")
		b := s.Battle
		// 突撃に変わったときも含めて、敵が 1 回の移動で武器を届かせられるマス。
		for i, u := range b.Units() {
			if u.Side != tactics.Enemy {
				continue
			}
			for from := range b.Reachable(i) {
				for k := range u.Weapons {
					for _, p := range b.WeaponRange(i, from, k) {
						if p == device || slices.Contains(m.Slots, defs.Slot{X: p.X, Y: p.Y}) {
							t.Errorf("%s %v が %v に届く", u.Name, u.Pos, p)
						}
					}
				}
			}
		}
		// 西の先頭 (2,6) → 坂道を南へ 14、荷道の下まで 7、荷道を北へ 7。東の隊の先頭 (17,6) → 南へ 5、広場の東端 (11,11) まで 6。
		if d := ch05Steps(m.Rows, tactics.Pos{X: 2, Y: 6}, tactics.Pos{X: 9, Y: 13}); d != 28 {
			t.Errorf("西の先頭から広場の南まで %d", d)
		}
		if d := ch05Steps(m.Rows, tactics.Pos{X: 17, Y: 6}, tactics.Pos{X: 11, Y: 11}); d != 11 {
			t.Errorf("東の隊の先頭から広場の東まで %d", d)
		}
		// 補給所の守りとボスには、門が開くまで道がない。
		if d := ch05Steps(m.Rows, device, tactics.Pos{X: 9, Y: 1}); d != -1 {
			t.Errorf("門が閉じているのに隊長まで %d", d)
		}
	})

	t.Run("TC-DES-NG-06-32 装置の隣の 2 マスをふさげば、射程 2 の敵が全員そろって当てても、主人公は 1 回の敵の番では倒れない", func(t *testing.T) {
		var open []tactics.Pos
		for _, d := range []tactics.Pos{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
			if p := (tactics.Pos{X: device.X + d.X, Y: device.Y + d.Y}); m.Rows[p.Y][p.X] == '.' {
				open = append(open, p)
			}
		}
		if !slices.Equal(open, []tactics.Pos{{X: 9, Y: 9}, {X: 8, Y: 10}}) {
			t.Fatalf("装置に隣り合う通れるマス %v", open)
		}
		// 門が開くまで広場に来られるのは、東西の隊と増援。射程 2 は射手 1・魔道士 1 だけ。
		// アオイ（HP17・守備 2・魔防 3・速さ 6・幸運 4）へのダメージは、射手 4＋1＋6−2＝9、魔道士 4＋5−3＝6。
		// どちらも速さ 5 なので 2 回攻撃せず、必殺率は 技/2−幸運 が 0 以下。合わせて 15 で、17 に届かない。
		damage := map[string]int{"公国の射手": 9, "公国の魔道士": 6}
		total := 0
		outside := []defs.EnemyPlacement{}
		for _, e := range m.Enemies {
			if ch05Steps(m.Rows, tactics.Pos{X: e.X, Y: e.Y}, device) >= 0 {
				outside = append(outside, e)
			}
		}
		if len(outside) != 19 {
			t.Errorf("門の外の敵 %d 体", len(outside))
		}
		for _, r := range m.Reinforcements {
			outside = append(outside, r.EnemyPlacement)
		}
		for _, e := range outside {
			for _, id := range e.Weapons {
				if w, _ := cat.Weapon(id); w.MaxRange > 1 {
					if damage[e.Name] == 0 {
						t.Errorf("射程 2 の敵 %s が増えた", e.Name)
					}
					total += damage[e.Name]
				}
			}
		}
		s, ids := ch05Start(t, cat, 1, "")
		aoi := s.Battle.Units()[slices.Index(ids, "aoi")].Stats
		if want := (tactics.Stats{HP: 17, Str: 2, Skl: 5, Spd: 6, Def: 2, Mov: 5, Lck: 4, Mag: 4, Res: 3}); aoi != want || total != 15 {
			t.Errorf("アオイ %+v、合計のダメージ %d（15 のはず）", aoi, total)
		}
		for _, u := range s.Battle.Units() {
			if u.Side == tactics.Enemy && damage[u.Name] > 0 && (u.Stats.Spd-aoi.Spd >= 4 || u.Stats.Skl/2 > aoi.Lck) {
				t.Errorf("%s が 2 回攻撃か必殺を出せる: %+v", u.Name, u.Stats)
			}
		}
	})

	t.Run("TC-DES-NG-06-33 西の本隊と東の先頭は初めから向かい、装置のマスに立つと東の隊も動き出す。主人公でなくても働く", func(t *testing.T) {
		s, ids := ch05Start(t, cat, 1, "")
		b := s.Battle
		if len(m.Events) != 1 {
			t.Errorf("きっかけは装置の 1 つだけのはず: %d", len(m.Events))
		}
		if count(b, west, tactics.Charge) != 12 || count(b, east, tactics.Hold) != 4 {
			t.Fatalf("初めに向かう西 %d・待つ東 %d", count(b, west, tactics.Charge), count(b, east, tactics.Hold))
		}
		// 自軍がだれも動かずに番を終えても、西の本隊 12 体は坂道を下り始める。
		var from []tactics.Pos
		for _, u := range b.Units() {
			from = append(from, u.Pos)
		}
		if _, err := b.EndPhase(); err != nil {
			t.Fatal(err)
		}
		moved, down := 0, 0
		for i, p := range from {
			if u := b.Units()[i]; u.Side == tactics.Enemy && p.X <= 2 {
				if u.Pos != p {
					moved++
				}
				down += u.Pos.Y - p.Y
			}
		}
		// 移動 5 で、最後尾の 2 体 (1,1)・(2,1) だけは、先に並ぶ兵で行ける先がすべて埋まっていて動けない。
		if moved != 10 || down <= 0 {
			t.Errorf("動いた西の本隊 %d 体、南へ計 %d マス", moved, down)
		}
		move := func(id string, x, y int) {
			t.Helper()
			if _, err := b.Act(tactics.Command{Unit: slices.Index(ids, id), To: tactics.Pos{X: x, Y: y}, Action: tactics.Wait}); err != nil {
				t.Fatal(err)
			}
		}
		// 装置のほかのマスへ動いても、東の隊は待ったまま。
		move("dain", 9, 10)
		if count(b, east, tactics.Hold) != 4 {
			t.Error("装置に立つ前に東の隊が動き出した")
		}
		move("nazira", device.X, device.Y)
		if count(b, east, tactics.Charge) != 4 {
			t.Errorf("装置に立ったあと、東 %d", count(b, east, tactics.Charge))
		}
	})

	t.Run("TC-DES-NG-06-34 直すのは 4 回で、門が開いても増援は出ず、補給所の守りは待ったまま", func(t *testing.T) {
		// 敵が広場へ来ないように、東西の坂道を壁でふさいだ地図で、主人公が 4 ターン続けて直す。
		closed := [3]string{"maps.toml", `"#..######..######..#"`, `"#########..#########"`}
		s, ids := ch05Start(t, ng09Catalog(t, duel("captain", "iron_lance", "."), closed), 1, "")
		b, aoi := s.Battle, slices.Index(ids, "aoi")
		enemies := func() (n int) {
			for _, u := range b.Units() {
				if u.Side == tactics.Enemy {
					n++
				}
			}
			return n
		}
		start := enemies()
		gates := []tactics.Pos{{X: 9, Y: 8}, {X: 10, Y: 8}}
		for turn := 1; turn <= 4; turn++ {
			if b.TerrainAt(gates[0]).Cost != 0 || b.TerrainAt(gates[1]).Cost != 0 {
				t.Fatalf("%d ターン目の前に門が開いている", turn)
			}
			if _, err := b.Act(tactics.Command{Unit: aoi, To: device, Action: tactics.Operate, Target: 0}); err != nil {
				t.Fatal(err)
			}
			if turn < 4 {
				if _, err := b.EndPhase(); err != nil {
					t.Fatal(err)
				}
			}
		}
		if b.TerrainAt(gates[0]).Cost != 1 || b.TerrainAt(gates[1]).Cost != 1 || b.Units()[aoi].Repairing {
			t.Error("4 回直しても門が開かないか、まだ修理中")
		}
		for range 2 {
			if _, err := b.EndPhase(); err != nil {
				t.Fatal(err)
			}
		}
		if n := enemies(); b.Turn != 6 || n != start {
			t.Errorf("%d ターン目に敵 %d 体（初めは %d 体）", b.Turn, n, start)
		}
		for i, e := range m.Enemies {
			if u := b.Units()[len(ids)-start+i]; e.Group == "" && e.AI == defs.AIHold && (u.AI != tactics.Hold || u.Pos != (tactics.Pos{X: e.X, Y: e.Y})) {
				t.Errorf("%s が動いた: %v", u.Name, u.Pos)
			}
		}
	})

	t.Run("TC-DES-NG-06-35 隊長は 4 章の守将と同じ能力・武器で石畳に立ち、出撃できる 6 人の攻撃がすべて通る", func(t *testing.T) {
		boss := func(id string) (defs.EnemyPlacement, byte) {
			mm, _ := cat.Map(id)
			e := mm.Enemies[slices.IndexFunc(mm.Enemies, func(e defs.EnemyPlacement) bool { return e.Boss })]
			return e, mm.Rows[e.Y][e.X]
		}
		// 1 撃のダメージは TC-DES-NG-06-25 で確かめた守将と同じ（アオイ 6・ダイン 9・トーリ 8・ネム 6・ハル 6・ナジラ 3）。
		gate, floor4 := boss("ch04")
		depot, floor5 := boss("ch05")
		if gate.Class != depot.Class || !slices.Equal(gate.Weapons, depot.Weapons) || gate.Bonus != depot.Bonus || floor4 != '.' || floor5 != '.' {
			t.Errorf("守将 %+v %q、隊長 %+v %q", gate, floor4, depot, floor5)
		}
	})

	t.Run("TC-DES-NG-06-36 軽歩兵がいなくても、主人公が装置を直して勝てる", func(t *testing.T) {
		for seed := uint64(1); seed <= 10; seed++ {
			s, ids := ch05Start(t, cat, seed, "nazira")
			if slices.Contains(ids, "nazira") {
				t.Fatal("ナジラが出撃している")
			}
			r := smartPlay(s.Battle, ids, ch05Plan(), ch05Features(true), 40)
			t.Logf("seed %d: %v %d ターン", seed, r.Result, r.Turns)
			if r.Result != tactics.Won {
				continue
			}
			repairs := 0
			for _, h := range s.Battle.History() {
				if h.Action == tactics.Operate && h.Side == tactics.Player {
					repairs++
					if ids[h.Unit] != "aoi" {
						t.Errorf("直したのは %s", ids[h.Unit])
					}
				}
			}
			if repairs != 4 {
				t.Errorf("直した回数 %d", repairs)
			}
			return
		}
		t.Error("seed 1〜10 で 1 度も勝てない")
	})
}
