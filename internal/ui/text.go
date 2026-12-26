package ui

import (
	"fmt"
	"strings"

	"github.com/sakana396/renkin_tactics/internal/core/tactics"
)

// 画面に出す文はすべて日本語にする（IF-02）。

// sideName は陣営の名前を返す。
func sideName(s tactics.Side) string {
	if s == tactics.Player {
		return "自軍"
	}
	return "敵軍"
}

// actionName は行動の一覧に出す名前を返す（DES-UI-02）。
func actionName(a tactics.Action) string {
	switch a {
	case tactics.Attack:
		return "攻撃"
	case tactics.Heal:
		return "回復"
	case tactics.UseItem:
		return "アイテム"
	case tactics.Operate:
		return "操作"
	default:
		return "待機"
	}
}

// cantoEndLabel は再移動を終えるボタンの文（DES-IT06 12.3 節）。
const cantoEndLabel = "終える"

// guideCantoWait は、再移動を待っている間はほかのユニットを操作できないことの案内（DES-IT06 12.3 節）。
// 3 行目なので、右端の気配の案内（DES-UI-24）と重ならない幅にする。
const guideCantoWait = "ほかのユニットの操作と番の終わりはできません（T: 巻き戻しは移動の前へ）"

// itemLabel はアイテムの一覧に出す文を返す（DES-UI-02）。
func itemLabel(s tactics.ItemStack) string {
	return fmt.Sprintf("%s ×%d（%s）", s.Item.Name, s.Count, itemEffect(s.Item))
}

// itemEffect は道具の効果を示す（DES-NG-05）。
func itemEffect(it tactics.Item) string {
	if it.Effect == "power_tonic" {
		return fmt.Sprintf("力・魔力 +%d　距離 0〜%d", it.Amount, it.Range)
	}
	if it.Effect == "snare" {
		return fmt.Sprintf("移動 0　距離 1〜%d", it.Range)
	}
	if it.Bomb {
		return fmt.Sprintf("爆弾 ダメージ %d　範囲 %d　投げる %d", it.BlastDamage, it.BlastRadius, it.ThrowRange)
	}
	return fmt.Sprintf("回復 %d", it.Heal)
}

// itemForDisplay は戦闘中の手持ちの距離を表示用の写しに入れる（DES-NG-31）。
func (c *Controller) itemForDisplay(unit int, it tactics.Item) tactics.Item {
	switch {
	case it.Bomb:
		it.ThrowRange = c.battle.BombThrowRange(unit, it)
	case it.Effect == "power_tonic" || it.Effect == "snare":
		_, it.Range = c.battle.EffectItemRange(unit, it)
	}
	return it
}

// heldItemForDisplay は盤面がないときに手持ちの距離を表示用の写しに入れる（DES-NG-31）。
func heldItemForDisplay(u tactics.Unit, it tactics.Item) tactics.Item {
	switch {
	case it.Bomb:
		it.ThrowRange = u.BombThrowRange(it)
	case it.Effect == "power_tonic" || it.Effect == "snare":
		_, it.Range = u.EffectItemRange(it)
	}
	return it
}

// itemDescription は道具の説明の 1 行を返す（#227）。効果・射程・持続を、itemEffect と同じ言い方で書く。
// 新作（高解像度）の戦闘の案内欄に、一覧で指している道具、または選んだ道具の説明として出す。
func itemDescription(it tactics.Item) string {
	switch {
	case it.Effect == "power_tonic":
		return fmt.Sprintf("味方 1 人の力・魔力 +%d　距離 0〜%d　次の自軍開始まで", it.Amount, it.Range)
	case it.Effect == "snare":
		return fmt.Sprintf("敵 1 体の移動を 0 にする　距離 1〜%d　次の自軍開始まで", it.Range)
	case it.Bomb && it.BlastRadius == 0:
		return fmt.Sprintf("爆心の 1 マスにダメージ %d　投げる %d", it.BlastDamage, it.ThrowRange)
	case it.Bomb:
		return fmt.Sprintf("爆心から距離 %d までの全員にダメージ %d（敵味方の区別なし）　投げる %d", it.BlastRadius, it.BlastDamage, it.ThrowRange)
	}
	return fmt.Sprintf("自分の HP を %d 回復する", it.Heal)
}

