package ui

import (
	"image"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/defs"
)

// deployButtonTop は配置のボタンの上端（DES-UI-20、DES-UI-28）。ページの印（y = 336〜）の上に置く。
const deployButtonTop = infoTabTop - 40

// deployZOCNoteX は、配置の案内欄で移動費の説明を置く x（「Q: 敵の危険範囲 OFF」の右。DES-UI-29）。
const deployZOCNoteX = 240

// DeployView は戦闘を作らずに表示する地形・初期敵・出撃枠と仮配置（DES-UI-20、DES-UI-23）。
// Blue・Red はカーソルの敵の移動できるマス（青白の実線）と攻撃できるマス（青白の破線）、
// Danger は Q の全敵の危険範囲（赤紫の塗り）（DES-UI-29）。
// NameMark は、カーソルの敵を情報欄に出しているときの名前の横の印（なければ空）。
type DeployView struct {
	Board             tactics.BoardView
	Terrain           [][]tactics.Terrain
	Units             []tactics.Unit
	Slots             []tactics.Pos
	Selected          int
	Blue, Red, Danger map[tactics.Pos]bool
	NameMark          image.Rectangle
}

// enterDeploy は出撃者の写しと連番の枠から配置を始める（DES-UI-13、DES-UI-20）。
func (s *SceneController) enterDeploy() {
	s.resetDeploy()
	s.deployMembers = s.SelectedMembers()
	s.deploySlots = make([]int, len(s.deployMembers))
	for i := range s.deploySlots {
		s.deploySlots[i] = i
	}
	s.deploySelected = -1
	s.message = ""
	s.scene = Deploy
	b, err := s.campaign.DeploymentView(s.deployMembers, s.deploySlots)
	if err == nil {
		s.deployCamera = Camera{Width: b.Width(), Height: b.Height()}
		s.deployCamera.focusHero(b.Units())
	}
}

// leaveDeploy は手持ちと出撃の印を残し、仮配置だけを捨てる（DES-UI-20）。
func (s *SceneController) leaveDeploy() {
	s.resetDeploy()
	s.message = ""
	s.scene = Prepare
}

// deployMap は現在の章の定義を返す（DES-UI-20）。
func (s *SceneController) deployMap() defs.MapDef {
	ch := s.cfg.Catalog.Chapters()[s.campaign.Chapter]
	m, _ := s.cfg.Catalog.Map(ch.Map)
	return m
}

// clickDeploy は members の順を保って枠だけを交換・移動する（DES-UI-20）。
func (s *SceneController) clickDeploy(p tactics.Pos) {
	slot := -1
	for i, v := range s.deployMap().Slots {
		if p == (tactics.Pos{X: v.X, Y: v.Y}) {
			slot = i
			break
		}
	}
	if slot < 0 {
		s.message = "出撃のマスを選んでください"
		return
	}
	s.message = ""
	occupant := -1
	for i, v := range s.deploySlots {
		if v == slot {
			occupant = i
			break
		}
	}
	if s.deploySelected < 0 {
		s.deploySelected = occupant
		return
	}
	selected := s.deploySelected
	if occupant != selected {
		s.deployDangerCache = nil
		if occupant >= 0 {
			s.deploySlots[occupant] = s.deploySlots[selected]
		}
		s.deploySlots[selected] = slot
	}
	s.deploySelected = -1
}

// chooseDeploy は配置の確定か準備への戻りを受け付ける（DES-UI-20）。
func (s *SceneController) chooseDeploy(i int) {
	switch i {
	case 0:
		s.startDeployedBattle()
	case 1:
		s.leaveDeploy()
	}
}

// resetDeploy は仮配置と範囲の設定を捨てる（DES-UI-23）。
func (s *SceneController) resetDeploy() {
	s.deployCamera = Camera{}
	s.deployMembers = nil
	s.deploySlots = nil
	s.deploySelected = -1
	s.deployCursor = tactics.Pos{X: -1, Y: -1}
	s.deployLastCell, s.deployLastOK, s.deployOnInfo = tactics.Pos{}, false, false
	s.deployDanger = false
	s.deployDangerCache = nil
	s.deployNav = deployNav{}
}

