package defload

import (
	"fmt"

	"github.com/sakana396/renkin_tactics/internal/defs"
)

// aptitudes は兵種の適性を確かめる（DES-NG-27）。
func (v *validator) aptitudes(p string, list []string) {
	seen := map[string]bool{}
	for j, a := range list {
		path := fmt.Sprintf("%s.aptitudes[%d]", p, j)
		v.oneOf(FileClasses, path, "適性", a, defs.AptitudeRepair, defs.AptitudeUnlock, defs.AptitudeUnlockAdjacent)
		if seen[a] {
			v.add(FileClasses, path, "適性が重なっています")
		}
		seen[a] = true
	}
	for j, a := range list {
		if a == defs.AptitudeUnlockAdjacent && !seen[defs.AptitudeUnlock] {
			v.add(FileClasses, fmt.Sprintf("%s.aptitudes[%d]", p, j), "%s には %s が要ります", defs.AptitudeUnlockAdjacent, defs.AptitudeUnlock)
		}
	}
}

// fixtures はマップの仕掛けを確かめ、定義に変える（DES-NG-27）。
func (v *validator) fixtures(ref refs, p string, r rawMap, grid [][]rune) []defs.FixtureDef {
	const f = FileMaps
	terrainAt := func(x, y int) (defs.TerrainDef, bool) {
		if y < 0 || y >= len(grid) || x < 0 || x >= len(grid[y]) {
			return defs.TerrainDef{}, false
		}
		t, ok := ref.bySymbol[string(grid[y][x])]
		return t, ok
	}
	inMap := func(x, y int) bool { return y >= 0 && y < len(grid) && x >= 0 && x < len(grid[y]) }
	seenID := map[string]bool{}
	placed := map[defs.Slot]int{}
	opened := map[defs.Slot]string{}
	var out []defs.FixtureDef
	for j, raw := range r.Fixtures {
		q := fmt.Sprintf("%s.fixtures[%d]", p, j)
		d := defs.FixtureDef{ID: raw.ID, Kind: raw.Kind, X: raw.X, Y: raw.Y}
		switch {
		case raw.ID == "":
			v.add(f, q+".id", "仕掛けの ID が空です")
		case seenID[raw.ID]:
			v.add(f, q+".id", "仕掛けの ID %q が重なっています", raw.ID)
		}
		seenID[raw.ID] = true
		known := v.oneOf(f, q+".kind", "仕掛けの種類", raw.Kind, defs.FixtureBrokenDevice, defs.FixtureSealedDevice, defs.FixtureDoor, defs.FixtureChest)

		at := defs.Slot{X: raw.X, Y: raw.Y}
		switch {
		case !inMap(raw.X, raw.Y):
			v.add(f, q+".x", "座標 (%d, %d) がマップの外です", raw.X, raw.Y)
		default:
			if first, ok := placed[at]; ok {
				v.add(f, q+".x", "座標 (%d, %d) が fixtures[%d] と重なっています", raw.X, raw.Y, first)
			}
			placed[at] = j
			t, ok := terrainAt(raw.X, raw.Y)
			if ok && raw.Kind == defs.FixtureDoor && t.OpensTo == "" {
				v.add(f, q+".x", "扉は開く地形（opens_to のある地形）の上に置いてください")
			}
			if ok && known && raw.Kind != defs.FixtureDoor && t.Cost < 1 {
				v.add(f, q+".x", "通れない地形には置けません")
			}
		}

		// 開くマス。扉は自分のマス 1 つ。
		open := func(path string, s defs.Slot) {
			t, ok := terrainAt(s.X, s.Y)
			switch {
			case !inMap(s.X, s.Y):
				v.add(f, path, "座標 (%d, %d) がマップの外です", s.X, s.Y)
				return
			case ok && t.OpensTo == "":
				v.add(f, path, "座標 (%d, %d) の地形は開きません（opens_to がありません）", s.X, s.Y)
			}
			if first, ok := opened[s]; ok {
				v.add(f, path, "座標 (%d, %d) は %s も開きます", s.X, s.Y, first)
				return
			}
			opened[s] = path
			d.Opens = append(d.Opens, s)
		}
		switch raw.Kind {
		case defs.FixtureBrokenDevice, defs.FixtureSealedDevice:
			if len(raw.Opens) == 0 {
				v.add(f, q+".opens", "装置には開くマスを 1 つ以上書いてください")
			}
			for k, s := range raw.Opens {
				open(fmt.Sprintf("%s.opens[%d]", q, k), defs.Slot{X: s.X, Y: s.Y})
			}
		case defs.FixtureDoor, defs.FixtureChest:
			if raw.Opens != nil {
				v.add(f, q+".opens", "%s に opens は書けません", raw.Kind)
			}
			if raw.Kind == defs.FixtureDoor && inMap(raw.X, raw.Y) {
				// 地形の誤りは .x で出しているので、ここでは重なりだけを確かめる。
				if first, ok := opened[at]; ok {
					v.add(f, q+".x", "座標 (%d, %d) は %s も開きます", at.X, at.Y, first)
				} else {
					opened[at] = q
					d.Opens = []defs.Slot{at}
				}
			}
		}

		if raw.Kind == defs.FixtureBrokenDevice {
			d.Turns = 1
			if raw.Turns != nil {
				d.Turns = *raw.Turns
				v.between(f, q+".turns", d.Turns, 1, 5)
			}
		} else if raw.Turns != nil {
			v.add(f, q+".turns", "turns は壊れた装置だけに書けます")
		}
		if raw.Kind == defs.FixtureChest {
			if raw.Item != nil {
				d.Item = *raw.Item
			}
			if !ref.itemIDs[d.Item] || d.Item == "" {
				v.add(f, q+".item", "宝箱には items.toml の道具の ID を書いてください（%q）", d.Item)
			}
		} else if raw.Item != nil {
			v.add(f, q+".item", "item は宝箱だけに書けます")
		}
		out = append(out, d)
	}
	return out
}