// itemHelpLine は案内欄に足す道具の説明の行を返す。出さないときは空（#227）。
// 一覧では指している行、対象や爆心を選ぶ間は選んだ道具の説明。旧作（itemHelp が偽）では出さない。
func (c *Controller) itemHelpLine() string {
	if !c.itemHelp {
		return ""
	}
	switch c.state {
	case ItemMenu, ItemTargeting, BombTargeting:
	default:
		return ""
	}
	units := c.battle.Units()
	if c.unit < 0 || c.unit >= len(units) {
		return ""
	}
	items := units[c.unit].Items
	k := c.item
	if c.state == ItemMenu {
		k = c.hoveredItem()
	}
	if k < 0 || k >= len(items) {
		return ""
	}
	return itemDescription(c.itemForDisplay(c.unit, items[k].Item))
}

// weaponDetail は武器・杖の詳しい欄の 1 行（DES-UI-26、DES-IT06 12.1 節）。
// 名前・物理／魔法・威力・命中・必殺・重さ・射程・特効の対象。杖は回復量・射程・残りの回数。
func weaponDetail(w tactics.Weapon) string {
	if w.Type == tactics.Staff {
		return fmt.Sprintf("%s　回復 %d　射程 %s　残り %d/%d", w.Name, w.Heal, rangeText(w), w.Uses, w.MaxUses)
	}
	kind := "物理"
	if w.DamageType == tactics.Magical {
		kind = "魔法"
	}
	eff := "なし"
	if len(w.EffectiveTags) > 0 {
		var names []string
		for _, tag := range w.EffectiveTags {
			switch tag {
			case "armor":
				names = append(names, "鎧")
			case "mounted":
				names = append(names, "騎馬")
			default:
				names = append(names, tag)
			}
		}
		eff = strings.Join(names, "・")
	}
	return fmt.Sprintf("%s　%s　威力 %d　命中 %d　必殺 %d　重さ %d　射程 %s　特効 %s", w.Name, kind, w.Might, w.Hit, w.Crit, w.Weight, rangeText(w), eff)
}

// staffsEmpty は、杖を持ち、そのすべての回数が残っていないかを返す（DES-UI-18）。
func staffsEmpty(u tactics.Unit) bool {
	has := false
	for _, w := range u.Weapons {
		if w.Type != tactics.Staff {
			continue
		}
		if w.Uses > 0 {
			return false
		}
		has = true
	}
	return has
}

// BandText は番の帯に出す文を返す（DES-UI-03）。PhaseStart でなければ空。
func BandText(e tactics.Event) string {
	if e.Kind != tactics.EventPhaseStart {
		return ""
	}
	return fmt.Sprintf("ターン %d　%sの番", e.Turn, sideName(e.Side))
}

// StrikeText は、1 撃の結果として相手の上に出す文を返す（DES-UI-04）。
// 当たり・外れ・ダメージ・必殺・大盾を出す。Strike でなければ空。
func StrikeText(e tactics.Event) string {
	if e.Kind != tactics.EventStrike {
		return ""
	}
	if !e.Hit {
		return "外れ"
	}
	s := fmt.Sprintf("%d ダメージ", e.Amount)
	if e.Crit {
		s = "必殺！ " + s
	}
	if e.Pavise {
		s = "大盾！ " + s
	}
	return s
}

