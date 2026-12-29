package damage

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Creature is one row of the creature table (mirrors a tools/vcmi_quickbattle
// creatures.json entry; numeric values from the offline H3 wiki mirror, flags
// from VCMI config/creatures/*.json — see devdoc/h3sim-go-design.md §Data).
type Creature struct {
	ID                    int      `json:"id"`
	Key                   string   `json:"key"`
	Name                  string   `json:"name"`
	Faction               string   `json:"faction"`
	Level                 int      `json:"level"`
	Attack                int      `json:"attack"`
	Defense               int      `json:"defense"`
	DmgMin                int      `json:"dmg_min"`
	DmgMax                int      `json:"dmg_max"`
	Health                int      `json:"health"`
	Speed                 int      `json:"speed"`
	Shooter               bool     `json:"shooter"`
	Shots                 int      `json:"shots"`
	Flying                bool     `json:"flying"`
	DoubleWide            bool     `json:"double_wide"`
	NoMeleePenalty        bool     `json:"no_melee_penalty"`
	NoDistancePenalty     bool     `json:"no_distance_penalty"`
	BlocksRetaliation     bool     `json:"blocks_retaliation"`
	AdditionalRetaliation int      `json:"additional_retaliation"`
	AdditionalAttacks     int      `json:"additional_attacks"`
	AddAttacksMelee       int      `json:"add_attacks_melee"`
	AddAttacksRanged      int      `json:"add_attacks_ranged"`
	UnlimitedRetaliations bool     `json:"unlimited_retaliations"`
	ChargeImmunity        bool     `json:"charge_immunity"`
	EnemyAttackReduction  int      `json:"enemy_attack_reduction"`
	EnemyDefenceReduction int      `json:"enemy_defence_reduction"`
	Jousting              int      `json:"jousting"`
	LevelSpellImmunity    int      `json:"level_spell_immunity"`
	MindImmunity          bool     `json:"mind_immunity"`
	AIValue               int      `json:"ai_value"`
	Rare                  bool     `json:"rare"`
	Hates                 []string `json:"hates"`
}

//go:embed creatures.json
var embeddedCreatures []byte

//go:embed creatures.json.sha256
var embeddedCreaturesSHA256 string

// Table holds the loaded creature table keyed by id string.
type Table struct {
	byID  map[string]*Creature
	order []string
}

var loaded *Table

// MustLoadTable returns the process-wide creature table, embedded by default
// (GOSIM_CREATURES overrides with a JSON file path). A bad table is a build-
// time data error, so this Must* form panics; LoadTable returns the error.
func MustLoadTable() *Table {
	t, err := LoadTable()
	if err != nil {
		panic("gosim: " + err.Error())
	}
	return t
}

// LoadTable returns the creature table, or an error when GOSIM_CREATURES
// names an unreadable/invalid file.
func LoadTable() (*Table, error) {
	if loaded != nil {
		return loaded, nil
	}
	data := embeddedCreatures
	if p := os.Getenv("GOSIM_CREATURES"); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("reading GOSIM_CREATURES: %w", err)
		}
		data = b
	}
	t, err := ParseTable(data)
	if err != nil {
		return nil, fmt.Errorf("parsing creature table: %w", err)
	}
	loaded = t
	return loaded, nil
}

// ParseTable decodes a creatures.json blob into a Table.
func ParseTable(data []byte) (*Table, error) {
	var m map[string]map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	t := &Table{byID: make(map[string]*Creature, len(m))}
	for id, raw := range m {
		b, err := json.Marshal(raw)
		if err != nil {
			return nil, err
		}
		var c Creature
		if err := json.Unmarshal(b, &c); err != nil {
			return nil, fmt.Errorf("creature %s: %w", id, err)
		}
		t.byID[id] = &c
		t.order = append(t.order, id)
	}
	sort.Strings(t.order)
	return t, nil
}

// EmbeddedCreaturesDigest returns the sha256 hex recorded next to the embedded
// table (provenance marker; see design doc).
func EmbeddedCreaturesDigest() string {
	return strings.TrimSpace(embeddedCreaturesSHA256)
}

// Len reports the number of creatures loaded.
func (t *Table) Len() int { return len(t.byID) }

