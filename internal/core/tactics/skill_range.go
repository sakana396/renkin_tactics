package tactics

// BombThrowRange は使用者の遠投を含めた爆弾の最大距離を返す（DES-NG-30）。
// 呼び出し側で unit の添字と爆弾であることを検証する。
func (b *Battle) BombThrowRange(unit int, item Item) int {
	return b.units[unit].BombThrowRange(item)
}

// BombThrowRange は盤面を使わずに爆弾の最大距離を求める（DES-NG-30・31）。
func (u Unit) BombThrowRange(item Item) int {
	skill, _ := u.skill(LongThrow)
	return item.ThrowRange + skill.Range
}

// EffectItemRange は使用者の届け上手を含めた剛力薬または粘着瓶の距離を返す（DES-NG-30）。
// 呼び出し側で unit の添字と品の種類を検証する。
func (b *Battle) EffectItemRange(unit int, item Item) (min, max int) {
	return b.units[unit].EffectItemRange(item)
}

// EffectItemRange は盤面を使わずに剛力薬または粘着瓶の距離を求める（DES-NG-30・31）。
func (u Unit) EffectItemRange(item Item) (min, max int) {
	if item.Effect == "snare" {
		min = 1
	}
	skill, _ := u.skill(ReachOut)
	return min, item.Range + skill.Range
}
