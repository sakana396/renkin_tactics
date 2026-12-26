package ui

import (
	"bytes"
	"image"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 仕掛けの絵（DES-NG-28）。期待する描き分けは設計書 3.1 節から。

// shapeDiff は、敷石の色に重ねた明るさ（色相を見ない）が大きく違う画素の数。
func shapeDiff(a, b *image.RGBA) int {
	gray := func(img *image.RGBA, x, y int) int {
		p := img.RGBAAt(x, y)
		under := 170 * (255 - int(p.A)) / 255
		return (299*int(p.R)+587*int(p.G)+114*int(p.B))/1000 + under
	}
	n := 0
	for y := 0; y < terrainSide; y++ {
		for x := 0; x < terrainSide; x++ {
			if d := gray(a, x, y) - gray(b, x, y); d > 40 || d < -40 {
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

	t.Run("TC-DES-NG-28-20 種類と状態ごとに、色を除いた形も違う", func(t *testing.T) {
		for i, a := range variants {
			for _, b := range variants[i+1:] {
				if n := shapeDiff(fixtureArt(a.kind, a.stage), fixtureArt(b.kind, b.stage)); n < 80 {
					t.Errorf("%s と %s の違う画素が %d しかない", a.name, b.name, n)
				}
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
		small := fixtureMarks(NewMetrics(BaseCellSize), fs, cam)
		small = append(small, overviewFixtureMarks(MinimapLayout{Cell: 48, Width: 16, Height: 16}, fs)...)
		for _, m := range small {
			if m.Art || m.Label == "" {
				t.Errorf("札のはず %+v", m)
			}
		}
	})
}
