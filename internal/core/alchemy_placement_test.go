package core_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/defs"
)

// 新作 1〜3 章と 5 章の配置が、制作記録の表と過不足なく一致することの検査（#236、REV-142 F-01、#255）。4 章は TC-DES-NG-06-20 で確かめる。
// 期待値は docs/iterations/it09/map-ng-ch01.md（1.1 節）・ch02.md（1.1・1.2 節）・ch03.md（2 章）の表から写した。
// 1〜3 章の地形と枠は「反復 8 と同じ」で、1 章は it08 の制作記録の図から、2・3 章は反復 8 の定義（記録が指す先）から写した。
// 5 章の期待値は docs/iterations/it10/map-ng-ch05.md（2 章・5 章）の図と表から写した。
// 表を変えるときは、この期待値も同じ内容に変える。

// placedRow は、同じ値の敵をまとめた表の 1 行。
type placedRow struct {
	turn      int // 0 は初めの敵。
	name      string
	class     string
	weapon    string
	level     int
	bonus     defs.Stats
	ai        string
	at        [][2]int
	group     string
	ids       []string // at と同じ順。空なら ID なし。
	boss      bool
	commander bool
	direct    bool // 一団に属すが、そろうのを待たずにまっすぐ寄る（approach を書かない）。
}

// placedMap は 1 章分の期待値。
type placedMap struct {
	testCase string
	id       string
	rows     []string
	enemies  []placedRow
	events   []string
	slots    []defs.Slot // 空なら 1〜3 章の共通の枠。
	fixtures []string
	chapter  string // 空なら比べない（1〜3 章の報酬・目的は別の検査にある）。
}

// describeEnemy は敵の配置を、比べるための 1 行にする。名前を省いた敵は兵種の名前にする。
func describeEnemy(cat *defs.Catalog, turn int, e defs.EnemyPlacement) string {
	name := e.Name
	if name == "" {
		c, _ := cat.Class(e.Class)
		name = c.Name
	}
	return fmt.Sprintf("T%d (%d,%d) %s %s %v Lv%d %+v %s approach=%q group=%q id=%q boss=%v commander=%v items=%v",
		turn, e.X, e.Y, name, e.Class, e.Weapons, e.Level, e.Bonus, e.AI, e.Approach, e.Group, e.ID, e.Boss, e.Commander, e.Items)
}

func (r placedRow) placements() []defs.EnemyPlacement {
	out := make([]defs.EnemyPlacement, 0, len(r.at))
	for i, p := range r.at {
		e := defs.EnemyPlacement{Name: r.name, Class: r.class, Weapons: []string{r.weapon}, Level: r.level, Bonus: r.bonus,
			AI: r.ai, Group: r.group, Boss: r.boss, Commander: r.commander, X: p[0], Y: p[1]}
		if r.group != "" && !r.direct {
			e.Approach = "group"
		}
		if len(r.ids) > 0 {
			e.ID = r.ids[i]
		}
		out = append(out, e)
	}
	return out
}

