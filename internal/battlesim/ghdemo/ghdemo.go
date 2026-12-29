// Package ghdemo is the GH R6 end-to-end demo: one real .h3m map is turned
// into a playable 19x33 tactical battle and back into a deterministic
// 19x33 ASCII grid plus a one-line result.
//
// The chain is:
//
//	.h3m  -->  h3m.Open  -->  ComputeBlocked + CenterFrame (19x33 around a hero)
//	      -->  sideA = the hero's 7 carried stacks (creature ids from
//	                 properties.creatures[] mapped onto the damage creature table)
//	      -->  sideB = the nearest MONSTER object on the same map level
//	      -->  scenario JSON (frame as blocked rows + sideA/sideB) -> scenario.Run
//	      -->  19x33 ASCII (framing mask with '#' obstacles + 'H' hero cell)
//	          and the result line winner=... rounds=... aliveA=... aliveB=...
//
// Everything here is deterministic: the same map + hero produces the same
// bytes on every run (see gh_demo_test.go TestGHDemoDeterministic).
package ghdemo

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/nickhuang99/gohe/internal/battlesim/h3m"
	"github.com/nickhuang99/gohe/internal/battlesim/log"
	"github.com/nickhuang99/gohe/internal/battlesim/scenario"
)

// FrameW, FrameH are the GH frame dimensions (W must be odd for hexgrid).
const (
	FrameW = 19
	FrameH = 33
)

// StackSpec is one (creature, quantity) entry carried by the hero.
type StackSpec struct {
	CreatureID int
	Quantity   int
}

// Monster is the chosen sideB: the nearest MONSTER object on the hero's level.
type Monster struct {
	ObjectIndex int
	X, Y, Z     int
	Subclass    uint32
	AbsodID     uint32
	Quantity    int
	Def         string
	Distance    int // Manhattan distance from the hero on the same level
}

// Demo is the fully resolved input for the one battle this package plays.
type Demo struct {
	MapPath string
	Hero    h3m.Hero
	Frame   *h3m.Frame
	SideA   []StackSpec
	SideB   StackSpec
	Monster Monster
}

// Result is the played battle's numbers plus the framing mask.
type Result struct {
	Winner  string `json:"winner"`
	Rounds  int    `json:"rounds"`
	AliveA  int    `json:"aliveA"`
	AliveB  int    `json:"aliveB"`
	FrameX0 int    `json:"frame_x0"`
	FrameY0 int    `json:"frame_y0"`
	Free    int    `json:"free"`
	Blocked int    `json:"blocked"`
	Reach   int    `json:"reach"`
}

// ClosedStacks drops empty (-1 type or 0 quantity) army slots, keeping the
// hero's original slot order. A hero with no carried creatures yields an
// error (there is no sideA to fight with).
func ClosedStacks(h *h3m.Hero) ([]StackSpec, error) {
	var out []StackSpec
	for _, c := range h.Creatures {
		if c.Type < 0 || c.Quantity <= 0 {
			continue
		}
		out = append(out, StackSpec{CreatureID: int(c.Type), Quantity: int(c.Quantity)})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("hero (%d,%d,z%d) carries no creatures", h.X, h.Y, h.Z)
	}
	if len(out) > 7 {
		return nil, fmt.Errorf("hero (%d,%d,z%d) carries %d stacks (max 7)", h.X, h.Y, h.Z, len(out))
	}
	return out, nil
}

// NearestMonster returns the MONSTER object (o.Monster != nil, Quantity > 0)
// on the hero's level with the smallest Manhattan distance to the hero.
// Ties break by the smaller object index (deterministic).
func NearestMonster(m *h3m.Map, h *h3m.Hero) (Monster, error) {
	best := -1
	bestDist := 1 << 30
	for i := range m.Objects {
		o := &m.Objects[i]
		if o.Monster == nil || o.Monster.Quantity == 0 || o.Z != h.Z {
			continue
		}
		dx, dy := o.X-h.X, o.Y-h.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if d := dx + dy; d < bestDist {
			best, bestDist = i, d
		}
	}
	if best < 0 {
		return Monster{}, fmt.Errorf("no MONSTER object on level %d", h.Z)
	}
	o := m.Objects[best]
	return Monster{
		ObjectIndex: best, X: o.X, Y: o.Y, Z: o.Z,
		Subclass: o.Subclass, AbsodID: o.Monster.AbsodID,
		Quantity: int(o.Monster.Quantity), Def: o.Def, Distance: bestDist,
	}, nil
}

