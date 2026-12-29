// Package battle drives a Quick-Battle simulation on top of hexgrid + damage.
// It mirrors tools/vcmi_quickbattle/battle.py: speed-ordered turn queue
// (CMP_stack), 1-ply greedy BattleAI-style action selection (shoot / melee /
// move toward nearest enemy / wait / defend), deterministic average damage
// (floor((min+max)/2)) and the same simplified scope (no RNG rolls, no
// morale/luck, no battle spells, no war machines, no sieges, no obstacles).
package battle

import (
	"math"

	"github.com/nickhuang99/gohe/internal/battlesim/damage"
	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
	"github.com/nickhuang99/gohe/internal/battlesim/log"
)

// IneffectiveScore mirrors BattleExchangeVariant.h:65.
const IneffectiveScore = -100000000.0

// SideSlot is one (creature, quantity) entry of a side.
type SideSlot struct {
	Creature string
	Qty      int
}

// Options is the scenario input (cli.py Battle constructor arguments).
type Options struct {
	SideA      []SideSlot
	SideB      []SideSlot
	HeroA      *damage.Hero
	HeroB      *damage.Hero
	SpellsA    map[string]string
	SpellsB    map[string]string
	FormationA string
	FormationB string
	MaxRounds  int
	// Field is the battlefield geometry; nil = VCMI default 17x11.
	Field *hexgrid.Field
	// CellWidth is the console cell pitch (0 = console.CellWidth default);
	// it is carried here so the scenario/CLI can parameterise rendering.
	CellWidth int
	// Obstacles lists the battlefield hexes blocked by an obstacle (linear
	// hex index on Field; e.g. the GH frame's blocked bitmap). They are
	// marked hexgrid.Obstacle in Reachability, never receive a starting
	// stack, and render as the " # " token. Empty = the VCMI default field.
	Obstacles []hexgrid.Hex
	// Trace enables per-round snapshot events in the JSONL log.
	Trace bool
}

// Stack is a battle unit: Combatant + slot + slow percentage + unit id.
type Stack struct {
	*damage.Combatant
	Slot        int
	SlowPercent int
}

// Speed applies the slow spell percentage on top of the base speed.
func (s *Stack) Speed(ranged bool) int {
	v := s.Combatant.Speed(ranged)
	if s.Bonuses.SlowPercent != 0 {
		v = int(float64(v) * float64(100-s.Bonuses.SlowPercent) / 100.0)
	}
	if v < 0 {
		v = 0
	}
	return v
}

// ApplyDefend is doDefendAction (BattleActionProcessor.cpp L161-200): +20%
// defense, at least +1.
func (s *Stack) ApplyDefend() {
	s.Defending = true
	base := s.Creature.Defense + s.Bonuses.PrimaryDefense
	diff := int(float64(base)*1.2) - base
	if diff == 0 {
		diff = 1
	}
	s.Bonuses.PrimaryDefense += diff
}

// ClearDefend reverses ApplyDefend.
func (s *Stack) ClearDefend() {
	if !s.Defending {
		return
	}
	base := s.Creature.Defense + s.Bonuses.PrimaryDefense
	diff := int(float64(base)*1.2) - base
	if diff == 0 {
		diff = 1
	}
	s.Bonuses.PrimaryDefense -= diff
	s.Defending = false
}

func (s *Stack) speedInit() int { return s.Speed(false) }

// Result is the battle outcome (cli.py's top-level JSON minus events).
type Result struct {
	Winner  string
	Rounds  int
	AliveA  int
	AliveB  int
	StacksA []log.StackSummary
	StacksB []log.StackSummary
}

