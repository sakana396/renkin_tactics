package tactics_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

var teamworkSkill = tactics.Skill{Name: "連携", Effect: tactics.Teamwork, Power: 2, Guard: 2}
var hitAndRunSkill = tactics.Skill{Name: "一撃離脱", Effect: tactics.HitAndRun}

// 移動前からは上限を超え、移動した分だけ届く爆心で試す（DES-NG-30）。
func TestNG10BombRange(t *testing.T) {
	for _, tc := range []struct {
		name                string
		damage, radius, max int
	}{
		{"小さな爆弾", 8, 1, 4},
		{"大きな爆弾", 12, 2, 3},
		{"投げ火", 10, 0, 5},
	} {
		for _, extra := range []int{0, 1} {
			t.Run(fmt.Sprintf("TC-DES-NG-30-01 %s 遠投 +%d", tc.name, extra), func(t *testing.T) {
				it := bomb(tc.damage, tc.radius, tc.max)
				s := blastSetup(it)
				s.Units[0].Pos = pos(0, 8)
				if extra != 0 {
					s.Units[0].Skill = tactics.Skill{Name: "遠投", Effect: tactics.LongThrow, Range: 1}
				}
				b := mustNew(t, s)
				noRolls(t, b)
				to, limit := pos(1, 8), tc.max+extra
				cmd := throwCmd(0, to, pos(1+limit, 8))
				before := cantoSnapshot(b)
				if _, err := b.BlastForecast(throwCmd(0, pos(0, 8), *cmd.Blast)); !errors.Is(err, tactics.ErrOutOfThrowRange) {
					t.Fatalf("移動前の予想: %v", err)
				}
				out := throwCmd(0, to, pos(2+limit, 8))
				if _, err := b.BlastForecast(out); !errors.Is(err, tactics.ErrOutOfThrowRange) {
					t.Fatalf("範囲外の予想: %v", err)
				}
				if _, err := b.Act(out); !errors.Is(err, tactics.ErrOutOfThrowRange) || !reflect.DeepEqual(cantoSnapshot(b), before) {
					t.Fatalf("範囲外の実行で状態が変化、または誤りが違う: %v", err)
				}
				f, err := b.BlastForecast(cmd)
				if err != nil || f.Damage != tc.damage || f.Radius != tc.radius {
					t.Fatalf("上限の予想: %+v %v", f, err)
				}
				mustAct(t, b, cmd)
			})
		}
	}
}

// 同じ槍同士なので通常ダメージは 6 + 7 - 3 = 10（DES-NG-30）。
func teamworkBoard() tactics.Setup {
	s := tactics.Setup{Terrain: grid(".........", ".........", ".........", ".........")}
	a, d := lord(1, 1, 6), foe("相手", 3, 1)
	for _, u := range []*tactics.UnitSetup{&a, &d} {
		u.Stats = tactics.Stats{HP: 90, Str: 6, Def: 3, Mov: 6, Spd: 5}
		u.Weapon = tactics.Weapon{Name: "鉄の槍", Type: tactics.Lance, Hit: 85, Might: 7, MinRange: 1, MaxRange: 1}
		u.AllowedWeaponTypes = []tactics.WeaponType{tactics.Lance}
	}
	s.Units = []tactics.UnitSetup{a, d, ally("味方", 2, 0, 0), ally("味方2", 0, 3, 0), boss(8, 3)}
	return s
}

