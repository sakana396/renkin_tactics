package ui

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 48 px の盤面の仕掛けの絵（DES-NG-28）。地形の仮の絵と同じく 96×96 で描いて 48×48 に縮める。
// 地形の上に重ねるので背景は透明。乱数は terrainRand で、同じ種類と状態なら必ず同じ画像になる。

// fixtureStage は絵を描き分ける仕掛けの状態。
type fixtureStage int

const (
	fixtureIdle    fixtureStage = iota // 未操作
	fixtureWorking                     // 修理の途中
	fixtureDone                        // 操作済み
)

// fixtureStageOf は仕掛けの状態を返す。
func fixtureStageOf(f tactics.Fixture) fixtureStage {
	switch {
	case f.Done:
		return fixtureDone
	case f.Kind == tactics.BrokenDevice && f.Progress > 0:
		return fixtureWorking
	}
	return fixtureIdle
}

type fixtureArtKey struct {
	kind  tactics.FixtureKind
	stage fixtureStage
}

// fixtureImage は仕掛けの絵を、1 回だけ作って使い回す。
func (g *Game) fixtureImage(kind tactics.FixtureKind, stage fixtureStage) *ebiten.Image {
	k := fixtureArtKey{kind, stage}
	if img, ok := g.fixtureImages[k]; ok {
		return img
	}
	if g.fixtureImages == nil {
		g.fixtureImages = map[fixtureArtKey]*ebiten.Image{}
	}
	img := ebiten.NewImageFromImage(fixtureArt(kind, stage))
	g.fixtureImages[k] = img
	return img
}

var (
	deviceStone = rgb{150, 146, 140}
	deviceEdge  = rgb{44, 38, 34}
	copperColor = rgb{196, 112, 62}
	copperLight = rgb{244, 176, 110}
	chestWood   = rgb{128, 78, 44}
	chestInside = rgb{30, 22, 20}
)

// fixtureArt は仕掛けの絵（48×48・背景は透明）を返す。
// 黒と白の下地に同じ絵を描き、差から不透明度を求める（重ね塗りは下地に対して線形なので正しく出る）。
func fixtureArt(kind tactics.FixtureKind, stage fixtureStage) *image.RGBA {
	paint := func(bg rgb) *image.RGBA {
		c := &canvas{}
		c.fill(bg)
		r := newTerrainRand("fixture", int(kind))
		switch kind {
		case tactics.BrokenDevice:
			paintBrokenDevice(c, r, stage)
		case tactics.SealedDevice:
			paintSealedDevice(c, r, stage == fixtureDone)
		case tactics.Chest:
			paintChest(c, stage == fixtureDone)
		case tactics.Door:
			paintKeyhole(c)
		}
		return c.image()
	}
	black, white := paint(rgb{}), paint(rgb{255, 255, 255})
	out := image.NewRGBA(black.Rect)
	for y := 0; y < terrainSide; y++ {
		for x := 0; x < terrainSide; x++ {
			b, w := black.RGBAAt(x, y), white.RGBAAt(x, y)
			a := uint8(max(0, min(255, 255-(int(w.G)-int(b.G)))))
			// image.RGBA は乗算済みの色。黒の下地の結果がそのまま使える。
			out.SetRGBA(x, y, color.RGBA{min(b.R, a), min(b.G, a), min(b.B, a), a})
		}
	}
	return out
}

// octagon は角を cut だけ落とした矩形を塗る。
func (c *canvas) octagon(x0, y0, x1, y1, cut int, col rgb, a float64) {
	for y := y0; y < y1; y++ {
		in := max(0, cut-min(y-y0, y1-1-y))
		c.rect(x0+in, y, x1-in, y+1, col, a)
	}
}

// arc は中心 (cx, cy)・半径 r・太さ w の、角度 from〜to（度。右が 0、時計回り）の弧を塗る。
func (c *canvas) arc(cx, cy, r, w, from, to float64, col rgb) {
	for y := int(cy - r - w); y <= int(cy+r+w); y++ {
		for x := int(cx - r - w); x <= int(cx+r+w); x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			if math.Abs(math.Hypot(dx, dy)-r) > w/2 {
				continue
			}
			if d := math.Mod(math.Atan2(dy, dx)*180/math.Pi-from+720, 360); d <= to-from {
				c.blend(x, y, col, 1)
			}
		}
	}
}

