// Package console renders a hex battlefield diagram (ASCII; default 17x11, see
// hexgrid.Field for the parameterised size) that
// shows where every stack stands, which stack is active, and the active
// stack's movement range and attack range.
//
// Cell layout (one text ROW per hex row y, cells printed left-to-right):
//
//	odd-r offset: even y starts at column 0; odd y is indented by one cell
//
// Tokens (3 characters each, plus a 1-char gutter between cells):
//
//	"###"   side column (x = 0 or 16, not traversable)
//	" # "   obstacle hex (battle.Options.Obstacles) — never a move/attack highlight
//	" . "   empty field hex
//	"A0 "   stack: side letter (A/B) + slot digit; an active stack is "A0*"
//	" + "   hex the active stack can move to (reachable within its speed)
//	" x "   reachable hex from which the active stack can melee-attack
//	" * "   hex occupied by an enemy that is melee-attackable this turn
//	" @ "   both move-reachable and attack-position (same as " x ")
//
// The row for a hex is y = hex/17, column x = hex%17. Below the grid a legend
// lists the stacks with quantity/HP and the active stack's action summary.
package console

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nickhuang99/gohe/internal/battlesim/battle"
	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

// CellWidth is the default cell pitch: 3-char token + 1-char gutter.
const CellWidth = 4

// Cell layout constants.
const (
	// TokenWidth is the fixed token length (3 chars: side+slot or " + ").
	TokenWidth = 3
	// MinCellWidth is TokenWidth + one gutter column.
	MinCellWidth = TokenWidth + 1
	// MaxCellWidth bounds the gutter width of one rendered cell.
	MaxCellWidth = 16
)

// Style carries the view parameters: CellWidth is the per-hex cell pitch
// (token + gutter). Zero means CellWidth (the default 4).
type Style struct {
	CellWidth int
}

// Token values.
const (
	tokSideColumn = "###"
	tokObstacle   = " # "
	tokEmpty      = " . "
	tokMove       = " + "
	tokAttackPos  = " x "
	tokAttackTgt  = " * "
)

// Render draws the battlefield. active may be nil (then the first stack in
// turn order is used for range highlights, or none if the battle is over).
func Render(b *battle.Battle, active *battle.Stack) string {
	return RenderStyle(b, active, Style{})
}