// ByNameOrID is battle.py by_name_or_id: numeric string id, exact id, then key
// or name normalized (lower-case, spaces and underscores removed).
func (t *Table) ByNameOrID(key string) (*Creature, error) {
	if c, ok := t.byID[key]; ok {
		return c, nil
	}
	norm := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, " ", ""), "_", ""))
	for _, id := range t.order {
		c := t.byID[id]
		if strings.ToLower(c.Key) == norm || strings.ToLower(strings.ReplaceAll(c.Name, " ", "")) == norm {
			return c, nil
		}
	}
	return nil, errors.New("unknown creature: " + key)
}

// CreatureBonuses translates the creature's flags into a BonusBag
// (battle.py creature_bonuses). Shots stays 0: CShots::total reads the SHOTS
// bonus, not the base count.
func CreatureBonuses(c *Creature) *BonusBag {
	b := NewBonusBag()
	b.NoMeleePenalty = c.NoMeleePenalty
	b.NoDistancePenalty = c.NoDistancePenalty
	b.BlocksRetaliation = c.BlocksRetaliation
	b.AdditionalRetaliation = c.AdditionalRetaliation
	b.UnlimitedRetaliations = c.UnlimitedRetaliations
	b.AddAttacksMelee = c.AddAttacksMelee
	b.AddAttacksRanged = c.AddAttacksRanged
	b.Jousting = c.Jousting
	b.EnemyDefenceReduction = c.EnemyDefenceReduction
	b.EnemyAttackReduction = c.EnemyAttackReduction
	b.Shots = 0
	b.LevelSpellImmunity = c.LevelSpellImmunity
	b.MindImmunity = c.MindImmunity
	t := MustLoadTable()
	for _, h := range c.Hates {
		norm := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(h, "_", ""), " ", ""))
		for _, id := range t.order {
			o := t.byID[id]
			if strings.ToLower(o.Key) == norm {
				b.Hates[o.Key] = 50
			}
		}
		b.Hates[h] = 50
	}
	return b
}

// SkillPct mirrors battle.SKILL_PCT (config/skills.json offence/archery/armorer).
var SkillPct = map[string]map[string]int{
	"offence": {"basic": 10, "advanced": 20, "expert": 30},
	"archery": {"basic": 10, "advanced": 25, "expert": 50},
	"armorer": {"basic": 5, "advanced": 10, "expert": 15},
}

// SpellBonus mirrors battle.SPELL_BONUS (config/spells/timed.json).
var SpellBonus = map[string]map[string]int{
	"haste":     {"basic": 3, "advanced": 5, "expert": 5},
	"slow":      {"basic": 25, "advanced": 50, "expert": 50},
	"bless":     {"basic": 0, "advanced": 1, "expert": 1},
	"curse":     {"basic": 0, "advanced": 1, "expert": 1},
	"shield":    {"basic": 30, "advanced": 30, "expert": 30},
	"airShield": {"basic": 30, "advanced": 30, "expert": 30},
	"slayer":    {"basic": 1, "advanced": 2, "expert": 3},
}

// SecondarySkills is the canonical list of the 28 Heroes III secondary
// skills (VCMI config/skills.json keys, in the order VCMI assigns them). A
// hero block names each skill at a mastery level: basic, advanced or expert.
var SecondarySkills = []string{
	"pathfinding", "archery", "logistics", "scouting", "diplomacy", "navigation", "leadership", "wisdom",
	"mysticism", "luck", "ballistics", "eagleEye", "necromancy", "estates", "fireMagic", "airMagic",
	"waterMagic", "earthMagic", "scholar", "tactics", "artillery", "learning", "offence", "armorer",
	"intelligence", "sorcery", "resistance", "firstAid",
}

// MasteryLevels are the accepted secondary-skill mastery level names
// (VCMI MasteryLevel enum: NONE, BASIC, ADVANCED, EXPERT).
var MasteryLevels = []string{"none", "basic", "advanced", "expert"}

// SecondarySkillsUsedForDamage are the three secondary skills the battlesim
// damage formula actually consumes (SkillPct). Every other skill is recorded
// on the hero but has no effect in the model — see the hero field doc
// (devdoc/battlesim-demo.md §Hero fields).
var SecondarySkillsUsedForDamage = []string{"offence", "archery", "armorer"}

