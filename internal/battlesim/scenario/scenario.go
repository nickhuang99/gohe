// Package scenario parses the headless scenario JSON (compatible with
// tools/vcmi_quickbattle/cli.py: sideA/sideB as [creature_id_or_name, qty]
// pairs, heroA/heroB, spellsA/spellsB, formationA/formationB, max_rounds;
// snake_case aliases are accepted too) and runs one battle, returning the
// result document.
package scenario

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/nickhuang99/gohe/internal/battlesim/battle"
	"github.com/nickhuang99/gohe/internal/battlesim/console"
	"github.com/nickhuang99/gohe/internal/battlesim/damage"
	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
	"github.com/nickhuang99/gohe/internal/battlesim/log"
)

// Spec is the raw scenario document.
type Spec struct {
	SideA       []json.RawMessage `json:"sideA"`
	SideB       []json.RawMessage `json:"sideB"`
	SideA2      []json.RawMessage `json:"side_a"`
	SideB2      []json.RawMessage `json:"side_b"`
	HeroA       *damage.Hero      `json:"heroA"`
	HeroB       *damage.Hero      `json:"heroB"`
	HeroA2      *damage.Hero      `json:"hero_a"`
	HeroB2      *damage.Hero      `json:"hero_b"`
	SpellsA     map[string]string `json:"spellsA"`
	SpellsB     map[string]string `json:"spellsB"`
	SpellsA2    map[string]string `json:"spells_a"`
	SpellsB2    map[string]string `json:"spells_b"`
	FormationA  string            `json:"formationA"`
	FormationB  string            `json:"formationB"`
	FormationA2 string            `json:"formation_a"`
	FormationB2 string            `json:"formation_b"`
	MaxRounds   int               `json:"max_rounds"`
	// Battlefield size (optional; omitted = 17x11 VCMI default).
	Width   int `json:"width,omitempty"`
	Height  int `json:"height,omitempty"`
	Width2  int `json:"battlefield_width,omitempty"`
	Height2 int `json:"battlefield_height,omitempty"`
	// Trace emits per-round snapshot events in the JSONL log.
	Trace bool `json:"trace"`
	// CellWidth is the console cell pitch (optional; 0 = default 4).
	CellWidth  int `json:"cell_width,omitempty"`
	CellWidth2 int `json:"cellwidth,omitempty"`
	// Frame is an optional strategic-map viewport (GH 取景框): its width and
	// height size the battlefield (unless width/height are given explicitly)
	// and its blocked cells become battle.Options.Obstacles. See Frame.
	Frame *Frame `json:"frame,omitempty"`
}

// ParseSpec decodes scenario JSON bytes.
func ParseSpec(data []byte) (*Spec, error) {
	var s Spec
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("scenario JSON: %w", err)
	}
	return &s, nil
}

// Options converts a Spec into battle.Options.
func (s *Spec) Options() (battle.Options, error) {
	pick := func(a, b []json.RawMessage) []json.RawMessage {
		if len(a) > 0 {
			return a
		}
		return b
	}
	sa, err := parseSide(pick(s.SideA, s.SideA2))
	if err != nil {
		return battle.Options{}, fmt.Errorf("sideA: %w", err)
	}
	sb, err := parseSide(pick(s.SideB, s.SideB2))
	if err != nil {
		return battle.Options{}, fmt.Errorf("sideB: %w", err)
	}
	if len(sa) == 0 || len(sb) == 0 {
		return battle.Options{}, errors.New("input JSON must contain non-empty sideA and sideB")
	}
	if len(sa) > 7 || len(sb) > 7 {
		return battle.Options{}, errors.New("each side holds at most 7 stacks")
	}
	geom := hexgrid.Geometry{
		Width:  firstInt(s.Width, s.Width2),
		Height: firstInt(s.Height, s.Height2),
	}
	var obstacles []hexgrid.Hex
	if s.Frame != nil {
		if s.Frame.Width <= 0 || s.Frame.Height <= 0 {
			return battle.Options{}, fmt.Errorf("frame: width=%d height=%d must be positive", s.Frame.Width, s.Frame.Height)
		}
		if geom.Width != 0 && geom.Width != s.Frame.Width {
			return battle.Options{}, fmt.Errorf("frame: width %d conflicts with battlefield width %d", s.Frame.Width, geom.Width)
		}
		if geom.Height != 0 && geom.Height != s.Frame.Height {
			return battle.Options{}, fmt.Errorf("frame: height %d conflicts with battlefield height %d", s.Frame.Height, geom.Height)
		}
		geom.Width, geom.Height = s.Frame.Width, s.Frame.Height
		obs, oerr := s.Frame.Obstacles()
		if oerr != nil {
			return battle.Options{}, oerr
		}
		obstacles = obs
	}
	field, ferr := hexgrid.NewField(geom)
	if ferr != nil {
		return battle.Options{}, fmt.Errorf("battlefield: %w", ferr)
	}
	cellWidth := firstInt(s.CellWidth, s.CellWidth2)
	if cellWidth != 0 && (cellWidth < console.MinCellWidth || cellWidth > console.MaxCellWidth) {
		return battle.Options{}, fmt.Errorf("cell_width %d must be in %d..%d", cellWidth, console.MinCellWidth, console.MaxCellWidth)
	}
	o := battle.Options{
		SideA: sa, SideB: sb,
		HeroA:      firstHero(s.HeroA, s.HeroA2),
		HeroB:      firstHero(s.HeroB, s.HeroB2),
		SpellsA:    firstSpells(s.SpellsA, s.SpellsA2),
		SpellsB:    firstSpells(s.SpellsB, s.SpellsB2),
		FormationA: firstString(s.FormationA, s.FormationA2, "loose"),
		FormationB: firstString(s.FormationB, s.FormationB2, "loose"),
		MaxRounds:  s.MaxRounds,
		Field:      field,
		Obstacles:  obstacles,
		CellWidth:  cellWidth,
		Trace:      s.Trace,
	}
	if o.MaxRounds == 0 {
		o.MaxRounds = 100
	}
	if err := damage.ValidateHero(o.HeroA); err != nil {
		return battle.Options{}, fmt.Errorf("heroA: %w", err)
	}
	if err := damage.ValidateHero(o.HeroB); err != nil {
		return battle.Options{}, fmt.Errorf("heroB: %w", err)
	}
	return o, nil
}

