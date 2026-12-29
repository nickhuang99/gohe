// Package hexgrid is a pure-Go, zero-dependency port of the VCMI battle hex
// geometry (lib/battle/BattleHex.h, BattleHexArray.cpp, Unit.cpp,
// AccessibilityInfo.cpp, CBattleInfoCallback.cpp getAccessibility/makeBFS/
// getFlyingReachability/battleGetAvailableHexes/isHexInFront/isToReverse,
// CStack.cpp meleeAttackHexes, config/gameConfig.json layouts.default).
//
// It mirrors tools/vcmi_quickbattle/hexgrid.py function for function so a
// result computed here can be diffed against the Python POC (and, through it,
// against the VCMI oracle).
//
// # Parameterised battlefield
//
// The VCMI battlefield is 17x11. The geometry is carried by Field so the same
// code can run on another size (and, later, on a strategic-scale grid — see
// devdoc/h3sim-go-design.md §12). Width/Height/Size keep the VCMI default as
// compile-time constants and the package-level functions (Distance,
// Reachability, DefaultPositions, …) are the Field methods bound to
// DefaultField(), so every existing caller is byte-compatible with the
// 17x11 VCMI behaviour.
//
// A Field must be built with NewField, which rejects illegal sizes (Rule 15:
// no silent fallback). Two size invariants are required by the VCMI geometry:
//   - width is ODD: the side columns are x=0 and x=width-1 and Available()
//     rejects both, so an even width would lose the last column;
//   - width >= MinWidth and height >= MinHeight, and width*height must not
//     overflow the supported index range (MaxSize).
package hexgrid

import (
	"errors"
	"fmt"
)

// Default (VCMI) field dimensions — BattleHex.h L20-23.
const (
	Width  = 17
	Height = 11
	Size   = Width * Height
)

// Size limits accepted by NewField.
const (
	// MinWidth is the smallest odd width that still carries the two side
	// columns plus at least one available column.
	MinWidth = 5
	// MinHeight keeps at least three rows so a front/middle/back layout exists.
	MinHeight = 3
	// MaxSize bounds width*height so a linear hex index stays well inside int
	// and the per-field neighbourhood/graph structures stay tiny.
	MaxSize = 4096
)

// ErrInvalidField is wrapped by every NewField size refusal so callers can
// test with errors.Is.
var ErrInvalidField = errors.New("invalid battlefield size")

// Geometry describes a battlefield size. Zero values are the VCMI default
// (17x11); use Resolve to validate and fill the defaults.
type Geometry struct {
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}

// Resolve returns the effective geometry: unset fields (0) take the VCMI
// default. Negative values are refused by Validate/NewField, never silently
// replaced.
func (g Geometry) Resolve() Geometry {
	if g.Width == 0 {
		g.Width = Width
	}
	if g.Height == 0 {
		g.Height = Height
	}
	return g
}

// Validate checks the effective size (after Resolve) and names the cause.
func (g Geometry) Validate() error {
	r := g.Resolve()
	if r.Width < MinWidth || r.Width%2 == 0 {
		return fmt.Errorf("%w: width %d must be odd and >= %d", ErrInvalidField, r.Width, MinWidth)
	}
	if r.Height < MinHeight {
		return fmt.Errorf("%w: height %d must be >= %d", ErrInvalidField, r.Height, MinHeight)
	}
	if r.Width > MaxSize || r.Height > MaxSize || r.Width > MaxSize/r.Height {
		return fmt.Errorf("%w: %dx%d exceeds the %d-hex limit (overflow)", ErrInvalidField, r.Width, r.Height, MaxSize)
	}
	return nil
}

// Field is a battlefield geometry. Fields are read-only after NewField and
// safe for concurrent readers.
type Field struct {
	w, h     int
	neigh    [][]Hex // NeighbouringTiles per hex
	layouts  map[string][][]Hex
	geomName string
}