// EventText は、出来事を案内欄に出す 1 行の文にする（DES-UI-04）。名前は出来事の写しから引く。
func EventText(e tactics.Event) string {
	name := func(i int) string {
		if i >= 0 && i < len(e.Units) {
			return e.Units[i].Name
		}
		return "？"
	}
	switch e.Kind {
	case tactics.EventPhaseStart:
		return BandText(e)
	case tactics.EventReinforce:
		return fmt.Sprintf("%s が増援で現れた", name(e.Unit))
	case tactics.EventHeal:
		where := "砦"
		if e.Item != "" {
			where = e.Item
		}
		return fmt.Sprintf("%s は%sで HP が %d 回復した", name(e.Unit), where, e.Amount)
	case tactics.EventMove:
		return fmt.Sprintf("%s が移動した", name(e.Unit))
	case tactics.EventStrike:
		if !e.Hit {
			return fmt.Sprintf("%s の攻撃 → %s：外れ", name(e.Unit), name(e.Target))
		}
		return fmt.Sprintf("%s の攻撃 → %s：%s", name(e.Unit), name(e.Target), StrikeText(e))
	case tactics.EventBlast:
		// 爆弾を使ったこと（DES-NG-05）。
		return fmt.Sprintf("%s が %s を投げた", name(e.Unit), e.Item)
	case tactics.EventItemUse:
		return fmt.Sprintf("%s が %s を使った", name(e.Unit), e.Item)
	case tactics.EventEffectApply:
		if e.Effect == "power_tonic" {
			return fmt.Sprintf("%s の力・魔力が %d 上がった", name(e.Unit), e.Amount)
		}
		return fmt.Sprintf("%s の移動が止まった", name(e.Unit))
	case tactics.EventEffectExpire:
		if e.Effect == "power_tonic" {
			return fmt.Sprintf("%s の剛力薬の効果が切れた", name(e.Unit))
		}
		return fmt.Sprintf("%s の粘着の効果が切れた", name(e.Unit))
	case tactics.EventBlastHit:
		return fmt.Sprintf("%s は爆発で %d ダメージ", name(e.Unit), e.Amount)
	case tactics.EventFall:
		return fmt.Sprintf("%s は倒れた", name(e.Unit))
	case tactics.EventWait:
		return fmt.Sprintf("%s は待機した", name(e.Unit))
	case tactics.EventExp:
		return fmt.Sprintf("%s は経験を %d 得た", name(e.Unit), e.Amount)
	case tactics.EventLevelUp:
		gains := growthText(e.Gains)
		if gains == "" {
			gains = "上がった能力なし"
		}
		return fmt.Sprintf("%s　レベル %d　%s", name(e.Unit), e.Level, gains)
	case tactics.EventTrigger:
		// 出来事の ID は戦闘の中で比べるだけの識別子なので、画面には出さない（DES-MAP-07）。
		return "出来事が起きた"
	case tactics.EventGroupCharge:
		// 一団の名前は識別子で、表示名を持たない（DES-MAP-07）。
		return "敵の一団が動き出した"
	case tactics.EventWon:
		return "ボスを倒した。勝ち！"
	case tactics.EventLost:
		return "主人公が倒れた。負け……"
	}
	return ""
}

// ResultText は勝ち負けの画面の見出しを返す（DES-UI-02、UC-07）。
func ResultText(r tactics.Result) string {
	switch r {
	case tactics.Won:
		return "勝利"
	case tactics.Lost:
		return "敗北"
	}
	return ""
}

// 案内欄の敵の範囲の操作の文（DES-UI-08）。
const (
	guideEnemyRange = "敵にカーソル: その敵の範囲　Q: 敵の危険範囲"
	guideDanger     = "Q: 敵の危険範囲"
)

