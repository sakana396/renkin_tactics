package core_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/sakana396/renkin_tactics/internal/core"
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

const ng10Map = `
[[maps]]
id = "ng09"
name = "固有スキルの試験"
rows = ["..........", "..........", ".........."]
slots = [{ x = 4, y = 0 }, { x = 4, y = 2 }, { x = 0, y = 1 }, { x = 0, y = 0 }, { x = 1, y = 0 }]

[[maps.enemies]]
class = "rabble"
weapons = ["iron_sword"]
ai = "hold"
bonus = { mov = -5 }
x = 6
y = 1

[[maps.enemies]]
class = "captain"
bonus = { mov = -5 }
weapons = ["iron_lance"]
ai = "hold"
boss = true
x = 9
y = 2
`

func ng10Catalog(t *testing.T) *defs.Catalog {
	return ng09Catalog(t, ng10Map,
		[3]string{"characters.toml", "[[characters]]\nid = \"aoi\"", `
[[characters]]
id = "ngscout"
name = "軽歩兵"
class = "scout"
weapon = "iron_sword"
skill = "hit_and_run"

[[characters]]
id = "ngassistant"
name = "同じ兵種の仲間"
class = "assistant"
weapon = "fire"

[[characters]]
id = "aoi"`},
		[3]string{"game.toml", `party = ["aoi", "dain", "tori", "nemu"]`, `party = ["aoi", "tori", "haru", "ngscout", "ngassistant"]`},
		[3]string{"chapters.toml", `joins = ["haru"]`, `joins = []`},
	)
}

func TestNG10Roster(t *testing.T) {
	t.Run("TC-DES-NG-29-01 / TC-DES-NG-31-01 名簿から配置・出撃へ固有スキルを渡す", func(t *testing.T) {
		c, s := ng09Start(t, ng10Catalog(t), []int{0, 1, 2, 3, 4}, []int{0, 1, 2, 3, 4}, 1)
		board, err := c.DeploymentView([]int{0, 1, 2, 3, 4}, []int{0, 1, 2, 3, 4})
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range []tactics.Skill{
			{Name: "遠投", Effect: tactics.LongThrow, Range: 1},
			{Name: "連携", Effect: tactics.Teamwork, Power: 2, Guard: 2},
			{Name: "届け上手", Effect: tactics.ReachOut, Range: 2},
			{Name: "一撃離脱", Effect: tactics.HitAndRun},
			{},
		} {
			placed, fighting := board.Units()[i], s.Battle.Units()[i]
			if placed.Skill != want || fighting.Skill != want || len(fighting.ClassSkills) != 0 {
				t.Errorf("%s: 配置 %+v、戦闘 %+v、期待値 %+v", placed.Name, placed.Skill, fighting.Skill, want)
			}
		}
	})
	t.Run("TC-DES-NG-29-02 旧作と敵軍のスキル", func(t *testing.T) {
		base := baseCatalog(t)
		for _, cat := range []*defs.Catalog{base, alchemyCatalog(t)} {
			for _, ch := range cat.Chapters() {
				// 控えと途中加入も含め、章開始時の全員を調べる。
				c, err := core.NewCampaignAt(cat, core.Withdraw, ch.ID)
				if err != nil {
					t.Fatal(err)
				}
				for _, m := range c.Roster {
					def, _ := cat.Character(m.Character)
					cl, _ := cat.Class(def.Class)
					for _, id := range append([]string{def.Skill}, cl.Skills...) {
						sk, err := core.ConvertSkill(cat, id)
						if err != nil || cat == base && sk.Effect >= tactics.LongThrow {
							t.Fatalf("%s %q: %+v %v", m.Character, id, sk, err)
						}
					}
				}
				s, _, err := c.StartBattle([]int{0}, 1)
				if err != nil {
					t.Fatal(err)
				}
				for _, u := range s.Battle.Units() {
					if u.Side == tactics.Enemy {
						for _, sk := range append([]tactics.Skill{u.Skill}, u.ClassSkills...) {
							if sk.Effect >= tactics.LongThrow {
								t.Errorf("敵 %s: %+v", u.Name, sk)
							}
						}
					}
				}
			}
		}
	})
}