// fixturePaths は、仕掛けのあるマップで、どの出撃の枠に主人公を置いても、
// すべての仕掛けを操作でき、ボスに届くことを確かめる（DES-NG-27）。
// ほかの検証を通ったマップだけに使う。敵のいるマスは通れるとみなす。
func (v *validator) fixturePaths(ref refs, p string, m defs.MapDef, grid [][]rune) {
	passable := func(s defs.Slot) bool {
		if s.Y < 0 || s.Y >= len(grid) || s.X < 0 || s.X >= len(grid[s.Y]) {
			return false
		}
		return ref.bySymbol[string(grid[s.Y][s.X])].Cost >= 1
	}
	dirs := []defs.Slot{{X: 0, Y: -1}, {X: -1, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}}
	for k, start := range m.Slots {
		done := make([]bool, len(m.Fixtures))
		open := map[defs.Slot]bool{}
		var seen map[defs.Slot]bool
		for changed := true; changed; {
			changed = false
			seen = map[defs.Slot]bool{start: true}
			queue := []defs.Slot{start}
			for len(queue) > 0 {
				at := queue[0]
				queue = queue[1:]
				for _, d := range dirs {
					next := defs.Slot{X: at.X + d.X, Y: at.Y + d.Y}
					if !seen[next] && (passable(next) || open[next]) {
						seen[next] = true
						queue = append(queue, next)
					}
				}
			}
			for i, f := range m.Fixtures {
				if done[i] {
					continue
				}
				at := defs.Slot{X: f.X, Y: f.Y}
				reach := seen[at]
				// 扉は隣から開ける。装置と宝箱は、主人公はそのマスから操作する。
				if f.Kind == defs.FixtureDoor {
					reach = false
					for _, d := range dirs {
						reach = reach || seen[defs.Slot{X: at.X + d.X, Y: at.Y + d.Y}]
					}
				}
				if reach {
					done[i], changed = true, true
					for _, s := range f.Opens {
						open[s] = true
					}
				}
			}
		}
		for i := range m.Fixtures {
			if !done[i] {
				v.add(FileMaps, fmt.Sprintf("%s.fixtures[%d]", p, i), "出撃の枠 slots[%d] から主人公が操作できる位置に届きません", k)
			}
		}
		for j, e := range m.Enemies {
			if e.Boss && !seen[defs.Slot{X: e.X, Y: e.Y}] {
				v.add(FileMaps, fmt.Sprintf("%s.enemies[%d]", p, j), "出撃の枠 slots[%d] からボスに届きません", k)
			}
		}
	}
}
