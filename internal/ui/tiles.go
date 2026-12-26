package ui

import (
	"github.com/sakana396/renkin_tactics/internal/core/tactics"
	"github.com/sakana396/renkin_tactics/internal/ui/assets"
)

// terrainTile は地形に重ねるタイルを返す（DES-UI-05）。平地なら ok が偽（下地だけを描く）。
//
// tactics の地形は記号を持たないので、名前で選ぶ。新作の地形（data/alchemy）は、
// 瓦礫を山、植え込みを森、崩れた壁を壁、水路を溝（Canal）、浄水施設を水の台（Purifier）の絵で描き分ける。
// 名前の分からない地形は、通れなければ壁、回復があれば砦、それ以外は平地として描く。
func terrainTile(t tactics.Terrain) (assets.Tile, bool) {
	switch t.Name {
	case "平地":
		return assets.Tile{}, false
	case "森":
		return assets.Forest, true
	case "山":
		return assets.Mountain, true
	case "砦":
		return assets.Fort, true
	case "壁":
		return assets.Wall, true
	// 新作の地形（data/alchemy）。既存の作品の地形の絵は変えない。
	case "瓦礫":
		return assets.Mountain, true
	case "植え込み":
		return assets.Forest, true
	case "崩れた壁":
		return assets.Wall, true
	case "水路":
		return assets.Canal, true
	case "浄水施設":
		return assets.Purifier, true
	// 仕掛けで開く地形（DES-NG-28）。
	case "閉じた門":
		return assets.GateClosed, true
	case "開いた門":
		return assets.GateOpen, true
	case "閉じた扉":
		return assets.DoorClosed, true
	case "開いた扉":
		return assets.DoorOpen, true
	}
	switch {
	case t.Cost == 0:
		return assets.Wall, true
	case t.HealPercent > 0:
		return assets.Fort, true
	}
	return assets.Tile{}, false
}

// cavalierClassName は騎兵のクラスの表示名。core が cavalier をこの名前に変換する（DES-UI-22）。
// 表示名を変えるときは、この判定とテストも変える。
const cavalierClassName = "騎兵"

// unitTile はユニットのタイルを返す（DES-UI-05、DES-UI-22）。戦闘・情報欄・準備・配置・加入で共通に使う。
// 主人公 → 騎兵（両軍。ClassName で見分ける）→ ボス → 陣営と武器の種類、の順で選ぶ。
// 騎兵のボスも騎乗の絵にし、ボスの印は描く側が Boss で重ねる。
func unitTile(u tactics.Unit) assets.Tile {
	if u.Side == tactics.Player && u.Lord {
		return assets.PlayerLord
	}
	if u.ClassName == cavalierClassName {
		return assets.Cavalier
	}
	if u.ClassName == "錬金術師" {
		return assets.Alchemist
	}
	if u.ClassName == "魔道士" {
		return assets.Mage
	}
	// 絵は武器の列の先頭（初めの装備）の種類で選び、持ち替えでは変えない（DES-ITM-02）。
	var first tactics.WeaponType
	if len(u.Weapons) > 0 {
		first = u.Weapons[0].Type
	}
	if u.Side == tactics.Player {
		switch first {
		case tactics.Lance:
			return assets.PlayerLance
		case tactics.Axe:
			return assets.PlayerAxe
		case tactics.Staff:
			return assets.PlayerStaff
		case tactics.Bow:
			return assets.PlayerBow
		case tactics.Magic:
			// 魔法が初めの装備の自軍は、クラス名によらず魔道士の絵にする（新作のハル）。
			return assets.Mage
		}
		return assets.PlayerSword
	}
	if u.Boss {
		return assets.EnemyBoss
	}
	switch first {
	case tactics.Lance:
		return assets.EnemyLance
	case tactics.Axe:
		return assets.EnemyAxe
	case tactics.Bow:
		return assets.EnemyBow
	}
	return assets.EnemySword
}

// weaponTile は武器の種類の絵を返す（DES-UI-06）。知らない種類なら ok が偽（絵を描かない）。
func weaponTile(t tactics.WeaponType) (assets.Tile, bool) {
	switch t {
	case tactics.Sword:
		return assets.WeaponSword, true
	case tactics.Lance:
		return assets.WeaponLance, true
	case tactics.Axe:
		return assets.WeaponAxe, true
	case tactics.Staff:
		return assets.WeaponStaff, true
	case tactics.Bow:
		return assets.WeaponBow, true
	case tactics.Magic:
		return assets.WeaponMagic, true
	}
	return assets.Tile{}, false
}