func TestNG10TeamworkPosition(t *testing.T) {
	for _, tc := range []struct {
		name               string
		start, ally, other tactics.Pos
		dead, enemy        bool
		want               int
	}{
		{"移動して隣へ", pos(1, 1), pos(2, 0), pos(0, 3), false, false, 12},
		{"移動して離れる", pos(1, 1), pos(1, 0), pos(0, 3), false, false, 10},
		{"二人いても一度", pos(1, 1), pos(2, 0), pos(2, 2), false, false, 12},
		{"倒れている", pos(2, 1), pos(2, 0), pos(0, 3), true, false, 10},
		{"敵は対象外", pos(2, 1), pos(2, 0), pos(0, 3), false, true, 10},
		{"遠い味方だけ", pos(2, 1), pos(0, 0), pos(0, 3), false, false, 10},
	} {
		t.Run("TC-DES-NG-30-03 "+tc.name, func(t *testing.T) {
			s := teamworkBoard()
			s.Units[0].Pos, s.Units[0].Skill = tc.start, teamworkSkill
			s.Units[2].Pos, s.Units[3].Pos = tc.ally, tc.other
			if tc.enemy {
				s.Units[2] = foe("別陣営", tc.ally.X, tc.ally.Y)
			}
			b := mustNew(t, s)
			if tc.dead {
				b.KillUnit(2)
			}
			b.SetRoll(func() int { return 10 })
			cmd := tactics.Command{Unit: 0, To: pos(2, 1), Action: tactics.Attack, Target: 1}
			f := mustForecast(t, b, cmd)
			if f.Attacker.Damage != tc.want || f.Attacker.HitRate != 75 || f.Defender.HitRate != 75 || f.Attacker.CritRate != 0 {
				t.Fatalf("予測: %+v", f)
			}
			if got := strikes(mustAct(t, b, cmd)); len(got) != 2 || got[0].Amount != tc.want {
				t.Fatalf("実際の打撃: %+v", got)
			}
		})
	}
}

func TestNG10TeamworkDamage(t *testing.T) {
	for _, tc := range []struct {
		name           string
		attack, defend bool
		want, reply    int
	}{
		{"攻撃側だけ", true, false, 12, 8},
		{"防御側だけ", false, true, 8, 12},
		{"両側", true, true, 10, 10},
		{"両側なし", false, false, 10, 10},
	} {
		t.Run("TC-DES-NG-30-04 "+tc.name, func(t *testing.T) {
			s := teamworkBoard()
			s.Units[0].Stats.Spd = 9
			s.Units = append(s.Units, foe("敵の味方", 3, 0))
			if tc.attack {
				s.Units[0].Skill = teamworkSkill
			}
			if tc.defend {
				s.Units[1].Skill = teamworkSkill
			}
			b := mustNew(t, s)
			draws := 0
			b.SetRoll(func() int { draws++; return 10 })
			cmd := tactics.Command{To: pos(2, 1), Action: tactics.Attack, Target: 1}
			f := mustForecast(t, b, cmd)
			if f.Attacker.Damage != tc.want || f.Defender.Damage != tc.reply || f.Attacker.Count != 2 || f.Defender.Count != 1 || draws != 0 {
				t.Fatalf("予測: %+v、乱数 %d", f, draws)
			}
			got := strikes(mustAct(t, b, cmd))
			if len(got) != 3 || got[0].Amount != tc.want || got[1].Amount != tc.reply || got[2].Amount != tc.want || draws != 9 {
				t.Fatalf("打撃: %+v、乱数 %d", got, draws)
			}
		})
	}
	for _, tc := range []struct {
		name                         string
		attack, defend, crit, pavise bool
		defense, terrain, want       int
	}{
		{"TC-DES-NG-30-05 特効", true, false, false, false, 9, 0, 14},
		{"TC-DES-NG-30-05 特効と地形", true, false, false, false, 9, 1, 13},
		{"TC-DES-NG-30-05 連携なしと地形", false, false, false, false, 9, 1, 11},
		{"TC-DES-NG-30-05 連携なし", false, false, false, false, 9, 0, 12},
		{"TC-DES-NG-30-06 被ダメージの下限", false, true, false, false, 12, 0, 0},
		{"TC-DES-NG-30-06 必殺と guard", false, true, true, false, 3, 0, 24},
		{"TC-DES-NG-30-06 必殺と guard と大盾", false, true, true, true, 3, 0, 12},
		{"TC-DES-NG-30-06 必殺と power", true, false, true, false, 3, 0, 36},
		{"TC-DES-NG-30-06 必殺と power と大盾", true, false, true, true, 3, 0, 18},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := teamworkBoard()
			s.Units[1].Stats.Def = tc.defense
			s.Terrain[1][3].Def = tc.terrain
			if tc.defense == 9 {
				s.Units[0].Weapon.Might = 5
				s.Units[0].Weapon.EffectiveTags = []string{"armor"}
				s.Units[1].Tags = []string{"armor"}
			}
			if tc.attack {
				s.Units[0].Skill = teamworkSkill
			}
			if tc.defend {
				s.Units[1].Skill = teamworkSkill
				s.Units = append(s.Units, foe("敵の味方", 3, 0))
			}
			if tc.crit {
				s.Units[0].Weapon.Crit = 100
			}
			if tc.pavise {
				s.Units[1].ClassSkills = []tactics.Skill{{Name: "大盾", Effect: tactics.Pavise, Chance: 30}}
			}
			b := mustNew(t, s)
			b.SetRoll(func() int { return 10 })
			cmd := tactics.Command{To: pos(2, 1), Action: tactics.Attack, Target: 1}
			if !tc.crit {
				if f := mustForecast(t, b, cmd); f.Attacker.Damage != tc.want {
					t.Fatalf("予測: %+v", f)
				}
			}
			got := strikes(mustAct(t, b, cmd))
			if len(got) == 0 || got[0].Amount != tc.want {
				t.Fatalf("打撃: %+v、期待値 %d", got, tc.want)
			}
		})
	}
}

