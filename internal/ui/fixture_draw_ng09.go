package ui

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 仕掛けの印と枠の描画（DES-NG-28）。48 px の盤面は絵（fixture_art_ng09.go）、それ以外は字を書いた札で描く。

// fixtureBadgeColor は札の下地の色を返す。操作済みは灰色（DES-NG-28）。
func fixtureBadgeColor(m FixtureMark) color.NRGBA {
	if m.Done {
		return color.NRGBA{104, 104, 104, 255}
	}
	switch m.Kind {
	case tactics.BrokenDevice:
		return color.NRGBA{190, 96, 40, 255}
	case tactics.SealedDevice:
		return color.NRGBA{32, 128, 128, 255}
	case tactics.Door:
		return color.NRGBA{112, 72, 48, 255}
	}
	return color.NRGBA{150, 120, 30, 255}
}

// minimapFixtureColor はミニマップの未操作の仕掛けの点の色（DES-NG-28）。
var minimapFixtureColor = color.NRGBA{230, 120, 230, 255}

// drawFixtureMarks は仕掛けの絵か札を描く。地形のすぐ上の層に置く（DES-NG-28）。
func (g *Game) drawFixtureMarks(dst *ebiten.Image, marks []FixtureMark) {
	for _, m := range marks {
		if m.Art {
			var op ebiten.DrawImageOptions
			s := float64(m.Rect.Dx()) / terrainSide
			op.GeoM.Scale(s, s)
			op.GeoM.Translate(float64(m.Rect.Min.X), float64(m.Rect.Min.Y))
			dst.DrawImage(g.fixtureImage(m.Kind, m.Stage), &op)
			continue
		}
		fillImageRect(dst, m.Rect, fixtureBadgeColor(m))
		strokeImageRect(dst, m.Rect, 1, white)
		if m.Rect.Dx() >= 12 {
			g.label(dst, m.Label, m.Rect.Min.X+(m.Rect.Dx()-textWidth(m.Label))/2, m.Rect.Min.Y+(m.Rect.Dy()-lineHeight)/2, white)
		}
	}
}

// drawOpenHighlight は開くマスを薄い金で塗り、縁取る（DES-NG-28）。
func (g *Game) drawOpenHighlight(dst *ebiten.Image, cells []tactics.Pos) {
	for _, p := range cells {
		if !g.drawCamera.Visible(p) {
			continue
		}
		pt := g.drawCamera.Screen(g.metrics, p)
		r := image.Rect(pt.X, pt.Y, pt.X+g.metrics.Cell, pt.Y+g.metrics.Cell)
		fillImageRect(dst, r, color.NRGBA{255, 208, 64, 72})
		strokeImageRect(dst, r.Inset(1), 2, gold)
	}
}

// drawFixtureFrames は操作できる仕掛けに枠を付ける。仮に選んだ仕掛けは白の内枠を足す（DES-NG-28）。
func (g *Game) drawFixtureFrames(dst *ebiten.Image) {
	for _, p := range g.ctrl.FixtureFrames() {
		g.strokeCell(dst, p, gold)
	}
	if p, ok := g.ctrl.SelectedFixture(); ok && g.drawCamera.Visible(p) {
		pt := g.drawCamera.Screen(g.metrics, p)
		strokeImageRect(dst, image.Rect(pt.X, pt.Y, pt.X+g.metrics.Cell, pt.Y+g.metrics.Cell).Inset(3), 2, white)
	}
}
