package ui

import (
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sakana396/renkin_tactics/data"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defload"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

func TestNG10SkillDescriptions(t *testing.T) {
	for _, tc := range []struct {
		sk   tactics.Skill
		want string
	}{
		{tactics.Skill{Name: "遠投", Effect: tactics.LongThrow, Range: 1}, "投げる爆弾の距離 +1"},
		{tactics.Skill{Name: "連携", Effect: tactics.Teamwork, Power: 2, Guard: 2}, "上下左右の隣に味方がいると、与えるダメージ +2、受けるダメージ −2"},
		{tactics.Skill{Name: "届け上手", Effect: tactics.ReachOut, Range: 2}, "使う剛力薬・粘着瓶の届く距離 +2"},
		{tactics.Skill{Name: "一撃離脱", Effect: tactics.HitAndRun}, "攻撃のあと、残りの移動力で動ける"},
		{tactics.Skill{Name: "再移動", Effect: tactics.Canto}, "攻撃・回復・道具のあと、残りの移動で動ける"},
	} {
		t.Run("TC-DES-NG-31-03 "+tc.sk.Name, func(t *testing.T) {
			u := tactics.Unit{Name: "試験", Skill: tc.sk}
			if got := skillDescription(tc.sk); got != tc.want {
				t.Fatalf("説明 %q、期待値 %q", got, tc.want)
			}
			views := []InfoView{
				DetailView(baseMetrics(), u, SectionSkills),
				twoTierInfo(baseMetrics(), []tactics.Unit{u}, 0, 0, nil),
			}
			// 折り返しで行頭の空白が省かれるので、空白を除いて本文を比較する。
			compact := func(s string) string { return strings.Join(strings.Fields(s), "") }
			if tc.sk.Effect == tactics.Canto {
				// 旧作の再移動は、右欄の 1 行に入らない分を「…」で切る今までの表示のまま変えない（DES-NG10 2.4 節）。
				old := fitRewind(tc.sk.Name+"　"+tc.want, summaryWide)
				if !slices.Contains(infoTexts(views[1]), old) {
					t.Errorf("右欄に旧作の表示 %q がない: %q", old, infoTexts(views[1]))
				}
				views = views[:1]
			}
			for _, view := range views {
				if text := compact(strings.Join(infoTexts(view), "")); !strings.Contains(text, compact(tc.want)) {
					t.Errorf("説明が欠けた: %s", text)
				}
			}
		})
	}
	// 実際に描く準備の画面で、説明の全文を確かめる。一撃離脱は本体に持ち主がいないので、試験用の名簿で弓兵に持たせる。
	for _, tc := range []struct{ member, name, want string }{
		{"aoi", "遠投", "投げる爆弾の距離 +1"},
		{"tori", "連携", "上下左右の隣に味方がいると、与えるダメージ +2、受けるダメージ −2"},
		{"haru", "届け上手", "使う剛力薬・粘着瓶の届く距離 +2"},
		{"nemu", "一撃離脱", "攻撃のあと、残りの移動力で動ける"},
	} {
		t.Run("TC-DES-NG-31-03 準備の画面 "+tc.name, func(t *testing.T) {
			s := ng05Scenes(t, "ch02", true)
			if tc.member == "nemu" {
				s.cfg.Catalog = ng10CatalogWithHitAndRun(t)
			}
			selectCharacter(t, s, tc.member)
			var parts []string
			for _, tx := range s.prepareHiResView().Texts {
				parts = append(parts, tx.Text)
			}
			compact := func(s string) string { return strings.Join(strings.Fields(s), "") }
			if text := compact(strings.Join(parts, "")); !strings.Contains(text, compact(tc.want)) {
				t.Errorf("説明が欠けた: %s", text)
			}
		})
	}
	t.Run("TC-DES-NG-31-01 準備と戦闘の変換", func(t *testing.T) {
		s := ng05Scenes(t, "ch02", true)
		var members []int
		for i := range s.campaign.Roster {
			members = append(members, i)
		}
		sortie, _, err := s.campaign.StartBattle(members, 1)
		if err != nil {
			t.Fatal(err)
		}
		for i, u := range sortie.Battle.Units()[:len(members)] {
			p := s.prepareUnit(i)
			if p.Skill != u.Skill || !slices.Equal(p.ClassSkills, u.ClassSkills) {
				t.Errorf("%s: 準備 %+v %+v、戦闘 %+v %+v", u.Name, p.Skill, p.ClassSkills, u.Skill, u.ClassSkills)
			}
		}
	})
}

// selectCharacter は、名簿のキャラ id を準備の画面で選ぶ。
func selectCharacter(t *testing.T, s *SceneController, id string) {
	t.Helper()
	for i, m := range s.campaign.Roster {
		if m.Character == id {
			s.prepareMember = i
			return
		}
	}
	t.Fatalf("名簿に %s がいない", id)
}

// ng10CatalogWithHitAndRun は、新作の定義の弓兵のスキルを一撃離脱に差し替えた試験用の目録を返す。
func ng10CatalogWithHitAndRun(t *testing.T) *defs.Catalog {
	t.Helper()
	names, err := fs.Glob(data.Alchemy(), "*.toml")
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{}
	for _, name := range names {
		b, err := fs.ReadFile(data.Alchemy(), name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "characters.toml" {
			before := string(b)
			b = []byte(strings.Replace(before, `skill = "snipe"`, `skill = "hit_and_run"`, 1))
			if string(b) == before {
				t.Fatal("差し替える行がない")
			}
		}
		files[name] = &fstest.MapFile{Data: b}
	}
	cat, err := defload.Load(files)
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func TestNG10ForecastSkills(t *testing.T) {
	t.Run("TC-DES-NG-31-04 狙撃の直後と反撃できない側の guard", func(t *testing.T) {
		for _, counter := range []bool{false, true} {
			setup := func() tactics.Setup {
				s := bombSetup()
				s.Units[0].Pos = tactics.Pos{X: 3, Y: 2}
				s.Units[1].Pos = tactics.Pos{X: 3, Y: 1}
				s.Units[3].Pos = tactics.Pos{X: 4, Y: 2}
				s.Units[4].Pos = tactics.Pos{X: 4, Y: 3}
				team := tactics.Skill{Name: "連携", Effect: tactics.Teamwork, Power: 2, Guard: 2}
				w := tactics.Weapon{Name: "槍", Type: tactics.Lance, Might: 7, Hit: 70, MinRange: 1, MaxRange: 1}
				for _, i := range []int{0, 3} {
					u := &s.Units[i]
					u.Stats = tactics.Stats{HP: 30, Str: 6, Def: 3, Spd: 5}
					u.Weapon, u.Skill = w, team
				}
				s.Units[0].ClassSkills = []tactics.Skill{{Name: "狙撃", Effect: tactics.Snipe, Hit: 20}}
				if !counter {
					s.Units[3].Weapon.MinRange, s.Units[3].Weapon.MaxRange = 2, 2
				}
				return s
			}
			c := newIdleWith(t, setup)
			f, err := c.Battle().Forecast(tactics.Command{To: tactics.Pos{X: 3, Y: 2}, Target: 3, Action: tactics.Attack})
			if err != nil {
				t.Fatal(err)
			}
			target(t, c, tactics.Pos{X: 3, Y: 2}, tactics.Pos{X: 4, Y: 2})
			w, ok := c.ForecastWindow()
			if !ok {
				t.Fatal("予測の窓がない")
			}
			// スキルの欄の文を、攻め手（左の列）と守り手（右の列）に分けてつなぐ。
			var attacker, defender string
			for _, tx := range w.View.Texts {
				if tx.Style != StyleSkill {
					continue
				}
				if tx.X == w.Rect.Min.X+16 {
					attacker += tx.Text
				} else {
					defender += tx.Text
				}
			}
			if !strings.Contains(attacker, "狙撃・連携") || strings.Contains(defender, "連携") != counter {
				t.Fatalf("予測の窓（反撃 %v）: 攻め手 %q、守り手 %q", counter, attacker, defender)
			}
			if f.Attacker.Damage != 10 || !slices.Equal(forecastSkills(f.Attacker), []string{"狙撃", "連携"}) || slices.Contains(forecastSkills(f.Defender), "連携") != counter {
				t.Fatalf("予測: %+v", f)
			}
		}
	})
}

func TestNG10ItemDisplays(t *testing.T) {
	t.Run("TC-DES-NG-31-05 大きな爆弾の一覧・案内・枠・準備", func(t *testing.T) {
		s := ng05Scenes(t, "ch01", true)
		s.setPrepareTab(TabItems)
		s.campaign.Stock = append(s.campaign.Stock, defs.ItemCount{Item: "bomb_large", Count: 1})
		getText := func() string {
			var parts []string
			for _, tx := range handDetailTexts(s.prepareHiResView()) {
				parts = append(parts, tx.Text)
			}
			return strings.Join(parts, "")
		}
		hand := s.prepareHiResView().Hand[4].Rect
		s.prepareCursor = hand.Min.Add(hand.Size().Div(2))
		if got := getText(); !strings.Contains(got, "投げる 4") {
			t.Fatalf("手持ちの距離: %q", got)
		}
		clickStockRow(t, s, "bomb_large")
		if got := getText(); !strings.Contains(got, "投げる 3") {
			t.Fatalf("在庫の距離: %q", got)
		}
		c := newIdleWith(t, func() tactics.Setup {
			setup := bombSetup()
			setup.Units[0].Skill = tactics.Skill{Name: "遠投", Effect: tactics.LongThrow, Range: 1}
			setup.Units[0].Items[0].Item.BlastRadius = 2
			return setup
		})
		c.itemHelp = true
		g := &Game{metrics: c.metrics, ctrl: c}
		at := tactics.Pos{X: 2, Y: 2}
		g.leftClick(cellCenter(at))
		g.leftClick(cellCenter(at))
		clickMenuLabel(t, g, "アイテム")
		if got := c.MenuLabels(); len(got) != 1 || !strings.Contains(got[0], "投げる 4") {
			t.Fatal(got)
		}
		clickMenuLabel(t, g, c.MenuLabels()[0])
		end, out := tactics.Pos{X: 6, Y: 2}, tactics.Pos{X: 7, Y: 2}
		_, red := c.Overlay()
		if !red[end] || red[out] || !strings.Contains(c.itemHelpLine(), "投げる 4") {
			t.Fatal("枠または案内の距離が違う")
		}
		before := c.Battle().Units()
		g.leftClick(cellCenter(out))
		if c.blastPicked || !strings.Contains(c.message, "4 マス") {
			t.Fatal(c.message)
		}
		g.leftClick(cellCenter(end))
		if f, ok := c.BombForecast(); !ok || f.Center != end {
			t.Fatalf("上限の予想: %+v %v", f, ok)
		}
		c.Escape()
		c.Escape()
		if !reflect.DeepEqual(c.Battle().Units(), before) {
			t.Fatal("仮選択で状態が変化")
		}
	})
	t.Run("TC-DES-NG-31-05 戦闘の詳しい画面", func(t *testing.T) {
		c := newIdleWith(t, func() tactics.Setup {
			setup := bombSetup()
			setup.Units[0].Skill = tactics.Skill{Name: "遠投", Effect: tactics.LongThrow, Range: 1}
			setup.Units[0].Items[0].Item.ThrowRange = 4
			return setup
		})
		if text := strings.Join(infoTexts(c.DetailView(0, SectionWeapons)), "\n"); !strings.Contains(text, "投げる 5") {
			t.Fatalf("戦闘の詳しい画面の距離: %s", text)
		}
	})
	t.Run("TC-DES-NG-31-05 配置の詳しい画面", func(t *testing.T) {
		s := ng05Scenes(t, "ch01", true)
		s.enterDeploy()
		for _, u := range s.View().Deploy.Units {
			if u.Name != "アオイ" {
				continue
			}
			// アオイの小さな爆弾は、基本の 4 ＋ 遠投 1。
			text := strings.Join(infoTexts(DetailView(NewMetrics(HiResCellSize), u, SectionWeapons)), "\n")
			if !strings.Contains(text, "投げる 5") {
				t.Fatalf("配置の詳しい画面の距離: %s", text)
			}
			return
		}
		t.Fatal("配置にアオイがいない")
	})
	t.Run("TC-DES-NG-31-05 準備の手持ちの薬・瓶", func(t *testing.T) {
		s := ng05Scenes(t, "ch02", true)
		selectCharacter(t, s, "haru")
		s.campaign.Roster[s.prepareMember].Items = []defs.ItemCount{{Item: "tonic_power", Count: 1}, {Item: "snare_bottle", Count: 1}}
		// 手持ちの枠は、武器 2 本のあとに剛力薬、粘着瓶。
		for slot, want := range map[int]string{2: "距離 0〜5", 3: "距離 1〜6"} {
			hand := s.prepareHiResView().Hand[slot].Rect
			s.prepareCursor = hand.Min.Add(hand.Size().Div(2))
			var parts []string
			for _, tx := range handDetailTexts(s.prepareHiResView()) {
				parts = append(parts, tx.Text)
			}
			if text := strings.Join(parts, ""); !strings.Contains(text, want) {
				t.Errorf("手持ちの枠 %d: %q（期待 %s）", slot, text, want)
			}
		}
	})
	t.Run("TC-DES-NG-31-05 薬・瓶の補正後の上限と基礎距離の区別", func(t *testing.T) {
		for k, at := range []tactics.Pos{{X: 7, Y: 2}, {X: 7, Y: 3}} {
			c := newIdleWith(t, func() tactics.Setup {
				setup := itemNG06Setup()
				setup.Units[0].Skill = tactics.Skill{Name: "届け上手", Effect: tactics.ReachOut, Range: 2}
				setup.Units[1].Pos = tactics.Pos{X: 7, Y: 2}
				setup.Units[3].Pos = tactics.Pos{X: 7, Y: 3}
				return setup
			})
			c.itemHelp = true
			g := &Game{metrics: c.metrics, ctrl: c}
			from := tactics.Pos{X: 2, Y: 2}
			g.leftClick(cellCenter(from))
			g.leftClick(cellCenter(from))
			clickMenuLabel(t, g, "アイテム")
			want := []string{"距離 0〜5", "距離 1〜6"}[k]
			labels := c.MenuLabels()
			if len(labels) != 2 || !strings.Contains(labels[k], want) {
				t.Fatal(labels)
			}
			clickMenuLabel(t, g, labels[k])
			before := c.Battle().Units()
			g.leftClick(cellCenter(at))
			if guide := c.itemHelpLine(); !strings.Contains(guide, want) || !strings.Contains(guide, "次の自軍開始まで") || c.State() != ItemTargeting || c.target < 0 {
				t.Fatalf("対象と案内: %v %d %s", c.State(), c.target, guide)
			}
			c.Escape()
			if !reflect.DeepEqual(c.Battle().Units(), before) {
				t.Fatal("仮選択で状態が変化")
			}
		}
	})
}

func TestNG10HitAndRunUI(t *testing.T) {
	for _, how := range []string{"移動", "Esc", "道具"} {
		t.Run("TC-DES-NG-31-06 "+how, func(t *testing.T) {
			c := newIdleWith(t, func() tactics.Setup {
				s := cantoSetup()
				s.Units[1].ClassSkills = nil
				s.Units[1].Skill = tactics.Skill{Name: "一撃離脱", Effect: tactics.HitAndRun}
				s.Units[1].Items = []tactics.ItemStack{{Item: testBomb, Count: 1}}
				return s
			})
			g := &Game{metrics: c.metrics, ctrl: c}
			g.leftClick(cellCenter(tactics.Pos{}))
			dest := tactics.Pos{X: 1}
			g.leftClick(cellCenter(dest))
			if how == "道具" {
				clickMenuLabel(t, g, "アイテム")
				clickMenuLabel(t, g, c.MenuLabels()[0])
				at := tactics.Pos{X: 3, Y: 1}
				g.leftClick(cellCenter(at))
				g.leftClick(cellCenter(at))
			} else {
				clickMenuLabel(t, g, "攻撃")
				at := tactics.Pos{X: 2}
				g.leftClick(cellCenter(at))
				c.ConfirmForecast()
			}
			playOut(c)
			if how == "道具" {
				if c.State() != Idle || len(c.Battle().Units()[1].Items) != 0 {
					t.Fatal("道具の使用後")
				}
				return
			}
			if c.State() != Canto {
				t.Fatalf("攻撃後: %v", c.State())
			}
			if how == "Esc" {
				c.Escape()
			} else {
				dest = tactics.Pos{X: 1, Y: 3}
				g.leftClick(cellCenter(dest))
			}
			playOut(c)
			if u := c.Battle().Units()[1]; c.State() != Idle || u.Pos != dest || !u.Acted {
				t.Fatalf("再移動後: %v、位置 %v、行動済み %v", c.State(), u.Pos, u.Acted)
			}
		})
	}
}
