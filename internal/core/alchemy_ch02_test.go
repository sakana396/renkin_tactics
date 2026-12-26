package core_test

import (
	"slices"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

// 期待値は 2 章の制作記録の配置と数値から数える（DES-NG-06）。
func TestAlchemyChapterTwo(t *testing.T) {
	cat := alchemyCatalog(t)
	westSoldiers := map[tactics.Pos]struct{ class, name string }{
		{X: 3, Y: 11}: {"swordsman", "公国の先遣剣士"},
		{X: 2, Y: 9}:  {"bandit", "公国の先遣兵"},
		{X: 2, Y: 10}: {"swordsman", "公国の先遣剣士"},
		{X: 1, Y: 10}: {"swordsman", "公国の先遣剣士"},
		{X: 1, Y: 11}: {"swordsman", "公国の先遣剣士"},
	}
	t.Run("TC-DES-NG-06-14 2章の橋と配置と増援", func(t *testing.T) {
		m, ok := cat.Map("ch02")
		if !ok || len(m.Rows) != 18 || len([]rune(m.Rows[0])) != 18 {
			t.Fatal("マップ")
		}
		for x, c := range []rune(m.Rows[8]) {
			if (x == 4 || x == 13) != (c == '.') {
				t.Fatalf("橋 x=%d: %c", x, c)
			}
		}
		// 西の先遣隊は通常の Lv2 の兵と同じ補正で、移動だけ 2（制作記録 1 節）。
		westBonus := defs.Stats{Str: 1, Skl: 1, Mov: -3}
		bosses, charge, rabble, mages, west, armorBreakers := 0, 0, 0, 0, 0, 0
		for _, e := range m.Enemies {
			if e.Boss {
				bosses++
				if e.X != 8 || e.Y != 1 || !slices.Equal(e.Weapons, []string{"relic_lance"}) {
					t.Fatalf("水門の隊長: %+v", e)
				}
			}
			if e.AI == "charge" {
				charge++
			}
			if e.Commander || e.Group != "" {
				t.Fatalf("独立して動く敵に小隊長の一団がある: %+v", e)
			}
			class, _ := cat.Class(e.Class)
			hp := class.Base.HP + e.Bonus.HP
			pos := tactics.Pos{X: e.X, Y: e.Y}
			if want, ok := westSoldiers[pos]; ok {
				west++
				if e.Class != want.class || e.Name != want.name || !slices.Equal(e.Weapons, []string{"iron_sword"}) ||
					hp != 12 || e.AI != "charge" || e.Level != 2 || e.Bonus != westBonus || class.Base.Mov+e.Bonus.Mov != 2 {
					t.Fatalf("西の先遣隊 %v: HP %d、配置 %+v", pos, hp, e)
				}
			}
			if slices.Contains(e.Weapons, "armor_breaker") {
				armorBreakers++
				if pos != (tactics.Pos{X: 11, Y: 3}) || e.Class != "spearman" || hp != 16 ||
					e.Bonus.HP < 0 || e.AI != "hold" || !slices.Equal(e.Weapons, []string{"armor_breaker"}) {
					t.Fatalf("水門の重装砕きの槍兵 %v: HP %d、配置 %+v", pos, hp, e)
				}
			}
			switch e.Class {
			case "rabble":
				rabble++
				if hp != 10 || e.Y >= 8 || !slices.Equal(e.Weapons, []string{"crude_sword"}) {
					t.Fatalf("北岸の雑兵 %v: HP %d、武器 %s", pos, hp, e.Weapons)
				}
			case "mage":
				mages++
				if hp != 16 || !slices.Equal(e.Weapons, []string{"fire"}) {
					t.Fatalf("魔道士 %v: HP %d、武器 %s", pos, hp, e.Weapons)
				}
			}
		}
		if west != len(westSoldiers) || bosses != 1 || rabble != 8 || mages != 1 || armorBreakers != 1 ||
			len(m.Enemies) != 23 || charge != 12 || charge*5 < len(m.Enemies)*2 {
			t.Fatalf("西の先遣隊 %d、ボス %d、雑兵 %d、魔道士 %d、重装砕きの槍兵 %d、突撃 %d/%d",
				west, bosses, rabble, mages, armorBreakers, charge, len(m.Enemies))
		}
		if total := len(m.Enemies) + len(m.Reinforcements); total > 39 || len(m.Events) != 0 {
			t.Fatalf("初期敵とターン増援の合計 %d、出来事 %d", total, len(m.Events))
		}
		chapter, err := core.NewCampaignAt(cat, core.Withdraw, "ch02")
		if err != nil {
			t.Fatal(err)
		}
		sortie, _, err := chapter.StartBattle([]int{0}, 1)
		if err != nil {
			t.Fatal(err)
		}
		// 残りの出撃枠が空いた状態で、全初期敵の移動と射程がどの枠にも届かないことを確かめる。
		slots := map[tactics.Pos]bool{}
		for _, slot := range m.Slots {
			slots[tactics.Pos{X: slot.X, Y: slot.Y}] = true
		}
		b := sortie.Battle
		for i, u := range b.Units() {
			if u.Side != tactics.Enemy {
				continue
			}
			for from := range b.Reachable(i) {
				for _, target := range b.AttackRange(i, from) {
					if slots[target] {
						t.Fatalf("敵 %s（%v）が %v から出撃枠 %v を攻撃できる", u.Name, u.Pos, from, target)
					}
				}
			}
		}
		// 南東の追撃隊は HP8 の剣士 3 体。北岸の 3 体は従来の兵。
		wantReinforcements := map[tactics.Pos]struct {
			turn  int
			class string
		}{
			{X: 16, Y: 13}: {3, "swordsman"},
			{X: 15, Y: 14}: {3, "swordsman"},
			{X: 15, Y: 15}: {3, "swordsman"},
			{X: 2, Y: 2}:   {4, "bandit"},
			{X: 15, Y: 2}:  {4, "bowman"},
			{X: 14, Y: 2}:  {4, "spearman"},
		}
		for _, e := range m.Reinforcements {
			pos := tactics.Pos{X: e.X, Y: e.Y}
			want, ok := wantReinforcements[pos]
			if !ok || e.Turn != want.turn || e.Class != want.class || e.AI != "charge" {
				t.Fatalf("増援の位置・出現時機・兵種: %+v", e)
			}
			class, _ := cat.Class(e.Class)
			hp := class.Base.HP + e.Bonus.HP
			if e.Class == "swordsman" && hp != 8 {
				t.Fatalf("南東の増援 %v（%s）の HP が想定外: %d", pos, e.Class, hp)
			}
			delete(wantReinforcements, pos)
		}
		if len(wantReinforcements) != 0 {
			t.Fatalf("増援が不足: %v", wantReinforcements)
		}
		ch := cat.Chapters()[1]
		if len(ch.Joins) != 1 || ch.Joins[0] != "haru" {
			t.Fatal(ch.Joins)
		}
	})
	t.Run("TC-DES-NG-06-15 2章の爆弾を使わない自動試遊", func(t *testing.T) {
		const seeds = 20
		wins := 0
		for seed := uint64(1); seed <= seeds; seed++ {
			c, err := core.NewCampaignAt(cat, core.Withdraw, "ch02")
			if err != nil {
				t.Fatal(err)
			}
			s, ids, err := autoCampaignBattle(c, seed, 6)
			if err != nil {
				t.Fatal(err)
			}
			if r := autoPlay(s.Battle, ids, it09ChapterTwoPlan(), 40); r.Result == tactics.Won {
				wins++
			}
		}
		t.Logf("爆弾を使わない既存の打ち手: %d/%d 勝", wins, seeds)
		if wins > 5 {
			t.Fatalf("爆弾なしは 5 勝以下のはず: %d/%d 勝", wins, seeds)
		}
	})
	t.Run("TC-DES-NG-06-15 2章の爆弾を使う自動試遊", func(t *testing.T) {
		c, err := core.NewCampaignAt(cat, core.Withdraw, "ch02")
		if err != nil {
			t.Fatal(err)
		}
		s, ids, err := autoCampaignBattle(c, 1, 6)
		if err != nil {
			t.Fatal(err)
		}
		west := map[int]bool{}
		for i, u := range s.Battle.Units() {
			if _, ok := westSoldiers[u.Pos]; ok && u.Side == tactics.Enemy {
				west[i] = true
			}
		}
		if len(west) != len(westSoldiers) {
			t.Fatalf("西の先遣隊: %d 体", len(west))
		}
		largeBomb, _ := cat.Item("bomb_large")
		plan := it09ChapterTwoPlan()
		swept := false
		plan.Observe = func(events []tactics.Event) {
			if s.Battle.Turn != 2 {
				return
			}
			// 1 回の大きな爆弾の行動で、初期配置から特定した先遣隊全員が倒れる。
			large, fallen := false, 0
			for _, event := range events {
				switch event.Kind {
				case tactics.EventBlast:
					large = event.Item == largeBomb.Name
				case tactics.EventFall:
					if large && west[event.Unit] {
						fallen++
					}
				}
			}
			swept = swept || fallen == len(west)
		}
		plan.OnRewind = func(turn int) {
			if turn <= 2 {
				swept = false
			}
		}
		r := smartPlay(s.Battle, ids, plan, it09MeasureFeatures(true), 40)
		if !swept || r.Result != tactics.Won {
			t.Fatalf("2 ターン目に西の先遣隊を大きな爆弾で一掃して勝つ: 一掃 %v、%v", swept, r)
		}
	})
}