func TestNG10EffectItemRange(t *testing.T) {
	for _, it := range []tactics.Item{
		{Effect: "power_tonic", Amount: 4, Range: 3},
		{Effect: "snare", Range: 4},
	} {
		for _, extra := range []int{0, 2} {
			t.Run(fmt.Sprintf("TC-DES-NG-30-08 %s 届け上手 +%d", it.Effect, extra), func(t *testing.T) {
				s := teamworkBoard()
				s.Units[0].Items = []tactics.ItemStack{{Item: it, Count: 1}}
				if extra != 0 {
					s.Units[0].Skill = tactics.Skill{Name: "届け上手", Effect: tactics.ReachOut, Range: 2}
				}
				to := pos(1, 0)
				limit := it.Range + extra
				at, outside := pos(1+limit, 0), pos(2+limit, 0)
				target, far := 2, 3
				if it.Effect == "snare" {
					target, far = 1, 4
				}
				s.Units[target].Pos, s.Units[far].Pos = at, outside
				b := mustNew(t, s)
				noRolls(t, b)
				cmd := tactics.Command{To: to, Action: tactics.UseItem, ItemTarget: &at}
				targets := b.ItemTargets(cmd)
				if !slices.Contains(targets, target) || slices.Contains(targets, far) || slices.Contains(targets, 0) != (it.Effect == "power_tonic") {
					t.Fatalf("対象: %v", targets)
				}
				f, err := b.ItemForecast(cmd)
				if err != nil || f.Unit != target {
					t.Fatalf("予想: %+v %v", f, err)
				}
				out := cmd
				out.ItemTarget = &outside
				before := cantoSnapshot(b)
				if _, err := b.ItemForecast(out); !errors.Is(err, tactics.ErrOutOfRange) {
					t.Fatalf("範囲外の予想: %v", err)
				}
				if _, err := b.Act(out); !errors.Is(err, tactics.ErrOutOfRange) || !reflect.DeepEqual(cantoSnapshot(b), before) {
					t.Fatalf("範囲外の実行: %v", err)
				}
				mustAct(t, b, cmd)
				u := b.Units()[target]
				if it.Effect == "power_tonic" && (u.PowerTonic != 4 || f.After.Mag != f.Before.Mag+4) || it.Effect == "snare" && (!u.Snared || f.After.Mov != 0) {
					t.Fatalf("効果: %+v、予想: %+v", u, f)
				}
			})
		}
	}
}

