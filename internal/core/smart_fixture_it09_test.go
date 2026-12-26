package core_test

import (
	"fmt"
	"math"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 賢い打ち手の、仕掛けと一撃離脱の工夫（#239、DES-NG-23）。
// どちらも smartFeatures の欄が偽なら何もしないので、旧作と新作 1〜3 章の測定の動きは変わらない。

// fixtureStep は、隊 Group が進路 Routes[Group] の Step 番目の点に集まったら、仕掛け ID を動かすという作戦の 1 項目。
// 動かすまで、隊は次の進路の点へ進まない。
type fixtureStep struct {
	ID    string
	Group int
	Step  int
	// Rush が真なら、隊が集まるのも敵を片付けるのも待たず、担当が届いたらすぐ、ほかの行動より先に動かす（時機を比べる測定用）。
	Rush bool
	// Clear が真なら、向かってくる敵が残っている間は、2 回以上かかる装置を直し始めない（時機を比べる測定用。工夫 Guard）。
	Clear bool
	// From は、2 回以上かかる装置を直し始める最初のターン（0 ならいつでも。時機を比べる測定用。工夫 Guard）。
	From int
	// Stand が真なら、動かしたあとも、向かってくる敵が残っている間は次の進路の点へ進まず、その場で迎え撃つ（工夫 Guard）。
	Stand bool
}

// pendingFixture は、隊 g が今の進路の点で動かす、まだ動かしていない仕掛けの添字を返す。なければ -1。
func (p *smartPlayer) pendingFixture(g int) int {
	if !p.f.Fixtures {
		return -1
	}
	for _, s := range p.plan.Fixtures {
		if s.Group != g || s.Step != p.step[g] {
			continue
		}
		if k := p.undoneFixture(s.ID); k >= 0 {
			return k
		}
	}
	return -1
}

func (p *smartPlayer) undoneFixture(id string) int {
	for k, f := range p.b.Fixtures() {
		if f.ID == id && !f.Done {
			return k
		}
	}
	return -1
}

// advanceRoutes は、仕掛けを動かすまで隊を次の進路の点へ進めない。巻き戻しで仕掛けが戻ったら、進路も戻す。
func (p *smartPlayer) advanceRoutes() {
	if !p.f.Fixtures {
		p.autoPlayer.advanceRoutes()
		return
	}
	for _, s := range p.plan.Fixtures {
		if s.Step < p.step[s.Group] && p.undoneFixture(s.ID) >= 0 {
			p.step[s.Group] = s.Step
		}
	}
	for g, route := range p.plan.Routes {
		for p.step[g] < len(route) && p.pendingFixture(g) < 0 && p.gathered(g) && p.standingAt(g) < 0 {
			p.step[g]++
		}
	}
}

// gathered は、隊 g の生きている全員が、今の進路の点から 4 以内にいるか（autoPlayer.advanceRoutes と同じ決まり）。
func (p *smartPlayer) gathered(g int) bool {
	any := false
	for i, u := range p.b.Units() {
		if u.Side != tactics.Player || !u.Alive || p.group(i) != g {
			continue
		}
		any = true
		if dist(u.Pos, p.plan.Routes[g][p.step[g]]) > 4 {
			return false
		}
	}
	return any
}

// canOperate は、自軍 u が仕掛け f を動かせる適性を持つか（DES-NG-26）。
func canOperate(u tactics.Unit, f tactics.Fixture) bool {
	if f.Kind == tactics.BrokenDevice {
		return u.Aptitude.Repair
	}
	return u.Aptitude.Unlock
}

// operator は、隊 g で仕掛け k へ向かう仲間を返す。隣からも動かせる仲間を先にし、いなければ主人公が向かう。いなければ -1。
func (p *smartPlayer) operator(g, k int) int {
	f := p.b.Fixtures()[k]
	best := -1
	for i, u := range p.b.Units() {
		if u.Side != tactics.Player || !u.Alive || p.group(i) != g || !canOperate(u, f) {
			continue
		}
		if best < 0 || u.Aptitude.UnlockAdjacent && !p.b.Units()[best].Aptitude.UnlockAdjacent {
			best = i
		}
	}
	return best
}

// rushOption は、作戦の Rush の仕掛けを、ほかの行動より先に動かす候補を返す。
func (p *smartPlayer) rushOption(rest []int, tried map[int]bool) *smartOption {
	if !p.f.Fixtures {
		return nil
	}
	for _, s := range p.plan.Fixtures {
		k := p.undoneFixture(s.ID)
		if !s.Rush || k < 0 || p.step[s.Group] != s.Step {
			continue
		}
		for _, i := range rest {
			if !tried[i] && p.operator(s.Group, k) == i {
				return p.operateFrom(i, k, p.b.Fixtures()[k], false)
			}
		}
	}
	return nil
}

// goal は自軍 i の今の目標。仕掛けを動かす仲間は仕掛けへ、ほかの仲間は今の進路の点へ向かう。
func (p *smartPlayer) goal(i int) tactics.Pos {
	if k := p.pendingFixture(p.group(i)); k >= 0 && p.operator(p.group(i), k) == i {
		return p.b.Fixtures()[k].Pos
	}
	return p.autoPlayer.goal(i)
}

// onOthersFixture は、at が隊のこれから動かす仕掛けのマスで、自軍 i がその担当でないか（担当の立つ場所をふさがない）。
func (p *smartPlayer) onOthersFixture(i int, at tactics.Pos) bool {
	g := p.group(i)
	k := p.pendingFixture(g)
	return k >= 0 && p.b.Fixtures()[k].Pos == at && p.operator(g, k) != i
}

// operateOption は、攻撃・回復・爆弾の候補がないときに、仕掛けを動かす候補を返す（工夫 Fixtures）。
// 作戦の仕掛けは、隊が進路の点に集まり、この番に攻撃・回復・道具の出番がなかったら（門の前の敵を片付け、傷を治してから）、
// 危険の少ないマスから動かす。敵を倒せない番が 4 回続いたら、出番があっても動かす。宝箱は、この番に安全に届くときだけ、寄り道せずに開ける。
func (p *smartPlayer) operateOption(rest []int, tried map[int]bool) *smartOption {
	if !p.f.Fixtures {
		return nil
	}
	fixtures := p.b.Fixtures()
	for _, i := range rest {
		if tried[i] {
			continue
		}
		g := p.group(i)
		pending := p.pendingFixture(g)
		if pending >= 0 && p.f.Guard && longRepair(fixtures[pending]) {
			if p.operator(g, pending) == i && p.gathered(g) {
				if o := p.startRepair(i, pending, rest); o != nil {
					return o
				}
			}
			continue
		}
		if pending >= 0 && p.operator(g, pending) == i && p.gathered(g) && (!p.busy || p.stalled()) {
			if o := p.operateFrom(i, pending, fixtures[pending], false); o != nil {
				return o
			}
		}
		for k, f := range fixtures {
			if f.Kind == tactics.Chest && !f.Done {
				if o := p.operateFrom(i, k, f, true); o != nil {
					return o
				}
			}
		}
	}
	return nil
}

// operateFrom は、自軍 i が仕掛け k を動かせるマスのうち、許される（safeFor）危険の最も少ないマスからの候補を返す。
// quiet なら、敵に狙われないマスからだけ動かす。
func (p *smartPlayer) operateFrom(i, k int, f tactics.Fixture, quiet bool) *smartOption {
	u := p.b.Units()[i]
	if !canOperate(u, f) {
		return nil
	}
	var best *smartOption
	bestRisk := math.Inf(1)
	for _, t := range sortedTiles(p.b.Reachable(i)) {
		if dist(t, f.Pos) > 1 {
			continue
		}
		cmd := tactics.Command{Unit: i, To: t, Action: tactics.Operate, Target: k}
		can := false
		for _, o := range p.b.OperateTargets(cmd) {
			can = can || o == k
		}
		if !can {
			continue
		}
		ok, death, expected, attackers := p.safeFor(i, t, u.EquippedWeapon(), -1, nil, u.HP)
		if !ok || quiet && attackers > 0 {
			continue
		}
		if r := 1000*death + expected; r < bestRisk {
			best, bestRisk = &smartOption{cmd: cmd, why: fmt.Sprintf("%s %s", f.Kind.Verb(), f.ID)}, r
		}
	}
	return best
}

// standAfter は、自軍 i がマス t から攻撃したあとに敵の番を迎えるマス。一撃離脱（工夫 HitAndRun）なら下がる先、ほかは t。
// 下がる先は、攻撃のあとの残りの移動力で行けるマスのうち、倒れる確率、次に受けるダメージの見込みが最も小さいマス。
func (p *smartPlayer) standAfter(i int, t tactics.Pos, w tactics.Weapon, skip int, pre []blow) tactics.Pos {
	u := p.b.Units()[i]
	if _, ok := hasSkill(u, tactics.HitAndRun); !ok || !p.f.HitAndRun {
		return t
	}
	left := u.Stats.Mov - p.b.Reachable(i)[t]
	return p.safest(i, sortedTiles(p.walk(i, t, left)), w, skip, pre)
}

// walk は、自軍 i が from から費用 budget までで行って止まれるマス（敵は通れず、仲間のマスには止まれない）。
// 敵の通せんぼは数えない見積もりで、実際に下がるときは CantoReachable を使う。
func (p *smartPlayer) walk(i int, from tactics.Pos, budget int) map[tactics.Pos]int {
	enemy, friend := map[tactics.Pos]bool{}, map[tactics.Pos]bool{}
	for j, o := range p.b.Units() {
		if o.Alive && j != i {
			if o.Side == tactics.Enemy {
				enemy[o.Pos] = true
			} else {
				friend[o.Pos] = true
			}
		}
	}
	best := map[tactics.Pos]int{from: 0}
	queue := []tactics.Pos{from}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, d := range []tactics.Pos{{X: 0, Y: -1}, {X: -1, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}} {
			n := tactics.Pos{X: cur.X + d.X, Y: cur.Y + d.Y}
			if n.X < 0 || n.Y < 0 || n.X >= p.b.Width() || n.Y >= p.b.Height() || enemy[n] {
				continue
			}
			c := p.b.TerrainAt(n).Cost
			if c < 1 || best[cur]+c > budget {
				continue
			}
			if old, ok := best[n]; !ok || best[cur]+c < old {
				best[n] = best[cur] + c
				queue = append(queue, n)
			}
		}
	}
	for q := range friend {
		delete(best, q)
	}
	return best
}

