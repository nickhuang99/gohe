package battle

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/nickhuang99/gohe/internal/battlesim/damage"
	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
	"github.com/nickhuang99/gohe/internal/battlesim/log"
)

func runOpts(t *testing.T, opts Options, lw *log.Writer) (*Result, *Battle) {
	t.Helper()
	b, err := New(opts, lw)
	if err != nil {
		t.Fatal(err)
	}
	return &[]Result{b.Run()}[0], b
}

func TestMinimalRoundArchangelVsHalberdier(t *testing.T) {
	var buf bytes.Buffer
	lw := log.NewWriter(&buf)
	res, b := runOpts(t, Options{
		SideA:     []SideSlot{{"13", 10}},
		SideB:     []SideSlot{{"1", 100}},
		MaxRounds: 100,
	}, lw)
	if res.Winner != "A" || res.Rounds != 1 || res.AliveA != 10 || res.AliveB != 0 {
		t.Fatalf("result = %+v", res)
	}
	// positions: attacker 1-stack at 86, defender at 100; Archangel moved to 99
	if len(b.Stacks) != 2 || b.Stacks[0].Position != 99 || b.Stacks[1].Position != 100 {
		t.Fatalf("positions = %d %d", b.Stacks[0].Position, b.Stacks[1].Position)
	}
	if b.Stacks[0].Creature.Name != "Archangel" || b.Stacks[1].Creature.Name != "Halberdier" {
		t.Fatalf("stacks = %s / %s", b.Stacks[0].Creature.Name, b.Stacks[1].Creature.Name)
	}
	// the JSONL stream carries round_start, turn(melee), melee(1125), round_end, result
	var types []string
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("non-JSON line %q: %v", line, err)
		}
		types = append(types, ev["type"].(string))
		if ev["type"] == "melee" {
			if ev["damage_min"].(float64) != 1125 || ev["damage"].(float64) != 1000 {
				t.Fatalf("melee event = %v", ev)
			}
		}
	}
	want := []string{log.TypeRoundStart, log.TypeTurn, log.TypeMelee, log.TypeRoundEnd, log.TypeResult}
	if strings.Join(types, ",") != strings.Join(want, ",") {
		t.Fatalf("event types = %v want %v", types, want)
	}
}

func TestArcherVsPikemanMultiRound(t *testing.T) {
	// 10 Archer vs 40 Pikeman: the archers shoot, the pikemen close in and win
	// (golden from tools/vcmi_quickbattle README: winner B, 5 rounds, 0/30).
	res, _ := runOpts(t, Options{
		SideA:     []SideSlot{{"2", 10}},
		SideB:     []SideSlot{{"0", 40}},
		MaxRounds: 100,
	}, nil)
	if res.Winner != "B" || res.Rounds != 5 || res.AliveA != 0 || res.AliveB != 30 {
		t.Fatalf("result = %+v", res)
	}
}

func TestTitanVsBlackDragonHate(t *testing.T) {
	// 20 Titan vs 20 Black Dragon with default hate (VCMI default): B, 7 rounds, 0/1.
	res, _ := runOpts(t, Options{
		SideA:     []SideSlot{{"41", 20}},
		SideB:     []SideSlot{{"83", 20}},
		MaxRounds: 100,
	}, nil)
	if res.Winner != "B" || res.Rounds != 7 || res.AliveA != 0 || res.AliveB != 1 {
		t.Fatalf("result = %+v", res)
	}
}

