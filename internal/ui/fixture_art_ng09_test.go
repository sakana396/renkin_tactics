package ui

import (
	"bytes"
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 仕掛けの絵（DES-NG-28）。期待する描き分けは設計書 3.1 節から。

// fixtureGray は敷石の色に重ねた画素の明るさを返す。
func fixtureGray(img *image.RGBA, x, y int) int {
	p := img.RGBAAt(x, y)
	under := 170 * (255 - int(p.A)) / 255
	return (299*int(p.R)+587*int(p.G)+114*int(p.B))/1000 + under
}

// shapeDiff は、敷石の色に重ねた明るさ（色相を見ない）が大きく違う画素の数。
func shapeDiff(a, b *image.RGBA) int {
	n := 0
	for y := 0; y < terrainSide; y++ {
		for x := 0; x < terrainSide; x++ {
			if d := fixtureGray(a, x, y) - fixtureGray(b, x, y); d > 40 || d < -40 {
				n++
			}
		}
	}
	return n
}

func TestFixtureArtNG09(t *testing.T) {
	variants := []struct {
		name  string
		kind  tactics.FixtureKind
		stage fixtureStage
	}{
		{"壊れた装置・未操作", tactics.BrokenDevice, fixtureIdle},
		{"壊れた装置・修理中", tactics.BrokenDevice, fixtureWorking},
		{"壊れた装置・直した", tactics.BrokenDevice, fixtureDone},
		{"封じられた装置・未操作", tactics.SealedDevice, fixtureIdle},
		{"封じられた装置・起動", tactics.SealedDevice, fixtureDone},
		{"宝箱・未操作", tactics.Chest, fixtureIdle},
		{"宝箱・開けた", tactics.Chest, fixtureDone},
		{"扉の鍵穴", tactics.Door, fixtureIdle},
	}

	t.Run("TC-DES-NG-28-20 形と明暗で種類と状態を見分ける", func(t *testing.T) {
		for i, a := range variants {
			for _, b := range variants[i+1:] {
				if n := shapeDiff(fixtureArt(a.kind, a.stage), fixtureArt(b.kind, b.stage)); n < 80 {
					t.Errorf("%s と %s の違う画素が %d しかない", a.name, b.name, n)
				}
			}
		}
		testFixtureStateArt(t)
		for _, tt := range []struct {
			done bool
			want int
		}{{false, 1}, {true, 0}} {
			f := tactics.Fixture{FixtureSetup: tactics.FixtureSetup{Kind: tactics.Door}, Done: tt.done}
			marks := fixtureMarks(NewMetrics(48), []tactics.Fixture{f}, Camera{Width: 1, Height: 1})
			if len(marks) != tt.want {
				t.Errorf("開いた扉=%t、鍵穴の印の数 %d、期待 %d", tt.done, len(marks), tt.want)
			}
		}
	})

	t.Run("TC-DES-NG-28-21 48×48 で背景は透明、同じ入力は同じ絵で使い回す", func(t *testing.T) {
		g := &Game{}
		for _, v := range variants {
			img := fixtureArt(v.kind, v.stage)
			if img.Rect != image.Rect(0, 0, 48, 48) || !bytes.Equal(img.Pix, fixtureArt(v.kind, v.stage).Pix) {
				t.Errorf("%s: 大きさ %v か、2 回の絵が違う", v.name, img.Rect)
			}
			if img.RGBAAt(0, 0).A != 0 || img.RGBAAt(47, 0).A != 0 || img.RGBAAt(24, 27).A != 255 {
				t.Errorf("%s: 角は透明、中央は不透明のはず %d %d", v.name, img.RGBAAt(0, 0).A, img.RGBAAt(24, 27).A)
			}
			if g.fixtureImage(v.kind, v.stage) != g.fixtureImage(v.kind, v.stage) {
				t.Errorf("%s: 画像を作り直している", v.name)
			}
		}
		// 扉は地形の絵を見せるので、印はマスの一部だけを覆う。
		if a := fixtureArt(tactics.Door, fixtureIdle).RGBAAt(10, 27).A; a != 0 {
			t.Errorf("扉の印が広すぎる %d", a)
		}
	})

	t.Run("TC-DES-NG-28-22 48 px は状態に応じた絵、32 px と全体図は字の札", func(t *testing.T) {
		fx := func(k tactics.FixtureKind, x, progress int, done bool) tactics.Fixture {
			return tactics.Fixture{FixtureSetup: tactics.FixtureSetup{Kind: k, Pos: tactics.Pos{X: x}}, Progress: progress, Done: done}
		}
		fs := []tactics.Fixture{
			fx(tactics.BrokenDevice, 0, 0, false), fx(tactics.BrokenDevice, 1, 1, false), fx(tactics.BrokenDevice, 2, 3, true),
			fx(tactics.SealedDevice, 3, 0, true), fx(tactics.Chest, 4, 0, false), fx(tactics.Door, 5, 0, false), fx(tactics.Door, 6, 0, true),
		}
		want := []fixtureStage{fixtureIdle, fixtureWorking, fixtureDone, fixtureDone, fixtureIdle, fixtureIdle}
		cam := Camera{Width: 16, Height: 16}
		marks := fixtureMarks(NewMetrics(48), fs, cam)
		if len(marks) != len(want) {
			t.Fatalf("印の数 %d、%d のはず（開けた扉は出さない）", len(marks), len(want))
		}
		for i, m := range marks {
			if !m.Art || m.Stage != want[i] || m.Rect != image.Rect(48*i, 0, 48*i+48, 48) {
				t.Errorf("48 px の %d 番 %+v", i, m)
			}
		}
		// 印を作るだけでなく、実際の描画から状態別の画像が引かれることを確かめる。
		g := &Game{}
		dst := ebiten.NewImage(48*len(fs), 48)
		defer dst.Dispose()
		g.drawFixtureMarks(dst, marks)
		for i, stage := range want {
			key := fixtureArtKey{fs[i].Kind, stage}
			if g.fixtureImages[key] == nil {
				t.Errorf("48 px: %d 番の仕掛けの絵が使われていない", i)
			}
		}
		small := fixtureMarks(NewMetrics(BaseCellSize), fs, cam)
		small = append(small, overviewFixtureMarks(MinimapLayout{Cell: 48, Width: 16, Height: 16}, fs)...)
		for _, m := range small {
			if m.Art || m.Label == "" {
				t.Errorf("札のはず %+v", m)
			}
		}
		g.fixtureImages = nil
		g.drawFixtureMarks(dst, small)
		if len(g.fixtureImages) != 0 {
			t.Error("32 px または全体図で仕掛けの絵が使われた")
		}
	})
}

// testFixtureStateArt は DES-NG09 3.1 節の状態ごとの目印を調べる。
func testFixtureStateArt(t *testing.T) {
	t.Helper()
	t.Run("修理中の装置だけ、左上のひびを明るい鉄の留め金がまたぐ", func(t *testing.T) {
		working := fixtureGray(fixtureArt(tactics.BrokenDevice, fixtureWorking), 12, 12)
		for _, stage := range []fixtureStage{fixtureIdle, fixtureDone} {
			if other := fixtureGray(fixtureArt(tactics.BrokenDevice, stage), 12, 12); working < other+40 {
				t.Errorf("留め金の明るさ %d、状態 %d の同じ場所 %d", working, stage, other)
			}
		}
	})
	t.Run("修理が終わった装置の中心だけが強く光る", func(t *testing.T) {
		for _, stage := range []fixtureStage{fixtureIdle, fixtureWorking, fixtureDone} {
			img := fixtureArt(tactics.BrokenDevice, stage)
			if gray := fixtureGray(img, 23, 22); (gray >= 200) != (stage == fixtureDone) {
				t.Errorf("状態 %d の中心の明るさ %d", stage, gray)
			}
		}
	})
	t.Run("封じられた装置は起動後だけ四隅に光が伸びる", func(t *testing.T) {
		corners := []image.Rectangle{
			image.Rect(2, 2, 11, 11), image.Rect(37, 2, 46, 11),
			image.Rect(2, 36, 11, 45), image.Rect(37, 36, 46, 45),
		}
		for _, stage := range []fixtureStage{fixtureIdle, fixtureDone} {
			img := fixtureArt(tactics.SealedDevice, stage)
			for _, corner := range corners {
				bright := 0
				for y := corner.Min.Y; y < corner.Max.Y; y++ {
					for x := corner.Min.X; x < corner.Max.X; x++ {
						if fixtureGray(img, x, y) >= 200 {
							bright++
						}
					}
				}
				if (bright > 0) != (stage == fixtureDone) {
					t.Errorf("状態 %d の四隅の近く %v にある明るい画素 %d", stage, corner, bright)
				}
			}
		}
	})
	t.Run("開けた宝箱は中央が暗く錠前の鍵穴がない", func(t *testing.T) {
		closed := fixtureArt(tactics.Chest, fixtureIdle)
		open := fixtureArt(tactics.Chest, fixtureDone)
		for _, img := range []*image.RGBA{closed, open} {
			// 鍵穴の隣は閉じた箱なら明るい金具、開けた箱なら暗い中身。
			plate := fixtureGray(img, 20, 26)
			hole := fixtureGray(img, 24, 26)
			hasKeyhole := plate-hole >= 70
			darkInterior := plate < 60 && hole < 60
			if hasKeyhole != (img == closed) || darkInterior != (img == open) {
				t.Errorf("開いた箱=%t、中央付近の明るさは側面 %d、鍵穴の位置 %d", img == open, plate, hole)
			}
		}
	})
	t.Run("閉じた扉の金具に暗い鍵穴がある", func(t *testing.T) {
		img := fixtureArt(tactics.Door, fixtureIdle)
		if plate, hole := fixtureGray(img, 21, 25), fixtureGray(img, 25, 25); plate-hole < 70 {
			t.Errorf("扉の金具の明るさ %d、鍵穴の位置 %d", plate, hole)
		}
	})
}