// NewField validates g and builds the derived tables (neighbourhood, default
// layouts). An invalid size returns an error wrapping ErrInvalidField.
func NewField(g Geometry) (*Field, error) {
	if err := g.Validate(); err != nil {
		return nil, err
	}
	r := g.Resolve()
	f := &Field{w: r.Width, h: r.Height}
	f.neigh = make([][]Hex, f.size())
	for hi := 0; hi < f.size(); hi++ {
		h := Hex(hi)
		var out []Hex
		for _, d := range HexagonalDirections {
			n, ok := f.MoveInDirection(h, d, false)
			if ok && f.available(n) && !containsHex(out, n) {
				out = append(out, n)
			}
		}
		f.neigh[hi] = out
	}
	f.layouts = map[string][][]Hex{}
	if r == (Geometry{Width, Height}) {
		f.layouts = defaultLayouts17x11
	} else {
		f.layouts = scaledLayouts(f)
	}
	return f, nil
}

// MustField is NewField for the package default and tests.
func MustField(g Geometry) *Field {
	f, err := NewField(g)
	if err != nil {
		panic("hexgrid.MustField: " + err.Error())
	}
	return f
}

// DefaultField is the VCMI 17x11 geometry every package-level function uses.
var DefaultField = MustField(Geometry{Width, Height})

// Width is the number of columns.
func (f *Field) Width() int { return f.w }

// Height is the number of rows.
func (f *Field) Height() int { return f.h }

// Size is Width*Height: the number of hex indices.
func (f *Field) Size() int { return f.w * f.h }

// Geometry reports the field's size.
func (f *Field) Geometry() Geometry { return Geometry{f.w, f.h} }

// IsDefault reports whether f is the VCMI 17x11 geometry.
func (f *Field) IsDefault() bool { return f.w == Width && f.h == Height }

// Hex is the linear battle-field index: hex = x + y*Width (0..187, Invalid = -1).
type Hex int

// Invalid marks "no hex" (BattleHex.h).
const Invalid Hex = -1

// Dir is the VCMI EDir direction enum (BattleHex.h L62-77).
type Dir int

const (
	TopLeft Dir = iota
	TopRight
	Right
	BottomRight
	BottomLeft
	Left
	Top
	Bottom
	None Dir = -1
)

// HexagonalDirections are the six directions a single-wide stack can move in.
var HexagonalDirections = [...]Dir{TopLeft, TopRight, Right, BottomRight, BottomLeft, Left}

// Side is the battle side: 0 = attacker (side A), 1 = defender (side B).
type Side int

const (
	SideAttacker Side = 0
	SideDefender Side = 1
)

// Accessibility classes (lib/battle/AccessibilityInfo.h).
const (
	AccAccessible = 0
	SideColumn    = 1
	AliveStack    = 2
	Obstacle      = 3
	Unavailable   = 4
	Gate          = 5
)

// InfiniteDist is ReachabilityInfo.h L28.
const InfiniteDist = 1000000

// Valid reports 0 <= h < Size (BattleHex.h isValid).
func (h Hex) Valid() bool { return h >= 0 && h < Size }

// valid reports 0 <= h < Size for field f.
func (f *Field) valid(h Hex) bool { return h >= 0 && int(h) < f.size() }

func (f *Field) size() int { return f.w * f.h }

// X is BattleHex::getX.
func (h Hex) X() int { return int(h) % Width }

// Y is BattleHex::getY.
func (h Hex) Y() int { return int(h) / Width }

// X is BattleHex::getX on field f.
func (f *Field) X(h Hex) int { return int(h) % f.w }

// Y is BattleHex::getY on field f.
func (f *Field) Y(h Hex) int { return int(h) / f.w }

// Valid reports 0 <= h < Size on field f.
func (f *Field) Valid(h Hex) bool { return f.valid(h) }

// Available reports a valid hex not in the first or last column
// (BattleHex.h L92-95).
func (h Hex) Available() bool {
	return h.Valid() && h.X() > 0 && h.X() < Width-1
}

func (f *Field) available(h Hex) bool {
	return f.valid(h) && f.X(h) > 0 && f.X(h) < f.w-1
}

// Available reports a valid hex not in the first or last column.
func (f *Field) Available(h Hex) bool { return f.available(h) }

// XYToHex converts (x, y) to a Hex; ok is false outside the field.
func XYToHex(x, y int) (Hex, bool) {
	if x < 0 || x >= Width || y < 0 || y >= Height {
		return Invalid, false
	}
	return Hex(x + y*Width), true
}

// XYToHex converts (x, y) to a Hex on field f; ok is false outside the field.
func (f *Field) XYToHex(x, y int) (Hex, bool) {
	if x < 0 || x >= f.w || y < 0 || y >= f.h {
		return Invalid, false
	}
	return Hex(x + y*f.w), true
}

