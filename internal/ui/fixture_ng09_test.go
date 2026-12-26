package ui

import (
	"image"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sakana396/renkin_tactics/data"
	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defload"
	"github.com/sakana396/renkin_tactics/internal/defs"
	"github.com/sakana396/renkin_tactics/internal/ui/assets"
)

// 仕掛けの画面（DES-NG-28）。期待する文と順は設計書 3 章から。

var (
	uiGateClosed = tactics.Terrain{Name: "閉じた門"}
	uiGateOpen   = tactics.Terrain{Name: "開いた門", Cost: 1}
	uiDoorClosed = tactics.Terrain{Name: "閉じた扉"}
	uiDoorOpen   = tactics.Terrain{Name: "開いた扉", Cost: 1}
	uiLordApt    = tactics.Aptitude{Repair: true, Unlock: true}
	uiScoutApt   = tactics.Aptitude{Unlock: true, UnlockAdjacent: true}
)

// uiDeviceFixture は (x, y) の装置。(5, gate) の閉じた門を開く。
func uiDeviceFixture(id string, kind tactics.FixtureKind, x, y, gateY, turns int) tactics.FixtureSetup {
	return tactics.FixtureSetup{ID: id, Kind: kind, Pos: tactics.Pos{X: x, Y: y}, Turns: turns,
		Opens: []tactics.FixtureOpen{{Pos: tactics.Pos{X: 5, Y: gateY}, Terrain: uiGateOpen}}}
}

func uiDoorFixture(x, y int) tactics.FixtureSetup {
	return tactics.FixtureSetup{ID: "door", Kind: tactics.Door, Pos: tactics.Pos{X: x, Y: y},
		Opens: []tactics.FixtureOpen{{Pos: tactics.Pos{X: x, Y: y}, Terrain: uiDoorOpen}}}
}

func uiChestFixture(x, y int) tactics.FixtureSetup {
	return tactics.FixtureSetup{ID: "chest", Kind: tactics.Chest, Pos: tactics.Pos{X: x, Y: y}, ItemID: "potion", ItemName: "回復薬"}
}

// uiFixtureSetup は 8 × 8 の平地の戦闘を作る。0 は unit（主人公）、1 は味方、2 は遠くのボス。
// x=5 の列は壁で、(5, 2) が閉じた門。fixtures の扉のマスは閉じた扉にする。
func uiFixtureSetup(apt tactics.Aptitude, pos tactics.Pos, fixtures ...tactics.FixtureSetup) func() tactics.Setup {
	return func() tactics.Setup {
		grid := field(8, 8)
		for y := range grid {
			grid[y][5] = tactics.Terrain{Name: "壁"}
		}
		grid[2][5] = uiGateClosed
		for _, f := range fixtures {
			if f.Kind == tactics.Door {
				grid[f.Pos.Y][f.Pos.X] = uiDoorClosed
			}
		}
		return tactics.Setup{
			Terrain: grid,
			Units: []tactics.UnitSetup{
				{Name: "アオイ", Side: tactics.Player, Stats: tactics.Stats{HP: 20, Mov: 2}, Pos: pos, Weapon: testSword, Lord: true, Aptitude: apt},
				{Name: "ダイン", Side: tactics.Player, Stats: tactics.Stats{HP: 20, Mov: 2}, Pos: tactics.Pos{X: 0, Y: 7}, Weapon: testLance},
				{Name: "ボス", Side: tactics.Enemy, Level: 1, Stats: tactics.Stats{HP: 30, Mov: 2}, Pos: tactics.Pos{X: 7, Y: 2}, Weapon: testLance, Boss: true, AI: tactics.Hold},
			},
			Fixtures: fixtures,
		}
	}
}

func pos(x, y int) tactics.Pos { return tactics.Pos{X: x, Y: y} }

// leftCell はマス p の中心を左クリックする（Game.leftClick の経路）。
func leftCell(t *testing.T, c *Controller, p tactics.Pos) {
	t.Helper()
	sp := c.Camera().Screen(c.metrics, p)
	navGame(c).leftClick(sp.X+c.metrics.Cell/2, sp.Y+c.metrics.Cell/2)
}