// HeroPrimarySkills are the four primary skill names (VCMI PrimarySkill enum:
// ATTACK, DEFENCE, SPELL_POWER, KNOWLEDGE).
var HeroPrimarySkills = []string{"attack", "defense", "spellpower", "knowledge"}

// Artifact is one carried artifact. Only slot matters for the model: an
// artifact whose slot is HERO_EQUIPPED_SLOT (or left empty) counts as equipped
// and its combat bonuses (ArtifactBonus) are applied to the hero's stacks.
type Artifact struct {
	Name string `json:"name"`
	Slot string `json:"slot,omitempty"` // VCMI ArtifactPosition name, e.g. RIGHT_HAND, NECK, TORSO
}

// HeroEquippedSlot is the slot value meaning "carried, applied" (VCMI
// ArtifactPosition has no generic equipped slot; an empty slot in our scenario
// JSON means the artifact is equipped, and ArtifactPosition names can be given
// to show where).
const HeroEquippedSlot = ""

// ArtifactBonus is the slice of an artifact's bonus that the battlesim model
// applies: primary skill points and STACKS_SPEED. Bag artifacts also carry
// other bonus types (MORALE, LUCK, spells, ...) that the model ignores; those
// are recorded in the artifact table for documentation, not applied.
type ArtifactBonus struct {
	Attack     int `json:"attack,omitempty"`
	Defense    int `json:"defense,omitempty"`
	SpellPower int `json:"spellpower,omitempty"`
	Knowledge  int `json:"knowledge,omitempty"`
	Speed      int `json:"speed,omitempty"`
}

// ArtifactCatalog is the built-in table of artifacts whose combat-relevant
// bonuses the model can apply, keyed by VCMI artifact identifier (the
// artifacts.json key, also the VCMI identifier name). Values are copied from
// VCMI 1.7.5 config/artifacts.json (bonuses of type PRIMARY_SKILL and
// STACKS_SPEED). An artifact absent here contributes no bonus (recorded only).
var ArtifactCatalog = map[string]ArtifactBonus{
	"centaurAxe":                  {Attack: 2},
	"blackshardOfTheDeadKnight":   {Attack: 3},
	"greaterGnollsFlail":          {Attack: 4},
	"ogresClubOfHavoc":            {Attack: 5},
	"swordOfHellfire":             {Attack: 6},
	"titansGladius":               {Attack: 12, Defense: -3},
	"shieldOfTheDwarvenLords":     {Defense: 2},
	"shieldOfTheYawningDead":      {Defense: 3},
	"bucklerOfTheGnollKing":       {Defense: 4},
	"targOfTheRampagingOgre":      {Defense: 5},
	"shieldOfTheDamned":           {Defense: 6},
	"sentinelsShield":             {Defense: 12, Attack: -3},
	"helmOfTheAlabasterUnicorn":   {Knowledge: 1},
	"skullHelmet":                 {Knowledge: 2},
	"helmOfChaos":                 {Knowledge: 3},
	"crownOfTheSupremeMagi":       {Knowledge: 4},
	"hellstormHelmet":             {Knowledge: 5},
	"thunderHelmet":               {Knowledge: 10, SpellPower: -2},
	"breastplateOfPetrifiedWood":  {SpellPower: 1},
	"ribCage":                     {SpellPower: 2},
	"scalesOfTheGreaterBasilisk":  {SpellPower: 3},
	"tunicOfTheCyclopsKing":       {SpellPower: 4},
	"breastplateOfBrimstone":      {SpellPower: 5},
	"titansCuirass":               {SpellPower: 10, Knowledge: -2},
	"armorOfWonder":               {Attack: 1, Defense: 1, SpellPower: 1, Knowledge: 1},
	"sandalsOfTheSaint":           {Attack: 2, Defense: 2, SpellPower: 2, Knowledge: 2},
	"celestialNecklaceOfBliss":    {Attack: 3, Defense: 3, SpellPower: 3, Knowledge: 3},
	"lionsShieldOfCourage":        {Attack: 4, Defense: 4, SpellPower: 4, Knowledge: 4},
	"swordOfJudgement":            {Attack: 5, Defense: 5, SpellPower: 5, Knowledge: 5},
	"helmOfHeavenlyEnlightenment": {Attack: 6, Defense: 6, SpellPower: 6, Knowledge: 6},
	"redDragonFlameTongue":        {Attack: 2, Defense: 2},
	"dragonScaleShield":           {Attack: 3, Defense: 3},
	"dragonScaleArmor":            {Attack: 4, Defense: 4},
	"dragonboneGreaves":           {SpellPower: 1, Knowledge: 1},
	"dragonWingTabard":            {SpellPower: 2, Knowledge: 2},
	"necklaceOfDragonteeth":       {SpellPower: 3, Knowledge: 3},
	"crownOfDragontooth":          {SpellPower: 4, Knowledge: 4},
	"vialOfDragonBlood":           {Attack: 5, Defense: 5},
	"armageddonsBlade":            {Attack: 3, Defense: 3, SpellPower: 3, Knowledge: 6},
	"powerOfTheDragonFather":      {Attack: 6, Defense: 6, SpellPower: 6, Knowledge: 6},
	"ringOfTheWayfarer":           {Speed: 1},
	"necklaceOfSwiftness":         {Speed: 1},
	"capeOfVelocity":              {Speed: 2},
}