// Battle is the mutable simulation state.
type Battle struct {
	Cfg       damage.Config
	Field     *hexgrid.Field
	CellWidth int
	// Obstacles is the validated obstacle set (hexgrid.CheckObstacles).
	Obstacles []hexgrid.Hex
	MaxRounds int
	Stacks    []*Stack
	Round     int
	Log       *log.Writer
	// Observe, when set, is called after each round for a console snapshot.
	Observe func(b *Battle, phase string)
	// Trace, when true, emits battle_start + per-round snapshot events
	// (type "snapshot") carrying alive stacks qty/HP/position and per-side
	// totals. Off by default so the JSONL event stream stays byte-identical
	// to tools/vcmi_quickbattle/cli.py's events[].
	Trace bool
}

// New constructs a Battle from Options (layout via hexgrid.DefaultPositions).
func New(opts Options, lw *log.Writer) (*Battle, error) {
	tbl, terr := damage.LoadTable()
	if terr != nil {
		return nil, terr
	}
	field := opts.Field
	if field == nil {
		field = hexgrid.DefaultField
	}
	obstacles, oerr := field.CheckObstacles(opts.Obstacles)
	if oerr != nil {
		return nil, oerr
	}
	b := &Battle{Cfg: damage.DefaultConfig, Field: field, CellWidth: opts.CellWidth, MaxRounds: opts.MaxRounds, Log: lw, Trace: opts.Trace, Obstacles: obstacles}
	b.Cfg.Field = field
	if b.MaxRounds <= 0 {
		b.MaxRounds = 100
	}
	uid := 0
	sides := []struct {
		side     hexgrid.Side
		spec     []SideSlot
		hero     *damage.Hero
		spells   map[string]string
		form     string
		sideName string
	}{
		{hexgrid.SideAttacker, opts.SideA, opts.HeroA, opts.SpellsA, opts.FormationA, "attacker"},
		{hexgrid.SideDefender, opts.SideB, opts.HeroB, opts.SpellsB, opts.FormationB, "defender"},
	}
	for _, sd := range sides {
		positions, perr := field.PlaceStacks(sd.sideName, len(sd.spec), sd.form, obstacles)
		if perr != nil {
			return nil, perr
		}
		for slot, item := range sd.spec {
			cr, err := tbl.ByNameOrID(item.Creature)
			if err != nil {
				return nil, err
			}
			bonus := damage.CreatureBonuses(cr)
			damage.ApplyHeroBonuses(bonus, sd.hero)
			damage.ApplySpells(bonus, sd.spells)
			st := &Stack{Combatant: damage.NewCombatant(cr, item.Qty, sd.side, bonus, uid), Slot: slot}
			st.Combatant.Field = field
			if slot < len(positions) {
				st.Position = positions[slot]
			}
			b.Stacks = append(b.Stacks, st)
			uid++
		}
	}
	return b, nil
}

// Alive returns the living stacks, optionally of one side.
func (b *Battle) Alive(side *hexgrid.Side) []*Stack {
	var out []*Stack
	for _, s := range b.Stacks {
		if !s.Alive() {
			continue
		}
		if side != nil && s.Side != *side {
			continue
		}
		out = append(out, s)
	}
	return out
}

// HexesOccupied lists the hexes of living stacks (excluding one).
func (b *Battle) HexesOccupied(exclude *Stack) []hexgrid.Hex {
	var out []hexgrid.Hex
	for _, s := range b.Stacks {
		if !s.Alive() || s == exclude {
			continue
		}
		out = append(out, s.Hexes(s.Position)...)
	}
	return out
}

// Adjacency is battleAdjacentUnits (CBattleInfoCallback.cpp L2156-2170).
func (b *Battle) Adjacency(s *Stack) []*Stack {
	sur := b.Field.SurroundingHexes(s.Position, s.DoubleWide(), s.Side)
	var out []*Stack
	for _, o := range b.Alive(nil) {
		if o == s {
			continue
		}
		for _, h := range o.Hexes(o.Position) {
			if containsHex(sur, h) {
				out = append(out, o)
				break
			}
		}
	}
	return out
}

func containsHex(list []hexgrid.Hex, h hexgrid.Hex) bool {
	for _, v := range list {
		if v == h {
			return true
		}
	}
	return false
}

