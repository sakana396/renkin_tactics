package core_test

import (
	"fmt"
	"math"
	"sort"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 賢い打ち手の、何ターンもかかる装置を直す工夫 Guard（#255、DES-NG-23）。
// 欄が偽なら何もしない。守る場所と直し始める時機の規則は、直すのに 2 回以上かかる装置が作戦になければ何もしない。
// 爆弾で倒す敵を投げる人の危険に数えない規則（bombOption の gone）だけは、装置がなくても効く。1〜4 章の測定は Guard を使わないので変わらない。

// longRepair は、仕掛け f が、直すのに 2 回以上かかる、まだ動いていない装置か。
func longRepair(f tactics.Fixture) bool {
	return f.Kind == tactics.BrokenDevice && f.Need() > 1 && !f.Done
}

// guarded は、いま守る主人公の添字と、立っている（これから立つ）装置のマスを返す。守る番でなければ -1。
// 修理中の主人公がいればそのマス、隊が装置の点に集まっていれば装置のマスを守る。
func (p *smartPlayer) guarded() (int, tactics.Pos) {
	if !p.f.Guard {
		return -1, tactics.Pos{}
	}
	for i, u := range p.b.Units() {
		if u.Alive && u.Side == tactics.Player && u.Repairing {
			return i, u.Pos
		}
	}
	for i, u := range p.b.Units() {
		if !u.Alive || u.Side != tactics.Player || !u.Aptitude.Repair {
			continue
		}
		g := p.group(i)
		if k := p.pendingFixture(g); k >= 0 && longRepair(p.b.Fixtures()[k]) && p.operator(g, k) == i && p.gathered(g) {
			return i, p.b.Fixtures()[k].Pos
		}
		if k := p.standingAt(g); k >= 0 {
			return i, p.b.Fixtures()[k].Pos
		}
	}
	return -1, tactics.Pos{}
}

type guardKey struct {
	unit, skip int
	at         tactics.Pos
}

type guardRisk struct{ death, expected float64 }

// lordRisk は、自軍 i が at に立ち（i が負なら誰も動かず）、敵 skip を倒したとき、装置のマス post の主人公 lord が次の敵軍の番に受ける危険。
// 行動済みの仲間と i を壁とみなす。届く敵はすべて主人公を狙うとみなすが、同じマスには 1 体しか立てない。
// 立つマスの取り合いは、受けるダメージの大きい敵から順にマスを割り当てる（増加路。重み最大の割り当てになる）。
func (p *smartPlayer) lordRisk(lord int, post tactics.Pos, i int, at tactics.Pos, skip int) guardRisk {
	key := guardKey{i, skip, at}
	if r, ok := p.guardCache[key]; ok {
		return r
	}
	units := p.b.Units()
	u := units[lord]
	blocked := map[tactics.Pos]bool{post: true}
	for k, o := range units {
		if o.Alive && o.Side == tactics.Player && o.Acted && k != lord && k != i {
			blocked[o.Pos] = true
		}
	}
	if i >= 0 && i != lord {
		blocked[at] = true
	}
	type threat struct {
		bl    blow
		count int
		gain  float64
		cells []tactics.Pos
	}
	var threats []threat
	for e, o := range units {
		if !o.Alive || o.Side != tactics.Enemy || e == skip {
			continue
		}
		reach := 0
		for _, w := range o.Weapons {
			reach = max(reach, w.MaxRange)
		}
		if dist(o.Pos, post) > o.Stats.Mov+reach {
			continue
		}
		walk := p.stepsFrom(o, blocked)
		best := threat{gain: -1}
		for _, w := range o.Weapons {
			bl, count, ok := p.enemyBlows(e, w, u, post, u.EquippedWeapon())
			if !ok || bl.dmg <= 0 {
				continue
			}
			var cells []tactics.Pos
			for t := range walk {
				if d := dist(t, post); d >= w.MinRange && d <= w.MaxRange {
					cells = append(cells, t)
				}
			}
			if g := float64(bl.dmg*count) * bl.hit; len(cells) > 0 && g > best.gain {
				sort.Slice(cells, func(a, c int) bool {
					return cells[a].Y < cells[c].Y || cells[a].Y == cells[c].Y && cells[a].X < cells[c].X
				})
				best = threat{bl, count, g, cells}
			}
		}
		if best.gain >= 0 {
			threats = append(threats, best)
		}
	}
	sort.SliceStable(threats, func(a, c int) bool { return threats[a].gain > threats[c].gain })
	owner := map[tactics.Pos]int{}
	var assign func(k int, seen map[tactics.Pos]bool) bool
	assign = func(k int, seen map[tactics.Pos]bool) bool {
		for _, c := range threats[k].cells {
			if seen[c] {
				continue
			}
			seen[c] = true
			if o, ok := owner[c]; !ok || assign(o, seen) {
				owner[c] = k
				return true
			}
		}
		return false
	}
	var blows []blow
	for k, th := range threats {
		if assign(k, map[tactics.Pos]bool{}) {
			for range th.count {
				blows = append(blows, th.bl)
			}
		}
	}
	var r guardRisk
	r.death, r.expected = risk(u.HP, blows)
	if p.guardCache == nil {
		p.guardCache = map[guardKey]guardRisk{}
	}
	p.guardCache[key] = r
	return r
}

// stepsFrom は、敵 o が blocked を通らずに移動力で行けるマス。敵どうしは通り抜けられ、仲間の通せんぼは数えない（安全側）。
func (p *smartPlayer) stepsFrom(o tactics.Unit, blocked map[tactics.Pos]bool) map[tactics.Pos]int {
	mov := o.Stats.Mov
	if o.Snared {
		mov = 0
	}
	best := map[tactics.Pos]int{o.Pos: 0}
	queue := []tactics.Pos{o.Pos}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, d := range []tactics.Pos{{X: 0, Y: -1}, {X: -1, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}} {
			n := tactics.Pos{X: cur.X + d.X, Y: cur.Y + d.Y}
			if n.X < 0 || n.Y < 0 || n.X >= p.b.Width() || n.Y >= p.b.Height() || blocked[n] {
				continue
			}
			c := p.b.TerrainAt(n).Cost
			if c < 1 || best[cur]+c > mov {
				continue
			}
			if old, ok := best[n]; !ok || best[cur]+c < old {
				best[n] = best[cur] + c
				queue = append(queue, n)
			}
		}
	}
	return best
}