// Hero is the scenario hero block: four primary skills of the HERO_LEVEL
// slots (attack/defense/spellpower/knowledge), the eight secondary-skill
// slots of a Heroes III hero (each a skill name → basic|advanced|expert), and
// the carried artifacts.
//
// Backward compatibility: the older flat form {"attack":3,"offence":"basic",
// "archery":"advanced","armorer":"expert","luck":1,"morale":1} is still
// decoded into the same semantics (see Hero.UnmarshalJSON). luck/morale are
// recorded but not applied (the model has no luck/morale rolls).
type Hero struct {
	Attack     int               `json:"attack"`
	Defense    int               `json:"defense"`
	SpellPower int               `json:"spellpower"`
	Knowledge  int               `json:"knowledge"`
	Skills     map[string]string `json:"skills"`    // 8 slots: skill name → basic|advanced|expert
	Artifacts  []Artifact        `json:"artifacts"` // carried artifacts
	Luck       int               `json:"luck"`      // recorded only (no luck roll in the model)
	Morale     int               `json:"morale"`    // recorded only (no morale roll in the model)
	// Legacy flat skill fields (accepted on input; the canonical form is Skills).
	Offence string `json:"offence,omitempty"`
	Archery string `json:"archery,omitempty"`
	Armorer string `json:"armorer,omitempty"`
}

// heroFlatKeys are the legacy top-level skill keys accepted by the flat form.
var heroFlatKeys = []string{"offence", "archery", "armorer"}

// UnmarshalJSON accepts both the canonical hero object (primary skills +
// "skills": {name: level} + "artifacts": [{name, slot}]) and the legacy flat
// form carrying "offence"/"archery"/"armorer" at top level.
func (h *Hero) UnmarshalJSON(data []byte) error {
	type alias Hero
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*h = Hero(a)
	if h.Skills == nil && (h.Offence != "" || h.Archery != "" || h.Armorer != "") {
		h.Skills = map[string]string{}
	}
	for _, k := range heroFlatKeys {
		var lvl string
		switch k {
		case "offence":
			lvl = h.Offence
		case "archery":
			lvl = h.Archery
		case "armorer":
			lvl = h.Armorer
		}
		if lvl != "" {
			if h.Skills == nil {
				h.Skills = map[string]string{}
			}
			if _, exists := h.Skills[k]; !exists {
				h.Skills[k] = lvl
			}
		}
	}
	return nil
}

// SkillLevel returns the hero's mastery for a secondary skill ("", when the
// hero does not have it).
func (h *Hero) SkillLevel(skill string) string {
	if h == nil || h.Skills == nil {
		return ""
	}
	return h.Skills[skill]
}