// FindHero picks the hero the demo plays: the first HERO object (map order)
// that carries at least one creature and has a MONSTER on the same level.
// The hero list is already map-ordered (deterministic).
func FindHero(m *h3m.Map) (*h3m.Hero, error) {
	for i := range m.Heroes {
		h := &m.Heroes[i]
		if _, err := ClosedStacks(h); err != nil {
			continue
		}
		if _, err := NearestMonster(m, h); err != nil {
			continue
		}
		return h, nil
	}
	return nil, fmt.Errorf("no hero with carried creatures and a same-level MONSTER")
}

// Prepare resolves the demo input from a parsed map. heroSel, when non-nil,
// overrides FindHero (x,y,z coordinates).
func Prepare(m *h3m.Map, mapPath string, heroSel *[3]int) (*Demo, error) {
	var h *h3m.Hero
	if heroSel != nil {
		for i := range m.Heroes {
			c := &m.Heroes[i]
			if c.X == heroSel[0] && c.Y == heroSel[1] && c.Z == heroSel[2] {
				h = c
				break
			}
		}
		if h == nil {
			return nil, fmt.Errorf("no HERO object at (%d,%d,z%d)", heroSel[0], heroSel[1], heroSel[2])
		}
	} else {
		var err error
		h, err = FindHero(m)
		if err != nil {
			return nil, err
		}
	}
	sideA, err := ClosedStacks(h)
	if err != nil {
		return nil, err
	}
	mon, err := NearestMonster(m, h)
	if err != nil {
		return nil, err
	}
	blocked := h3m.ComputeBlocked(m)
	frame, err := h3m.CenterFrame(m, blocked, h.X, h.Y, h.Z, FrameW, FrameH)
	if err != nil {
		return nil, err
	}
	return &Demo{
		MapPath: mapPath,
		Hero:    *h,
		Frame:   frame,
		SideA:   sideA,
		SideB:   StackSpec{CreatureID: int(mon.Subclass), Quantity: mon.Quantity},
		Monster: mon,
	}, nil
}

// ScenarioDocument builds the scenario JSON bytes fed to scenario.Run: the
// frame's blocked rows as the frame, sideA the hero's stacks and sideB the
// monster's stack, maximum 60 rounds.
func (d *Demo) ScenarioDocument() ([]byte, error) {
	doc := map[string]any{
		"sideA":      sideAJSON(d.SideA),
		"sideB":      [][]any{{fmt.Sprint(d.SideB.CreatureID), d.SideB.Quantity}},
		"frame":      d.Frame.ScenarioFrameDocument(),
		"formationA": "loose",
		"formationB": "loose",
		"max_rounds": 60,
	}
	b, err := json.MarshalIndent(doc, "", " ")
	if err != nil {
		return nil, fmt.Errorf("scenario JSON: %w", err)
	}
	return append(b, '\n'), nil
}

func sideAJSON(stacks []StackSpec) [][]any {
	out := make([][]any, 0, len(stacks))
	for _, s := range stacks {
		out = append(out, []any{fmt.Sprint(s.CreatureID), s.Quantity})
	}
	return out
}

// Run plays the demo battle and returns its result numbers (from
// scenario.Run) plus the framing numbers (from d.Frame).
func (d *Demo) Run() (*Result, error) {
	data, err := d.ScenarioDocument()
	if err != nil {
		return nil, err
	}
	out, _, err := scenario.Run(data, log.NewWriter(nil), nil)
	if err != nil {
		return nil, err
	}
	return &Result{
		Winner: out.Winner, Rounds: out.Rounds, AliveA: out.AliveA, AliveB: out.AliveB,
		FrameX0: d.Frame.X0, FrameY0: d.Frame.Y0,
		Free: d.Frame.Free(), Blocked: d.Frame.BlockedCount(), Reach: d.Frame.Reach(),
	}, nil
}

