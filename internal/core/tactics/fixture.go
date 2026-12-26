package tactics

import "fmt"

// Aptitude は仕掛けを操作できる適性（DES-NG-26）。兵種の名前は規則で見ない。
type Aptitude struct {
	// Repair は壊れた装置を直せる。
	Repair bool
	// Unlock は封じられた装置・扉・宝箱を操作できる。
	Unlock bool
	// UnlockAdjacent は封じられた装置・宝箱を隣のマスからも操作できる。
	UnlockAdjacent bool
}

// FixtureKind は仕掛けの種類（DES-NG-26）。
type FixtureKind int

const (
	// BrokenDevice は壊れた装置。
	BrokenDevice FixtureKind = iota
	// SealedDevice は封じられた装置。
	SealedDevice
	// Door は扉。
	Door
	// Chest は宝箱。
	Chest
)

// Name は仕掛けの画面の名前を返す（DES-NG-26）。
func (k FixtureKind) Name() string {
	switch k {
	case BrokenDevice:
		return "壊れた装置"
	case SealedDevice:
		return "古代の装置"
	case Door:
		return "扉"
	case Chest:
		return "宝箱"
	}
	return ""
}

// Verb は操作の名前を返す（DES-NG-26）。
func (k FixtureKind) Verb() string {
	switch k {
	case BrokenDevice:
		return "直す"
	case SealedDevice:
		return "起動"
	case Door, Chest:
		return "開ける"
	}
	return ""
}

// FixtureOpen は仕掛けを動かすと開くマスと、開いたあとの地形（DES-NG-27）。
type FixtureOpen struct {
	Pos     Pos
	Terrain Terrain
}

// FixtureSetup は仕掛け 1 つの入力（DES-NG-27）。
type FixtureSetup struct {
	ID   string
	Kind FixtureKind
	Pos  Pos
	// Opens は開くマス。扉は自分のマス 1 つ、宝箱は空。
	Opens []FixtureOpen
	// Turns は「直す」の必要な回数。壊れた装置は 1〜5、ほかは 0。
	Turns int
	// ItemID・ItemName は宝箱だけが持つ道具の ID と表示名。
	ItemID, ItemName string
}

// Fixture は戦闘の中の仕掛け（DES-NG-27）。
type Fixture struct {
	FixtureSetup
	// Progress は「直す」の回数。
	Progress int
	// Done は操作済み。
	Done bool
}

// Need は操作が終わるまでの回数を返す。壊れた装置以外は 1（DES-NG-27）。
func (f Fixture) Need() int {
	if f.Kind == BrokenDevice {
		return f.Turns
	}
	return 1
}

// cloneFixtures は仕掛けの列を深く写す（DES-NG-27）。
func cloneFixtures(in []Fixture) []Fixture {
	if in == nil {
		return nil
	}
	out := make([]Fixture, len(in))
	for i, f := range in {
		f.Opens = append([]FixtureOpen(nil), f.Opens...)
		out[i] = f
	}
	return out
}

// newFixtures は入力から独立した未操作の仕掛けを作る（DES-NG-27）。
func newFixtures(in []FixtureSetup) []Fixture {
	if len(in) == 0 {
		return nil
	}
	out := make([]Fixture, len(in))
	for i, s := range in {
		s.Opens = append([]FixtureOpen(nil), s.Opens...)
		out[i] = Fixture{FixtureSetup: s}
	}
	return out
}

// Fixtures は仕掛けの独立した写しを返す。添字は Setup の順（DES-NG-27）。
func (b *Battle) Fixtures() []Fixture { return cloneFixtures(b.fixtures) }

// Fixtures は取得時点の仕掛けの独立した写しを返す（DES-NG-27）。
func (v BoardView) Fixtures() []Fixture { return cloneFixtures(v.fixtures) }