// pedestal は影の付いた石の台を描く。下の厚みと暗い縁で、敷石から浮いて見せる。
func pedestal(c *canvas, r *terrainRand) {
	c.octagon(12, 18, 94, 95, 16, rgb{20, 16, 12}, 0.45)
	c.octagon(4, 6, 92, 92, 16, deviceEdge, 1)
	c.octagon(7, 9, 89, 89, 14, deviceStone.scale(0.66), 1)
	c.octagon(7, 9, 89, 82, 14, deviceStone.scale(r.rng(0.97, 1.03)), 1)
	c.line(22, 11, 73, 11, 2.5, sandLight, 0.8)
	c.line(9, 24, 9, 68, 2.5, sandLight, 0.6)
}

// deviceX, deviceY は台の輪の中心。
const deviceX, deviceY = 48.0, 46.0

// paintBrokenDevice は壊れた装置を描く。
// 未操作は割れた台と欠けた輪、修理の途中は鉄の留め金でつないだ台と 1 か所だけ欠けた輪、直したあとは傷のない台と歯車の形の輪。
func paintBrokenDevice(c *canvas, r *terrainRand, stage fixtureStage) {
	pedestal(c, r)
	if stage == fixtureDone {
		for i := 0; i < 8; i++ {
			a := float64(i) * math.Pi / 4
			c.line(deviceX+math.Cos(a)*24, deviceY+math.Sin(a)*24, deviceX+math.Cos(a)*36, deviceY+math.Sin(a)*36, 11, deviceEdge, 1)
		}
		c.ring(deviceX, deviceY, 25, 14, deviceEdge, 1)
		for i := 0; i < 8; i++ {
			a := float64(i) * math.Pi / 4
			c.line(deviceX+math.Cos(a)*26, deviceY+math.Sin(a)*26, deviceX+math.Cos(a)*34, deviceY+math.Sin(a)*34, 7, copperColor, 1)
		}
		c.ring(deviceX, deviceY, 25, 9, copperColor, 1)
		c.ring(deviceX, deviceY, 25, 3, copperLight, 1)
		c.disc(deviceX, deviceY, 17, amberColor, 0.4)
		c.disc(deviceX, deviceY, 10, amberColor, 1)
		c.disc(deviceX-2, deviceY-2, 4, rgb{255, 246, 210}, 1)
		return
	}
	// 台のひび（左上と右下を割る太い線）。
	crack := func(pts ...float64) {
		for i := 0; i+3 < len(pts); i += 2 {
			c.line(pts[i], pts[i+1], pts[i+2], pts[i+3], 4.5, deviceEdge, 1)
		}
	}
	crack(14, 10, 28, 26, 22, 34, 34, 44, 46, 46)
	crack(89, 70, 72, 66, 70, 76, 58, 68, 48, 50)
	// 輪の溝。
	c.ring(deviceX, deviceY, 26, 12, deviceEdge, 0.45)
	part := func(from, to, dx, dy float64) {
		c.arc(deviceX+dx, deviceY+dy, 26, 13, from-3, to+3, deviceEdge)
		c.arc(deviceX+dx, deviceY+dy, 26, 8, from, to, copperColor.scale(0.88))
	}
	if stage == fixtureWorking {
		part(-60, 250, 0, 0)
		// ひびをまたぐ留め金。
		for _, s := range [][4]float64{{16, 30, 32, 18}, {66, 80, 82, 66}} {
			c.line(s[0], s[1], s[2], s[3], 9, deviceEdge, 1)
			c.line(s[0], s[1], s[2], s[3], 5, rgb{205, 212, 222}, 1)
			c.disc(s[0], s[1], 4.5, copperLight, 1)
			c.disc(s[2], s[3], 4.5, copperLight, 1)
		}
		c.disc(deviceX, deviceY, 6, amberColor, 0.75)
		return
	}
	part(-20, 70, 0, 0)
	part(105, 195, -1, 1)
	part(232, 285, 4, -5)
	c.disc(deviceX, deviceY, 8, chestInside, 0.9)
	// 落ちた輪のかけら。
	c.line(68, 80, 82, 73, 10, deviceEdge, 1)
	c.line(69, 79, 81, 74, 5, copperColor, 1)
}