// leftMenu は行動の一覧の label のボタンの中心を左クリックする（Game.leftClick の経路）。
func leftMenu(t *testing.T, c *Controller, label string) {
	t.Helper()
	labels := c.MenuLabels()
	i := slices.Index(labels, label)
	if i < 0 {
		t.Fatalf("一覧 %v に %q がない", labels, label)
	}
	_, dest, _ := c.Selection()
	r := c.Camera().MenuRectsFor(c.metrics, dest, labels)[i]
	navGame(c).leftClick((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
}

// battleInfo は、マス p にカーソルを置いたときの戦闘の右欄を返す。
func battleInfo(c *Controller, p tactics.Pos) InfoView {
	sp := c.Camera().Screen(c.metrics, p)
	return c.BattleInfoView(sp.X+c.metrics.Cell/2, sp.Y+c.metrics.Cell/2)
}

// moveTo は主人公を選んで移動先 p を選ぶ。
func moveTo(t *testing.T, c *Controller, p tactics.Pos) {
	t.Helper()
	c.Click(c.battle.Units()[0].Pos)
	c.Click(p)
	if c.State() != Moved {
		t.Fatalf("状態 %v、Moved のはず", c.State())
	}
}

// menuClick は行動の一覧の label の行を選ぶ。
func menuClick(t *testing.T, c *Controller, label string) {
	t.Helper()
	i := slices.Index(c.MenuLabels(), label)
	if i < 0 {
		t.Fatalf("一覧 %v に %q がない", c.MenuLabels(), label)
	}
	c.ClickMenu(i)
}

// endTurn は番を終えて再生を進める。
func ng09EndTurn(t *testing.T, c *Controller) {
	t.Helper()
	c.EndPhase()
	if c.State() == Idle {
		c.EndPhase()
	}
	playOut(c)
	if c.State() != Idle || c.battle.Phase != tactics.Player {
		t.Fatalf("自軍の番に戻らない: %v %v", c.State(), c.battle.Phase)
	}
}

// repairOnce は、装置の上へ移動して「直す」を 1 回行う。
func repairOnce(t *testing.T, c *Controller, at tactics.Pos) {
	t.Helper()
	moveTo(t, c, at)
	menuClick(t, c, "直す")
	c.Click(at)
	c.Click(at)
}

func infoTexts(v InfoView) []string {
	var out []string
	for _, t := range v.Texts {
		out = append(out, t.Text)
	}
	return out
}

func containsText(list []string, part string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, part) })
}

