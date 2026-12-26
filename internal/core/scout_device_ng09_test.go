package core_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sakana396/renkin_tactics/data"
	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defload"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

// ng09Catalog は、新作の定義に試験用のマップ ng09 を足し、1 章のマップを差し替えた目録。
// edits はファイル名と、置き換える前後の文の組。
func ng09Catalog(t *testing.T, mapText string, edits ...[3]string) *defs.Catalog {
	t.Helper()
	m := fstest.MapFS{}
	err := fs.WalkDir(data.Alchemy(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(data.Alchemy(), p)
		m[p] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	m["maps.toml"].Data = append(m["maps.toml"].Data, []byte("\n"+mapText)...)
	for _, e := range append([][3]string{{"chapters.toml", `map = "ch01"`, `map = "ng09"`}}, edits...) {
		s := string(m[e[0]].Data)
		if !strings.Contains(s, e[1]) {
			t.Fatalf("%s に %q がありません", e[0], e[1])
		}
		m[e[0]].Data = []byte(strings.Replace(s, e[1], e[2], 1))
	}
	cat, err := defload.Load(m)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

// 軽歩兵の試験用のキャラ（bonus 0、鉄の剣）を名簿に足す。
var ng09Scout = [][3]string{
	{"characters.toml", "[[characters]]\nid = \"aoi\"", "[[characters]]\nid = \"ngscout\"\nname = \"軽\"\nclass = \"scout\"\nweapon = \"iron_sword\"\n\n[[characters]]\nid = \"aoi\""},
	{"game.toml", `party = ["aoi", "dain", "tori", "nemu"]`, `party = ["aoi", "ngscout"]`},
}

// 軽歩兵の戦闘と移動の盤。壁で区切った通り道に、枠と地形を 1 つずつ置く。
const ng09LaneMap = `
[[maps]]
id = "ng09"
name = "軽歩兵の試験"
rows = [
  "##############",
  "#............#",
  "##############",
  "#.FFF........#",
  "##############",
  "#.RRR........#",
  "##############",
  "#...#........#",
  "##############",
  "#...G........#",
  "##############",
  "#............#",
  "####.#########",
  "#....F.......#",
  "##############",
]
slots = [{ x = 12, y = 1 }, { x = 1, y = 1 }, { x = 1, y = 3 }, { x = 1, y = 5 }, { x = 1, y = 7 }, { x = 1, y = 9 }, { x = 1, y = 11 }, { x = 1, y = 13 }, { x = 5, y = 13 }]

[[maps.enemies]]
class = "captain"
weapons = ["iron_lance"]
ai = "hold"
boss = true
x = 12
y = 9

[[maps.enemies]]
class = "heavy"
weapons = ["iron_lance"]
ai = "hold"
x = 4
y = 12
`

// duel は、軽歩兵を (1, 1) か森 (2, 3) に置き、隣の敵と向き合う 2 列の盤。
func duel(enemyClass, weapon, scoutCell string) string {
	return `
[[maps]]
id = "ng09"
name = "打ち合い"
rows = [
  "#########",
  "#` + scoutCell + `....#.#",
  "#########",
]
slots = [{ x = 7, y = 1 }, { x = 1, y = 1 }]

[[maps.enemies]]
class = "` + enemyClass + `"
weapons = ["` + weapon + `"]
ai = "hold"
boss = true
bonus = { hp = 500 }
x = 2
y = 1
`
}

func ng09Start(t *testing.T, cat *defs.Catalog, members, slots []int, seed uint64) (*core.Campaign, *core.Sortie) {
	t.Helper()
	c, err := core.NewCampaign(cat, core.Withdraw)
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := c.StartBattleAt(members, slots, seed)
	if err != nil {
		t.Fatal(err)
	}
	return c, s
}

func TestScoutNG09(t *testing.T) {
	duelBattle := func(t *testing.T, class, weapon, cell string, seed uint64) *tactics.Battle {
		t.Helper()
		_, s := ng09Start(t, ng09Catalog(t, duel(class, weapon, cell), ng09Scout...), []int{0, 1}, []int{0, 1}, seed)
		return s.Battle
	}
	attack := tactics.Command{Unit: 1, To: tactics.Pos{X: 1, Y: 1}, Action: tactics.Attack, Target: 2}
	t.Run("TC-DES-NG-25-03 軽歩兵が槍兵を攻撃する予測", func(t *testing.T) {
		b := duelBattle(t, "spearman", "iron_lance", ".", 1)
		f, err := b.Forecast(attack)
		if err != nil {
			t.Fatal(err)
		}
		a, d := f.Attacker, f.Defender
		if a.AttackSpeed != 9 || d.AttackSpeed != 5 || a.Count != 2 || d.Count != 1 || a.Damage != 4 {
			t.Errorf("%+v / %+v", a, d)
		}
	})
	// 敵の攻撃の予測は、軽歩兵が攻撃したときの反撃側で読む。実際の打ち合いは、敵の番を進めて命中を数える。
	check := func(t *testing.T, class, weapon, cell string, wantHit, wantDamage, wantHits int) {
		t.Helper()
		b := duelBattle(t, class, weapon, cell, 1)
		f, err := b.Forecast(attack)
		if err != nil {
			t.Fatal(err)
		}
		if f.Defender.HitRate != wantHit || f.Defender.Damage != wantDamage || f.Defender.Count != 1 {
			t.Errorf("%s %s: %+v", class, cell, f.Defender)
		}
		falls := 0
		for seed := uint64(1); seed <= 30; seed++ {
			b := duelBattle(t, class, weapon, cell, seed)
			hits := 0
			for turn := 0; turn < 40 && b.Units()[1].Alive; turn++ {
				events, err := b.EndPhase()
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range events {
					if e.Kind == tactics.EventStrike && e.Target == 1 && e.Hit {
						if e.Crit || e.Amount != wantDamage {
							t.Fatalf("seed %d: ダメージ %d 必殺 %v", seed, e.Amount, e.Crit)
						}
						hits++
					}
				}
			}
			if !b.Units()[1].Alive {
				falls++
				if hits != wantHits {
					t.Errorf("seed %d: %d 回の命中で倒れた（%d のはず）", seed, hits, wantHits)
				}
			}
		}
		if falls == 0 {
			t.Error("一度も倒れない")
		}
	}
	t.Run("TC-DES-NG-25-04 槍兵からの攻撃（平地と森）", func(t *testing.T) {
		check(t, "spearman", "iron_lance", ".", 87, 11, 2)
		check(t, "spearman", "iron_lance", "F", 67, 10, 2)
	})
	t.Run("TC-DES-NG-25-05 森で野盗の剣を受ける", func(t *testing.T) {
		check(t, "bandit", "iron_sword", "F", 56, 7, 3)
	})
	t.Run("TC-DES-NG-25-06 移動の範囲", func(t *testing.T) {
		cat := ng09Catalog(t, ng09LaneMap, ng09Scout...)
		for _, tc := range []struct {
			name      string
			slot      int
			y, x0, x1 int // 行 y で行ける x の範囲
		}{
			{"平地は 6 マス", 1, 1, 1, 7},
			{"植え込みは費用 2", 2, 3, 1, 4},
			{"瓦礫は費用 2", 3, 5, 1, 4},
			{"壁は通れない", 4, 7, 1, 3},
			{"閉じた門は通れない", 5, 9, 1, 3},
			{"通せんぼの隣は費用 +1", 6, 11, 1, 6},
		} {
			_, s := ng09Start(t, cat, []int{0, 1}, []int{0, tc.slot}, 1)
			var got, want []int
			for p := range s.Battle.Reachable(1) {
				if p.Y == tc.y {
					got = append(got, p.X)
				}
			}
			slices.Sort(got)
			for x := tc.x0; x <= tc.x1; x++ {
				want = append(want, x)
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s: %v（%v のはず）", tc.name, got, want)
			}
		}
	})
}

// 宝箱と装置の章。主人公は (3, 1) の宝箱を開けられ、そこから大きな爆弾でボスを倒せる。
const ng09ChestMap = `
[[maps]]
id = "ng09"
name = "宝箱の試験"
rows = [
  "########",
  "#......#",
  "#...D..#",
  "#...G..#",
  "########",
]
slots = [{ x = 1, y = 1 }, { x = 1, y = 2 }, { x = 1, y = 3 }, { x = 2, y = 3 }]

[[maps.enemies]]
class = "rabble"
weapons = ["iron_sword"]
ai = "hold"
boss = true
x = 6
y = 1

[[maps.fixtures]]
id = "box"
kind = "chest"
x = 3
y = 1
item = "potion"

[[maps.fixtures]]
id = "device"
kind = "broken_device"
x = 2
y = 2
turns = 2
opens = [{ x = 4, y = 3 }]

[[maps.fixtures]]
id = "sealed"
kind = "sealed_device"
x = 2
y = 1
opens = []

[[maps.fixtures]]
id = "door"
kind = "door"
x = 4
y = 2
`

// ng09ChestCatalog は、道具の在庫と 1 章の報酬をなくした、宝箱の章の目録。
func ng09ChestCatalog(t *testing.T, edits ...[3]string) *defs.Catalog {
	t.Helper()
	// 封じられた装置は開くマスが要るので、扉の下の門を使う。
	m := strings.Replace(ng09ChestMap, "opens = []", "opens = [{ x = 4, y = 1 }]", 1)
	m = strings.Replace(m, `"#......#",`, `"#...G..#",`, 1)
	edits = append(edits,
		[3]string{"game.toml", `{ item = "potion", count = 3 }, `, ""},
		[3]string{"chapters.toml", `reward = [{ item = "potion", count = 2 }, `, `reward = [`},
	)
	return ng09Catalog(t, m, edits...)
}

var ng09Members = []int{0, 1}

func stockOf(c *core.Campaign, id string) int {
	for _, s := range c.Stock {
		if s.Item == id {
			return s.Count
		}
	}
	return 0
}

func ng09Act(t *testing.T, b *tactics.Battle, cmd tactics.Command) []tactics.Event {
	t.Helper()
	events, err := b.Act(cmd)
	if err != nil {
		t.Fatalf("%+v: %v", cmd, err)
	}
	return events
}

// ng09Win は、(3, 1) の主人公が大きな爆弾でボスを倒す。
func ng09Win(t *testing.T, b *tactics.Battle, from tactics.Pos) {
	t.Helper()
	u := b.Units()[0]
	slot := slices.IndexFunc(u.Items, func(s tactics.ItemStack) bool { return s.Item.ID == "bomb_large" })
	at := tactics.Pos{X: 6, Y: 1}
	ng09Act(t, b, tactics.Command{Unit: 0, To: from, Action: tactics.UseItem, Item: slot, Blast: &at})
	if b.Result != tactics.Won {
		t.Fatalf("勝てていない %v", b.Result)
	}
}

var ng09Box = tactics.Command{Unit: 0, To: tactics.Pos{X: 3, Y: 1}, Action: tactics.Operate, Target: 0}

func TestChestNG09(t *testing.T) {
	cat := ng09ChestCatalog(t)
	// 宝箱を開けずに勝ったときの在庫。
	c, s := ng09Start(t, cat, ng09Members, []int{0, 1}, 1)
	ng09Win(t, s.Battle, tactics.Pos{X: 3, Y: 1})
	plain, err := c.FinishChapter(s)
	if err != nil {
		t.Fatal(err)
	}
	unopened := stockOf(c, "potion")
	if unopened != 0 || len(plain.Chests) != 0 {
		t.Fatalf("前提: 在庫 %d、宝箱 %v", unopened, plain.Chests)
	}
	t.Run("TC-DES-NG-27-11 勝つと在庫に 1 つ入る", func(t *testing.T) {
		c, s := ng09Start(t, cat, ng09Members, []int{0, 1}, 1)
		b := s.Battle
		items := b.Units()[0].Items
		ng09Act(t, b, ng09Box)
		if stockOf(c, "potion") != 0 || !reflect.DeepEqual(b.Units()[0].Items, items) {
			t.Error("開けた時点で道具が増えた")
		}
		if err := b.Rewind(b.History()[0].ID); err != nil {
			t.Fatal(err)
		}
		if len(b.OpenedChests()) != 0 {
			t.Error("巻き戻しで戻らない")
		}
		ng09Act(t, b, ng09Box)
		ng09Act(t, b, tactics.Command{Unit: 1, To: b.Units()[1].Pos, Action: tactics.Wait})
		ng09Win(t, b, tactics.Pos{X: 3, Y: 1})
		res, err := c.FinishChapter(s)
		if err != nil {
			t.Fatal(err)
		}
		if stockOf(c, "potion") != 1 || !reflect.DeepEqual(res.Chests, []defs.ItemCount{{Item: "potion", Count: 1}}) {
			t.Errorf("在庫 %d、宝箱 %v", stockOf(c, "potion"), res.Chests)
		}
	})
	t.Run("TC-DES-NG-27-12 敗北・未開封・章を飛ばすと入らない", func(t *testing.T) {
		// 強いボスを門の手前（西の部屋）に置いて、開けたあとに負けるようにする。
		lose := ng09ChestCatalog(t, [3]string{"maps.toml", "class = \"rabble\"\nweapons = [\"iron_sword\"]\nai = \"hold\"\nboss = true\nx = 6\ny = 1", "class = \"rabble\"\nbonus = { hp = 100, str = 90, skl = 90, spd = 90 }\nweapons = [\"iron_sword\"]\nai = \"charge\"\nboss = true\nx = 3\ny = 3"})
		c, s := ng09Start(t, lose, ng09Members, []int{0, 1}, 1)
		ng09Act(t, s.Battle, ng09Box)
		for turn := 0; turn < 30 && s.Battle.Result == tactics.Ongoing; turn++ {
			if _, err := s.Battle.EndPhase(); err != nil {
				t.Fatal(err)
			}
		}
		if s.Battle.Result != tactics.Lost || len(s.Battle.OpenedChests()) != 1 {
			t.Fatalf("前提: 結果 %v", s.Battle.Result)
		}
		if _, err := c.FinishChapter(s); err == nil || stockOf(c, "potion") != 0 {
			t.Errorf("敗北で在庫 %d（%v）", stockOf(c, "potion"), err)
		}
		skipped, err := core.NewCampaignAt(cat, core.Withdraw, "ch02")
		if err != nil {
			t.Fatal(err)
		}
		if stockOf(skipped, "potion") != 0 {
			t.Errorf("飛ばした章の宝箱が入った %d", stockOf(skipped, "potion"))
		}
	})
}

func TestOperateLogNG09(t *testing.T) {
	t.Run("TC-DES-NG-27-16 出来事・履歴・記録と流し直し", func(t *testing.T) {
		// 途中で勝敗が決まらないように、ボスの HP を増やす。
		cat := ng09ChestCatalog(t, [3]string{"maps.toml", "class = \"rabble\"\nweapons = [\"iron_sword\"]", "class = \"rabble\"\nweapons = [\"iron_sword\"]\nbonus = { hp = 100, mov = -5 }"})
		c, err := core.NewCampaign(cat, core.Withdraw)
		if err != nil {
			t.Fatal(err)
		}
		s, events, err := c.StartBattleAt(ng09Members, []int{0, 1}, 7)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		log := core.NewPlayLog(&buf, nil)
		log.Start(c, s, []int{0, 1}, 7, events)
		b := s.Battle
		operate := func(x, y, target int) tactics.Command {
			return tactics.Command{Unit: 0, To: tactics.Pos{X: x, Y: y}, Action: tactics.Operate, Target: target}
		}
		var operated []tactics.Event
		step := func(cmd tactics.Command) {
			t.Helper()
			events, err := log.Act(b, cmd)
			if err != nil {
				t.Fatalf("%+v: %v", cmd, err)
			}
			for _, e := range events {
				if e.Kind == tactics.EventOperate {
					operated = append(operated, e)
				}
			}
		}
		end := func() {
			t.Helper()
			if _, err := log.EndPhase(b); err != nil {
				t.Fatal(err)
			}
		}
		step(operate(2, 2, 1)) // 装置の 1 回目
		end()
		step(operate(2, 2, 1)) // 装置の 2 回目
		end()
		step(operate(2, 1, 2)) // 封じられた装置
		end()
		step(operate(3, 2, 3)) // 扉は隣から
		end()
		step(operate(3, 1, 0)) // 宝箱

		type op struct {
			fixture, progress, need int
			done                    bool
			to                      tactics.Pos
			item                    string
		}
		var got []op
		for _, e := range operated {
			if e.Unit != 0 {
				t.Errorf("操作した人 %d", e.Unit)
			}
			got = append(got, op{e.Fixture, e.Progress, e.Need, e.Done, e.To, e.Item})
		}
		want := []op{
			{1, 1, 2, false, tactics.Pos{X: 2, Y: 2}, ""},
			{1, 2, 2, true, tactics.Pos{X: 2, Y: 2}, ""},
			{2, 0, 1, true, tactics.Pos{X: 2, Y: 1}, ""},
			{3, 0, 1, true, tactics.Pos{X: 4, Y: 2}, ""},
			{0, 0, 1, true, tactics.Pos{X: 3, Y: 1}, "回復薬"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("出来事 %+v", got)
		}
		var names []string
		for _, h := range b.History() {
			if h.Kind == tactics.HistoryAction && h.Action == tactics.Operate {
				if h.Target != -1 {
					t.Errorf("Target %d", h.Target)
				}
				names = append(names, h.FixtureVerb+"・"+h.FixtureName)
			} else if h.FixtureName != "" || h.FixtureVerb != "" {
				t.Errorf("操作でない履歴に仕掛け %+v", h)
			}
		}
		wantNames := []string{"直す・壊れた装置", "直す・壊れた装置", "起動・古代の装置", "開ける・扉", "開ける・宝箱"}
		if !slices.Equal(names, wantNames) {
			t.Errorf("履歴 %v", names)
		}

		var fixtureNames []string
		for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			var rec map[string]any
			if err := json.Unmarshal([]byte(line), &rec); err != nil {
				t.Fatal(err)
			}
			if rec["type"] == "start" && rec["v"] != float64(1) {
				t.Errorf("版 %v", rec["v"])
			}
			cmd, _ := rec["cmd"].(map[string]any)
			if cmd != nil && cmd["action"] == "operate" {
				name, _ := rec["fixture_name"].(string)
				fixtureNames = append(fixtureNames, name)
				continue
			}
			// operate のない行には新しいキーがない（"start" のセーブの中身は除く）。
			delete(rec, "campaign")
			rest, _ := json.Marshal(rec)
			for _, key := range []string{`"fixture`, `"progress"`, `"need"`, `"done"`} {
				if strings.Contains(string(rest), key) {
					t.Errorf("%s がある: %s", key, rest)
				}
			}
		}
		if want := []string{"壊れた装置", "壊れた装置", "古代の装置", "扉", "宝箱"}; !slices.Equal(fixtureNames, want) {
			t.Errorf("fixture_name %v", fixtureNames)
		}
		if !strings.Contains(buf.String(), `"kind":"operate"`) || !strings.Contains(buf.String(), `"item":"回復薬","fixture":0,"progress":0,"need":1,"done":true`) {
			t.Errorf("操作の出来事がない:\n%s", buf.String())
		}
		rep, err := core.ReplayPlayLog(cat, strings.NewReader(buf.String()))
		if err != nil || rep.FirstDiff != 0 || rep.Lines == 0 {
			t.Errorf("流し直し %+v %v", rep, err)
		}
	})
}

func TestSmartPlayerRepairNG09(t *testing.T) {
	t.Run("TC-DES-NG-28-17 打ち手は修理中の主人公を必ず直させる", func(t *testing.T) {
		cat := ng09ChestCatalog(t, [3]string{"maps.toml", "turns = 2", "turns = 3"})
		_, s := ng09Start(t, cat, ng09Members, []int{0, 1}, 1)
		b := s.Battle
		ng09Act(t, b, tactics.Command{Unit: 0, To: tactics.Pos{X: 2, Y: 2}, Action: tactics.Operate, Target: 1})
		if _, err := b.EndPhase(); err != nil {
			t.Fatal(err)
		}
		for n := 2; n <= 3; n++ {
			turn := b.Turn
			smartPhaseNG09(b)
			if f := b.Fixtures()[1]; f.Progress != n || f.Done != (n == 3) || b.Turn != turn+1 {
				t.Fatalf("%d 回目: 進み %d、完了 %v、ターン %d", n, f.Progress, f.Done, b.Turn)
			}
		}
		if b.TerrainAt(tactics.Pos{X: 4, Y: 3}).Cost != 1 {
			t.Error("門が開いていない")
		}
	})
}
