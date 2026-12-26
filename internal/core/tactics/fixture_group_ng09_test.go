package tactics

import (
	"reflect"
	"slices"
	"testing"
)

var (
	ngFloor  = Terrain{Name: "平地", Cost: 1}
	ngWall   = Terrain{Name: "壁", Cost: 0}
	ngGate   = Terrain{Name: "閉じた門", Cost: 0}
	ngOpened = Terrain{Name: "開いた門", Cost: 1}
)

func ngMelee(name string, side Side, x, y, mov int) UnitSetup {
	level := 0
	if side == Enemy {
		level = 1
	}
	return UnitSetup{Name: name, Side: side, Level: level, Pos: Pos{x, y}, AI: Hold,
		Stats:  Stats{HP: 30, Str: 5, Skl: 5, Spd: 5, Def: 3, Mov: mov},
		Weapon: Weapon{Name: "剣", Type: Sword, Might: 5, Hit: 90, MinRange: 1, MaxRange: 1}}
}

func ngMember(name string, x, y int) UnitSetup {
	u := ngMelee(name, Enemy, x, y, 2)
	u.Approach, u.Group = GroupApproach, "g"
	return u
}

// ngGroupSetup は、x = 6 の壁で東西に分かれ、(6, 2) に閉じた門のある盤。
// 主人公は西の端の装置の上にいる。西と東に、同じ名前「g」の一団が 1 つずつある。
//
//	0: 主人公 / 1: ボス / 2: 西の小隊長 / 3: 西の配下 / 4: 東の小隊長 / 5: 東の配下 / 6: 味方
//
// 味方は行動させない（主人公の操作だけで敵軍の番へ進まないようにする）。
func ngGroupSetup() Setup {
	rows := make([][]Terrain, 5)
	for y := range rows {
		for x := range 13 {
			t := ngFloor
			if x == 6 {
				t = ngWall
				if y == 2 {
					t = ngGate
				}
			}
			rows[y] = append(rows[y], t)
		}
	}
	lord := ngMelee("主人公", Player, 0, 2, 4)
	lord.Lord, lord.Aptitude = true, Aptitude{Repair: true, Unlock: true}
	boss := ngMelee("ボス", Enemy, 12, 0, 0)
	boss.Boss = true
	leader := func(name string, x, y int) UnitSetup {
		u := ngMember(name, x, y)
		u.Commander, u.ID = true, name
		return u
	}
	return Setup{
		Terrain: rows,
		Units: []UnitSetup{lord, boss,
			leader("西の小隊長", 4, 0), ngMember("西の配下", 4, 2),
			leader("東の小隊長", 10, 2), ngMember("東の配下", 11, 3),
			ngMelee("味方", Player, 0, 0, 1),
		},
		Fixtures: []FixtureSetup{{ID: "gate", Kind: SealedDevice, Pos: Pos{0, 2}, Opens: []FixtureOpen{{Pos: Pos{6, 2}, Terrain: ngOpened}}}},
	}
}

