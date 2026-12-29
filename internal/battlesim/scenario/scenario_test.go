package scenario

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/nickhuang99/gohe/internal/battlesim/battle"
	"github.com/nickhuang99/gohe/internal/battlesim/log"
)

func TestRunArchangelVsHalberdierJSON(t *testing.T) {
	data := []byte(`{"sideA":[[13,10]],"sideB":[[1,100]]}`)
	var buf bytes.Buffer
	out, _, err := Run(data, log.NewWriter(&buf), nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Winner != "A" || out.Rounds != 1 || out.AliveA != 10 || out.AliveB != 0 {
		t.Fatalf("out = %+v", out)
	}
	// result JSON keys match the Python CLI document
	doc, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(doc, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"winner", "rounds", "aliveA", "aliveB", "stacksA", "stacksB"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("result JSON missing %q: %s", k, doc)
		}
	}
	// JSONL carries the result as the final line
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	var last map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
		t.Fatal(err)
	}
	if last["type"] != "result" || last["winner"] != "A" {
		t.Fatalf("last event = %v", last)
	}
}

func TestRunByNameHeroSpellsAliases(t *testing.T) {
	data := []byte(`{
		"side_a": [["archangel", 10]],
		"side_b": [["Halberdier", 100]],
		"hero_a": {"attack": 0, "defense": 0},
		"spells_a": {"bless": "basic"},
		"formation_a": "tight",
		"max_rounds": 10
	}`)
	out, b, err := Run(data, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Winner != "A" || out.Rounds != 1 {
		t.Fatalf("out = %+v", out)
	}
	if !b.Stacks[0].Bonuses.AlwaysMaxPresent {
		t.Fatal("spells_a alias not applied")
	}
}

func TestInvalidScenario(t *testing.T) {
	if _, _, err := Run([]byte(`{"sideA":[],"sideB":[[1,1]]}`), nil, nil); err == nil {
		t.Fatal("empty sideA must error")
	}
	if _, _, err := Run([]byte(`{"sideA":[[999,1]],"sideB":[[1,1]]}`), nil, nil); err == nil {
		t.Fatal("unknown creature must error")
	}
	if _, _, err := Run([]byte(`{"sideA":[[1,0]],"sideB":[[1,1]]}`), nil, nil); err == nil {
		t.Fatal("zero quantity must error")
	}
	eight := `[[1,1],[1,1],[1,1],[1,1],[1,1],[1,1],[1,1],[1,1]]`
	if _, _, err := Run([]byte(`{"sideA":`+eight+`,"sideB":[[1,1]]}`), nil, nil); err == nil {
		t.Fatal("8 stacks must error")
	}
}

func TestObserveCallbackSeesStartAndRounds(t *testing.T) {
	var phases []string
	out, _, err := Run([]byte(`{"sideA":[[2,10]],"sideB":[[0,40]]}`), nil, func(b *battle.Battle, phase string) {
		phases = append(phases, phase)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(phases) != out.Rounds+1 || phases[0] != "start" {
		t.Fatalf("phases = %v rounds=%d", phases, out.Rounds)
	}
}

func TestScenarioFieldSize(t *testing.T) {
	out, b, err := Run([]byte(`{"sideA":[[13,10]],"sideB":[[1,100]],"width":9,"height":7}`), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Field.Width() != 9 || b.Field.Height() != 7 || out.Winner != "A" {
		t.Fatalf("9x7 scenario: %+v field=%dx%d", out, b.Field.Width(), b.Field.Height())
	}
	// snake_case alias
	_, b2, err := Run([]byte(`{"sideA":[[13,1]],"sideB":[[1,1]],"battlefield_width":9,"battlefield_height":7}`), nil, nil)
	if err != nil || b2.Field.Width() != 9 || b2.Field.Height() != 7 {
		t.Fatalf("alias geometry: %v %v", b2, err)
	}
	// cell_width carried to the battle
	_, b3, err := Run([]byte(`{"sideA":[[13,1]],"sideB":[[1,1]],"cell_width":6}`), nil, nil)
	if err != nil || b3.CellWidth != 6 {
		t.Fatalf("cell_width: %v %d", err, b3.CellWidth)
	}
	// illegal sizes are refused, never silently ignored
	for _, bad := range []string{
		`{"sideA":[[13,1]],"sideB":[[1,1]],"width":10,"height":7}`,
		`{"sideA":[[13,1]],"sideB":[[1,1]],"width":9,"height":2}`,
		`{"sideA":[[13,1]],"sideB":[[1,1]],"width":9999,"height":11}`,
		`{"sideA":[[13,1]],"sideB":[[1,1]],"width":-3,"height":7}`,
	} {
		if _, _, err := Run([]byte(bad), nil, nil); err == nil {
			t.Fatalf("invalid size accepted: %s", bad)
		}
	}
}

func TestComplexHeroScenarioAndTraceSnapshots(t *testing.T) {
	// Canonical hero block: 4 primary skills + 8 secondary skills + artifacts;
	// trace=true emits battle_start + per-round snapshot events.
	data := []byte(`{
		"sideA": [["marksman", 120], ["archMage", 90], ["halberdier", 200]],
		"sideB": [["marksman", 100], ["dreadKnight", 60], ["pikeman", 240]],
		"heroA": {"attack": 10, "defense": 8, "spellpower": 6, "knowledge": 5,
			"skills": {"offence": "expert", "archery": "advanced", "armorer": "basic",
			           "leadership": "expert", "luck": "expert", "pathfinding": "expert",
			           "tactics": "advanced", "earthMagic": "expert"},
			"artifacts": [{"name": "dragonScaleArmor", "slot": "TORSO"},
			              {"name": "ringOfTheWayfarer", "slot": "FEET"}]},
		"heroB": {"attack": 9, "defense": 9, "spellpower": 4, "knowledge": 4,
			"skills": {"offence": "advanced", "archery": "expert", "armorer": "expert"},
			"artifacts": [{"name": "ogresClubOfHavoc", "slot": "RIGHT_HAND"}]},
		"trace": true,
		"max_rounds": 60
	}`)
	var buf bytes.Buffer
	out, b, err := Run(data, log.NewWriter(&buf), nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Rounds < 1 || out.Winner == "" {
		t.Fatalf("out = %+v", out)
	}
	// hero bonuses applied: A attack 10 + 4 (dragonScaleArmor) = 14
	var a *battle.Stack
	for _, s := range b.Stacks {
		if s.Creature.Key == "marksman" && s.Side == 0 {
			a = s
		}
	}
	if a == nil {
		t.Fatal("marksman stack A missing")
	}
	if a.Bonuses.PrimaryAttack != 14 || a.Bonuses.PrimaryDefense != 12 || a.Bonuses.StacksSpeed != 1 {
		t.Fatalf("hero A bag = atk %d def %d spd %d", a.Bonuses.PrimaryAttack, a.Bonuses.PrimaryDefense, a.Bonuses.StacksSpeed)
	}
	if a.Bonuses.PctDamageBoostRanged != 25 || a.Bonuses.GeneralDamageReductionAll != 5 {
		t.Fatalf("hero A pcts = %d %d", a.Bonuses.PctDamageBoostRanged, a.Bonuses.GeneralDamageReductionAll)
	}
	// snapshots: 1 start + one per round
	var snaps []map[string]any
	for _, line := range strings.Split(strings.TrimRight(buf.String(), "\n"), "\n") {
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatal(err)
		}
		if ev["type"] == "snapshot" {
			snaps = append(snaps, ev)
		}
	}
	if len(snaps) != out.Rounds+1 {
		t.Fatalf("snapshots = %d want %d", len(snaps), out.Rounds+1)
	}
	if snaps[0]["phase"] != "start" || snaps[len(snaps)-1]["phase"] != "round" {
		t.Fatalf("snapshot phases = %v / %v", snaps[0]["phase"], snaps[len(snaps)-1]["phase"])
	}
	first := snaps[0]
	if int(first["snap_alive_a"].(float64)) != 410 || int(first["snap_alive_b"].(float64)) != 400 {
		t.Fatalf("start totals = %v / %v", first["snap_alive_a"], first["snap_alive_b"])
	}
	last := snaps[len(snaps)-1]
	if last["stacks"] == nil {
		t.Fatalf("snapshot missing stacks: %v", last)
	}
}

func TestInvalidHeroSkillIsRejected(t *testing.T) {
	_, _, err := Run([]byte(`{"sideA":[[1,1]],"sideB":[[1,1]],"heroA":{"skills":{"bogus":"expert"}}}`), nil, nil)
	if err == nil {
		t.Fatal("unknown hero skill accepted")
	}
}

// TestComplexDemoScenarioRuns pins the committed demo scenario
// (testdata/complex-demo.json): 2 ranged + 3 melee stacks per side, hundreds
// of units, two level-10+ heroes with 4 primary skills / 8 secondary skills /
// 5 artifacts each. The exact numbers are the demo's golden (devdoc/battlesim-demo.md).
func TestComplexDemoScenarioRuns(t *testing.T) {
	data, err := os.ReadFile("testdata/complex-demo.json")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	out, b, err := Run(data, log.NewWriter(&buf), nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Winner != "A" || out.Rounds != 6 || out.AliveA != 228 || out.AliveB != 0 {
		t.Fatalf("demo result = winner %s rounds %d aliveA %d aliveB %d (want A/6/228/0)", out.Winner, out.Rounds, out.AliveA, out.AliveB)
	}
	// Hero A: attack 10 + artifacts (swordOfJudgement 5, helmOfHeavenlyEnlightenment 6,
	// armorOfWonder 1, sandalsOfTheSaint 2) = 24; defense 9 + 5 + shieldOfTheDamned 6
	// + helm 6 + armor 1 + sandals 2 = 29; speed 0 (no STACKS_SPEED artifact on hero A).
	// Skills: offence expert 30, archery expert 50, armorer advanced 10.
	var mk *battle.Stack
	for _, s := range b.Stacks {
		if s.Creature.Key == "marksman" && s.Side == 0 {
			mk = s
		}
	}
	if mk == nil {
		t.Fatal("marksman stack A missing")
	}
	if mk.Bonuses.PrimaryAttack != 24 || mk.Bonuses.PrimaryDefense != 29 || mk.Bonuses.StacksSpeed != 0 {
		t.Fatalf("hero A bag atk=%d def=%d spd=%d", mk.Bonuses.PrimaryAttack, mk.Bonuses.PrimaryDefense, mk.Bonuses.StacksSpeed)
	}
	if mk.Bonuses.PctDamageBoostMelee != 30 || mk.Bonuses.PctDamageBoostRanged != 50 || mk.Bonuses.GeneralDamageReductionAll != 10 {
		t.Fatalf("hero A skills melee=%d ranged=%d reduction=%d",
			mk.Bonuses.PctDamageBoostMelee, mk.Bonuses.PctDamageBoostRanged, mk.Bonuses.GeneralDamageReductionAll)
	}
	// Trace snapshots: 1 start + one per round, and the first snapshot is the full 10-stack opening.
	snaps := 0
	for _, line := range strings.Split(strings.TrimRight(buf.String(), "\n"), "\n") {
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatal(err)
		}
		if ev["type"] == "snapshot" {
			snaps++
			if snaps == 1 && int(ev["snap_alive_a"].(float64)) != 790 {
				t.Fatalf("opening alive A = %v want 790", ev["snap_alive_a"])
			}
		}
	}
	if snaps != out.Rounds+1 {
		t.Fatalf("snapshots = %d want %d", snaps, out.Rounds+1)
	}
}