// CanShoot is battleCanShoot(stack) L911-931 + CUnitState::canShoot.
func (b *Battle) CanShoot(s *Stack) bool {
	if !s.CanShoot() {
		return false
	}
	for _, adj := range b.Adjacency(s) {
		if adj.Side != s.Side {
			return false
		}
	}
	return true
}

// CanShootTarget is battleCanShoot(stack,dest) L984-1027.
func (b *Battle) CanShootTarget(s, target *Stack) bool {
	if !b.CanShoot(s) || !target.Alive() {
		return false
	}
	if s.Bonuses.LimitedShootingRange != nil {
		rng := *s.Bonuses.LimitedShootingRange
		ok := false
		for _, h := range target.Hexes(target.Position) {
			if b.Field.Distance(s.Position, h) <= rng {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// ReachableHexes is getReachability + battleGetAvailableHexes.
func (b *Battle) ReachableHexes(s *Stack) ([]int, []hexgrid.Hex) {
	acc := b.Field.BuildAccessibility(b.HexesOccupied(s), b.Obstacles)
	for _, h := range s.Hexes(s.Position) {
		if b.Field.Valid(h) {
			acc[h] = hexgrid.AccAccessible
		}
	}
	flying := s.Creature.Flying
	dist, _ := b.Field.Reachability(acc, s.Position, s.DoubleWide(), s.Side, flying, s.Hexes(s.Position))
	avail := b.Field.AvailableHexes(dist, s.Speed(false))
	return dist, avail
}

// MeleeFrom is CStack::isMeleeAttackPossible(attacker, defender, hex).
func (b *Battle) MeleeFrom(attacker *Stack, pos hexgrid.Hex, defender *Stack) bool {
	return b.Field.IsMeleeAttackPossible(pos, attacker.DoubleWide(), attacker.Side,
		defender.Position, defender.DoubleWide(), defender.Side)
}

// HPFunction is AttackPossibility.cpp hpFunction.
func (b *Battle) HPFunction(start, end, maxHP int) float64 {
	rs := float64(start) / float64(maxHP)
	re := float64(end) / float64(maxHP)
	const base = 0.666666
	return (base * (4 - rs - re)) * (rs - re) / 2.0
}

// CalculateDamageReduce is AttackPossibility.cpp L216-267.
func (b *Battle) CalculateDamageReduce(attacker, defender *Stack, damageDealt int) float64 {
	const healthBounty = 0.5
	const killBounty = 0.5
	maxHP := defender.MaxHealth
	avail := defender.FirstHPLeft() + (defender.Count()-1)*maxHP
	if damageDealt > avail {
		damageDealt = avail
	}
	enemyDmg := damage.AverageDamage(damage.NewAttackInfo(defender.Combatant, attacker.Combatant, 0,
		b.CanShootTarget(defender, attacker), defender.Position, attacker.Position), b.Cfg)
	enemiesKilled := damageDealt / maxHP
	if damageDealt%maxHP >= defender.FirstHPLeft() {
		enemiesKilled++
	}
	cnt := defender.Count()
	if cnt < 1 {
		cnt = 1
	}
	damagePerEnemy := float64(enemyDmg) / float64(cnt)
	exceeding := damageDealt % maxHP
	hpValue := float64(damageDealt / maxHP)
	if defender.FirstHPLeft() >= exceeding {
		hpValue += b.HPFunction(defender.FirstHPLeft(), defender.FirstHPLeft()-exceeding, maxHP)
	} else {
		hpValue += b.HPFunction(defender.FirstHPLeft(), 0, maxHP)
		hpValue += b.HPFunction(maxHP, maxHP+defender.FirstHPLeft()-exceeding, maxHP)
	}
	return damagePerEnemy * (float64(enemiesKilled)*killBounty + hpValue*healthBounty)
}

func sideInt(s hexgrid.Side) *int { v := int(s); return &v }
func intPtr(v int) *int           { return &v }

// factorsOf builds the per-factor breakdown for a strike.
func (b *Battle) factorsOf(info damage.AttackInfo) *log.Factors {
	baseMin, baseMax := damage.GetBaseDamageStack(info)
	atk := damage.GetAttackFactors(info, b.Cfg)
	def := damage.GetDefenseFactors(info, b.Cfg)
	at := 1.0
	af := make([]log.Factor, len(atk))
	for i, v := range atk {
		at += v
		af[i] = log.Factor{Name: damage.AttackFactorNames[i], Value: round6(v)}
	}
	dt := 1.0
	df := make([]log.Factor, len(def))
	for i, v := range def {
		m := math.Min(1.0, v)
		dt *= 1 - m
		df[i] = log.Factor{Name: damage.DefenseFactorNames[i], Value: round6(v)}
	}
	return &log.Factors{AttackTotal: round6(at), DefenseTotal: round6(dt), BaseMin: baseMin, BaseMax: baseMax, Attack: af, Defense: df}
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// ResolveAttack applies one attack action (makeAttack / applyBattleEffects).
func (b *Battle) ResolveAttack(attacker, defender *Stack, shooting bool, moveDistance int, fromPos *hexgrid.Hex, roundNo int) {
	if fromPos != nil {
		attacker.Position = *fromPos
	}
	totalAttacks := attacker.TotalAttacks(shooting)
	for i := 0; i < totalAttacks; i++ {
		if !attacker.Alive() || !defender.Alive() {
			break
		}
		charge := 0
		if i == 0 {
			charge = moveDistance
		}
		info := damage.NewAttackInfo(attacker.Combatant, defender.Combatant, charge, shooting, attacker.Position, defender.Position)
		rng := damage.CalculateDmgRange(info, b.Cfg)
		dealt := 0
		if rng.Max > 0 {
			dealt = (rng.Min + rng.Max) / 2
			if dealt < 1 {
				dealt = 1
			}
		}
		if shooting {
			attacker.Bonuses.ShotsUsed++
		}
		if dealt <= 0 {
			break
		}
		before := defender.Count()
		applied := defender.Damage(dealt)
		typ := log.TypeMelee
		if shooting {
			typ = log.TypeShot
		}
		b.Log.Emit(log.Event{
			Round: roundNo, Type: typ,
			Attacker: attacker.Creature.Name, AttackerSide: sideInt(attacker.Side),
			Defender: defender.Creature.Name, DefenderSide: sideInt(defender.Side),
			Strike:    i + 1,
			DamageMin: intPtr(rng.Min), DamageMax: intPtr(rng.Max), Damage: intPtr(applied),
			DefenderLeft: intPtr(defender.Count()), DefenderHPLeft: intPtr(defender.AvailableHealth()),
			Killed:  intPtr(before - defender.Count()),
			Factors: b.factorsOf(info),
		})
		if !shooting && i == 0 && defender.Alive() && defender.AbleToRetaliate() && !attacker.Bonuses.BlocksRetaliation {
			rinfo := damage.NewAttackInfo(defender.Combatant, attacker.Combatant, 0, false, defender.Position, attacker.Position)
			rr := damage.CalculateDmgRange(rinfo, b.Cfg)
			rdealt := 0
			if rr.Max > 0 {
				rdealt = (rr.Min + rr.Max) / 2
				if rdealt < 1 {
					rdealt = 1
				}
			}
			defender.UseRetaliation()
			if rdealt > 0 && attacker.Alive() {
				abefore := attacker.Count()
				rapplied := attacker.Damage(rdealt)
				b.Log.Emit(log.Event{
					Round: roundNo, Type: log.TypeRetaliation,
					Attacker: defender.Creature.Name, AttackerSide: sideInt(defender.Side),
					Defender: attacker.Creature.Name, DefenderSide: sideInt(attacker.Side),
					DamageMin: intPtr(rr.Min), DamageMax: intPtr(rr.Max), Damage: intPtr(rapplied),
					DefenderLeft: intPtr(attacker.Count()), DefenderHPLeft: intPtr(attacker.AvailableHealth()),
					Killed:  intPtr(abefore - attacker.Count()),
					Factors: b.factorsOf(rinfo),
				})
			}
		}
	}
}

// stateProxy is a detached clone for the 1-ply evaluation (CUnitStateDetached).
type stateProxy struct {
	creature         *damage.Creature
	maxHealth        int
	totalHP          int
	baseCount        int
	side             hexgrid.Side
	bonuses          *damage.BonusBag
	position         hexgrid.Hex
	field            *hexgrid.Field
	retaliationsLeft int // -1 unlimited
}

func cloneState(src *Stack) *stateProxy {
	return &stateProxy{creature: src.Creature, maxHealth: src.MaxHealth, totalHP: src.TotalHP,
		baseCount: src.BaseCount, side: src.Side, bonuses: src.Bonuses, position: src.Position,
		field: src.Field, retaliationsLeft: src.RetaliationsLeft}
}

func (p *stateProxy) count() int {
	if p.totalHP <= 0 {
		return 0
	}
	return (p.totalHP + p.maxHealth - 1) / p.maxHealth
}

func (p *stateProxy) availableHealth() int {
	if p.totalHP < 0 {
		return 0
	}
	return p.totalHP
}

func (p *stateProxy) alive() bool { return p.totalHP > 0 }

func (p *stateProxy) damage(amount int) int {
	if amount <= 0 {
		return 0
	}
	applied := amount
	if applied > p.totalHP {
		applied = p.totalHP
	}
	p.totalHP -= applied
	return applied
}

func (p *stateProxy) ableToRetaliate() bool {
	if !p.alive() {
		return false
	}
	if p.bonuses.NoRetaliation {
		return false
	}
	if p.bonuses.UnlimitedRetaliations {
		return true
	}
	if p.retaliationsLeft < 0 {
		return true
	}
	return p.retaliationsLeft > 0
}

func (p *stateProxy) useRetaliation() {
	if p.retaliationsLeft > 0 {
		p.retaliationsLeft--
	}
}

func (p *stateProxy) asCombatant() *damage.Combatant {
	c := &damage.Combatant{Creature: p.creature, MaxHealth: p.maxHealth, TotalHP: p.totalHP,
		BaseCount: p.baseCount, Side: p.side, Bonuses: p.bonuses, Position: p.position, Field: p.field}
	if p.bonuses.UnlimitedRetaliations || p.retaliationsLeft < 0 {
		c.RetaliationsLeft = -1
	} else {
		c.RetaliationsLeft = p.retaliationsLeft
	}
	return c
}

// evaluateAttack is AttackPossibility::evaluate (AttackPossibility.cpp L316-493),
// single target. Returns (value, dealt damage).
func (b *Battle) evaluateAttack(stack, target *Stack, shooting bool, pos hexgrid.Hex, moveDistance int) (float64, int) {
	attPos := pos
	if attPos == hexgrid.Invalid {
		attPos = stack.Position
	}
	info := damage.NewAttackInfo(stack.Combatant, target.Combatant, moveDistance, shooting, attPos, target.Position)
	rng := damage.CalculateDmgRange(info, b.Cfg)
	dealt := 0
	if rng.Max > 0 {
		dealt = (rng.Min + rng.Max) / 2
		if dealt < 1 {
			dealt = 1
		}
	}
	if dealt > target.AvailableHealth() {
		dealt = target.AvailableHealth()
	}
	total := stack.TotalAttacks(shooting)
	defenderReduce := 0.0
	attackerReduce := 0.0
	dState := cloneState(target)
	aState := cloneState(stack)
	for i := 0; i < total; i++ {
		if !aState.alive() || !dState.alive() {
			break
		}
		defenderReduce += b.CalculateDamageReduce(stack, target, dealt)
		dState.damage(dealt)
		if !shooting && i == 0 && dState.ableToRetaliate() && !stack.Bonuses.BlocksRetaliation && aState.alive() {
			// AttackPossibility.cpp: the retaliation estimate is taken BEFORE the
			// defender takes damage (battleEstimateDamage runs with the original
			// stacks), so the retaliation range uses the undamaged target, while
			// the able-to-retaliate check uses the post-damage hypothetical state.
			rinfo := damage.NewAttackInfo(target.Combatant, stack.Combatant, 0, false, target.Position, attPos)
			rr := damage.CalculateDmgRange(rinfo, b.Cfg)
			rdealt := 0
			if rr.Max > 0 {
				rdealt = (rr.Min + rr.Max) / 2
				if rdealt < 1 {
					rdealt = 1
				}
			}
			if rdealt > aState.availableHealth() {
				rdealt = aState.availableHealth()
			}
			attackerReduce += b.CalculateDamageReduce(target, stack, rdealt)
			aState.damage(rdealt)
			dState.useRetaliation()
		}
	}
	return defenderReduce - attackerReduce, dealt
}

// action is one chosen action.
type action struct {
	Type         string // shoot | melee | move | wait | defend | none
	Target       *Stack
	Pos          hexgrid.Hex
	MoveDistance int
	Distance     int // move: distance to nearest enemy after the move
}

// ChooseAction mirrors BattleEvaluator L240-330 1-ply greedy.
func (b *Battle) ChooseAction(stack *Stack) action {
	var enemies []*Stack
	for _, s := range b.Alive(nil) {
		if s.Side != stack.Side {
			enemies = append(enemies, s)
		}
	}
	if len(enemies) == 0 {
		return action{Type: "none"}
	}
	hasBest := false
	bestVal := 0.0
	var best action

	if b.CanShoot(stack) {
		for _, tgt := range enemies {
			if !b.CanShootTarget(stack, tgt) {
				continue
			}
			val, _ := b.evaluateAttack(stack, tgt, true, hexgrid.Invalid, 0)
			if !hasBest || val > bestVal {
				hasBest = true
				bestVal = val
				best = action{Type: "shoot", Target: tgt}
			}
		}
	}

	dist, avail := b.ReachableHexes(stack)
	hasMelee := false
	meleeVal := 0.0
	melee := action{}
	for _, tgt := range enemies {
		for _, h := range avail {
			if !b.MeleeFrom(stack, h, tgt) {
				continue
			}
			md := 0
			if h != stack.Position {
				if dist[h] < hexgrid.InfiniteDist {
					md = dist[h]
				}
			}
			val, _ := b.evaluateAttack(stack, tgt, false, h, md)
			better := !hasMelee
			if hasMelee {
				better = val > meleeVal+1e-9 || (math.Abs(val-meleeVal) <= 1e-9 && md < melee.MoveDistance)
			}
			if better {
				hasMelee = true
				meleeVal = val
				melee = action{Type: "melee", Target: tgt, Pos: h, MoveDistance: md}
			}
		}
	}
	if hasMelee && (!hasBest || meleeVal > bestVal) {
		hasBest = true
		bestVal = meleeVal
		best = melee
	} else if hasMelee && hasBest && math.Abs(meleeVal-bestVal) < 1e-9 && melee.MoveDistance == 0 && best.Type != "melee" {
		hasBest = true
		bestVal = meleeVal
		best = melee
	}

	if hasBest && bestVal > IneffectiveScore {
		return best
	}
	if len(avail) > 0 {
		var nearest *Stack
		nearDist := math.MaxInt
		for _, e := range enemies {
			d := b.Field.Distance(stack.Position, e.Position)
			if d < nearDist {
				nearDist = d
				nearest = e
			}
		}
		var tgtHexes []hexgrid.Hex
		for _, h := range nearest.Hexes(nearest.Position) {
			if b.Field.Valid(h) {
				tgtHexes = append(tgtHexes, h)
			}
		}
		hasBH := false
		bestHex := hexgrid.Invalid
		bestD := 0
		for _, h := range avail {
			d := 999
			if len(tgtHexes) > 0 {
				d = math.MaxInt
				for _, th := range tgtHexes {
					if dd := b.Field.Distance(h, th); dd < d {
						d = dd
					}
				}
			}
			if !hasBH || d < bestD {
				hasBH = true
				bestD = d
				bestHex = h
			}
		}
		curD := 999
		if len(tgtHexes) > 0 {
			curD = math.MaxInt
			for _, th := range tgtHexes {
				if dd := b.Field.Distance(stack.Position, th); dd < curD {
					curD = dd
				}
			}
		}
		if hasBH && bestHex != stack.Position && bestD < curD {
			return action{Type: "move", Pos: bestHex, Distance: bestD}
		}
	}
	if !stack.Waited {
		return action{Type: "wait"}
	}
	return action{Type: "defend"}
}

// TurnOrder is CMP_stack (BattleInfo.cpp L987-1013): speed desc, tie → side,
// then slot.
func (b *Battle) TurnOrder() []*Stack {
	var living []*Stack
	for _, s := range b.Stacks {
		if s.Alive() {
			living = append(living, s)
		}
	}
	// insertion sort — stable and tiny (≤14 stacks)
	for i := 1; i < len(living); i++ {
		for j := i; j > 0; j-- {
			a, c := living[j-1], living[j]
			sa, sc := a.speedInit(), c.speedInit()
			if sc > sa || (sc == sa && int(c.Side) < int(a.Side)) || (sc == sa && c.Side == a.Side && c.Slot < a.Slot) {
				living[j-1], living[j] = c, a
			} else {
				break
			}
		}
	}
	return living
}

// Act applies one action to the state (and emits its log event).
func (b *Battle) Act(stack *Stack, a action, roundNo int) {
	switch a.Type {
	case "shoot":
		b.Log.Emit(log.Event{Round: roundNo, Type: log.TypeTurn, Unit: stack.Creature.Name, Side: sideInt(stack.Side), Slot: intPtr(stack.Slot), Action: "shoot", Target: a.Target.Creature.Name})
		b.ResolveAttack(stack, a.Target, true, 0, nil, roundNo)
	case "melee":
		from := a.Pos
		b.Log.Emit(log.Event{Round: roundNo, Type: log.TypeTurn, Unit: stack.Creature.Name, Side: sideInt(stack.Side), Slot: intPtr(stack.Slot), Action: "melee", Target: a.Target.Creature.Name, From: intPtr(int(stack.Position)), To: intPtr(int(a.Pos)), Distance: intPtr(a.MoveDistance)})
		b.ResolveAttack(stack, a.Target, false, a.MoveDistance, &from, roundNo)
	case "move":
		from := stack.Position
		stack.Position = a.Pos
		b.Log.Emit(log.Event{Round: roundNo, Type: log.TypeMove, Unit: stack.Creature.Name, Side: sideInt(stack.Side), Slot: intPtr(stack.Slot), Action: "move", From: intPtr(int(from)), To: intPtr(int(a.Pos)), Distance: intPtr(a.Distance)})
	case "defend":
		stack.ApplyDefend()
		b.Log.Emit(log.Event{Round: roundNo, Type: log.TypeDefend, Unit: stack.Creature.Name, Side: sideInt(stack.Side), Slot: intPtr(stack.Slot), Action: "defend"})
	case "wait":
		b.Log.Emit(log.Event{Round: roundNo, Type: log.TypeWait, Unit: stack.Creature.Name, Side: sideInt(stack.Side), Slot: intPtr(stack.Slot), Action: "wait"})
	}
}

// StackSummary builds the per-stack summary for one side.
func (b *Battle) StackSummary(side hexgrid.Side) []log.StackSummary {
	var out []log.StackSummary
	for _, s := range b.Stacks {
		if s.Side == side {
			out = append(out, log.StackSummary{ID: s.Creature.ID, Name: s.Creature.Name, Qty: s.Count(), HP: s.AvailableHealth(), Pos: int(s.Position)})
		}
	}
	return out
}

func (b *Battle) aliveCount(side hexgrid.Side) int {
	n := 0
	for _, s := range b.Stacks {
		if s.Side == side && s.Alive() {
			n += s.Count()
		}
	}
	return n
}

// Snapshot emits a per-round snapshot event (type "snapshot") with every
// alive stack's qty/HP/position and the per-side totals. phase is "start"
// (before round 1) or "round" (after the round ended).
func (b *Battle) Snapshot(phase string) {
	if b.Log == nil {
		return
	}
	aliveA, aliveB, hpA, hpB := 0, 0, 0, 0
	var stacks []log.StackSnapshot
	for _, s := range b.Stacks {
		if !s.Alive() {
			continue
		}
		side := "A"
		if s.Side == hexgrid.SideDefender {
			side = "B"
		}
		stacks = append(stacks, log.StackSnapshot{Side: side, Slot: s.Slot, Name: s.Creature.Key,
			Qty: s.Count(), HP: s.AvailableHealth(), MaxHP: s.MaxHealth, Pos: int(s.Position), FirstHP: s.FirstHPLeft()})
		if side == "A" {
			aliveA += s.Count()
			hpA += s.AvailableHealth()
		} else {
			aliveB += s.Count()
			hpB += s.AvailableHealth()
		}
	}
	a, bb, ha, hb := aliveA, aliveB, hpA, hpB
	b.Log.Emit(log.Event{Round: b.Round, Type: log.TypeSnapshot, Phase: phase,
		SnapA: &a, SnapB: &bb, TotalHPA: &ha, TotalHPB: &hb, Stacks: stacks})
}

// Run executes the round loop until a side dies or max_rounds is reached.
func (b *Battle) Run() Result {
	att := hexgrid.SideAttacker
	def := hexgrid.SideDefender
	b.Round = 0
	if b.Trace {
		b.Log.Emit(log.Event{Round: 0, Type: log.TypeBattleStart})
		b.Snapshot("start")
	}
	if b.Observe != nil {
		b.Observe(b, "start")
	}
	for b.Round < b.MaxRounds && len(b.Alive(&att)) > 0 && len(b.Alive(&def)) > 0 {
		b.Round++
		b.Log.Emit(log.Event{Round: b.Round, Type: log.TypeRoundStart})
		for _, s := range b.Stacks {
			s.ResetRound()
		}
		var waiting []*Stack
		queue := b.TurnOrder()
		acted := map[int]bool{}
		for len(queue) > 0 && len(b.Alive(&att)) > 0 && len(b.Alive(&def)) > 0 {
			stack := queue[0]
			queue = queue[1:]
			if !stack.Alive() || acted[stack.UnitID] {
				continue
			}
			stack.ClearDefend()
			a := b.ChooseAction(stack)
			b.Act(stack, a, b.Round)
			if a.Type == "wait" {
				stack.Waited = true
				waiting = append(waiting, stack)
			} else {
				acted[stack.UnitID] = true
			}
			if len(queue) == 0 && len(waiting) > 0 {
				queue = waiting
				waiting = nil
			}
		}
		b.Log.Emit(log.Event{Round: b.Round, Type: log.TypeRoundEnd})
		if b.Trace {
			b.Snapshot("round")
		}
		if b.Observe != nil {
			b.Observe(b, "round")
		}
	}
	a := b.aliveCount(att)
	bb := b.aliveCount(def)
	winner := "timeout"
	switch {
	case a > 0 && bb == 0:
		winner = "A"
	case bb > 0 && a == 0:
		winner = "B"
	case a == 0 && bb == 0:
		winner = "mutual"
	}
	res := Result{Winner: winner, Rounds: b.Round, AliveA: a, AliveB: bb,
		StacksA: b.StackSummary(att), StacksB: b.StackSummary(def)}
	b.Log.Emit(log.Event{Round: b.Round, Type: log.TypeResult, Winner: winner, Rounds: intPtr(b.Round),
		AliveA: intPtr(a), AliveB: intPtr(bb), StacksA: res.StacksA, StacksB: res.StacksB})
	return res
}