// OpenedChests は開けた宝箱の道具の ID を、仕掛けの定義の順に返す（DES-NG-27）。
func (b *Battle) OpenedChests() []string {
	var out []string
	for _, f := range b.fixtures {
		if f.Kind == Chest && f.Done {
			out = append(out, f.ItemID)
		}
	}
	return out
}

// OperateTargets は、cmd の Unit が To へ移動して操作できる仕掛けの添字を返す。状態は変えない（DES-NG-26）。
// cmd の Action と Target は見ない。
func (b *Battle) OperateTargets(cmd Command) []int {
	var out []int
	for i := range b.fixtures {
		c := Command{Unit: cmd.Unit, To: cmd.To, Action: Operate, Target: i}
		if b.validateCommand(c) == nil && b.validateOperate(c) == nil {
			out = append(out, i)
		}
	}
	return out
}

// validateRepairing は、修理中のユニットが「直す」以外をしようとしていないかを確かめる（DES-NG-26 の順 4.5）。
func (b *Battle) validateRepairing(cmd Command) error {
	u := b.units[cmd.Unit]
	if !u.Repairing {
		return nil
	}
	if cmd.Action == Operate && cmd.To == u.Pos && cmd.Target >= 0 && cmd.Target < len(b.fixtures) {
		if f := b.fixtures[cmd.Target]; f.Kind == BrokenDevice && f.Pos == u.Pos && !f.Done {
			return nil
		}
	}
	return ErrRepairing
}

// validateOperate は操作の検証 6-1〜6-4 を順に確かめる（DES-NG-26）。共通の検証のあとに呼ぶ。
func (b *Battle) validateOperate(cmd Command) error {
	if cmd.Target < 0 || cmd.Target >= len(b.fixtures) {
		return ErrNoFixture
	}
	f := b.fixtures[cmd.Target]
	if f.Done {
		return ErrFixtureDone
	}
	apt := b.units[cmd.Unit].Aptitude
	d := distance(cmd.To, f.Pos)
	var able, reach bool
	switch f.Kind {
	case BrokenDevice:
		able, reach = apt.Repair, d == 0
	case SealedDevice, Chest:
		able, reach = apt.Unlock, d == 0 || (d == 1 && apt.UnlockAdjacent)
	case Door:
		able, reach = apt.Unlock, d == 1
	}
	if !able {
		return ErrCannotOperate
	}
	if !reach {
		return ErrFixtureOutOfRange
	}
	return nil
}

// operate は検証済みの操作を行う（DES-NG-26）。乱数と経験は使わない。
func (b *Battle) operate(events []Event, unit, index int) []Event {
	f := &b.fixtures[index]
	if f.Kind == BrokenDevice {
		f.Progress++
		f.Done = f.Progress >= f.Turns
		b.units[unit].Repairing = !f.Done
	} else {
		f.Done = true
	}
	if f.Done {
		b.openTerrain(f.Opens)
	}
	return b.emit(events, Event{Kind: EventOperate, Unit: unit, To: f.Pos, Item: f.ItemName,
		Fixture: index, Progress: f.Progress, Need: f.Need(), Done: f.Done})
}

// openTerrain は開くマスを差し替えた新しい地形の表を作る（DES-NG-27）。
// 元の表はスナップショットと共有するので、書き換えない。
func (b *Battle) openTerrain(opens []FixtureOpen) {
	if len(opens) == 0 {
		return
	}
	table := append([][]Terrain(nil), b.terrain...)
	copied := map[int]bool{}
	for _, o := range opens {
		if !copied[o.Pos.Y] {
			table[o.Pos.Y] = append([]Terrain(nil), table[o.Pos.Y]...)
			copied[o.Pos.Y] = true
		}
		table[o.Pos.Y][o.Pos.X] = o.Terrain
	}
	b.terrain = table
}

