package path

import (
	"errors"
	"fmt"
)

// Terrain is a VCMI strategic-map terrain type (config/terrains.json order 0..9).
type Terrain int

const (
	TerrainDirt         Terrain = 0 // moveCost 100
	TerrainSand         Terrain = 1 // moveCost 150
	TerrainGrass        Terrain = 2 // moveCost 100
	TerrainSnow         Terrain = 3 // moveCost 150
	TerrainSwamp        Terrain = 4 // moveCost 175
	TerrainRough        Terrain = 5 // moveCost 125
	TerrainSubterranean Terrain = 6 // moveCost 100
	TerrainLava         Terrain = 7 // moveCost 100
	TerrainWater        Terrain = 8 // moveCost 100, impassable for land
	TerrainRock         Terrain = 9 // moveCost -1, impassable
)

// TerrainMoveCost is VCMI config/terrains.json "moveCost" (100 = one dirt tile).
// A negative value (-1, rock) means impassable.
func TerrainMoveCost(t Terrain) int {
	switch t {
	case TerrainDirt, TerrainGrass, TerrainSubterranean, TerrainLava, TerrainWater:
		return 100
	case TerrainSand, TerrainSnow:
		return 150
	case TerrainSwamp:
		return 175
	case TerrainRough:
		return 125
	case TerrainRock:
		return -1
	default:
		return -1
	}
}

// Road is a VCMI strategic-map road type (config/roads.json index 1..3).
type Road int

const (
	RoadNone        Road = 0
	RoadDirt        Road = 1 // dirtRoad, moveCost 75
	RoadGravel      Road = 2 // gravelRoad, moveCost 65
	RoadCobblestone Road = 3 // cobblestoneRoad, moveCost 50
)

// RoadMoveCost is VCMI config/roads.json "moveCost"; 0 for RoadNone.
func RoadMoveCost(r Road) int {
	switch r {
	case RoadDirt:
		return 75
	case RoadGravel:
		return 65
	case RoadCobblestone:
		return 50
	default:
		return 0
	}
}

// ErrInvalidSquareGrid is wrapped by NewSquareGrid for a bad size or a
// terrain/road slice whose length is not w*h.
var ErrInvalidSquareGrid = errors.New("path: invalid square grid")

// SquareGrid is the strategic-map adapter: a w×h square grid, node id =
// x + y*w, 8 neighbours (orthogonal + diagonal), VCMI terrain / road moveCost
// from CPathfinderHelper::getTileMovementCost and a diagonal step ×√2
// truncated to int (CPathfinder.cpp L699-708).
//
// # Cost of a step (VCMI CPathfinder.cpp L718-739)
//
//	int CPathfinderHelper::getTileMovementCost(const TerrainTile & dest, const TerrainTile & from, ...) const
//	{
//	    // if there is road both on dest and src tiles - use src road movement cost
//	    if(dest.hasRoad() && from.hasRoad())
//	        return from.getRoad()->movementCost;
//	    int baseMovementCost = ti->getMovementCostBase();        // 100
//	    int terrainMoveCost = from.getTerrain()->moveCost;
//	    ...
//	    return std::max(baseMovementCost, terrainMoveCost - terrainDiscout); // discount 0 here
//	}
//
// So the terrain/road cost is read from the SOURCE tile (the tile the hero is
// leaving): a step dirt→sand costs 100, sand→dirt costs 150; a step between
// two road tiles costs the source road (dirtRoad 75, gravelRoad 65,
// cobblestoneRoad 50); a road with no road on the other side is ignored and
// the source terrain cost applies. Then a diagonal step (dx != 0 && dy != 0)
// multiplies the cost by √2 and truncates: int(float64(c)*math.Sqrt2) —
// 100→141, 150→212, 175→247, 125→176, 75→106, 65→91, 50→70.
//
// TerrainWater (impassable for land) and TerrainRock (moveCost -1) are blocked. Terrain penalties
// / pathfinding discount / native-terrain bonus are NOT modelled (discount 0).
type SquareGrid struct {
	w, h    int
	terrain []Terrain
	road    []Road
	blocked []bool
}

// NewSquareGrid validates the slices (each must be len w*h; nil road means no
// roads) and returns the graph.
func NewSquareGrid(w, h int, terrain []Terrain, road []Road) (*SquareGrid, error) {
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("%w: size %dx%d must be positive", ErrInvalidSquareGrid, w, h)
	}
	n := w * h
	if len(terrain) != n {
		return nil, fmt.Errorf("%w: terrain has %d cells, want %d for %dx%d", ErrInvalidSquareGrid, len(terrain), n, w, h)
	}
	if road == nil {
		road = make([]Road, n)
	} else if len(road) != n {
		return nil, fmt.Errorf("%w: road has %d cells, want %d for %dx%d", ErrInvalidSquareGrid, len(road), n, w, h)
	}
	g := &SquareGrid{w: w, h: h, terrain: append([]Terrain(nil), terrain...), road: append([]Road(nil), road...)}
	g.blocked = make([]bool, n)
	for i := 0; i < n; i++ {
		if TerrainMoveCost(g.terrain[i]) < 0 || g.terrain[i] == TerrainWater {
			g.blocked[i] = true
		}
	}
	return g, nil
}

// Width is the number of columns.
func (g *SquareGrid) Width() int { return g.w }

// Height is the number of rows.
func (g *SquareGrid) Height() int { return g.h }

// Size implements Graph.
func (g *SquareGrid) Size() int { return g.w * g.h }