func TestDefendAndWaitTurnOrder(t *testing.T) {
	// 1 Centaur (speed 6) vs 1 Halberdier (speed 5): order A then B.
	b, err := New(Options{SideA: []SideSlot{{"14", 1}}, SideB: []SideSlot{{"1", 1}}, MaxRounds: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	order := b.TurnOrder()
	if len(order) != 2 || order[0].Creature.Name != "Centaur" || order[1].Creature.Name != "Halberdier" {
		t.Fatalf("turn order = %v", order)
	}
	// Defend gives +20% defense (min +1)
	hb := b.Stacks[1]
	before := hb.Bonuses.PrimaryDefense
	hb.ApplyDefend()
	if hb.Bonuses.PrimaryDefense <= before {
		t.Fatalf("defend bonus not applied: %d -> %d", before, hb.Bonuses.PrimaryDefense)
	}
	hb.ClearDefend()
	if hb.Bonuses.PrimaryDefense != before {
		t.Fatalf("clear defend: %d want %d", hb.Bonuses.PrimaryDefense, before)
	}
	if hb.RetaliationsLeft != 1 {
		t.Fatalf("retaliations = %d", hb.RetaliationsLeft)
	}
}

func TestHeroAndSpellsApply(t *testing.T) {
	opts := Options{
		SideA:   []SideSlot{{"13", 1}},
		SideB:   []SideSlot{{"1", 1}},
		HeroA:   &damage.Hero{Attack: 5},
		SpellsA: map[string]string{"bless": "basic"},
	}
	b, err := New(opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := b.Stacks[0]
	if a.Bonuses.PrimaryAttack != 5 || !a.Bonuses.AlwaysMaxPresent {
		t.Fatalf("hero/spells not applied: %+v", a.Bonuses)
	}
}

func TestReachableAndMelee(t *testing.T) {
	b, err := New(Options{SideA: []SideSlot{{"13", 10}}, SideB: []SideSlot{{"1", 100}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	aa := b.Stacks[0]
	hb := b.Stacks[1]
	dist, avail := b.ReachableHexes(aa)
	if dist[hb.Position] < hexgrid.InfiniteDist/2 {
		t.Fatalf("enemy hex must be blocked, dist=%d", dist[hb.Position])
	}
	// Archangel is fast enough to reach a melee position in one turn
	found := false
	for _, h := range avail {
		if b.MeleeFrom(aa, h, hb) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no reachable melee hex for 10 Archangel vs Halberdier")
	}
	// double-wide: Archangel covers 2 hexes; moving to 99 leaves 98+99
	aa.Position = 99
	if len(aa.Hexes(aa.Position)) != 2 {
		t.Fatalf("double-wide hexes = %v", aa.Hexes(aa.Position))
	}
}

func TestEventsCarryFactorBreakdown(t *testing.T) {
	var buf bytes.Buffer
	lw := log.NewWriter(&buf)
	_, _ = runOpts(t, Options{SideA: []SideSlot{{"13", 10}}, SideB: []SideSlot{{"1", 100}}}, lw)
	var melee struct {
		Factors *log.Factors `json:"factors"`
		Damage  int          `json:"damage"`
	}
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			t.Fatalf("event line not JSON: %v: %s", err, line)
		}
		if string(raw["type"]) == `"melee"` {
			if err := json.Unmarshal([]byte(line), &melee); err != nil {
				t.Fatalf("melee event not JSON: %v: %s", err, line)
			}
		}
	}
	if melee.Factors == nil {
		t.Fatal("melee event missing factors")
	}
	if len(melee.Factors.Attack) != 11 || len(melee.Factors.Defense) != 11 {
		t.Fatalf("factor counts = %d/%d", len(melee.Factors.Attack), len(melee.Factors.Defense))
	}
	if melee.Factors.AttackTotal != 2.25 || melee.Factors.DefenseTotal != 1.0 {
		t.Fatalf("totals = %v x %v", melee.Factors.AttackTotal, melee.Factors.DefenseTotal)
	}
	if melee.Damage != 1000 {
		t.Fatalf("applied damage = %d", melee.Damage)
	}
}

func TestDefaultFieldIs17x11(t *testing.T) {
	b, err := New(Options{SideA: []SideSlot{{"13", 10}}, SideB: []SideSlot{{"1", 100}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Field != hexgrid.DefaultField || !b.Field.IsDefault() {
		t.Fatalf("nil Field must bind the VCMI 17x11 default")
	}
	if b.Stacks[0].Position != 86 || b.Stacks[1].Position != 100 {
		t.Fatalf("default positions = %d/%d want 86/100", b.Stacks[0].Position, b.Stacks[1].Position)
	}
}

func TestBattleOn9x7Field(t *testing.T) {
	field, err := hexgrid.NewField(hexgrid.Geometry{Width: 9, Height: 7})
	if err != nil {
		t.Fatal(err)
	}
	res, b := runOpts(t, Options{
		SideA: []SideSlot{{"13", 10}},
		SideB: []SideSlot{{"1", 100}},
		Field: field,
	}, nil)
	if res.Winner != "A" || res.AliveB != 0 || res.AliveA != 10 {
		t.Fatalf("9x7 result = %+v", res)
	}
	if b.Stacks[0].Position < 0 || b.Stacks[0].Position >= hexgrid.Hex(field.Size()) {
		t.Fatalf("attacker position %d out of 9x7 field", b.Stacks[0].Position)
	}
	if b.Stacks[1].Position < 0 || b.Stacks[1].Position >= hexgrid.Hex(field.Size()) {
		t.Fatalf("defender position %d out of 9x7 field", b.Stacks[1].Position)
	}
}

func TestBattle9x7MultiRound(t *testing.T) {
	field, err := hexgrid.NewField(hexgrid.Geometry{Width: 9, Height: 7})
	if err != nil {
		t.Fatal(err)
	}
	res, _ := runOpts(t, Options{
		SideA: []SideSlot{{"2", 10}},
		SideB: []SideSlot{{"0", 40}},
		Field: field,
	}, nil)
	if res.Winner != "A" && res.Winner != "B" && res.Winner != "timeout" && res.Winner != "mutual" {
		t.Fatalf("unexpected winner %q", res.Winner)
	}
	if res.Rounds < 1 || res.Rounds > 100 {
		t.Fatalf("rounds = %d", res.Rounds)
	}
}

func TestEvaluateAttackRetaliationUsesUndamagedTarget(t *testing.T) {
	// Golden from the Python port (tools/vcmi_quickbattle) on the scenario
	// sideA [[cavalier,6],[archer,8]] vs sideB [[blackKnight,6],[wight,14],[skeleton,22]]
	// at the start of round 4: 2 cavaliers (hp 101, first_hp 1) at hex 44
	// evaluating a melee attack on 9 wights (hp 145, first_hp 1) at hex 45
	// from hex 44 (in place). AttackPossibility.cpp takes the retaliation
	// estimate from the ORIGINAL stacks, not the post-damage hypothetical
	// state; the Python port returns 11.7387 (h=64) / 11.0617 (h=44).
	// Pre-fix Go used the damaged clone (first_hp 1 → 9 wights had 12..20
	// retaliation instead of 21..36) and returned -4.629 instead of 11.0617.
	opts := Options{
		SideA:     []SideSlot{{"cavalier", 6}, {"archer", 8}},
		SideB:     []SideSlot{{"blackKnight", 6}, {"wight", 14}, {"skeleton", 22}},
		MaxRounds: 3,
	}
	b, err := New(opts, log.NewWriter(nil))
	if err != nil {
		t.Fatal(err)
	}
	b.Run()
	var cav, wight *Stack
	for _, s := range b.Stacks {
		if s.Alive() && s.Creature.Key == "cavalier" {
			cav = s
		}
		if s.Alive() && s.Creature.Key == "wight" {
			wight = s
		}
	}
	if cav == nil || wight == nil {
		t.Fatalf("missing stacks after 3 rounds: cav=%v wight=%v", cav, wight)
	}
	// force the exact state of round-4 start (Python replay at round 4)
	// cav: pos 44 qty 2 hp 101; wight: pos 45 qty 9 hp 145
	if cav.Count() != 2 || cav.AvailableHealth() != 101 || cav.Position != 44 {
		t.Fatalf("cav state = qty %d hp %d pos %d", cav.Count(), cav.AvailableHealth(), cav.Position)
	}
	if wight.Count() != 9 || wight.AvailableHealth() != 145 || wight.Position != 45 {
		t.Fatalf("wight state = qty %d hp %d pos %d", wight.Count(), wight.AvailableHealth(), wight.Position)
	}
	val, dealt := b.evaluateAttack(cav, wight, false, hexgrid.Hex(44), 0)
	if dealt != 56 {
		t.Fatalf("dealt = %d want 56", dealt)
	}
	if val < 11.06 || val > 11.07 {
		t.Fatalf("value = %.6f want 11.0617 (retaliation from the undamaged target)", val)
	}
}

// TestObstacleReducesReachableHexes is the GH R1 minimal regression: on the
// default 17x11 field, one obstacle next to the attacker's 1-stack (hex 86,
// halberdier speed 4) removes reachable hexes and the obstacle is never a
// reachable destination. The obstacle-free run is unchanged.
func TestObstacleReducesReachableHexes(t *testing.T) {
	opts := Options{
		SideA:     []SideSlot{{"1", 10}},
		SideB:     []SideSlot{{"1", 10}},
		MaxRounds: 1,
	}
	b0, err := New(opts, log.NewWriter(nil))
	if err != nil {
		t.Fatal(err)
	}
	_, avail0 := b0.ReachableHexes(b0.Stacks[0])
	if len(avail0) == 0 {
		t.Fatal("no reachable hexes without obstacles")
	}

	// hex 103 = hex 86 + Right (17): adjacent to the attacker's starting hex
	obstacle := hexgrid.Hex(103)
	opts.Obstacles = []hexgrid.Hex{obstacle}
	b1, err := New(opts, log.NewWriter(nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(b1.Obstacles) != 1 || b1.Obstacles[0] != obstacle {
		t.Fatalf("battle obstacles = %v", b1.Obstacles)
	}
	_, avail1 := b1.ReachableHexes(b1.Stacks[0])
	if len(avail1) >= len(avail0) {
		t.Fatalf("obstacle did not reduce reachable hexes: with=%d without=%d", len(avail1), len(avail0))
	}
	for _, h := range avail1 {
		if h == obstacle {
			t.Fatalf("obstacle hex %d is in the reachable set", int(obstacle))
		}
	}
	// without the obstacle option the reachable set is exactly the old one
	if len(avail0) == 0 || b0.Obstacles != nil {
		t.Fatalf("obstacle-free battle must carry no obstacles: %v", b0.Obstacles)
	}
}

// TestObstacleFiltersStartingPlacement: a stack whose default layout slot is
// an obstacle gets a free hex instead; no stack starts on an obstacle.
func TestObstacleFiltersStartingPlacement(t *testing.T) {
	// attacker 1-stack default slot = hex 86; defender 1-stack = 100.
	opts := Options{
		SideA:     []SideSlot{{"1", 10}},
		SideB:     []SideSlot{{"1", 10}},
		MaxRounds: 1,
		Obstacles: []hexgrid.Hex{86, 100},
	}
	b, err := New(opts, log.NewWriter(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range b.Stacks {
		for _, h := range s.Hexes(s.Position) {
			for _, ob := range b.Obstacles {
				if h == ob {
					t.Fatalf("stack side %d starts on obstacle hex %d", s.Side, int(ob))
				}
			}
		}
	}
	if b.Stacks[0].Position == 86 || b.Stacks[1].Position == 100 {
		t.Fatalf("positions not moved off obstacles: %d %d", b.Stacks[0].Position, b.Stacks[1].Position)
	}
}

// TestObstacleHexValidation: an out-of-range / negative / side-column hex is
// refused by New (never silently dropped).
func TestObstacleHexValidation(t *testing.T) {
	for _, bad := range []hexgrid.Hex{-1, 0, 16, 187, 999} {
		opts := Options{
			SideA:     []SideSlot{{"1", 10}},
			SideB:     []SideSlot{{"1", 10}},
			Obstacles: []hexgrid.Hex{bad},
		}
		if _, err := New(opts, log.NewWriter(nil)); err == nil {
			t.Fatalf("obstacle hex %d must be refused", int(bad))
		}
	}
}

// TestObstacleOnLargeField: the same obstacle plumbing works on a 19x33
// (GH frame) field — New/ReachableHexes/Run complete and no stack starts on an
// obstacle.
func TestObstacleOnLargeField(t *testing.T) {
	f, err := hexgrid.NewField(hexgrid.Geometry{Width: 19, Height: 33})
	if err != nil {
		t.Fatal(err)
	}
	// attacker anchor (x=1, mid row 16) and a hex next to it
	anchor, _ := f.XYToHex(1, 16)
	side, ok := f.MoveInDirection(anchor, hexgrid.Right, false)
	if !ok {
		t.Fatal("anchor+Right invalid")
	}
	res, b := runOpts(t, Options{
		SideA:     []SideSlot{{"13", 10}},
		SideB:     []SideSlot{{"1", 100}},
		MaxRounds: 100,
		Field:     f,
		Obstacles: []hexgrid.Hex{side},
	}, nil)
	if b.Field.Size() != 19*33 {
		t.Fatalf("field size = %d", b.Field.Size())
	}
	if len(b.Obstacles) != 1 || b.Obstacles[0] != side {
		t.Fatalf("obstacles = %v", b.Obstacles)
	}
	if res.Rounds < 1 {
		t.Fatalf("result = %+v", res)
	}
	for _, s := range b.Stacks {
		for _, h := range s.Hexes(s.Position) {
			if h == side {
				t.Fatalf("stack starts on obstacle %d", int(side))
			}
		}
	}
}

// TestNewErrorsWhenStacksExceedFreeHexes: battle.New propagates the
// PlaceStacks error (GH R1 follow-up) instead of silently placing a stack on
// Invalid or on an occupied hex.
func TestNewErrorsWhenStacksExceedFreeHexes(t *testing.T) {
	f, err := hexgrid.NewField(hexgrid.Geometry{Width: 5, Height: 3})
	if err != nil {
		t.Fatal(err)
	}
	var obstacles []hexgrid.Hex
	freeSeen := 0
	for i := 0; i < f.Size(); i++ {
		h := hexgrid.Hex(i)
		if !f.Available(h) {
			continue
		}
		if freeSeen < 1 {
			freeSeen++
			continue
		}
		obstacles = append(obstacles, h)
	}
	_, err = New(Options{
		SideA:     []SideSlot{{"1", 10}, {"1", 10}},
		SideB:     []SideSlot{{"1", 10}},
		Field:     f,
		Obstacles: obstacles,
	}, log.NewWriter(nil))
	if err == nil || !errors.Is(err, hexgrid.ErrNoFreeHex) {
		t.Fatalf("err = %v, want ErrNoFreeHex", err)
	}
}
