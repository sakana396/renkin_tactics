package ui

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sakana396/renkin_tactics/data"
	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defload"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

// deployIt10 は本体の定義 fsys の章 chapter を、配置の場面まで進める。
func deployIt10(t *testing.T, fsys fs.FS, hires bool, chapter string) *SceneController {
	t.Helper()
	cat, err := defload.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSceneController(Config{Catalog: cat, Store: &memoryStore{}, NextSeed: func() uint64 { return 7 }, HiRes: hires, StartChapter: chapter})
	s.Choose(0)
	s.Choose(0)
	for i := 0; i < 200 && (s.Scene() == Story || s.Scene() == Joined); i++ {
		s.Advance()
	}
	s.enterDeploy()
	if s.Scene() != Deploy {
		t.Fatal("配置でない", s.Scene())
	}
	return s
}

// zocCellIt10 は、ZOC を持つ味方の隣で、ユニットがなく出撃マスでもないマスと、味方の 1 人のマスを返す。
func zocCellIt10(t *testing.T, s *SceneController) (cell, ally tactics.Pos) {
	t.Helper()
	d := s.View().Deploy
	for _, u := range d.Units {
		if u.Side != tactics.Player || !slices.ContainsFunc(u.ClassSkills, func(k tactics.Skill) bool { return k.Effect == tactics.ZOC }) {
			continue
		}
		for _, p := range []tactics.Pos{{X: u.Pos.X - 1, Y: u.Pos.Y}, {X: u.Pos.X + 1, Y: u.Pos.Y}, {X: u.Pos.X, Y: u.Pos.Y - 1}, {X: u.Pos.X, Y: u.Pos.Y + 1}} {
			if zocNoteAt(d.Board, p) != "" && !slices.Contains(d.Slots, p) && !slices.ContainsFunc(d.Units, func(o tactics.Unit) bool { return o.Pos == p }) {
				return p, u.Pos
			}
		}
	}
	t.Fatal("前提: ZOC の隣の出撃マスでないマスがない")
	return
}

// pointDeployIt10 はマス p の画面の座標を返す（カメラを p に向ける）。
func pointDeployIt10(s *SceneController, p tactics.Pos) (int, int) {
	s.deployCamera.Focus(p)
	return cellCenterAt(s.metrics, s.deployCamera, p)
}

// requireApartIt10 は、場面の文どうし、文とボタンが重ならないことを確かめる。
func requireApartIt10(t *testing.T, v SceneView) {
	t.Helper()
	rect := func(tx SceneText) image.Rectangle { return rectOfText(tx.X, tx.Y, tx.Text, tx.Big) }
	for i, a := range v.Texts {
		for _, b := range v.Texts[i+1:] {
			if rect(a).Overlaps(rect(b)) {
				t.Errorf("文が重なる %q %v / %q %v", a.Text, rect(a), b.Text, rect(b))
			}
		}
		for _, b := range v.Buttons {
			if rect(a).Overlaps(b.Rect) {
				t.Errorf("文 %q %v がボタン %q と重なる", a.Text, rect(a), b.Label)
			}
		}
	}
}

func countNoteIt10(v SceneView) (n int) {
	for _, tx := range v.Texts {
		if strings.HasSuffix(tx.Text, "の隣: +1") {
			n++
		}
	}
	return n
}

func TestDeployNoticeAndZOCNote(t *testing.T) {
	t.Run("TC-FR-CMP-11-15 注意文が出る間は移動費の説明を出さず、消えれば出す", func(t *testing.T) {
		for _, chapter := range []string{"ch01", "ch04"} {
			s := deployIt10(t, data.Alchemy(), true, chapter)
			cell, ally := zocCellIt10(t, s)
			x, y := pointDeployIt10(s, ally)
			s.SetDeployCursor(x, y)
			s.Click(x, y)
			x, y = pointDeployIt10(s, cell)
			s.SetDeployCursor(x, y)
			if countNoteIt10(s.View()) != 1 {
				t.Fatalf("%s 前提: 移動費の説明がない", chapter)
			}
			s.Click(x, y)
			v := s.View()
			if !strings.Contains(viewStrings(v), "出撃のマスを選んでください") {
				t.Fatalf("%s 前提: 注意文がない", chapter)
			}
			requireApartIt10(t, v)
			if n := countNoteIt10(v); n != 0 {
				t.Errorf("%s 注意文の間の説明 = %d 件", chapter, n)
			}
			// 出撃マスをクリックすると注意文が消え、説明が戻る。
			ax, ay := pointDeployIt10(s, ally)
			s.SetDeployCursor(ax, ay)
			s.Click(ax, ay)
			x, y = pointDeployIt10(s, cell)
			s.SetDeployCursor(x, y)
			v = s.View()
			if strings.Contains(viewStrings(v), "出撃のマスを選んでください") || countNoteIt10(v) != 1 {
				t.Errorf("%s 注意文が消えたあと: %q", chapter, viewStrings(v))
			}
		}
	})
}