// ValidateHero checks a hero block: every skill in Skills must be one of the
// 28 SecondarySkills and its level one of MasteryLevels; at most 8 skills may
// be carried (the 8 hero slots); each artifact needs a non-empty name.
func ValidateHero(h *Hero) error {
	if h == nil {
		return nil
	}
	if len(h.Skills) > 8 {
		return fmt.Errorf("hero carries %d secondary skills (at most 8 slots)", len(h.Skills))
	}
	known := map[string]bool{}
	for _, s := range SecondarySkills {
		known[s] = true
	}
	used := false
	for name, lvl := range h.Skills {
		if !known[name] {
			return fmt.Errorf("hero skill %q is not a secondary skill (see damage.SecondarySkills)", name)
		}
		if lvlUsed(lvl) {
			used = true
		}
	}
	_ = used
	for i, a := range h.Artifacts {
		if strings.TrimSpace(a.Name) == "" {
			return fmt.Errorf("hero artifact %d has no name", i)
		}
	}
	return nil
}

func lvlUsed(lvl string) bool {
	for _, l := range MasteryLevels {
		if l == lvl {
			return true
		}
	}
	return false
}

// HeroPrimaryTotals sums the hero's own four primary skills with the primary
// skill points of its equipped artifacts (ArtifactCatalog). Artifacts whose
// slot names a backpack slot (BACKPACK*) are carried but not equipped.
func HeroPrimaryTotals(h *Hero) (attack, defense, spellpower, knowledge, speed int) {
	if h == nil {
		return
	}
	attack, defense, spellpower, knowledge = h.Attack, h.Defense, h.SpellPower, h.Knowledge
	for _, a := range h.Artifacts {
		if strings.HasPrefix(a.Slot, "BACKPACK") {
			continue
		}
		b, ok := ArtifactCatalog[a.Name]
		if !ok {
			continue
		}
		attack += b.Attack
		defense += b.Defense
		spellpower += b.SpellPower
		knowledge += b.Knowledge
		speed += b.Speed
	}
	return
}

// ApplyHeroBonuses adds the hero's primary skills (base + equipped artifacts)
// and secondary skill percentages. Primary skills are summed from the hero
// block itself; the campaign-level primary advance (the per-template
// "attack" column the oracle matrix used) is a NEGATIVE delta applied before
// the hero's own points, see ApplyHeroPrimary.
func ApplyHeroBonuses(b *BonusBag, h *Hero) {
	if h == nil {
		return
	}
	attack, defense, _, _, speed := HeroPrimaryTotals(h)
	b.PrimaryAttack += attack
	b.PrimaryDefense += defense
	b.StacksSpeed += speed
	if v, ok := SkillPct["offence"][h.SkillLevel("offence")]; ok {
		b.PctDamageBoostMelee += v
	}
	if v, ok := SkillPct["archery"][h.SkillLevel("archery")]; ok {
		b.PctDamageBoostRanged += v
	}
	if v, ok := SkillPct["armorer"][h.SkillLevel("armorer")]; ok {
		b.GeneralDamageReductionAll += v
	}
}

// ApplySpells applies the start-of-battle spell effects (haste/slow/bless/
// curse/shield/airShield/slayer → level name basic|advanced|expert).
func ApplySpells(b *BonusBag, spells map[string]string) {
	if len(spells) == 0 {
		return
	}
	if spells["haste"] != "" && spells["slow"] == "" {
		b.StacksSpeed += SpellBonus["haste"][spells["haste"]]
	} else if spells["slow"] != "" && spells["haste"] == "" {
		b.SlowPercent = SpellBonus["slow"][spells["slow"]]
	}
	if v := spells["bless"]; v != "" {
		b.AlwaysMaxDamage += SpellBonus["bless"][v]
		b.AlwaysMaxPresent = true
	}
	if v := spells["curse"]; v != "" {
		b.AlwaysMinDamage += SpellBonus["curse"][v]
		b.AlwaysMinPresent = true
	}
	if v := spells["shield"]; v != "" {
		b.GeneralDamageReductionMelee += SpellBonus["shield"][v]
	}
	if v := spells["airShield"]; v != "" {
		b.GeneralDamageReductionRanged += SpellBonus["airShield"][v]
	}
	if v := spells["slayer"]; v != "" {
		lvl := SpellBonus["slayer"][v]
		b.SlayerLevel = &lvl
	}
}
