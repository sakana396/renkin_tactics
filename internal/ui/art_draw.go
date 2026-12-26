package ui

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/sakana396/renkin_tactics/internal/ui/assets"
)

// backdropDim は背景の上に重ねる暗い膜の色。文字が読めるよう、半分より濃くする（DES-NG-08）。
var backdropDim = color.NRGBA{A: 160}

// artStore は画面が使う画像の読み込みを返す（DES-NG-08）。場面の進行を持たない描画だけの Game では nil になりうる。
func (g *Game) artStore() *ArtStore {
	if g == nil || g.scenes == nil {
		return nil
	}
	return g.scenes.art
}

// drawArtIn は画像 eb を範囲 r に拡大縮小して描く。scale が 1 未満なら暗く描く（DES-NG-08）。
func drawArtIn(dst, eb *ebiten.Image, r image.Rectangle, scale float32) {
	b := eb.Bounds()
	if r.Empty() || b.Empty() {
		return
	}
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(float64(r.Dx())/float64(b.Dx()), float64(r.Dy())/float64(b.Dy()))
	op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
	if scale < 1 {
		op.ColorScale.Scale(scale, scale, scale, 1)
	}
	dst.DrawImage(eb, op)
}

// drawInfoIcon は情報欄・場面の絵を描く。肖像（自軍）かユニットの絵があればそれ、なければタイル（DES-NG-08）。
func (g *Game) drawInfoIcon(dst *ebiten.Image, ic InfoIcon) {
	if !ic.Art.Empty() {
		a := g.artStore()
		if p, ok := a.InfoArtPath(ic.Art); ok {
			if eb := a.Ebiten(p, true); eb != nil {
				b := eb.Bounds()
				drawArtIn(dst, eb, unitArtRect(ic.X, ic.Y, ic.Size, b.Dx(), b.Dy()), 1)
				return
			}
		}
	}
	g.drawTileSize(dst, ic.Tile, ic.X, ic.Y, ic.Size)
}

// backdropDrawOptions は背景を縦横同じ倍率で拡大縮小し、窓を覆うよう中央に置く（DES-NG-08）。
// 背景と窓が同じ大きさなら、既定の最近傍で画素を 1 対 1 に描く。
func backdropDrawOptions(screen, source image.Point) ebiten.DrawImageOptions {
	var op ebiten.DrawImageOptions
	if screen == source {
		return op
	}
	w, h := float64(screen.X), float64(screen.Y)
	sw, sh := float64(source.X), float64(source.Y)
	scale := max(w/sw, h/sh)
	op.Filter = ebiten.FilterLinear
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate((w-sw*scale)/2, (h-sh*scale)/2)
	return op
}

// sceneBackdropPlacement は背景を窓全体で切り出す範囲と描画の指定を返す（DES-NG-08）。
func (g *Game) sceneBackdropPlacement(source image.Point) (image.Rectangle, ebiten.DrawImageOptions) {
	screen := image.Rect(0, 0, g.metrics.ScreenW, g.metrics.ScreenH)
	return screen, backdropDrawOptions(screen.Size(), source)
}

// drawSceneBackdrop は場面の背景を、画面を覆うように描き、暗い膜を重ねる（DES-NG-08）。
// 背景がなければ何もしない。ほかの描画より先に呼ぶ。
func (g *Game) drawSceneBackdrop(dst *ebiten.Image, v SceneView) {
	if v.Backdrop == "" {
		return
	}
	eb := g.artStore().Ebiten(v.Backdrop, false)
	if eb == nil {
		return
	}
	screen, op := g.sceneBackdropPlacement(eb.Bounds().Size())
	dst.SubImage(screen).(*ebiten.Image).DrawImage(eb, &op)
	vector.DrawFilledRect(dst, 0, 0, float32(screen.Dx()), float32(screen.Dy()), backdropDim, false)
}

// drawScenePortrait は物語の場面の肖像を描く（DES-NG-08）。
func (g *Game) drawScenePortrait(dst *ebiten.Image, v SceneView) {
	if v.Portrait == nil {
		return
	}
	eb := g.artStore().Ebiten(v.Portrait.Path, true)
	if eb == nil {
		return
	}
	b := eb.Bounds()
	drawArtIn(dst, eb, fitRect(v.Portrait.Rect, b.Dx(), b.Dy()), 1)
}

// drawSceneIcon は場面の絵（準備の名簿の行・加入の場面）を描く（DES-NG-08）。
// 絵が使えるときは、CPU で面積平均に縮めた画像を Size 四方の箱の中央へ 1 対 1 で描く（補間で縮めるとざらつく）。
// 使えないときは今までのタイル。
func (g *Game) drawSceneIcon(dst *ebiten.Image, ic SceneIcon) {
	if !ic.Art.Empty() && ic.Size > 0 {
		a := g.artStore()
		if p, ok := a.UnitArtPath(ic.Art); ok {
			w, h := ic.Size, ic.Size
			if !ic.Face {
				// 全身は縦横比を保って箱に収める。
				if src := a.Ebiten(p, true); src != nil {
					b := src.Bounds()
					r := fitRect(image.Rect(0, 0, ic.Size, ic.Size), b.Dx(), b.Dy())
					w, h = r.Dx(), r.Dy()
				}
			}
			if eb := a.Shrunk(p, ic.Face, w, h); eb != nil {
				op := &ebiten.DrawImageOptions{}
				op.GeoM.Translate(float64(ic.X+(ic.Size-w)/2), float64(ic.Y+(ic.Size-h)/2))
				dst.DrawImage(eb, op)
				return
			}
		}
	}
	g.drawTileSize(dst, ic.Tile, ic.X, ic.Y, 2*assets.TileSize)
}