// MoveInDirection is BattleHex.h L147-183 (odd-r offset layout: odd rows
// shifted right). mustBeValid=false reproduces the raw nx+ny*Width store.
func MoveInDirection(h Hex, d Dir, mustBeValid bool) (Hex, bool) {
	return DefaultField.MoveInDirection(h, d, mustBeValid)
}

// MoveInDirection moves one step in direction d on field f.
func (f *Field) MoveInDirection(h Hex, d Dir, mustBeValid bool) (Hex, bool) {
	x, y := f.X(h), f.Y(h)
	odd := y%2 == 1
	var nx, ny int
	switch d {
	case TopLeft:
		if odd {
			nx = x - 1
		} else {
			nx = x
		}
		ny = y - 1
	case TopRight:
		if odd {
			nx = x
		} else {
			nx = x + 1
		}
		ny = y - 1
	case Right:
		nx, ny = x+1, y
	case BottomRight:
		if odd {
			nx = x
		} else {
			nx = x + 1
		}
		ny = y + 1
	case BottomLeft:
		if odd {
			nx = x - 1
		} else {
			nx = x
		}
		ny = y + 1
	case Left:
		nx, ny = x-1, y
	case None:
		return h, true
	default:
		return Invalid, false
	}
	if nx < 0 || nx >= f.w || ny < 0 || ny >= f.h {
		if mustBeValid {
			return Invalid, false
		}
	}
	return Hex(nx + ny*f.w), true
}

// Distance is BattleHex.h L190-206 getDistance.
func Distance(a, b Hex) int { return DefaultField.Distance(a, b) }

