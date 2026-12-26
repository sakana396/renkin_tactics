package core_test

import (
	"fmt"
	"math"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 粘着瓶と剛力薬を使う打ち手（反復 10。DES-NG-23、E-167、道具の規則は DES-NG-14・30）。
//
// 工夫 Snare・Tonic が真のときだけ動く。どちらも見えている盤面と予想の値だけで得を見積もり、乱数と敵の行動の結果は先読みしない。
// 点数の単位は攻撃の候補（attackOption）と同じ（倒す見込み 1 割で 10 点、倒れる見込み 1% で −4 点）。
//
//   - 粘着瓶の得 = 守る（敵の移動を 0 にすると、行動済みの仲間の危険がどれだけ減るか）
//     ＋ 続く（敵の移動を 0 にすると、まだ動いていない仲間 1 人の行動の点がどれだけ上がるか）
//   - 剛力薬の得 = 続く（力・魔力が増えると、まだ動いていない仲間の攻撃の点がどれだけ上がるか）
//     ＋ 反撃（効果の残る次の敵の番に、狙ってくる敵への反撃の点がどれだけ上がるか）
//
// 得から、道具を減らす分（itemCost）・使う人の危険・使う人が代わりにできた行動の点を引いて、正なら使う。
// ただし小さな得では使わない。粘着瓶は得が snareGain 以上、剛力薬はボスへの攻撃か、撃破の見込みが tonicKills 以上増えるときだけ使う。

// itemCost は、粘着瓶・剛力薬を 1 個減らす分の点。爆弾の候補（bombOption）で引く 20 点と同じ。
var itemCost = 20.0

// snareGain は、粘着瓶を使う得（守る＋続く）の下限。攻撃で敵 1 体を確実に倒す点と同じ。
// 小さな得で使うと、使う人の番と瓶を減らすだけで、爆弾で倒す時機を逃す（4 章。measure-items.md）。
var snareGain = 100.0

// tonicKills は、剛力薬で増える撃破の見込みの下限。爆弾の「2 体以上かボス」（pickBomb）と同じ。次の攻撃の相手がボスなら問わない。
var tonicKills = 2.0

// itemUse は、粘着瓶・剛力薬を 1 個使った記録と、効果が切れるまでに起きたこと。
type itemUse struct {
	Turn         int
	Effect       string
	User, Target string
	target       int
	TargetPos    tactics.Pos
	Why          string
	// Hits・Kills は、剛力薬の対象が効果のある間に当てた回数と倒した敵の数。
	Hits, Kills int
	// Attacked は粘着瓶の対象が効果のある間に自分から攻撃した（足止めが効かなかった）か、Fell は効果のある間に倒れたか。
	Attacked, Fell bool
	done           bool
}

func (u itemUse) String() string {
	name := "粘着瓶"
	result := "足止め"
	switch {
	case u.Effect == "power_tonic":
		name, result = "剛力薬", fmt.Sprintf("命中 %d・撃破 %d", u.Hits, u.Kills)
	case u.Fell:
		result = "効果中に撃破"
	case u.Attacked:
		result = "その場から攻撃された"
	}
	return fmt.Sprintf("T%d %s→%s%v %s（%s）: %s", u.Turn, u.User, u.Target, u.TargetPos, name, u.Why, result)
}

// itemUseOf は、行動 o が粘着瓶・剛力薬の使用なら、その記録を作る（行動の前に呼ぶ）。
func (p *smartPlayer) itemUseOf(o *smartOption) *itemUse {
	if o.cmd.Action != tactics.UseItem || o.cmd.ItemTarget == nil {
		return nil
	}
	f, err := p.b.ItemForecast(o.cmd)
	if err != nil {
		return nil
	}
	return &itemUse{Turn: p.b.Turn, Effect: f.Effect, User: p.b.Units()[o.cmd.Unit].Name, Target: f.Name, target: f.Unit, TargetPos: *o.cmd.ItemTarget, Why: o.why}
}

// note は、autoPlayer.note に加えて、効果のある間に起きたことを使用の記録へ書く。
func (p *smartPlayer) note(events []tactics.Event) {
	p.autoPlayer.note(events)
	if len(p.itemUses) == 0 {
		return
	}
	phase := p.itemPhase
	last := map[int]int{}
	for k, e := range events {
		if e.Kind == tactics.EventPhaseStart {
			phase = e.Side
		}
		for n := range p.itemUses {
			u := &p.itemUses[n]
			if u.done {
				continue
			}
			switch e.Kind {
			case tactics.EventStrike:
				if e.Unit == u.target && e.Hit {
					u.Hits++
				}
				if e.Unit == u.target && phase == tactics.Enemy {
					// 敵の番に、敵の対象が撃った。敵の番の撃ち合いは敵からだけ始まるので、対象が自分から攻撃したことになる。
					u.Attacked = true
				}
			case tactics.EventFall:
				if by, ok := last[e.Unit]; ok && by == u.target && e.Unit != u.target {
					u.Kills++
				}
				if e.Unit == u.target {
					u.Fell, u.done = true, true
				}
			case tactics.EventEffectExpire:
				if e.Unit == u.target && e.Effect == u.Effect {
					u.done = true
				}
			}
		}
		if e.Kind == tactics.EventStrike {
			last[e.Target] = events[k].Unit
		}
	}
	p.itemPhase = phase
}

// usable は、道具の束が工夫で許された粘着瓶・剛力薬か。
func (p *smartPlayer) usable(s tactics.ItemStack) bool {
	return s.Count > 0 && (p.f.Snare && s.Item.Effect == "snare" || p.f.Tonic && s.Item.Effect == "power_tonic")
}

// holds は、自軍 i が使える粘着瓶・剛力薬を持っているか。
func (p *smartPlayer) holds(i int) bool {
	for _, s := range p.units()[i].Items {
		if p.usable(s) {
			return true
		}
	}
	return false
}

// nextMover は、攻撃も回復もしない仲間のうち次に動く仲間。道具を持つ仲間は、ほかの仲間の立つマスが決まってから
// 足止めや反撃の得を見積もれるように、後に回す。工夫 Snare・Tonic が偽なら order の先頭のまま。
// 敵の攻撃がどの仲間にも届いていない番は、道具の出番がないので後に回さない。
func (p *smartPlayer) nextMover(order []int) int {
	if !p.f.Snare && !p.f.Tonic || !p.contact() {
		return order[0]
	}
	for _, i := range order {
		if !p.holds(i) {
			return i
		}
	}
	return order[0]
}

// contact は、今いるマスに敵の攻撃が届く仲間がいるか。
func (p *smartPlayer) contact() bool {
	for _, u := range p.units() {
		if !u.Alive || u.Side != tactics.Player {
			continue
		}
		for _, byWeapon := range p.zone {
			for _, z := range byWeapon {
				if z[u.Pos] {
					return true
				}
			}
		}
	}
	return false
}

// forecast は攻撃の予想。boost があれば、剛力薬を使ったと仮定して直す（DES-NG-14。ダメージと、重い武器の攻撃の速さ）。
func (p *smartPlayer) forecast(cmd tactics.Command) (tactics.Forecast, error) {
	f, err := p.b.Forecast(cmd)
	add := p.boost[cmd.Unit]
	if err != nil || add == 0 {
		return f, err
	}
	units := p.units()
	u, o := units[cmd.Unit], units[cmd.Target]
	w := u.EquippedWeapon()
	if cmd.Weapon != nil {
		w = u.Weapons[*cmd.Weapon]
	}
	if f.Attacker.Damage > 0 {
		f.Attacker.Damage += add
	} else {
		// 予想は 0 で止まっているので、式から求め直す（連携の分は数えず、少なめに見積もる）。
		raw := rawDamage(u, w, o, o.EquippedWeapon()) - p.b.TerrainAt(o.Pos).Def
		f.Attacker.Damage = max(0, raw+add)
	}
	before := speedWith(u, w)
	u.PowerTonic += add
	after := speedWith(u, w)
	if after == before {
		return f, nil
	}
	enemy := speedWith(o, o.EquippedWeapon())
	if before-enemy < 4 && after-enemy >= 4 {
		f.Attacker.Count += max(1, w.Strikes)
	}
	if enemy-before >= 4 && enemy-after < 4 && f.Defender.Count > 1 {
		f.Defender.Count--
	}
	return f, nil
}

// rawDamage は、u が武器 w で、dw を装備した d を撃つときの、地形と連携を除いたダメージ（負にもなる。DES-BTL-05）。
func rawDamage(u tactics.Unit, w tactics.Weapon, d tactics.Unit, dw tactics.Weapon) int {
	might := w.Might
	if effectiveOn(w, d.Tags) {
		might *= 3
	}
	power, def := u.Stats.Str+u.PowerTonic, d.Stats.Def
	if w.DamageType == tactics.Magical {
		power, def = u.Stats.Mag+u.PowerTonic, d.Stats.Res
	}
	return power + might + tri(w.Type, dw.Type) - def
}

// withSnare は、敵 e の移動が 0 になったと仮定して fn を呼ぶ（盤面は変えない）。
func (p *smartPlayer) withSnare(e int, fn func()) {
	old := p.zone[e]
	o := p.units()[e]
	p.zone[e] = p.zoneFrom(o, map[tactics.Pos]int{o.Pos: 0})
	fn()
	p.zone[e] = old
}

// peril は、危険の点（倒れる見込み・受けるダメージの見込み・狙う敵の数。攻撃の候補で引く点と同じ）。
func peril(u tactics.Unit, death, expected float64, attackers int) float64 {
	return 400*death + 30*expected/float64(u.Stats.HP) + 2*float64(attackers)
}

// actedPeril は、行動済みの仲間が今のマスで受ける危険の点の合計。
func (p *smartPlayer) actedPeril() float64 {
	total := 0.0
	for j, u := range p.units() {
		if !u.Alive || u.Side != tactics.Player || !u.Acted {
			continue
		}
		blows, attackers := p.incoming(j, u.Pos, u.EquippedWeapon(), -1)
		death, expected := risk(u.HP, blows)
		total += peril(u, death, expected, attackers)
	}
	return total
}

// counterGain は、自軍 j が武器 w で at に立つとき、力・魔力が add 増えると、次の敵の番の反撃の点（攻撃の候補と同じ数え方）がどれだけ上がるか。
// 敵が反撃の届かない距離から攻撃できる武器なら、反撃できないとみなす。敵の立つマスの地形は数えない。skip の敵は数えない。
func (p *smartPlayer) counterGain(j int, at tactics.Pos, w tactics.Weapon, skip, add int) (gain, kills float64) {
	if w.Type == tactics.Staff {
		return 0, 0
	}
	units := p.units()
	u := units[j]
	strong := u
	strong.PowerTonic += add
	for _, f := range p.foesOn(j, at, w, skip) {
		o := units[f.unit]
		ew := o.Weapons[f.weapon]
		if ew.MinRange < w.MinRange || ew.MaxRange > w.MaxRange {
			continue
		}
		value := func(u tactics.Unit) (float64, float64) {
			hit := min(100, max(0, u.Stats.Skl*2+w.Hit+15*tri(w.Type, ew.Type)-2*speedWith(o, ew)))
			n := 1
			if speedWith(u, w)-speedWith(o, ew) >= 4 {
				n = 2
			}
			blows := make([]blow, n)
			for k := range blows {
				blows[k] = blow{dmg: max(0, rawDamage(u, w, o, ew)), hit: hit2[hit], multiplier: 3}
			}
			kill, dealt := risk(o.HP, blows)
			v := 100*kill + 40*dealt/float64(o.Stats.HP)
			if o.Boss {
				v += 1000 * kill
			}
			return v, kill
		}
		v1, k1 := value(strong)
		v0, k0 := value(u)
		gain += v1 - v0
		kills += k1 - k0
	}
	return gain, kills
}

// itemOption は、粘着瓶・剛力薬の候補のうち、得がいちばん大きいものを返す（工夫 Snare・Tonic）。得にならなければ nil。
// own は、まだ動いていない仲間ごとの、攻撃・回復・爆弾のいちばんよい点。chosen は今選ばれている候補。
//
// 使う時機: 「続く」の得がある候補は、その仲間の番が来たとき（その仲間が選ばれたか、道具のあとの点が chosen を上回るとき）に使う。
// 「守る」「反撃」だけの候補は、道具を持たない仲間がみな行動したあとか、使う人が別の行動をする直前に使う。
// 攻撃か爆弾でボスを倒せる見込みが高ければ使わない。
func (p *smartPlayer) itemOption(rest []int, tried map[int]bool, own, ownKill map[int]float64, chosen *smartOption) *smartOption {
	if !p.f.Snare && !p.f.Tonic {
		return nil
	}
	if chosen != nil && (chosen.bossKill >= 0.9 || chosen.decisive && chosen.score >= 1000) {
		return nil
	}
	p.frozen = p.b.Units()
	defer func() { p.frozen = nil }()
	othersDone := true
	for _, i := range rest {
		othersDone = othersDone && p.holds(i)
	}
	var best *smartOption
	for _, i := range rest {
		if tried[i] || !p.holds(i) || p.potion(i) != nil {
			continue
		}
		for k, s := range p.units()[i].Items {
			if !p.usable(s) {
				continue
			}
			for _, o := range p.itemCandidates(i, k, s.Item, rest, own, ownKill) {
				ready := chosen == nil && othersDone || chosen != nil && chosen.cmd.Unit == i
				if o.follower >= 0 {
					ready = ready || chosen == nil || chosen.cmd.Unit == o.follower || o.followScore > chosen.score
				}
				if ready && o.score > 0 && (best == nil || o.score > best.score) {
					best = o
				}
			}
		}
	}
	return best
}

// itemCandidates は、自軍 i が持ち物 k の道具を使う候補を、対象ごとに 1 つずつ（使う人の危険がいちばん小さいマスから）返す。
func (p *smartPlayer) itemCandidates(i, k int, item tactics.Item, rest []int, own, ownKill map[int]float64) []*smartOption {
	units := p.units()
	u := units[i]
	tiles := map[int][]tactics.Pos{}
	for _, to := range sortedTiles(p.b.Reachable(i)) {
		if p.onOthersFixture(i, to) {
			continue
		}
		for _, e := range p.b.ItemTargets(tactics.Command{Unit: i, To: to, Action: tactics.UseItem, Item: k}) {
			tiles[e] = append(tiles[e], to)
		}
	}
	var out []*smartOption
	for e, target := range units {
		if len(tiles[e]) == 0 {
			continue
		}
		o := &smartOption{follower: -1}
		var follow *smartOption
		// evaluate は、道具が効いたと仮定した盤面で得と使うマスを決める。
		evaluate := func(protect float64) {
			o.protect = protect
			if item.Effect == "snare" {
				for _, j := range rest {
					if j != i {
						if a := p.attackOption(j); a != nil && a.score-own[j] > o.follow {
							o.follow, o.follower, o.followScore, follow = a.score-own[j], j, a.score, a
						}
					}
				}
			} else if !target.Acted && e != i {
				if a := p.attackOption(e); a != nil && a.score > own[e] {
					skip := -1
					if a.killP >= 0.7 {
						skip = a.cmd.Target
					}
					w := target.EquippedWeapon()
					if a.cmd.Weapon != nil {
						w = target.Weapons[*a.cmd.Weapon]
					}
					o.follow, o.follower, o.followScore, follow = a.score-own[e], e, a.score, a
					o.counter, o.extraKills = p.counterGain(e, a.cmd.To, w, skip, item.Amount)
					o.extraKills += a.killP - ownKill[e]
					o.boss = units[a.cmd.Target].Boss
				}
			} else if e != i {
				o.counter, o.extraKills = p.counterGain(e, target.Pos, target.EquippedWeapon(), -1, item.Amount)
			}
			found, best := false, math.Inf(-1)
			var at tactics.Pos
			self := 0.0
			var stay *tactics.Pos
			if e == i {
				stay = new(tactics.Pos)
				*stay = p.bestTile(i, sortedTiles(p.b.Reachable(i)), u.HP)
			}
			for _, to := range tiles[e] {
				if follow != nil && follow.cmd.To == to || stay != nil && *stay != to {
					continue
				}
				ok, death, expected, attackers := p.safeFor(i, to, u.EquippedWeapon(), -1, nil, u.HP)
				if !ok {
					continue
				}
				gain := 0.0
				if item.Effect == "power_tonic" && e == i {
					gain, o.extraKills = p.counterGain(i, to, u.EquippedWeapon(), -1, item.Amount)
				}
				if v := gain - peril(u, death, expected, attackers); v > best {
					found, best, at, self = true, v, to, gain
				}
			}
			if !found {
				o.score = math.Inf(-1)
				return
			}
			pos := target.Pos
			if e == i {
				pos = at
				o.counter = self
				best -= self
			}
			o.cmd = tactics.Command{Unit: i, To: at, Action: tactics.UseItem, Item: k, ItemTarget: &pos}
			o.score = o.protect + o.follow + o.counter + best - own[i] - itemCost
		}
		if item.Effect == "snare" {
			before := p.actedPeril()
			p.withSnare(e, func() { evaluate(max(0, before-p.actedPeril())) })
		} else {
			// 仮定の中でもほかの仲間の予想は変えない。
			p.boost = map[int]int{e: item.Amount}
			evaluate(0)
			p.boost = nil
		}
		if math.IsInf(o.score, -1) {
			continue
		}
		if item.Effect == "snare" && o.protect+o.follow < snareGain || item.Effect == "power_tonic" && !o.boss && o.extraKills < tonicKills {
			continue // 小さな得では使わない。
		}
		o.why = fmt.Sprintf("得%.0f 守る%.0f 続く%.0f 反撃%.0f", o.score, o.protect, o.follow, o.counter)
		if follow != nil {
			o.why += fmt.Sprintf(" 次は%s→%s", units[o.follower].Name, units[follow.cmd.Target].Name)
		}
		out = append(out, o)
	}
	return out
}
