package ui

import (
	"fmt"
	"image"
	"slices"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 仕掛け（古代の装置・扉・宝箱）の画面（DES-NG-28）。描画は fixture_draw_ng09.go。

// FixtureTargeting は、操作する仕掛けを選んでいる状態（DES-NG-28 3.2 節）。
const FixtureTargeting State = ItemTargeting + 1

// fixtureVerbs は行動の一覧に出す操作の名前の順（DES-NG-28）。
var fixtureVerbs = []string{"直す", "起動", "開ける"}

// repairEndTurnMessage は、修理中の主人公が未行動のときの番を終える確認の文（DES-NG-28、J-01）。
const repairEndTurnMessage = "まだ行動していない自軍がいます（修理が進みません）。もう一度 E を押すと番を終えます"

// repairStayNote は、2 回以上かかる装置の最初の「直す」の前の注意（DES-NG-28）。
const repairStayNote = "直し終えるまで、ここを離れられません"

// fixtureBoard は、地形と仕掛けを読める盤面（tactics.Battle と tactics.BoardView）。
type fixtureBoard interface {
	terrainSource
	Fixtures() []tactics.Fixture
}

// board は地形と仕掛けを描く元の盤面を返す。操作の再生中は、EventOperate を表示するまで操作の前の盤面を返す（DES-NG-28）。
func (c *Controller) board() fixtureBoard {
	if c.before != nil && c.state == Playing {
		return *c.before
	}
	return c.battle
}

// FixtureMark は盤面に描く仕掛けの印（DES-NG-28）。Art が真なら絵、偽なら字の札。
type FixtureMark struct {
	Pos   tactics.Pos
	Rect  image.Rectangle
	Kind  tactics.FixtureKind
	Label string
	Done  bool
	Stage fixtureStage
	Art   bool
}

// fixtureLabel は仕掛けの札の字（DES-NG-28）。
func fixtureLabel(k tactics.FixtureKind) string {
	switch k {
	case tactics.BrokenDevice:
		return "修"
	case tactics.SealedDevice:
		return "装"
	case tactics.Door:
		return "扉"
	case tactics.Chest:
		return "箱"
	}
	return ""
}

// shownMark は札を出す仕掛けかを返す。操作済みの扉は地形の絵で見分けるので出さない（DES-NG-28）。
func shownMark(f tactics.Fixture) bool { return !(f.Done && f.Kind == tactics.Door) }

// fixtureMarkRect はマス cell の中央に置く札の矩形を返す。
func fixtureMarkRect(cell image.Rectangle) image.Rectangle {
	n := cell.Dx() * 5 / 8
	x, y := cell.Min.X+(cell.Dx()-n)/2, cell.Min.Y+(cell.Dy()-n)/2
	return image.Rect(x, y, x+n, y+n)
}

// fixtureMarks は、カメラの中に見える仕掛けの印を返す（DES-NG-28）。
// マスが 48 px 以上なら、マスいっぱいの絵にする。それ未満は字の札。
func fixtureMarks(m Metrics, fixtures []tactics.Fixture, cam Camera) []FixtureMark {
	var out []FixtureMark
	for _, f := range fixtures {
		if !shownMark(f) || !cam.Visible(f.Pos) {
			continue
		}
		p := cam.Screen(m, f.Pos)
		r, art := image.Rect(p.X, p.Y, p.X+m.Cell, p.Y+m.Cell), m.Cell >= terrainSide
		if !art {
			r = fixtureMarkRect(r)
		}
		out = append(out, FixtureMark{Pos: f.Pos, Rect: r, Kind: f.Kind, Label: fixtureLabel(f.Kind), Done: f.Done, Stage: fixtureStageOf(f), Art: art})
	}
	return out
}

// FixtureMarks は戦闘の盤面に描く仕掛けの札を返す（DES-NG-28）。
func (c *Controller) FixtureMarks() []FixtureMark {
	return fixtureMarks(c.metrics, c.board().Fixtures(), c.Camera())
}

// overviewFixtureMarks は全体図の仕掛けの札を返す。札はマスいっぱいに描く（DES-NG-28）。
func overviewFixtureMarks(l MinimapLayout, fixtures []tactics.Fixture) []FixtureMark {
	var out []FixtureMark
	for _, f := range fixtures {
		if l.Cell == 0 || !shownMark(f) || f.Pos.X >= l.Width || f.Pos.Y >= l.Height {
			continue
		}
		out = append(out, FixtureMark{Pos: f.Pos, Rect: l.CellRect(f.Pos), Kind: f.Kind, Label: fixtureLabel(f.Kind), Done: f.Done})
	}
	return out
}

// minimapFixtures はミニマップに点で出す、未操作の仕掛けのマスを返す（DES-NG-28）。
func minimapFixtures(l MinimapLayout, fixtures []tactics.Fixture) []image.Rectangle {
	var out []image.Rectangle
	for _, f := range fixtures {
		if f.Done || l.Cell == 0 || f.Pos.X >= l.Width || f.Pos.Y >= l.Height {
			continue
		}
		out = append(out, l.CellRect(f.Pos))
	}
	return out
}

// fixtureCandidates は、移動先 dest から操作の名前 verb で操作できる仕掛けの添字を返す（DES-NG-28）。
// verb が空ならすべての名前。
func (c *Controller) fixtureCandidates(verb string) []int {
	var out []int
	fs := c.battle.Fixtures()
	if len(fs) == 0 {
		return nil
	}
	for _, i := range c.battle.OperateTargets(tactics.Command{Unit: c.unit, To: c.dest, Action: tactics.Operate}) {
		if verb == "" || fs[i].Kind.Verb() == verb {
			out = append(out, i)
		}
	}
	return out
}

// operateVerbs は、移動先から操作できる仕掛けの操作の名前を、重ねずに返す（DES-NG-28）。
func (c *Controller) operateVerbs() []string {
	fs := c.battle.Fixtures()
	have := map[string]bool{}
	for _, i := range c.fixtureCandidates("") {
		have[fs[i].Kind.Verb()] = true
	}
	var out []string
	for _, v := range fixtureVerbs {
		if have[v] {
			out = append(out, v)
		}
	}
	return out
}

// ChooseOperate は行動の一覧の仕掛けの操作の行を選んだときの処理（DES-NG-28）。
func (c *Controller) ChooseOperate(verb string) {
	if c.rewind.open || c.battle.NeedsResume() || c.state != Moved || !slices.Contains(c.operateVerbs(), verb) {
		return
	}
	c.state, c.fixtureVerb, c.fixtureSel, c.message = FixtureTargeting, verb, -1, ""
	if ws := c.fixtureCandidates(verb); len(ws) > 0 {
		c.camera.Focus(c.battle.Fixtures()[ws[0]].Pos)
	}
}

// clickFixture は対象の選択中のクリック。1 回目で選び、同じ対象の 2 回目で確定する（DES-NG-28）。
func (c *Controller) clickFixture(p tactics.Pos) {
	fs := c.battle.Fixtures()
	for _, i := range c.fixtureCandidates(c.fixtureVerb) {
		if fs[i].Pos != p {
			continue
		}
		if c.fixtureSel == i {
			c.act(tactics.Command{Unit: c.unit, To: c.dest, Action: tactics.Operate, Target: i})
		} else {
			c.fixtureSel = i
		}
		return
	}
}

// FixtureFrames は枠を付ける仕掛けのマスを返す（DES-NG-28）。
// Selected では移動先のどこかから操作できる仕掛け、FixtureTargeting では候補。
func (c *Controller) FixtureFrames() []tactics.Pos {
	if c.rewind.open {
		return nil
	}
	var idx []int
	switch c.state {
	case Selected:
		return c.reachableFixtures()
	case FixtureTargeting:
		idx = c.fixtureCandidates(c.fixtureVerb)
	}
	fs := c.battle.Fixtures()
	var out []tactics.Pos
	for _, i := range idx {
		out = append(out, fs[i].Pos)
	}
	return out
}

// reachableFixtures は、選んだ自軍が移動先のどこかから操作できる仕掛けのマスを返す。
// 盤面が変わるまで（play と巻き戻し）、同じユニットの結果を覚える。
func (c *Controller) reachableFixtures() []tactics.Pos {
	if c.opValid && c.opUnit == c.unit {
		return c.opFrames
	}
	var out []tactics.Pos
	fs := c.battle.Fixtures()
	if len(fs) > 0 {
		found := map[int]bool{}
		for p := range c.battle.Reachable(c.unit) {
			for _, i := range c.battle.OperateTargets(tactics.Command{Unit: c.unit, To: p, Action: tactics.Operate}) {
				found[i] = true
			}
		}
		for i, f := range fs {
			if found[i] {
				out = append(out, f.Pos)
			}
		}
	}
	c.opFrames, c.opUnit, c.opValid = out, c.unit, true
	return out
}

// SelectedFixture は対象の選択中に仮に選んだ仕掛けのマスを返す。
func (c *Controller) SelectedFixture() (tactics.Pos, bool) {
	fs := c.battle.Fixtures()
	if c.state != FixtureTargeting || c.fixtureSel < 0 || c.fixtureSel >= len(fs) {
		return tactics.Pos{}, false
	}
	return fs[c.fixtureSel].Pos, true
}

// fixtureAt はマス p の仕掛けを返す。
func fixtureAt(fs []tactics.Fixture, p tactics.Pos) (tactics.Fixture, bool) {
	for _, f := range fs {
		if f.Pos == p {
			return f, true
		}
	}
	return tactics.Fixture{}, false
}

// openCells は仕掛けの開くマスを返す。
func openCells(f tactics.Fixture) []tactics.Pos {
	var out []tactics.Pos
	for _, o := range f.Opens {
		out = append(out, o.Pos)
	}
	return out
}

// OpenHighlight は強調する開くマスを返す（DES-NG-28）。仮に選んだ仕掛け、なければカーソルの下の仕掛けのもの。
func (c *Controller) OpenHighlight() []tactics.Pos {
	if c.rewind.open || c.state == Playing || c.state == Over {
		return nil
	}
	fs := c.board().Fixtures()
	p, ok := c.SelectedFixture()
	if !ok {
		p, ok = c.Camera().CellAt(c.metrics, c.cursorX, c.cursorY)
	}
	if !ok {
		return nil
	}
	if f, found := fixtureAt(fs, p); found {
		return openCells(f)
	}
	return nil
}

// fixtureLine は地形の情報に添える仕掛けの行を返す（DES-NG-28）。仕掛けがなければ空。宝箱の中身は出さない。
func fixtureLine(fs []tactics.Fixture, p tactics.Pos) string {
	f, ok := fixtureAt(fs, p)
	if !ok {
		return ""
	}
	s := "仕掛け: " + f.Kind.Name()
	switch {
	case f.Done:
		s += "（操作済み）"
	case f.Kind == tactics.BrokenDevice:
		s += fmt.Sprintf("　修理 %d/%d", f.Progress, f.Turns)
	}
	return s
}

// repairNote は修理中のユニットの情報に出す文を返す（DES-NG-28）。修理中でなければ空。
func repairNote(fs []tactics.Fixture, u tactics.Unit) string {
	if !u.Repairing {
		return ""
	}
	for _, f := range fs {
		if f.Kind == tactics.BrokenDevice && f.Pos == u.Pos && !f.Done {
			how := "離れられない"
			if u.Acted {
				how = "この番は直した"
			}
			return fmt.Sprintf("修理中 %d/%d（%s）", f.Progress, f.Turns, how)
		}
	}
	return ""
}

// aptitudeLine は適性の 1 行を返す（DES-NG-28）。適性がなければ空。
func aptitudeLine(a tactics.Aptitude) string {
	switch {
	case a.Repair && a.Unlock:
		return "仕掛け: 修理・起動（上から）"
	case a.Unlock && a.UnlockAdjacent:
		return "仕掛け: 起動（隣からも）"
	}
	return ""
}

// fixtureGuide は対象の選択中の案内の行を返す（DES-NG-28 3.3 節）。
func (c *Controller) fixtureGuide() []string {
	fs := c.battle.Fixtures()
	if c.fixtureSel < 0 || c.fixtureSel >= len(fs) {
		verb := c.fixtureVerb
		if verb == "起動" {
			verb = "起動する"
		}
		return []string{fmt.Sprintf("左クリック: %s仕掛けを選ぶ　右クリック・Esc: 戻る", verb)}
	}
	f := fs[c.fixtureSel]
	what := f.Kind.Name() + "を"
	switch f.Kind.Verb() {
	case "起動":
		what += "起動する"
	default:
		what += f.Kind.Verb()
	}
	if f.Kind == tactics.BrokenDevice && f.Turns > 1 {
		what += fmt.Sprintf("（%d/%d → %d/%d）", f.Progress, f.Turns, f.Progress+1, f.Turns)
	}
	lines := []string{what + "。もう一度クリックで決定　右クリック・Esc: 戻る"}
	if f.Kind == tactics.BrokenDevice && f.Turns >= 2 && f.Progress == 0 {
		lines = append(lines, repairStayNote)
	}
	return lines
}

// operateText は EventOperate の文を返す（DES-NG-28 3.3 節）。kind は仕掛けの種類。
func operateText(e tactics.Event, kind tactics.FixtureKind) string {
	name := "？"
	if e.Unit >= 0 && e.Unit < len(e.Units) {
		name = e.Units[e.Unit].Name
	}
	switch kind {
	case tactics.BrokenDevice:
		if !e.Done {
			return fmt.Sprintf("%s は壊れた装置を直している（%d/%d）", name, e.Progress, e.Need)
		}
		return name + " は壊れた装置を直して動かした。門が開いた"
	case tactics.SealedDevice:
		return name + " は古代の装置を起動した。門が開いた"
	case tactics.Door:
		return name + " は扉を開けた"
	case tactics.Chest:
		return fmt.Sprintf("%s は宝箱を開けた。%s（勝つと在庫に入る）", name, e.Item)
	}
	return ""
}

// eventText は再生中の出来事の文を返す。仕掛けの種類は戦闘の仕掛けから引く（種類は変わらない）。
func (c *Controller) eventText(e tactics.Event) string {
	if e.Kind == tactics.EventOperate {
		fs := c.battle.Fixtures()
		if e.Fixture >= 0 && e.Fixture < len(fs) {
			return operateText(e, fs[e.Fixture].Kind)
		}
		return ""
	}
	return EventText(e)
}

// repairWaiting は、まだ直していない修理中の自軍がいるかを返す（DES-NG-28、J-01）。
func (c *Controller) repairWaiting() bool {
	for _, u := range c.battle.Units() {
		if u.Alive && u.Side == tactics.Player && !u.Acted && u.Repairing {
			return true
		}
	}
	return false
}

// DetailView は詳しい画面に、修理中の文を足して返す（DES-NG-28）。
func (c *Controller) DetailView(unit int, section DetailSection) InfoView {
	u := c.Units()[unit]
	v := detailView(c.metrics, u, section, func(it tactics.Item) tactics.Item {
		return c.itemForDisplay(unit, it)
	})
	if note := repairNote(c.board().Fixtures(), u); note != "" {
		// 能力の列の「移動」の行の右に置く。
		v.text(detailLeftX+104, detailMovY, note, StyleBad)
	}
	return v
}