func TestNG10HitAndRun(t *testing.T) {
	for _, tc := range []struct {
		name string
		roll int
		end  tactics.Action
	}{
		{"命中して再移動", 10, tactics.CantoMove},
		{"外れてその場で終了", 99, tactics.CantoEnd},
	} {
		t.Run("TC-DES-NG-30-10 "+tc.name, func(t *testing.T) {
			s := teamworkBoard()
			s.Units[0].Pos, s.Units[0].Skill = pos(0, 1), hitAndRunSkill
			b := mustNew(t, s)
			b.SetRoll(func() int { return tc.roll })
			for _, i := range []int{2, 3} {
				mustAct(t, b, tactics.Command{Unit: i, To: s.Units[i].Pos, Action: tactics.Wait})
			}
			before := snapshot(b)
			ev := mustAct(t, b, tactics.Command{To: pos(2, 1), Action: tactics.Attack, Target: 1})
			p, ok := b.PendingCanto()
			if !ok || p.Remaining != 4 || indexOf(ev, tactics.EventPhaseStart) >= 0 {
				t.Fatalf("再移動待ち: %+v %v、イベント: %+v", p, ok, ev)
			}
			pending := cantoSnapshot(b)
			// 敵のマスを避け、上段を通ると (5, 0) まで 4、(6, 0) まで 5。
			// (2, 0) の味方は通り抜けられる。
			if _, err := b.Act(tactics.Command{To: pos(6, 0), Action: tactics.CantoMove}); !errors.Is(err, tactics.ErrUnreachable) || !reflect.DeepEqual(cantoSnapshot(b), pending) {
				t.Fatalf("残りを超えた再移動: %v", err)
			}
			to := pos(2, 1)
			if tc.end == tactics.CantoMove {
				to = pos(5, 0)
			}
			ev = mustAct(t, b, tactics.Command{To: to, Action: tc.end})
			if _, ok := b.PendingCanto(); ok || indexOf(ev, tactics.EventPhaseStart) < 0 || b.Units()[0].Pos != to {
				t.Fatalf("再移動の終了: %+v", ev)
			}
			if err := b.Rewind(p.HistoryID); err != nil {
				t.Fatal(err)
			}
			assertEqual(t, "移動の前に巻き戻す", snapshot(b), before)
		})
	}
	for _, tc := range []struct {
		name      string
		edit      func(*tactics.Setup)
		enemyTurn bool
	}{
		{"残り 0", func(s *tactics.Setup) { s.Units[0].Stats.Mov = 1 }, false},
		{"反撃で死亡", func(s *tactics.Setup) { s.Units[0].Stats.HP = 5; s.Units[0].Lord = false; s.Units[3].Lord = true }, false},
		{"勝利", func(s *tactics.Setup) { s.Units[1].Boss = true; s.Units[1].Stats.HP = 5; s.Units[4].Boss = false }, false},
		{"敵軍の番に反撃", func(s *tactics.Setup) { s.Units[0].Pos = pos(2, 1) }, true},
	} {
		t.Run("TC-DES-NG-30-12 "+tc.name, func(t *testing.T) {
			s := teamworkBoard()
			s.Units[0].Skill = hitAndRunSkill
			tc.edit(&s)
			b := mustNew(t, s)
			b.SetRoll(func() int { return 10 })
			if tc.enemyTurn {
				b.SetEnemyTarget(func(unit int) int {
					if unit == 1 {
						return 0
					}
					return -1
				})
				ev := mustEndPhase(t, b)
				if got := strikes(ev); len(got) != 2 || got[1].Unit != 0 {
					t.Fatalf("反撃がない: %+v", got)
				}
			} else {
				mustAct(t, b, tactics.Command{To: pos(2, 1), Action: tactics.Attack, Target: 1})
			}
			if _, ok := b.PendingCanto(); ok {
				t.Fatal("再移動を待っている")
			}
		})
	}
}