// Guide は案内欄に出す行を返す（DES-UI-01、DES-UI-08）。今の番とターン、できる操作、敵の範囲の操作、知らせの順に並べる。
func (c *Controller) Guide() []string {
	b := c.battle
	lines := []string{fmt.Sprintf("ターン %d　%sの番", c.shownTurn, sideName(c.shownSide))}
	switch c.state {
	case Idle:
		lines = append(lines, "左クリック: 自軍を選ぶ・敵の範囲を足す（もう一度で消す）　E: 番を終える", guideEnemyRange)
	case Selected:
		lines = append(lines, "左クリック: 青いマスに移動・敵を攻撃　右クリック・Esc: 取り消す", guideEnemyRange)
	case Moved:
		lines = append(lines, "左クリック: 行動を選ぶ　右クリック・Esc: 移動を取り消す", guideEnemyRange)
	case Targeting:
		if c.target >= 0 {
			weapons := ""
			if len(c.attackChoices(c.target)) >= 2 {
				weapons = "A・D: 武器　"
			}
			lines = append(lines, fmt.Sprintf("%s を攻撃する。%sもう一度クリックで決定　右クリック・Esc: 戻る", b.Units()[c.target].Name, weapons))
		} else {
			lines = append(lines, "左クリック: 攻撃する敵を選ぶ　右クリック・Esc: 戻る")
		}
		lines = append(lines, guideDanger)
	case HealTargeting:
		if c.target >= 0 {
			lines = append(lines, fmt.Sprintf("%s を回復する。もう一度クリックで決定　右クリック・Esc: 戻る", b.Units()[c.target].Name))
		} else {
			lines = append(lines, "左クリック: 回復する味方を選ぶ　右クリック・Esc: 戻る")
		}
		lines = append(lines, guideDanger)
	case ItemTargeting:
		lines = append(lines, c.itemGuide()...)
	case FixtureTargeting:
		lines = append(lines, c.fixtureGuide()...)
		lines = append(lines, guideDanger)
	case BombTargeting:
		lines = append(lines, c.bombGuide()...)
		if c.message == "" || !c.blastPicked {
			lines = append(lines, guideDanger)
		}
	case ItemMenu:
		lines = append(lines, "左クリック: 使うアイテムを選ぶ　右クリック・Esc: 戻る", guideDanger)
	case WeaponMenu, StaffMenu:
		what := "攻撃に使う武器"
		if c.state == StaffMenu {
			what = "回復に使う杖"
		}
		lines = append(lines, fmt.Sprintf("左クリック: %sを選ぶ　右クリック・Esc: 戻る", what))
		// 詳しい欄: カーソルの下の行の武器の値（DES-IT06 12.1 節）。
		if w := c.hoveredWeapon(); w >= 0 {
			lines = append(lines, weaponDetail(b.Units()[c.unit].Weapons[w]))
		}
	case Canto:
		// 攻撃を決める前の取り消しと分け、結果が出たあとの Esc は再移動を終えることだと伝える（DES-IT06 12.3 節）。
		rest := 0
		if pc, ok := b.PendingCanto(); ok {
			rest = pc.Remaining
		}
		// 「終える」のボタンは盤面に出ているので、案内欄の幅（DES-UI-01）に収めるために文からは省く。
		lines = append(lines, fmt.Sprintf("再移動（残りの移動 %d）: 青いマスで移動　今の位置・右クリック・Esc: その場で終える", rest), guideCantoWait)
	case Playing:
		// PhaseStart は 1 行目と同じ文になるので出さない。
		if e, _, ok := c.Event(); ok && e.Kind != tactics.EventPhaseStart {
			lines = append(lines, c.eventText(e))
		}
		lines = append(lines, "Space・Enter（押している間）: 早送り")
		return lines
	case Over:
		lines = append(lines, fmt.Sprintf("%s　左クリック: 次へ", ResultText(b.Result)))
	}
	// 杖を使い切った理由を、回復が一覧にないときも伝える（DES-UI-18）。
	if c.state == Moved && staffsEmpty(b.Units()[c.unit]) && c.message == "" {
		lines = append(lines, tactics.ErrNoUses.Error())
	}
	if c.message != "" {
		lines = append(lines, c.message)
	}
	// 案内欄は 4 行まで。入るときだけ道具の説明を足す（#227）。
	if help := c.itemHelpLine(); help != "" && len(lines) < GuideHeight/lineHeight {
		lines = append(lines, help)
	}
	return lines
}