func TestNG10ReachOutReplay(t *testing.T) {
	for _, tc := range []struct {
		id, effect string
		target     tactics.Pos
	}{
		{"tonic_power", "power_tonic", tactics.Pos{X: 4, Y: 0}},
		{"snare_bottle", "snare", tactics.Pos{X: 6, Y: 1}},
	} {
		t.Run("TC-DES-NG-30-09 "+tc.id+" の期限と巻き戻し・再生", func(t *testing.T) {
			cat := ng10Catalog(t)
			c, err := core.NewCampaign(cat, core.Withdraw)
			if err != nil {
				t.Fatal(err)
			}
			c.Roster[2].Items = []defs.ItemCount{{Item: tc.id, Count: 2}}
			members, slots := []int{0, 1, 2}, []int{0, 1, 2}
			s, start, err := c.StartBattleAt(members, slots, 11)
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			log := core.NewPlayLog(&buf, nil)
			log.Start(c, s, slots, 11, start)
			b := s.Battle
			before := b.Units()
			cmd := tactics.Command{Unit: 2, To: before[2].Pos, Action: tactics.UseItem, ItemTarget: &tc.target}
			f, err := b.ItemForecast(cmd)
			if err != nil {
				t.Fatal(err)
			}
			if ev, err := log.Act(b, cmd); err != nil || len(ev) != 2 || ev[1].Kind != tactics.EventEffectApply {
				t.Fatalf("使用: %+v %v", ev, err)
			}
			u := b.Units()[f.Unit]
			if tc.effect == "power_tonic" && u.PowerTonic != 4 || tc.effect == "snare" && !u.Snared {
				t.Fatalf("使用後: %+v", u)
			}
			var id uint64
			for _, h := range b.History() {
				if h.Unit == cmd.Unit && h.Action == tactics.UseItem {
					id = h.ID
				}
			}
			if id == 0 {
				t.Fatal("使用の履歴がない")
			}
			if err := log.Rewind(b, id); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(b.Units(), before) {
				t.Fatal("手持ちと効果が戻らない")
			}
			if _, err := log.Act(b, cmd); err != nil {
				t.Fatal(err)
			}
			ev, err := log.EndPhase(b)
			if err != nil {
				t.Fatal(err)
			}
			enemy, expire, player := -1, -1, -1
			for i, e := range ev {
				switch {
				case e.Kind == tactics.EventPhaseStart && e.Side == tactics.Enemy:
					enemy = i
				case e.Kind == tactics.EventEffectExpire && e.Effect == tc.effect:
					expire = i
				case e.Kind == tactics.EventPhaseStart && e.Side == tactics.Player:
					player = i
				}
			}
			if enemy < 0 || expire <= enemy || player <= expire || !ev[enemy].Units[f.Unit].Alive || b.Units()[f.Unit].PowerTonic != 0 || b.Units()[f.Unit].Snared {
				t.Fatalf("期限: 敵軍開始 %d、失効 %d、自軍開始 %d", enemy, expire, player)
			}
			rep, err := core.ReplayPlayLog(cat, strings.NewReader(buf.String()))
			if err != nil || rep.FirstDiff != 0 {
				t.Fatalf("再生: %+v %v", rep, err)
			}
		})
	}
}

func TestNG10BombOption(t *testing.T) {
	t.Run("TC-DES-NG-30-02 遠投でだけ距離4の安全な撃破が見つかる", func(t *testing.T) {
		w := tactics.Weapon{Type: tactics.Lance, MinRange: 1, MaxRange: 1}
		m := make([][]tactics.Terrain, 2)
		for y := range m {
			m[y] = make([]tactics.Terrain, 8)
			for x := range m[y] {
				m[y][x] = tactics.Terrain{Name: "石畳", Cost: 1}
			}
		}
		// 敵は (6,0)、爆発の半径は 2。距離 4 の (4,0) が届く唯一の撃破候補。
		at := tactics.Pos{X: 4}
		bomb := tactics.Item{Name: "大きな爆弾", Bomb: true, BlastDamage: 12, BlastRadius: 2, ThrowRange: 3}
		p := tactics.UnitSetup{Name: "投げ手", Side: tactics.Player, Lord: true, Stats: tactics.Stats{HP: 20}, Weapon: w,
			Items: []tactics.ItemStack{{Item: bomb, Count: 1}}}
		e := tactics.UnitSetup{Name: "敵", Side: tactics.Enemy, Level: 1, Stats: tactics.Stats{HP: 12}, Weapon: w, AI: tactics.Hold, Pos: tactics.Pos{X: 6}}
		boss := e
		boss.Name, boss.Boss, boss.Pos, boss.Stats.HP = "ボス", true, tactics.Pos{X: 7, Y: 1}, 40
		for _, extra := range []bool{false, true} {
			if extra {
				p.Skill = tactics.Skill{Name: "遠投", Effect: tactics.LongThrow, Range: 1}
			}
			b, _, err := tactics.New(tactics.Setup{Terrain: m, Units: []tactics.UnitSetup{p, e, boss}}, 1)
			if err != nil {
				t.Fatal(err)
			}
			player := &smartPlayer{autoPlayer: &autoPlayer{b: b, ids: []string{"p", "e", "boss"}, step: map[int]int{}}, f: smartFeatures{Bomb: true, Threat: true}}
			player.refresh()
			o := player.bombOption(0)
			if !extra {
				if o != nil {
					t.Fatalf("遠投なしで候補がある: %+v", o)
				}
				continue
			}
			if o == nil || o.cmd.Blast == nil || *o.cmd.Blast != at {
				t.Fatalf("遠投の候補: %+v", o)
			}
			f, err := b.BlastForecast(o.cmd)
			if err != nil || len(f.Targets) != 1 || f.Targets[0].Unit != 1 || !f.Targets[0].Falls {
				t.Fatalf("爆発予想: %+v %v", f, err)
			}
		}
	})
}
