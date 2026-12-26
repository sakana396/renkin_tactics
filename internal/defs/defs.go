// Package defs は定義データの型と、ID で引ける目録を持つ（DES-PKG-02、DES-DAT-01）。
package defs

import "sort"

// 武器の種類（DES-DAT-01、E-17 D-2）。
const (
	WeaponSword = "sword"
	WeaponLance = "lance"
	WeaponAxe   = "axe"
	WeaponBow   = "bow"
	// WeaponStaff は杖。攻撃せず、回復に使う（DES-DAT-01 の反復 2 の変更、v0.3）。
	WeaponStaff = "staff"
	WeaponMagic = "magic"
)

// スキルの効果の種類（DES-DAT-01、DES-SKL-01）。
const (
	EffectInspire = "inspire"
	EffectPavise  = "pavise"
	EffectWrath   = "wrath"
	EffectSnipe   = "snipe"
	// EffectCanto は再移動。兵種のスキルに使い、数値はない（DES-BTL-10、DES-DAT-04）。
	EffectCanto = "canto"
	// EffectZOC は相手軍の移動費を増やす兵種のスキル（DES-DAT-05）。
	EffectZOC = "zoc"
	// 新作の固有スキル（DES-NG-31）。
	EffectLongThrow = "long_throw"
	EffectTeamwork  = "teamwork"
	EffectReachOut  = "reach_out"
	EffectHitAndRun = "hit_and_run"
)

// 敵の動き方（DES-DAT-01、E-13 P-03）。
const (
	AICharge       = "charge"
	AIHold         = "hold"
	ApproachDirect = "direct"
	ApproachGroup  = "group"
)

// 出来事のきっかけと効果（DES-MAP-07）。
const (
	TriggerEnemyMoved    = "enemy_moved"
	TriggerEnemyDefeated = "enemy_defeated"
	TriggerEnemyAttacked = "enemy_attacked"
	TriggerPlayerEntered = "player_entered"
	EventReinforce       = "reinforce"
	EventChargeGroup     = "charge_group"
)

// 兵種の適性（DES-NG-26）。
const (
	AptitudeRepair         = "repair"
	AptitudeUnlock         = "unlock"
	AptitudeUnlockAdjacent = "unlock_adjacent"
)

// 仕掛けの種類（DES-NG-26）。
const (
	FixtureBrokenDevice = "broken_device"
	FixtureSealedDevice = "sealed_device"
	FixtureDoor         = "door"
	FixtureChest        = "chest"
)

// FixtureDef は仕掛け 1 つの定義（DES-NG-27）。
type FixtureDef struct {
	ID, Kind string
	X, Y     int
	Opens    []Slot // 開くマス。扉は読み込みで自分のマス 1 つにする。
	Turns    int    // 壊れた装置は 1〜5、ほかは 0。
	Item     string // 宝箱だけ。
}

// GameDef はゲーム全体の定義（DES-DAT-01。反復 2 で変更）。
// Party は初めの名簿（キャラの ID の並び）、Stock は初めの共有の在庫（空でもよい）。
type GameDef struct {
	Party []string
	Stock []ItemCount
}

// TerrainDef は地形の定義（DES-DAT-01）。Cost が 0 の地形は通れない。
type TerrainDef struct {
	ID          string
	Name        string
	Symbol      string
	Cost        int
	Avoid       int
	Def         int
	HealPercent int
	// OpensTo は閉じた門・扉が開いたあとの地形の ID。ほかは空（DES-NG-27）。
	OpensTo string
}

// Stats は能力の値（DES-DAT-01）。クラスの基本値と、キャラ・敵のボーナスに使う。
type Stats struct {
	HP  int
	Str int
	Skl int
	Spd int
	Def int
	// 幸運・魔力・魔防（DES-UNT-01）。
	Lck int
	Mag int
	Res int
	Mov int
}

// ClassDef はクラスの定義（DES-DAT-01）。
type ClassDef struct {
	ID   string
	Name string
	// WeaponTypes は兵種が持てる武器の種類を定義の順に並べる。古い書式の weapon_type は読み込みで 1 要素にする（DES-IT06 5.2 節、DES-CMP-11）。
	WeaponTypes []string
	// StaffHealCap は杖の回復量の上限（キー staff_heal_cap）。0 なら上限なし（DES-HEL-01、DES-IT06 7.1 節）。
	StaffHealCap int
	Tags         []string // 特効の分類（DES-DAT-04）。
	Skills       []string // 兵種のスキルの ID（DES-DAT-04、DES-BTL-10）。
	Aptitudes    []string // 仕掛けの適性（DES-NG-26）。
	Base         Stats
}

