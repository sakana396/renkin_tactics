package core_test

import (
	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defs"
	"testing"
)

// 3章の期待値は制作記録の配置から数える（DES-NG-06）。
func TestAlchemyChapterThree(t *testing.T) {
	cat := alchemyCatalog(t)
	t.Run("TC-DES-NG-06-16 3章の配置と爆弾と増援", func(t *testing.T) {
		m, ok := cat.Map("ch03")
		if !ok || len(m.Rows) != 18 || len([]rune(m.Rows[0])) != 18 || len(m.Slots) != 6 {
			t.Fatal("地形または枠")
		}
		if []rune(m.Rows[7])[3] != '#' || []rune(m.Rows[7])[14] != '#' {
			t.Fatal("両翼の壁")
		}
		// 期待値は制作記録 docs/iterations/it09/map-ng-ch03.md（#236）の 2 章から手で数えた。
		bosses, commanders, target := 0, 0, 0
		var boss defs.EnemyPlacement
		classes := map[string]int{}
		for _, e := range m.Enemies {
			classes[e.Class]++
			if e.Boss {
				bosses++
				boss = e
			}
			if e.Commander {
				commanders++
			}
			if e.X == 3 && e.Y == 6 && e.Class == "bowman" {
				target++
			}
		}
		item, _ := cat.Item("bomb_far")
		if len(m.Enemies) != 28 || bosses != 1 || commanders != 0 || target != 1 || item.ThrowRange != 5 || item.BlastRadius != 0 || item.BlastDamage != 10 {
			t.Fatal("配置または投げ火", len(m.Enemies), bosses, commanders, target)
		}
		if classes["rabble"] != 8 || classes["mage"] != 1 {
			t.Fatal("弱い兵・魔道士の数", classes)
		}
		// 指揮官は反復 8 の能力のまま（HP 24 ＋ 8、守備 5 ＋ 2、魔防 3）。浄水施設の上でも Lv1 の槍と魔法でダメージが通る。
		captain, _ := cat.Class("captain")
		if boss.X != 8 || boss.Y != 1 || boss.Bonus != (defs.Stats{HP: 8, Str: 3, Skl: 2, Spd: 2, Def: 2}) {
			t.Fatal("指揮官", boss)
		}
		facility, _ := cat.Terrain("facility")
		if []rune(m.Rows[boss.Y])[boss.X] != 'T' || facility.Def != 2 {
			t.Fatal("指揮官は浄水施設の上", facility)
		}
		for _, id := range []string{"dain", "tori", "aoi"} {
			c, _ := cat.Character(id)
			cls, _ := cat.Class(c.Class)
			w, _ := cat.Weapon(c.Weapons[0])
			power, guard := cls.Base.Str+c.Bonus.Str, captain.Base.Def+boss.Bonus.Def
			if id == "aoi" {
				power, guard = cls.Base.Mag+c.Bonus.Mag, captain.Base.Res+boss.Bonus.Res
			}
			if power+w.Might <= guard+facility.Def {
				t.Fatal("指揮官にダメージが通らない", id, power+w.Might, guard+facility.Def)
			}
		}
		// 敵の個体の上乗せは、ボスのほかは各 2 以下。弱い兵・魔道士・重装砕きは兵種の値のまま（DES-NG-24）。
		placed := append([]defs.EnemyPlacement(nil), m.Enemies...)
		for _, r := range m.Reinforcements {
			placed = append(placed, r.EnemyPlacement)
		}
		// 重装砕きは 1 体だけいる（いなくなると、下の「兵種の値のまま」が素通りするため。REV-142 F-01）。
		breakers := 0
		for _, e := range placed {
			if len(e.Weapons) > 0 && e.Weapons[0] == "armor_breaker" {
				breakers++
			}
		}
		if breakers != 1 {
			t.Fatal("重装砕きの数", breakers)
		}
		for _, e := range placed {
			b := e.Bonus
			if !e.Boss && max(b.HP, b.Str, b.Skl, b.Spd, b.Def, b.Lck, b.Mag, b.Res, b.Mov) > 2 {
				t.Fatal("上乗せが大きい", e)
			}
			if (e.Class == "rabble" || e.Class == "mage" || len(e.Weapons) > 0 && e.Weapons[0] == "armor_breaker") && b != (defs.Stats{}) {
				t.Fatal("兵種の値から変えている", e)
			}
		}
		// 突撃する敵は、移動して攻撃しても 1 ターン目に出撃の枠へ届かない（マス目の距離）。
		for _, e := range m.Enemies {
			if e.AI != "charge" {
				continue
			}
			cls, _ := cat.Class(e.Class)
			w, _ := cat.Weapon(e.Weapons[0])
			for _, slot := range m.Slots {
				if abs(slot.X-e.X)+abs(slot.Y-e.Y) <= cls.Base.Mov+e.Bonus.Mov+w.MaxRange {
					t.Fatal("1 ターン目に枠へ届く", e, slot)
				}
			}
		}
		// 進路の中央の一団: (8, 12) から (8, 9) へ大きな爆弾（距離 3、半径 2 の外）を投げると、8 体とも入り、HP 12 で倒れる。
		// 元栓の西の弱い兵: (5, 2) を爆心にした半径 2 に 4 体（HP 10。大きな爆弾で倒れ、小さな爆弾では倒れない）。
		large, _ := cat.Item("bomb_large")
		inside := func(x, y, radius, damage int) int {
			n := 0
			for _, e := range m.Enemies {
				cls, _ := cat.Class(e.Class)
				if abs(x-e.X)+abs(y-e.Y) <= radius && cls.Base.HP+e.Bonus.HP <= damage {
					n++
				}
			}
			return n
		}
		small, _ := cat.Item("bomb_small")
		if n := inside(8, 9, large.BlastRadius, large.BlastDamage); n != 8 || large.ThrowRange < 3 || large.BlastRadius >= 3 || []rune(m.Rows[12])[8] != '.' {
			t.Fatal("中央の一団で倒れる数", n)
		}
		if n, s := inside(5, 2, large.BlastRadius, large.BlastDamage), inside(5, 2, large.BlastRadius, small.BlastDamage); n != 4 || s != 0 {
			t.Fatal("西の弱い兵で倒れる数（大・小の威力）", n, s)
		}
		// 増援: 4 ターン目に、北から 3 体と南の両隅から 5 体が突撃する。
		want := map[[2]int]string{{2, 2}: "bandit", {15, 2}: "bowman", {14, 2}: "spearman",
			{1, 15}: "bowman", {1, 16}: "bandit", {16, 14}: "bandit", {16, 15}: "bowman", {16, 16}: "bandit"}
		if len(m.Reinforcements) != 8 {
			t.Fatal(m.Reinforcements)
		}
		for _, e := range m.Reinforcements {
			at := [2]int{e.X, e.Y}
			if want[at] != e.Class || e.Turn != 4 || e.AI != "charge" {
				t.Fatal(e)
			}
			delete(want, at)
		}
		if len(want) != 0 {
			t.Fatal(want)
		}
	})
	t.Run("TC-DES-NG-06-17 3章が、爆弾を使わない自動の試遊では 5 勝以下で、爆弾を使う試遊では勝てる（20 seed）", func(t *testing.T) {
		play := func(seed uint64, bomb bool) autoResult {
			c, err := core.NewCampaignAt(cat, core.Withdraw, "ch03")
			if err != nil {
				t.Fatal(err)
			}
			s, ids, err := autoCampaignBattle(c, seed, 6)
			if err != nil {
				t.Fatal(err)
			}
			plan := autoPlan{Order: []string{"dain", "tori", "nemu", "aoi", "haru"}, Routes: [][]tactics.Pos{{{X: 8, Y: 10}, {X: 8, Y: 6}, {X: 8, Y: 3}}}}
			if !bomb {
				return autoPlay(s.Battle, ids, plan, 40)
			}
			f := smartAll
			f.Hold = false
			f.Bait = true
			f.HealItems = true
			f.Bomb = true
			return smartPlay(s.Battle, ids, plan, f, 40)
		}
		wins := 0
		for seed := uint64(1); seed <= 20; seed++ {
			r := play(seed, false)
			if r.Result == tactics.Won {
				wins++
			}
			t.Logf("seed %d: %v", seed, r)
		}
		t.Logf("爆弾なしの勝利 %d/20", wins)
		if wins > 5 {
			t.Fatalf("爆弾なしの勝利 %d/20、5 以下のはず", wins)
		}
		for seed := uint64(1); seed <= 20; seed++ {
			if play(seed, true).Result == tactics.Won {
				return
			}
		}
		t.Fatal("爆弾を使う試遊で勝てる seed がない")
	})
}
