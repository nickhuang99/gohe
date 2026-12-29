// Package damage is a factor-by-factor Go port of VCMI's DamageCalculator.cpp,
// following tools/vcmi_quickbattle/damage.py (every getAttackFactors() /
// getDefenseFactors() factor is its own function with the same name, in the
// same ORDER — additive for attack, multiplicative for defense).
package damage

import (
	"math"

	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

// Tunables — gameConfig.json:606-612.
const (
	AttackFactor        = 0.05
	AttackFactorCap     = 4.0
	DefenseFactor       = 0.025
	DefenseFactorCap    = 0.70
	ShootingPenaltyDist = 10 // NumericConstants.h:32
)

// Config carries the four tunables read from gameConfig.json.
type Config struct {
	AttackFactor  float64
	AttackCap     float64
	DefenseFactor float64
	DefenseCap    float64
	// Field is the battlefield geometry (nil = hexgrid.DefaultField, the VCMI
	// 17x11 field).
	Field *hexgrid.Field
}

// DefaultConfig mirrors damage.DEFAULT_CONFIG.
var DefaultConfig = Config{AttackFactor, AttackFactorCap, DefenseFactor, DefenseFactorCap, nil}

// field returns the geometry this config reads (DefaultField when unset).
func (c Config) field() *hexgrid.Field {
	if c.Field == nil {
		return hexgrid.DefaultField
	}
	return c.Field
}

// BonusBag is the subset of VCMI's bonus model the DamageCalculator reads.
type BonusBag struct {
	AlwaysMinDamage              int
	AlwaysMaxDamage              int
	AlwaysMinPresent             bool
	AlwaysMaxPresent             bool
	EnemyAttackReduction         int
	SlayerLevel                  *int
	EnemyDefenceReduction        int
	GeneralDamagePremy           int
	PctDamageBoostMelee          int
	PctDamageBoostRanged         int
	BonusDamagePercentage        int
	Jousting                     int
	VulnerableFromBack           int
	Hates                        map[string]int
	HatesTraits                  map[string]int
	Revenge                      bool
	GeneralDamageReductionAll    int
	GeneralDamageReductionMelee  int
	GeneralDamageReductionRanged int
	GeneralDamageReductionSpell  int
	NoMeleePenalty               bool
	NoDistancePenalty            bool
	LimitedShootingRange         *int
	BlindParalysis               int
	Forgetful                    *int
	LevelSpellImmunity           int
	MindImmunity                 bool
	DamageReceivedCap            int
	BlocksRetaliation            bool
	NoRetaliation                bool
	AdditionalRetaliation        int
	UnlimitedRetaliations        bool
	AddAttacksMelee              int
	AddAttacksRanged             int
	PrimaryAttack                int
	PrimaryDefense               int
	StackHealth                  int
	StacksSpeed                  int
	Shots                        int
	ShotsUsed                    int
	SlowPercent                  int
	King                         int
	FlagAdvancedAirShield        bool
}

// NewBonusBag returns a zero-valued bonus bag with maps initialised.
func NewBonusBag() *BonusBag {
	return &BonusBag{Hates: map[string]int{}, HatesTraits: map[string]int{}}
}

// Copy returns a shallow copy (maps duplicated) — the Python copy().
func (b *BonusBag) Copy() *BonusBag {
	c := *b
	c.Hates = map[string]int{}
	for k, v := range b.Hates {
		c.Hates[k] = v
	}
	c.HatesTraits = map[string]int{}
	for k, v := range b.HatesTraits {
		c.HatesTraits[k] = v
	}
	return &c
}

// AttackInfo is BattleAttackInfo.h L24-44.
type AttackInfo struct {
	Attacker       *Combatant
	Defender       *Combatant
	ChargeDistance int
	Shooting       bool
	Lucky          bool
	Unlucky        bool
	DeathBlow      bool
	DoubleDamage   bool
	AttackerPos    hexgrid.Hex
	DefenderPos    hexgrid.Hex
	// Field is the geometry positions are read on (nil = DefaultField).
	Field *hexgrid.Field
}

// NewAttackInfo builds an AttackInfo with Invalid positions by default.
func NewAttackInfo(a, d *Combatant, charge int, shooting bool, attackerPos, defenderPos hexgrid.Hex) AttackInfo {
	f := hexgrid.DefaultField
	if a != nil && a.Field != nil {
		f = a.Field
	}
	return AttackInfo{Attacker: a, Defender: d, ChargeDistance: charge, Shooting: shooting,
		AttackerPos: attackerPos, DefenderPos: defenderPos, Field: f}
}

// field returns the geometry this attack info reads.
func (i AttackInfo) field() *hexgrid.Field {
	if i.Field != nil {
		return i.Field
	}
	return hexgrid.DefaultField
}

// Reverse is BattleAttackInfo.cpp L26-33.
func (i AttackInfo) Reverse() AttackInfo {
	r := AttackInfo{Attacker: i.Defender, Defender: i.Attacker, AttackerPos: i.DefenderPos, DefenderPos: i.AttackerPos, Field: i.Field}
	return r
}

// Combatant is the minimal stack state the DamageCalculator reads.
type Combatant struct {
	Creature         *Creature
	MaxHealth        int
	TotalHP          int
	BaseCount        int
	Side             hexgrid.Side
	Bonuses          *BonusBag
	UnitID           int
	Position         hexgrid.Hex
	RetaliationsLeft int // -1 = unlimited (Python None)
	Field            *hexgrid.Field
	HadTurn          bool
	Waited           bool
	Defending        bool
}

// Count is CHealth::getCount L282-285.
func (c *Combatant) Count() int {
	if c.TotalHP <= 0 {
		return 0
	}
	return (c.TotalHP + c.MaxHealth - 1) / c.MaxHealth
}

// FirstHPLeft is CHealth::getFirstHPleft L287-290.
func (c *Combatant) FirstHPLeft() int {
	if c.TotalHP <= 0 {
		return 0
	}
	rem := c.TotalHP % c.MaxHealth
	if rem == 0 {
		return c.MaxHealth
	}
	return rem
}

// Alive reports totalHP > 0.
func (c *Combatant) Alive() bool { return c.TotalHP > 0 }

// AvailableHealth is max(0, totalHP).
func (c *Combatant) AvailableHealth() int {
	if c.TotalHP < 0 {
		return 0
	}
	return c.TotalHP
}

// Damage applies amount and returns what was applied (clipped).
func (c *Combatant) Damage(amount int) int {
	if amount <= 0 {
		return 0
	}
	applied := amount
	if applied > c.TotalHP {
		applied = c.TotalHP
	}
	c.TotalHP -= applied
	return applied
}

// Attack is CUnitState::getAttack L737-756.
func (c *Combatant) Attack(ranged bool) int {
	a := c.Creature.Attack + c.Bonuses.PrimaryAttack
	if a < 0 {
		a = 0
	}
	return a
}

// Defense is CUnitState::getDefense L758-777.
func (c *Combatant) Defense(ranged bool) int {
	d := c.Creature.Defense + c.Bonuses.PrimaryDefense
	if d < 0 {
		d = 0
	}
	return d
}

// MinDamage is CUnitState::getMinDamage.
func (c *Combatant) MinDamage(ranged bool) int { return c.Creature.DmgMin }

// MaxDamage is CUnitState::getMaxDamage.
func (c *Combatant) MaxDamage(ranged bool) int { return c.Creature.DmgMax }

// IsShooter is CUnitState::isShooter L542-545.
func (c *Combatant) IsShooter() bool { return c.Bonuses.Shots > 0 || c.Creature.Shooter }

// CanShoot is CUnitState::canShoot L537-540.
func (c *Combatant) CanShoot() bool {
	total := c.Creature.Shots + c.Bonuses.Shots
	if total <= 0 {
		return false
	}
	if total-c.Bonuses.ShotsUsed < 1 {
		return false
	}
	if c.Bonuses.Forgetful != nil && *c.Bonuses.Forgetful > 1 {
		return false
	}
	return true
}

// RetaliationsTotal is CRetaliations::total L128-135; -1 means unlimited.
func (c *Combatant) RetaliationsTotal() int {
	if c.Bonuses.NoRetaliation {
		return 0
	}
	if c.Bonuses.UnlimitedRetaliations {
		return -1
	}
	return 1 + c.Bonuses.AdditionalRetaliation
}

// AbleToRetaliate is CUnitState::ableToRetaliate L486-490.
func (c *Combatant) AbleToRetaliate() bool {
	if !c.Alive() {
		return false
	}
	total := c.RetaliationsTotal()
	if total == 0 {
		return false
	}
	if total < 0 {
		return true
	}
	return c.RetaliationsLeft > 0
}

// UseRetaliation decrements the counter (unlimited stays -1).
func (c *Combatant) UseRetaliation() {
	if c.RetaliationsLeft > 0 {
		c.RetaliationsLeft--
	}
}

// ResetRound is afterNewRound L908-926.
func (c *Combatant) ResetRound() {
	c.RetaliationsLeft = c.RetaliationsTotal()
	c.Waited = false
	c.Defending = false
}

// Speed is getMovementRange/getInitiative L591-606.
func (c *Combatant) Speed(ranged bool) int {
	s := c.Creature.Speed + c.Bonuses.StacksSpeed
	if s < 0 {
		s = 0
	}
	return s
}

// TotalAttacks is getTotalAttacks L715-720.
func (c *Combatant) TotalAttacks(ranged bool) int {
	extra := c.Bonuses.AddAttacksMelee
	if ranged {
		extra = c.Bonuses.AddAttacksRanged
	}
	return 1 + extra
}

// DoubleWide reports the creature's double-wide trait.
func (c *Combatant) DoubleWide() bool { return c.Creature.DoubleWide }

// Hexes is Unit.cpp getHexes for this stack (at pos, or the stack's position).
func (c *Combatant) Hexes(pos hexgrid.Hex) []hexgrid.Hex {
	f := c.Field
	if f == nil {
		f = hexgrid.DefaultField
	}
	return f.UnitHexes(pos, c.DoubleWide(), c.Side)
}

// NewCombatant constructs a Combatant.
func NewCombatant(cr *Creature, count int, side hexgrid.Side, b *BonusBag, unitID int) *Combatant {
	if b == nil {
		b = NewBonusBag()
	}
	mh := cr.Health + b.StackHealth
	if mh < 1 {
		mh = 1
	}
	c := &Combatant{Creature: cr, MaxHealth: mh, BaseCount: count, Side: side, Bonuses: b, UnitID: unitID, Position: hexgrid.Invalid, Field: hexgrid.DefaultField}
	c.TotalHP = mh * count
	c.RetaliationsLeft = c.RetaliationsTotal()
	return c
}

// GetBaseDamageSingle is DamageCalculator.cpp L27-77.
func GetBaseDamageSingle(info AttackInfo) (int, int) {
	mn := info.Attacker.MinDamage(info.Shooting)
	mx := info.Attacker.MaxDamage(info.Shooting)
	if mn > mx {
		mn, mx = mx, mn
	}
	return mn, mx
}

// GetBaseDamageBlessCurse is DamageCalculator.cpp L79-121.
func GetBaseDamageBlessCurse(info AttackInfo) (int, int) {
	b := info.Attacker.Bonuses
	curseVal := b.AlwaysMinDamage
	blessVal := b.AlwaysMaxDamage
	cursePresent := b.AlwaysMinPresent || curseVal != 0
	blessPresent := b.AlwaysMaxPresent || blessVal != 0
	additive := blessVal - curseVal
	baseMin, baseMax := GetBaseDamageSingle(info)
	modMin := maxInt(1, baseMin+additive)
	modMax := maxInt(1, baseMax+additive)
	if cursePresent && blessPresent {
		return modMin, modMax
	}
	if cursePresent {
		return modMin, modMin
	}
	if blessPresent {
		return modMax, modMax
	}
	return modMin, modMax
}

// GetBaseDamageStack is L123-130.
func GetBaseDamageStack(info AttackInfo) (int, int) {
	count := info.Attacker.Count()
	mn, mx := GetBaseDamageBlessCurse(info)
	return mn * count, mx * count
}

// GetActorAttackBase is L133-136.
func GetActorAttackBase(info AttackInfo) int { return info.Attacker.Attack(info.Shooting) }

// GetActorAttackIgnored is L143-154.
func GetActorAttackIgnored(info AttackInfo) int {
	pct := info.Defender.Bonuses.EnemyAttackReduction
	if pct > 0 {
		base := GetActorAttackBase(info)
		reduction := (base * pct) / 100
		if reduction > base {
			reduction = base
		}
		return -reduction
	}
	return 0
}

// SlayerLevelPower mirrors damage.SLAYER_LEVEL_POWER (core spell power 0).
var SlayerLevelPower = map[int]int{0: 0, 1: 0, 2: 0, 3: 0}

// GetActorAttackSlayer is L156-186.
func GetActorAttackSlayer(info AttackInfo) int {
	if info.Defender.Bonuses.King == 0 {
		return 0
	}
	if info.Attacker.Bonuses.SlayerLevel == nil {
		return 0
	}
	return SlayerLevelPower[*info.Attacker.Bonuses.SlayerLevel]
}

// GetActorAttackEffective is L138-141.
func GetActorAttackEffective(info AttackInfo) int {
	return GetActorAttackBase(info) + GetActorAttackSlayer(info) + GetActorAttackIgnored(info)
}

// GetTargetDefenseBase is L188-191.
func GetTargetDefenseBase(info AttackInfo) int { return info.Defender.Defense(info.Shooting) }

// GetTargetDefenseIgnored is L198-208.
func GetTargetDefenseIgnored(info AttackInfo) int {
	pct := float64(info.Attacker.Bonuses.EnemyDefenceReduction) / 100.0
	if pct > 0 {
		base := GetTargetDefenseBase(info)
		reduction := int(math.Floor(pct*float64(base))) + 1
		if reduction > base {
			reduction = base
		}
		return -reduction
	}
	return 0
}

// GetTargetDefenseEffective is L193-196.
func GetTargetDefenseEffective(info AttackInfo) int {
	return GetTargetDefenseBase(info) + GetTargetDefenseIgnored(info)
}

// GetAttackSkillFactor is L210-224.
func GetAttackSkillFactor(info AttackInfo, cfg Config) float64 {
	adv := GetActorAttackEffective(info) - GetTargetDefenseEffective(info)
	if adv > 0 {
		return math.Min(cfg.AttackFactor*float64(adv), cfg.AttackCap)
	}
	return 0.0
}

// GetAttackBlessFactor is L226-231.
func GetAttackBlessFactor(info AttackInfo) float64 {
	return float64(info.Attacker.Bonuses.GeneralDamagePremy) / 100.0
}

// GetAttackOffenseArcheryFactor is L233-245.
func GetAttackOffenseArcheryFactor(info AttackInfo) float64 {
	if info.Shooting {
		return float64(info.Attacker.Bonuses.PctDamageBoostRanged) / 100.0
	}
	return float64(info.Attacker.Bonuses.PctDamageBoostMelee) / 100.0
}

// GetAttackLuckFactor is L247-252.
func GetAttackLuckFactor(info AttackInfo) float64 {
	if info.Lucky {
		return 1.0
	}
	return 0.0
}

// GetAttackDeathBlowFactor is L254-259.
func GetAttackDeathBlowFactor(info AttackInfo) float64 {
	if info.DeathBlow {
		return 1.0
	}
	return 0.0
}

// GetAttackDoubleDamageFactor is L261-269.
func GetAttackDoubleDamageFactor(info AttackInfo) float64 {
	if info.DoubleDamage {
		return float64(info.Attacker.Bonuses.BonusDamagePercentage) / 100.0
	}
	return 0.0
}

// GetAttackJoustingFactor is L271-277.
func GetAttackJoustingFactor(info AttackInfo) float64 {
	if info.ChargeDistance > 0 && info.Attacker.Bonuses.Jousting != 0 && !info.Defender.Creature.ChargeImmunity {
		return float64(info.ChargeDistance*info.Attacker.Bonuses.Jousting) / 100.0
	}
	return 0.0
}

// GetAttackFromBackFactor is L279-286.
func GetAttackFromBackFactor(info AttackInfo) float64 {
	value := info.Defender.Bonuses.VulnerableFromBack
	if value == 0 {
		return 0.0
	}
	ap := info.AttackerPos
	if ap == hexgrid.Invalid {
		ap = info.Attacker.Position
	}
	dp := info.DefenderPos
	if dp == hexgrid.Invalid {
		dp = info.Defender.Position
	}
	if info.field().IsToReverse(ap, info.Attacker.Side, dp, info.Defender.DoubleWide(), info.Attacker.DoubleWide(), info.Defender.Side) {
		return float64(value) / 100.0
	}
	return 0.0
}

// GetAttackHateCreatureFactor is L288-293.
func GetAttackHateCreatureFactor(info AttackInfo) float64 {
	if v, ok := info.Attacker.Bonuses.Hates[info.Defender.Creature.Key]; ok {
		return float64(v) / 100.0
	}
	return 0.0
}

// GetAttackHateTraitFactor is L295-306.
func GetAttackHateTraitFactor(info AttackInfo) float64 {
	total := 0
	for trait, val := range info.Attacker.Bonuses.HatesTraits {
		if traitValue(info.Defender.Bonuses, trait) != 0 {
			total += val
		}
	}
	return float64(total) / 100.0
}

// traitValue maps a HATES_TRAIT field name to its numeric bonus on the defender.
func traitValue(b *BonusBag, trait string) int {
	switch trait {
	case "undead", "Undead":
		return 0 // not modelled in the Go creature table (dead trait) — see design doc
	case "mind_immunity", "MindImmunity":
		if b.MindImmunity {
			return 1
		}
	}
	return 0
}

// GetAttackRevengeFactor is L308-320.
func GetAttackRevengeFactor(info AttackInfo) float64 {
	if info.Attacker.Bonuses.Revenge {
		total := info.Attacker.BaseCount
		cur := info.Attacker.AvailableHealth()
		hp := info.Attacker.MaxHealth
		inner := float64((total+1)*hp)/float64(cur+hp) - 1.0
		if inner > 0 {
			return math.Sqrt(inner)
		}
	}
	return 0.0
}

// GetDefenseSkillFactor is L322-337.
func GetDefenseSkillFactor(info AttackInfo, cfg Config) float64 {
	adv := GetTargetDefenseEffective(info) - GetActorAttackEffective(info)
	if adv > 0 {
		return math.Min(cfg.DefenseFactor*float64(adv), cfg.DefenseCap)
	}
	return 0.0
}

// GetDefenseArmorerFactor is L339-345.
func GetDefenseArmorerFactor(info AttackInfo) float64 {
	return float64(info.Defender.Bonuses.GeneralDamageReductionAll) / 100.0
}

// GetDefenseMagicShieldFactor is L347-360.
func GetDefenseMagicShieldFactor(info AttackInfo) float64 {
	b := info.Defender.Bonuses
	if info.Shooting {
		return float64(b.GeneralDamageReductionRanged) / 100.0
	}
	return float64(b.GeneralDamageReductionMelee) / 100.0
}

// BattleHasDistancePenalty is CBattleInfoCallback.cpp L2018-2047.
func BattleHasDistancePenalty(attacker, defender *Combatant, attackerPos, defenderPos hexgrid.Hex) bool {
	return battleHasDistancePenalty(attacker, defender, attackerPos, defenderPos, hexgrid.DefaultField)
}

func battleHasDistancePenalty(attacker, defender *Combatant, attackerPos, defenderPos hexgrid.Hex, field *hexgrid.Field) bool {
	b := attacker.Bonuses
	if b.NoDistancePenalty {
		return false
	}
	if attackerPos == hexgrid.Invalid {
		attackerPos = attacker.Position
	}
	if defenderPos == hexgrid.Invalid {
		defenderPos = defender.Position
	}
	if defender != nil {
		rng := ShootingPenaltyDist
		if b.LimitedShootingRange != nil {
			rng = *b.LimitedShootingRange
		}
		for _, h := range defender.Hexes(defenderPos) {
			if field.Distance(attackerPos, h) <= rng {
				return false
			}
		}
		return true
	}
	return field.Distance(attackerPos, defenderPos) > ShootingPenaltyDist
}

// GetDefenseRangePenaltiesFactor is L362-392.
func GetDefenseRangePenaltiesFactor(info AttackInfo) float64 {
	if info.Shooting {
		ap := info.AttackerPos
		if ap == hexgrid.Invalid {
			ap = info.Attacker.Position
		}
		dp := info.DefenderPos
		if dp == hexgrid.Invalid {
			dp = info.Defender.Position
		}
		distPenalty := battleHasDistancePenalty(info.Attacker, info.Defender, ap, dp, info.field())
		if distPenalty || info.Defender.Bonuses.FlagAdvancedAirShield {
			return 0.5
		}
		return 0.0
	}
	if info.Attacker.IsShooter() && !info.Attacker.Bonuses.NoMeleePenalty {
		return 0.5
	}
	return 0.0
}

// GetDefenseObstacleFactor is L394-406 (no fortifications modelled).
func GetDefenseObstacleFactor(info AttackInfo) float64 { return 0.0 }

// GetDefenseUnluckyFactor is L408-413.
func GetDefenseUnluckyFactor(info AttackInfo) float64 {
	if info.Unlucky {
		return 0.5
	}
	return 0.0
}

// GetDefenseBlindParalysisFactor is L415-419.
func GetDefenseBlindParalysisFactor(info AttackInfo) float64 {
	return float64(info.Attacker.Bonuses.BlindParalysis) / 100.0
}

// GetDefenseForgetfulnessFactor is L421-441.
func GetDefenseForgetfulnessFactor(info AttackInfo) float64 {
	if info.Shooting {
		if f := info.Attacker.Bonuses.Forgetful; f != nil && (*f == 0 || *f == 1) {
			return 0.5
		}
	}
	return 0.0
}

// GetDefensePetrificationFactor is L443-450.
func GetDefensePetrificationFactor(info AttackInfo) float64 {
	return float64(info.Defender.Bonuses.GeneralDamageReductionSpell) / 100.0
}

// GetDefenseMagicFactor is L452-464.
func GetDefenseMagicFactor(info AttackInfo) float64 {
	if info.Attacker.Creature.Key == "magicElemental" && info.Defender.Bonuses.LevelSpellImmunity >= 5 {
		return 0.5
	}
	return 0.0
}

// GetDefenseMindFactor is L466-478.
func GetDefenseMindFactor(info AttackInfo) float64 {
	if info.Attacker.Creature.Key == "psychicElemental" && info.Defender.Bonuses.MindImmunity {
		return 0.5
	}
	return 0.0
}

// AttackFactorNames names the 11 attack factors in their contract ORDER.
var AttackFactorNames = []string{
	"skill", "offense_archery", "bless", "luck", "jousting",
	"from_back", "death_blow", "double_damage", "hate_creature", "hate_trait", "revenge",
}

// DefenseFactorNames names the 11 defense factors in their contract ORDER.
var DefenseFactorNames = []string{
	"skill", "armorer", "magic_shield", "range_penalties", "obstacle",
	"blind_paralysis", "unlucky", "forgetfulness", "petrification", "magic", "mind",
}

// GetAttackFactors is L480-495 — ORDER IS PART OF THE CONTRACT (additive).
func GetAttackFactors(info AttackInfo, cfg Config) []float64 {
	return []float64{
		GetAttackSkillFactor(info, cfg),
		GetAttackOffenseArcheryFactor(info),
		GetAttackBlessFactor(info),
		GetAttackLuckFactor(info),
		GetAttackJoustingFactor(info),
		GetAttackFromBackFactor(info),
		GetAttackDeathBlowFactor(info),
		GetAttackDoubleDamageFactor(info),
		GetAttackHateCreatureFactor(info),
		GetAttackHateTraitFactor(info),
		GetAttackRevengeFactor(info),
	}
}

// GetDefenseFactors is L497-512 — ORDER IS PART OF THE CONTRACT (multiplicative).
func GetDefenseFactors(info AttackInfo, cfg Config) []float64 {
	return []float64{
		GetDefenseSkillFactor(info, cfg),
		GetDefenseArmorerFactor(info),
		GetDefenseMagicShieldFactor(info),
		GetDefenseRangePenaltiesFactor(info),
		GetDefenseObstacleFactor(info),
		GetDefenseBlindParalysisFactor(info),
		GetDefenseUnluckyFactor(info),
		GetDefenseForgetfulnessFactor(info),
		GetDefensePetrificationFactor(info),
		GetDefenseMagicFactor(info),
		GetDefenseMindFactor(info),
	}
}

// GetDamageCap is L544-554; ok=false means no cap.
func GetDamageCap(info AttackInfo) (int, bool) {
	pct := info.Defender.Bonuses.DamageReceivedCap
	if pct <= 0 {
		return 0, false
	}
	return info.Defender.MaxHealth * pct / 100, true
}

// GetCasualties is L522-531.
func GetCasualties(damageDealt int, defender *Combatant) int {
	if damageDealt < defender.FirstHPLeft() {
		return 0
	}
	dmgLeft := damageDealt - defender.FirstHPLeft()
	killsLeft := dmgLeft / defender.MaxHealth
	k := 1 + killsLeft
	if k > defender.Count() {
		k = defender.Count()
	}
	return k
}

// Range is the calculateDmgRange() result.
type Range struct {
	Min, Max, KillsMin, KillsMax int
}

// CalculateDmgRange is L556-595.
func CalculateDmgRange(info AttackInfo, cfg Config) Range {
	baseMin, baseMax := GetBaseDamageStack(info)
	attackFactors := GetAttackFactors(info, cfg)
	defenseFactors := GetDefenseFactors(info, cfg)

	attackTotal := 1.0
	for _, f := range attackFactors {
		attackTotal += f
	}
	defenseTotal := 1.0
	for _, f := range defenseFactors {
		defenseTotal *= 1 - math.Min(1.0, f)
	}
	resulting := attackTotal * defenseTotal

	dmin := maxInt(1, int(math.Floor(float64(baseMin)*resulting)))
	dmax := maxInt(1, int(math.Floor(float64(baseMax)*resulting)))
	if cap, ok := GetDamageCap(info); ok {
		if dmin > cap {
			dmin = cap
		}
		if dmax > cap {
			dmax = cap
		}
	}
	return Range{
		Min: dmin, Max: dmax,
		KillsMin: GetCasualties(dmin, info.Defender),
		KillsMax: GetCasualties(dmax, info.Defender),
	}
}

// AverageDamage is AttackPossibility.cpp L20-23 averageDmg = (min+max)/2 (integer div).
func AverageDamage(info AttackInfo, cfg Config) int {
	r := CalculateDmgRange(info, cfg)
	return (r.Min + r.Max) / 2
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
