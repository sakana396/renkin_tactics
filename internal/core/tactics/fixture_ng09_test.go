package tactics_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

var (
	gateClosed = tactics.Terrain{Name: "閉じた門", Cost: 0}
	gateOpen   = tactics.Terrain{Name: "開いた門", Cost: 1}
	doorClosed = tactics.Terrain{Name: "閉じた扉", Cost: 0}
	doorOpen   = tactics.Terrain{Name: "開いた扉", Cost: 1}

	aptLord  = tactics.Aptitude{Repair: true, Unlock: true}
	aptScout = tactics.Aptitude{Unlock: true, UnlockAdjacent: true}
)

// ngGrid は grid に G（閉じた門）と D（閉じた扉）を足したもの。
func ngGrid(rows ...string) [][]tactics.Terrain {
	out := make([][]tactics.Terrain, len(rows))
	for y, row := range rows {
		for _, r := range row {
			t := plain
			switch r {
			case 'F':
				t = forest
			case '#':
				t = wall
			case 'G':
				t = gateClosed
			case 'D':
				t = doorClosed
			}
			out[y] = append(out[y], t)
		}
	}
	return out
}

func device(kind tactics.FixtureKind, at tactics.Pos, turns int, opens ...tactics.Pos) tactics.FixtureSetup {
	f := tactics.FixtureSetup{ID: kind.Name() + "装置", Kind: kind, Pos: at, Turns: turns}
	for _, p := range opens {
		f.Opens = append(f.Opens, tactics.FixtureOpen{Pos: p, Terrain: gateOpen})
	}
	return f
}

func door(at tactics.Pos) tactics.FixtureSetup {
	return tactics.FixtureSetup{ID: "扉", Kind: tactics.Door, Pos: at, Opens: []tactics.FixtureOpen{{Pos: at, Terrain: doorOpen}}}
}

func chest(at tactics.Pos) tactics.FixtureSetup {
	return tactics.FixtureSetup{ID: "宝箱", Kind: tactics.Chest, Pos: at, ItemID: "potion", ItemName: "回復薬"}
}

// operateSetup は 7 × 7 の盤に、(3, 3) の仕掛け 1 つと、主人公・軽歩兵・適性のない味方を置く。
// ボスは右下の隅で待つ。装置は右上の門 (6, 0) を開く。
func operateSetup(f tactics.FixtureSetup) tactics.Setup {
	rows := []string{"......G", ".......", ".......", ".......", ".......", ".......", "......."}
	if f.Kind == tactics.Door {
		rows[3] = "...D..."
	}
	l := lord(0, 0, 30)
	l.Aptitude = aptLord
	s := ally("軽歩兵", 0, 1, 30)
	s.Aptitude = aptScout
	p := ally("剣士", 0, 2, 30)
	return tactics.Setup{Terrain: ngGrid(rows...), Units: []tactics.UnitSetup{l, s, p, boss(6, 6)}, Fixtures: []tactics.FixtureSetup{f}}
}

func allFixtures() []tactics.FixtureSetup {
	at := pos(3, 3)
	return []tactics.FixtureSetup{
		device(tactics.BrokenDevice, at, 1, pos(6, 0)),
		device(tactics.SealedDevice, at, 0, pos(6, 0)),
		door(at),
		chest(at),
	}
}

// fixtureState は失敗で変わってはいけない値の写し。
type fixtureState struct {
	S        state
	Fixtures []tactics.Fixture
	Terrain  []tactics.Terrain
	RNG      []byte
	History  []tactics.HistoryEntry
}

func fixtureSnapshot(b *tactics.Battle) fixtureState {
	s := fixtureState{S: snapshot(b), Fixtures: b.Fixtures(), RNG: b.RNGState(), History: b.History()}
	for y := range b.Height() {
		for x := range b.Width() {
			s.Terrain = append(s.Terrain, b.TerrainAt(pos(x, y)))
		}
	}
	return s
}

func operate(unit int, to tactics.Pos, target int) tactics.Command {
	return tactics.Command{Unit: unit, To: to, Action: tactics.Operate, Target: target}
}