// CanUseWeapon は兵種が指定の武器の種類を持てるかを返す（DES-CMP-11）。
func (c ClassDef) CanUseWeapon(kind string) bool {
	for _, t := range c.WeaponTypes {
		if t == kind {
			return true
		}
	}
	return false
}

// AllowedWeaponTypes は兵種の武器の種類を定義順に返す（DES-CMP-11）。
func (c ClassDef) AllowedWeaponTypes() []string {
	return append([]string(nil), c.WeaponTypes...)
}

// WeaponDef は武器の定義（DES-DAT-01、DES-DAT-04、DES-BTL-09）。
// Heal（回復量）と Uses（使用回数）は杖（Type が WeaponStaff）だけが持ち、杖でない武器では 0。
// 杖は Might・Hit を使わない（0）。
type WeaponDef struct {
	ID            string
	Name          string
	Type          string
	Crit          int
	Weight        int
	Strikes       int
	DamageType    string
	EffectiveTags []string
	Might         int
	Hit           int
	MinRange      int
	MaxRange      int
	Heal          int
	Uses          int
}

// ItemDef はアイテムの定義（DES-DAT-01）。
//
// 爆弾（DES-NG-01）は Bomb が真で、Heal は 0。BlastDamage は固定ダメージ（1 以上）、BlastRadius は爆心からのマンハッタン距離
// （0 なら爆心の 1 マス）、ThrowRange は使う人から爆心までの距離の上限（1 以上）。Bomb が偽なら 3 つの値は 0。
type ItemDef struct {
	Effect      string
	Amount      int
	Range       int
	ID          string
	Name        string
	Heal        int
	Bomb        bool
	BlastDamage int
	BlastRadius int
	ThrowRange  int
}

// SkillDef はスキルの定義（DES-DAT-01、DES-SKL-01）。使わない数値は 0 にする。
type SkillDef struct {
	ID         string
	Name       string
	Effect     string
	Range      int
	Hit        int
	Avoid      int
	Chance     int
	Multiplier int
	Power      int
	Guard      int
}

// ItemCount は道具の個数を表す。報酬と初めの在庫では武器も表す（DES-DAT-01、DES-ITM-02）。
type ItemCount struct {
	Material string // 材料の章報酬（DES-NG-18）。
	Item     string
	Weapon   string // 報酬では Item と一方だけを使う（DES-ITM-02）。
	Count    int
}

// MaterialDef は共有材料の定義（DES-NG-18）。
type MaterialDef struct{ ID, Name string }

// MaterialCount は材料の必要数（DES-NG-18）。
type MaterialCount struct {
	Material string
	Count    int
}

// RecipeDef は道具を 1 個生成するレシピ（DES-NG-18）。
type RecipeDef struct {
	ID, Name, Item string
	Count          int
	Ingredients    []MaterialCount
}

// Growth は成長率（%）（DES-DAT-01 の反復 2 の変更）。移動は成長しない。
type Growth struct {
	HP  int
	Str int
	Skl int
	Spd int
	Def int
	// 幸運・魔力・魔防（DES-UNT-01）。
	Lck int
	Mag int
	Res int
}

// CharacterDef は自軍のキャラの定義（DES-DAT-01。反復 2 で変更）。Skill は空でもよい。
// Level は加わるときのレベル（定義データで省略すると 1）、Growth は成長率。
// Weapons は初めの武器の ID の列で、先頭が初めの装備（DES-ITM-02）。古い weapon は 1 本の列に直してある。
type CharacterDef struct {
	ID      string
	Name    string
	Class   string
	Bonus   Stats
	Level   int
	Growth  Growth
	Weapons []string
	Items   []ItemCount
	Skill   string
	Lord    bool
}

// Slot は出撃の枠 1 つの座標（DES-DAT-01 の反復 2 の変更）。
type Slot struct {
	X int
	Y int
}

// EnemyPlacement は敵の配置（DES-DAT-01。反復 2 で変更）。Name は空なら、クラスの名前から付ける。
//
// Weapons は武器の ID の列で、先頭が初めの装備（DES-ITM-02）。古い weapon は 1 本の列に直してある。
type EnemyPlacement struct {
	Name      string
	Class     string
	Weapons   []string
	Bonus     Stats
	Items     []ItemCount
	Approach  string
	AI        string
	Boss      bool
	Commander bool // 小隊長の印（DES-DAT-05）。
	X         int
	Y         int
	// Level は敵のレベル 1〜20（キー level、省略は 1）。撃破の経験の式に使い、能力は補正しない（DES-IT06 7.3 節）。
	Level int
	// ID はマップの中で、初めの敵・すべての増援を通して重ならない敵の ID（DES-MAP-07）。
	// 省いた敵は空。defload は「配置の種類 ＋ 定義の添字」で重なりだけを確かめる。出来事から参照できるのは id を書いた敵だけ。
	// Group は一団の名前（空なら一団に入らない）。
	ID    string
	Group string
}