// RenderStyle draws the battlefield with an explicit cell style. A CellWidth
// below minCellWidth or above maxCellWidth is clamped (not a silent geometry
// change: tokens stay 3 chars, the gutter widens).
func RenderStyle(b *battle.Battle, active *battle.Stack, st Style) string {
	width := st.CellWidth
	if width == 0 {
		width = CellWidth
	}
	if width < MinCellWidth {
		width = MinCellWidth
	}
	if width > MaxCellWidth {
		width = MaxCellWidth
	}
	field := b.Field
	if field == nil {
		field = hexgrid.DefaultField
	}
	fw, fh := field.Width(), field.Height()
	gap := width - TokenWidth
	var sb strings.Builder
	if active == nil && len(b.Alive(nil)) > 0 {
		order := b.TurnOrder()
		if len(order) > 0 {
			active = order[0]
		}
	}

	cell := make([][]string, fh)
	for y := range cell {
		cell[y] = make([]string, fw)
		for x := range cell[y] {
			cell[y][x] = tokEmpty
			if x == 0 || x == fw-1 {
				cell[y][x] = tokSideColumn
			}
		}
	}

	// obstacles (drawn before range highlighting so '+'/'x' never overwrite them)
	for _, h := range b.Obstacles {
		y, x := field.Y(h), field.X(h)
		if y >= 0 && y < fh && x > 0 && x < fw-1 {
			cell[y][x] = tokObstacle
		}
	}

	// range highlighting for the active stack
	moveSet := map[hexgrid.Hex]bool{}
	atkPos := map[hexgrid.Hex]bool{}
	atkTgt := map[*battle.Stack]bool{}
	var atkTgtOrder []*battle.Stack
	if active != nil && active.Alive() {
		_, avail := b.ReachableHexes(active)
		for _, h := range avail {
			moveSet[h] = true
		}
		var enemies []*battle.Stack
		for _, s := range b.Alive(nil) {
			if s.Side != active.Side {
				enemies = append(enemies, s)
			}
		}
		for _, tgt := range enemies {
			for _, h := range avail {
				if b.MeleeFrom(active, h, tgt) {
					atkPos[h] = true
					if !atkTgt[tgt] {
						atkTgt[tgt] = true
						atkTgtOrder = append(atkTgtOrder, tgt)
					}
				}
			}
		}
		put := func(h hexgrid.Hex, tok string) {
			y, x := field.Y(h), field.X(h)
			if y >= 0 && y < fh && x >= 0 && x < fw {
				cell[y][x] = tok
			}
		}
		for h := range moveSet {
			if atkPos[h] {
				put(h, tokAttackPos)
			} else {
				put(h, tokMove)
			}
		}
		for h := range atkPos {
			if !moveSet[h] {
				put(h, tokAttackPos)
			}
		}
	}

	// stacks on top
	for _, s := range b.Stacks {
		if !s.Alive() {
			continue
		}
		for _, h := range s.Hexes(s.Position) {
			y, x := field.Y(h), field.X(h)
			if !field.Valid(h) || x <= 0 || x >= fw-1 || y < 0 || y >= fh {
				continue
			}
			cell[y][x] = stackToken(s, s == active)
		}
	}

	// header
	fmt.Fprintf(&sb, "     %s\n", columnRuler(fw, gap))
	gutter := strings.Repeat(" ", gap)
	for y := 0; y < fh; y++ {
		indent := ""
		if y%2 == 1 {
			indent = " "
		}
		fmt.Fprintf(&sb, "y=%2d %s", y, indent)
		for x := 0; x < fw; x++ {
			sb.WriteString(cell[y][x])
			if x != fw-1 {
				sb.WriteString(gutter)
			}
		}
		sb.WriteByte('\n')
	}

	// legend
	if active != nil && active.Alive() {
		// attackable targets (sorted: a map's iteration order is random, the
		// legend must render deterministically)
		sort.Slice(atkTgtOrder, func(i, j int) bool {
			a, b := atkTgtOrder[i], atkTgtOrder[j]
			if a.Side != b.Side {
				return a.Side < b.Side
			}
			if a.Slot != b.Slot {
				return a.Slot < b.Slot
			}
			if a.Position != b.Position {
				return a.Position < b.Position
			}
			return a.Creature.Name < b.Creature.Name
		})
		tgts := make([]string, 0, len(atkTgtOrder))
		for _, tgt := range atkTgtOrder {
			tgts = append(tgts, fmt.Sprintf("%s(slot %d, qty %d, hex %d)", tgt.Creature.Name, tgt.Slot, tgt.Count(), tgt.Position))
		}
		fmt.Fprintf(&sb, "active: side %s slot %d %s x%d at hex %d (speed %d)\n",
			sideLetter(active.Side), active.Slot, active.Creature.Name, active.Count(), active.Position, active.Speed(false))
		moveN, atkN := 0, 0
		for h := range moveSet {
			moveN++
			if atkPos[h] {
				atkN++
			}
		}
		fmt.Fprintf(&sb, "move range: %d hex(es) | melee positions: %d | attackable targets: %d %v\n", moveN, atkN, len(atkTgt), tgts)
	} else {
		sb.WriteString("active: (none — battle finished)\n")
	}
	for _, s := range b.Stacks {
		if !s.Alive() {
			continue
		}
		fmt.Fprintf(&sb, "  %s%d %-14s qty=%-4d hp=%-4d/%d hex=%d%s\n",
			sideLetter(s.Side), s.Slot, s.Creature.Name, s.Count(), s.AvailableHealth(), s.MaxHealth, s.Position, markActive(s, active))
	}
	return sb.String()
}

func stackToken(s *battle.Stack, active bool) string {
	letter := sideLetter(s.Side)
	if active {
		return fmt.Sprintf("%s%d*", letter, s.Slot)
	}
	return fmt.Sprintf("%s%d ", letter, s.Slot)
}

func sideLetter(side hexgrid.Side) string {
	if side == hexgrid.SideAttacker {
		return "A"
	}
	return "B"
}

func markActive(s, active *battle.Stack) string {
	if s == active {
		return "  <- active"
	}
	return ""
}

func columnRuler(fw, gap int) string {
	var sb strings.Builder
	gutter := strings.Repeat(" ", gap)
	for x := 0; x < fw; x++ {
		sb.WriteString(fmt.Sprintf("x%-2d", x))
		if x != fw-1 {
			sb.WriteString(gutter)
		}
	}
	return sb.String()
}
