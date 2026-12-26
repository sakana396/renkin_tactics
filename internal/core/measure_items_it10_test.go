package core_test

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

// it10Hand は、章の前の準備で持たせる粘着瓶・剛力薬（キャラと品）。直接始めた章の在庫（前の章の報酬）を全部配る。
// 粘着瓶の 1 個目は届け上手のハル（空き枠 1）、残りは前に出ないネム（空き枠 3）。1 章は在庫がなく手に入らないので、
// 仮に 1 個ずつを在庫に足してから配る（本体のゲームでは起きない条件）。
var it10Hand = map[string][][2]string{
	"ch01": {{"nemu", "snare_bottle"}, {"nemu", "tonic_power"}},
	"ch02": {{"haru", "snare_bottle"}, {"nemu", "tonic_power"}},
	"ch03": {{"haru", "snare_bottle"}, {"nemu", "snare_bottle"}, {"nemu", "tonic_power"}, {"nemu", "tonic_power"}},
	"ch04": {{"haru", "snare_bottle"}, {"nemu", "snare_bottle"}, {"nemu", "tonic_power"}, {"nemu", "tonic_power"}},
}

// it10Prepare は it10Hand のとおりに在庫から手持ちへ移す。
func it10Prepare(t *testing.T, c *core.Campaign, chapter string) {
	t.Helper()
	if chapter == "ch01" {
		c.Stock = append(c.Stock, defs.ItemCount{Item: "tonic_power", Count: 1}, defs.ItemCount{Item: "snare_bottle", Count: 1})
	}
	for _, h := range it10Hand[chapter] {
		for k, m := range c.Roster {
			if m.Character == h[0] {
				if err := c.TakeItem(k, h[1]); err != nil {
					t.Fatalf("%s %v: %v", chapter, h, err)
				}
			}
		}
	}
	for _, s := range c.Stock {
		if (s.Item == "tonic_power" || s.Item == "snare_bottle") && s.Count > 0 {
			t.Fatalf("%s: 配り残し %+v", chapter, s)
		}
	}
}