// safest は、tiles のうち自軍 i の倒れる確率、次に受けるダメージの見込みが最も小さいマス（同じなら目標に近いマス）。
func (p *smartPlayer) safest(i int, tiles []tactics.Pos, w tactics.Weapon, skip int, pre []blow) tactics.Pos {
	cost := p.pathCost(p.goal(i))
	var at tactics.Pos
	best := math.Inf(1)
	for _, t := range tiles {
		_, death, expected, _ := p.safeFor(i, t, w, skip, pre, p.b.Units()[i].HP)
		c, ok := cost[t]
		if !ok {
			c = 1000
		}
		s := 1000*death + expected + float64(c)/10000
		if p.banned(i, t) {
			s += 10000
		}
		if s < best {
			at, best = t, s
		}
	}
	return at
}

// retreat は、一撃離脱の再移動を待つ自軍 i を、最も危険の少ないマスへ下がらせる（工夫 HitAndRun）。動かしたら真を返す。
func (p *smartPlayer) retreat(turn, i int) bool {
	u := p.b.Units()[i]
	if _, ok := hasSkill(u, tactics.HitAndRun); !ok || !p.f.HitAndRun {
		return false
	}
	p.refresh()
	to := p.safest(i, sortedTiles(p.b.CantoReachable()), u.EquippedWeapon(), -1, nil)
	if to == u.Pos {
		return false
	}
	events, err := p.b.Act(tactics.Command{Unit: i, To: to, Action: tactics.CantoMove})
	if err != nil {
		return false
	}
	p.note(events)
	p.mark(turn, i, to)
	if p.log != nil {
		p.log(fmt.Sprintf("T%d %s 一撃離脱 %v→%v", turn, u.Name, u.Pos, to))
	}
	return true
}