// wantFail は Act が want で失敗し、何も変えないことを確かめる。
func wantFail(t *testing.T, b *tactics.Battle, cmd tactics.Command, want error) {
	t.Helper()
	before := fixtureSnapshot(b)
	events, err := b.Act(cmd)
	if !errors.Is(err, want) || events != nil {
		t.Errorf("Act(%+v) = %v, %v。誤り %v が欲しい", cmd, events, err, want)
	}
	assertEqual(t, "失敗のあとの状態", fixtureSnapshot(b), before)
}

func TestOperateNG09(t *testing.T) {
	// 設計 1.2 節の表を書き写した期待値。位置は仕掛け (3, 3) から見た場所。
	places := []struct {
		name string
		to   tactics.Pos
		kind string // top・side・other
	}{
		{"真上", pos(3, 3), "top"},
		{"上の隣", pos(3, 2), "side"}, {"下の隣", pos(3, 4), "side"}, {"左の隣", pos(2, 3), "side"}, {"右の隣", pos(4, 3), "side"},
		{"斜め", pos(4, 4), "other"}, {"2 マス先", pos(5, 3), "other"},
	}
	apt := []tactics.Aptitude{aptLord, aptScout, {}}
	names := []string{"主人公", "軽歩兵", "適性なし"}
	ok := map[tactics.FixtureKind]map[string]bool{
		tactics.BrokenDevice: {"主人公/top": true},
		tactics.SealedDevice: {"主人公/top": true, "軽歩兵/top": true, "軽歩兵/side": true},
		tactics.Chest:        {"主人公/top": true, "軽歩兵/top": true, "軽歩兵/side": true},
		tactics.Door:         {"主人公/side": true, "軽歩兵/side": true},
	}
	t.Run("TC-DES-NG-26-01 種類 × 人 × 位置の総当たり", func(t *testing.T) {
		for _, f := range allFixtures() {
			for unitIndex := range 3 {
				for _, p := range places {
					b := mustNew(t, operateSetup(f))
					able := f.Kind != tactics.BrokenDevice && apt[unitIndex].Unlock || f.Kind == tactics.BrokenDevice && apt[unitIndex].Repair
					want := error(nil)
					switch {
					case f.Kind == tactics.Door && p.kind == "top":
						want = tactics.ErrUnreachable
					case !able:
						want = tactics.ErrCannotOperate
					case !ok[f.Kind][names[unitIndex]+"/"+p.kind]:
						want = tactics.ErrFixtureOutOfRange
					}
					label := f.Kind.Name() + " " + names[unitIndex] + " " + p.name
					var targets []int
					if want == nil {
						targets = []int{0}
					}
					if got := b.OperateTargets(operate(unitIndex, p.to, 0)); !slices.Equal(got, targets) {
						t.Errorf("%s: OperateTargets = %v, want %v", label, got, targets)
					}
					_, err := b.Act(operate(unitIndex, p.to, 0))
					if !errors.Is(err, want) || (want == nil) != (err == nil) {
						t.Errorf("%s: err = %v, want %v", label, err, want)
					}
					if done := b.Fixtures()[0].Done; done != (want == nil) {
						t.Errorf("%s: Done = %v", label, done)
					}
				}
			}
		}
	})
	t.Run("TC-DES-NG-26-02 検証の順番", func(t *testing.T) {
		s := operateSetup(device(tactics.SealedDevice, pos(3, 3), 0, pos(6, 0)))
		b := mustNew(t, s)
		// 届かないマス（門の上）＋ない添字。
		wantFail(t, b, operate(2, pos(6, 0), 9), tactics.ErrUnreachable)
		// ない添字＋適性なし。
		wantFail(t, b, operate(2, pos(1, 1), 9), tactics.ErrNoFixture)
		wantFail(t, b, operate(2, pos(1, 1), -1), tactics.ErrNoFixture)
		// 適性なし＋遠い。
		wantFail(t, b, operate(2, pos(1, 1), 0), tactics.ErrCannotOperate)
		wantFail(t, b, operate(1, pos(1, 1), 0), tactics.ErrFixtureOutOfRange)
		// 操作済み＋適性なし。
		mustAct(t, b, operate(1, pos(3, 2), 0))
		wantFail(t, b, operate(2, pos(1, 1), 0), tactics.ErrFixtureDone)
	})
	t.Run("TC-DES-NG-26-03 付けてはいけない値と共通の誤り", func(t *testing.T) {
		b := mustNew(t, operateSetup(device(tactics.SealedDevice, pos(3, 3), 0, pos(6, 0))))
		weapon, at := 0, pos(3, 3)
		for _, mod := range []func(*tactics.Command){
			func(c *tactics.Command) { c.Weapon = &weapon },
			func(c *tactics.Command) { c.Blast = &at },
			func(c *tactics.Command) { c.ItemTarget = &at },
		} {
			cmd := operate(0, at, 0)
			mod(&cmd)
			wantFail(t, b, cmd, tactics.ErrInvalidAction)
		}
		b.SetPhase(tactics.Enemy)
		wantFail(t, b, operate(0, at, 0), tactics.ErrNotPlayerPhase)
		b.SetPhase(tactics.Player)
		mustAct(t, b, tactics.Command{Unit: 0, To: pos(0, 0), Action: tactics.Wait})
		wantFail(t, b, operate(0, at, 0), tactics.ErrAlreadyActed)

		// 再移動を待っている間。
		s := operateSetup(device(tactics.SealedDevice, pos(3, 3), 0, pos(6, 0)))
		s.Units[2].Skill = tactics.Skill{Name: "再移動", Effect: tactics.Canto}
		s.Units[2].Stats.HP = 30
		b = mustNew(t, s)
		b.SetHP(2, 1)
		mustAct(t, b, tactics.Command{Unit: 2, To: pos(0, 2), Action: tactics.UseItem, Item: 0})
		wantFail(t, b, operate(0, at, 0), tactics.ErrCantoPending)
	})
	t.Run("TC-DES-NG-26-04 移動と操作で 1 行動", func(t *testing.T) {
		b := mustNew(t, operateSetup(device(tactics.SealedDevice, pos(3, 3), 0, pos(6, 0))))
		rng, before := b.RNGState(), b.Units()[0]
		events := mustAct(t, b, operate(0, pos(3, 3), 0))
		assertEqual(t, "出来事", kinds(events), []tactics.EventKind{tactics.EventMove, tactics.EventOperate})
		u := b.Units()[0]
		if u.Pos != pos(3, 3) || !u.Acted || u.Exp != before.Exp || u.Level != before.Level {
			t.Errorf("操作したユニット %+v", u)
		}
		assertEqual(t, "乱数", b.RNGState(), rng)
	})
	t.Run("TC-DES-NG-26-05 再移動しない", func(t *testing.T) {
		s := operateSetup(device(tactics.SealedDevice, pos(3, 3), 0, pos(6, 0)))
		s.Units[0].Skill = tactics.Skill{Name: "再移動", Effect: tactics.Canto}
		b := mustNew(t, s)
		mustAct(t, b, operate(0, pos(3, 3), 0))
		if _, ok := b.PendingCanto(); ok || !b.Units()[0].Acted {
			t.Error("再移動を待っている")
		}
	})
	t.Run("TC-DES-NG-26-06 開いた門と扉は閉じず両軍が通れる", func(t *testing.T) {
		s := tactics.Setup{
			Terrain: ngGrid(
				"..G....",
				"..G....",
				"..#D###",
				"..#....",
			),
			Units: []tactics.UnitSetup{lord(0, 0, 10), ally("味方", 4, 3, 10), boss(6, 3), foe("敵", 4, 0)},
			Fixtures: []tactics.FixtureSetup{
				device(tactics.SealedDevice, pos(0, 0), 0, pos(2, 0), pos(2, 1)),
				door(pos(3, 2)),
			},
		}
		s.Units[0].Aptitude = aptLord
		s.Units[1].Aptitude = aptScout
		s.Units[3].AI = tactics.Hold
		s.Units[3].Stats.Mov = 0
		b := mustNew(t, s)
		if _, ok := b.Reachable(3)[pos(1, 0)]; ok {
			t.Fatal("開く前に通れる")
		}
		events := mustAct(t, b, operate(0, pos(0, 0), 0))
		assertEqual(t, "敵の番は割り込まず、増援もない", kinds(events), []tactics.EventKind{tactics.EventOperate})
		for _, p := range []tactics.Pos{pos(2, 0), pos(2, 1)} {
			assertEqual(t, "開いた門", b.TerrainAt(p), gateOpen)
		}
		assertEqual(t, "扉はまだ閉じている", b.TerrainAt(pos(3, 2)), doorClosed)
		assertEqual(t, "壁は変わらない", b.TerrainAt(pos(2, 2)), wall)
		mustAct(t, b, operate(1, pos(3, 3), 1))
		for range 3 {
			assertEqual(t, "扉は開いたまま", b.TerrainAt(pos(3, 2)), doorOpen)
			assertEqual(t, "門は開いたまま", b.TerrainAt(pos(2, 0)), gateOpen)
			mustEndPhase(t, b)
		}
		for _, unit := range []int{0, 3} {
			u := b.Units()[unit]
			if u.Side == tactics.Enemy {
				continue
			}
		}
		if _, ok := b.Reachable(0)[pos(3, 0)]; !ok {
			t.Error("自軍が門を通れない")
		}
		s.Units[3].Stats.Mov = 10
		b = mustNew(t, s)
		mustAct(t, b, operate(0, pos(0, 0), 0))
		if _, ok := b.Reachable(3)[pos(1, 0)]; !ok {
			t.Error("敵が門を通れない")
		}
	})
	t.Run("TC-DES-NG-26-07 最後の 1 人の操作で敵軍の番へ", func(t *testing.T) {
		b := mustNew(t, operateSetup(device(tactics.SealedDevice, pos(3, 3), 0, pos(6, 0))))
		mustAct(t, b, tactics.Command{Unit: 1, To: pos(0, 1), Action: tactics.Wait})
		mustAct(t, b, tactics.Command{Unit: 2, To: pos(0, 2), Action: tactics.Wait})
		events := mustAct(t, b, operate(0, pos(3, 3), 0))
		got := kinds(events)
		if len(got) < 3 || got[1] != tactics.EventOperate || got[2] != tactics.EventPhaseStart || b.Turn != 2 {
			t.Errorf("出来事 %v、ターン %d", got, b.Turn)
		}
	})
}

