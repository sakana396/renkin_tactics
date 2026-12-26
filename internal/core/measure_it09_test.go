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
						plan := autoPlan{Order: []string{"dain", "tori", "nemu", "aoi", "haru"}, Routes: [][]tactics.Pos{route}}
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

// TestIT09MeasureCh01 は手直し後の 1 章を、道具なし（TC-DES-NG-23-03 の条件）と爆弾あり（TC-DES-NG-23-09 の条件）で 20 seed ずつ測る（TC-DES-NG-23-18、DES-NG-23）。
// seed 1〜20 では、道具なし 5 勝以下・爆弾あり 15 勝以上でなければ失敗する。
// seed ごとのサブテストは並列に流す。RENKIN_IT09_SCENES を指定すると、爆弾の場面を順に出す（並列にしない）。
// RENKIN_IT09_SEEDS="21-60" のように指定すると、別の seed を参考に測る（合否は判定しない）。
func TestIT09MeasureCh01(t *testing.T) {
	if os.Getenv("RENKIN_IT09_MEASURE") == "" {
		t.Skip("RENKIN_IT09_MEASURE を指定して実行")
	}
	scenes := os.Getenv("RENKIN_IT09_SCENES") != ""
	from, to := uint64(1), uint64(20)
	if v := os.Getenv("RENKIN_IT09_SEEDS"); v != "" {
		if _, err := fmt.Sscanf(v, "%d-%d", &from, &to); err != nil || from < 1 || to < from {
			t.Fatalf("RENKIN_IT09_SEEDS=%q は 開始-終了 の形にする", v)
		}
	}
	judge := from == 1 && to == 20
	cat := alchemyCatalog(t)
	route := []tactics.Pos{{X: 8, Y: 12}, {X: 8, Y: 8}, {X: 8, Y: 5}}
	for _, mode := range []struct {
		name string
		bomb bool
	}{{"TC-DES-NG-23-18 道具なし", false}, {"TC-DES-NG-23-18 爆弾あり", true}} {
		mode := mode
		t.Run(mode.name, func(t *testing.T) {
			results := make([]autoResult, to+1)
			t.Run("seeds", func(t *testing.T) {
				for seed := from; seed <= to; seed++ {
					seed := seed
					t.Run(fmt.Sprintf("seed%02d", seed), func(t *testing.T) {
						if !scenes {
							t.Parallel()
						}
						c, err := core.NewCampaignAt(cat, core.Withdraw, "ch01")
						if err != nil {
							t.Fatal(err)
						}
						s, ids, err := autoCampaignBattle(c, seed, 6)
						if err != nil {
							t.Fatal(err)
						}
						f := smartAll
						f.Hold = false
						f.Bait = true
						f.HealItems = true
						f.Bomb = mode.bomb
						plan := autoPlan{Order: []string{"dain", "tori", "nemu", "aoi", "haru"}, Routes: [][]tactics.Pos{route}}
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
						results[seed] = r
						t.Logf("seed=%d result=%v turns=%d fallen=%d %v bombs=%d bombkills=%d", seed, r.Result, r.Turns, len(r.Fallen), r.Fallen, r.BombUses, r.BombKills)
					})
				}
			})
			wins, timeouts := 0, 0
			for seed := from; seed <= to; seed++ {
				switch results[seed].Result {
				case tactics.Won:
					wins++
				case tactics.Ongoing:
					timeouts++
				}
			}
			t.Logf("seeds=%d-%d wins=%d/%d timeouts=%d", from, to, wins, to-from+1, timeouts)
			if judge && !mode.bomb && wins > 5 {
				t.Errorf("道具なしの勝ちは %d/20（5 以下のはず。DES-NG-23）", wins)
			}
			if judge && mode.bomb && wins < 15 {
				t.Errorf("爆弾ありの勝ちは %d/20（15 以上のはず。DES-NG-23）", wins)
			}
		})
	}
}