// Distance is getDistance on field f (odd-r offset cube distance).
func (f *Field) Distance(a, b Hex) int {
	y1, y2 := f.Y(a), f.Y(b)
	x1 := f.X(a) + y1/2
	x2 := f.X(b) + y2/2
	xdst := x2 - x1
	ydst := y2 - y1
	if (xdst >= 0 && ydst >= 0) || (xdst < 0 && ydst < 0) {
		if abs(xdst) > abs(ydst) {
			return abs(xdst)
		}
		return abs(ydst)
	}
	return abs(xdst) + abs(ydst)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// MutualPosition returns the direction from hex1 to hex2, or None.
func MutualPosition(hex1, hex2 Hex) Dir { return DefaultField.MutualPosition(hex1, hex2) }

// MutualPosition returns the direction from hex1 to hex2, or None.
func (f *Field) MutualPosition(hex1, hex2 Hex) Dir {
	for _, d := range HexagonalDirections {
		if n, ok := f.MoveInDirection(hex1, d, true); ok && n == hex2 {
			return d
		}
	}
	return None
}

func containsHex(list []Hex, h Hex) bool {
	for _, v := range list {
		if v == h {
			return true
		}
	}
	return false
}

// NeighbouringTiles are the valid AND available surrounding tiles
// (BattleHex.h L226, BattleHexArray.cpp L35-54).
func NeighbouringTiles(h Hex) []Hex { return DefaultField.NeighbouringTiles(h) }

// NeighbouringTiles are the valid AND available surrounding tiles on field f.
func (f *Field) NeighbouringTiles(h Hex) []Hex {
	if !f.valid(h) {
		return nil
	}
	return f.neigh[h]
}

// AllNeighbouringTiles are every valid surrounding tile (BattleHex.h L223).
func AllNeighbouringTiles(h Hex) []Hex { return DefaultField.AllNeighbouringTiles(h) }

// AllNeighbouringTiles are every valid surrounding tile on field f.
func (f *Field) AllNeighbouringTiles(h Hex) []Hex {
	var out []Hex
	for _, d := range HexagonalDirections {
		if n, ok := f.MoveInDirection(h, d, false); ok && f.valid(n) {
			out = append(out, n)
		}
	}
	return out
}

// OccupiedHex is Unit.cpp L190-203 (the second hex of a double-wide stack).
func OccupiedHex(pos Hex, doubleWide bool, side Side) Hex {
	if !doubleWide {
		return Invalid
	}
	if side == SideAttacker {
		return pos - 1
	}
	return pos + 1
}

// UnitHexes is Unit.cpp L136-178 getHexes.
func UnitHexes(pos Hex, doubleWide bool, side Side) []Hex {
	if !pos.Valid() {
		return nil
	}
	if !doubleWide {
		return []Hex{pos}
	}
	other := OccupiedHex(pos, doubleWide, side)
	if !other.Valid() {
		return []Hex{pos}
	}
	return []Hex{pos, other}
}

// UnitHexes is getHexes on field f.
func (f *Field) UnitHexes(pos Hex, doubleWide bool, side Side) []Hex {
	if !f.valid(pos) {
		return nil
	}
	if !doubleWide {
		return []Hex{pos}
	}
	other := OccupiedHex(pos, doubleWide, side)
	if !f.valid(other) {
		return []Hex{pos}
	}
	return []Hex{pos, other}
}

func (f *Field) pushAvailable(lst []Hex, h Hex) []Hex {
	if f.available(h) && !containsHex(lst, h) {
		return append(lst, h)
	}
	return lst
}

// SurroundingHexes is Unit.cpp L71-78 + the double-wide precompute
// (BattleHexArray.cpp L70-98).
func SurroundingHexes(pos Hex, doubleWide bool, side Side) []Hex {
	return DefaultField.SurroundingHexes(pos, doubleWide, side)
}

// SurroundingHexes is Unit.cpp L71-98 on field f.
func (f *Field) SurroundingHexes(pos Hex, doubleWide bool, side Side) []Hex {
	if !doubleWide {
		return f.NeighbouringTiles(pos)
	}
	var hexes []Hex
	if side == SideAttacker {
		other := pos - 1
		for _, d := range []Dir{TopLeft, TopRight, Right, BottomRight, BottomLeft} {
			if n, ok := f.MoveInDirection(pos, d, false); ok {
				hexes = f.pushAvailable(hexes, n)
			}
		}
		for _, d := range []Dir{BottomLeft, Left, TopLeft} {
			if n, ok := f.MoveInDirection(other, d, false); ok {
				hexes = f.pushAvailable(hexes, n)
			}
		}
		return hexes
	}
	other := pos + 1
	if n, ok := f.MoveInDirection(pos, TopLeft, false); ok {
		hexes = f.pushAvailable(hexes, n)
	}
	for _, d := range []Dir{TopLeft, TopRight, Right, BottomRight, BottomLeft} {
		if n, ok := f.MoveInDirection(other, d, false); ok {
			hexes = f.pushAvailable(hexes, n)
		}
	}
	for _, d := range []Dir{BottomLeft, Left} {
		if n, ok := f.MoveInDirection(pos, d, false); ok {
			hexes = f.pushAvailable(hexes, n)
		}
	}
	return hexes
}

// IsHexInFront is CBattleInfoCallback.cpp L1940-1955.
func IsHexInFront(hex1, testHex Hex, side Side) bool {
	return DefaultField.IsHexInFront(hex1, testHex, side)
}

// IsHexInFront is CBattleInfoCallback.cpp L1940-1955 on field f.
func (f *Field) IsHexInFront(hex1, testHex Hex, side Side) bool {
	m := f.MutualPosition(hex1, testHex)
	right := m == BottomRight || m == TopRight || m == Right
	left := m == BottomLeft || m == TopLeft || m == Left
	if side == SideAttacker {
		return right
	}
	return left
}

// IsToReverse is CBattleInfoCallback.cpp L1962-2003.
func IsToReverse(attackerPos Hex, attackerSide Side, defenderPos Hex, defenderDoubleWide, attackerDoubleWide bool, defenderSide Side) bool {
	return DefaultField.IsToReverse(attackerPos, attackerSide, defenderPos, defenderDoubleWide, attackerDoubleWide, defenderSide)
}

// IsToReverse is CBattleInfoCallback.cpp L1962-2003 on field f.
func (f *Field) IsToReverse(attackerPos Hex, attackerSide Side, defenderPos Hex, defenderDoubleWide, attackerDoubleWide bool, defenderSide Side) bool {
	if !f.valid(defenderPos) || !f.valid(attackerPos) {
		return false
	}
	if f.IsHexInFront(attackerPos, defenderPos, attackerSide) {
		return false
	}
	defenderOther := defenderPos
	attackerOther := defenderPos
	if defenderDoubleWide {
		defenderOther = OccupiedHex(defenderPos, true, defenderSide)
		if f.IsHexInFront(attackerPos, defenderOther, attackerSide) {
			return false
		}
	}
	if attackerDoubleWide {
		attackerOther = OccupiedHex(attackerPos, true, attackerSide)
		if f.IsHexInFront(attackerOther, defenderPos, attackerSide) {
			return false
		}
	}
	if attackerDoubleWide && defenderDoubleWide {
		if f.IsHexInFront(attackerOther, defenderOther, attackerSide) {
			return false
		}
	}
	return true
}

// BaseAccessibility is CBattleInfoCallback.cpp L1299-1377 (no fortifications).
func BaseAccessibility() []int { return DefaultField.BaseAccessibility() }

// BaseAccessibility marks the two side columns on field f.
func (f *Field) BaseAccessibility() []int {
	acc := make([]int, f.size())
	for y := 0; y < f.h; y++ {
		acc[y*f.w] = SideColumn
		acc[(f.w-1)+y*f.w] = SideColumn
	}
	return acc
}

// BuildAccessibility marks side columns, alive stacks and obstacles.
func BuildAccessibility(stackHexes []Hex, obstacles []Hex) []int {
	return DefaultField.BuildAccessibility(stackHexes, obstacles)
}

// BuildAccessibility marks side columns, alive stacks and obstacles on f.
func (f *Field) BuildAccessibility(stackHexes []Hex, obstacles []Hex) []int {
	acc := f.BaseAccessibility()
	for _, h := range stackHexes {
		if f.available(h) {
			acc[h] = AliveStack
		}
	}
	for _, h := range obstacles {
		if f.valid(h) {
			acc[h] = Obstacle
		}
	}
	return acc
}

func (f *Field) tileAccessible(acc []int, tile Hex, side Side) bool {
	if !f.valid(tile) {
		return false
	}
	a := acc[tile]
	if a == AccAccessible {
		return true
	}
	return a == Gate && side == SideDefender
}

// HexAccessible is AccessibilityInfo.cpp L43-62.
func HexAccessible(acc []int, tile Hex, doubleWide bool, side Side) bool {
	return DefaultField.HexAccessible(acc, tile, doubleWide, side)
}

// HexAccessible is AccessibilityInfo.cpp L43-62 on field f.
func (f *Field) HexAccessible(acc []int, tile Hex, doubleWide bool, side Side) bool {
	if !f.valid(tile) || !f.tileAccessible(acc, tile, side) {
		return false
	}
	if doubleWide {
		other := OccupiedHex(tile, doubleWide, side)
		if !f.valid(other) || !f.tileAccessible(acc, other, side) {
			return false
		}
	}
	return true
}

// Reachability is makeBFS (CBattleInfoCallback.cpp L1394-1448) with the flying
// arm (L1712-1727).
func Reachability(acc []int, start Hex, doubleWide bool, side Side, flying bool, knownAccessible []Hex) (dist []int, pred []Hex) {
	return DefaultField.Reachability(acc, start, doubleWide, side, flying, knownAccessible)
}

// Reachability is makeBFS + flying arm on field f.
func (f *Field) Reachability(acc []int, start Hex, doubleWide bool, side Side, flying bool, knownAccessible []Hex) (dist []int, pred []Hex) {
	dist = make([]int, f.size())
	pred = make([]Hex, f.size())
	for i := range dist {
		dist[i] = InfiniteDist
		pred[i] = Invalid
	}
	if !f.valid(start) {
		return dist, pred
	}
	if knownAccessible == nil {
		knownAccessible = f.UnitHexes(start, doubleWide, side)
	}
	if flying {
		for i := 0; i < f.size(); i++ {
			if f.HexAccessible(acc, Hex(i), doubleWide, side) {
				pred[i] = start
				dist[i] = f.Distance(start, Hex(i))
			}
		}
		return dist, pred
	}
	dist[start] = 0
	q := []Hex{start}
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		if f.inObstacle(acc, cur, doubleWide, side, knownAccessible) {
			continue
		}
		cost := dist[cur] + 1
		for _, nb := range f.NeighbouringTiles(cur) {
			if f.HexAccessible(acc, nb, doubleWide, side) && cost < dist[nb] {
				q = append(q, nb)
				dist[nb] = cost
				pred[nb] = cur
			}
		}
	}
	return dist, pred
}

