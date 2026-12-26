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
}