func TestZOCNoteClassName(t *testing.T) {
	t.Run("TC-FR-UNT-09-32 移動費の説明の兵種名は作品に合わせる", func(t *testing.T) {
		for _, tc := range []struct {
			fsys  fs.FS
			hires bool
			want  string
		}{
			{data.Alchemy(), true, "相手の重装兵の隣: +1"},
			{data.Base(), false, "相手の重騎士の隣: +1"},
		} {
			s := deployIt10(t, tc.fsys, tc.hires, "ch01")
			cell, _ := zocCellIt10(t, s)
			x, y := pointDeployIt10(s, cell)
			s.SetDeployCursor(x, y)
			if v := s.View(); !strings.Contains(viewStrings(v), tc.want) {
				t.Errorf("配置に %q がない: %q", tc.want, viewStrings(v))
			}
			s.Choose(0)
			if s.Scene() != Battle {
				t.Fatal("戦闘でない", s.Scene())
			}
			c := s.battle
			for i := 0; i < 2000 && c.State() == Playing; i++ {
				c.Tick()
			}
			c.camera.Focus(cell)
			if !hasText(c.Panel(cell, true).View(s.metrics), tc.want) {
				t.Errorf("情報欄に %q がない", tc.want)
			}
			px, py := cellCenterAt(s.metrics, c.Camera(), cell)
			if !hasText(c.BattleInfoView(px, py), tc.want) {
				t.Errorf("戦闘の右欄に %q がない", tc.want)
			}
		}
	})
}

func TestZOCNoteTwoClasses(t *testing.T) {
	t.Run("TC-FR-UNT-09-32 兵種名が 2 種類なら「・」でつなぎ、倒れたユニットは数えない", func(t *testing.T) {
		zoc := []tactics.Skill{{Name: "通せんぼ", Effect: tactics.ZOC}}
		sure := tactics.Weapon{Name: "剣", Type: tactics.Sword, Might: 50, Hit: 300, MinRange: 1, MaxRange: 1}
		enemy := func(class string, hp int, p tactics.Pos) tactics.UnitSetup {
			return tactics.UnitSetup{Name: class, ClassName: class, Side: tactics.Enemy, Level: 1, Stats: tactics.Stats{HP: hp}, Pos: p, Weapon: testLance, ClassSkills: zoc, AI: tactics.Hold}
		}
		b, _, err := tactics.New(tactics.Setup{Terrain: field(4, 3), Units: []tactics.UnitSetup{
			{Name: "主人公", Side: tactics.Player, Lord: true, Stats: tactics.Stats{HP: 30}, Pos: tactics.Pos{X: 0, Y: 0}, Weapon: sure},
			enemy("門番", 1, tactics.Pos{X: 1, Y: 0}),
			enemy("重装兵", 30, tactics.Pos{X: 1, Y: 2}),
			{Name: "ボス", Side: tactics.Enemy, Level: 1, Boss: true, Stats: tactics.Stats{HP: 30}, Pos: tactics.Pos{X: 3, Y: 2}, Weapon: testLance, AI: tactics.Hold},
		}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		cell := tactics.Pos{X: 1, Y: 1}
		if got := zocNoteAt(b.BoardView(), cell); got != "相手の門番・重装兵の隣: +1" {
			t.Errorf("2 種類の隣 = %q", got)
		}
		if _, err := b.Act(tactics.Command{Unit: 0, To: tactics.Pos{X: 0, Y: 0}, Action: tactics.Attack, Target: 1}); err != nil {
			t.Fatal(err)
		}
		if b.BoardView().Units()[1].Alive {
			t.Fatal("前提: 門番が倒れていない")
		}
		if got := zocNoteAt(b.BoardView(), cell); got != "相手の重装兵の隣: +1" {
			t.Errorf("片方が倒れた隣 = %q", got)
		}
	})
}

func TestResultSaveWarningWithChest(t *testing.T) {
	t.Run("TC-DES-NG-28-23 結果の画面でセーブ失敗の警告が宝箱の行と重ならない", func(t *testing.T) {
		const short = "セーブできませんでした: access denied"
		long := "セーブできませんでした: " + strings.Repeat("rename C:/Users/player/AppData/Roaming/renkin/save.tmp ", 2) + "Access is denied."
		// Windows の既定の保存先で置き換えに失敗したときの文の形（savefile.Store.Write）。パスが 3 回入って 3 行になる。
		const dir = `C:\Users\player\AppData\Roaming\renkin_tactics`
		replace := fmt.Sprintf("セーブできませんでした: %v", fmt.Errorf("セーブを置き換える %q: %w", dir+`\save.json`,
			&os.LinkError{Op: "rename", Old: dir + `\save-1234567890.tmp`, New: dir + `\save.json`, Err: errors.New("Access is denied.")}))
		if n := len(wrapSceneText(replace)); n != 3 {
			t.Fatalf("前提: 置き換えの失敗の文が %d 行", n)
		}
		for _, warning := range []string{short, long, replace} {
			for _, chest := range []bool{true, false} {
				s := deployIt10(t, data.Alchemy(), true, "ch04")
				s.scene, s.storyChapter = Result, 3
				s.result = core.ChapterResult{Reward: []defs.ItemCount{{Item: "potion", Count: 1}}}
				if chest {
					s.result.Chests = []defs.ItemCount{{Item: "tonic_power", Count: 1}}
				}
				s.saveWarning = warning
				v := s.View()
				requireApartIt10(t, v)
				i := slices.IndexFunc(v.Texts, func(tx SceneText) bool { return strings.HasPrefix(tx.Text, "セーブできません") })
				want := 476
				if chest {
					want = 492
				}
				if i < 0 || v.Texts[i].Y != want {
					t.Errorf("宝箱 %v: 警告の位置 %d, want %d", chest, v.Texts[i].Y, want)
				}
			}
		}
	})
}