func (f *Field) inObstacle(acc []int, h Hex, doubleWide bool, side Side, known []Hex) bool {
	for _, u := range f.UnitHexes(h, doubleWide, side) {
		if containsHex(known, u) {
			continue
		}
		if acc[u] != AccAccessible {
			if !(acc[u] == Gate && side == SideDefender) {
				return true
			}
		}
	}
	return false
}

// AvailableHexes is CBattleInfoCallback.cpp L624-655 battleGetAvailableHexes.
func AvailableHexes(dist []int, speed int) []Hex { return DefaultField.AvailableHexes(dist, speed) }

// AvailableHexes is battleGetAvailableHexes over the distance array on f.
func (f *Field) AvailableHexes(dist []int, speed int) []Hex {
	var out []Hex
	for i := 0; i < f.size() && i < len(dist); i++ {
		if dist[i] >= InfiniteDist {
			continue
		}
		if dist[i] <= speed {
			out = append(out, Hex(i))
		}
	}
	return out
}

// MeleeAttackHexes is CStack.cpp L232-264.
func MeleeAttackHexes(attackerPos Hex, attackerDoubleWide bool, attackerSide Side, defenderPos Hex, defenderDoubleWide bool, defenderSide Side) []Hex {
	return DefaultField.MeleeAttackHexes(attackerPos, attackerDoubleWide, attackerSide, defenderPos, defenderDoubleWide, defenderSide)
}