// repairSetup は、(0, 0) の主人公が (0, 0) の壊れた装置を直す盤。味方は離れた所にいる。
func repairSetup(turns int) tactics.Setup {
	l := lord(0, 0, 5)
	l.Aptitude = aptLord
	b := boss(6, 6)
	s := tactics.Setup{
		Terrain: ngGrid("......G", ".......", ".......", ".......", ".......", ".......", "......."),
		Units:   []tactics.UnitSetup{l, ally("味方", 0, 6, 3), b},
		Fixtures: []tactics.FixtureSetup{
			device(tactics.BrokenDevice, pos(0, 0), turns, pos(6, 0)),
			device(tactics.SealedDevice, pos(1, 0), 0),
		},
	}
	s.Fixtures[1].Opens = []tactics.FixtureOpen{}
	s.Terrain[1][6] = gateClosed
	s.Fixtures[1].Opens = []tactics.FixtureOpen{{Pos: pos(6, 1), Terrain: gateOpen}}
	return s
}

func TestRepairNG09(t *testing.T) {
	t.Run("TC-DES-NG-26-08 必要ターン数だけ直すと開く", func(t *testing.T) {
		for _, turns := range []int{1, 2, 3} {
			b := mustNew(t, repairSetup(turns))
			for n := 1; n <= turns; n++ {
				events := mustAct(t, b, operate(0, pos(0, 0), 0))
				f := b.Fixtures()[0]
				done := n == turns
				if f.Progress != n || f.Done != done || b.Units()[0].Repairing == done {
					t.Errorf("必要 %d の %d 回目: %+v 修理中 %v", turns, n, f, b.Units()[0].Repairing)
				}
				wantTerrain := gateClosed
				if done {
					wantTerrain = gateOpen
				}
				assertEqual(t, "門", b.TerrainAt(pos(6, 0)), wantTerrain)
				e := events[len(events)-1]
				if e.Kind != tactics.EventOperate || e.Progress != n || e.Need != turns || e.Done != done || e.Fixture != 0 || e.To != pos(0, 0) {
					t.Errorf("出来事 %+v", e)
				}
				mustEndPhase(t, b)
			}
			mustAct(t, b, tactics.Command{Unit: 0, To: pos(2, 2), Action: tactics.Wait})
		}
	})
	t.Run("TC-DES-NG-26-09 修理中は直すだけ", func(t *testing.T) {
		s := repairSetup(3)
		s.Units[0].Items = append(s.Units[0].Items, tactics.ItemStack{Item: tactics.Item{Name: "爆弾", Bomb: true, BlastDamage: 5, ThrowRange: 3}, Count: 1},
			tactics.ItemStack{Item: tactics.Item{Name: "力の薬", Effect: "power_tonic", Amount: 2, Range: 1}, Count: 1})
		enemy := foe("敵", 1, 1)
		enemy.AI, enemy.Stats.Mov, enemy.Stats.Str = tactics.Hold, 0, 0
		s.Units = append(s.Units, enemy)
		b := mustNew(t, s)
		mustAct(t, b, operate(0, pos(0, 0), 0))
		mustEndPhase(t, b)
		reach := b.Reachable(0)
		if len(reach) != 1 {
			t.Errorf("移動範囲 %v", reach)
		}
		at := pos(0, 0)
		blast := pos(1, 1)
		cmds := []tactics.Command{
			{Unit: 0, To: pos(0, 1), Action: tactics.Wait},
			{Unit: 0, To: at, Action: tactics.Wait},
			{Unit: 0, To: at, Action: tactics.Attack, Target: 3},
			{Unit: 0, To: at, Action: tactics.UseItem, Item: 0},
			{Unit: 0, To: at, Action: tactics.UseItem, Item: 1, Blast: &blast},
			{Unit: 0, To: at, Action: tactics.UseItem, Item: 2, ItemTarget: &at},
			{Unit: 0, To: at, Action: tactics.Heal, Target: 1},
			operate(0, at, 1),
			operate(0, pos(1, 0), 1),
			operate(0, pos(1, 0), 0),
		}
		for _, cmd := range cmds {
			wantFail(t, b, cmd, tactics.ErrRepairing)
		}
		if _, err := b.Forecast(cmds[2]); !errors.Is(err, tactics.ErrRepairing) {
			t.Errorf("Forecast: %v", err)
		}
		if _, err := b.BlastForecast(cmds[4]); !errors.Is(err, tactics.ErrRepairing) {
			t.Errorf("BlastForecast: %v", err)
		}
		if _, err := b.ItemForecast(cmds[5]); !errors.Is(err, tactics.ErrRepairing) {
			t.Errorf("ItemForecast: %v", err)
		}
		if _, err := b.HealForecast(cmds[6]); !errors.Is(err, tactics.ErrRepairing) {
			t.Errorf("HealForecast: %v", err)
		}
		assertEqual(t, "対象", b.OperateTargets(operate(0, at, 0)), []int{0})
		mustAct(t, b, operate(0, at, 0))
	})
	t.Run("TC-DES-NG-26-10 同じ番の 2 回目", func(t *testing.T) {
		b := mustNew(t, repairSetup(3))
		mustAct(t, b, operate(0, pos(0, 0), 0))
		wantFail(t, b, operate(0, pos(0, 0), 0), tactics.ErrAlreadyActed)
		if b.Fixtures()[0].Progress != 1 {
			t.Error("進み具合")
		}
	})
	t.Run("TC-DES-NG-26-11 直さずに番を終えられる", func(t *testing.T) {
		b := mustNew(t, repairSetup(3))
		mustAct(t, b, operate(0, pos(0, 0), 0))
		mustEndPhase(t, b)
		mustEndPhase(t, b)
		if f := b.Fixtures()[0]; f.Progress != 1 || f.Done || !b.Units()[0].Repairing || b.Turn != 3 {
			t.Errorf("%+v ターン %d", f, b.Turn)
		}
		mustAct(t, b, operate(0, pos(0, 0), 0))
		if b.Fixtures()[0].Progress != 2 {
			t.Error("進み具合が 2 でない")
		}
	})
	t.Run("TC-DES-NG-26-12 修理中も反撃する", func(t *testing.T) {
		s := repairSetup(3)
		s.Units[0].Level = 1
		s.Units = append(s.Units, foe("敵", 0, 2))
		b := mustNew(t, s)
		b.SetRoll(func() int { return 40 })
		mustAct(t, b, operate(0, pos(0, 0), 0))
		events := mustEndPhase(t, b)
		countered, exp := false, false
		for _, e := range events {
			countered = countered || e.Kind == tactics.EventStrike && e.Unit == 0 && e.Target == 3
			exp = exp || e.Kind == tactics.EventExp && e.Unit == 0
		}
		if !countered || !exp || b.Fixtures()[0].Progress != 1 {
			t.Errorf("反撃 %v 経験 %v 進み %d", countered, exp, b.Fixtures()[0].Progress)
		}
	})
	t.Run("TC-DES-NG-26-13 修理中に倒れると敗北", func(t *testing.T) {
		s := repairSetup(3)
		s.Units = append(s.Units, foe("敵", 0, 2))
		b := mustNew(t, s)
		b.SetRoll(func() int { return 0 })
		mustAct(t, b, operate(0, pos(0, 0), 0))
		b.SetHP(0, 1)
		mustEndPhase(t, b)
		if b.Result != tactics.Lost || b.Fixtures()[0].Progress != 1 {
			t.Errorf("結果 %v", b.Result)
		}
	})
	t.Run("TC-DES-NG-26-14 敵は操作しない", func(t *testing.T) {
		s := operateSetup(door(pos(3, 3)))
		e := foe("敵", 3, 1)
		e.Aptitude = tactics.Aptitude{Repair: true, Unlock: true, UnlockAdjacent: true}
		s.Units = append(s.Units, e)
		b := mustNew(t, s)
		for range 3 {
			mustEndPhase(t, b)
		}
		if f := b.Fixtures()[0]; f.Done || f.Progress != 0 {
			t.Errorf("敵が操作した %+v", f)
		}
	})
}

