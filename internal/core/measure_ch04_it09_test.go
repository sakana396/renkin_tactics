package core_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

// measureCh04 は、4 章を seed first〜last で遊び、道具なし・爆弾ありの勝ち数を返す（DES-NG-23）。
// without のキャラは出撃させない。seed ごとの戦闘は独立なので並べて流す（結果は流す順番によらない）。
func measureCh04(t *testing.T, cat *defs.Catalog, plan autoPlan, without string, first, last int) (wins [2]int) {
	t.Helper()
	for mode, bomb := range []bool{false, true} {
		results := make([]autoResult, last-first+1)
		operated := make([]string, last-first+1)
		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup
		for k := range results {
			// 出撃の準備は t.Fatal を使うので、この goroutine で行う。
			_, s, ids := ch04Start(t, cat, uint64(first+k), without)
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				results[k] = smartPlay(s.Battle, ids, plan, ch04Features(bomb), 40)
				for _, h := range s.Battle.History() {
					if h.Action == tactics.Operate {
						operated[k] += fmt.Sprintf(" T%d%s:%s", h.Turn, h.FixtureName, ids[h.Unit])
					}
				}
			}()
		}
		wg.Wait()
		timeouts := 0
		for k, r := range results {
			switch r.Result {
			case tactics.Won:
				wins[mode]++
			case tactics.Ongoing:
				timeouts++
			}
			t.Logf("bomb=%v seed=%d result=%v turns=%d fallen=%d %v bombs=%d bombkills=%d%s", bomb, first+k, r.Result, r.Turns, len(r.Fallen), r.Fallen, r.BombUses, r.BombKills, operated[k])
		}
		t.Logf("bomb=%v wins=%d/%d timeouts=%d", bomb, wins[mode], len(results), timeouts)
	}
	return wins
}

// TestIT09MeasureCh04 は 4 章を測る（TC-DES-NG-23-21・22、DES-NG-23）。
func TestIT09MeasureCh04(t *testing.T) {
	if os.Getenv("RENKIN_IT09_MEASURE") == "" {
		t.Skip("RENKIN_IT09_MEASURE を指定して実行")
	}
	cat := alchemyCatalog(t)
	t.Run("TC-DES-NG-23-21 seed 1〜20 で、道具なし 5 勝以下・爆弾あり 15 勝以上", func(t *testing.T) {
		wins := measureCh04(t, cat, ch04Plan(), "", 1, 20)
		if wins[0] > 5 || wins[1] < 15 {
			t.Errorf("道具なし %d/20、爆弾あり %d/20（基準は 5 以下・15 以上）", wins[0], wins[1])
		}
	})
	t.Run("TC-DES-NG-23-22 参考の測定（seed 21〜60、西の路地、早く開ける、ナジラなし）", func(t *testing.T) {
		if os.Getenv("RENKIN_IT09_REFERENCE") == "" {
			t.Skip("RENKIN_IT09_REFERENCE を指定して実行")
		}
		side := ch04Plan()
		side.Routes = [][]tactics.Pos{{{X: 3, Y: 12}, {X: 2, Y: 5}, {X: 4, Y: 2}}}
		side.Fixtures = []fixtureStep{{ID: "side_gate"}, {ID: "house_door", Step: 1}}
		early := ch04Plan()
		early.Fixtures = []fixtureStep{{ID: "inner_gate", Rush: true}}
		for _, tc := range []struct {
			name        string
			plan        autoPlan
			without     string
			first, last int
		}{
			{"seed 21〜60", ch04Plan(), "", 21, 60},
			{"西の路地から入る", side, "", 1, 20},
			{"隊がそろう前に開ける", early, "", 1, 20},
			{"ナジラなし", ch04Plan(), "nazira", 1, 20},
			{"ナジラなしで西の路地から入る", side, "nazira", 1, 20},
		} {
			t.Run(tc.name, func(t *testing.T) { measureCh04(t, cat, tc.plan, tc.without, tc.first, tc.last) })
		}
	})
}

// 新規から 5 章の終わりまでを通す（5 章は #255 で足した）。1〜4 章の地図が変わっても壊れにくいよう、各章は勝てる seed を 1 つ探して進む。
func TestAlchemyCampaignCh04(t *testing.T) {
	t.Run("TC-DES-NG-06-27 新作を新規から 5 章の終わりまで通して完結する", func(t *testing.T) {
		cat := alchemyCatalog(t)
		c, err := core.NewCampaign(cat, core.Withdraw)
		if err != nil {
			t.Fatal(err)
		}
		order := []string{"dain", "tori", "nemu", "aoi", "haru"}
		plans := map[string]autoPlan{
			"ch01": {Order: order, Routes: [][]tactics.Pos{{{X: 8, Y: 12}, {X: 8, Y: 8}, {X: 8, Y: 5}}}},
			"ch02": {Order: order, Routes: [][]tactics.Pos{{{X: 4, Y: 10}, {X: 4, Y: 7}, {X: 8, Y: 3}}}},
			"ch03": {Order: order, Routes: [][]tactics.Pos{{{X: 8, Y: 10}, {X: 8, Y: 6}, {X: 8, Y: 3}}}},
			"ch04": ch04Plan(),
			"ch05": ch05Plan(),
		}
		has := func(id string) bool {
			return slices.ContainsFunc(c.Roster, func(m core.Member) bool { return m.Character == id })
		}
		for i, ch := range cat.Chapters() {
			if c.Chapter != i || c.Cleared {
				t.Fatalf("%s の前: 章 %d 完結 %v", ch.ID, c.Chapter, c.Cleared)
			}
			if has("haru") != (i >= 1) || has("nazira") != (i >= 3) {
				t.Fatalf("%s の名簿: ハル %v・ナジラ %v", ch.ID, has("haru"), has("nazira"))
			}
			if i > 0 {
				// 章の前の準備。使った爆弾を、材料と手持ちの枠がある分だけ作って主人公に持たせる。
				for _, id := range []string{"bomb_large", "bomb_small"} {
					if c.Craft(id) == nil {
						_ = c.TakeItem(0, id)
					}
				}
			}
			var won *core.Sortie
			for seed := uint64(1); seed <= 20 && won == nil; seed++ {
				s, ids, err := autoCampaignBattle(c, seed, 6)
				if err != nil {
					t.Fatal(err)
				}
				f := ch04Features(true)
				f.Guard = ch.ID == "ch05"
				r := smartPlay(s.Battle, ids, plans[ch.ID], f, 40)
				t.Logf("%s seed %d: %v %d ターン", ch.ID, seed, r.Result, r.Turns)
				if r.Result == tactics.Won {
					won = s
				}
			}
			if won == nil {
				t.Fatalf("%s: seed 1〜20 で勝てない", ch.ID)
			}
			summary, err := c.FinishChapter(won)
			if err != nil {
				t.Fatal(err)
			}
			last := ch.ID == "ch05"
			if summary.Chapter != ch.ID || summary.Cleared != last || c.Cleared != last {
				t.Fatalf("%s の結果: %+v", ch.ID, summary)
			}
		}
		var names []string
		for _, m := range c.Roster {
			names = append(names, m.Character)
		}
		if got := strings.Join(names, ","); got != "aoi,dain,tori,nemu,haru,nazira" {
			t.Errorf("5 章のあとの名簿 %s", got)
		}
	})
}