// MeleeAttackHexes is CStack.cpp L232-264 on field f.
func (f *Field) MeleeAttackHexes(attackerPos Hex, attackerDoubleWide bool, attackerSide Side, defenderPos Hex, defenderDoubleWide bool, defenderSide Side) []Hex {
	if !f.valid(attackerPos) || !f.valid(defenderPos) {
		return nil
	}
	attackerHexes := f.UnitHexes(attackerPos, attackerDoubleWide, attackerSide)
	defenderHexes := f.UnitHexes(defenderPos, defenderDoubleWide, defenderSide)
	for _, d := range defenderHexes {
		if containsHex(attackerHexes, d) {
			return nil
		}
	}
	attackable := f.SurroundingHexes(attackerPos, attackerDoubleWide, attackerSide)
	var out []Hex
	for _, d := range defenderHexes {
		if containsHex(attackable, d) {
			out = append(out, d)
		}
	}
	return out
}

// IsMeleeAttackPossible is CStack.cpp L266-271.
func IsMeleeAttackPossible(attackerPos Hex, attackerDoubleWide bool, attackerSide Side, defenderPos Hex, defenderDoubleWide bool, defenderSide Side) bool {
	return DefaultField.IsMeleeAttackPossible(attackerPos, attackerDoubleWide, attackerSide, defenderPos, defenderDoubleWide, defenderSide)
}

// IsMeleeAttackPossible is CStack.cpp L266-271 on field f.
func (f *Field) IsMeleeAttackPossible(attackerPos Hex, attackerDoubleWide bool, attackerSide Side, defenderPos Hex, defenderDoubleWide bool, defenderSide Side) bool {
	return len(f.MeleeAttackHexes(attackerPos, attackerDoubleWide, attackerSide, defenderPos, defenderDoubleWide, defenderSide)) > 0
}

// defaultLayouts17x11 is config/gameConfig.json layouts.default (L624-697).
var defaultLayouts17x11 = map[string][][]Hex{
	"attacker/loose": {{86}, {35, 137}, {35, 86, 137}, {1, 69, 103, 171}, {1, 35, 86, 137, 171}, {1, 35, 69, 103, 137, 171}, {1, 35, 69, 86, 103, 137, 171}},
	"attacker/tight": {{86}, {69, 103}, {69, 86, 103}, {35, 69, 103, 137}, {35, 69, 86, 103, 137}, {1, 35, 69, 103, 137, 171}, {1, 35, 69, 86, 103, 137, 171}},
	"defender/loose": {{100}, {49, 151}, {49, 100, 151}, {15, 83, 117, 185}, {15, 49, 100, 151, 185}, {15, 49, 83, 117, 151, 185}, {15, 49, 83, 100, 117, 151, 185}},
	"defender/tight": {{100}, {83, 117}, {83, 100, 117}, {49, 83, 117, 151}, {49, 83, 100, 117, 151}, {15, 49, 83, 117, 151, 185}, {15, 49, 83, 100, 117, 151, 185}},
}