// diffLines は、順を問わずに 2 つの行の集まりを比べ、足りない行と余った行を返す。
func diffLines(want, got []string) string {
	count := map[string]int{}
	for _, s := range want {
		count[s]++
	}
	for _, s := range got {
		count[s]--
	}
	var out []string
	for s, n := range count {
		switch {
		case n > 0:
			out = append(out, fmt.Sprintf("定義にない ×%d: %s", n, s))
		case n < 0:
			out = append(out, fmt.Sprintf("表にない ×%d: %s", -n, s))
		}
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

// describeChapter は、章の題・マップの名前・目的・物語・加入・報酬を 1 行にする。
func describeChapter(cat *defs.Catalog, id string, m defs.MapDef) string {
	for _, ch := range cat.Chapters() {
		if ch.ID != id {
			continue
		}
		var reward []string
		for _, r := range ch.Reward {
			reward = append(reward, fmt.Sprintf("%s%s%s×%d", r.Item, r.Weapon, r.Material, r.Count))
		}
		return fmt.Sprintf("%s／%s／%s／%s→%s／加入 %v／%v", ch.Name, m.Name, ch.Goal, ch.Before, ch.After, ch.Joins, reward)
	}
	return ""
}

func TestAlchemyPlacement(t *testing.T) {
	cat := alchemyCatalog(t)
	// 1〜3 章の枠（it08 の制作記録。反復 9 で変えていない）。
	slots := []defs.Slot{{X: 8, Y: 16}, {X: 7, Y: 15}, {X: 9, Y: 15}, {X: 8, Y: 14}, {X: 7, Y: 16}, {X: 9, Y: 16}}
	std := defs.Stats{Str: 1, Skl: 1}           // 標準の上乗せ（力 ＋1・技 ＋1）。
	strong := defs.Stats{Str: 2, Skl: 2}        // 3 章の中央の一団と南の増援。
	slow := defs.Stats{Str: 1, Skl: 1, Mov: -3} // 2 章の先遣隊。
	east := func(ids ...string) []string { return ids }

	maps := []placedMap{
		{
			testCase: "TC-DES-NG-06-03 1 章の配置が制作記録の表と一致する",
			id:       "ch01",
			rows: []string{
				"##################",
				"#R..............R#",
				"#...R...TT...R...#",
				"#................#",
				"########..########",
				"######..F...R.R..#",
				"##...#.....F..R..#",
				"##......F.....RR.#",
				"##...#.......R...#",
				"######...F.......#",
				"~~~~~~~~..~~~~~.~~",
				"#.....R.....F....#",
				"#..F.........R...#",
				"#.......F.......F#",
				"#..R.........F...#",
				"#................#",
				"#.F............R.#",
				"##################",
			},
			enemies: []placedRow{
				{class: "bandit", weapon: "iron_sword", level: 1, bonus: std, ai: "charge", at: [][2]int{{1, 12}, {1, 13}, {1, 14}, {2, 12}, {16, 12}}},
				{name: "野盗の剣士", class: "swordsman", weapon: "iron_sword", level: 2, bonus: std, ai: "charge", at: [][2]int{{2, 13}}},
				{name: "野盗の槍持ち", class: "spearman", weapon: "iron_lance", level: 1, bonus: std, ai: "charge", at: [][2]int{{16, 16}}},
				{class: "rabble", weapon: "crude_sword", level: 1, ai: "hold", at: [][2]int{{5, 1}, {6, 1}, {7, 1}, {5, 2}, {10, 1}, {11, 1}, {12, 1}, {12, 2}}},
				{name: "野盗の魔道士", class: "mage", weapon: "fire", level: 1, ai: "hold", at: [][2]int{{3, 7}}},
				{name: "野盗の重装砕き", class: "spearman", weapon: "armor_breaker", level: 1, ai: "hold", at: [][2]int{{12, 8}}},
				{name: "野盗の小隊長", class: "spearman", weapon: "iron_lance", level: 3, bonus: std, ai: "hold", at: [][2]int{{14, 7}}, group: "east_watch", ids: east("commander_east_watch"), commander: true},
				{class: "bandit", weapon: "iron_sword", level: 2, bonus: std, ai: "hold", at: [][2]int{{13, 6}, {14, 6}, {13, 7}}, group: "east_watch", ids: east("east_watch_1", "east_watch_2", "east_watch_3")},
				{name: "野盗の射手", class: "bowman", weapon: "iron_bow", level: 2, bonus: std, ai: "hold", at: [][2]int{{15, 7}, {15, 8}}, group: "east_watch", ids: east("east_watch_4", "east_watch_5")},
				{class: "bandit", weapon: "iron_sword", level: 1, bonus: std, ai: "hold", at: [][2]int{{8, 3}}},
				{name: "野盗の槍持ち", class: "spearman", weapon: "iron_lance", level: 1, bonus: std, ai: "hold", at: [][2]int{{9, 3}}},
				{name: "野盗の射手", class: "bowman", weapon: "iron_bow", level: 1, bonus: std, ai: "hold", at: [][2]int{{10, 2}, {7, 2}}},
				{name: "野盗の頭目", class: "spearman", weapon: "relic_lance", level: 4, bonus: defs.Stats{HP: 12, Str: 3, Skl: 2, Spd: 2, Def: 3}, ai: "hold", at: [][2]int{{8, 2}}, boss: true},
				{turn: 3, class: "bandit", weapon: "iron_sword", level: 1, bonus: std, ai: "charge", at: [][2]int{{1, 16}, {2, 16}, {1, 15}}},
				{turn: 3, name: "野盗の射手", class: "bowman", weapon: "iron_bow", level: 1, bonus: std, ai: "charge", at: [][2]int{{1, 13}}},
			},
			events: []string{
				"inner_gate_alarm player_entered (6,5)-(16,6) reinforce",
				"  " + describeEnemy(cat, 0, defs.EnemyPlacement{Class: "bandit", Weapons: []string{"iron_sword"}, Level: 2, Bonus: std, AI: "charge", ID: "hall_west_bandit", X: 1, Y: 1}),
				"  " + describeEnemy(cat, 0, defs.EnemyPlacement{Name: "野盗の射手", Class: "bowman", Weapons: []string{"iron_bow"}, Level: 2, Bonus: std, AI: "charge", ID: "hall_east_bowman", X: 16, Y: 1}),
				"  " + describeEnemy(cat, 0, defs.EnemyPlacement{Name: "野盗の剣士", Class: "swordsman", Weapons: []string{"iron_sword"}, Level: 2, Bonus: std, AI: "charge", ID: "hall_center_swordsman", X: 13, Y: 1}),
				"commander_east_watch_attacked enemy_attacked commander_east_watch charge_group east_watch",
				"east_watch_1_attacked enemy_attacked east_watch_1 charge_group east_watch",
				"east_watch_2_attacked enemy_attacked east_watch_2 charge_group east_watch",
				"east_watch_3_attacked enemy_attacked east_watch_3 charge_group east_watch",
				"east_watch_4_attacked enemy_attacked east_watch_4 charge_group east_watch",
				"east_watch_5_attacked enemy_attacked east_watch_5 charge_group east_watch",
			},
		},
		{
			testCase: "TC-DES-NG-06-14 2 章の配置が制作記録の表と一致する",
			id:       "ch02",
			rows: []string{
				"##################",
				"#.......TT.......#",
				"#................#",
				"#....R......R....#",
				"#................#",
				"#..F..........F..#",
				"#................#",
				"#................#",
				"~~~~.~~~~~~~~.~~~~",
				"#................#",
				"#...F........F...#",
				"#................#",
				"#................#",
				"#..R..........R..#",
				"#................#",
				"#................#",
				"#................#",
				"##################",
			},
			enemies: []placedRow{
				{name: "公国の先遣剣士", class: "swordsman", weapon: "iron_sword", level: 2, bonus: slow, ai: "charge", at: [][2]int{{3, 11}, {2, 10}, {1, 10}, {1, 11}}},
				{name: "公国の先遣兵", class: "bandit", weapon: "iron_sword", level: 2, bonus: slow, ai: "charge", at: [][2]int{{2, 9}}},
				{name: "公国の兵", class: "bandit", weapon: "iron_sword", level: 2, bonus: std, ai: "charge", at: [][2]int{{4, 6}, {12, 5}}},
				{class: "swordsman", weapon: "iron_sword", level: 2, bonus: std, ai: "charge", at: [][2]int{{3, 5}, {15, 11}}},
				{class: "mage", weapon: "fire", level: 2, ai: "charge", at: [][2]int{{5, 5}}},
				{class: "spearman", weapon: "iron_lance", level: 2, bonus: std, ai: "charge", at: [][2]int{{13, 6}}},
				{class: "bowman", weapon: "iron_bow", level: 2, bonus: std, ai: "charge", at: [][2]int{{14, 5}}},
				{class: "bowman", weapon: "iron_bow", level: 2, bonus: std, ai: "hold", at: [][2]int{{6, 3}}},
				{class: "spearman", weapon: "armor_breaker", level: 2, ai: "hold", at: [][2]int{{11, 3}}},
				{name: "公国の雑兵", class: "rabble", weapon: "crude_sword", level: 1, ai: "hold", at: [][2]int{{6, 2}, {7, 2}, {7, 3}, {6, 4}, {11, 2}, {12, 2}, {12, 3}, {11, 4}}},
				{name: "公国の隊長", class: "captain", weapon: "relic_lance", level: 4, bonus: defs.Stats{HP: 4, Str: 2, Skl: 1, Spd: 2, Def: 1}, ai: "hold", at: [][2]int{{8, 1}}, boss: true},
				{turn: 3, class: "swordsman", weapon: "iron_sword", level: 1, bonus: defs.Stats{HP: -4, Str: 2}, ai: "charge", at: [][2]int{{16, 13}, {15, 14}, {15, 15}}},
				{turn: 4, name: "公国の兵", class: "bandit", weapon: "iron_sword", level: 2, bonus: std, ai: "charge", at: [][2]int{{2, 2}}},
				{turn: 4, class: "bowman", weapon: "iron_bow", level: 2, bonus: std, ai: "charge", at: [][2]int{{15, 2}}},
				{turn: 4, class: "spearman", weapon: "iron_lance", level: 2, bonus: std, ai: "charge", at: [][2]int{{14, 2}}},
			},
		},
		{
			testCase: "TC-DES-NG-06-16 3 章の配置が制作記録の表と一致する",
			id:       "ch03",
			rows: []string{
				"##################",
				"#.......TT.......#",
				"#................#",
				"#..R..........R..#",
				"#................#",
				"#....F......F....#",
				"#................#",
				"#..###......###..#",
				"#................#",
				"#................#",
				"#....R......R....#",
				"#................#",
				"#................#",
				"#..F..........F..#",
				"#................#",
				"#................#",
				"#................#",
				"##################",
			},
			enemies: []placedRow{
				{name: "公国の兵", class: "bandit", weapon: "iron_sword", level: 3, bonus: std, ai: "charge", at: [][2]int{{4, 11}, {11, 9}}},
				{class: "swordsman", weapon: "iron_sword", level: 3, bonus: std, ai: "charge", at: [][2]int{{13, 11}}},
				{class: "spearman", weapon: "iron_lance", level: 3, bonus: std, ai: "charge", at: [][2]int{{6, 9}}},
				{class: "bowman", weapon: "iron_bow", level: 3, bonus: std, ai: "hold", at: [][2]int{{3, 6}, {14, 6}, {8, 3}}},
				{class: "spearman", weapon: "iron_lance", level: 3, bonus: std, ai: "hold", at: [][2]int{{7, 5}}},
				{class: "swordsman", weapon: "iron_sword", level: 3, bonus: std, ai: "hold", at: [][2]int{{10, 5}}},
				{name: "公国の兵", class: "bandit", weapon: "iron_sword", level: 2, bonus: defs.Stats{Str: 2, Skl: 2, Mov: -2}, ai: "charge", at: [][2]int{{8, 9}, {7, 9}, {9, 9}, {8, 8}, {7, 8}, {9, 8}}},
				{class: "swordsman", weapon: "iron_sword", level: 2, bonus: defs.Stats{Str: 2, Skl: 2, Mov: -3}, ai: "charge", at: [][2]int{{8, 10}}},
				{class: "swordsman", weapon: "iron_sword", level: 2, bonus: defs.Stats{Str: 2, Skl: 2, Mov: -2}, ai: "charge", at: [][2]int{{10, 9}}},
				{name: "公国の魔道士", class: "mage", weapon: "fire", level: 1, ai: "hold", at: [][2]int{{5, 5}}},
				{name: "公国の重装砕き", class: "spearman", weapon: "armor_breaker", level: 1, ai: "hold", at: [][2]int{{12, 5}}},
				{class: "rabble", weapon: "crude_sword", level: 1, ai: "hold", at: [][2]int{{5, 1}, {6, 1}, {5, 2}, {6, 2}, {11, 1}, {12, 1}, {11, 2}, {12, 2}}},
				{name: "施設の指揮官", class: "captain", weapon: "relic_lance", level: 5, bonus: defs.Stats{HP: 8, Str: 3, Skl: 2, Spd: 2, Def: 2}, ai: "hold", at: [][2]int{{8, 1}}, boss: true},
				{turn: 4, name: "公国の兵", class: "bandit", weapon: "iron_sword", level: 3, bonus: std, ai: "charge", at: [][2]int{{2, 2}}},
				{turn: 4, class: "bowman", weapon: "iron_bow", level: 3, bonus: std, ai: "charge", at: [][2]int{{15, 2}}},
				{turn: 4, class: "spearman", weapon: "iron_lance", level: 3, bonus: std, ai: "charge", at: [][2]int{{14, 2}}},
				{turn: 4, name: "公国の兵", class: "bandit", weapon: "iron_sword", level: 2, bonus: strong, ai: "charge", at: [][2]int{{1, 16}, {16, 16}, {16, 14}}},
				{turn: 4, class: "bowman", weapon: "iron_bow", level: 2, bonus: strong, ai: "charge", at: [][2]int{{1, 15}, {16, 15}}},
			},
		},
		{
			testCase: "TC-DES-NG-06-29 5 章の配置と章の定義が制作記録の表と一致する",
			id:       "ch05",
			rows: []string{
				"####################",
				"#..##..........##..#",
				"#..##..........##..#",
				"#..##..........##..#",
				"#..##....RR....##..#",
				"#..###........###..#",
				"#..#####....#####..#",
				"#..######..######..#",
				"#..######GG######..#",
				"#..#####...######..#",
				"#..#####....#####..#",
				"#..#####...........#",
				"#..#####...........#",
				"#..#####....########",
				"#..######..#########",
				"#..######..#########",
				"#..######..#########",
				"#..######..#########",
				"#..######..#########",
				"#..######..#########",
				"#.............######",
				"#.............######",
				"####################",
			},
			slots:    []defs.Slot{{X: 10, Y: 12}, {X: 9, Y: 11}, {X: 11, Y: 11}, {X: 10, Y: 11}, {X: 9, Y: 12}, {X: 11, Y: 12}},
			fixtures: []string{"road_gate broken_device (8,9) [{9 8} {10 8}] 4 "},
			chapter:  "夜明け前の荷道／荷道の門／補給所の隊長を倒す／ch05_before→ch05_after／加入 []／[potion×2 ore×5 catalyst×4]",
			enemies: []placedRow{
				{name: "公国の剣士", class: "swordsman", weapon: "iron_sword", level: 3, bonus: std, ai: "charge", at: [][2]int{{17, 1}}},
				{name: "公国の兵", class: "bandit", weapon: "iron_sword", level: 3, bonus: std, ai: "charge", at: [][2]int{{18, 1}}},
				{name: "公国の射手", class: "bowman", weapon: "iron_bow", level: 3, bonus: std, ai: "charge", at: [][2]int{{17, 2}}},
				{name: "公国の重装砕き", class: "spearman", weapon: "armor_breaker", level: 3, ai: "hold", at: [][2]int{{17, 5}}, group: "hill_east", direct: true},
				{name: "公国の若い兵", class: "rabble", weapon: "crude_sword", level: 1, ai: "hold", at: [][2]int{{18, 5}}, group: "hill_east", direct: true},
				{name: "公国の剣士", class: "swordsman", weapon: "iron_sword", level: 3, bonus: std, ai: "hold", at: [][2]int{{17, 6}}, group: "hill_east", direct: true},
				{name: "公国の兵", class: "bandit", weapon: "iron_sword", level: 3, bonus: std, ai: "hold", at: [][2]int{{18, 6}}, group: "hill_east", direct: true},
				{name: "公国の剣士", class: "swordsman", weapon: "iron_sword", level: 3, bonus: std, ai: "hold", at: [][2]int{{1, 1}, {2, 1}, {2, 2}, {2, 5}}, group: "hill_west", direct: true},
				{name: "公国の兵", class: "bandit", weapon: "iron_sword", level: 3, bonus: std, ai: "hold", at: [][2]int{{1, 3}, {2, 3}, {1, 5}, {1, 6}}, group: "hill_west", direct: true},
				{name: "公国の若い兵", class: "rabble", weapon: "crude_sword", level: 1, ai: "hold", at: [][2]int{{1, 2}, {2, 6}}, group: "hill_west", direct: true},
				{name: "公国の魔道士", class: "mage", weapon: "fire", level: 3, ai: "hold", at: [][2]int{{1, 4}}, group: "hill_west", direct: true},
				{name: "公国の重装砕き", class: "spearman", weapon: "armor_breaker", level: 3, ai: "hold", at: [][2]int{{2, 4}}, group: "hill_west", direct: true},
				{name: "公国の槍兵", class: "spearman", weapon: "iron_lance", level: 3, bonus: std, ai: "hold", at: [][2]int{{8, 2}}},
				{name: "公国の魔道士", class: "mage", weapon: "fire", level: 3, ai: "hold", at: [][2]int{{11, 2}}},
				{name: "公国の射手", class: "bowman", weapon: "iron_bow", level: 3, bonus: std, ai: "hold", at: [][2]int{{7, 1}, {12, 1}}},
				{name: "公国の重装砕き", class: "spearman", weapon: "armor_breaker", level: 3, ai: "hold", at: [][2]int{{10, 3}}},
				{name: "公国の剣士", class: "swordsman", weapon: "iron_sword", level: 3, bonus: std, ai: "hold", at: [][2]int{{9, 3}}},
				{name: "補給所の隊長", class: "captain", weapon: "relic_lance", level: 7, bonus: defs.Stats{HP: 2, Str: 2, Skl: 1, Spd: 1}, ai: "hold", at: [][2]int{{9, 1}}, boss: true},
				{turn: 8, name: "公国の剣士", class: "swordsman", weapon: "iron_sword", level: 3, bonus: std, ai: "charge", at: [][2]int{{17, 1}}},
				{turn: 8, name: "公国の槍兵", class: "spearman", weapon: "iron_lance", level: 3, bonus: std, ai: "charge", at: [][2]int{{18, 1}}},
				{turn: 11, name: "公国の剣士", class: "swordsman", weapon: "iron_sword", level: 3, bonus: std, ai: "charge", at: [][2]int{{17, 1}}},
				{turn: 11, name: "公国の重装砕き", class: "spearman", weapon: "armor_breaker", level: 3, ai: "charge", at: [][2]int{{18, 1}}},
			},
			events: []string{
				"plaza_entered player_entered (8,9)-(11,13) charge_group hill_west",
				"device_entered player_entered (8,9)-(8,9) charge_group hill_east",
			},
		},
	}

	for _, tc := range maps {
		t.Run(tc.testCase, func(t *testing.T) {
			m, ok := cat.Map(tc.id)
			if !ok {
				t.Fatal("マップがない")
			}
			if !slices.Equal(m.Rows, tc.rows) {
				t.Errorf("地形\n%s\n期待\n%s", strings.Join(m.Rows, "\n"), strings.Join(tc.rows, "\n"))
			}
			wantSlots := slots
			if tc.slots != nil {
				wantSlots = tc.slots
			}
			if !slices.Equal(m.Slots, wantSlots) {
				t.Errorf("出撃の枠 %v", m.Slots)
			}
			var fixtures []string
			for _, f := range m.Fixtures {
				fixtures = append(fixtures, fmt.Sprintf("%s %s (%d,%d) %v %d %s", f.ID, f.Kind, f.X, f.Y, f.Opens, f.Turns, f.Item))
			}
			if d := diffLines(tc.fixtures, fixtures); d != "" {
				t.Errorf("仕掛け\n%s", d)
			}
			if got := describeChapter(cat, tc.id, m); tc.chapter != "" && got != tc.chapter {
				t.Errorf("章の定義 %s\n期待 %s", got, tc.chapter)
			}
			var want, got []string
			for _, r := range tc.enemies {
				for _, e := range r.placements() {
					want = append(want, describeEnemy(cat, r.turn, e))
				}
			}
			for _, e := range m.Enemies {
				got = append(got, describeEnemy(cat, 0, e))
			}
			for _, r := range m.Reinforcements {
				got = append(got, describeEnemy(cat, r.Turn, r.EnemyPlacement))
			}
			if d := diffLines(want, got); d != "" {
				t.Errorf("敵と増援\n%s", d)
			}
			var events []string
			for _, ev := range m.Events {
				switch ev.Trigger {
				case defs.TriggerEnemyAttacked:
					events = append(events, fmt.Sprintf("%s %s %s %s %s", ev.ID, ev.Trigger, ev.Unit, ev.Effect, ev.Group))
				default:
					a := ev.Area
					line := fmt.Sprintf("%s %s (%d,%d)-(%d,%d) %s %s", ev.ID, ev.Trigger, a.MinX, a.MinY, a.MaxX, a.MaxY, ev.Effect, ev.Group)
					events = append(events, strings.TrimSpace(line))
				}
				for _, e := range ev.Enemies {
					events = append(events, "  "+describeEnemy(cat, 0, e))
				}
			}
			if d := diffLines(tc.events, events); d != "" {
				t.Errorf("出来事\n%s", d)
			}
		})
	}
}
