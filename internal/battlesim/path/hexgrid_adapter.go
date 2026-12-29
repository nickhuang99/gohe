package path

import (
	"fmt"

	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

// HexGrid adapts a hexgrid.Field to the Graph interface: node id = hexgrid.Hex
// linear index, 6 neighbours (hexgrid.Field.NeighbouringTiles), every edge
// cost 1. Side columns (x=0 and x=w-1), out-of-field hexes and obstacles are
// blocked — exactly the tiles hexgrid.BuildAccessibility marks non-accessible
// with no stacks.
//
// With unit costs the Dijkstra distances of ShortestPath equal
// hexgrid.Field.Reachability's BFS distances element for element for a
// single-hex, non-flying stack (see hexgrid_test.go in this package).
//
// HexGrid does not modify hexgrid.Reachability or hexgrid.Field.
type HexGrid struct {
	f         *hexgrid.Field
	obstacles []hexgrid.Hex
	ob        map[hexgrid.Hex]bool
}

// HexGrid wraps f with the given obstacle hexes (side-column / invalid
// obstacles are ignored here — hexgrid.Field.CheckObstacles is the validator).
func NewHexGrid(f *hexgrid.Field, obstacles []hexgrid.Hex) *HexGrid {
	ob := make(map[hexgrid.Hex]bool, len(obstacles))
	for _, h := range obstacles {
		ob[h] = true
	}
	return &HexGrid{f: f, obstacles: obstacles, ob: ob}
}

// Size implements Graph.
func (g *HexGrid) Size() int { return g.f.Size() }

// Blocked implements Graph: true for out-of-field hexes, the two side columns
// and obstacles.
func (g *HexGrid) Blocked(h int) bool {
	hh := hexgrid.Hex(h)
	if !g.f.Available(hh) {
		return true
	}
	return g.ob[hh]
}

// Neighbors implements Graph: the field's available neighbours that are not
// blocked, each at cost 1.
func (g *HexGrid) Neighbors(h int) []Edge {
	hh := hexgrid.Hex(h)
	if g.Blocked(h) {
		return nil
	}
	nbs := g.f.NeighbouringTiles(hh)
	out := make([]Edge, 0, len(nbs))
	for _, n := range nbs {
		if g.ob[n] {
			continue
		}
		out = append(out, Edge{To: int(n), Cost: 1})
	}
	return out
}

// Field returns the wrapped field.
func (g *HexGrid) Field() *hexgrid.Field { return g.f }

// Obstacles returns the obstacle list the graph was built with.
func (g *HexGrid) Obstacles() []hexgrid.Hex { return g.obstacles }

// compile-time interface check.
var _ Graph = (*HexGrid)(nil)

func (g *HexGrid) String() string {
	return fmt.Sprintf("path.HexGrid{%dx%d, %d obstacles}", g.f.Width(), g.f.Height(), len(g.ob))
}