// Area は出来事の範囲。両端を含む盤の中の長方形（DES-MAP-07）。
type Area struct {
	MinX, MinY, MaxX, MaxY int
}

// MapEvent は出来事 1 件の定義（DES-MAP-07）。きっかけ 1 つ・効果 1 つで、1 回だけ起こる。
// Unit は敵のきっかけの敵の ID、Area は player_entered の範囲。Enemies は reinforce の増援、Group は charge_group の一団。
type MapEvent struct {
	ID      string
	Trigger string
	Unit    string
	Area    Area
	Effect  string
	Enemies []EnemyPlacement
	Group   string
}

// Reinforcement は増援（DES-DAT-01）。Turn のターンの始めに現れる。
type Reinforcement struct {
	Turn int
	EnemyPlacement
}

// MapDef はマップの定義（DES-DAT-01。反復 2 で変更）。Rows の 1 文字が 1 マスで、地形の Symbol に対応する。
// Slots は出撃の枠の並びで、1 番目は主人公の枠。
type MapDef struct {
	ID             string
	Name           string
	Rows           []string
	Slots          []Slot
	Enemies        []EnemyPlacement
	Reinforcements []Reinforcement
	Events         []MapEvent
	Fixtures       []FixtureDef // 仕掛け（DES-NG-27）。
}

// ChapterDef は章 1 つの定義（DES-DAT-01 の反復 2 の変更）。
// Before・After は物語の ID で、空なら物語を出さない。Joins はその章の始めに名簿に加わるキャラの ID の並び。
// Reward はその章に勝ったときに共有の在庫に入るアイテム。
type ChapterDef struct {
	// Goal は章の目的（DES-NG-11）。
	Goal   string
	ID     string
	Name   string
	Map    string
	Before string
	After  string
	Joins  []string
	Reward []ItemCount
}

// StoryDef は物語 1 本の定義（DES-DAT-01 の反復 2 の変更）。Paragraphs は段落の並び。
type StoryDef struct {
	ID         string
	Paragraphs []string
}

// Catalog は定義データの目録で、ID で定義を引ける（DES-DAT-01、DES-PKG-02）。
type Catalog struct {
	Game GameDef

	materials []MaterialDef
	recipes   []RecipeDef

	terrains   []TerrainDef
	terrainIDs map[string]int
	classes    map[string]ClassDef
	weapons    map[string]WeaponDef
	items      map[string]ItemDef
	skills     map[string]SkillDef
	characters map[string]CharacterDef
	maps       map[string]MapDef
	chapters   []ChapterDef
	stories    map[string]StoryDef
}

// NewCatalog は定義の一覧から目録を作る（DES-DAT-01。反復 2 で章と物語を足した）。
// ID の重なりなどの検証は defload が行う。ID が重なったときは後のものが残る（章は並びのまま持つ）。
func NewCatalog(game GameDef, terrains []TerrainDef, classes []ClassDef, weapons []WeaponDef, items []ItemDef, skills []SkillDef, characters []CharacterDef, maps []MapDef, chapters []ChapterDef, stories []StoryDef) *Catalog {
	c := &Catalog{
		Game:       game,
		terrainIDs: map[string]int{},
		classes:    map[string]ClassDef{},
		weapons:    map[string]WeaponDef{},
		items:      map[string]ItemDef{},
		skills:     map[string]SkillDef{},
		characters: map[string]CharacterDef{},
		maps:       map[string]MapDef{},
		chapters:   append([]ChapterDef(nil), chapters...),
		stories:    map[string]StoryDef{},
	}
	for _, t := range terrains {
		if i, ok := c.terrainIDs[t.ID]; ok {
			c.terrains[i] = t
			continue
		}
		c.terrainIDs[t.ID] = len(c.terrains)
		c.terrains = append(c.terrains, t)
	}
	for _, v := range classes {
		v.WeaponTypes = append([]string(nil), v.WeaponTypes...)
		v.Tags = append([]string(nil), v.Tags...)
		v.Skills = append([]string(nil), v.Skills...)
		v.Aptitudes = append([]string(nil), v.Aptitudes...)
		c.classes[v.ID] = v
	}
	for _, v := range weapons {
		v.EffectiveTags = append([]string(nil), v.EffectiveTags...)
		c.weapons[v.ID] = v
	}
	for _, v := range items {
		c.items[v.ID] = v
	}
	for _, v := range skills {
		c.skills[v.ID] = v
	}
	for _, v := range characters {
		c.characters[v.ID] = v
	}
	for _, v := range maps {
		c.maps[v.ID] = v
	}
	for _, v := range stories {
		c.stories[v.ID] = v
	}
	return c
}

