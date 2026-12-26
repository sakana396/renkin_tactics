package ui

import (
	"image"
	"slices"
	"strings"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// zocDefaultTerm は、通せんぼを持つ役の呼び名（兵種名のないユニットに使う）。
const zocDefaultTerm = "重騎士"

// zocClassTerms は、移動費の説明で兵種の表示名と違う呼び名を使うもの。
// 旧作の兵種「アーマー」は、要求・設計の呼び名の「重騎士」と書く（E-118、DES-UI-29）。
var zocClassTerms = map[string]string{"アーマー": zocDefaultTerm}

// zocNote は、兵種名のないユニットの隣の移動費の説明（DES-UI-29、DES-IT07 3.8 節）。
const zocNote = "相手の" + zocDefaultTerm + "の隣: +1"

// zocNoteAt は、盤面 board のマス p の移動費の説明を返す。どの陣営の通せんぼの隣でもなければ空。
// 費用を払うのは相手の陣営だけなので「相手の」と書き、兵種名は p に隣接する通せんぼのユニットのものを使う。
// 出すかどうかは core の ZOCSides で決める（DES-UI-29、DES-IT07 3.8 節）。
func zocNoteAt(board tactics.BoardView, p tactics.Pos) string {
	sides := board.ZOCSides(p)
	if !sides[tactics.Player] && !sides[tactics.Enemy] {
		return ""
	}
	var names []string
	for _, u := range board.Units() {
		dx, dy := u.Pos.X-p.X, u.Pos.Y-p.Y
		if !u.Alive || dx*dx+dy*dy != 1 || !hasZOCSkill(u) {
			continue
		}
		name := u.ClassName
		if term, ok := zocClassTerms[name]; ok {
			name = term
		}
		if name == "" {
			name = zocDefaultTerm
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return "相手の" + strings.Join(names, "・") + "の隣: +1"
}

// hasZOCSkill は、ユニットが通せんぼ（固有か兵種のスキル）を持つかを返す。
func hasZOCSkill(u tactics.Unit) bool {
	isZOC := func(s tactics.Skill) bool { return s.Effect == tactics.ZOC }
	return isZOC(u.Skill) || slices.ContainsFunc(u.ClassSkills, isZOC)
}

// zocMarkInset はマスの角から角印の頂点までの距離、zocMarkArm は角印の 1 本の長さ（DES-UI-29）。
const (
	zocMarkInset = 5
	zocMarkArm   = 5
)

// zocMarkLine は重騎士の ZOC の角印の線分 1 本（DES-UI-29、DES-IT07 3.8 節）。Side は重騎士の陣営で、線の色を決める。
type zocMarkLine struct {
	From, To image.Point
	Side     tactics.Side
}

// zocMarkLines は、盤面 board の生きている重騎士の隣の通れるマスに付ける角印を、画面の線分で返す（DES-UI-29、DES-IT07 3.8 節）。
// 自軍の重騎士は青でマスの左上、敵軍の重騎士は赤でマスの左下（HP の棒の上）に、細い L 字を描く。
// 右下は装備の印（DES-UI-33）、右上は固定のピンとボスの印に使うので避ける。両軍の ZOC が重なるマスには両方を描く。
// カメラの外のマスは返さない。並びは上の行から、同じ行は左から、同じマスは自軍・敵軍の順。
// 角印のマスは core の ZOCSides で決め、UI が独自に隣接や生死を判定しない。
func zocMarkLines(m Metrics, board tactics.BoardView, cam Camera) []zocMarkLine {
	var lines []zocMarkLine
	for y := 0; y < board.Height(); y++ {
		for x := 0; x < board.Width(); x++ {
			p := tactics.Pos{X: x, Y: y}
			if !cam.Visible(p) {
				continue
			}
			sides := board.ZOCSides(p)
			pt := cam.Screen(m, p)
			if sides[tactics.Player] {
				c := image.Pt(pt.X+m.scaled(zocMarkInset), pt.Y+m.scaled(zocMarkInset))
				lines = append(lines,
					zocMarkLine{From: c, To: image.Pt(c.X+m.scaled(zocMarkArm), c.Y), Side: tactics.Player},
					zocMarkLine{From: c, To: image.Pt(c.X, c.Y+m.scaled(zocMarkArm)), Side: tactics.Player})
			}
			if sides[tactics.Enemy] {
				c := image.Pt(pt.X+m.scaled(zocMarkInset), pt.Y+m.zocEnemyCornerY)
				lines = append(lines,
					zocMarkLine{From: c, To: image.Pt(c.X+m.scaled(zocMarkArm), c.Y), Side: tactics.Enemy},
					zocMarkLine{From: image.Pt(c.X, c.Y-m.scaled(zocMarkArm)), To: c, Side: tactics.Enemy})
			}
		}
	}
	return lines
}

// boardLayer は、盤面に重ねて描く層（DES-UI-29、DES-IT07 3.2・3.8 節）。
type boardLayer int

const (
	// layerDangerFill は全敵の危険範囲の塗り。
	layerDangerFill boardLayer = iota
	// layerOverlay は移動・攻撃などの範囲の塗り。
	layerOverlay
	// layerUnits はユニットの絵。
	layerUnits
	// layerEnemyRanges は敵の範囲（全敵の塗り → 固定の縁 → カーソルの縁）。
	layerEnemyRanges
	// layerZOC は重騎士の ZOC の角印。
	layerZOC
	// layerEquipMarks はユニットの装備の印（DES-UI-33）。
	layerEquipMarks
	// layerWatchedPins は固定した敵の頭上のピン。
	layerWatchedPins
	// layerFrame は選択・行動したユニットの枠。
	layerFrame
)

// 層を描く順（先に描くものが下）。危険範囲を下、ZOC の角印を上に描く（DES-IT07 3.8 節）。
var (
	// battleLayers は戦闘の盤面で、ユニットの上に重ねる順。選択の枠などはこのあとに描く。
	battleLayers = []boardLayer{layerUnits, layerEnemyRanges, layerZOC, layerEquipMarks, layerWatchedPins}
	// deployLayers は配置の盤面で、出撃枠の縁の上に重ねる順。選んだ味方の枠を最後に描く。
	deployLayers = []boardLayer{layerEnemyRanges, layerZOC, layerEquipMarks, layerFrame}
	// rewindLayers は巻き戻しの下見の盤面の順。下見側の盤面の生存者で角印を描く。
	rewindLayers = []boardLayer{layerUnits, layerZOC, layerEquipMarks, layerFrame}
)

// battleUnderlayLayers は移動範囲を出す間だけ危険の塗りを先に描く（DES-IT07 3.2 節）。
func battleUnderlayLayers(state State) []boardLayer {
	if state == Selected || state == Canto {
		return []boardLayer{layerDangerFill, layerOverlay}
	}
	return []boardLayer{layerOverlay}
}