// ASCII renders the 19x33 framing mask: '#' = blocked (obstacle), 'H' = the
// hero's cell, '.' = free. This is d.Frame.Rows() (the GH R4 mask), not the
// battle console diagram.
func (d *Demo) ASCII() string {
	var b bytes.Buffer
	for _, row := range d.Frame.Rows() {
		b.WriteString(row)
		b.WriteByte('\n')
	}
	return b.String()
}

// ResultLine formats the one-line result:
// "winner=A rounds=6 aliveA=228 aliveB=0".
func (r *Result) ResultLine() string {
	return fmt.Sprintf("winner=%s rounds=%d aliveA=%d aliveB=%d", r.Winner, r.Rounds, r.AliveA, r.AliveB)
}

// Output is the full deterministic demo output: the 19x33 ASCII grid, the
// result line, and a small header naming the map/hero/frame origin.
type Output struct {
	ASCII      string `json:"ascii"`
	ResultLine string `json:"result_line"`
	Map        string `json:"map"`
	Hero       string `json:"hero"`
	Frame      string `json:"frame"`
	SideA      string `json:"sideA"`
	SideB      string `json:"sideB"`
}

// Play runs Prepare + Run + renders the Output from a .h3m path.
func Play(mapPath string, heroSel *[3]int) (*Output, error) {
	m, err := h3m.Open(mapPath)
	if err != nil {
		return nil, err
	}
	d, err := Prepare(m, mapPath, heroSel)
	if err != nil {
		return nil, err
	}
	res, err := d.Run()
	if err != nil {
		return nil, err
	}
	return &Output{
		ASCII:      d.ASCII(),
		ResultLine: res.ResultLine(),
		Map:        fmt.Sprintf("%s (%dx%d, levels=%d, objects=%d, heroes=%d)", m.Name, m.Size, m.Size, m.Levels, len(m.Objects), len(m.Heroes)),
		Hero:       fmt.Sprintf("(%d,%d,z%d) type=%d owner=%d tactics=%d", d.Hero.X, d.Hero.Y, d.Hero.Z, d.Hero.Type, d.Hero.Owner, d.Hero.TacticsLevel()),
		Frame:      fmt.Sprintf("x0=%d y0=%d %dx%d free=%d blocked=%d reach=%d", res.FrameX0, res.FrameY0, FrameW, FrameH, res.Free, res.Blocked, res.Reach),
		SideA:      stackLine(d.SideA),
		SideB:      fmt.Sprintf("monster obj#%d (%d,%d,z%d) creature=%d qty=%d dist=%d def=%s", d.Monster.ObjectIndex, d.Monster.X, d.Monster.Y, d.Monster.Z, d.SideB.CreatureID, d.SideB.Quantity, d.Monster.Distance, d.Monster.Def),
	}, nil
}

// Render writes the human-readable demo output (header + 19x33 ASCII +
// result line) — the exact bytes the reproducibility test pins.
func (o *Output) Render() string {
	var b bytes.Buffer
	fmt.Fprintf(&b, "map: %s\n", o.Map)
	fmt.Fprintf(&b, "hero: %s\n", o.Hero)
	fmt.Fprintf(&b, "frame: %s\n", o.Frame)
	fmt.Fprintf(&b, "sideA: %s\n", o.SideA)
	fmt.Fprintf(&b, "sideB: %s\n", o.SideB)
	b.WriteString(o.ASCII)
	fmt.Fprintf(&b, "result: %s\n", o.ResultLine)
	return b.String()
}

func stackLine(stacks []StackSpec) string {
	parts := make([]string, 0, len(stacks))
	for _, s := range stacks {
		parts = append(parts, fmt.Sprintf("%d:%d", s.CreatureID, s.Quantity))
	}
	return fmt.Sprint(parts)
}
