package core_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// TestIT09Measure は手直し前後の比較用の試遊（DES-NG-23 案）。
// TC-DES-NG-23-01 は制作記録の進路、02 は 3 章だけ進路と隊分けを変えた試案、03 は制作記録の進路で工夫 Bait と HealItems（E-173）を足した打ち手、09 は 03 に爆弾を足した打ち手。
func TestIT09Measure(t *testing.T) {
	for _, tc := range []struct {
		id                  string
		revised, bait, bomb bool
	}{{"TC-DES-NG-23-01", false, false, false}, {"TC-DES-NG-23-02", true, false, false}, {"TC-DES-NG-23-03", false, true, false}, {"TC-DES-NG-23-09", false, true, true}} {
		revised := tc.revised
		t.Run(tc.id, func(t *testing.T) {
			if os.Getenv("RENKIN_IT09_MEASURE") == "" {
				t.Skip("RENKIN_IT09_MEASURE を指定して実行")
			}
			cat := alchemyCatalog(t)
			routes := [][]tactics.Pos{{{X: 8, Y: 12}, {X: 8, Y: 8}, {X: 8, Y: 5}}, {{X: 4, Y: 10}, {X: 4, Y: 7}, {X: 8, Y: 3}}, {{X: 8, Y: 10}, {X: 8, Y: 6}, {X: 8, Y: 3}}}
			if revised {
				routes[2] = []tactics.Pos{{X: 12, Y: 2}}
			}
			for i, route := range routes {
				t.Run(fmt.Sprintf("ch%02d", i+1), func(t *testing.T) {
					wins, timeouts, measured := 0, 0, 0
					for seed := uint64(1); seed <= 20; seed++ {
						c, err := core.NewCampaignAt(cat, core.Withdraw, fmt.Sprintf("ch%02d", i+1))
						if err != nil {
							t.Fatal(err)
						}
						s, ids, err := autoCampaignBattle(c, seed, 6)
						if err != nil {
							t.Fatal(err)
						}
						f := smartAll
						f.Hold = false
						f.Bait = tc.bait
						f.Bomb = tc.bomb
						// 釣り役入りの打ち手（03・09）は、薬の選び方も正す（E-173）。01・02 は前の記録のまま。
						f.HealItems = tc.bait
						plan := it09MeasurePlan(route)
						if revised && i == 2 {
							plan.Groups = map[string]int{"dain": 0, "tori": 1, "nemu": 2, "aoi": 3, "haru": 4}
							plan.Routes = [][]tactics.Pos{route, route, route, route, route}
						}
						if tc.bomb && os.Getenv("RENKIN_IT09_SCENES") != "" {
							autoLog = func(line string) {
								if strings.Contains(line, "爆弾") {
									t.Logf("seed=%d %s", seed, line)
								}
							}
						}
						r := smartPlay(s.Battle, ids, plan, f, 40)
						if tc.bomb && os.Getenv("RENKIN_IT09_SCENES") != "" {
							autoLog = nil
						}
						measured++
						switch r.Result {
						case tactics.Won:
							wins++
						case tactics.Ongoing:
							timeouts++
						}
						t.Logf("seed=%d result=%v turns=%d fallen=%d %v bombs=%d bombkills=%d", seed, r.Result, r.Turns, len(r.Fallen), r.Fallen, r.BombUses, r.BombKills)
					}
					if measured != 20 {
						t.Fatalf("測定数=%d、期待20", measured)
					}
					t.Logf("wins=%d/20 timeouts=%d", wins, timeouts)
				})
			}
		})
	}
}

// TestIT09MeasureCh01 は手直し後の 1 章を測る（TC-DES-NG-23-18、DES-NG-23）。
func TestIT09MeasureCh01(t *testing.T) {
	judgeIT09Chapter(t, "TC-DES-NG-23-18", "ch01", it09MeasurePlan([]tactics.Pos{{X: 8, Y: 12}, {X: 8, Y: 8}, {X: 8, Y: 5}}))
}

// TestIT09MeasureCh02 は手直し後の 2 章を測る（TC-DES-NG-23-19、DES-NG-23）。
func TestIT09MeasureCh02(t *testing.T) {
	judgeIT09Chapter(t, "TC-DES-NG-23-19", "ch02", it09ChapterTwoPlan())
}

// TestIT09MeasureCh03 は手直し後の 3 章を測る（TC-DES-NG-23-20、DES-NG-23）。
func TestIT09MeasureCh03(t *testing.T) {
	judgeIT09Chapter(t, "TC-DES-NG-23-20", "ch03", it09MeasurePlan([]tactics.Pos{{X: 8, Y: 10}, {X: 8, Y: 6}, {X: 8, Y: 3}}))
}

