package tactics

import (
	"reflect"
	"testing"
)

func TestNG10DangerTeamwork(t *testing.T) {
	t.Run("TC-DES-NG-30-07 実盤面で攻撃と反撃の連携を決める", func(t *testing.T) {
		terrain := [][]Terrain{make([]Terrain, 8), make([]Terrain, 8)}
		for y := range terrain {
			for x := range terrain[y] {
				terrain[y][x] = Terrain{Name: "平地", Cost: 1}
			}
		}
		w := Weapon{Type: Lance, Might: 7, Hit: 100, MinRange: 1, MaxRange: 1}
		p := UnitSetup{Name: "主人公", Side: Player, Lord: true, Pos: Pos{0, 0}, Weapon: w,
			Stats: Stats{HP: 90, Str: 6, Def: 3}, Skill: Skill{Name: "連携", Effect: Teamwork, Power: 2, Guard: 2}}
		// 地形補正なし、命中 100。連携なしは与 10・被 13、ありは与 12・被 11。
		// power と guard の一方しか使わないと、危険なマスにはならない。
		e := UnitSetup{Name: "敵", Side: Enemy, Boss: true, Level: 1, Pos: Pos{4, 0}, Weapon: w,
			Stats: Stats{HP: 90, Str: 9, Def: 3}}
		mark := Pos{4, 1}
		for _, tc := range []struct {
			name string
			ally Pos
			want bool
		}{
			{"実位置の隣", Pos{0, 1}, true},
			{"仮位置の隣だけ", Pos{5, 1}, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ally := UnitSetup{Name: "味方", Side: Player, Pos: tc.ally, Weapon: w, Stats: Stats{HP: 20}}
				b, _, err := New(Setup{Terrain: terrain, Units: []UnitSetup{p, e, ally}}, 1)
				if err != nil {
					t.Fatal(err)
				}
				before := b.snapshot()
				got := b.dangerFor(1, map[int]map[Pos]int{0: {p.Pos: 0}}, map[int]map[Pos]bool{0: {mark: true}})
				if got[mark] != tc.want || !reflect.DeepEqual(b.snapshot(), before) {
					t.Fatalf("危険の判定: %v、期待値 %v", got, tc.want)
				}
			})
		}
	})
}
