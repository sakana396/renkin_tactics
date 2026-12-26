package core_test

import (
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

// measureCh05 は、5 章を seed first〜last で遊び、道具なし・爆弾ありの勝ち数を返す（DES-NG-23）。
// without のキャラは出撃させない。seed ごとの戦闘は独立なので並べて流す（結果は流す順番によらない）。
func measureCh05(t *testing.T, cat *defs.Catalog, plan autoPlan, without string, first, last int) (wins [2]int) {
	t.Helper()
	return measureCh05Play(t, cat, without, first, last, func(s *core.Sortie, ids []string, bomb bool) autoResult {
		return smartPlay(s.Battle, ids, plan, ch05Features(bomb), 40)
	})
}

// ch05EastFirst は、東の坂道の下へ先に出て 13 ターン目まで東の隊を片付け、そのあと基準の作戦に戻る（最大 60 ターン）。
func ch05EastFirst(s *core.Sortie, ids []string, bomb bool) autoResult {
	f := ch05Features(bomb)
	f.Fixtures = false
	east := autoPlan{Order: ch05Plan().Order, Routes: [][]tactics.Pos{{{X: 14, Y: 12}, {X: 17, Y: 10}, {X: 17, Y: 7}, {X: 17, Y: 3}}}}
	r := smartPlay(s.Battle, ids, east, f, 13)
	if r.Result != tactics.Ongoing {
		return r
	}
	next := smartPlay(s.Battle, ids, ch05Plan(), ch05Features(bomb), 60)
	next.Rewinds += r.Rewinds
	next.BombUses += r.BombUses
	next.BombKills += r.BombKills
	return next
}

// measureCh05Play は、道具なし・爆弾ありのそれぞれを play で遊び、勝ち数を返す。
func measureCh05Play(t *testing.T, cat *defs.Catalog, without string, first, last int, play func(s *core.Sortie, ids []string, bomb bool) autoResult) (wins [2]int) {
	t.Helper()
	for mode, bomb := range []bool{false, true} {
		results := make([]autoResult, last-first+1)
		repaired := make([]string, last-first+1)
		lordFell := make([]bool, last-first+1)
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for k := range results {
			// 出撃の準備は t.Fatal を使うので、この goroutine で行う。
			s, ids := ch05Start(t, cat, uint64(first+k), without)
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				results[k] = play(s, ids, bomb)
				for _, h := range s.Battle.History() {
					if h.Action == tactics.Operate && h.Side == tactics.Player {
						repaired[k] += fmt.Sprintf(" T%d", h.Turn)
					}
				}
				for _, u := range s.Battle.Units() {
					lordFell[k] = lordFell[k] || u.Lord && !u.Alive
				}
			}()
		}
		wg.Wait()
		timeouts, fallen, lords := 0, 0, 0
		for k, r := range results {
			switch r.Result {
			case tactics.Won:
				wins[mode]++
			case tactics.Ongoing:
				timeouts++
			}
			fallen += len(r.Fallen)
			if lordFell[k] {
				lords++
			}
			t.Logf("bomb=%v seed=%d result=%v turns=%d fallen=%d %v lord=%v rewinds=%d bombs=%d bombkills=%d repair=%s", bomb, first+k, r.Result, r.Turns, len(r.Fallen), r.Fallen, lordFell[k], r.Rewinds, r.BombUses, r.BombKills, repaired[k])
		}
		t.Logf("bomb=%v wins=%d/%d timeouts=%d fallen=%.1f lordfell=%d", bomb, wins[mode], len(results), timeouts, float64(fallen)/float64(len(results)), lords)
	}
	return wins
}

// TestIT10MeasureCh05 は 5 章を測る（TC-DES-NG-23-45・46、DES-NG-23）。
// RENKIN_IT10_SEEDS（例 "21-40"）で seed の範囲を替えると、分けて同時に流せる。そのときは合否を判定しない。
func TestIT10MeasureCh05(t *testing.T) {
	if os.Getenv("RENKIN_IT10_MEASURE") != "1" {
		t.Skip("RENKIN_IT10_MEASURE=1 を指定して実行")
	}
	cat := alchemyCatalog(t)
	first, last := 1, 20
	split := os.Getenv("RENKIN_IT10_SEEDS")
	if split != "" {
		if _, err := fmt.Sscanf(split, "%d-%d", &first, &last); err != nil || first < 1 || last < first {
			t.Fatalf("RENKIN_IT10_SEEDS=%q", split)
		}
	}
	t.Run("TC-DES-NG-23-45 seed 1〜20 で、道具なし 5 勝以下・爆弾あり 15 勝以上", func(t *testing.T) {
		wins := measureCh05(t, cat, ch05Plan(), "", first, last)
		if split == "" && (wins[0] > 5 || wins[1] < 15) {
			t.Errorf("道具なし %d/20、爆弾あり %d/20（基準は 5 以下・15 以上）", wins[0], wins[1])
		}
	})
	t.Run("TC-DES-NG-23-46 参考の測定（直し始めるターン、片付けてから直す、東へ先に出る、軽歩兵なし）", func(t *testing.T) {
		if os.Getenv("RENKIN_IT10_REFERENCE") == "" {
			t.Skip("RENKIN_IT10_REFERENCE を指定して実行")
		}
		timing := func(step fixtureStep) autoPlan {
			p := ch05Plan()
			step.ID, step.Stand = "road_gate", true
			p.Fixtures = []fixtureStep{step}
			return p
		}
		for _, tc := range []struct {
			name, without string
			plan          autoPlan
		}{
			{"2 ターン目から直し始める", "", timing(fixtureStep{From: 2})},
			{"3 ターン目から直し始める", "", timing(fixtureStep{From: 3})},
			{"5 ターン目から直し始める", "", timing(fixtureStep{From: 5})},
			{"7 ターン目から直し始める", "", timing(fixtureStep{From: 7})},
			{"寄せてくる敵を片付けてから直す", "", timing(fixtureStep{Clear: true})},
			{"軽歩兵なし", "nazira", ch05Plan()},
		} {
			t.Run(tc.name, func(t *testing.T) { measureCh05(t, cat, tc.plan, tc.without, first, last) })
		}
		t.Run("東へ先に出る", func(t *testing.T) {
			measureCh05Play(t, cat, "", first, last, ch05EastFirst)
		})
	})
}
