package h3m

import (
	"errors"
	"fmt"

	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

// This file implements the GH tactical-deployment (布阵) stage: how many
// columns a side may rearrange before the first round, and which cells of
// the 19x33 frame each of the 7 stacks is placed on.
//
// # tacticDistance — VCMI sources
//
//   - config/skills.json (VCMI, skill "tactics", index 19): the tactic bonus
//     BEFORE_BATTLE_REPOSITION / BEFORE_BATTLE_REPOSITION_BLOCK has value
//     basic = 2, advanced = 4, expert = 6. Verified by reading
//     /home/nick/workspace/vcmi-install/share/vcmi/config/skills.json lines
//     540-577 on 2026-12-29.
//   - lib/battle/BattleInfo.cpp:457 (VCMI): tacticDistance = 1 + the skill
//     difference of the side that may reposition (attacker's
//     battleRepositionHex minus the defender's block bonus, and vice versa).
//     No tactics skill on either side ⇒ tacticDistance = 0 (no deployment).
//   - lib/CBatteryInfoCallback.cpp:1532 isInTacticRange (as cited by the GH
//     study §5.2): attacker dest.x > 0 && dest.x <= dist; defender dest.x <
//     W-1 && dest.x >= W-1-dist, i.e. with the frame width W:
//
//     attacker: 1 <= x <= dist
//     defender: W-1-dist <= x <= W-2
//
// The edge columns x=0 and x=W-1 are the untraversable side columns
// (hexgrid.Available rejects them), so the deployment ranges never include
// them.
//
// # Placement rules
//
//   - A deployment cell must be a standable frame cell: hexgrid.Available
//     (not a side column), not blocked by an obstacle, not already taken by
//     an earlier stack.
//   - A double-wide creature (damage.Creature.DoubleWide) occupies hexgrid.
//     UnitHexes(pos, true, side) = {pos, pos-1} (attacker) / {pos, pos+1}
//     (defender); BOTH cells must satisfy the standable rule.
//   - When a layout slot is blocked or out of the deployment range, the
//     stack slides to the next free standable cell in the same side's
//     deployment zone (column-major, nearest to the default slot's anchor
//     column first); if the zone is completely full the placement is an
//     error (ErrNoDeploymentCell), never a silent overlap.

// ErrNoDeploymentCell is returned when a side's deployment zone cannot hold
// all requested stacks (blocked cells + double-wide second cells exhausted).
var ErrNoDeploymentCell = errors.New("no free deployment cell")

// ErrBadFrame is wrapped for a frame that cannot be a battlefield (bad
// size, hero cell outside the frame, side columns inconsistent).
var ErrBadFrame = errors.New("invalid frame")

// TacticsBonus returns the BEFORE_BATTLE_REPOSITION bonus of a Tactics
// skill level: 0 none → 0, 1 basic → 2, 2 advanced → 4, 3 expert → 6
// (VCMI config/skills.json:540-577).
func TacticsBonus(level int) int {
	switch level {
	case 1:
		return 2
	case 2:
		return 4
	case 3:
		return 6
	default:
		return 0
	}
}

// TacticDistance returns the deployment width of the side that may
// reposition: 1 + TacticsBonus(ownLevel) - TacticsBonus(otherLevel) when the
// own bonus is strictly greater than the other side's block bonus, else 0
// (VCMI BattleInfo.cpp:457: tacticsSkillDiffAttacker = own - block(other),
// tacticDistance = 1 + diff when diff > 0; the attacker is checked first,
// then the defender, then 0 — the both-sides branch is not modelled, see
// the GH study §5.2).
//
// The returned tacticDistance is the column count: 0 means the side cannot
// deploy; 1 means column x=1 only (attacker); basic (2 vs 0) → 3; advanced
// → 5; expert → 7.
func TacticDistance(ownLevel, otherLevel int) int {
	diff := TacticsBonus(ownLevel) - TacticsBonus(otherLevel)
	if diff <= 0 {
		return 0
	}
	return 1 + diff
}

// TacticRange returns the inclusive column bounds [loX, hiX] a side may
// deploy in on a frame of width W with tacticDistance dist (VCMI
// CBattleInfoCallback.cpp:1532 isInTacticRange):
//
//	attacker: [1, dist]           (clamped to W-2)
//	defender: [W-1-dist, W-2]     (clamped to 1)
//
// dist <= 0 or an empty range returns lo > hi (no deployable column).
func TacticRange(side hexgrid.Side, W, dist int) (lo, hi int) {
	if side == hexgrid.SideAttacker {
		lo, hi = 1, dist
		if hi > W-2 {
			hi = W - 2
		}
		if lo > hi {
			return 1, 0
		}
		return lo, hi
	}
	lo, hi = W-1-dist, W-2
	if lo < 1 {
		lo = 1
	}
	if lo > hi {
		return 1, 0
	}
	return lo, hi
}

// InTacticRange reports whether local frame column x is inside the side's
// deployment range (VCMI isInTacticRange).
func InTacticRange(side hexgrid.Side, W, dist, x int) bool {
	lo, hi := TacticRange(side, W, dist)
	return lo <= hi && x >= lo && x <= hi
}

// TacticSide mirrors VCMI BattleInfo.cpp:451-460: the attacker gets the
// deployment when its skill difference is positive; otherwise the defender
// does. Returns (side, tacticDistance, ok); ok=false when neither side can
// deploy (tacticDistance=0).
func TacticSide(attackerLevel, defenderLevel int) (hexgrid.Side, int, bool) {
	if d := TacticDistance(attackerLevel, defenderLevel); d > 0 {
		return hexgrid.SideAttacker, d, true
	}
	if d := TacticDistance(defenderLevel, attackerLevel); d > 0 {
		return hexgrid.SideDefender, d, true
	}
	return hexgrid.SideAttacker, 0, false
}

// Slot is one stack's deployment request.
type Slot struct {
	DoubleWide bool
}

// Deploy computes the deployment positions of a side's stacks inside frame
// f (a W x H frame whose blocked mask is f.Cells) at tacticDistance dist.
//
// The placement walks the frame's default layout slots (the first len(slots)
// entries of the side's loose layout on a W x H hexgrid field, i.e. the
// same anchor column convention as scaledLayouts: attacker x=1, defender
// W-2, middle row (H-1)/2). A slot is kept when its hex is inside the
// deployment range, standable (not blocked, not a side column, unused) and —
// for a double-wide stack — both UnitHexes cells are likewise free. A slot
// that fails any rule slides to the next free standable column-major cell
// inside the deployment range (row by row, left to right for the attacker;
// right to left for the defender so it stays near the defender's front).
//
// Positions returned are linear hex indices on the W x H field. A frame
// that is too small for the layout (W<5, even W, H<3) or a zone that cannot
// hold every stack returns an error wrapping ErrBadFrame / ErrNoDeploymentCell.
func Deploy(f *Frame, side hexgrid.Side, dist int, slots []Slot) ([]hexgrid.Hex, error) {
	if f == nil {
		return nil, fmt.Errorf("%w: nil frame", ErrBadFrame)
	}
	field, err := hexgrid.NewField(hexgrid.Geometry{Width: f.W, Height: f.H})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadFrame, err)
	}
	if len(slots) == 0 {
		return nil, nil
	}
	blocked := make(map[hexgrid.Hex]bool)
	for i, bl := range f.Cells {
		if bl {
			blocked[hexgrid.Hex(i)] = true
		}
	}
	used := make(map[hexgrid.Hex]bool)
	canPlace := func(pos hexgrid.Hex, dw bool) bool {
		if !field.Available(pos) {
			return false
		}
		for _, hx := range field.UnitHexes(pos, dw, side) {
			if !field.Available(hx) || blocked[hx] || used[hx] {
				return false
			}
			if !InTacticRange(side, f.W, dist, field.X(hx)) {
				return false
			}
		}
		return true
	}
	// Candidate cells inside the deployment zone, in the side's scan order.
	lo, hi := TacticRange(side, f.W, dist)
	var zone []hexgrid.Hex
	if lo <= hi {
		for y := 0; y < f.H; y++ {
			for x := 0; x < f.W; x++ {
				if x < lo || x > hi {
					continue
				}
				zone = append(zone, hexgrid.Hex(y*f.W+x))
			}
		}
	}
	// Default slots of the side on this field (loose layout).
	defaults := field.DefaultPositions(sideName(side), len(slots), hexgrid.FormationLoose)
	out := make([]hexgrid.Hex, len(slots))
	for i, sl := range slots {
		var pref *hexgrid.Hex
		if i < len(defaults) {
			h := defaults[i]
			pref = &h
		}
		if pref != nil && canPlace(*pref, sl.DoubleWide) {
			out[i] = *pref
			for _, hx := range field.UnitHexes(*pref, sl.DoubleWide, side) {
				used[hx] = true
			}
			continue
		}
		// Slide: the nearest free standable candidate, measured by hex
		// distance from the default slot (or the zone's anchor edge when the
		// slot has no default), ties broken by scan order.
		best := hexgrid.Invalid
		bestD := -1
		for _, cand := range zone {
			if !canPlace(cand, sl.DoubleWide) {
				continue
			}
			d := 0
			if pref != nil {
				d = field.Distance(*pref, cand)
			} else {
				row := int(cand) / f.W
				d = absInt(row - (f.H-1)/2)
			}
			if bestD < 0 || d < bestD {
				best, bestD = cand, d
			}
		}
		if best == hexgrid.Invalid {
			return nil, fmt.Errorf("%w: side %s slot %d (doubleWide=%v) cannot be placed in columns %d..%d of the %dx%d frame",
				ErrNoDeploymentCell, sideName(side), i, sl.DoubleWide, lo, hi, f.W, f.H)
		}
		out[i] = best
		for _, hx := range field.UnitHexes(best, sl.DoubleWide, side) {
			used[hx] = true
		}
	}
	return out, nil
}

func sideName(side hexgrid.Side) string {
	if side == hexgrid.SideAttacker {
		return "attacker"
	}
	return "defender"
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// FrameFromMap converts a strategic-map Frame into the scenario frame JSON
// document (blocked = row strings, 'H' for the hero cell is rendered as free
// '.' — a hero cell is standable; scenario.ParseFrame ignores non-'#'/'1'
// characters).
func (f *Frame) ScenarioFrameDocument() map[string]any {
	return map[string]any{
		"width":   f.W,
		"height":  f.H,
		"x0":      f.X0,
		"y0":      f.Y0,
		"blocked": f.rowsForScenario(),
	}
}

func (f *Frame) rowsForScenario() []string {
	rows := f.Rows()
	out := make([]string, len(rows))
	for i, r := range rows {
		b := []byte(r)
		for j := range b {
			if b[j] == 'H' {
				b[j] = '.'
			}
		}
		out[i] = string(b)
	}
	return out
}