// scaledLayouts derives the 7-slot attacker/defender loose/tight positions
// for a non-VCMI field from the 17x11 anchor: the attacker anchor column is
// x=1, the defender anchor column x=w-2, the middle row (h-1)/2 (odd height),
// the outer rows 0 and h-1. The layout mirrors the VCMI shape (front column,
// flanking columns, outer rows) — it is a geometric convention, NOT a VCMI
// oracle value. Heights below 5 (MinHeight..4) collapse the inner rows onto
// the outer rows, so slots reuse hexes and stacks overlap; the battle code
// tolerates that (no stack claims a second stack's hex) and tests use 9x7.
// scaledLayouts is the non-VCMI layout table: attacker anchor column x=1,
// defender anchor column x=w-2, middle row (h-1)/2 (odd height), inner rows
// 1 and h-2, outer rows 0 and h-1. A loose layout spreads the back ranks to
// the flanking columns; a tight layout stacks them beside the anchor column
// (x+1 for the attacker, x-1 for the defender). It mirrors the VCMI shape —
// a geometric convention, NOT a VCMI oracle value. Heights 3..4 collapse the
// inner rows onto the outer rows, so slots then reuse hexes; NewField accepts
// those sizes and the battle code does not assume distinct starting hexes.
func scaledLayouts(f *Field) map[string][][]Hex {
	attX, defX := 1, f.w-2
	col := func(x, y int) Hex {
		h, _ := f.XYToHex(x, y)
		return h
	}
	flankR := attX + 1
	if flankR >= f.w-2 {
		flankR = attX
	}
	flankL := defX - 1
	if flankL <= 1 {
		flankL = defX
	}
	mk := func(x, shrink int, loose bool) [][]Hex {
		in, inn := 1, f.h-2
		top, bot, mid := 0, f.h-1, (f.h-1)/2
		if loose {
			l, r := flankL, flankR
			return [][]Hex{
				{col(x, mid)},
				{col(x, in), col(x, inn)},
				{col(x, in), col(x, mid), col(x, inn)},
				{col(r, top), col(x, in), col(x, mid), col(x, inn)},
				{col(r, top), col(x, in), col(x, mid), col(x, inn), col(x, bot)},
				{col(r, top), col(x, in), col(x, mid), col(x, inn), col(x, bot), col(l, bot)},
				{col(r, top), col(x, in), col(x, mid), col(x, inn), col(x, bot), col(l, bot), col(r, bot)},
			}
		}
		x2 := x + shrink
		return [][]Hex{
			{col(x, mid)},
			{col(x, in), col(x, inn)},
			{col(x, in), col(x, mid), col(x, inn)},
			{col(x, in), col(x, mid), col(x, inn), col(x2, inn)},
			{col(x, in), col(x, mid), col(x, inn), col(x2, inn), col(x2, in)},
			{col(x, in), col(x, mid), col(x, inn), col(x2, inn), col(x2, in), col(x, top)},
			{col(x, in), col(x, mid), col(x, inn), col(x2, inn), col(x2, in), col(x, top), col(x, bot)},
		}
	}
	return map[string][][]Hex{
		"attacker/loose": mk(attX, +1, true),
		"attacker/tight": mk(attX, +1, false),
		"defender/loose": mk(defX, -1, true),
		"defender/tight": mk(defX, -1, false),
	}
}

// Formation names accepted by scenario JSON.
const (
	FormationLoose = "loose"
	FormationTight = "tight"
)

// DefaultPositions takes the first count slots of layouts.default for a side
// (BattleInfo.cpp L337-350).
func DefaultPositions(sideName string, count int, formation string) []Hex {
	return DefaultField.DefaultPositions(sideName, count, formation)
}

// ErrInvalidObstacle is wrapped by CheckObstacles for every obstacle hex that
// is not an available battlefield hex (out of range, negative, or a side
// column). Refused loudly — never silently dropped.
var ErrInvalidObstacle = errors.New("invalid obstacle hex")

// CheckObstacles validates an obstacle list against field f: every hex must
// be a valid, available hex (not a side column) and duplicates are collapsed
// (first occurrence kept, order preserved). A nil/empty list yields nil.
func CheckObstacles(obstacles []Hex) ([]Hex, error) {
	return DefaultField.CheckObstacles(obstacles)
}

