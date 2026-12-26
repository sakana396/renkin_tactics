package core_test

import (
	"math"
	"reflect"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

var (
	testSnare = tactics.Item{ID: "snare", Name: "粘着瓶", Effect: "snare", Range: 4}
	testTonic = tactics.Item{ID: "tonic", Name: "剛力薬", Effect: "power_tonic", Amount: 4, Range: 3}
	itemsF    = smartFeatures{Threat: true, Focus: true, Snare: true, Tonic: true}
)

// itemBoard は、平地 8×3 の試験用の盤の型（smallBoard）を、道具を使う人・仲間・敵に分けて返す。
// 使う人は動けず、攻撃しても 0 ダメージ。仲間と敵は剣（相性なし・射程 1・威力 0・命中 100・重さ 0）で、必ず当たり、必殺も追撃もない。
// 仲間の 1 撃は力 10 − 相手の守備 0 = 10、敵の 1 撃は（力 − 仲間の守備 0）。
func itemBoard(t *testing.T) (setup tactics.Setup, holder, ally, enemy tactics.UnitSetup) {
	t.Helper()
	setup, base, foe := smallBoard(t)
	sword := base.Weapons[0]
	sword.MinRange, sword.MaxRange, sword.Might, sword.Hit, sword.Crit, sword.Weight, sword.Strikes = 1, 1, 0, 100, 0, 0, 1
	sword.EffectiveTags = nil
	plain := func(u tactics.UnitSetup, id string, str int) tactics.UnitSetup {
		u.ID, u.Name = id, id
		u.Stats = tactics.Stats{HP: 20, Str: str, Skl: 50, Spd: 5, Lck: 50}
		u.Weapons = []tactics.Weapon{sword}
		u.AllowedWeaponTypes = []tactics.WeaponType{tactics.Sword}
		u.Skill, u.ClassSkills, u.Items = tactics.Skill{}, nil, nil
		u.Lord, u.Boss, u.Tags = false, false, nil
		return u
	}
	holder = plain(base, "holder", 0)
	holder.Pos = tactics.Pos{X: 0, Y: 1}
	holder.Stats.HP = 30 // 仲間より受けに強いので、道具を後に回さなければ先に動く。
	ally = plain(base, "ally", 10)
	ally.Pos = tactics.Pos{X: 1, Y: 1}
	enemy = plain(foe, "enemy", 0)
	enemy.AI, enemy.Approach, enemy.Group = tactics.Charge, tactics.Direct, "" // 集まるのを待たずに攻めてくる。
	return setup, holder, ally, enemy
}

// itemPlayer は、盤の units で戦闘を始め、工夫 f の打ち手を作る。
func itemPlayer(t *testing.T, setup tactics.Setup, f smartFeatures, units ...tactics.UnitSetup) *smartPlayer {
	t.Helper()
	setup.Units = units
	b, _, err := tactics.New(setup, 1)
	if err != nil {
		t.Fatal(err)
	}
	p := &smartPlayer{autoPlayer: &autoPlayer{b: b, ids: make([]string, len(units)), step: map[int]int{}}, f: f, bait: -1, baitFailed: map[int]bool{}}
	p.refresh()
	return p
}

// itemsLeft は、自軍 i の手持ちの道具の個数の合計。
func itemsLeft(b *tactics.Battle, i int) int {
	n := 0
	for _, s := range b.Units()[i].Items {
		n += s.Count
	}
	return n
}

// farBoss は、届かない所 (7,1) に置く動かないボス（勝ちはボスの撃破）。
func farBoss(enemy tactics.UnitSetup) tactics.UnitSetup {
	enemy.ID, enemy.Name, enemy.Pos, enemy.Boss = "boss", "boss", tactics.Pos{X: 7, Y: 1}, true
	enemy.Stats.HP, enemy.Stats.Mov = 99, 0
	return enemy
}

// TestSnareOption は、粘着瓶を使う場面と使わない場面を確かめる（DES-NG-23）。
func TestSnareOption(t *testing.T) {
	// 守る: 使う人 (0,1)、動けない主人公 (1,1)、敵 (x,1)。主人公は先に行動を終える。
	// 敵は主人公の隣 (2,1) まで動ければ攻撃する。力 60 なら主人公（HP20）は必ず倒れる。力 18 なら
	// 18 減って生き残り、危険の点は 30×18/20＋2 = 29 点で、道具の費用 20 点は上回るが、下限 100 点に届かない。
	for _, tc := range []struct {
		id          string
		x, mov, str int
		count       int
		reachOut    bool
		f           smartFeatures
		want        int
	}{
		{"TC-DES-NG-23-33 来れば仲間を倒す敵を止める", 4, 2, 60, 1, false, itemsF, 1},
		{"TC-DES-NG-23-33 今のマスから届く敵には使わない", 2, 2, 60, 1, false, itemsF, 0},
		{"TC-DES-NG-23-33 届かない敵には使わない", 4, 1, 60, 1, false, itemsF, 0},
		{"TC-DES-NG-23-33 害が下限より小さい敵には使わない", 4, 2, 18, 1, false, itemsF, 0},
		{"TC-DES-NG-23-33 在庫がなければ使わない", 4, 2, 60, 0, false, itemsF, 0},
		{"TC-DES-NG-23-33 工夫が偽なら使わない", 4, 2, 60, 1, false, smartFeatures{Threat: true, Focus: true, Tonic: true}, 0},
		{"TC-DES-NG-23-33 距離 5 には届かない", 5, 3, 60, 1, false, itemsF, 0},
		{"TC-DES-NG-23-33 届け上手なら距離 5 に届く", 5, 3, 60, 1, true, itemsF, 1},
	} {
		t.Run(tc.id, func(t *testing.T) {
			setup, holder, ally, enemy := itemBoard(t)
			if tc.count > 0 {
				holder.Items = []tactics.ItemStack{{Item: testSnare, Count: tc.count}}
			}
			if tc.reachOut {
				holder.Skill = tactics.Skill{Name: "届け上手", Effect: tactics.ReachOut, Range: 2}
			}
			ally.Lord = true
			enemy.Pos, enemy.Stats.Mov, enemy.Stats.Str = tactics.Pos{X: tc.x, Y: 1}, tc.mov, tc.str
			p := itemPlayer(t, setup, tc.f, holder, ally, enemy, farBoss(enemy))
			p.phase()
			if got := len(p.itemUses); got != tc.want {
				t.Fatalf("使った数 = %d、期待 %d: %v", got, tc.want, p.itemUses)
			}
			if got := itemsLeft(p.b, 0); got != tc.count-tc.want {
				t.Errorf("在庫 = %d、期待 %d", got, tc.count-tc.want)
			}
			if tc.want == 0 {
				return
			}
			u := p.itemUses[0]
			if u.Effect != "snare" || u.target != 2 || u.Attacked || u.snareResult() != snareNear || !p.b.Units()[1].Alive || p.b.Units()[2].Pos != enemy.Pos {
				t.Errorf("記録 %+v、主人公の生存 %v、敵の位置 %v", u, p.b.Units()[1].Alive, p.b.Units()[2].Pos)
			}
		})
	}

	t.Run("TC-DES-NG-23-33 結果の分類", func(t *testing.T) {
		for _, tc := range []struct {
			u    itemUse
			want string
		}{
			{itemUse{Fell: true, Attacked: true, Free: true}, snareFell},
			{itemUse{Attacked: true, Free: true, Fixed: true}, snareHit},
			{itemUse{Free: true, Fixed: true}, snareIdle},
			{itemUse{Free: true}, snareNear},
			{itemUse{}, snareFar},
		} {
			if got := tc.u.snareResult(); got != tc.want {
				t.Errorf("%+v = %q、期待 %q", tc.u, got, tc.want)
			}
		}
	})

	// 続く: 仲間 (1,1)（移動 1）は、(2,1) へ出れば HP10 の獲物 (3,1) を 1 撃で倒せるが、そこは後ろの敵 (4,1)（移動 2・力 60）に
	// 襲われるので、そのままでは攻撃しない。後ろの敵を止めれば出て倒せるので、使う人が先に止め、仲間が続いて倒す。
	for _, tc := range []struct {
		id   string
		f    smartFeatures
		uses int
	}{
		{"TC-DES-NG-23-34 後ろの敵を止めて仲間が攻撃する", itemsF, 1},
		{"TC-DES-NG-23-34 工夫が偽なら攻撃も見送る", smartFeatures{Threat: true, Focus: true}, 0},
	} {
		t.Run(tc.id, func(t *testing.T) {
			setup, holder, ally, enemy := itemBoard(t)
			holder.Items = []tactics.ItemStack{{Item: testSnare, Count: 1}}
			holder.Lord = true
			ally.Stats.Mov = 1
			prey := enemy
			prey.ID, prey.Name, prey.Pos, prey.Stats.HP, prey.Stats.Mov = "prey", "prey", tactics.Pos{X: 3, Y: 1}, 10, 0
			enemy.Pos, enemy.Stats.Mov, enemy.Stats.Str = tactics.Pos{X: 4, Y: 1}, 2, 60
			p := itemPlayer(t, setup, tc.f, holder, ally, enemy, prey, farBoss(enemy))
			p.phase()
			units := p.b.Units()
			if len(p.itemUses) != tc.uses || units[3].Alive != (tc.uses == 0) {
				t.Fatalf("使用 %v（期待 %d）、獲物の生存 %v", p.itemUses, tc.uses, units[3].Alive)
			}
			if tc.uses == 1 && (p.itemUses[0].target != 2 || p.itemUses[0].Next != "見込んだ相手を攻撃:ally→prey" || !units[1].Alive) {
				t.Errorf("記録 %+v、仲間の生存 %v", p.itemUses[0], units[1].Alive)
			}
		})
	}
}

// TestTonicOption は、剛力薬を使う場面と使わない場面を確かめる（DES-NG-23）。剛力薬は力 +4 なので、仲間の 1 撃は 10 から 14 になる。
func TestTonicOption(t *testing.T) {
	// 次の攻撃: 仲間 (1,1)（移動 1）が、動かない相手 (3,1) を (2,1) から攻撃する。
	noTonic := itemsF
	noTonic.Tonic = false
	for _, tc := range []struct {
		id    string
		hp    int
		boss  bool
		count int
		f     smartFeatures
		want  int
	}{
		{"TC-DES-NG-23-35 薬なしで 9 割以上ボスを倒せるなら使わない", 0, true, 1, itemsF, 0},
		{"TC-DES-NG-23-35 薬でボスを倒せるようになる", 14, true, 1, itemsF, 1},
		{"TC-DES-NG-23-35 薬なしでボスを倒せるなら使わない", 10, true, 1, itemsF, 0},
		{"TC-DES-NG-23-35 薬でもボスを倒せないなら使わない", 40, true, 1, itemsF, 0},
		{"TC-DES-NG-23-35 普通の敵 1 体のためには使わない", 14, false, 1, itemsF, 0},
		{"TC-DES-NG-23-35 在庫がなければ使わない", 14, true, 0, itemsF, 0},
		{"TC-DES-NG-23-35 工夫が偽なら使わない", 14, true, 1, noTonic, 0},
	} {
		t.Run(tc.id, func(t *testing.T) {
			setup, holder, ally, enemy := itemBoard(t)
			if tc.count > 0 {
				holder.Items = []tactics.ItemStack{{Item: testTonic, Count: tc.count}}
			}
			holder.Lord = true
			ally.Stats.Mov = 1
			enemy.Pos, enemy.Stats.HP, enemy.Stats.Mov, enemy.Boss = tactics.Pos{X: 3, Y: 1}, tc.hp, 0, tc.boss
			if tc.hp == 0 {
				// 追撃つき（速さの差 4）・命中 86（本当の確率 0.96）で HP14 の相手: 薬なしは 2 回とも当てて倒す（0.92）、薬ありは 1 回で足りる（0.998）。
				enemy.Stats.HP, ally.Stats.Spd, ally.Stats.Skl = 14, 9, 10
				ally.Weapons = append([]tactics.Weapon(nil), ally.Weapons...)
				ally.Weapons[0].Hit = 76
			}
			units := []tactics.UnitSetup{holder, ally, enemy}
			if !tc.boss {
				units = append(units, farBoss(enemy))
			}
			p := itemPlayer(t, setup, tc.f, units...)
			p.phase()
			if got := len(p.itemUses); got != tc.want {
				t.Fatalf("使った数 = %d、期待 %d: %v", got, tc.want, p.itemUses)
			}
			if got := itemsLeft(p.b, 0); got != tc.count-tc.want {
				t.Errorf("在庫 = %d、期待 %d", got, tc.count-tc.want)
			}
			if tc.want == 1 && (p.itemUses[0].target != 1 || p.itemUses[0].Kills != 1 || p.b.Result != tactics.Won) {
				t.Errorf("記録 %+v、結果 %v（勝つはず）", p.itemUses[0], p.b.Result)
			}
		})
	}

	// 反撃: 動けない仲間 (1,1) に、HP14・力 1 の敵が n 体、次の番に隣へ来て攻撃する。薬があれば反撃の 1 撃で 1 体ずつ倒す。
	// 増える撃破の見込みは n 体なので、2 体以上のときだけ使う。
	for _, tc := range []struct {
		id    string
		n     int
		reach int     // 敵の武器の最大射程
		str   int     // 敵の 1 撃
		kills float64 // 反撃で増える撃破の見込み
		want  int
	}{
		{"TC-DES-NG-23-36 3 体への反撃に使う", 3, 1, 1, 3, 1},
		{"TC-DES-NG-23-36 2 体への反撃に使う", 2, 1, 1, 2, 1},
		{"TC-DES-NG-23-36 1 体への反撃には使わない", 1, 1, 1, 1, 0},
		{"TC-DES-NG-23-36 反撃の届かない敵には使わない", 3, 2, 1, 0, 0},
		// HP20 の仲間は 1 撃目で倒れるので、1 体にも反撃できない。
		{"TC-DES-NG-23-36 反撃の前に倒れるなら使わない", 3, 1, 60, 0, 0},
		// 1 撃 10 なので、1 体目には反撃できるが、2 体目の 1 撃で倒れる。増える撃破は 1 体まで。
		{"TC-DES-NG-23-36 続けて攻められて倒れるなら使わない", 3, 1, 10, 1, 0},
	} {
		t.Run(tc.id, func(t *testing.T) {
			setup, holder, ally, enemy := itemBoard(t)
			holder.Items = []tactics.ItemStack{{Item: testTonic, Count: 1}}
			ally.Lord = true
			units := []tactics.UnitSetup{holder, ally}
			for y := range tc.n {
				e := enemy
				e.ID, e.Pos, e.Stats.HP, e.Stats.Str, e.Stats.Mov = string(rune('a'+y)), tactics.Pos{X: 4, Y: y}, 14, tc.str, 3
				e.Weapons = append([]tactics.Weapon(nil), e.Weapons...)
				e.Weapons[0].MaxRange = tc.reach
				units = append(units, e)
			}
			p := itemPlayer(t, setup, itemsF, append(units, farBoss(enemy))...)
			if _, kills := p.counterGain(1, ally.Pos, ally.Weapons[0], -1, 4, nil); math.Abs(kills-tc.kills) > 1e-9 {
				t.Errorf("反撃で増える撃破の見込み = %v、期待 %v", kills, tc.kills)
			}
			p.phase()
			if got := len(p.itemUses); got != tc.want {
				t.Fatalf("使った数 = %d、期待 %d: %v", got, tc.want, p.itemUses)
			}
			if tc.want == 1 && (p.itemUses[0].target != 1 || p.itemUses[0].Kills != tc.n) {
				t.Errorf("記録 %+v、期待の撃破 %d", p.itemUses[0], tc.n)
			}
		})
	}
}

// TestItemRewind は、巻き戻しで粘着瓶・剛力薬の在庫・効果・使用の記録が戻ることを確かめる（DES-NG-15・23）。
func TestItemRewind(t *testing.T) {
	t.Run("TC-DES-NG-23-37 使ったターンの初めへ戻す", func(t *testing.T) {
		setup, holder, ally, enemy := itemBoard(t)
		holder.Items = []tactics.ItemStack{{Item: testSnare, Count: 1}}
		ally.Lord = true
		enemy.Pos, enemy.Stats.Mov, enemy.Stats.Str = tactics.Pos{X: 4, Y: 1}, 2, 60
		p := itemPlayer(t, setup, itemsF, holder, ally, enemy, farBoss(enemy))
		start := &smartTurn{step: map[int]int{}}
		p.phase()
		if len(p.itemUses) != 1 || itemsLeft(p.b, 0) != 0 || p.holds(0) {
			t.Fatalf("前提: 1 個使って、もう使えないはず: %v", p.itemUses)
		}
		if err := p.b.Rewind(p.firstID); err != nil {
			t.Fatal(err)
		}
		p.restoreTurn(start)
		if len(p.itemUses) != 0 || itemsLeft(p.b, 0) != 1 || p.b.Units()[2].Snared {
			t.Fatalf("記録 %v、在庫 %d、効果 %v", p.itemUses, itemsLeft(p.b, 0), p.b.Units()[2].Snared)
		}
		p.firstID, p.hasFirst, p.endPos = 0, false, nil
		p.phase()
		if len(p.itemUses) != 1 || itemsLeft(p.b, 0) != 0 {
			t.Errorf("やり直しでも同じ場面で使うはず: %v", p.itemUses)
		}
	})
	t.Run("TC-DES-NG-23-37 後のターンの初めへ戻す", func(t *testing.T) {
		// 1 ターン目に敵を止めるが、2 ターン目には瓶がなく、動けない仲間が必ず倒れる。巻き戻しは主人公の分の 3 回を残して 7 回使う
		//（T2・T2・T1 の繰り返しで、最後は T2）。1 ターン目に 1 個使ったままなので、記録は 1 件、在庫は 0 が期待値。
		setup, holder, ally, enemy := itemBoard(t)
		holder.Items = []tactics.ItemStack{{Item: testSnare, Count: 1}}
		holder.Lord = true
		enemy.Pos, enemy.Stats.Mov, enemy.Stats.Str = tactics.Pos{X: 4, Y: 1}, 2, 60
		setup.Units = []tactics.UnitSetup{holder, ally, enemy, farBoss(enemy)}
		b, _, err := tactics.New(setup, 1)
		if err != nil {
			t.Fatal(err)
		}
		f := itemsF
		f.Rewind = true
		r := smartPlay(b, make([]string, 4), autoPlan{}, f, 2)
		if r.Rewinds != 7 || len(r.ItemUses) != 1 || r.ItemUses[0].Turn != 1 || itemsLeft(b, 0) != 0 {
			t.Errorf("巻き戻し %d（期待 7）、記録 %v、在庫 %d", r.Rewinds, r.ItemUses, itemsLeft(b, 0))
		}
	})
}

// TestItemsOffUnchanged は、工夫 Snare・Tonic が偽なら、道具を持たせても 1 手も変わらないことを確かめる（DES-NG-23）。
func TestItemsOffUnchanged(t *testing.T) {
	t.Run("TC-DES-NG-23-38 工夫が偽なら持たせても同じ出来事", func(t *testing.T) {
		// 出来事（移動・撃ち合いの結果・道具・爆心など）を、手持ちの違うユニットの写しを除いて比べ、装備は別に比べる。
		type step struct {
			Event    tactics.Event
			Equipped []int
		}
		play := func(items bool) (out []step, left int) {
			c, err := core.NewCampaignAt(alchemyCatalog(t), core.Withdraw, "ch03")
			if err != nil {
				t.Fatal(err)
			}
			if items {
				it10Prepare(t, c, "ch03")
			}
			s, ids, err := autoCampaignBattle(c, 1, 6)
			if err != nil {
				t.Fatal(err)
			}
			plan := it09MeasurePlan([]tactics.Pos{{X: 8, Y: 10}, {X: 8, Y: 6}, {X: 8, Y: 3}})
			plan.Observe = func(events []tactics.Event) {
				for _, e := range events {
					st := step{Event: e}
					for _, u := range e.Units {
						st.Equipped = append(st.Equipped, u.Equipped)
					}
					st.Event.Units = nil
					out = append(out, st)
				}
			}
			smartPlay(s.Battle, ids, plan, it09MeasureFeatures(true), 12)
			for _, u := range s.Battle.Units() {
				for _, it := range u.Items {
					if it.Item.Effect != "" {
						left += it.Count
					}
				}
			}
			return out, left
		}
		without, _ := play(false)
		with, left := play(true)
		if len(without) == 0 || !reflect.DeepEqual(without, with) {
			t.Errorf("出来事が変わった（持たせない %d 件、持たせた %d 件）", len(without), len(with))
		}
		if left != 4 {
			t.Errorf("粘着瓶・剛力薬の残り = %d、期待 4", left)
		}
	})
}

// TestItemEstimate は、道具が効いたと仮定した見積もりが、実際に使ったあとの規則の値と同じことを確かめる（DES-NG-14・23）。
func TestItemEstimate(t *testing.T) {
	for _, tc := range []struct {
		id                    string
		str, weight, spd, def int
		foeHit                int  // 敵の命中（敵の技は 0）
		team, foeTeam         bool // 連携（隣に味方）を、仲間・敵が持つ
	}{
		{"TC-DES-NG-23-39 剛力薬の攻撃の予想", 10, 0, 5, 0, 100, false, false},
		{"TC-DES-NG-23-39 剛力薬の攻撃の予想（守備で 0 に止まる）", 3, 0, 5, 5, 100, false, false},
		{"TC-DES-NG-23-39 剛力薬の攻撃の予想（軽くなって追撃する。反撃の命中は 88 から 80）", 2, 6, 9, 0, 98, false, false},
		{"TC-DES-NG-23-39 剛力薬の攻撃の予想（軽くなって追撃されない）", 2, 6, 5, 0, 60, false, false},
		{"TC-DES-NG-23-39 剛力薬の攻撃の予想（連携を足しても 0 に止まる）", 3, 0, 5, 6, 100, true, false},
		{"TC-DES-NG-23-39 剛力薬の攻撃の予想（敵の連携で 0 に止まる）", 4, 0, 5, 5, 100, false, true},
	} {
		t.Run(tc.id, func(t *testing.T) {
			setup, holder, ally, enemy := itemBoard(t)
			holder.Items = []tactics.ItemStack{{Item: testTonic, Count: 1}}
			holder.Lord = true
			ally.Stats.Str, ally.Stats.Spd = tc.str, tc.spd
			ally.Weapons = append([]tactics.Weapon(nil), ally.Weapons...)
			ally.Weapons[0].Weight = tc.weight
			enemy.Pos, enemy.Boss, enemy.Stats.Mov, enemy.Stats.Def, enemy.Stats.Skl = tactics.Pos{X: 2, Y: 1}, true, 0, tc.def, 0
			enemy.Weapons = append([]tactics.Weapon(nil), enemy.Weapons...)
			enemy.Weapons[0].Hit = tc.foeHit
			buddy := enemy
			buddy.ID, buddy.Pos, buddy.Boss = "buddy", tactics.Pos{X: 3, Y: 1}, false
			teamwork := tactics.Skill{Name: "連携", Effect: tactics.Teamwork, Power: 2, Guard: 2}
			if tc.team {
				ally.Skill = teamwork
			}
			if tc.foeTeam {
				enemy.Skill = teamwork
			}
			p := itemPlayer(t, setup, itemsF, holder, ally, enemy, buddy)
			cmd := tactics.Command{Unit: 1, To: ally.Pos, Action: tactics.Attack, Target: 2}
			plain, err := p.forecast(cmd)
			if err != nil {
				t.Fatal(err)
			}
			p.boost = map[int]int{1: 4}
			guess, err := p.forecast(cmd)
			if err != nil {
				t.Fatal(err)
			}
			at := ally.Pos
			if _, err := p.b.Act(tactics.Command{Unit: 0, To: holder.Pos, Action: tactics.UseItem, Item: 0, ItemTarget: &at}); err != nil {
				t.Fatal(err)
			}
			real, err := p.b.Forecast(cmd)
			if err != nil {
				t.Fatal(err)
			}
			if plain.Attacker.Damage == real.Attacker.Damage {
				t.Fatal("前提: 薬でダメージが変わるはず")
			}
			side := func(f tactics.ForecastSide) [4]int { return [4]int{f.Damage, f.HitRate, f.Count, f.CritRate} }
			if side(guess.Attacker) != side(real.Attacker) || side(guess.Defender) != side(real.Defender) {
				t.Errorf("ダメージ・命中・回数・必殺の見積もり %v・反撃 %v、実際 %v・反撃 %v", side(guess.Attacker), side(guess.Defender), side(real.Attacker), side(real.Defender))
			}
		})
	}
	t.Run("TC-DES-NG-23-39 粘着瓶のあとの敵の届く範囲", func(t *testing.T) {
		setup, holder, ally, enemy := itemBoard(t)
		holder.Items = []tactics.ItemStack{{Item: testSnare, Count: 1}}
		holder.Lord = true
		enemy.Pos, enemy.Stats.Mov = tactics.Pos{X: 4, Y: 1}, 2
		p := itemPlayer(t, setup, itemsF, holder, ally, enemy, farBoss(enemy))
		before := p.zone[2]
		var guess map[int]map[tactics.Pos]bool
		p.withSnare(2, func() { guess = p.zone[2] })
		if !reflect.DeepEqual(p.zone[2], before) || reflect.DeepEqual(guess, before) {
			t.Fatal("仮定は、間だけ範囲を変えて元に戻すはず")
		}
		at := enemy.Pos
		if _, err := p.b.Act(tactics.Command{Unit: 0, To: holder.Pos, Action: tactics.UseItem, Item: 0, ItemTarget: &at}); err != nil {
			t.Fatal(err)
		}
		p.refresh()
		if !reflect.DeepEqual(p.zone[2], guess) {
			t.Errorf("使ったあとの範囲 %v、見積もり %v", p.zone[2], guess)
		}
	})
}