func TestFixtureSetupNG09(t *testing.T) {
	valid := func() tactics.Setup {
		s := operateSetup(device(tactics.BrokenDevice, pos(3, 3), 5, pos(6, 0)))
		s.Terrain[5][5] = doorClosed
		s.Fixtures = append(s.Fixtures, door(pos(5, 5)), chest(pos(2, 5)))
		return s
	}
	t.Run("TC-DES-NG-27-08 規則 11", func(t *testing.T) {
		if _, _, err := tactics.New(valid(), 1); err != nil {
			t.Fatal(err)
		}
		cases := map[string]func(*tactics.Setup){
			"種類が範囲外":       func(s *tactics.Setup) { s.Fixtures[0].Kind = 9 },
			"座標が外":         func(s *tactics.Setup) { s.Fixtures[0].Pos = pos(7, 0) },
			"同じマス":         func(s *tactics.Setup) { s.Fixtures[2].Pos = pos(3, 3) },
			"装置の開くマスがない":   func(s *tactics.Setup) { s.Fixtures[0].Opens = nil },
			"扉の開くマスがない":    func(s *tactics.Setup) { s.Fixtures[1].Opens = nil },
			"扉が別のマスを開く":    func(s *tactics.Setup) { s.Fixtures[1].Opens[0].Pos = pos(6, 0) },
			"宝箱に開くマス":      func(s *tactics.Setup) { s.Fixtures[2].Opens = s.Fixtures[0].Opens },
			"開くマスが外":       func(s *tactics.Setup) { s.Fixtures[0].Opens[0].Pos = pos(9, 9) },
			"開くマスが初めから通れる": func(s *tactics.Setup) { s.Fixtures[0].Opens[0].Pos = pos(1, 1) },
			"開いたあとも通れない":   func(s *tactics.Setup) { s.Fixtures[0].Opens[0].Terrain = gateClosed },
			"同じマスを 2 回開く":  func(s *tactics.Setup) { s.Fixtures[0].Opens = append(s.Fixtures[0].Opens, s.Fixtures[0].Opens[0]) },
			"装置が通れない地形":    func(s *tactics.Setup) { s.Terrain[3][3] = wall },
			"宝箱が通れない地形":    func(s *tactics.Setup) { s.Terrain[5][2] = wall },
			"必要ターン数 0":     func(s *tactics.Setup) { s.Fixtures[0].Turns = 0 },
			"必要ターン数 6":     func(s *tactics.Setup) { s.Fixtures[0].Turns = 6 },
			"扉に必要ターン数":     func(s *tactics.Setup) { s.Fixtures[1].Turns = 1 },
			"宝箱に道具がない":     func(s *tactics.Setup) { s.Fixtures[2].ItemID = "" },
			"宝箱に道具の名前がない":  func(s *tactics.Setup) { s.Fixtures[2].ItemName = "" },
			"扉に道具":         func(s *tactics.Setup) { s.Fixtures[1].ItemID, s.Fixtures[1].ItemName = "potion", "回復薬" },
		}
		for name, mod := range cases {
			s := valid()
			mod(&s)
			if _, _, err := tactics.New(s, 1); !errors.Is(err, tactics.ErrInvalidSetup) {
				t.Errorf("%s: err = %v", name, err)
			}
		}
	})
	t.Run("TC-DES-NG-27-09 盤面の写しと入力は閉じたまま", func(t *testing.T) {
		s := operateSetup(device(tactics.SealedDevice, pos(3, 3), 0, pos(6, 0)))
		b := mustNew(t, s)
		view := b.BoardView()
		mustAct(t, b, operate(0, pos(3, 3), 0))
		assertEqual(t, "今の地形", b.TerrainAt(pos(6, 0)), gateOpen)
		assertEqual(t, "前の写し", view.TerrainAt(pos(6, 0)), gateClosed)
		assertEqual(t, "Setup", s.Terrain[0][6], gateClosed)
		if view.Fixtures()[0].Done || !b.BoardView().Fixtures()[0].Done {
			t.Error("写しの仕掛け")
		}
		got := b.Fixtures()
		got[0].Done = false
		got[0].Opens[0].Pos = pos(0, 0)
		if f := b.Fixtures()[0]; !f.Done || f.Opens[0].Pos != pos(6, 0) {
			t.Error("Fixtures の返り値で戦闘が変わる")
		}
	})
	t.Run("TC-DES-NG-27-10 下見と巻き戻し", func(t *testing.T) {
		s := repairSetup(2)
		s.Terrain[3][3] = doorClosed
		s.Fixtures = []tactics.FixtureSetup{s.Fixtures[0], door(pos(3, 3)), chest(pos(2, 5))}
		s.Units[1].Aptitude = aptScout
		s.Units[1].Stats.Mov = 20
		b := mustNew(t, s)
		type shot struct {
			F         []tactics.Fixture
			Repairing bool
			Gate, Dr  tactics.Terrain
		}
		now := func(v tactics.BoardView) shot {
			return shot{v.Fixtures(), v.Units()[0].Repairing, v.TerrainAt(pos(6, 0)), v.TerrainAt(pos(3, 3))}
		}
		var shots []shot
		var ids []uint64
		var cmds []func()
		record := func(f func()) {
			shots = append(shots, now(b.BoardView()))
			n := len(b.History())
			f()
			ids = append(ids, b.History()[n].ID)
			cmds = append(cmds, f)
		}
		record(func() { mustAct(t, b, operate(0, pos(0, 0), 0)) })
		record(func() { mustAct(t, b, operate(1, pos(3, 4), 1)) })
		mustEndPhaseIfPlayer := func() {
			if b.Turn == 1 {
				mustEndPhase(t, b)
			}
		}
		mustEndPhaseIfPlayer()
		record(func() { mustAct(t, b, operate(0, pos(0, 0), 0)) })
		record(func() { mustAct(t, b, operate(1, pos(2, 4), 2)) })
		final := now(b.BoardView())
		if !final.F[0].Done || !final.F[1].Done || !final.F[2].Done || shots[0].Repairing || !shots[2].Repairing {
			t.Fatalf("前提 %+v", final)
		}
		for i := range ids {
			v, err := b.PreviewRewind(ids[i])
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, "下見", now(v), shots[i])
		}
		if err := b.Rewind(ids[0]); err != nil {
			t.Fatal(err)
		}
		assertEqual(t, "巻き戻し", now(b.BoardView()), shots[0])
		cmds[0]()
		cmds[1]()
		if b.Turn == 1 {
			mustEndPhase(t, b)
		}
		cmds[2]()
		cmds[3]()
		assertEqual(t, "やり直し", now(b.BoardView()), final)
		assertEqual(t, "開けた宝箱", b.OpenedChests(), []string{"potion"})
	})
}