func TestFixtureUING09(t *testing.T) {
	// (1,1) に立つと、(1,0) の扉、(2,1) の宝箱、(1,2) の封じられた装置に届く。
	three := []tactics.FixtureSetup{uiDoorFixture(1, 0), uiChestFixture(2, 1), uiDeviceFixture("dev", tactics.SealedDevice, 1, 2, 2, 0)}

	t.Run("TC-DES-NG-28-01 一覧は攻撃・回復・アイテム・起動・開ける・待機の順。開けるは 1 行", func(t *testing.T) {
		staff := tactics.Weapon{Name: "杖", Type: tactics.Staff, Heal: 10, Uses: 5, MaxUses: 5, MinRange: 1, MaxRange: 2}
		setup := func() tactics.Setup {
			s := uiFixtureSetup(uiScoutApt, pos(2, 0), three...)()
			s.Units[0].Weapon, s.Units[0].Weapons = tactics.Weapon{}, []tactics.Weapon{testSword, staff}
			s.Units[0].AllowedWeaponTypes = []tactics.WeaponType{tactics.Sword, tactics.Staff}
			s.Units[0].Items = []tactics.ItemStack{{Item: testBomb, Count: 1}}
			s.Units[1].Pos = pos(0, 0)
			s.Units = append(s.Units, tactics.UnitSetup{Name: "敵", Side: tactics.Enemy, Level: 1, Stats: tactics.Stats{HP: 30, Str: 8}, Pos: pos(0, 1), Weapon: testAxe, AI: tactics.Hold})
			return s
		}
		c := newIdleWith(t, setup)
		// 敵の番で味方が傷つく。
		ng09EndTurn(t, c)
		if u := c.battle.Units()[1]; u.HP >= u.Stats.HP {
			t.Fatalf("味方が傷ついていない %d", u.HP)
		}
		leftCell(t, c, pos(2, 0))
		leftCell(t, c, pos(1, 1))
		want := []string{"攻撃", "回復", "アイテム", "起動", "開ける", "待機"}
		if got := c.MenuLabels(); !slices.Equal(got, want) {
			t.Fatalf("一覧 %v、%v のはず", got, want)
		}
		// 何にも届かない位置では仕掛けの行が出ない。
		c = newIdleWith(t, uiFixtureSetup(uiScoutApt, pos(4, 6), three...))
		moveTo(t, c, pos(4, 7))
		if got := c.MenuLabels(); !slices.Equal(got, []string{"待機"}) {
			t.Fatalf("届かない位置の一覧 %v", got)
		}
	})

	t.Run("TC-DES-NG-28-02 対象が 1 つでも選んでから決定し、選ぶと開くマスを強調する", func(t *testing.T) {
		for _, n := range []int{2, 1} {
			fs := []tactics.FixtureSetup{uiDoorFixture(1, 0), uiChestFixture(2, 1)}[:n]
			c := newIdleWith(t, uiFixtureSetup(uiScoutApt, pos(0, 1), fs...))
			leftCell(t, c, pos(0, 1))
			leftCell(t, c, pos(1, 1))
			leftMenu(t, c, "開ける")
			if c.State() != FixtureTargeting || len(c.FixtureFrames()) != n {
				t.Fatalf("状態 %v 枠 %v", c.State(), c.FixtureFrames())
			}
			leftCell(t, c, pos(1, 0))
			if p, ok := c.SelectedFixture(); !ok || p != pos(1, 0) || c.State() != FixtureTargeting || c.battle.Fixtures()[0].Done {
				t.Fatalf("1 回目は選ぶだけ: %v %v %v", p, ok, c.State())
			}
			if got := c.OpenHighlight(); !slices.Equal(got, []tactics.Pos{pos(1, 0)}) {
				t.Fatalf("開くマスの強調 %v", got)
			}
			leftCell(t, c, pos(1, 0))
			if c.State() != Playing || !c.battle.Fixtures()[0].Done {
				t.Fatalf("2 回目で確定: %v", c.State())
			}
		}
	})

	t.Run("TC-DES-NG-28-03 右クリック・Esc は対象の選択、行動の一覧の順に戻り、状態は変わらない", func(t *testing.T) {
		c := newIdleWith(t, uiFixtureSetup(uiScoutApt, pos(0, 1), three...))
		before := c.battle.Units()
		moveTo(t, c, pos(1, 1))
		menuClick(t, c, "開ける")
		c.Click(pos(1, 0))
		c.Cancel()
		if _, ok := c.SelectedFixture(); ok || c.State() != FixtureTargeting {
			t.Fatalf("1 回目の取り消し: %v", c.State())
		}
		c.Escape()
		if c.State() != Moved {
			t.Fatalf("2 回目の取り消し: %v", c.State())
		}
		if !reflect.DeepEqual(c.battle.Units(), before) || c.battle.Fixtures()[0].Done {
			t.Fatal("状態が変わった")
		}
	})

	t.Run("TC-DES-NG-28-04 修理中の主人公は移動先を選ばず直すだけの一覧。取消しで Idle", func(t *testing.T) {
		c := newIdleWith(t, uiFixtureSetup(uiLordApt, pos(1, 1), uiDeviceFixture("dev", tactics.BrokenDevice, 2, 1, 2, 3)))
		leftCell(t, c, pos(1, 1))
		leftCell(t, c, pos(2, 1))
		if _, red := c.Overlay(); len(red) == 0 {
			t.Fatal("修理中でないときは攻撃の範囲が出る")
		}
		leftMenu(t, c, "直す")
		leftCell(t, c, pos(2, 1))
		leftCell(t, c, pos(2, 1))
		playOut(c)
		ng09EndTurn(t, c)
		leftCell(t, c, pos(2, 1))
		if c.State() != Moved || !slices.Equal(c.MenuLabels(), []string{"直す"}) {
			t.Fatalf("状態 %v 一覧 %v", c.State(), c.MenuLabels())
		}
		if blue, red := c.Overlay(); len(blue) != 0 || len(red) != 0 {
			t.Fatalf("修理中に範囲が出る %v %v", blue, red)
		}
		c.Cancel()
		if c.State() != Idle {
			t.Fatalf("取り消し後 %v", c.State())
		}
	})

	t.Run("TC-DES-NG-28-05 番を終える確認の文は修理中の主人公が未行動のときだけ変わる", func(t *testing.T) {
		normal := "まだ行動していない自軍がいます。もう一度 E を押すと番を終えます"
		repair := "まだ行動していない自軍がいます（修理が進みません）。もう一度 E を押すと番を終えます"
		c := newIdleWith(t, uiFixtureSetup(uiLordApt, pos(1, 1), uiDeviceFixture("dev", tactics.BrokenDevice, 2, 1, 2, 3)))
		c.EndPhase()
		if c.Message() != normal {
			t.Fatalf("修理中でない: %q", c.Message())
		}
		c.Cancel()
		repairOnce(t, c, pos(2, 1))
		playOut(c)
		c.EndPhase()
		if c.Message() != normal {
			t.Fatalf("修理した番でほかの味方が未行動: %q", c.Message())
		}
		c.EndPhase()
		playOut(c)
		c.EndPhase()
		if c.Message() != repair || c.State() != Idle {
			t.Fatalf("修理中で未行動: %q %v", c.Message(), c.State())
		}
		turn := c.battle.Turn
		c.EndPhase()
		playOut(c)
		if c.battle.Turn != turn+1 {
			t.Fatalf("2 回目で番が終わらない: %d", c.battle.Turn)
		}
	})

	t.Run("TC-DES-NG-28-06 対象の選択の案内と注意の文", func(t *testing.T) {
		for _, turns := range []int{1, 3} {
			c := newIdleWith(t, uiFixtureSetup(uiLordApt, pos(1, 1), uiDeviceFixture("dev", tactics.BrokenDevice, 2, 1, 2, turns)))
			moveTo(t, c, pos(2, 1))
			menuClick(t, c, "直す")
			g := c.Guide()
			if g[1] != "左クリック: 直す仕掛けを選ぶ　右クリック・Esc: 戻る" || containsText(g, "離れられません") {
				t.Fatalf("未選択 %d: %q", turns, g)
			}
			c.Click(pos(2, 1))
			g = c.Guide()
			want := "壊れた装置を直す。もう一度クリックで決定　右クリック・Esc: 戻る"
			if turns == 3 {
				want = "壊れた装置を直す（0/3 → 1/3）。もう一度クリックで決定　右クリック・Esc: 戻る"
			}
			if g[1] != want {
				t.Fatalf("選択後 %q、%q のはず", g[1], want)
			}
			if note := containsText(g, "直し終えるまで、ここを離れられません"); note != (turns == 3) {
				t.Fatalf("%d ターンの注意 %v: %q", turns, note, g)
			}
			if len(g) > GuideHeight/lineHeight {
				t.Fatalf("案内欄の行数 %d", len(g))
			}
			if turns == 3 {
				// 2 回目の「直す」では注意を出さない。
				c.Click(pos(2, 1))
				playOut(c)
				ng09EndTurn(t, c)
				c.Click(pos(2, 1))
				menuClick(t, c, "直す")
				c.Click(pos(2, 1))
				g = c.Guide()
				if g[1] != "壊れた装置を直す（1/3 → 2/3）。もう一度クリックで決定　右クリック・Esc: 戻る" || containsText(g, "離れられません") {
					t.Fatalf("2 回目: %q", g)
				}
			}
		}
		c := newIdleWith(t, uiFixtureSetup(uiScoutApt, pos(0, 1), three...))
		moveTo(t, c, pos(1, 1))
		menuClick(t, c, "起動")
		if g := c.Guide(); g[1] != "左クリック: 起動する仕掛けを選ぶ　右クリック・Esc: 戻る" {
			t.Fatalf("起動: %q", g[1])
		}
		c.Click(pos(1, 2))
		if g := c.Guide(); g[1] != "古代の装置を起動する。もう一度クリックで決定　右クリック・Esc: 戻る" {
			t.Fatalf("起動の選択後: %q", g[1])
		}
		c.Cancel()
		c.Cancel()
		menuClick(t, c, "開ける")
		c.Click(pos(2, 1))
		if g := c.Guide(); g[1] != "宝箱を開ける。もう一度クリックで決定　右クリック・Esc: 戻る" {
			t.Fatalf("宝箱: %q", g[1])
		}
	})

	t.Run("TC-DES-NG-28-07 仕掛けの出来事の文", func(t *testing.T) {
		units := []tactics.Unit{{Name: "アオイ"}}
		for _, tc := range []struct {
			e    tactics.Event
			kind tactics.FixtureKind
			want string
		}{
			{tactics.Event{Progress: 1, Need: 3}, tactics.BrokenDevice, "アオイ は壊れた装置を直している（1/3）"},
			{tactics.Event{Progress: 3, Need: 3, Done: true}, tactics.BrokenDevice, "アオイ は壊れた装置を直して動かした。門が開いた"},
			{tactics.Event{Done: true}, tactics.SealedDevice, "アオイ は古代の装置を起動した。門が開いた"},
			{tactics.Event{Done: true}, tactics.Door, "アオイ は扉を開けた"},
			{tactics.Event{Done: true, Item: "回復薬"}, tactics.Chest, "アオイ は宝箱を開けた。回復薬（勝つと在庫に入る）"},
		} {
			tc.e.Kind, tc.e.Units = tactics.EventOperate, units
			if got := operateText(tc.e, tc.kind); got != tc.want {
				t.Errorf("%q、%q のはず", got, tc.want)
			}
		}
		// 再生中の案内欄に出る。
		c := newIdleWith(t, uiFixtureSetup(uiScoutApt, pos(0, 1), uiChestFixture(2, 1)))
		moveTo(t, c, pos(1, 1))
		menuClick(t, c, "開ける")
		c.Click(pos(2, 1))
		c.Click(pos(2, 1))
		for c.State() == Playing {
			if e, _, _ := c.Event(); e.Kind == tactics.EventOperate {
				break
			}
			c.Tick()
		}
		if g := c.Guide(); !slices.Contains(g, "アオイ は宝箱を開けた。回復薬（勝つと在庫に入る）") {
			t.Fatalf("案内 %q", g)
		}
	})

	t.Run("TC-DES-NG-28-08 地形の情報に仕掛けを出し、開くマスを強調する。宝箱の中身は出さない", func(t *testing.T) {
		c := newIdleWith(t, uiFixtureSetup(uiLordApt, pos(1, 1),
			uiDeviceFixture("dev", tactics.BrokenDevice, 2, 1, 2, 3), uiChestFixture(3, 3), uiDeviceFixture("sealed", tactics.SealedDevice, 3, 5, 4, 0)))
		lines := func(p tactics.Pos) []string { return infoTexts(battleInfo(c, p)) }
		// 仕掛けの行は地形の行とは別に出し、ほかの文の行と重ならない。
		terrainAndFixture := func(v InfoView) {
			t.Helper()
			var ys []int
			for _, x := range v.Texts {
				if strings.HasPrefix(x.Text, "地形: ") && !strings.Contains(x.Text, "回避") {
					t.Errorf("地形の効果が消えた %q", x.Text)
				}
				if strings.HasPrefix(x.Text, "仕掛け:") {
					ys = append(ys, x.Y)
				}
			}
			for _, x := range v.Texts {
				for _, y := range ys {
					if !strings.HasPrefix(x.Text, "仕掛け:") && x.Y < y+lineHeight && y < x.Y+lineHeight {
						t.Errorf("仕掛けの行と重なる %q", x.Text)
					}
				}
			}
			if len(ys) != 1 || !containsText(infoTexts(v), "回避") {
				t.Errorf("行 %v %q", ys, infoTexts(v))
			}
		}
		terrainAndFixture(battleInfo(c, pos(2, 1)))
		if l := lines(pos(2, 1)); !slices.Contains(l, "仕掛け: 壊れた装置　修理 0/3") {
			t.Errorf("未操作の装置 %q", l)
		}
		if l := lines(pos(3, 3)); !slices.Contains(l, "仕掛け: 宝箱") || containsText(l, "回復薬") {
			t.Errorf("未操作の宝箱 %q", l)
		}
		if l := lines(pos(3, 5)); !slices.Contains(l, "仕掛け: 古代の装置") {
			t.Errorf("古代の装置 %q", l)
		}
		x, y := int(pos(2, 1).X)*c.metrics.Cell+1, pos(2, 1).Y*c.metrics.Cell+1
		c.SetCursor(x, y)
		if got := c.OpenHighlight(); !slices.Equal(got, []tactics.Pos{pos(5, 2)}) {
			t.Errorf("強調 %v", got)
		}
		repairOnce(t, c, pos(2, 1))
		playOut(c)
		if l := lines(pos(2, 1)); !slices.Contains(l, "仕掛け: 壊れた装置　修理 1/3") {
			t.Errorf("途中 %q", l)
		}
		// 操作済み。
		c2 := newIdleWith(t, uiFixtureSetup(uiScoutApt, pos(0, 1), uiChestFixture(2, 1)))
		moveTo(t, c2, pos(1, 1))
		menuClick(t, c2, "開ける")
		c2.Click(pos(2, 1))
		c2.Click(pos(2, 1))
		playOut(c2)
		if l := infoTexts(battleInfo(c2, pos(2, 1))); !slices.Contains(l, "仕掛け: 宝箱（操作済み）") {
			t.Errorf("操作済み %q", l)
		}
	})

	t.Run("TC-DES-NG-28-09 適性の 1 行と修理中の文", func(t *testing.T) {
		lord, scout := "仕掛け: 修理・起動（上から）", "仕掛け: 起動（隣からも）"
		cat, err := defload.Load(data.Alchemy())
		if err != nil {
			t.Fatal(err)
		}
		m := NewMetrics(BaseCellSize)
		for _, tc := range []struct {
			apt  tactics.Aptitude
			want string
		}{{uiLordApt, lord}, {uiScoutApt, scout}, {tactics.Aptitude{}, ""}} {
			u := tactics.Unit{Name: "人", ClassName: "x", Aptitude: tc.apt, Alive: true}
			equip := infoTexts((Panel{Unit: &u, Page: PageEquip}).View(m))
			detail := infoTexts(DetailView(m, u, SectionStats))
			for name, list := range map[string][]string{"情報欄": equip, "詳しい画面": detail} {
				if tc.want == "" {
					if containsText(list, "仕掛け:") {
						t.Errorf("%s に適性の行 %q", name, list)
					}
				} else if !slices.Contains(list, tc.want) {
					t.Errorf("%s に %q がない: %q", name, tc.want, list)
				}
			}
		}
		// 新作の準備の画面（高解像度）。主人公は修理・起動、軽歩兵は隣からも、ほかの兵種は出ない。
		s := ng05Scenes(t, "ch01", true)
		u := s.prepareUnit(0)
		if aptitudeLine(u.Aptitude) != lord {
			t.Fatalf("主人公の適性 %+v", u.Aptitude)
		}
		hr := func() []string {
			var out []string
			for _, x := range s.prepareHiResView().Texts {
				out = append(out, x.Text)
			}
			return out
		}
		if !slices.Contains(hr(), lord) {
			t.Errorf("準備の画面に適性がない: %q", hr())
		}
		s.prepareMember = 1
		if containsText(hr(), "仕掛け:") {
			t.Errorf("適性のない兵種に行がある: %q", hr())
		}
		// 軽歩兵の準備の画面。軽歩兵のキャラは #238 で足すので、試験用の名簿に足す。
		sc := ng09ScoutScenes(t)
		i := slices.IndexFunc(sc.campaign.Roster, func(m core.Member) bool { return m.Character == "ngscout" })
		if i < 0 {
			t.Fatalf("名簿に軽歩兵がない %+v", sc.campaign.Roster)
		}
		sc.prepareMember = i
		var hrScout []string
		for _, x := range sc.prepareHiResView().Texts {
			hrScout = append(hrScout, x.Text)
		}
		if !slices.Contains(hrScout, scout) {
			t.Errorf("軽歩兵の準備の画面 %q", hrScout)
		}
		class, ok := cat.Class("scout")
		if !ok || !slices.Equal(class.Aptitudes, []string{defs.AptitudeUnlock, defs.AptitudeUnlockAdjacent}) {
			t.Fatalf("軽歩兵の適性 %v", class.Aptitudes)
		}
		// 修理中の文。
		c := newIdleWith(t, uiFixtureSetup(uiLordApt, pos(1, 1), uiDeviceFixture("dev", tactics.BrokenDevice, 2, 1, 2, 3)))
		repairOnce(t, c, pos(2, 1))
		playOut(c)
		both := func(want string) {
			t.Helper()
			if l := infoTexts(battleInfo(c, pos(2, 1))); !containsText(l, want) {
				t.Errorf("情報欄に %q がない: %q", want, l)
			}
			if l := infoTexts(c.DetailView(c.Units()[0], SectionStats)); !slices.Contains(l, want) {
				t.Errorf("詳しい画面に %q がない: %q", want, l)
			}
		}
		both("修理中 1/3（この番は直した）")
		ng09EndTurn(t, c)
		both("修理中 1/3（離れられない）")
		// 選んだまま、ほかのユニットにカーソルを合わせても、下段に出る。
		leftCell(t, c, pos(2, 1))
		if l := infoTexts(battleInfo(c, pos(0, 7))); !containsText(l, "修理中 1/3（離れられない）") {
			t.Errorf("下段に修理中の文がない %q", l)
		}
	})

	t.Run("TC-DES-NG-28-10 選ぶと、移動先のどこかから届く仕掛けだけに枠が付く", func(t *testing.T) {
		fs := []tactics.FixtureSetup{uiDoorFixture(1, 0), uiChestFixture(3, 1), uiDeviceFixture("far", tactics.SealedDevice, 4, 7, 2, 0)}
		c := newIdleWith(t, uiFixtureSetup(uiScoutApt, pos(0, 1), fs...))
		if got := c.FixtureFrames(); got != nil {
			t.Fatalf("選ぶ前の枠 %v", got)
		}
		c.Click(pos(0, 1))
		// 宝箱 (3,1) は移動 2 では乗れないが、隣の (2,1) から届く。
		if got := c.FixtureFrames(); !slices.Equal(got, []tactics.Pos{pos(1, 0), pos(3, 1)}) {
			t.Fatalf("枠 %v", got)
		}
	})

	t.Run("TC-DES-NG-28-11 誰も動かずに門が開いても危険範囲と敵の範囲を計算し直す", func(t *testing.T) {
		setup := func() tactics.Setup {
			s := uiFixtureSetup(uiLordApt, pos(4, 2), uiDeviceFixture("dev", tactics.SealedDevice, 4, 2, 2, 0))()
			s.Units[2].Pos = pos(6, 2)
			return s
		}
		c := newIdleWith(t, setup)
		c.ToggleDanger()
		// ボスは移動 2・槍（射程 1）。門 (5,2) が閉じていれば、(4,2) には (5,2) に立てないので届かない。
		if c.Danger()[pos(3, 2)] {
			t.Fatal("閉じた門の手前まで届いている")
		}
		_, red := c.ranges(2)
		if red[pos(3, 2)] {
			t.Fatal("閉じた門の手前まで敵の範囲がある")
		}
		moveTo(t, c, pos(4, 2))
		menuClick(t, c, "起動")
		c.Click(pos(4, 2))
		c.Click(pos(4, 2))
		playOut(c)
		// 開くと敵は (5,2) に立てて、隣の (4,2) にいるアオイを攻撃できる。
		if !c.Danger()[pos(4, 2)] {
			t.Fatalf("開いた門の先が危険範囲にない: %v", c.Danger())
		}
		if _, red := c.ranges(2); !red[pos(4, 2)] {
			t.Fatal("敵の範囲が計算し直されない")
		}
	})

	t.Run("TC-DES-NG-28-12 EventOperate を表示するまで、操作の前の地形と仕掛けを描く", func(t *testing.T) {
		c := newIdleWith(t, uiFixtureSetup(uiLordApt, pos(1, 2), uiDeviceFixture("dev", tactics.SealedDevice, 2, 2, 2, 0)))
		moveTo(t, c, pos(2, 2))
		menuClick(t, c, "起動")
		c.Click(pos(2, 2))
		c.Click(pos(2, 2))
		gate := pos(5, 2)
		check := func(open bool) {
			t.Helper()
			if got := c.board().TerrainAt(gate).Cost > 0; got != open {
				t.Fatalf("盤面の門 %v、%v のはず", got, open)
			}
			want := "地形: 閉じた門"
			if open {
				want = "地形: 開いた門"
			}
			if l := infoTexts(battleInfo(c, gate)); !containsText(l, want) {
				t.Fatalf("右欄の地形 %q、%q のはず", l, want)
			}
			if got := len(c.Minimap().Fixtures) == 0; got != open {
				t.Fatalf("ミニマップの点 %v", c.Minimap().Fixtures)
			}
			ov := c.MapOverview()
			i := slices.IndexFunc(ov.Cells, func(x OverviewCell) bool { return x.Terrain.Name == "閉じた門" })
			if (i < 0) != open || len(ov.Fixtures) != 1 || ov.Fixtures[0].Done != open {
				t.Fatalf("全体図 門 %d 札 %v", i, ov.Fixtures)
			}
			if m := c.FixtureMarks(); len(m) != 1 || m[0].Done != open {
				t.Fatalf("盤面の札 %v", m)
			}
		}
		seen := false
		for c.State() == Playing {
			if e, _, _ := c.Event(); e.Kind == tactics.EventOperate {
				seen = true
			}
			check(seen)
			c.Tick()
		}
		if !seen {
			t.Fatal("EventOperate がない")
		}
		check(true)
	})

	t.Run("TC-DES-NG-28-13 配置・戦闘・下見・全体図・ミニマップはその時点の仕掛けを出し、一覧の行は直す → 壊れた装置", func(t *testing.T) {
		c := newIdleWith(t, uiFixtureSetup(uiLordApt, pos(1, 1), uiDeviceFixture("dev", tactics.BrokenDevice, 2, 1, 2, 1), uiChestFixture(3, 3)))
		repairOnce(t, c, pos(2, 1))
		playOut(c)
		done := func(marks []FixtureMark) []bool {
			var out []bool
			for _, m := range marks {
				out = append(out, m.Done)
			}
			return out
		}
		if got := done(c.FixtureMarks()); !slices.Equal(got, []bool{true, false}) {
			t.Fatalf("戦闘 %v", got)
		}
		if got := done(c.MapOverview().Fixtures); !slices.Equal(got, []bool{true, false}) {
			t.Fatalf("全体図 %v", got)
		}
		if got := c.Minimap().Fixtures; len(got) != 1 {
			t.Fatalf("ミニマップ %v", got)
		}
		c.OpenRewind()
		h := c.battle.History()
		i := slices.IndexFunc(h, func(e tactics.HistoryEntry) bool { return e.Action == tactics.Operate })
		if got, want := c.rewindLabel(h[i]), "1T 自軍 アオイ 移動・直す → 壊れた装置"; got != want {
			t.Fatalf("行 %q、%q のはず", got, want)
		}
		c.rewindSelect(i)
		b := c.RewindBoard()
		if !b.Available {
			t.Fatal("下見がない")
		}
		if got := done(fixtureMarks(c.metrics, b.Board.Fixtures(), c.Camera())); !slices.Equal(got, []bool{false, false}) {
			t.Fatalf("下見 %v", got)
		}
		if got := c.Minimap().Fixtures; len(got) != 2 {
			t.Fatalf("下見のミニマップ %v", got)
		}

		// 配置: 新作の 1 章のマップに仕掛けを足した目録で確かめる。
		s := ng09DeployScenes(t)
		v := s.View()
		if v.Deploy == nil || len(v.Deploy.Board.Fixtures()) != 1 {
			t.Fatalf("配置の仕掛け %+v", v.Deploy)
		}
		if v.Minimap == nil || len(v.Minimap.Fixtures) != 1 {
			t.Fatalf("配置のミニマップ %+v", v.Minimap)
		}
		if ov, ok := s.DeployMapOverview(); !ok || len(ov.Fixtures) != 1 {
			t.Fatalf("配置の全体図 %+v", ov.Fixtures)
		}
		// 味方を選んで、右欄を必ず出してから確かめる。
		s.deploySelected = 0
		s.SetDeployCursor(cellCenterAt(s.metrics, s.deployCamera, v.Deploy.Board.Fixtures()[0].Pos))
		v = s.View()
		if v.Info == nil {
			t.Fatal("配置の右欄がない")
		}
		l := infoTexts(*v.Info)
		if !slices.Contains(l, "仕掛け: 宝箱") || !containsText(l, "回避") {
			t.Fatalf("配置の情報 %q", l)
		}
	})

	t.Run("TC-DES-NG-28-14 章の結果の宝箱の行は、開けたときだけ報酬の次の行", func(t *testing.T) {
		s := ng05Scenes(t, "ch01", false)
		s.scene, s.storyChapter = Result, 0
		s.result = core.ChapterResult{Chests: []defs.ItemCount{{Item: "potion", Count: 1}}}
		find := func() (SceneText, bool) {
			for _, x := range s.View().Texts {
				if strings.HasPrefix(x.Text, "宝箱") {
					return x, true
				}
			}
			return SceneText{}, false
		}
		item, _ := s.cfg.Catalog.Item("potion")
		x, ok := find()
		if !ok || x.Text != "宝箱: "+item.Name+" ×1 を在庫に入れた" || x.Y != 468 {
			t.Fatalf("行 %+v %v", x, ok)
		}
		s.result.Chests = nil
		if x, ok := find(); ok {
			t.Fatalf("開けていないのに行がある %+v", x)
		}
	})

	t.Run("TC-DES-NG-28-15 地形 4 種の絵とタイル、札、軽歩兵の代替表示", func(t *testing.T) {
		cat, err := defload.Load(data.Alchemy())
		if err != nil {
			t.Fatal(err)
		}
		imgs, err := assets.Load()
		if err != nil {
			t.Fatal(err)
		}
		a := NewArtStore(nil, nil, cat)
		seen := map[assets.Tile]bool{}
		for _, id := range []string{"gate_closed", "gate_open", "door_closed", "door_open"} {
			d, ok := cat.Terrain(id)
			if !ok {
				t.Fatalf("地形 %s がない", id)
			}
			if a.TerrainImage(d.Name, 0, 0) == nil {
				t.Errorf("%s の仮の絵がない", id)
			}
			tile, ok := terrainTile(tactics.Terrain{Name: d.Name, Cost: d.Cost})
			if !ok || !tile.Rect().In(imgs[tile.Sheet].Bounds()) || seen[tile] {
				t.Errorf("%s のタイル %v %v", id, tile, ok)
			}
			seen[tile] = true
		}
		labels := map[tactics.FixtureKind]string{tactics.BrokenDevice: "修", tactics.SealedDevice: "装", tactics.Door: "扉", tactics.Chest: "箱"}
		for k, want := range labels {
			marks := fixtureMarks(NewMetrics(BaseCellSize), []tactics.Fixture{{FixtureSetup: tactics.FixtureSetup{Kind: k}}}, Camera{Width: 16, Height: 16})
			if len(marks) != 1 || marks[0].Label != want || !marks[0].Rect.In(image.Rect(0, 0, 32, 32)) {
				t.Errorf("%v の札 %+v", k, marks)
			}
			if fixtureBadgeColor(marks[0]) == fixtureBadgeColor(FixtureMark{Kind: k, Done: true}) {
				t.Errorf("%v の操作済みが同じ色", k)
			}
		}
		if m := fixtureMarks(NewMetrics(BaseCellSize), []tactics.Fixture{{FixtureSetup: tactics.FixtureSetup{Kind: tactics.Door}, Done: true}}, Camera{Width: 16, Height: 16}); len(m) != 0 {
			t.Errorf("開いた扉の札 %v", m)
		}
		cls, ok := cat.Class("scout")
		if !ok {
			t.Fatal("軽歩兵がない")
		}
		u := tactics.Unit{ClassName: cls.Name, Side: tactics.Player, Weapons: []tactics.Weapon{testSword}}
		if tile := unitTile(u); !tile.Rect().In(imgs[tile.Sheet].Bounds()) {
			t.Errorf("軽歩兵の絵 %v", tile)
		}
	})
}