// judgeIT09Chapter は seed 1〜20 を測り、道具なし 5 勝以下・爆弾あり 15 勝以上を外れたら失敗させる（DES-NG-23）。
// RENKIN_IT09_SEEDS（例 "21-60"）で seed の範囲を替えたときは参考の測定で、合否を判定しない。
func judgeIT09Chapter(t *testing.T, id, chapter string, plan autoPlan) {
	t.Helper()
	if os.Getenv("RENKIN_IT09_MEASURE") != "1" {
		t.Skip("RENKIN_IT09_MEASURE=1 を指定して実行")
	}
	if v := os.Getenv("RENKIN_IT09_SEEDS"); v != "" {
		var first, last uint64
		if _, err := fmt.Sscanf(v, "%d-%d", &first, &last); err != nil || first < 1 || last < first {
			t.Fatalf("RENKIN_IT09_SEEDS=%q", v)
		}
		measureIT09Chapter(t, id, chapter, plan, first, last)
		return
	}
	wins := measureIT09Chapter(t, id, chapter, plan, 1, 20)
	if wins[0] > 5 || wins[1] < 15 {
		t.Errorf("道具なし %d/20、爆弾あり %d/20（基準は 5 以下・15 以上）", wins[0], wins[1])
	}
}

// it09ChapterTwoPlan は反復 8 の 2 章の制作記録と同じ行動順・進路を返す（DES-NG-23）。
func it09ChapterTwoPlan() autoPlan {
	return it09MeasurePlan([]tactics.Pos{{X: 4, Y: 10}, {X: 4, Y: 7}, {X: 8, Y: 3}})
}

func it09MeasurePlan(route []tactics.Pos) autoPlan {
	return autoPlan{Order: []string{"dain", "tori", "nemu", "aoi", "haru"}, Routes: [][]tactics.Pos{route}}
}

// it09MeasureFeatures は TC-DES-NG-23-03・09 の打ち手の条件を返す。
func it09MeasureFeatures(bomb bool) smartFeatures {
	f := smartAll
	f.Hold = false
	f.Bait = true
	f.HealItems = true
	f.Bomb = bomb
	return f
}

// measureIT09Chapter は手直し後の章を、道具なし（TC-DES-NG-23-03 の条件）と爆弾あり（TC-DES-NG-23-09 の条件）で firstSeed〜lastSeed まで測り、勝ち数を返す（DES-NG-23）。
// seed ごとのサブテストは並列に流す。RENKIN_IT09_SCENES を指定すると、爆弾の場面を順に出す（並列にしない）。
func measureIT09Chapter(t *testing.T, id, chapter string, plan autoPlan, firstSeed, lastSeed uint64) [2]int {
	t.Helper()
	scenes := os.Getenv("RENKIN_IT09_SCENES") != ""
	cat := alchemyCatalog(t)
	var winsByMode [2]int
	for i, mode := range []struct {
		name string
		bomb bool
	}{{id + " 道具なし", false}, {id + " 爆弾あり", true}} {
		mode := mode
		t.Run(mode.name, func(t *testing.T) {
			results := make([]autoResult, lastSeed-firstSeed+1)
			t.Run("seeds", func(t *testing.T) {
				for seed := firstSeed; seed <= lastSeed; seed++ {
					seed := seed
					t.Run(fmt.Sprintf("seed%02d", seed), func(t *testing.T) {
						if !scenes {
							t.Parallel()
						}
						c, err := core.NewCampaignAt(cat, core.Withdraw, chapter)
						if err != nil {
							t.Fatal(err)
						}
						s, ids, err := autoCampaignBattle(c, seed, 6)
						if err != nil {
							t.Fatal(err)
						}
						f := it09MeasureFeatures(mode.bomb)
						if mode.bomb && scenes {
							autoLog = func(line string) {
								if strings.Contains(line, "爆弾") {
									t.Logf("seed=%d %s", seed, line)
								}
							}
						}
						r := smartPlay(s.Battle, ids, plan, f, 40)
						if mode.bomb && scenes {
							autoLog = nil
						}
						results[seed-firstSeed] = r
						t.Logf("seed=%d result=%v turns=%d fallen=%d %v bombs=%d bombkills=%d", seed, r.Result, r.Turns, len(r.Fallen), r.Fallen, r.BombUses, r.BombKills)
					})
				}
			})
			wins, timeouts := 0, 0
			for _, result := range results {
				switch result.Result {
				case tactics.Won:
					wins++
				case tactics.Ongoing:
					timeouts++
				}
			}
			t.Logf("wins=%d/%d timeouts=%d", wins, len(results), timeouts)
			winsByMode[i] = wins
		})
	}
	return winsByMode
}