// SetDeployCursor は配置中のホバー位置だけを変え、味方の選択は保つ（DES-UI-23）。
func (s *SceneController) SetDeployCursor(x, y int) {
	if s.scene != Deploy {
		return
	}
	p, ok := s.deployCamera.CellAt(s.metrics, x, y)
	if !ok {
		p = tactics.Pos{X: -1, Y: -1}
	} else {
		s.deployLastCell, s.deployLastOK = p, true
	}
	s.deployCursor = p
	s.deployOnInfo = image.Pt(x, y).In(image.Rect(s.metrics.Map, 0, s.metrics.ScreenW, InfoHeight))
}

// deployInfoUnit は、配置の情報欄に出すユニットの添字を units から返す（DES-UI-27、DES-IT06 12.4 節）。なければ -1。
// 優先の順は「カーソルの下の生きているユニット（初めの敵も含む）→ 選んでいる味方」。カーソルが情報欄の上にあって
// 味方を選んでいなければ、ページの印をクリックできるよう、直前に盤面で見ていたマスのユニットを出し続ける。表示だけを変える。
func (s *SceneController) deployInfoUnit(units []tactics.Unit, selected int) int {
	at := func(p tactics.Pos) int {
		for i, u := range units {
			if u.Alive && u.Pos == p {
				return i
			}
		}
		return -1
	}
	if i := at(s.deployCursor); i >= 0 {
		return i
	}
	if selected >= 0 {
		return selected
	}
	if s.deployOnInfo && s.deployLastOK {
		return at(s.deployLastCell)
	}
	return -1
}

// deployTerrain は配置の右欄の最下行に出す地形を返す（DES-UI-31）。カーソルのマス、盤面の外なら情報欄に出すユニットのマス。
func deployTerrain(d *DeployView, cursor tactics.Pos, unit int) *tactics.Terrain {
	p := cursor
	if p.Y < 0 || p.Y >= len(d.Terrain) || p.X < 0 || p.X >= len(d.Terrain[p.Y]) {
		if unit < 0 {
			return nil
		}
		p = d.Units[unit].Pos
	}
	if p.Y < 0 || p.Y >= len(d.Terrain) || p.X < 0 || p.X >= len(d.Terrain[p.Y]) {
		return nil
	}
	t := d.Terrain[p.Y][p.X]
	return &t
}

// ToggleDeployDanger は配置だけの Q の押し始めを受ける（DES-UI-23）。
func (s *SceneController) ToggleDeployDanger() {
	if s.scene == Deploy {
		s.deployDanger = !s.deployDanger
	}
}

