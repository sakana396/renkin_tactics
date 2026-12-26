package core_test

import (
	"slices"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 期待値は 2 章の制作記録の配置と数値から数える（DES-NG-06）。
func TestAlchemyChapterTwo(t *testing.T) {
	cat := alchemyCatalog(t)
	westWeapons := map[tactics.Pos]string{
		{X: 3, Y: 11}: "iron_sword",
		{X: 2, Y: 9}:  "iron_sword",
		{X: 2, Y: 10}: "iron_sword",
		{X: 1, Y: 10}: "armor_breaker",
		{X: 1, Y: 11}: "iron_sword",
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
		// 西の先遣隊は見習いの火力では一手ずつ倒しにくく、大きな爆弾なら HP12 を一掃できる。
		// 北岸の雑兵は HP8 なので、小さな爆弾でまとめて倒せる（制作記録 1 章）。
		bosses, charge, rabble, mages, west := 0, 0, 0, 0, 0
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
			if weapon, ok := westWeapons[pos]; ok {
				west++
				if !slices.Equal(e.Weapons, []string{weapon}) || hp != 12 || e.AI != "charge" {
					t.Fatalf("西の先遣隊 %v: 武器 %s、HP %d、思考 %s", pos, e.Weapons, hp, e.AI)
				}
			}
			switch e.Class {
			case "rabble":
				rabble++
				if hp != 8 || e.Y >= 8 || !slices.Equal(e.Weapons, []string{"crude_sword"}) {
					t.Fatalf("北岸の雑兵 %v: HP %d、武器 %s", pos, hp, e.Weapons)
				}
			case "mage":
				mages++
				if !slices.Equal(e.Weapons, []string{"fire"}) {
					t.Fatalf("魔道士 %v: 武器 %s", pos, e.Weapons)
				}
			}
		}
		if west != len(westWeapons) || bosses != 1 || rabble != 8 || mages != 1 || len(m.Enemies) != 23 || charge != 12 || charge*5 < len(m.Enemies)*2 {
			t.Fatalf("西の先遣隊 %d、ボス %d、雑兵 %d、魔道士 %d、突撃 %d/%d",
				west, bosses, rabble, mages, charge, len(m.Enemies))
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
		// 南東の追撃隊 6 体は小さな爆弾で倒せる HP8、4 ターン目の北岸 3 体は従来の兵。
		wantReinforcements := map[tactics.Pos]struct {
			turn  int
			class string
		}{
			{X: 16, Y: 13}: {3, "swordsman"},
			{X: 16, Y: 14}: {3, "rabble"},
			{X: 15, Y: 14}: {3, "swordsman"},
			{X: 16, Y: 15}: {3, "rabble"},
			{X: 15, Y: 15}: {3, "swordsman"},
			{X: 16, Y: 16}: {3, "rabble"},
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
			if e.Turn == 3 && class.Base.HP+e.Bonus.HP != 8 {
				t.Fatalf("南東の増援 %v の HP は 8 のはず", pos)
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
			if _, ok := westWeapons[u.Pos]; ok && u.Side == tactics.Enemy {
				west[i] = true
			}
		}
		if len(west) != len(westWeapons) {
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