func firstHero(a, b *damage.Hero) *damage.Hero {
	if a != nil {
		return a
	}
	return b
}

func firstSpells(a, b map[string]string) map[string]string {
	if a != nil {
		return a
	}
	return b
}

func firstInt(a, b int) int {
	if a != 0 {
		return a
	}
	return b
}

func firstString(a, b, def string) string {
	if a != "" {
		return a
	}
	if b != "" {
		return b
	}
	return def
}

// parseSide accepts [[id_or_name, qty], ...]; an entry may be [id_or_name, qty]
// with the id as a JSON number or string.
func parseSide(raw []json.RawMessage) ([]battle.SideSlot, error) {
	var out []battle.SideSlot
	for i, r := range raw {
		var pair []json.RawMessage
		if err := json.Unmarshal(r, &pair); err != nil || len(pair) != 2 {
			return nil, fmt.Errorf("entry %d: expected [creature, quantity]", i)
		}
		var cre string
		if err := json.Unmarshal(pair[0], &cre); err != nil {
			var num float64
			if err2 := json.Unmarshal(pair[0], &num); err2 != nil {
				return nil, fmt.Errorf("entry %d: creature must be an id or a name", i)
			}
			cre = strconv.Itoa(int(num))
		}
		var qty int
		if err := json.Unmarshal(pair[1], &qty); err != nil {
			var num float64
			if err2 := json.Unmarshal(pair[1], &num); err2 != nil {
				return nil, fmt.Errorf("entry %d: quantity must be an integer", i)
			}
			qty = int(num)
		}
		if qty <= 0 {
			return nil, fmt.Errorf("entry %d: quantity must be > 0", i)
		}
		out = append(out, battle.SideSlot{Creature: strings.TrimSpace(cre), Qty: qty})
	}
	return out, nil
}

// Output is the result JSON document (same top-level keys as the Python CLI:
// winner, rounds, aliveA, aliveB, stacksA, stacksB).
type Output struct {
	Winner  string             `json:"winner"`
	Rounds  int                `json:"rounds"`
	AliveA  int                `json:"aliveA"`
	AliveB  int                `json:"aliveB"`
	StacksA []log.StackSummary `json:"stacksA"`
	StacksB []log.StackSummary `json:"stacksB"`
	Events  []json.RawMessage  `json:"-"`
}

// Run executes a scenario; lw receives the JSONL events (may be nil for a
// discard sink). observe, when non-nil, is invoked on "start" and after each
// round for console snapshots.
func Run(data []byte, lw *log.Writer, observe func(b *battle.Battle, phase string)) (*Output, *battle.Battle, error) {
	spec, err := ParseSpec(data)
	if err != nil {
		return nil, nil, err
	}
	opts, err := spec.Options()
	if err != nil {
		return nil, nil, err
	}
	b, err := battle.New(opts, lw)
	if err != nil {
		return nil, nil, err
	}
	if observe != nil {
		b.Observe = func(bb *battle.Battle, phase string) {
			observe(bb, phase)
		}
	}
	res := b.Run()
	var events []json.RawMessage
	if lw != nil && lw.Err() != nil {
		return nil, b, fmt.Errorf("writing event log: %w", lw.Err())
	}
	if lw != nil {
		events = lw.Events()
	}
	return &Output{Winner: res.Winner, Rounds: res.Rounds, AliveA: res.AliveA, AliveB: res.AliveB,
		StacksA: res.StacksA, StacksB: res.StacksB, Events: events}, b, nil
}
