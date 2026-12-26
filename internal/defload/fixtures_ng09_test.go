package defload_test

import (
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sakana396/renkin_tactics/data"
	"github.com/sakana396/renkin_tactics/internal/defload"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

func alchemyFS(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	err := fs.WalkDir(data.Alchemy(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(data.Alchemy(), p)
		if err != nil {
			return err
		}
		m[p] = &fstest.MapFile{Data: b}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// 試験用のマップ。西の部屋と東の部屋が壁で分かれ、門 (4, 2)・扉 (4, 3)・門 (4, 4) がある。
const ng09Rows = `"##########",
  "#...#....#",
  "#...G....#",
  "#...D....#",
  "#...G....#",
  "##########",`

const ng09Fixtures = `
[[maps.fixtures]]
id = "north"
kind = "broken_device"
x = 2
y = 1
opens = [{ x = 4, y = 2 }]
turns = 3

[[maps.fixtures]]
id = "south"
kind = "sealed_device"
x = 1
y = 4
opens = [{ x = 4, y = 4 }]

[[maps.fixtures]]
id = "store"
kind = "door"
x = 4
y = 3

[[maps.fixtures]]
id = "box"
kind = "chest"
x = 7
y = 4
item = "potion"
`

const ng09Slots = `[{ x = 1, y = 1 }, { x = 1, y = 2 }]`

func ng09Map(rows, slots, extra, fixtures string) string {
	return `
[[maps]]
id = "ng09"
name = "仕掛けの試験"
rows = [
  ` + rows + `
]
slots = ` + slots + `

[[maps.enemies]]
class = "captain"
weapons = ["iron_lance"]
ai = "hold"
boss = true
x = 8
y = 1
` + extra + fixtures
}

// ng09Path は、足した試験用のマップの位置（"maps[4]" など）。新作の章の数が変わっても、新作のマップの次になる。
func ng09Path(t *testing.T) string {
	t.Helper()
	b, err := fs.ReadFile(data.Alchemy(), "maps.toml")
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("maps[%d]", strings.Count("\n"+string(b), "\n[[maps]]\n"))
}

// loadNG09 は試験用のマップを足して読み込む。足したマップの位置は ng09Path。
func loadNG09(t *testing.T, mapText string, edits ...edit) (*defs.Catalog, error) {
	t.Helper()
	m := alchemyFS(t)
	appendTo("maps.toml", mapText)(t, m)
	for _, e := range edits {
		e(t, m)
	}
	return defload.Load(m)
}

// wantPath は、位置が path の誤りがあることを確かめる。
func wantPath(t *testing.T, name string, err error, path, reason string) {
	t.Helper()
	var errs defload.Errors
	if !errors.As(err, &errs) {
		t.Errorf("%s: 誤りがない（%v）", name, err)
		return
	}
	for _, d := range errs {
		if d.Path == path && strings.Contains(d.Reason, reason) {
			return
		}
	}
	t.Errorf("%s: %s の誤り（%q）がありません: %v", name, path, reason, err)
}

func TestScoutDefinitionNG09(t *testing.T) {
	cat, err := defload.Load(data.Alchemy())
	if err != nil {
		t.Fatal(err)
	}
	t.Run("TC-DES-NG-25-01 軽歩兵の定義", func(t *testing.T) {
		c, ok := cat.Class("scout")
		if !ok {
			t.Fatal("scout がありません")
		}
		want := defs.ClassDef{ID: "scout", Name: "軽歩兵", WeaponTypes: []string{"sword"}, Aptitudes: []string{"unlock", "unlock_adjacent"},
			Base: defs.Stats{HP: 16, Str: 3, Skl: 7, Spd: 10, Def: 2, Mov: 6, Lck: 5, Mag: 0, Res: 2}}
		if !reflect.DeepEqual(c, want) {
			t.Errorf("%+v", c)
		}
	})
	t.Run("TC-DES-NG-25-02 全兵種の適性", func(t *testing.T) {
		want := map[string][]string{"alchemist": {"repair", "unlock"}, "scout": {"unlock", "unlock_adjacent"}}
		for _, c := range cat.Classes() {
			if !slices.Equal(c.Aptitudes, want[c.ID]) {
				t.Errorf("%s: %v", c.ID, c.Aptitudes)
			}
		}
		if _, ok := cat.Class("assistant"); !ok {
			t.Error("調合の見習いがありません")
		}
	})
}

func TestFixtureDefinitionNG09(t *testing.T) {
	valid := ng09Map(ng09Rows, ng09Slots, "", ng09Fixtures)
	t.Run("TC-DES-NG-27-01 4 種の仕掛けを読み込む", func(t *testing.T) {
		cat, err := loadNG09(t, valid)
		if err != nil {
			t.Fatal(err)
		}
		m, _ := cat.Map("ng09")
		want := []defs.FixtureDef{
			{ID: "north", Kind: "broken_device", X: 2, Y: 1, Opens: []defs.Slot{{X: 4, Y: 2}}, Turns: 3},
			{ID: "south", Kind: "sealed_device", X: 1, Y: 4, Opens: []defs.Slot{{X: 4, Y: 4}}},
			{ID: "store", Kind: "door", X: 4, Y: 3, Opens: []defs.Slot{{X: 4, Y: 3}}},
			{ID: "box", Kind: "chest", X: 7, Y: 4, Item: "potion"},
		}
		if !reflect.DeepEqual(m.Fixtures, want) {
			t.Errorf("%+v", m.Fixtures)
		}
		cat, err = loadNG09(t, strings.Replace(valid, "turns = 3\n", "", 1))
		if err != nil {
			t.Fatal(err)
		}
		if m, _ := cat.Map("ng09"); m.Fixtures[0].Turns != 1 {
			t.Errorf("省略の必要ターン数 %d", m.Fixtures[0].Turns)
		}
	})
	t.Run("TC-DES-NG-27-02 門と扉の地形", func(t *testing.T) {
		cat, err := defload.Load(data.Alchemy())
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []defs.TerrainDef{
			{ID: "gate_closed", Name: "閉じた門", Symbol: "G", Cost: 0, OpensTo: "gate_open"},
			{ID: "gate_open", Name: "開いた門", Symbol: "g", Cost: 1},
			{ID: "door_closed", Name: "閉じた扉", Symbol: "D", Cost: 0, OpensTo: "door_open"},
			{ID: "door_open", Name: "開いた扉", Symbol: "d", Cost: 1},
		} {
			if got, _ := cat.Terrain(want.ID); got != want {
				t.Errorf("%s: %+v", want.ID, got)
			}
		}
	})
	t.Run("TC-DES-NG-27-03 opens_to と aptitudes の誤り", func(t *testing.T) {
		gate := "id = \"gate_closed\"\nname = \"閉じた門\"\nsymbol = \"G\"\ncost = 0"
		scout := `aptitudes = ["unlock", "unlock_adjacent"]`
		for _, tc := range []struct {
			name, path, reason string
			edit               edit
		}{
			{"ない地形", "terrains[6].opens_to", "ありません", replace("terrains.toml", `opens_to = "gate_open"`, `opens_to = "nothing"`)},
			{"閉じた側の cost", "terrains[6].opens_to", "cost が 0", replace("terrains.toml", gate, strings.Replace(gate, "cost = 0", "cost = 1", 1))},
			{"開いた側の cost", "terrains[6].opens_to", "1 以上", replace("terrains.toml", "symbol = \"g\"\ncost = 1", "symbol = \"g\"\ncost = 0")},
			{"知らない適性", "classes[10].aptitudes[0]", "適性", replace("classes.toml", scout, `aptitudes = ["fly", "unlock"]`)},
			{"適性の重なり", "classes[10].aptitudes[1]", "重なって", replace("classes.toml", scout, `aptitudes = ["unlock", "unlock"]`)},
			{"unlock なし", "classes[10].aptitudes[0]", "unlock が要ります", replace("classes.toml", scout, `aptitudes = ["unlock_adjacent"]`)},
		} {
			_, err := loadNG09(t, "", tc.edit)
			wantPath(t, tc.name, err, tc.path, tc.reason)
		}
	})
	t.Run("TC-DES-NG-27-04 fixtures の誤り", func(t *testing.T) {
		p := ng09Path(t) + ".fixtures"
		for _, tc := range []struct{ name, old, new, path, reason string }{
			{"id が空", `id = "north"`, `id = ""`, p + "[0].id", "空"},
			{"id の重なり", `id = "south"`, `id = "north"`, p + "[1].id", "重なって"},
			{"知らない kind", `kind = "chest"`, `kind = "lever"`, p + "[3].kind", "種類"},
			{"x が外", "x = 7\ny = 4", "x = 10\ny = 4", p + "[3].x", "マップの外"},
			{"y が外", "x = 7\ny = 4", "x = 7\ny = 6", p + "[3].x", "マップの外"},
			{"同じマス", "x = 7\ny = 4", "x = 2\ny = 1", p + "[3].x", "重なって"},
			{"装置が壁の上", "x = 1\ny = 4", "x = 0\ny = 4", p + "[1].x", "通れない"},
			{"宝箱が壁の上", "x = 7\ny = 4", "x = 9\ny = 4", p + "[3].x", "通れない"},
			{"扉が開かない地形", "x = 4\ny = 3", "x = 3\ny = 3", p + "[2].x", "opens_to"},
			{"装置の opens が空", "opens = [{ x = 4, y = 4 }]", "opens = []", p + "[1].opens", "1 つ以上"},
			{"装置の opens がない", "opens = [{ x = 4, y = 4 }]\n", "", p + "[1].opens", "1 つ以上"},
			{"扉の opens", "kind = \"door\"", "kind = \"door\"\nopens = [{ x = 4, y = 2 }]", p + "[2].opens", "書けません"},
			{"宝箱の opens", "kind = \"chest\"", "kind = \"chest\"\nopens = []", p + "[3].opens", "書けません"},
			{"opens が外", "opens = [{ x = 4, y = 4 }]", "opens = [{ x = 40, y = 4 }]", p + "[1].opens[0]", "マップの外"},
			{"opens が開かない地形", "opens = [{ x = 4, y = 4 }]", "opens = [{ x = 4, y = 1 }]", p + "[1].opens[0]", "opens_to"},
			{"ほかの装置と同じマス", "opens = [{ x = 4, y = 4 }]", "opens = [{ x = 4, y = 2 }]", p + "[1].opens[0]", "も開きます"},
			{"同じマスを 2 回", "opens = [{ x = 4, y = 4 }]", "opens = [{ x = 4, y = 4 }, { x = 4, y = 4 }]", p + "[1].opens[1]", "も開きます"},
			{"扉と重なる", "opens = [{ x = 4, y = 4 }]", "opens = [{ x = 4, y = 3 }]", p + "[2].x", "も開きます"},
			{"turns 0", "turns = 3", "turns = 0", p + "[0].turns", ""},
			{"turns 6", "turns = 3", "turns = 6", p + "[0].turns", ""},
			{"装置でない turns", "kind = \"sealed_device\"", "kind = \"sealed_device\"\nturns = 1", p + "[1].turns", "壊れた装置だけ"},
			{"item が空", `item = "potion"`, `item = ""`, p + "[3].item", "items.toml"},
			{"item がない", `item = "potion"`, "", p + "[3].item", "items.toml"},
			{"item が目録にない", `item = "potion"`, `item = "nothing"`, p + "[3].item", "items.toml"},
			{"宝箱でない item", "kind = \"door\"", "kind = \"door\"\nitem = \"potion\"", p + "[2].item", "宝箱だけ"},
		} {
			if !strings.Contains(valid, tc.old) {
				t.Fatalf("%s: %q がありません", tc.name, tc.old)
			}
			_, err := loadNG09(t, strings.Replace(valid, tc.old, tc.new, 1))
			wantPath(t, tc.name, err, tc.path, tc.reason)
		}
		for _, turns := range []string{"turns = 1", "turns = 5"} {
			if _, err := loadNG09(t, strings.Replace(valid, "turns = 3", turns, 1)); err != nil {
				t.Errorf("%s: %v", turns, err)
			}
		}
	})
	t.Run("TC-DES-NG-27-05 経路の検証", func(t *testing.T) {
		const device = `
[[maps.fixtures]]
id = "a"
kind = "sealed_device"
x = %X%
y = %Y%
opens = [{ x = %O%, y = %P% }]
`
		at := func(x, y, ox, oy string) string {
			return strings.NewReplacer("%X%", x, "%Y%", y, "%O%", ox, "%P%", oy).Replace(device)
		}
		rows := `"##########",
  "#...#....#",
  "#...G....#",
  "#...#....#",
  "#...#....#",
  "##########",`
		// 門の奥にその門の装置がある。
		_, err := loadNG09(t, ng09Map(rows, ng09Slots, "", at("7", "4", "4", "2")))
		wantPath(t, "門の奥の装置", err, ng09Path(t)+".fixtures[0]", "slots[0]")
		wantPath(t, "門の奥の装置", err, ng09Path(t)+".fixtures[0]", "slots[1]")
		// 壁で囲まれた装置（ボスは部屋の外の西に置けないので、枠を東に置く）。
		walled := `"##########",
  "#...#....#",
  "#...G....#",
  "###.#....#",
  "#.#.#....#",
  "##########",`
		_, err = loadNG09(t, ng09Map(walled, `[{ x = 5, y = 1 }, { x = 5, y = 2 }]`, "", at("1", "4", "4", "2")))
		wantPath(t, "囲まれた装置", err, ng09Path(t)+".fixtures[0]", "slots[0]")
		// 1 つの枠だけが分断されている。
		split := `"##########",
  "#...#....#",
  "#...G....#",
  "###.#....#",
  "#.#.#....#",
  "##########",`
		_, err = loadNG09(t, ng09Map(split, `[{ x = 5, y = 1 }, { x = 1, y = 4 }]`, "", at("6", "1", "4", "2")))
		wantPath(t, "分断された枠", err, ng09Path(t)+".fixtures[0]", "slots[1]")
		if err != nil && strings.Contains(err.Error(), "slots[0]") {
			t.Errorf("届く枠まで拒んだ: %v", err)
		}
		// 門が順に開く。西の装置が門 (4, 2) を開き、その先の装置が門 (4, 4) を開く。敵のいるマスは通れる。
		seq := at("1", "4", "4", "2") + strings.Replace(at("7", "3", "4", "4"), `"a"`, `"b"`, 1)
		enemy := `
[[maps.enemies]]
class = "spearman"
weapons = ["iron_lance"]
ai = "hold"
x = 5
y = 2
`
		rows2 := strings.Replace(ng09Rows, `"#...D....#"`, `"#...#....#"`, 1)
		if _, err := loadNG09(t, ng09Map(rows2, ng09Slots, enemy, seq)); err != nil {
			t.Errorf("順に開くマップ: %v", err)
		}
	})
	t.Run("TC-DES-NG-27-06 ボスに届かない", func(t *testing.T) {
		rows := `"##########",
  "#...#..#.#",
  "#...G..#.#",
  "#...#..###",
  "#...#....#",
  "##########",`
		fixture := `
[[maps.fixtures]]
id = "a"
kind = "sealed_device"
x = 1
y = 4
opens = [{ x = 4, y = 2 }]
`
		_, err := loadNG09(t, ng09Map(rows, ng09Slots, "", fixture))
		wantPath(t, "ボスに届かない", err, ng09Path(t)+".enemies[0]", "ボスに届きません")
		closed := strings.Replace(rows, `"#...G..#.#"`, `"#...#..#.#"`, 1)
		if _, err := loadNG09(t, ng09Map(closed, ng09Slots, "", "")); err != nil {
			t.Errorf("仕掛けのないマップ: %v", err)
		}
	})
	t.Run("TC-DES-NG-27-07 門の両側の小隊長は受ける", func(t *testing.T) {
		leader := func(id, x, y string) string {
			return `
[[maps.enemies]]
id = "` + id + `"
class = "spearman"
weapons = ["iron_lance"]
ai = "hold"
approach = "group"
group = "g"
commander = true
x = ` + x + `
y = ` + y + `
`
		}
		if _, err := loadNG09(t, ng09Map(ng09Rows, ng09Slots, leader("w", "3", "1")+leader("e", "6", "1"), ng09Fixtures)); err != nil {
			t.Errorf("%v", err)
		}
	})
	t.Run("TC-DES-NG-27-17 旧作と新作 1〜3 章の定義に仕掛けはない", func(t *testing.T) {
		for name, fsys := range map[string]fs.FS{"旧作": data.Base(), "新作": data.Alchemy()} {
			cat, err := defload.Load(fsys)
			if err != nil {
				t.Fatal(err)
			}
			for _, ch := range cat.Chapters() {
				// 新作 4・5 章は仕掛けを使う章（#239・#255）。中身は TC-DES-NG-06-20・29 で確かめる。
				if name == "新作" && (ch.ID == "ch04" || ch.ID == "ch05") {
					continue
				}
				m, ok := cat.Map(ch.Map)
				if !ok || len(m.Fixtures) != 0 {
					t.Errorf("%s %s: 仕掛け %d", name, ch.ID, len(m.Fixtures))
				}
			}
		}
	})
}
