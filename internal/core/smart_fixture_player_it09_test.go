package core_test

import (
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 測定の打ち手の、仕掛けと一撃離脱の工夫の検査（#239、DES-NG-23）。期待値は DES-NG08 の「仕掛けを動かす規則」「一撃離脱」から書く。

const playerFixtureWidth = 14

// playerFixtureBoard は、列 10 が壁で、門 (10, 1) だけでつながる 14×3 の盤。封じられた装置 (8, 0) が門を開ける。
// 主人公は移動 3、軽歩兵は移動 scoutMov。ボスは門の奥 (13, 1) で動かない。
func playerFixtureBoard(t *testing.T, lordAt, scoutAt tactics.Pos, scoutMov int, extra ...tactics.UnitSetup) *tactics.Battle {
	t.Helper()
	floor := tactics.Terrain{Name: "石畳", Cost: 1}
	m := make([][]tactics.Terrain, 3)
	for y := range m {
		m[y] = make([]tactics.Terrain, playerFixtureWidth)
		for x := range m[y] {
			m[y][x] = floor
		}
		m[y][10] = tactics.Terrain{Name: "壁"}
	}
	sword := tactics.Weapon{Type: tactics.Sword, Might: 10, Hit: 200, MinRange: 1, MaxRange: 1}
	units := []tactics.UnitSetup{
		{Name: "主人公", Side: tactics.Player, Lord: true, Stats: tactics.Stats{HP: 30, Mov: 3, Spd: 5}, Weapon: sword, Pos: lordAt, Aptitude: tactics.Aptitude{Repair: true, Unlock: true}},
		{Name: "軽歩兵", Side: tactics.Player, Stats: tactics.Stats{HP: 30, Mov: scoutMov, Spd: 5}, Weapon: sword, Pos: scoutAt, Aptitude: tactics.Aptitude{Unlock: true, UnlockAdjacent: true}},
		{Name: "ボス", Side: tactics.Enemy, Boss: true, Level: 1, Stats: tactics.Stats{HP: 10}, Weapon: sword, AI: tactics.Hold, Pos: tactics.Pos{X: 13, Y: 1}},
	}
	b, _, err := tactics.New(tactics.Setup{
		Terrain: m, Units: append(units, extra...),
		Fixtures: []tactics.FixtureSetup{{ID: "gate", Kind: tactics.SealedDevice, Pos: tactics.Pos{X: 8, Y: 0}, Opens: []tactics.FixtureOpen{{Pos: tactics.Pos{X: 10, Y: 1}, Terrain: floor}}}},
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// operatedAt は、仕掛けを動かしたユニットとターンを返す（動かしていなければ -1）。
func operatedAt(b *tactics.Battle) (unit, turn int, to tactics.Pos) {
	for _, h := range b.History() {
		if h.Action == tactics.Operate {
			return h.Unit, h.Turn, h.To
		}
	}
	return -1, -1, tactics.Pos{}
}

func TestSmartFixturePlayer(t *testing.T) {
	ids := []string{"lord", "scout", "", "soldier"}
	// 主人公は隊の先頭より前に出ず、仲間は離れすぎないので、隊が進むには前を歩く仲間が要る。
	soldier := tactics.UnitSetup{Name: "兵", Side: tactics.Player, Stats: tactics.Stats{HP: 30, Mov: 3, Spd: 5}, Pos: tactics.Pos{X: 1, Y: 1},
		Weapon: tactics.Weapon{Type: tactics.Sword, Might: 10, Hit: 200, MinRange: 1, MaxRange: 1}}
	plan := func(rush bool) autoPlan {
		return autoPlan{Routes: [][]tactics.Pos{{{X: 8, Y: 1}, {X: 12, Y: 1}}}, Fixtures: []fixtureStep{{ID: "gate", Rush: rush}}}
	}
	features := func(fixtures bool) smartFeatures {
		f := smartAll
		f.Hold, f.Fixtures = false, fixtures
		return f
	}
	origin, far := tactics.Pos{X: 0, Y: 1}, tactics.Pos{X: 3, Y: 0}

	t.Run("TC-DES-NG-23-23 隊が進路の点に集まってから、隣から動かせる軽歩兵が仕掛けを動かし、門の奥のボスを倒す", func(t *testing.T) {
		b := playerFixtureBoard(t, origin, far, 6, soldier)
		r := smartPlay(b, ids, plan(false), features(true), 20)
		unit, turn, _ := operatedAt(b)
		// 主人公は 1 ターンに 3 マスなので、(8, 1) から 4 以内（x ≥ 4）に入るのは 2 ターン目。
		if r.Result != tactics.Won || unit != 1 || turn < 2 {
			t.Errorf("結果 %v、動かしたのは %d、%d ターン目", r.Result, unit, turn)
		}
		// Rush は、集まるのを待たない（軽歩兵は 1 ターン目に装置の隣へ届く）。
		b = playerFixtureBoard(t, origin, far, 6, soldier)
		smartPlay(b, ids, plan(true), features(true), 20)
		if unit, turn, _ := operatedAt(b); unit != 1 || turn != 1 {
			t.Errorf("Rush: 動かしたのは %d、%d ターン目", unit, turn)
		}
		// 工夫がなければ仕掛けを動かさず、時間切れになる。
		b = playerFixtureBoard(t, origin, far, 6, soldier)
		r = smartPlay(b, ids, plan(false), features(false), 20)
		if unit, _, _ := operatedAt(b); unit != -1 || r.Result != tactics.Ongoing {
			t.Errorf("工夫なし: 動かしたのは %d、結果 %v", unit, r.Result)
		}
	})

	t.Run("TC-DES-NG-23-24 軽歩兵が作戦の隊にいなければ、主人公が装置の上で動かす", func(t *testing.T) {
		b := playerFixtureBoard(t, origin, far, 6, soldier)
		p := plan(false)
		p.Groups = map[string]int{"scout": 1}
		p.Routes = append(p.Routes, []tactics.Pos{{X: 8, Y: 1}})
		r := smartPlay(b, ids, p, features(true), 20)
		if unit, _, to := operatedAt(b); r.Result != tactics.Won || unit != 0 || to != (tactics.Pos{X: 8, Y: 0}) {
			t.Errorf("結果 %v、動かしたのは %d、位置 %v", r.Result, unit, to)
		}
	})

	t.Run("TC-DES-NG-23-25 攻撃の出番があった番は、集まっていても仕掛けを動かさない", func(t *testing.T) {
		// 軽歩兵（移動 0）は装置の隣にいる。主人公が隣の敵（HP 15、1 撃 10）を倒すのは 2 ターン目。
		enemy := tactics.UnitSetup{Name: "見張り", Side: tactics.Enemy, Level: 1, Stats: tactics.Stats{HP: 15, Spd: 5}, AI: tactics.Hold, Pos: tactics.Pos{X: 5, Y: 2},
			Weapon: tactics.Weapon{Type: tactics.Bow, MinRange: 2, MaxRange: 2}}
		b := playerFixtureBoard(t, tactics.Pos{X: 6, Y: 2}, tactics.Pos{X: 7, Y: 0}, 0, enemy)
		smartPlay(b, ids, plan(false), features(true), 6)
		if unit, turn, _ := operatedAt(b); unit != 1 || turn != 3 {
			t.Errorf("動かしたのは %d、%d ターン目（敵を倒した次の番の 3 ターン目のはず）", unit, turn)
		}
	})

	t.Run("TC-DES-NG-23-26 一撃離脱の持ち主は、攻撃のあと敵の届かないマスへ下がる", func(t *testing.T) {
		for _, on := range []bool{true, false} {
			floor := tactics.Terrain{Name: "石畳", Cost: 1}
			m := [][]tactics.Terrain{make([]tactics.Terrain, 9)}
			for x := range m[0] {
				m[0][x] = floor
			}
			sword := tactics.Weapon{Type: tactics.Sword, Might: 5, Hit: 200, MinRange: 1, MaxRange: 1}
			b, _, err := tactics.New(tactics.Setup{Terrain: m, Units: []tactics.UnitSetup{
				{Name: "軽歩兵", Side: tactics.Player, Lord: true, Stats: tactics.Stats{HP: 30, Mov: 6, Spd: 5}, Weapon: sword, Pos: tactics.Pos{X: 4}, Skill: tactics.Skill{Name: "一撃離脱", Effect: tactics.HitAndRun}},
				{Name: "ボス", Side: tactics.Enemy, Boss: true, Level: 1, Stats: tactics.Stats{HP: 40, Spd: 5}, Weapon: sword, AI: tactics.Hold, Pos: tactics.Pos{X: 8}},
			}}, 1)
			if err != nil {
				t.Fatal(err)
			}
			f := smartAll
			f.Hold, f.HitAndRun = false, on
			smartPlay(b, []string{"scout", ""}, autoPlan{}, f, 1)
			// (4) から (7) へ 3 マス進んで攻撃し、残りの移動 3 で下がれる。敵は動かず射程 1 なので、2 以上離れれば狙われない。
			if boss := b.Units()[1]; boss.HP >= 40 {
				t.Fatal("攻撃していない")
			}
			away := 8 - b.Units()[0].Pos.X
			if on && (away < 2 || b.Units()[0].HP != 25) || !on && away != 1 {
				t.Errorf("工夫 %v: 敵からの距離 %d、HP %d", on, away, b.Units()[0].HP)
			}
		}
	})
	t.Run("TC-DES-NG-23-28 一撃離脱の持ち主は、攻撃のマスでなく下がる先の危険で攻撃を選ぶ", func(t *testing.T) {
		floor := tactics.Terrain{Name: "石畳", Cost: 1}
		m := [][]tactics.Terrain{make([]tactics.Terrain, 9)}
		for x := range m[0] {
			m[0][x] = floor
		}
		// 反撃で 10、攻撃したマスに残れば次の番にも 10。主人公が見込みで受けてよいのは 30 − 30×0.6 = 12 まで。
		b, _, err := tactics.New(tactics.Setup{Terrain: m, Units: []tactics.UnitSetup{
			{Name: "軽歩兵", Side: tactics.Player, Lord: true, Stats: tactics.Stats{HP: 30, Mov: 6, Spd: 5}, Pos: tactics.Pos{X: 4}, Skill: tactics.Skill{Name: "一撃離脱", Effect: tactics.HitAndRun},
				Weapon: tactics.Weapon{Type: tactics.Sword, Might: 5, Hit: 200, MinRange: 1, MaxRange: 1}},
			{Name: "ボス", Side: tactics.Enemy, Boss: true, Level: 1, Stats: tactics.Stats{HP: 40, Spd: 5}, AI: tactics.Hold, Pos: tactics.Pos{X: 8},
				Weapon: tactics.Weapon{Type: tactics.Sword, Might: 10, Hit: 200, MinRange: 1, MaxRange: 1}},
		}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		f := smartAll
		f.Hold, f.HitAndRun = false, true
		smartPlay(b, []string{"scout", ""}, autoPlan{}, f, 1)
		if u := b.Units(); u[1].HP >= 40 || u[0].HP != 20 || 8-u[0].Pos.X < 2 {
			t.Errorf("ボスの HP %d、軽歩兵の HP %d・位置 %v", u[1].HP, u[0].HP, u[0].Pos)
		}
	})

	t.Run("TC-DES-NG-23-29 担当でない仲間は、これから動かす仕掛けのマスで待たない", func(t *testing.T) {
		// 進路の点が装置のマス。兵は届くが、担当の軽歩兵（移動 0）の代わりにそのマスで待たない。
		goal := tactics.Pos{X: 8, Y: 0}
		near := soldier
		near.Pos = tactics.Pos{X: 6, Y: 0}
		b := playerFixtureBoard(t, origin, tactics.Pos{X: 7, Y: 1}, 0, near)
		smartPlay(b, ids, autoPlan{Routes: [][]tactics.Pos{{goal}}, Fixtures: []fixtureStep{{ID: "gate"}}}, features(true), 1)
		if at := b.Units()[3].Pos; at == goal || dist(at, goal) != 1 {
			t.Errorf("兵の位置 %v（装置の隣のはず）", at)
		}
	})

	// direct は、打ち手の 1 つの規則を直接呼ぶための打ち手を作る。
	direct := func(b *tactics.Battle, p autoPlan) *smartPlayer {
		sp := &smartPlayer{f: features(true), bait: -1, baitFailed: map[int]bool{}}
		sp.autoPlayer = &autoPlayer{b: b, ids: ids, plan: p, step: map[int]int{}}
		sp.ban, sp.caution = map[int]map[int]map[tactics.Pos]bool{}, map[int]map[int]bool{}
		sp.lastKill = b.Turn
		sp.refresh()
		return sp
	}
	// 装置の隣の軽歩兵（移動 0）と、進路の点から 4 以内の主人公・兵。
	gatheredBoard := func(t *testing.T) *tactics.Battle {
		near := soldier
		near.Pos = tactics.Pos{X: 6, Y: 2}
		return playerFixtureBoard(t, tactics.Pos{X: 6, Y: 1}, tactics.Pos{X: 7, Y: 0}, 0, near)
	}

	t.Run("TC-DES-NG-23-30 巻き戻しで仕掛けが戻ったら、進路の点も仕掛けを動かす点に戻す", func(t *testing.T) {
		b := gatheredBoard(t)
		p := direct(b, plan(false))
		if _, err := b.Act(tactics.Command{Unit: 1, To: tactics.Pos{X: 7, Y: 0}, Action: tactics.Operate, Target: 0}); err != nil {
			t.Fatal(err)
		}
		p.advanceRoutes()
		if p.step[0] != 1 {
			t.Fatalf("動かしたあとの進路の点 %d", p.step[0])
		}
		h := b.History()
		if err := b.Rewind(h[len(h)-1].ID); err != nil {
			t.Fatal(err)
		}
		p.advanceRoutes()
		if b.Fixtures()[0].Done || p.step[0] != 0 {
			t.Errorf("巻き戻したあと: 装置 %v、進路の点 %d", b.Fixtures()[0].Done, p.step[0])
		}
	})

	t.Run("TC-DES-NG-23-31 宝箱は、敵に狙われないマスからだけ開ける", func(t *testing.T) {
		// 軽歩兵（移動 0）は宝箱の隣。射程 2 の弓が届く所にいれば開けない（受けるダメージは 1 で、倒れる心配はない）。
		for _, tc := range []struct {
			name  string
			enemy tactics.Pos
			open  bool
		}{{"狙われる", tactics.Pos{X: 1, Y: 2}, false}, {"狙われない", tactics.Pos{X: 6, Y: 2}, true}} {
			floor := tactics.Terrain{Name: "石畳", Cost: 1}
			m := make([][]tactics.Terrain, 3)
			for y := range m {
				m[y] = []tactics.Terrain{floor, floor, floor, floor, floor, floor, floor}
			}
			b, _, err := tactics.New(tactics.Setup{Terrain: m, Units: []tactics.UnitSetup{
				{Name: "軽歩兵", Side: tactics.Player, Lord: true, Stats: tactics.Stats{HP: 30, Spd: 5}, Pos: tactics.Pos{X: 1}, Aptitude: tactics.Aptitude{Unlock: true, UnlockAdjacent: true},
					Weapon: tactics.Weapon{Type: tactics.Sword, Might: 5, Hit: 200, MinRange: 1, MaxRange: 1}},
				{Name: "射手", Side: tactics.Enemy, Level: 1, Stats: tactics.Stats{HP: 10, Spd: 5}, AI: tactics.Hold, Pos: tc.enemy,
					Weapon: tactics.Weapon{Type: tactics.Bow, Might: 1, Hit: 200, MinRange: 2, MaxRange: 2}},
				{Name: "ボス", Side: tactics.Enemy, Boss: true, Level: 1, Stats: tactics.Stats{HP: 10}, AI: tactics.Hold, Pos: tactics.Pos{X: 6},
					Weapon: tactics.Weapon{Type: tactics.Sword, MinRange: 1, MaxRange: 1}},
			}, Fixtures: []tactics.FixtureSetup{{ID: "chest", Kind: tactics.Chest, Pos: tactics.Pos{X: 2}, ItemID: "potion", ItemName: "回復薬"}}}, 1)
			if err != nil {
				t.Fatal(err)
			}
			o := direct(b, autoPlan{}).operateOption([]int{0}, map[int]bool{})
			if (o != nil) != tc.open {
				t.Errorf("%s: 開ける候補 %+v", tc.name, o)
			}
		}
	})

	t.Run("TC-DES-NG-23-32 敵を倒せない番が 4 回続いたら、出番があった番でも仕掛けを動かす", func(t *testing.T) {
		b := gatheredBoard(t)
		p := direct(b, plan(false))
		p.busy = true
		for _, tc := range []struct {
			since   int
			operate bool
		}{{3, false}, {4, true}} {
			p.lastKill = b.Turn - tc.since
			o := p.operateOption([]int{1}, map[int]bool{})
			if (o != nil) != tc.operate || o != nil && o.cmd.Action != tactics.Operate {
				t.Errorf("倒せない番 %d 回: 候補 %+v", tc.since, o)
			}
		}
	})
}