// TestIT10MeasureItems は、粘着瓶・剛力薬を使う打ち手を 1〜4 章で測る（TC-DES-NG-23-40、DES-NG-23）。合否の基準はない。
// RENKIN_IT10_SEEDS（例 "1-60"）で seed の範囲、RENKIN_IT10_SCENES で使った場面を出す。
// RENKIN_IT10_SNARE_GAIN・RENKIN_IT10_TONIC_KILLS で、使う下限（snareGain・tonicKills）を替えて比べる。
func TestIT10MeasureItems(t *testing.T) {
	if os.Getenv("RENKIN_IT10_MEASURE") == "" {
		t.Skip("RENKIN_IT10_MEASURE を指定して実行")
	}
	first, last := uint64(1), uint64(20)
	if v := os.Getenv("RENKIN_IT10_SEEDS"); v != "" {
		if _, err := fmt.Sscanf(v, "%d-%d", &first, &last); err != nil || first < 1 || last < first {
			t.Fatalf("RENKIN_IT10_SEEDS=%q", v)
		}
	}
	for name, limit := range map[string]*float64{"RENKIN_IT10_SNARE_GAIN": &snareGain, "RENKIN_IT10_TONIC_KILLS": &tonicKills} {
		if v := os.Getenv(name); v != "" {
			old := *limit
			if _, err := fmt.Sscan(v, limit); err != nil {
				t.Fatalf("%s=%q", name, v)
			}
			defer func() { *limit = old }()
		}
	}
	scenes := os.Getenv("RENKIN_IT10_SCENES") != ""
	cat := alchemyCatalog(t)
	plans := map[string]autoPlan{
		"ch01": it09MeasurePlan([]tactics.Pos{{X: 8, Y: 12}, {X: 8, Y: 8}, {X: 8, Y: 5}}),
		"ch02": it09ChapterTwoPlan(),
		"ch03": it09MeasurePlan([]tactics.Pos{{X: 8, Y: 10}, {X: 8, Y: 6}, {X: 8, Y: 3}}),
		"ch04": ch04Plan(),
	}
	for _, chapter := range []string{"ch01", "ch02", "ch03", "ch04"} {
		for _, mode := range []struct {
			name               string
			bomb, snare, tonic bool
		}{
			{"爆弾だけ", true, false, false},
			{"爆弾＋粘着瓶", true, true, false},
			{"爆弾＋剛力薬", true, false, true},
			{"爆弾＋粘着瓶＋剛力薬", true, true, true},
			// 対照: 道具を持つ仲間を後に動かす（nextMover）だけで、道具は使わない。かっこの道具の持ち手を後に動かす。
			{"爆弾＋順番だけ（粘着瓶）", true, true, false},
			{"爆弾＋順番だけ（剛力薬）", true, false, true},
			{"爆弾＋順番だけ（両方）", true, true, true},
			{"順番だけ（両方）", false, true, true},
			{"道具なし", false, false, false},
			{"粘着瓶＋剛力薬", false, true, true},
		} {
			t.Run("TC-DES-NG-23-40 "+chapter+" "+mode.name, func(t *testing.T) {
				if strings.Contains(mode.name, "順番だけ") {
					cost := itemCost
					itemCost = math.Inf(1)
					defer func() { itemCost = cost }()
				}
				results := make([]autoResult, last-first+1)
				t.Run("seeds", func(t *testing.T) {
					for seed := first; seed <= last; seed++ {
						t.Run(fmt.Sprintf("seed%02d", seed), func(t *testing.T) {
							t.Parallel()
							c, err := core.NewCampaignAt(cat, core.Withdraw, chapter)
							if err != nil {
								t.Fatal(err)
							}
							it10Prepare(t, c, chapter)
							s, ids, err := autoCampaignBattle(c, seed, 6)
							if err != nil {
								t.Fatal(err)
							}
							f := it09MeasureFeatures(mode.bomb)
							if chapter == "ch04" {
								f = ch04Features(mode.bomb)
							}
							f.Snare, f.Tonic = mode.snare, mode.tonic
							results[seed-first] = smartPlay(s.Battle, ids, plans[chapter], f, 40)
						})
					}
				})
				wins, timeouts, fallen, turns, rewinds, bombs := 0, 0, 0, 0, 0, 0
				var snares, quiet, blocked, fell, tonics, hits, kills int
				var won strings.Builder
				for k, r := range results {
					mark := "L"
					switch r.Result {
					case tactics.Won:
						wins++
						turns += r.Turns
						mark = "W"
					case tactics.Ongoing:
						timeouts++
						mark = "T"
					}
					won.WriteString(mark)
					fallen += len(r.Fallen)
					rewinds += r.Rewinds
					bombs += r.BombUses
					for _, u := range r.ItemUses {
						if u.Effect == "snare" {
							snares++
							switch {
							case u.Fell:
								fell++
							case !u.Attacked:
								quiet++
								if u.Free && !u.Fixed {
									blocked++
								}
							}
						} else {
							tonics++
							hits += u.Hits
							kills += u.Kills
						}
						if scenes {
							t.Logf("seed=%d %s %v", first+uint64(k), mark, u)
						}
					}
				}
				t.Logf("SUM %s %s seed%d-%d wins=%d timeouts=%d fallen=%d winturns=%.1f rewinds=%d bombs=%d snares=%d(効果中に撃破%d・攻撃せず%d・防いだ見込み%d) tonics=%d(命中%d・撃破%d) %s",
					chapter, mode.name, first, last, wins, timeouts, fallen, float64(turns)/float64(max(1, wins)), rewinds, bombs, snares, fell, quiet, blocked, tonics, hits, kills, won.String())
			})
		}
	}
}