// guardCost は、自軍 i が at に立つ（敵 skip を倒す）ときに、装置を直す主人公が負う危険の重み。守る番でなければ 0。
func (p *smartPlayer) guardCost(i int, at tactics.Pos, skip int) float64 {
	lord, post := p.guarded()
	if lord < 0 || i == lord {
		return 0
	}
	r := p.lordRisk(lord, post, i, at, skip)
	return p.guardWeight() * (1000*r.death + 3*r.expected)
}

// guardWeight は、その番に主人公が倒れて巻き戻すたびに、守りを重く見る。
func (p *smartPlayer) guardWeight() float64 { return 1 + 2*float64(p.lordFell[p.b.Turn]) }

// startRepair は、2 回以上かかる装置 k を直し始める候補。ほかの仲間が動き終え、守りを置いた盤で、主人公の倒れる確率が上限までのときだけ始める。
// 作戦の時機（mayStart）も守る。
func (p *smartPlayer) startRepair(i, k int, rest []int) *smartOption {
	if len(rest) != 1 {
		return nil
	}
	f := p.b.Fixtures()[k]
	cmd := tactics.Command{Unit: i, To: f.Pos, Action: tactics.Operate, Target: k}
	can := false
	for _, o := range p.b.OperateTargets(cmd) {
		can = can || o == k
	}
	if !can || p.banned(i, f.Pos) || !p.mayStart(f) {
		return nil
	}
	u := p.b.Units()[i]
	r := p.lordRisk(i, f.Pos, -1, f.Pos, -1)
	if r.death > p.riskLimit(u) || r.expected > p.sustain(u, u.HP) {
		return nil
	}
	return &smartOption{cmd: cmd, why: fmt.Sprintf("直し始める 倒れる%.1f%% 受ける%.1f", r.death*100, r.expected)}
}

// chased は、突っ込む敵のうち、at まで道のあるものが残っているか。
func (p *smartPlayer) chased(at tactics.Pos) bool {
	cost := p.pathCost(at)
	for _, u := range p.b.Units() {
		if c, ok := cost[u.Pos]; ok && u.Alive && u.Side == tactics.Enemy && u.AI == tactics.Charge && !u.Boss && c < math.MaxInt/8 {
			return true
		}
	}
	return false
}

// mayStart は、作戦の時機（From・Clear）の上で、装置 f を直し始めてよいか。
func (p *smartPlayer) mayStart(f tactics.Fixture) bool {
	for _, s := range p.plan.Fixtures {
		if s.ID == f.ID && (p.b.Turn < s.From || s.Clear && p.chased(f.Pos)) {
			return false
		}
	}
	return true
}

// standingAt は、隊 g が動かした仕掛けのそばで、向かってくる敵を迎え撃っている間（作戦の Stand）、その仕掛けの添字を返す。なければ -1。
func (p *smartPlayer) standingAt(g int) int {
	for _, s := range p.plan.Fixtures {
		if !s.Stand || s.Group != g || s.Step != p.step[g] || !p.chased(p.plan.Routes[g][s.Step]) {
			continue
		}
		for k, f := range p.b.Fixtures() {
			if f.ID == s.ID && f.Done {
				return k
			}
		}
	}
	return -1
}