// CheckObstacles validates an obstacle list against field f; see the package
// function for the rules.
func (f *Field) CheckObstacles(obstacles []Hex) ([]Hex, error) {
	if len(obstacles) == 0 {
		return nil, nil
	}
	out := make([]Hex, 0, len(obstacles))
	seen := make(map[Hex]bool, len(obstacles))
	for _, h := range obstacles {
		if !f.available(h) {
			return nil, fmt.Errorf("%w: hex %d is not an available hex on the %dx%d field (valid 0..%d, side columns x=0 and x=%d)",
				ErrInvalidObstacle, int(h), f.w, f.h, f.size()-1, f.w-1)
		}
		if seen[h] {
			continue
		}
		seen[h] = true
		out = append(out, h)
	}
	return out, nil
}

// IsObstacle reports whether h is in obstacles (linear scan — obstacle lists
// are small).
func IsObstacle(obstacles []Hex, h Hex) bool { return containsHex(obstacles, h) }

// ErrNoFreeHex is wrapped by PlaceStacks when a side needs more stack
// positions than the field has free hexes (available hexes that are not
// obstacles). Refused loudly — never silently placed on Invalid or on an
// already occupied hex.
var ErrNoFreeHex = errors.New("not enough free hexes for stacks")

// PlaceStacks is DefaultPositions for a side with obstacles filtered out: the
// layout slot of every stack that lands on an obstacle (or on a hex an
// earlier slot already took) is replaced by the next unused free available
// hex — first from the side's full 7-slot layout, then from a linear scan of
// the field. With no obstacles it returns DefaultPositions unchanged (so the
// VCMI 17x11 default behaviour is byte-identical). When the side has more
// stacks than free hexes it returns an error wrapping ErrNoFreeHex (with the
// side, needed and free counts) instead of silent Invalid/duplicate hexes.
func PlaceStacks(sideName string, count int, formation string, obstacles []Hex) ([]Hex, error) {
	return DefaultField.PlaceStacks(sideName, count, formation, obstacles)
}

// PlaceStacks filters obstacles out of the default layout on field f; see
// the package function for the rules.
func (f *Field) PlaceStacks(sideName string, count int, formation string, obstacles []Hex) ([]Hex, error) {
	base := f.DefaultPositions(sideName, count, formation)
	if len(obstacles) == 0 {
		return base, nil
	}
	used := make(map[Hex]bool, len(base))
	needsFix := false
	for _, h := range base {
		if containsHex(obstacles, h) || used[h] {
			needsFix = true
		}
		used[h] = true
	}
	if !needsFix {
		return base, nil
	}
	free := 0
	for i := 0; i < f.size(); i++ {
		h := Hex(i)
		if f.available(h) && !containsHex(obstacles, h) {
			free++
		}
	}
	if len(base) > free {
		return nil, fmt.Errorf("%w: side %s needs %d stack position(s) but the %dx%d field has only %d free hex(es) after %d obstacle(s)",
			ErrNoFreeHex, sideName, len(base), f.w, f.h, free, len(obstacles))
	}
	if formation != FormationTight {
		formation = FormationLoose
	}
	var candidates []Hex
	for _, slots := range f.layouts[sideName+"/"+formation] {
		candidates = append(candidates, slots...)
	}
	for i := 0; i < f.size(); i++ {
		if f.available(Hex(i)) {
			candidates = append(candidates, Hex(i))
		}
	}
	used = make(map[Hex]bool, len(base))
	out := make([]Hex, len(base))
	for i, h := range base {
		if containsHex(obstacles, h) || used[h] {
			repl := Invalid
			for _, c := range candidates {
				if used[c] || containsHex(obstacles, c) {
					continue
				}
				repl = c
				break
			}
			if repl == Invalid {
				return nil, fmt.Errorf("%w: side %s needs %d stack position(s) but the %dx%d field has only %d free hex(es) after %d obstacle(s)",
					ErrNoFreeHex, sideName, len(base), f.w, f.h, free, len(obstacles))
			}
			h = repl
		}
		out[i] = h
		used[h] = true
	}
	return out, nil
}

// DefaultPositions takes the first count slots of the layout table on f.
func (f *Field) DefaultPositions(sideName string, count int, formation string) []Hex {
	if formation != FormationTight {
		formation = FormationLoose
	}
	table := f.layouts[sideName+"/"+formation]
	if count < 1 {
		count = 1
	}
	if count > len(table) {
		count = len(table)
	}
	return append([]Hex(nil), table[count-1]...)
}