// SetAlchemy は検証済みの材料とレシピを目録に設定する（DES-NG-18）。
func (c *Catalog) SetAlchemy(materials []MaterialDef, recipes []RecipeDef) {
	c.materials = append([]MaterialDef(nil), materials...)
	c.recipes = make([]RecipeDef, len(recipes))
	for i, r := range recipes {
		r.Ingredients = append([]MaterialCount(nil), r.Ingredients...)
		c.recipes[i] = r
	}
}

// Materials は材料を定義順に返す（DES-NG-18）。
func (c *Catalog) Materials() []MaterialDef { return append([]MaterialDef(nil), c.materials...) }

// Material は材料を ID で引く（DES-NG-18）。
func (c *Catalog) Material(id string) (MaterialDef, bool) {
	for _, m := range c.materials {
		if m.ID == id {
			return m, true
		}
	}
	return MaterialDef{}, false
}

// Recipes はレシピを定義順に返す（DES-NG-18）。
func (c *Catalog) Recipes() []RecipeDef {
	out := make([]RecipeDef, len(c.recipes))
	for i, r := range c.recipes {
		r.Ingredients = append([]MaterialCount(nil), r.Ingredients...)
		out[i] = r
	}
	return out
}

// Recipe はレシピを ID で引く（DES-NG-18）。
func (c *Catalog) Recipe(id string) (RecipeDef, bool) {
	for _, r := range c.Recipes() {
		if r.ID == id {
			return r, true
		}
	}
	return RecipeDef{}, false
}

// Terrain は ID で地形を引く（DES-DAT-01）。
func (c *Catalog) Terrain(id string) (TerrainDef, bool) {
	i, ok := c.terrainIDs[id]
	if !ok {
		return TerrainDef{}, false
	}
	return c.terrains[i], true
}

// Terrains は地形を定義の順にすべて返す（DES-DAT-01）。
// マップの行の文字から地形を引くために使う。
func (c *Catalog) Terrains() []TerrainDef {
	return append([]TerrainDef(nil), c.terrains...)
}

// Class は ID でクラスを引く（DES-DAT-01）。
func (c *Catalog) Class(id string) (ClassDef, bool) {
	v, ok := c.classes[id]
	v.WeaponTypes = append([]string(nil), v.WeaponTypes...)
	v.Tags = append([]string(nil), v.Tags...)
	v.Skills = append([]string(nil), v.Skills...)
	v.Aptitudes = append([]string(nil), v.Aptitudes...)
	return v, ok
}

// Weapon は ID で武器を引く（DES-DAT-01）。
func (c *Catalog) Weapon(id string) (WeaponDef, bool) {
	v, ok := c.weapons[id]
	v.EffectiveTags = append([]string(nil), v.EffectiveTags...)
	return v, ok
}

// Item は ID でアイテムを引く（DES-DAT-01）。
func (c *Catalog) Item(id string) (ItemDef, bool) {
	v, ok := c.items[id]
	return v, ok
}

// Skill は ID でスキルを引く（DES-DAT-01）。
func (c *Catalog) Skill(id string) (SkillDef, bool) {
	v, ok := c.skills[id]
	return v, ok
}

// Character は ID で自軍のキャラを引く（DES-DAT-01）。
func (c *Catalog) Character(id string) (CharacterDef, bool) {
	v, ok := c.characters[id]
	return v, ok
}

// Map は ID でマップを引く（DES-DAT-01）。
func (c *Catalog) Map(id string) (MapDef, bool) {
	v, ok := c.maps[id]
	return v, ok
}

// Chapters は章を、定義の順（章の順）にすべて返す（DES-DAT-01 の反復 2 の変更）。
// 返す並びは写しなので、書き換えても目録は変わらない。
func (c *Catalog) Chapters() []ChapterDef {
	out := make([]ChapterDef, len(c.chapters))
	for i, ch := range c.chapters {
		ch.Joins = append([]string(nil), ch.Joins...)
		ch.Reward = append([]ItemCount(nil), ch.Reward...)
		out[i] = ch
	}
	return out
}

// Story は ID で物語を引く（DES-DAT-01 の反復 2 の変更）。
func (c *Catalog) Story(id string) (StoryDef, bool) {
	v, ok := c.stories[id]
	return v, ok
}

// Characters は自軍のキャラをすべて、ID の昇順で返す（DES-NG-08。画像の名前の対応と、試し用の絵の書き出しに使う）。
func (c *Catalog) Characters() []CharacterDef {
	out := make([]CharacterDef, 0, len(c.characters))
	for _, v := range c.characters {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Classes はクラスをすべて、ID の昇順で返す（DES-NG-08）。
func (c *Catalog) Classes() []ClassDef {
	out := make([]ClassDef, 0, len(c.classes))
	for _, v := range c.classes {
		v.Aptitudes = append([]string(nil), v.Aptitudes...)
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