// Blocked implements Graph: out-of-grid or an impassable terrain (water, rock).
func (g *SquareGrid) Blocked(n int) bool {
	if n < 0 || n >= g.w*g.h {
		return true
	}
	return g.blocked[n]
}

// TerrainAt returns the terrain of node n (0 when out of range).
func (g *SquareGrid) TerrainAt(n int) Terrain {
	if n < 0 || n >= len(g.terrain) {
		return 0
	}
	return g.terrain[n]
}

// RoadAt returns the road of node n (RoadNone when out of range).
func (g *SquareGrid) RoadAt(n int) Road {
	if n < 0 || n >= len(g.road) {
		return RoadNone
	}
	return g.road[n]
}

// XY converts (x, y) to a node id and whether it is in the grid.
func (g *SquareGrid) XY(x, y int) (int, bool) {
	if x < 0 || x >= g.w || y < 0 || y >= g.h {
		return 0, false
	}
	return x + y*g.w, true
}

// Coords converts a node id back to (x, y).
func (g *SquareGrid) Coords(n int) (x, y int) { return n % g.w, n / g.w }

// StepCost is the VCMI cost of the move from -> to, before blocking checks.
// from and to must be distinct 8-neighbours; diagonal steps are multiplied by
// √2 and truncated.
func (g *SquareGrid) StepCost(from, to int) (int, error) {
	if from < 0 || from >= g.Size() || to < 0 || to >= g.Size() {
		return 0, fmt.Errorf("%w: from=%d to=%d size=%d", ErrInvalidNode, from, to, g.Size())
	}
	fx, fy := g.Coords(from)
	tx, ty := g.Coords(to)
	dx, dy := tx-fx, ty-fy
	if dx < -1 || dx > 1 || dy < -1 || dy > 1 || (dx == 0 && dy == 0) {
		return 0, fmt.Errorf("path: %d (%d,%d) and %d (%d,%d) are not neighbours", from, fx, fy, to, tx, ty)
	}
	base := g.baseCost(from, to)
	if dx != 0 && dy != 0 {
		return DiagonalCost(base), nil
	}
	return base, nil
}

// baseCost is getTileMovementCost(dest=to, from=from) without the diagonal
// factor: both tiles have a road → source road cost; otherwise the source
// terrain moveCost.
func (g *SquareGrid) baseCost(from, to int) int {
	rFrom, rTo := g.road[from], g.road[to]
	if rFrom != RoadNone && rTo != RoadNone {
		if c := RoadMoveCost(rFrom); c > 0 {
			return c
		}
	}
	c := TerrainMoveCost(g.terrain[from])
	if c < 0 {
		c = 100 // source impassable — blocked anyway; keep the arithmetic defined
	}
	return c
}

// Neighbors implements Graph: the up to 8 surrounding cells that are inside
// the grid and not blocked, each with its VCMI step cost.
func (g *SquareGrid) Neighbors(n int) []Edge {
	if g.Blocked(n) {
		return nil
	}
	x, y := g.Coords(n)
	out := make([]Edge, 0, 8)
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			nx, ny := x+dx, y+dy
			if nx < 0 || nx >= g.w || ny < 0 || ny >= g.h {
				continue
			}
			to := nx + ny*g.w
			if g.blocked[to] {
				continue
			}
			base := g.baseCost(n, to)
			cost := base
			if dx != 0 && dy != 0 {
				cost = DiagonalCost(base)
			}
			out = append(out, Edge{To: to, Cost: cost})
		}
	}
	return out
}

var _ Graph = (*SquareGrid)(nil)

// NewSquareGridFromRows builds a grid from height rows of width characters:
//
//	'.' dirt  'g' grass  's' sand  'n' snow  'w' swamp  'r' rough
//	'l' lava   '~' water  'x' rock
//	'1'/'2'/'3' = dirt/gravel/cobblestone road laid over dirt
//
// It is a convenience for tests and small demos; every row must have the same
// width.
func NewSquareGridFromRows(w int, rows []string) (*SquareGrid, error) {
	h := len(rows)
	if h == 0 {
		return nil, fmt.Errorf("%w: no rows", ErrInvalidSquareGrid)
	}
	terrain := make([]Terrain, 0, w*h)
	road := make([]Road, 0, w*h)
	for y, row := range rows {
		rs := []rune(row)
		if len(rs) != w {
			return nil, fmt.Errorf("%w: row %d has %d cells, want %d", ErrInvalidSquareGrid, y, len(rs), w)
		}
		for x, ch := range rs {
			var t Terrain
			var rd Road
			switch ch {
			case '.':
				t = TerrainDirt
			case 'g':
				t = TerrainGrass
			case 's':
				t = TerrainSand
			case 'n':
				t = TerrainSnow
			case 'w':
				t = TerrainSwamp
			case 'r':
				t = TerrainRough
			case 'l':
				t = TerrainLava
			case '~':
				t = TerrainWater
			case 'x':
				t = TerrainRock
			case '1':
				t, rd = TerrainDirt, RoadDirt
			case '2':
				t, rd = TerrainDirt, RoadGravel
			case '3':
				t, rd = TerrainDirt, RoadCobblestone
			default:
				return nil, fmt.Errorf("%w: row %d col %d: unknown cell %q", ErrInvalidSquareGrid, y, x, string(ch))
			}
			terrain = append(terrain, t)
			road = append(road, rd)
		}
	}
	return NewSquareGrid(w, h, terrain, road)
}