// paintSealedDevice は封じられた装置を描く。起動すると輪が強く光り、三角の記号と四隅へ伸びる光が出る。
func paintSealedDevice(c *canvas, r *terrainRand, active bool) {
	pedestal(c, r)
	if !active {
		c.ring(deviceX, deviceY, 26, 12, rgb{34, 66, 68}, 1)
		c.ring(deviceX, deviceY, 26, 6, mix(waterMid, glowTeal, 0.55), 1)
		c.disc(deviceX, deviceY, 20, glowTeal, 0.14)
		c.disc(deviceX, deviceY, 5, glowTeal, 0.6)
		return
	}
	for _, d := range [][2]float64{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
		c.line(deviceX+d[0]*22, deviceY+d[1]*22, deviceX+d[0]*40, deviceY+d[1]*40, 11, rgb{20, 96, 100}, 1)
		c.line(deviceX+d[0]*22, deviceY+d[1]*22, deviceX+d[0]*39, deviceY+d[1]*39, 5, rgb{190, 255, 240}, 1)
	}
	c.disc(deviceX, deviceY, 34, glowTeal, 0.35)
	c.ring(deviceX, deviceY, 27, 11, rgb{20, 96, 100}, 1)
	c.ring(deviceX, deviceY, 27, 7, glowTeal, 1)
	c.ring(deviceX, deviceY, 27, 2.5, rgb{235, 255, 250}, 1)
	var pts [3][2]float64
	for i := range pts {
		a := -math.Pi/2 + float64(i)*2*math.Pi/3
		pts[i] = [2]float64{deviceX + math.Cos(a)*20, deviceY + math.Sin(a)*20}
	}
	for i := range pts {
		j := (i + 1) % 3
		c.line(pts[i][0], pts[i][1], pts[j][0], pts[j][1], 5, rgb{235, 255, 250}, 1)
	}
	c.disc(deviceX, deviceY, 6, amberColor, 1)
}

// paintChest は銅の金具の木箱を描く。開けたあとは、ふたが上がった空の箱。
func paintChest(c *canvas, open bool) {
	// 影。
	c.ellipse(52, 84, 40, 11, rgb{20, 16, 12}, 0.45)
	box := func(x0, y0, x1, y1, cut int, col rgb) {
		c.octagon(x0-3, y0-3, x1+3, y1+3, cut+2, deviceEdge, 1)
		c.octagon(x0, y0, x1, y1, cut, col, 1)
	}
	bands := func(y0, y1 int) {
		for _, x := range []int{20, 68} {
			c.rect(x, y0, x+8, y1, copperColor, 1)
			c.rect(x, y0, x+2, y1, copperLight, 1)
		}
	}
	if open {
		// 後ろに開いたふた（裏側）と、空の中身。
		box(14, 6, 82, 34, 8, chestWood.scale(0.75))
		c.rect(20, 12, 76, 34, chestWood.scale(0.5), 1)
		bands(6, 34)
		box(14, 40, 82, 62, 0, chestInside)
		c.rect(14, 40, 82, 43, copperColor, 1)
	} else {
		box(14, 22, 82, 74, 14, chestWood.scale(1.18)) // 下の角は胴に隠れる。
		c.line(28, 27, 68, 27, 3, sandLight, 0.6)
		bands(22, 56)
	}
	// 胴。
	box(14, 56, 82, 84, 3, chestWood)
	c.rect(14, 69, 82, 72, chestWood.scale(0.65), 1)
	bands(56, 84)
	c.rect(14, 56, 82, 61, copperColor, 1)
	c.rect(14, 56, 82, 58, copperLight, 1)
	if !open {
		// 錠前。
		box(39, 46, 57, 68, 4, copperLight)
		c.disc(48, 54, 4, chestInside, 1)
		c.rect(46, 54, 50, 63, chestInside, 1)
	}
}

// paintKeyhole は閉じた扉に重ねる鍵穴の金具を描く。扉そのものは地形の絵。
func paintKeyhole(c *canvas) {
	c.octagon(33, 35, 67, 79, 12, deviceEdge, 1)
	c.octagon(36, 38, 64, 76, 10, amberColor, 1)
	c.line(44, 41, 56, 41, 2.5, rgb{255, 240, 190}, 1)
	c.disc(50, 52, 7, chestInside, 1)
	c.octagon(46, 54, 54, 70, 1, chestInside, 1)
}
