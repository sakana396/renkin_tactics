package core_test

import (
	"math"
	"reflect"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 測定の打ち手の、何ターンもかかる装置を守りながら直す工夫 Guard の検査（#255、DES-NG-23）。期待値は DES-NG08 の「直す人を守る規則」から書く。

var repairPost = tactics.Pos{X: 2}

// repairBoard は、2 回で直る装置の盤（repairBoardTurns）。
func repairBoard(t *testing.T, soldierMov int, enemies ...tactics.UnitSetup) *tactics.Battle {
	t.Helper()
	return repairBoardTurns(t, 2, soldierMov, enemies...)
}

// repairBoardTurns は、幅 1・長さ 12 の道。turns 回で直る壊れた装置 (2) が門 (10) を開け、ボスは門の奥 (11) で動かない。
// 主人公（HP 30・移動 3）は (1)、兵（移動 soldierMov）は (0)。武器は必ず当たり、守備は 0、速さは同じ（1 回ずつ）。
func repairBoardTurns(t *testing.T, turns, soldierMov int, enemies ...tactics.UnitSetup) *tactics.Battle {
	t.Helper()
	floor := tactics.Terrain{Name: "石畳", Cost: 1}
	m := [][]tactics.Terrain{make([]tactics.Terrain, 12)}
	for x := range m[0] {
		m[0][x] = floor
	}
	m[0][10] = tactics.Terrain{Name: "壁"}
	sword := tactics.Weapon{Type: tactics.Sword, Might: 10, Hit: 200, MinRange: 1, MaxRange: 1}
	units := []tactics.UnitSetup{
		{Name: "主人公", Side: tactics.Player, Lord: true, Stats: tactics.Stats{HP: 30, Mov: 3, Spd: 5}, Weapon: sword, Pos: tactics.Pos{X: 1}, Aptitude: tactics.Aptitude{Repair: true}},
		{Name: "兵", Side: tactics.Player, Stats: tactics.Stats{HP: 60, Mov: soldierMov, Spd: 5}, Weapon: sword, Pos: tactics.Pos{X: 0}},
		{Name: "ボス", Side: tactics.Enemy, Boss: true, Level: 1, Stats: tactics.Stats{HP: 10}, Weapon: sword, AI: tactics.Hold, Pos: tactics.Pos{X: 11}},
	}
	b, _, err := tactics.New(tactics.Setup{
		Terrain: m, Units: append(units, enemies...),
		Fixtures: []tactics.FixtureSetup{{ID: "gate", Kind: tactics.BrokenDevice, Turns: turns, Pos: repairPost, Opens: []tactics.FixtureOpen{{Pos: tactics.Pos{X: 10}, Terrain: floor}}}},
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// repairEnemy は、x に立つ移動 6 の敵。power は 1 撃のダメージ、reach は射程（1 なら剣、2 なら 2 だけの弓）。
func repairEnemy(x, hp, power, reach int, ai tactics.AI) tactics.UnitSetup {
	w := tactics.Weapon{Type: tactics.Sword, Might: power, Hit: 200, MinRange: reach, MaxRange: reach}
	if reach > 1 {
		w.Type = tactics.Bow
	}
	return tactics.UnitSetup{Name: "敵", Side: tactics.Enemy, Level: 1, Stats: tactics.Stats{HP: hp, Mov: 6, Spd: 5}, Weapon: w, AI: ai, Pos: tactics.Pos{X: x}}
}

func TestSmartRepairPlayer(t *testing.T) {
	ids := []string{"lord", "soldier"}
	plan := func(s fixtureStep) autoPlan {
		s.ID = "gate"
		return autoPlan{Order: ids, Routes: [][]tactics.Pos{{repairPost, {X: 9}}}, Fixtures: []fixtureStep{s}}
	}
	features := func(guard bool) smartFeatures {
		f := smartAll
		f.Hold, f.Fixtures, f.Guard = false, true, guard
		return f
	}
	direct := func(b *tactics.Battle, p autoPlan) *smartPlayer {
		sp := &smartPlayer{f: features(true), bait: -1, baitFailed: map[int]bool{}, lordFell: map[int]int{}}
		sp.autoPlayer = &autoPlayer{b: b, ids: ids, plan: p, step: map[int]int{}}
		sp.ban, sp.caution = map[int]map[int]map[tactics.Pos]bool{}, map[int]map[int]bool{}
		sp.lastKill = b.Turn
		sp.refresh()
		return sp
	}

	t.Run("TC-DES-NG-23-47 直す人の危険は、敵 1 体に立つマスを 1 つずつ割り当て、守りがふさいだマスを除いて数える", func(t *testing.T) {
		// 剣 2 体（5 ダメージ）が立てるのは (3) だけ、弓（7 ダメージ）が立てるのは (4) だけ（(0)・(1) へは主人公を越えられない）。
		b := repairBoard(t, 6, repairEnemy(6, 20, 5, 1, tactics.Charge), repairEnemy(7, 20, 5, 1, tactics.Charge), repairEnemy(8, 20, 7, 2, tactics.Charge))
		p := direct(b, plan(fixtureStep{}))
		for _, tc := range []struct {
			name string
			unit int
			at   tactics.Pos
			skip int
			want float64
		}{
			{"守りなし: 剣 1 体と弓", -1, tactics.Pos{}, -1, 12},
			{"(3) をふさぐ: 弓だけ", 1, tactics.Pos{X: 3}, -1, 7},
			{"(4) をふさぐ: 誰も届かない", 1, tactics.Pos{X: 4}, -1, 0},
			{"(3) をふさいで弓を倒す", 1, tactics.Pos{X: 3}, 5, 0},
			{"剣を 1 体倒しても、もう 1 体が立つ", -1, tactics.Pos{}, 3, 12},
		} {
			if r := p.lordRisk(0, repairPost, tc.unit, tc.at, tc.skip); math.Abs(r.expected-tc.want) > 1e-9 {
				t.Errorf("%s: 受ける見込み %.1f（%.1f のはず）", tc.name, r.expected, tc.want)
			}
		}
	})

	t.Run("TC-DES-NG-23-48 仲間が敵の来る側をふさいだあと、同じ番に主人公が直し始める", func(t *testing.T) {
		for _, guard := range []bool{true, false} {
			b := repairBoard(t, 6, repairEnemy(8, 60, 25, 1, tactics.Hold))
			smartPlay(b, ids, plan(fixtureStep{}), features(guard), 1)
			var order []int
			for _, h := range b.History() {
				if h.Side == tactics.Player && h.Turn == 1 && h.Unit >= 0 {
					order = append(order, h.Unit)
				}
			}
			started := b.Fixtures()[0].Progress == 1
			at := b.Units()[1].Pos.X
			if guard && (!started || at < 3 || !reflect.DeepEqual(order, []int{1, 0})) {
				t.Errorf("直し始めた %v、兵の位置 %d、行動の順 %v", started, at, order)
			}
			if !guard && started && at >= 3 {
				t.Errorf("工夫なしでも守りを置いた: 兵の位置 %d", at)
			}
		}
	})

	t.Run("TC-DES-NG-23-49 守りを置けず、主人公の危険が上限を超えるなら直し始めない", func(t *testing.T) {
		// 兵は動けない。主人公が受けてよい見込みは 30 − 30×0.6 = 12 まで。
		for _, tc := range []struct {
			power int
			want  bool
		}{{12, true}, {13, false}} {
			b := repairBoard(t, 0, repairEnemy(8, 60, tc.power, 1, tactics.Charge))
			p := direct(b, plan(fixtureStep{}))
			if got := p.startRepair(0, 0, []int{0}) != nil; got != tc.want {
				t.Errorf("敵の 1 撃 %d: 直し始める %v", tc.power, got)
			}
			// 仲間がまだ動いていなければ、危険が小さくても始めない。
			if p.startRepair(0, 0, []int{0, 1}) != nil {
				t.Errorf("敵の 1 撃 %d: 仲間より先に直し始めた", tc.power)
			}
		}
	})

	t.Run("TC-DES-NG-23-50 作戦の From と Clear は、直し始める時機を遅らせる", func(t *testing.T) {
		first := func(b *tactics.Battle) int {
			for _, h := range b.History() {
				if h.Action == tactics.Operate {
					return h.Turn
				}
			}
			return -1
		}
		b := repairBoard(t, 6)
		smartPlay(b, ids, plan(fixtureStep{From: 3}), features(true), 6)
		if got := first(b); got != 3 {
			t.Errorf("From 3: %d ターン目に直し始めた", got)
		}
		// 突っ込む敵が残っている間は始めない。倒したあとは始める。
		b = repairBoard(t, 6, repairEnemy(7, 10, 1, 1, tactics.Charge))
		p := direct(b, plan(fixtureStep{Clear: true}))
		if p.startRepair(0, 0, []int{0}) != nil {
			t.Error("Clear: 突っ込む敵が残っているのに直し始めた")
		}
		smartPlay(b, ids, plan(fixtureStep{Clear: true}), features(true), 12)
		if b.Units()[3].Alive || !b.Fixtures()[0].Done {
			t.Errorf("Clear: 敵が残る %v、装置 %v", b.Units()[3].Alive, b.Fixtures()[0].Done)
		}
	})

	t.Run("TC-DES-NG-23-51 作戦の Stand は、直し終えたあとも、突っ込む敵が残る間は次の点へ進ませない", func(t *testing.T) {
		for _, tc := range []struct {
			stand bool
			ai    tactics.AI
			want  int
		}{{true, tactics.Charge, 0}, {true, tactics.Hold, 1}, {false, tactics.Charge, 1}} {
			far := repairEnemy(9, 60, 1, 1, tc.ai)
			if tc.ai == tactics.Hold {
				far.Stats.Mov = 0 // 届くと動き出すので、動けない敵にする。
			}
			b := repairBoard(t, 6, far)
			p := direct(b, plan(fixtureStep{Stand: tc.stand}))
			for range 2 {
				if _, err := b.Act(tactics.Command{Unit: 0, To: repairPost, Action: tactics.Operate}); err != nil {
					t.Fatal(err)
				}
				if _, err := b.EndPhase(); err != nil {
					t.Fatal(err)
				}
			}
			p.advanceRoutes()
			if !b.Fixtures()[0].Done || p.step[0] != tc.want {
				t.Errorf("Stand %v・動き %v: 装置 %v、進路の点 %d", tc.stand, tc.ai, b.Fixtures()[0].Done, p.step[0])
			}
		}
	})

	t.Run("TC-DES-NG-23-52 直すのに 2 回以上かかる装置がなければ、工夫を入れても 1 手も変わらない", func(t *testing.T) {
		sealed := func() (*tactics.Battle, []string, autoPlan) {
			b := playerFixtureBoard(t, tactics.Pos{Y: 1}, tactics.Pos{X: 3}, 6)
			return b, []string{"lord", "scout"}, autoPlan{Routes: [][]tactics.Pos{{{X: 8, Y: 1}, {X: 12, Y: 1}}}, Fixtures: []fixtureStep{{ID: "gate"}}}
		}
		once := func() (*tactics.Battle, []string, autoPlan) {
			return repairBoardTurns(t, 1, 6, repairEnemy(8, 60, 25, 1, tactics.Hold)), ids, plan(fixtureStep{})
		}
		for name, board := range map[string]func() (*tactics.Battle, []string, autoPlan){"封じられた装置": sealed, "1 回で直る装置": once} {
			var got [2][]tactics.HistoryEntry
			for k, guard := range []bool{false, true} {
				b, who, p := board()
				smartPlay(b, who, p, features(guard), 20)
				got[k] = b.History()
			}
			if len(got[0]) == 0 || !reflect.DeepEqual(got[0], got[1]) {
				t.Errorf("%s: 手の数 %d と %d", name, len(got[0]), len(got[1]))
			}
		}
	})

	t.Run("TC-DES-NG-23-53 爆弾で倒す敵は、投げる人の危険に数えない", func(t *testing.T) {
		for _, guard := range []bool{true, false} {
			// 移動 6 の敵 2 体（HP 8、1 撃 20）が、動けない主人公に届く。爆弾（8・半径 1・距離 4）で 2 体とも倒れる。
			floor := tactics.Terrain{Name: "石畳", Cost: 1}
			row := make([]tactics.Terrain, 12)
			for x := range row {
				row[x] = floor
			}
			lord := tactics.UnitSetup{Name: "主人公", Side: tactics.Player, Lord: true, Stats: tactics.Stats{HP: 30, Spd: 5}, Pos: tactics.Pos{X: 0},
				Weapon: tactics.Weapon{Type: tactics.Sword, Might: 10, Hit: 200, MinRange: 1, MaxRange: 1},
				Items:  []tactics.ItemStack{{Item: tactics.Item{ID: "bomb", Name: "爆弾", Bomb: true, BlastDamage: 8, BlastRadius: 1, ThrowRange: 4}, Count: 1}}}
			boss := repairEnemy(11, 99, 1, 1, tactics.Hold)
			boss.Boss = true
			b, _, err := tactics.New(tactics.Setup{Terrain: [][]tactics.Terrain{row}, Units: []tactics.UnitSetup{lord, repairEnemy(4, 8, 20, 1, tactics.Charge), repairEnemy(5, 8, 20, 1, tactics.Charge), boss}}, 1)
			if err != nil {
				t.Fatal(err)
			}
			p := direct(b, autoPlan{})
			p.f.Guard, p.f.Bomb = guard, true
			if o := p.bombOption(0); (o != nil) != guard {
				t.Errorf("工夫 %v: 爆弾の候補 %v", guard, o)
			}
			if p.gone != nil {
				t.Error("見積もりのあとも、倒す見込みの敵を除いたまま")
			}
		}
	})

	t.Run("TC-DES-NG-23-54 攻撃のマスも、直している主人公を守るマスから選ぶ", func(t *testing.T) {
		// 装置 (9,0) に隣り合うのは (8,0) だけ。兵（守備 99 で傷付かない）は的 (7,0) を (6,0)・(7,1)・(8,0) から同じ得で攻撃できる。
		// 左の強い敵は、(8,0) が空いていれば下の道を通って主人公を狙える。
		floor, wall := tactics.Terrain{Name: "石畳", Cost: 1}, tactics.Terrain{Name: "壁"}
		post := tactics.Pos{X: 9}
		board := func() *tactics.Battle {
			m := [][]tactics.Terrain{make([]tactics.Terrain, 11), make([]tactics.Terrain, 11)}
			for x := range m[0] {
				m[0][x], m[1][x] = floor, floor
			}
			m[0][10], m[1][9], m[1][10] = wall, wall, wall
			sword := tactics.Weapon{Type: tactics.Sword, Might: 10, Hit: 200, MinRange: 1, MaxRange: 1}
			target := repairEnemy(7, 60, 1, 1, tactics.Hold)
			target.Stats.Mov = 0
			strong := repairEnemy(2, 60, 40, 1, tactics.Charge)
			strong.Stats.Mov = 9
			boss := repairEnemy(0, 99, 1, 1, tactics.Hold)
			boss.Boss, boss.Stats.Mov, boss.Pos = true, 0, tactics.Pos{X: 0, Y: 1}
			b, _, err := tactics.New(tactics.Setup{
				Terrain: m, Units: []tactics.UnitSetup{
					{Name: "主人公", Side: tactics.Player, Lord: true, Stats: tactics.Stats{HP: 30, Spd: 5}, Weapon: sword, Pos: post, Aptitude: tactics.Aptitude{Repair: true}},
					{Name: "兵", Side: tactics.Player, Stats: tactics.Stats{HP: 60, Mov: 2, Spd: 5, Def: 99}, Weapon: sword, Pos: tactics.Pos{X: 7, Y: 1}},
					target, strong, boss},
				Fixtures: []tactics.FixtureSetup{{ID: "gate", Kind: tactics.BrokenDevice, Turns: 2, Pos: post, Opens: []tactics.FixtureOpen{{Pos: tactics.Pos{X: 10}, Terrain: floor}}}},
			}, 1)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := b.Act(tactics.Command{Unit: 0, To: post, Action: tactics.Operate}); err != nil {
				t.Fatal(err)
			}
			return b
		}
		for _, guard := range []bool{true, false} {
			p := direct(board(), autoPlan{Order: ids})
			p.f.Guard = guard
			o := p.attackOption(1)
			if o == nil || o.cmd.Target != 2 {
				t.Fatalf("工夫 %v: 的への攻撃がない: %+v", guard, o)
			}
			if block := (tactics.Pos{X: 8}); (o.cmd.To == block) != guard {
				t.Errorf("工夫 %v: 攻撃のマス %v", guard, o.cmd.To)
			}
		}
	})

	t.Run("TC-DES-NG-23-55 直している主人公が倒れて巻き戻すたびに、その番の守りを重く見る", func(t *testing.T) {
		b := repairBoard(t, 6, repairEnemy(6, 20, 5, 1, tactics.Charge))
		p := direct(b, plan(fixtureStep{}))
		// 兵が (0) に残ると、剣 1 体の 5 ダメージを受ける見込み。倒れる確率は 0 なので、重みは 3×5＝15 に、1 回ごとに 2 倍ぶんを足す。
		for _, tc := range []struct {
			fell int
			want float64
		}{{0, 15}, {1, 45}, {2, 75}} {
			p.lordFell[b.Turn], p.lordFell[b.Turn+1] = tc.fell, 9
			if got := p.guardCost(1, tactics.Pos{X: 0}, -1); math.Abs(got-tc.want) > 1e-9 {
				t.Errorf("%d 回倒れたあとの重み %.1f（%.1f のはず）", tc.fell, got, tc.want)
			}
		}
		// 5 回かかる装置。兵は動けず、毎番 12 を受ける。次の番の危険は上限内（12）なので直し始めるが、HP30 は 3 回目で尽きる。
		b = repairBoardTurns(t, 5, 0, repairEnemy(8, 60, 12, 1, tactics.Charge))
		if r := smartPlay(b, ids, plan(fixtureStep{}), features(true), 10); r.Rewinds == 0 || r.LordFell == 0 {
			t.Errorf("巻き戻し %d 回、直している主人公が倒れて巻き戻した回数 %d", r.Rewinds, r.LordFell)
		}
	})
}