func TestNG10CantoActions(t *testing.T) {
	for _, skill := range []tactics.Skill{hitAndRunSkill, cantoSkill} {
		for _, tc := range []struct {
			name   string
			action tactics.Action
			item   tactics.Item
		}{
			{name: "攻撃", action: tactics.Attack},
			{name: "杖", action: tactics.Heal},
			{"回復薬", tactics.UseItem, tactics.Item{Heal: 10}},
			{"小さな爆弾", tactics.UseItem, bomb(8, 1, 4)},
			{"大きな爆弾", tactics.UseItem, bomb(12, 2, 3)},
			{"投げ火", tactics.UseItem, bomb(10, 0, 5)},
			{"剛力薬", tactics.UseItem, tactics.Item{Effect: "power_tonic", Amount: 4, Range: 3}},
			{"粘着瓶", tactics.UseItem, tactics.Item{Effect: "snare", Range: 4}},
			{name: "操作", action: tactics.Operate},
			{name: "待機", action: tactics.Wait},
		} {
			t.Run("TC-DES-NG-30-11 "+skill.Name+" "+tc.name, func(t *testing.T) {
				s := teamworkBoard()
				at := pos(2, 1)
				cmd := tactics.Command{To: at, Action: tc.action, Target: 1}
				switch tc.action {
				case tactics.UseItem:
					s.Units[0].Items = []tactics.ItemStack{{Item: tc.item, Count: 1}}
					if tc.item.Bomb {
						p := pos(3, 2)
						cmd.Blast = &p
					}
					switch tc.item.Effect {
					case "power_tonic":
						cmd.ItemTarget = &at
					case "snare":
						p := s.Units[1].Pos
						cmd.ItemTarget = &p
					}
				case tactics.Heal:
					s.Units[2].Pos = pos(2, 0)
					s.Units[0].Weapon = tactics.Weapon{Type: tactics.Staff, Heal: 5, MaxUses: 3, MinRange: 1, MaxRange: 1}
					s.Units[0].AllowedWeaponTypes = []tactics.WeaponType{tactics.Staff}
					cmd.Target = 2
				case tactics.Operate:
					s = repairSetup(3)
					cmd = operate(0, pos(0, 0), 0)
				}
				s.Units[0].Skill = skill
				s.Units[0].ClassSkills = nil
				b := mustNew(t, s)
				if tc.action == tactics.Heal || tc.item.Heal != 0 {
					b.SetHP(0, 10)
					b.SetHP(2, 10)
				}
				b.SetRoll(func() int { return 10 })
				mustAct(t, b, cmd)
				want := tc.action == tactics.Attack || skill.Effect == tactics.Canto && (tc.action == tactics.Heal || tc.action == tactics.UseItem)
				if _, got := b.PendingCanto(); got != want {
					t.Fatalf("再移動待ち %v、期待値 %v", got, want)
				}
			})
		}
	}
}

func TestNG10InvalidSkill(t *testing.T) {
	for _, sk := range []tactics.Skill{
		{Effect: tactics.LongThrow}, {Effect: tactics.LongThrow, Range: 1, Guard: 1},
		{Effect: tactics.ReachOut, Range: -1}, {Effect: tactics.ReachOut, Range: 2, Hit: 1},
		{Effect: tactics.Teamwork, Power: 2}, {Effect: tactics.Teamwork, Power: -1, Guard: 2},
		{Effect: tactics.Teamwork, Power: 2, Guard: 2, Range: 1},
		{Effect: tactics.HitAndRun, Power: 1}, {Effect: tactics.HitAndRun, Chance: 1},
		{Effect: tactics.HitAndRun + 1}, {Effect: tactics.Pavise, Chance: 30, Guard: 1},
	} {
		t.Run(fmt.Sprintf("TC-DES-NG-31-02 戦闘設定 %+v", sk), func(t *testing.T) {
			for _, asClass := range []bool{false, true} {
				s := teamworkBoard()
				if asClass {
					s.Units[0].ClassSkills = []tactics.Skill{sk}
				} else {
					s.Units[0].Skill = sk
				}
				if _, _, err := tactics.New(s, 1); err == nil {
					t.Fatalf("不正なスキルを受理（兵種スキル %v）", asClass)
				}
			}
		})
	}
}

