package path

import (
	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

// GH R7: VCMI makeBFS semantics on top of the hexgrid accessibility model.
//
// Semantics ported by reading (not copying) VCMI 1.8.0
// lib/battle/CBattleInfoCallback.cpp:1340-1441 (makeBFS / isInObstacle /
// getStoppers) and lib/battle/AccessibilityInfo.cpp:19-62
// (tileAccessibleWithGate / accessible). The field stays the parameterised
// hexgrid.Field: the VCMI default is 17x11, a GH frame is 19x33 and both run
// through the same code (the 17x11 reference numbers are in the test file
// makebfs_ref_test.go).
//
// The differences against the GH R5 makeBFS arm (hexgrid.Field.Reachability),
// all of them VCMI behaviour:
//
//   - accessibleCache is precomputed once: tileAccessible(acc, tile) AND
//     (for a double-wide mover) the second hex occupiedHex(tile) accessible;
//   - an ALIVE_STACK tile is accessible ONLY when destructibleEnemyTurns[tile]
//     >= 0 (tileAccessibleWithGate, AccessibilityInfo.cpp L19-32);
//   - a GATE tile is accessible ONLY when CanUseGate (defender perspective);
//   - a popped hex that is "in an obstacle" (isInObstacle: any of its unit
//     hexes in the stopers set, ignoring knownAccessible hexes) is NOT expanded
//     — it still carries its distance and predecessor, because it was pushed
//     before its turn came;
//   - BypassEnemyStacks adds destructibleEnemyTurns[neighbour] turns to the
//     step into the neighbour (the cost of killing the stack standing there);
//   - the queue is a FIFO (slice head/tail), unit step +1, strict `<` on
//     distance — the first-found predecessor wins;
//   - Flying ignores the queue: distance = geometric BattleHex::getDistance,
//     predecessor = start, for every accessible tile (getFlyingReachability).
//
// # Accessibility numbering
//
// MakeBFS takes the acc array in VCMI's EAccessibility numbering
// (lib/battle/AccessibilityInfo.h L20-29) so the 1500 VCMI harness cases feed
// it unchanged:
//
//	0 ACCESSIBLE, 1 ALIVE_STACK, 2 OBSTACLE, 3 DESTRUCTIBLE_WALL,
//	4 GATE, 5 UNAVAILABLE, 6 SIDE_COLUMN
//
// hexgrid.BuildAccessibility uses its own (different) numbering
// (hexgrid.AccAccessible=0, SideColumn=1, AliveStack=2, Obstacle=3,
// Unavailable=4, Gate=5) — convert with FromHexgridAccessibility.

// VCMI EAccessibility values (AccessibilityInfo.h L20-29).
const (
	AccAccessible   = 0
	AccAliveStack   = 1
	AccObstacle     = 2
	AccDestructWall = 3
	AccGate         = 4
	AccUnavailable  = 5
	AccSideColumn   = 6
)

// FromHexgridAccessibility converts a hexgrid.Field accessibility array
// (BuildAccessibility) into VCMI EAccessibility numbering for MakeBFS.
func FromHexgridAccessibility(acc []int) []int {
	out := make([]int, len(acc))
	for i, a := range acc {
		switch a {
		case hexgrid.AccAccessible:
			out[i] = AccAccessible
		case hexgrid.SideColumn:
			out[i] = AccSideColumn
		case hexgrid.AliveStack:
			out[i] = AccAliveStack
		case hexgrid.Obstacle:
			out[i] = AccObstacle
		case hexgrid.Unavailable:
			out[i] = AccUnavailable
		case hexgrid.Gate:
			out[i] = AccGate
		default:
			out[i] = AccUnavailable
		}
	}
	return out
}

// MakeBFSParams is ReachabilityInfo::Parameters (ReachabilityInfo.h L26-51)
// for the makeBFS call.
type MakeBFSParams struct {
	// Start is the mover's hex (hexgrid.Invalid or out of range = no result,
	// exactly as VCMI's "!startPosition.isValid()" early return).
	Start hexgrid.Hex
	// DoubleWide: the mover occupies two hexes (occupiedHex(start)).
	DoubleWide bool
	// Side: the mover's side (0 attacker, 1 defender) — decides which side
	// the second hex of a double-wide mover sits on and the GATE rule.
	Side hexgrid.Side
	// CanUseGate: GATE tiles are accessible (defender perspective).
	CanUseGate bool
	// Flying: getFlyingReachability (geometric distance, no BFS).
	Flying bool
	// KnownAccessible: the mover's own hexes — treated as accessible for the
	// stopper test (isInObstacle) even though they are the mover's footprint.
	KnownAccessible []hexgrid.Hex
	// Stoppers: the hexes of stopping obstacles (getStoppers: blocking
	// obstacles + moats etc.); a hex whose footprint touches one is not
	// expanded.
	Stoppers []hexgrid.Hex
	// IgnoreKnownAccessible mirrors the parameter: makeBFS itself always sets
	// it for its stopper check (checkParams.ignoreKnownAccessible = true).
	IgnoreKnownAccessible bool
	// BypassEnemyStacks: destructibleEnemyTurns is honoured (extra cost).
	BypassEnemyStacks bool
	// DestructibleEnemyTurns[tile] = turns needed to kill the stack standing
	// on tile, -1 = not destructible / no stack (nil = all -1).
	DestructibleEnemyTurns []int16
	// GateState mirrors VCMI EGateState (0 NONE, 1 CLOSED, 2 BLOCKED,
	// 3 OPENED, 4 DESTROYED): a stopper on GATE_BRIDGE (hex 94) only blocks
	// when GateState != DESTROYED and !CanUseGate (isInObstacle L1415-1422),
	// and OPENED/DESTROYED drops 94 from the stoppers list (getStoppers
	// L1443-1449).
	GateState int
}

// VCMI EGateState values (lib/constants/Enumerations.h).
const (
	GateNone      = 0
	GateClosed    = 1
	GateBlocked   = 2
	GateOpened    = 3
	GateDestroyed = 4
)

// GateBridge is BattleHex::GATE_BRIDGE (BattleHex.h L53).
const GateBridge hexgrid.Hex = 94

// MakeBFSResult is ReachabilityInfo's distances + predecessors.
type MakeBFSResult struct {
	Distances    []int         // hexgrid.InfiniteDist when unreachable
	Predecessors []hexgrid.Hex // hexgrid.Invalid when unreachable
}

// TileAccessibleWithGate is AccessibilityInfo::tileAccessibleWithGate
// (AccessibilityInfo.cpp L19-32): ACCESSIBLE, or GATE with CanUseGate, or
// ALIVE_STACK whose destructibleEnemyTurns entry is >= 0.
func TileAccessibleWithGate(acc []int, turns []int16, tile hexgrid.Hex, canUseGate bool) bool {
	if tile < 0 || int(tile) >= len(acc) {
		return false
	}
	switch acc[tile] {
	case AccAccessible:
		return true
	case AccAliveStack:
		if turns == nil {
			return false
		}
		return int(tile) < len(turns) && turns[tile] >= 0
	case AccGate:
		return canUseGate
	}
	return false
}

// Accessible is AccessibilityInfo::accessible (AccessibilityInfo.cpp L43-62):
// tile accessible, and for a double-wide mover its second hex too.
func Accessible(acc []int, turns []int16, tile hexgrid.Hex, doubleWide bool, side hexgrid.Side, canUseGate bool, f *hexgrid.Field) bool {
	if f == nil {
		f = hexgrid.DefaultField
	}
	if !f.Valid(tile) {
		return false
	}
	if !TileAccessibleWithGate(acc, turns, tile, canUseGate) {
		return false
	}
	if doubleWide {
		other := hexgrid.OccupiedHex(tile, true, side)
		if !f.Valid(other) {
			return false
		}
		if !TileAccessibleWithGate(acc, turns, other, canUseGate) {
			return false
		}
	}
	return true
}

// MakeBFS is CBattleInfoCallback::makeBFS (CBattleInfoCallback.cpp
// L1340-1420) on field f (nil = hexgrid.DefaultField).
//
// turningPass is the hexgrid accessibility array (BuildAccessibility), the
// same array hexgrid.Field.Reachability takes.
func MakeBFS(f *hexgrid.Field, acc []int, p MakeBFSParams) MakeBFSResult {
	if f == nil {
		f = hexgrid.DefaultField
	}
	n := f.Size()
	out := MakeBFSResult{Distances: make([]int, n), Predecessors: make([]hexgrid.Hex, n)}
	for i := 0; i < n; i++ {
		out.Distances[i] = hexgrid.InfiniteDist
		out.Predecessors[i] = hexgrid.Invalid
	}
	start := int(p.Start)
	if p.Start < 0 || start >= n {
		return out // "if(!params.startPosition.isValid()) return ret"
	}
	known := p.KnownAccessible
	if known == nil {
		known = f.UnitHexes(p.Start, p.DoubleWide, p.Side)
	}
	stoppers := make(map[hexgrid.Hex]bool, len(p.Stoppers))
	for _, h := range p.Stoppers {
		// getStoppers L1443-1449: the gate-bridge stopper is dropped when the
		// gate is OPENED or DESTROYED (the drawbridge covers it).
		if h == GateBridge && (p.GateState == GateOpened || p.GateState == GateDestroyed) {
			continue
		}
		stoppers[h] = true
	}

	// accessibleCache[hex] for all hexes (makeBFS precomputes it once).
	cache := make([]bool, n)
	for i := 0; i < n; i++ {
		cache[i] = Accessible(acc, p.DestructibleEnemyTurns, hexgrid.Hex(i), p.DoubleWide, p.Side, p.CanUseGate, f)
	}

	if p.Flying {
		// getFlyingReachability (L1577-1594): geometric distance, no queue.
		for i := 0; i < n; i++ {
			if cache[i] {
				out.Predecessors[i] = p.Start
				out.Distances[i] = f.Distance(p.Start, hexgrid.Hex(i))
			}
		}
		return out
	}

	// isInObstacle(cur) on the checkParams: ignoreKnownAccessible = true.
	inObstacle := func(h hexgrid.Hex) bool {
		for _, u := range f.UnitHexes(h, p.DoubleWide, p.Side) {
			if containsHex2(known, u) {
				continue
			}
			if stoppers[u] {
				// isInObstacle L1415-1422: GATE_BRIDGE blocks only while the
				// gate is not DESTROYED and the mover cannot use the gate.
				if u == GateBridge {
					if p.GateState != GateDestroyed && !p.CanUseGate {
						return true
					}
					continue
				}
				return true
			}
		}
		return false
	}

	// FIFO queue: slice with head index (hexq).
	queue := make([]hexgrid.Hex, 0, n)
	queue = append(queue, p.Start)
	out.Distances[start] = 0
	head := 0
	for head < len(queue) {
		cur := queue[head]
		head++
		if inObstacle(cur) {
			continue // walking stack can't step past the obstacles
		}
		costToNeighbour := out.Distances[cur] + 1
		for _, nb := range f.NeighbouringTiles(cur) {
			additionalCost := 0
			if p.BypassEnemyStacks && p.DestructibleEnemyTurns != nil && int(nb) < len(p.DestructibleEnemyTurns) {
				if turns := p.DestructibleEnemyTurns[nb]; turns >= 0 {
					additionalCost = int(turns)
				}
			}
			if cache[nb] && costToNeighbour+additionalCost < out.Distances[nb] {
				queue = append(queue, nb)
				out.Distances[nb] = costToNeighbour + additionalCost
				out.Predecessors[nb] = cur
			}
		}
	}
	return out
}

func containsHex2(list []hexgrid.Hex, h hexgrid.Hex) bool {
	for _, v := range list {
		if v == h {
			return true
		}
	}
	return false
}
