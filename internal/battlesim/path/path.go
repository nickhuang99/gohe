// Package path is GH R5: one unified pathfinding interface for both the
// tactical hex grid (hexgrid.Field: 6 neighbours, step cost 1, BFS
// Reachability semantics) and the strategic square map (8 neighbours, VCMI
// terrain / road moveCost, diagonal ×√2).
//
// # The interface
//
// A Graph is a finite set of nodes 0..Size-1 and the moves out of each node:
//
//	Neighbors(n) []Edge   // the moves out of n, each with its integer Cost
//	Blocked(n) bool       // n may not be entered or left
//
// ShortestPath is a plain Dijkstra (binary heap, integer costs) returning the
// cheapest path from->to (inclusive) and its total cost.
//
// # Why an interface with a per-edge cost and not a cost array
//
// The strategic leg's per-step cost is not a property of the destination tile
// alone: VCMI CPathfinderHelper::getTileMovementCost uses the road on the
// SOURCE tile when both tiles have a road (lib/pathfinder/CPathfinder.cpp
// L718-722: "if there is road both on dest and src tiles - use src road
// movement cost"), and a diagonal step is base × √2. A Graph therefore
// returns edges (neighbour, cost) computed from the move's own endpoints.
//
// # Two adapters
//
//	HexGrid(f *hexgrid.Field, obstacles []hexgrid.Hex) Graph
//	    hexgrid.Field → 6-neighbour graph, every edge cost 1, side columns
//	    (x=0, x=w-1) and obstacles blocked. With cost 1 Dijkstra's distances
//	    equal hexgrid.Reachability's BFS distances element for element.
//	NewSquareGrid(w, h int, terrain []Terrain, road []Road) (*SquareGrid, error)
//	    strategic square map → 8-neighbour graph using VCMI's terrain moveCost
//	    (dirt 100, sand 150, grass 100, snow 150, swamp 175, rough 125,
//	    subterranean 100, lava 100; water/rock blocked) and road cost
//	    (dirtRoad 75, gravelRoad 65, cobblestoneRoad 50), diagonal ×√2
//	    truncated to int exactly as CPathfinder's static_cast<int>(cost*M_SQRT2).
//
// Neither adapter changes hexgrid.Reachability: the tactical battle code keeps
// running on the BFS it has today.
package path

import (
	"container/heap"
	"errors"
	"fmt"
	"math"
)

// ErrInvalidNode is returned by ShortestPath when from or to is outside the
// graph (or from/to is a blocked node).
var ErrInvalidNode = errors.New("path: invalid node")

// ErrNoPath is returned by ShortestPath when to is unreachable from from
// within maxCost.
var ErrNoPath = errors.New("path: no path within maxCost")

// Edge is one move out of a node: the destination node and its cost.
type Edge struct {
	To   int
	Cost int
}

// Graph is a finite directed graph over node ids 0..Size-1.
type Graph interface {
	// Size is the number of nodes.
	Size() int
	// Neighbors returns the moves out of n (may be nil for an isolated node).
	Neighbors(n int) []Edge
	// Blocked reports whether n may not be used (entered or left).
	Blocked(n int) bool
}

// ShortestPath is a Dijkstra shortest path from `from` to `to` over a graph
// with non-negative integer edge costs.
//
// maxCost < 0 means "unlimited"; otherwise edges that would take the running
// cost above maxCost are not relaxed and a path whose cost exceeds maxCost is
// not found (ErrNoPath).
//
// It returns the path node list from->…->to (inclusive; [from] with cost 0
// when from == to) and the total cost. Errors:
//
//   - ErrInvalidNode (wrapped) when from or to is out of range, blocked, or
//     when an edge points at an out-of-range node;
//   - ErrNoPath (wrapped) when to is not reachable within maxCost;
//   - an error for a negative edge cost (Dijkstra requires non-negative).
func ShortestPath(g Graph, from, to, maxCost int) ([]int, int, error) {
	n := g.Size()
	if n < 0 || from < 0 || from >= n || to < 0 || to >= n {
		return nil, 0, fmt.Errorf("%w: from=%d to=%d size=%d", ErrInvalidNode, from, to, n)
	}
	if g.Blocked(from) || g.Blocked(to) {
		return nil, 0, fmt.Errorf("%w: from=%d (blocked=%v) to=%d (blocked=%v)", ErrInvalidNode, from, g.Blocked(from), to, g.Blocked(to))
	}
	if from == to {
		return []int{from}, 0, nil
	}

	const inf = math.MaxInt
	dist := make([]int, n)
	pred := make([]int, n)
	for i := range dist {
		dist[i] = inf
		pred[i] = -1
	}
	dist[from] = 0

	pq := &priorityQueue{}
	heap.Init(pq)
	heap.Push(pq, pqItem{node: from, dist: 0})

	for pq.Len() > 0 {
		cur := heap.Pop(pq).(pqItem)
		if cur.dist != dist[cur.node] {
			continue // stale heap entry
		}
		if cur.node == to {
			break
		}
		for _, e := range g.Neighbors(cur.node) {
			if e.To < 0 || e.To >= n {
				return nil, 0, fmt.Errorf("%w: edge %d -> %d is out of range (size=%d)", ErrInvalidNode, cur.node, e.To, n)
			}
			if e.Cost < 0 {
				return nil, 0, fmt.Errorf("path: negative edge cost %d (%d -> %d) — Dijkstra requires non-negative costs", e.Cost, cur.node, e.To)
			}
			if g.Blocked(e.To) {
				continue
			}
			nd := cur.dist + e.Cost
			if maxCost >= 0 && nd > maxCost {
				continue
			}
			if nd < dist[e.To] {
				dist[e.To] = nd
				pred[e.To] = cur.node
				heap.Push(pq, pqItem{node: e.To, dist: nd})
			}
		}
	}

	if dist[to] == inf {
		return nil, 0, fmt.Errorf("%w: from=%d to=%d maxCost=%d", ErrNoPath, from, to, maxCost)
	}
	path := []int{to}
	for cur := to; cur != from; {
		cur = pred[cur]
		if cur < 0 {
			return nil, 0, fmt.Errorf("%w: broken predecessor chain from=%d to=%d", ErrNoPath, from, to)
		}
		path = append(path, cur)
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path, dist[to], nil
}

type pqItem struct {
	node int
	dist int
}

type priorityQueue []pqItem

func (p priorityQueue) Len() int           { return len(p) }
func (p priorityQueue) Less(i, j int) bool { return p[i].dist < p[j].dist }
func (p priorityQueue) Swap(i, j int)      { p[i], p[j] = p[j], p[i] }
func (p *priorityQueue) Push(x any)        { *p = append(*p, x.(pqItem)) }
func (p *priorityQueue) Pop() any {
	old := *p
	it := old[len(old)-1]
	*p = old[:len(old)-1]
	return it
}

// DiagonalCost applies VCMI CPathfinder's diagonal factor: the integer
// truncation of cost × √2 (CPathfinder.cpp L701-702
// `static_cast<int>(movementCost * M_SQRT2)`). It is exported so callers can
// predict the strategic grid's edge cost for a diagonal step.
func DiagonalCost(cost int) int {
	return int(float64(cost) * math.Sqrt2)
}