// cellCenterAt はカメラ cam でのマス p の中心の画面の座標を返す。
func cellCenterAt(m Metrics, cam Camera, p tactics.Pos) (int, int) {
	sp := cam.Screen(m, p)
	return sp.X + m.Cell/2, sp.Y + m.Cell/2
}

// ng09Scenes は、新作の定義の写しを edit で直した目録で、1 章の準備の場面まで進める。
func ng09Scenes(t *testing.T, hires bool, edit func(fstest.MapFS)) *SceneController {
	t.Helper()
	m := fstest.MapFS{}
	err := fs.WalkDir(data.Alchemy(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(data.Alchemy(), p)
		m[p] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	edit(m)
	cat, err := defload.Load(m)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSceneController(Config{Catalog: cat, Store: &memoryStore{}, NextSeed: func() uint64 { return 7 }, HiRes: hires, StartChapter: "ch01"})
	s.Choose(0)
	s.Choose(0)
	for i := 0; i < 200 && (s.Scene() == Story || s.Scene() == Joined); i++ {
		s.Advance()
	}
	return s
}

// ng09Replace は写しの file の old を new に 1 か所だけ置き換える。
func ng09Replace(t *testing.T, m fstest.MapFS, file, old, new string) {
	t.Helper()
	src := string(m[file].Data)
	if !strings.Contains(src, old) {
		t.Fatalf("%s に %q がない", file, old)
	}
	m[file].Data = []byte(strings.Replace(src, old, new, 1))
}

// ng09ScoutScenes は、初めの名簿に試験用の軽歩兵を足した高解像度の準備の場面を返す。
func ng09ScoutScenes(t *testing.T) *SceneController {
	t.Helper()
	return ng09Scenes(t, true, func(m fstest.MapFS) {
		ng09Replace(t, m, "characters.toml", "[[characters]]\nid = \"aoi\"", "[[characters]]\nid = \"ngscout\"\nname = \"軽\"\nclass = \"scout\"\nweapon = \"iron_sword\"\n\n[[characters]]\nid = \"aoi\"")
		ng09Replace(t, m, "game.toml", `party = ["aoi", "dain", "tori", "nemu"]`, `party = ["aoi", "dain", "tori", "ngscout"]`)
	})
}

// ng09DeployScenes は、新作の 1 章のマップに宝箱を 1 つ足した目録で、配置の場面まで進める。
func ng09DeployScenes(t *testing.T) *SceneController {
	t.Helper()
	s := ng09Scenes(t, false, func(m fstest.MapFS) {
		src := string(m["maps.toml"].Data)
		// ch01 の定義の終わり（次の [[maps]] の前）に宝箱を足す。
		start := strings.Index(src, `id = "ch01"`)
		next := start + strings.Index(src[start:], "\n[[maps]]\n")
		chest := "\n[[maps.fixtures]]\nid = \"box\"\nkind = \"chest\"\nx = 1\ny = 15\nitem = \"potion\"\n"
		m["maps.toml"].Data = []byte(src[:next] + chest + src[next:])
	})
	s.enterDeploy()
	return s
}