// deployView は共通の配置用盤面から表示し、取得失敗では古い盤面・範囲を残さない（DES-DEP-02、DES-UI-23）。
func (s *SceneController) deployView() SceneView {
	d := &DeployView{Selected: -1}
	for _, slot := range s.deployMap().Slots {
		d.Slots = append(d.Slots, tactics.Pos{X: slot.X, Y: slot.Y})
	}
	board, err := s.campaign.DeploymentView(s.deployMembers, s.deploySlots)
	if err != nil {
		s.message = err.Error()
		s.deployDangerCache = nil
	} else {
		d.Board = board
		d.Selected = s.deploySelected
		d.Units = board.Units()
		for y := 0; y < board.Height(); y++ {
			row := make([]tactics.Terrain, board.Width())
			for x := range row {
				row[x] = board.TerrainAt(tactics.Pos{X: x, Y: y})
			}
			d.Terrain = append(d.Terrain, row)
		}
		if s.deployDanger && s.deployDangerCache == nil {
			s.deployDangerCache = deployDangerRange(board, d.Units)
		}
		if s.deployDanger {
			d.Danger = s.deployDangerCache
		}
		for i, u := range d.Units {
			if !u.Alive || u.Side != tactics.Enemy || u.Pos != s.deployCursor {
				continue
			}
			d.Blue, d.Red = map[tactics.Pos]bool{}, map[tactics.Pos]bool{}
			reach := board.Reachable(i)
			for p := range reach {
				d.Blue[p] = true
			}
			for p := range reach {
				for _, q := range board.AttackRange(i, p) {
					if !d.Blue[q] {
						d.Red[q] = true
					}
				}
			}
		}

	}
	// ボタンは情報欄（y < 360）の中、ページの印の上に横に並べ、右下のミニマップと重ねない（DES-UI-28）。
	v := SceneView{Deploy: d, Buttons: []SceneButton{
		{"戦闘開始", image.Rect(s.metrics.Map+16, deployButtonTop, s.metrics.Map+156, deployButtonTop+32), true},
		{"準備に戻る", image.Rect(s.metrics.Map+164, deployButtonTop, s.metrics.Map+304, deployButtonTop+32), true},
		{"詳細 I", s.metrics.deployDetailButtonRect, s.deployInfoUnit(d.Units, d.Selected) >= 0},
	}, Texts: []SceneText{
		{Text: "左クリック: 味方を選ぶ・交換・空き出撃マスへ移す", X: 16, Y: s.metrics.Map + 4, Style: StyleLabel},
		{Text: "右クリック・Esc: 選択を解除／未選択なら準備に戻る", X: 16, Y: s.metrics.Map + 22, Style: StyleLabel},
	}}
	mm := s.deployMinimap(d)
	v.Minimap = &mm
	if i := s.deployInfoUnit(d.Units, d.Selected); i >= 0 {
		// 配置でも上段をカーソルの下、下段を選択中にする（DES-UI-31）。まだ出ていない増援は配置の盤面にいない。
		info := twoTierInfo(s.metrics, d.Units, i, d.Selected, deployTerrain(d, s.deployCursor, i))
		info.addFixtureLine(s.metrics, fixtureLine(d.Board.Fixtures(), s.deployCursor))
		v.Info = &info
		if u := d.Units[i]; u.Side == tactics.Enemy && u.Pos == s.deployCursor && d.Blue != nil {
			// カーソルの敵の範囲を出しているとき、その敵の名前の横に同じ青白の印を置く（DES-UI-29）。
			d.NameMark, _ = nameMarkRect(info, unitName(u))
		}
	} else {
		v.Texts = append(v.Texts, SceneText{Text: "配置する味方を選んでください", X: s.metrics.Map + 16, Y: 24, Style: StyleLabel})
	}
	state := "OFF"
	if s.deployDanger {
		state = "ON"
	}
	v.Texts = append(v.Texts, SceneText{Text: cameraGuide, X: s.metrics.Map + 16, Y: s.metrics.Map + 8, Style: StyleLabel})
	v.Texts = append(v.Texts, SceneText{Text: "Q: 敵の危険範囲 " + state, X: 16, Y: s.metrics.Map + 40, Style: StyleLabel})
	// 配置の情報欄には地形の行がないので、カーソルの下の移動費の説明は案内欄の Q の右に出す（DES-UI-29、DES-IT07 3.8 節）。
	// 注意文は同じ行に重なるので、出ている間は説明を出さない。
	if err == nil && s.message == "" {
		if note := zocNoteAt(board, s.deployCursor); note != "" {
			v.Texts = append(v.Texts, SceneText{Text: note, X: deployZOCNoteX, Y: s.metrics.Map + 40, Style: StyleLabel})
		}
	}
	return v
}

// deployDangerRange は配置盤面の全敵の攻撃可能なマスを合わせる（DES-UI-29、DES-IT07 3.2 節）。
func deployDangerRange(board tactics.BoardView, units []tactics.Unit) map[tactics.Pos]bool {
	out := map[tactics.Pos]bool{}
	for i, u := range units {
		if !u.Alive || u.Side != tactics.Enemy {
			continue
		}
		for p := range board.Reachable(i) {
			for _, q := range board.AttackRange(i, p) {
				out[q] = true
			}
		}
	}
	return out
}