func TestNG10ReachOutEffects(t *testing.T) {
	for _, it := range []tactics.Item{
		{Effect: "power_tonic", Amount: 4, Range: 3},
		{Effect: "snare", Range: 4},
	} {
		t.Run("TC-DES-NG-30-09 "+it.Effect+" 延長先で重ね掛けできない", func(t *testing.T) {
			s := teamworkBoard()
			s.Units[0].Pos, s.Units[2].Pos = pos(0, 1), pos(1, 0)
			s.Units[2].Stats.Mov = 4
			for _, i := range []int{0, 2} {
				s.Units[i].Skill = tactics.Skill{Name: "届け上手", Effect: tactics.ReachOut, Range: 2}
				s.Units[i].Items = []tactics.ItemStack{{Item: it, Count: 1}}
			}
			at, target := pos(5, 1), 3
			if it.Effect == "snare" {
				at, target = pos(6, 1), 1
			}
			s.Units[target].Pos = at
			s.Units[4].Pos = pos(5, 2)
			s.Units = append(s.Units, ally("未行動の味方", 1, 3, 0))
			if it.Effect == "power_tonic" {
				s.Units[target].Weapon = tactics.Weapon{Type: tactics.Staff, Heal: 3, MaxUses: 2, MinRange: 1, MaxRange: 1}
				s.Units[target].AllowedWeaponTypes = []tactics.WeaponType{tactics.Staff}
				s.Units[target].Stats.Mag = 2
			}
			b := mustNew(t, s)
			noRolls(t, b)
			mustAct(t, b, tactics.Command{To: s.Units[0].Pos, Action: tactics.UseItem, ItemTarget: &at})
			again := tactics.Command{Unit: 2, To: s.Units[2].Pos, Action: tactics.UseItem, ItemTarget: &at}
			before, rng := cantoSnapshot(b), b.RNGState()
			if _, err := b.ItemForecast(again); !errors.Is(err, tactics.ErrEffectActive) {
				t.Fatalf("再使用の予想: %v", err)
			}
			if _, err := b.Act(again); !errors.Is(err, tactics.ErrEffectActive) || !reflect.DeepEqual(cantoSnapshot(b), before) || !slices.Equal(b.RNGState(), rng) {
				t.Fatalf("再使用の検証: %v", err)
			}
			if it.Effect == "snare" {
				if b.Units()[target].EffectiveStats().Mov != 0 || len(b.Reachable(target)) != 1 {
					t.Fatal("粘着中に移動できる")
				}
				return
			}
			// 杖の回復量 3 ＋ 魔力 2 ＋ 剛力薬 4。隣に移動した味方は HP 1。
			b.SetHP(2, 1)
			mustAct(t, b, tactics.Command{Unit: 2, To: pos(4, 1), Action: tactics.Wait})
			heal := tactics.Command{Unit: target, To: at, Action: tactics.Heal, Target: 2}
			f, err := b.HealForecast(heal)
			if err != nil || f.Amount != 9 {
				t.Fatalf("杖の予想: %+v %v", f, err)
			}
			mustAct(t, b, heal)
			if got := b.Units()[2].HP; got != 10 {
				t.Fatalf("回復後 HP %d", got)
			}
		})
	}
}
