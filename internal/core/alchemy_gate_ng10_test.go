package core_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 1 章の内門の増援 inner_gate_alarm（自軍が x = 6〜16・y = 5〜6 に着くと 3 体）と遠投（DES-NG-30、DES-NG10 5.2 節）。
// 爆心は元栓の間の (8, 3)。大きな爆弾の距離は 3 で、アオイの遠投で 4 になる。
func TestAlchemyInnerGateLongThrow(t *testing.T) {
	center := tactics.Pos{X: 8, Y: 3}
	// (8, 7) は 1 ターン目には届かないので、枠の 1 番目をその 1 つ南の (8, 8) へ移したマップで確かめる（範囲外へ実際に移動して着く）。敵の配置と出来事は本体のまま。
	start := func(t *testing.T, edits ...[3]string) (*tactics.Battle, int, int) {
		t.Helper()
		edits = append([][3]string{
			{"chapters.toml", `map = "ng09"`, `map = "ch01"`},
			{"maps.toml", "{ x = 8, y = 16 },", "{ x = 8, y = 8 },"},
		}, edits...)
		c, err := core.NewCampaign(ng09Catalog(t, "", edits...), core.Withdraw)
		if err != nil {
			t.Fatal(err)
		}
		s, ids, err := autoCampaignBattle(c, 1, 6)
		if err != nil {
			t.Fatal(err)
		}
		aoi := slices.Index(ids, "aoi")
		slot := slices.IndexFunc(s.Battle.Units()[aoi].Items, func(it tactics.ItemStack) bool { return it.Item.BlastRadius == 2 })
		if aoi < 0 || slot < 0 || s.Battle.Units()[aoi].Pos != (tactics.Pos{X: 8, Y: 8}) {
			t.Fatal("アオイが (8, 8) にいない、または大きな爆弾がない")
		}
		return s.Battle, aoi, slot
	}
	enemies := func(b *tactics.Battle) (n int) {
		for _, u := range b.Units() {
			if u.Side == tactics.Enemy {
				n++
			}
		}
		return n
	}
	t.Run("TC-DES-NG-30-14 範囲外の (8,7) から距離 4 で投げると増援は出ず、範囲内の (8,6) に着いて投げると 3 体出る", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			to      tactics.Pos
			dist    int
			arrived int
		}{
			{"範囲外に残って距離 4", tactics.Pos{X: 8, Y: 7}, 4, 0},
			{"範囲内に着いて距離 3", tactics.Pos{X: 8, Y: 6}, 3, 3},
		} {
			b, aoi, slot := start(t)
			before := enemies(b)
			if d := abs(tc.to.X-center.X) + abs(tc.to.Y-center.Y); d != tc.dist {
				t.Fatalf("%s: 距離 %d", tc.name, d)
			}
			if _, err := b.Act(tactics.Command{Unit: aoi, To: tc.to, Action: tactics.UseItem, Item: slot, Blast: &center}); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			// 出来事の増援は、予約されて敵軍の番の始めに出る（DES-IT06 9.3 節）。
			if _, err := b.EndPhase(); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if got := enemies(b) - before; got != tc.arrived {
				t.Errorf("%s: 増援 %d 体（%d 体のはず）", tc.name, got, tc.arrived)
			}
		}
		// 遠投がなければ、(8, 7) からは届かない。
		b, aoi, slot := start(t, [3]string{"characters.toml", `skill = "long_throw"`, ""})
		_, err := b.BlastForecast(tactics.Command{Unit: aoi, To: tactics.Pos{X: 8, Y: 7}, Action: tactics.UseItem, Item: slot, Blast: &center})
		if !errors.Is(err, tactics.ErrOutOfThrowRange) {
			t.Fatalf("遠投なしの距離 4: %v", err)
		}
	})
}