func ngNew(t *testing.T, s Setup) *Battle {
	t.Helper()
	b, _, err := New(s, 1)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func ngOpen(t *testing.T, b *Battle) {
	t.Helper()
	if _, err := b.Act(Command{Unit: 0, To: Pos{0, 2}, Action: Operate, Target: 0}); err != nil {
		t.Fatal(err)
	}
}

func (b *Battle) ngKeys() []string {
	var out []string
	for _, u := range b.units {
		out = append(out, b.unitKey(u))
	}
	return out
}

func TestFixtureGroupsNG09(t *testing.T) {
	west, east := "g:0:0", "g:7:0"
	t.Run("TC-DES-NG-27-07 開いたあとも別の一団", func(t *testing.T) {
		b := ngNew(t, ngGroupSetup())
		ngOpen(t, b)
		b.fall(nil, 2)
		if !b.units[3].Collapsed || b.units[4].Collapsed || b.units[5].Collapsed {
			t.Errorf("崩れ 西 %v 東 %v %v", b.units[3].Collapsed, b.units[4].Collapsed, b.units[5].Collapsed)
		}
	})
	t.Run("TC-DES-NG-27-13 門を開いても一団は分かれたまま", func(t *testing.T) {
		b := ngNew(t, ngGroupSetup())
		if k := b.ngKeys(); k[2] != west || k[3] != west || k[4] != east || k[5] != east {
			t.Fatalf("初めの領域 %v", k)
		}
		// 通れないマスを起点にしても、両側の領域はつながらない（REV-136 R-01）。
		for y := range 5 {
			b.groupKey("g", Pos{6, y})
		}
		if b.groupKey("g", Pos{5, 2}) != west || b.groupKey("g", Pos{7, 2}) != east {
			t.Fatal("通れないマスを引いて領域がつながった")
		}
		b.groupEntered[west] = true
		for _, i := range []int{2, 3} {
			b.units[i].AI = Charge
		}
		ngOpen(t, b)
		before := b.units[3].Pos
		if _, err := b.EndPhase(); err != nil {
			t.Fatal(err)
		}
		if !b.groupEntered[west] || b.units[3].Pos.X >= before.X {
			t.Errorf("西は突入を続けていない %v → %v", before, b.units[3].Pos)
		}
		if b.groupEntered[east] || b.groupGathering[east] || b.groupCollapsed[east] {
			t.Error("東の記録が変わった")
		}
		if k := b.ngKeys(); k[4] != east || k[5] != east || k[3] != west {
			t.Errorf("鍵 %v", k)
		}
	})
	t.Run("TC-DES-NG-27-14 門のマス・通り抜け・巻き戻しで鍵は変わらない", func(t *testing.T) {
		s := ngGroupSetup()
		s.Units[3].Pos = Pos{5, 2}
		s.Units[3].AI = Charge
		b := ngNew(t, s)
		keys := b.ngKeys()
		b.groupEntered[west] = true
		check := func(when string) {
			t.Helper()
			for i, k := range b.ngKeys() {
				if k != keys[i] {
					t.Errorf("%s: units[%d] の鍵 %s → %s", when, i, keys[i], k)
				}
			}
		}
		// 門のマスに敵が立つ。
		ngOpen(t, b)
		b.units[3].Pos = Pos{6, 2}
		check("門のマス")
		b.units[3].Pos = Pos{8, 2}
		check("東へ移る")
		b.units[3].Pos = Pos{5, 2}
		run := func() []Pos {
			if _, err := b.EndPhase(); err != nil {
				t.Fatal(err)
			}
			var out []Pos
			for _, u := range b.units {
				out = append(out, u.Pos)
			}
			return out
		}
		first := run()
		check("敵軍の番")
		if err := b.Rewind(b.history[0].entry.ID); err != nil {
			t.Fatal(err)
		}
		if b.TerrainAt(Pos{6, 2}).Cost != 0 {
			t.Fatal("門が閉じていない")
		}
		check("巻き戻し")
		b.units[3].Pos = Pos{5, 2}
		b.groupEntered[west] = true
		ngOpen(t, b)
		second := run()
		for i := range first {
			if first[i] != second[i] {
				t.Errorf("やり直し units[%d] %v → %v", i, first[i], second[i])
			}
		}
	})
	t.Run("TC-DES-NG-27-15 ずれて出た増援は定義のマスの領域", func(t *testing.T) {
		// (5, 2) の周りの距離 2 以内は、門の先の (7, 2) だけを空ける。
		blocked := func() Setup {
			s := ngGroupSetup()
			for y, row := range s.Terrain {
				for x := range row {
					d := abs(x-5) + abs(y-2)
					if d <= 2 && !(x == 5 && y == 2) && x != 6 && !(x == 7 && y == 2) {
						s.Terrain[y][x] = ngWall
					}
				}
			}
			s.Units[2].Pos, s.Units[3].Pos = Pos{5, 2}, Pos{1, 0}
			s.Units[2].Stats.Mov, s.Units[3].Stats.Mov = 0, 0
			s.Reinforcements = []ReinforcementSetup{{Turn: 2, Unit: ngMember("増援", 5, 2)}}
			return s
		}
		b := ngNew(t, blocked())
		ngOpen(t, b)
		// 開いた門のマスには味方を立たせて、門の先だけを空ける。
		b.units[3].Pos = Pos{6, 2}
		if _, err := b.EndPhase(); err != nil {
			t.Fatal(err)
		}
		// 2 ターン目の敵軍の番の始めに出る。
		if _, err := b.EndPhase(); err != nil {
			t.Fatal(err)
		}
		if len(b.units) != 8 {
			t.Fatalf("増援が出ていない（%d 体）", len(b.units))
		}
		r := b.units[7]
		definition := b.groupKey("g", Pos{5, 2})
		if r.Pos.X <= 6 || b.unitKey(r) != definition || definition == east {
			t.Errorf("出た先 %v の鍵 %s（定義のマスは %s）", r.Pos, b.unitKey(r), definition)
		}
		// 出られなかった小隊長の崩れも、定義のマスの領域に効く。
		s := blocked()
		s.Terrain[2][7] = ngWall
		leader := ngMember("出られない小隊長", 5, 2)
		leader.Commander, leader.ID = true, "late"
		s.Reinforcements = []ReinforcementSetup{{Turn: 2, Unit: leader}}
		b = ngNew(t, s)
		ngOpen(t, b)
		b.units[3].Pos = Pos{6, 2}
		for range 2 {
			if _, err := b.EndPhase(); err != nil {
				t.Fatal(err)
			}
		}
		if !b.groupCollapsed[b.groupKey("g", Pos{5, 2})] || b.groupCollapsed[east] || b.units[4].Collapsed {
			t.Errorf("崩れ %v", b.groupCollapsed)
		}
	})
}

func TestFixtureEnemyPathNG09(t *testing.T) {
	t.Run("TC-DES-NG-28-16 開くまで通らず、開いたら通る", func(t *testing.T) {
		s := ngGroupSetup()
		charge := ngMelee("突っ込む", Enemy, 8, 2, 3)
		charge.AI = Charge
		hold := ngMelee("待つ", Enemy, 9, 4, 3)
		s.Units = append(s.Units, charge, hold)
		s.Reinforcements = []ReinforcementSetup{{Turn: 3, Unit: ngMelee("増援", Enemy, 8, 0, 0)}}
		b := ngNew(t, s)
		end := func() {
			t.Helper()
			if _, err := b.EndPhase(); err != nil {
				t.Fatal(err)
			}
		}
		end()
		for i, u := range b.units[1:] {
			if u.Side == Enemy && u.Pos.X < 7 && i+1 != 2 && i+1 != 3 {
				t.Errorf("閉じた門を通った %s %v", u.Name, u.Pos)
			}
		}
		if len(b.units) != 9 {
			t.Fatalf("2 ターン目に増援が出た（%d）", len(b.units))
		}
		// 閉じたまま 3 ターン目まで進めた戦闘の予兆と、門を開いた戦闘の 3 ターン目の予兆は同じ。
		closed := ngNew(t, s)
		for range 2 {
			if _, err := closed.EndPhase(); err != nil {
				t.Fatal(err)
			}
		}
		hints := closed.BoardView().ReinforcementHints()
		if closed.Turn != 3 || len(hints) == 0 {
			t.Fatalf("増援のターンの予兆がない（%d ターン %v）", closed.Turn, hints)
		}
		ngOpen(t, b)
		end()
		if got := b.BoardView().ReinforcementHints(); b.Turn != 3 || !reflect.DeepEqual(got, hints) {
			t.Errorf("門が開くと予兆が変わった %v → %v（%d ターン）", hints, got, b.Turn)
		}
		end()
		if b.units[7].Pos.X >= 6 {
			t.Errorf("開いた門を通らない %v", b.units[7].Pos)
		}
		if b.units[8].Pos != (Pos{9, 4}) || b.units[8].AI != Hold {
			t.Errorf("待ち構える敵が動いた %v", b.units[8].Pos)
		}
		if len(b.units) != 10 {
			t.Errorf("3 ターン目の増援（%d）", len(b.units))
		}
	})
	t.Run("TC-DES-NG-28-16 開いた門を一団が通る", func(t *testing.T) {
		// 東の一団が、西にいる味方を追って門のマス（x = 6）に入るかを、閉じたままと開いたあとで比べる。
		crossed := func(open bool) bool {
			s := ngGroupSetup()
			s.Units[0].Stats.HP, s.Units[6].Stats.HP = 999, 999
			s.Units[6].Pos = Pos{5, 2}
			// 門の先の味方に届く移動力にして、一団が動き出すようにする。
			s.Units[4].Stats.Mov, s.Units[5].Stats.Mov = 6, 6
			b := ngNew(t, s)
			if open {
				ngOpen(t, b)
			}
			for range 8 {
				if b.Phase == Player && b.Result == Ongoing {
					if _, err := b.EndPhase(); err != nil {
						t.Fatal(err)
					}
				}
				for _, i := range []int{4, 5} {
					if u := b.units[i]; u.Alive && u.Pos.X <= 6 {
						return true
					}
				}
			}
			return false
		}
		if crossed(false) {
			t.Error("閉じた門を一団が通った")
		}
		if !crossed(true) {
			t.Error("開いた門を一団が通らない")
		}
	})
	t.Run("TC-DES-NG-28-16 門が開いても敵の上限は 39 体のまま", func(t *testing.T) {
		const limit = 39 // FR-MAP-03・E-91 の数。実装の定数は使わない。
		s := ngGroupSetup()
		spawn := Pos{8, 0} // 増援の出るマスは空けておく。ふさがっていて出られないのを、上限で出ないのと取り違えないため（REV-139 R-01）。
		for y := 0; y < 5; y++ {
			for x := 7; x < 13; x++ {
				p := Pos{x, y}
				if p != spawn && len(s.Units)-2 < limit && !slices.ContainsFunc(s.Units, func(u UnitSetup) bool { return u.Pos == p }) {
					s.Units = append(s.Units, ngMelee("敵", Enemy, x, y, 0))
				}
			}
		}
		for x := 0; x < 6; x++ {
			for _, y := range []int{0, 4} {
				p := Pos{x, y}
				enemies := 0
				for _, u := range s.Units {
					if u.Side == Enemy {
						enemies++
					}
				}
				if enemies < limit && !slices.ContainsFunc(s.Units, func(u UnitSetup) bool { return u.Pos == p }) {
					s.Units = append(s.Units, ngMelee("敵", Enemy, x, y, 0))
				}
			}
		}
		s.Reinforcements = []ReinforcementSetup{{Turn: 2, Unit: ngMelee("増援", Enemy, spawn.X, spawn.Y, 0)}}
		b := ngNew(t, s)
		if n := b.liveEnemies(); n != limit {
			t.Fatalf("敵 %d 体", n)
		}
		n := len(b.units)
		ngOpen(t, b)
		// 増援は 2 ターン目の敵軍の番の始めに出るので、番を 2 回終える。
		for range 2 {
			if _, err := b.EndPhase(); err != nil {
				t.Fatal(err)
			}
		}
		if b.Turn != 3 || len(b.units) != n || b.liveEnemies() > limit {
			t.Errorf("ターン %d ユニット %d → %d 敵 %d", b.Turn, n, len(b.units), b.liveEnemies())
		}
	})
}