// validateFixtures は Setup の規則 11（仕掛け）を確かめる（DES-NG-27）。
func validateFixtures(s Setup, width, height int) error {
	bad := func(i int, format string, args ...any) error {
		return fmt.Errorf("%w: fixtures[%d]: %s", ErrInvalidSetup, i, fmt.Sprintf(format, args...))
	}
	inMap := func(p Pos) bool { return p.X >= 0 && p.X < width && p.Y >= 0 && p.Y < height }
	placed := map[Pos]bool{}
	opened := map[Pos]bool{}
	for i, f := range s.Fixtures {
		if f.Kind < BrokenDevice || f.Kind > Chest {
			return bad(i, "種類 %d が正しくありません", f.Kind)
		}
		if !inMap(f.Pos) {
			return bad(i, "座標 (%d, %d) がマップの外です", f.Pos.X, f.Pos.Y)
		}
		if placed[f.Pos] {
			return bad(i, "座標 (%d, %d) にほかの仕掛けがあります", f.Pos.X, f.Pos.Y)
		}
		placed[f.Pos] = true
		if f.Kind != Door && s.Terrain[f.Pos.Y][f.Pos.X].Cost < 1 {
			return bad(i, "通れない地形には置けません")
		}
		switch f.Kind {
		case BrokenDevice, SealedDevice:
			if len(f.Opens) == 0 {
				return bad(i, "装置には開くマスが要ります")
			}
		case Door:
			if len(f.Opens) != 1 || f.Opens[0].Pos != f.Pos {
				return bad(i, "扉が開くのは自分のマス 1 つです")
			}
		case Chest:
			if len(f.Opens) != 0 {
				return bad(i, "宝箱に開くマスは付けられません")
			}
		}
		for _, o := range f.Opens {
			if !inMap(o.Pos) {
				return bad(i, "開くマス (%d, %d) がマップの外です", o.Pos.X, o.Pos.Y)
			}
			if opened[o.Pos] {
				return bad(i, "開くマス (%d, %d) が重なっています", o.Pos.X, o.Pos.Y)
			}
			opened[o.Pos] = true
			if s.Terrain[o.Pos.Y][o.Pos.X].Cost != 0 || o.Terrain.Cost < 1 {
				return bad(i, "開くマス (%d, %d) は、通れない地形から通れる地形にしてください", o.Pos.X, o.Pos.Y)
			}
		}
		if f.Kind == BrokenDevice {
			if f.Turns < 1 || f.Turns > 5 {
				return bad(i, "必要ターン数 %d は 1〜5 にしてください", f.Turns)
			}
		} else if f.Turns != 0 {
			return bad(i, "必要ターン数は壊れた装置だけに指定できます")
		}
		if f.Kind == Chest {
			if f.ItemID == "" || f.ItemName == "" {
				return bad(i, "宝箱には道具が要ります")
			}
		} else if f.ItemID != "" || f.ItemName != "" {
			return bad(i, "道具は宝箱だけに指定できます")
		}
	}
	return nil
}

// terrainRegions は通れるマスごとの連結領域の代表（y・x が最も小さいマス）を返す（DES-AI-02、DES-NG-27）。
func terrainRegions(terrain [][]Terrain) map[Pos]Pos {
	out := map[Pos]Pos{}
	for y, row := range terrain {
		for x, t := range row {
			first := Pos{x, y}
			if _, ok := out[first]; ok || t.Cost < 1 {
				continue
			}
			// y・x の順に走るので、最初に見つけたマスが代表になる。
			out[first] = first
			queue := []Pos{first}
			for len(queue) > 0 {
				p := queue[0]
				queue = queue[1:]
				for _, d := range directions {
					next := Pos{p.X + d.X, p.Y + d.Y}
					if next.Y < 0 || next.Y >= len(terrain) || next.X < 0 || next.X >= len(terrain[next.Y]) || terrain[next.Y][next.X].Cost < 1 {
						continue
					}
					if _, ok := out[next]; !ok {
						out[next] = first
						queue = append(queue, next)
					}
				}
			}
		}
	}
	return out
}
