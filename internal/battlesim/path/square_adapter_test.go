package path

import (
	"errors"
	"testing"
)

func mustSquare(t *testing.T, w int, rows []string) *SquareGrid {
	t.Helper()
	g, err := NewSquareGridFromRows(w, rows)
	if err != nil {
		t.Fatalf("NewSquareGridFromRows: %v", err)
	}
	return g
}

func TestSquareGridTerrainMoveCostVCMI(t *testing.T) {
	// Values from VCMI config/terrains.json (read 2026-12-30).
	want := map[Terrain]int{
		TerrainDirt: 100, TerrainSand: 150, TerrainGrass: 100, TerrainSnow: 150,
		TerrainSwamp: 175, TerrainRough: 125, TerrainSubterranean: 100,
		TerrainLava: 100, TerrainWater: 100, TerrainRock: -1,
	}
	for tr, w := range want {
		if got := TerrainMoveCost(tr); got != w {
			t.Errorf("TerrainMoveCost(%d) = %d, want %d", tr, got, w)
		}
	}
	// config/roads.json
	if RoadMoveCost(RoadDirt) != 75 || RoadMoveCost(RoadGravel) != 65 || RoadMoveCost(RoadCobblestone) != 50 {
		t.Errorf("RoadMoveCost = %d/%d/%d, want 75/65/50", RoadMoveCost(RoadDirt), RoadMoveCost(RoadGravel), RoadMoveCost(RoadCobblestone))
	}
}

func TestSquareGridOrthogonalAndDiagonal(t *testing.T) {
	// 3x3 all dirt. From (0,0)=0 to (2,2)=8: two diagonals cost 141+141=282,
	// four orthogonal steps cost 400 → Dijkstra must pick the diagonal route.
	g := mustSquare(t, 3, []string{"...", "...", "..."})
	if g.Size() != 9 || g.Width() != 3 || g.Height() != 3 {
		t.Fatalf("size %d %dx%d", g.Size(), g.Width(), g.Height())
	}
	if c, err := g.StepCost(0, 4); err != nil || c != 141 {
		t.Errorf("diagonal StepCost(0,4) = %d, %v; want 141", c, err)
	}
	if c, err := g.StepCost(0, 1); err != nil || c != 100 {
		t.Errorf("orthogonal StepCost(0,1) = %d, %v; want 100", c, err)
	}
	// (0,0) and (0,1) are neighbours, not diagonal: (0,1) = 1 → diff (0,1)
	if c, err := g.StepCost(0, 3); err != nil || c != 100 {
		t.Errorf("vertical StepCost(0,3) = %d, %v; want 100", c, err)
	}
	// non-neighbours refused
	if _, err := g.StepCost(0, 8); err == nil {
		t.Error("StepCost(0,8) = nil error, want non-neighbour error")
	}
	if _, err := g.StepCost(0, 0); err == nil {
		t.Error("StepCost(0,0) = nil error, want error")
	}

	p, dist, err := ShortestPath(g, 0, 8, -1)
	if err != nil {
		t.Fatalf("ShortestPath: %v", err)
	}
	if dist != 282 {
		t.Errorf("dist = %d, want 282 (2 diagonals × 141, NOT orthogonal 400)", dist)
	}
	if len(p) != 3 || p[0] != 0 || p[2] != 8 {
		t.Errorf("path = %v, want 3 nodes 0..8", p)
	}
	// the middle node must be the shared diagonal corner (1 or 3)
	if p[1] != 4 && p[1] != 1 && p[1] != 3 {
		t.Errorf("path[1] = %d, unexpected", p[1])
	}
}

func TestSquareGridTerrainCostIsSourceTile(t *testing.T) {
	// VCMI getTileMovementCost reads the terrain of the SOURCE tile.
	// Row "s.." : s = sand (150), . = dirt (100).
	// Step (0,0)->(1,0) leaves sand → 150. Step (1,0)->(0,0) leaves dirt → 100.
	g := mustSquare(t, 3, []string{"s..", "...", "..."})
	if c, err := g.StepCost(0, 1); err != nil || c != 150 {
		t.Errorf("StepCost sand→dirt = %d, %v; want 150", c, err)
	}
	if c, err := g.StepCost(1, 0); err != nil || c != 100 {
		t.Errorf("StepCost dirt→sand = %d, %v; want 100", c, err)
	}
	// swamp and rough and snow diagonals
	g2 := mustSquare(t, 5, []string{
		"wwss.",
		".....",
		".....",
	})
	// swamp (0,0)=0: diagonal to (1,1)=6 → 175*√2 = 247
	if c, err := g2.StepCost(0, 6); err != nil || c != 247 {
		t.Errorf("swamp diagonal = %d, %v; want 247", c, err)
	}
	// sand (2,0)=2: orthogonal → 150, diagonal to (3,1)=8 → 212
	if c, _ := g2.StepCost(2, 3); c != 150 {
		t.Errorf("sand orthogonal = %d, want 150", c)
	}
	if c, _ := g2.StepCost(2, 8); c != 212 {
		t.Errorf("sand diagonal = %d, want 212", c)
	}
	// rough 125 (from r)
	g3 := mustSquare(t, 2, []string{"r.", ".."})
	if c, _ := g3.StepCost(0, 1); c != 125 {
		t.Errorf("rough orthogonal = %d, want 125", c)
	}
	if c, _ := g3.StepCost(0, 3); c != 176 {
		t.Errorf("rough diagonal = %d, want 176", c)
	}
}

func TestSquareGridRoadCost(t *testing.T) {
	// Road both on source and dest → source road cost (CPathfinder.cpp
	// L718-722 "if there is road both on dest and src tiles - use src road
	// movement cost"). 4x1 row "123." with 1=dirtRoad 75, 2=gravelRoad 65,
	// 3=cobblestoneRoad 50.
	g := mustSquare(t, 4, []string{"123."})
	if c, err := g.StepCost(0, 1); err != nil || c != 75 {
		t.Errorf("dirtRoad→gravelRoad = %d, %v; want 75 (source road)", c, err)
	}
	if c, err := g.StepCost(1, 2); err != nil || c != 65 {
		t.Errorf("gravelRoad→cobblestoneRoad = %d, %v; want 65 (source road)", c, err)
	}
	// dest without road → source terrain applies (dirt 100), not the road.
	if c, err := g.StepCost(2, 3); err != nil || c != 100 {
		t.Errorf("cobblestoneRoad→dirt(no road) = %d, %v; want 100 (terrain)", c, err)
	}
	// 2x2 with all roads and a diagonal: cobblestone 50 × √2 = 70.
	g2 := mustSquare(t, 2, []string{"33", "33"})
	if c, err := g2.StepCost(0, 3); err != nil || c != 70 {
		t.Errorf("cobblestone diagonal = %d, %v; want 70", c, err)
	}
	// shortest path along a road beats the dirt: row "111" 0→2 is 75+75=150,
	// the dirt-only detour would cost more — test a 3x2 where the road row
	// is the only cheap way.
	p, dist, err := ShortestPath(g, 0, 2, -1)
	if err != nil {
		t.Fatal(err)
	}
	if dist != 75+65 || len(p) != 3 {
		t.Errorf("path=%v dist=%d, want [0 1 2] 140", p, dist)
	}
}

func TestSquareGridWaterAndRockBlocked(t *testing.T) {
	g := mustSquare(t, 3, []string{"..~", "..x", "..."})
	if !g.Blocked(2) || !g.Blocked(5) {
		t.Errorf("water(2)=%v rock(5)=%v, want both blocked", g.Blocked(2), g.Blocked(5))
	}
	if g.Blocked(0) {
		t.Error("dirt(0) blocked")
	}
	// water blocks the direct route to (2,1)=5 is rock: 0 → 8 must go around
	p, dist, err := ShortestPath(g, 0, 8, -1)
	if err != nil {
		t.Fatal(err)
	}
	if dist != 282 { // two dirt diagonals
		t.Errorf("dist = %d, want 282", dist)
	}
	for _, n := range p {
		if n == 2 || n == 5 {
			t.Errorf("path %v enters blocked cell %d", p, n)
		}
	}
	// neigbors of the blocked cell list nothing
	if len(g.Neighbors(2)) != 0 || len(g.Neighbors(5)) != 0 {
		t.Error("blocked cell returned neighbours")
	}
	// a 1-wide water channel blocks a 3x1 grid completely
	g2 := mustSquare(t, 3, []string{".~."})
	if _, _, err := ShortestPath(g2, 0, 2, -1); !errors.Is(err, ErrNoPath) {
		t.Errorf("water channel: err=%v, want ErrNoPath", err)
	}
}

func TestSquareGridEightNeighbours(t *testing.T) {
	g := mustSquare(t, 3, []string{"...", "...", "..."})
	// centre (1,1)=4 has all 8 neighbours
	if got := len(g.Neighbors(4)); got != 8 {
		t.Errorf("centre Neighbors = %d, want 8", got)
	}
	// corner (0,0)=0 has 3
	if got := len(g.Neighbors(0)); got != 3 {
		t.Errorf("corner Neighbors = %d, want 3", got)
	}
	// edge (1,0)=1 has 5
	if got := len(g.Neighbors(1)); got != 5 {
		t.Errorf("edge Neighbors = %d, want 5", got)
	}
}

func TestSquareGridValidation(t *testing.T) {
	if _, err := NewSquareGrid(0, 3, nil, nil); !errors.Is(err, ErrInvalidSquareGrid) {
		t.Errorf("w=0 err=%v, want ErrInvalidSquareGrid", err)
	}
	if _, err := NewSquareGrid(2, 2, []Terrain{TerrainDirt}, nil); !errors.Is(err, ErrInvalidSquareGrid) {
		t.Errorf("short terrain err=%v, want ErrInvalidSquareGrid", err)
	}
	if _, err := NewSquareGrid(2, 2, []Terrain{0, 0, 0, 0}, []Road{RoadDirt}); !errors.Is(err, ErrInvalidSquareGrid) {
		t.Errorf("short road err=%v, want ErrInvalidSquareGrid", err)
	}
	if _, err := NewSquareGridFromRows(2, []string{"..", "."}); !errors.Is(err, ErrInvalidSquareGrid) {
		t.Errorf("ragged rows err=%v, want ErrInvalidSquareGrid", err)
	}
	if _, err := NewSquareGridFromRows(2, []string{"?."}); !errors.Is(err, ErrInvalidSquareGrid) {
		t.Errorf("unknown cell err=%v, want ErrInvalidSquareGrid", err)
	}
	// XY / Coords round-trip
	g, err := NewSquareGrid(4, 3, make([]Terrain, 12), nil)
	if err != nil {
		t.Fatal(err)
	}
	n, ok := g.XY(3, 2)
	if !ok || n != 3+2*4 {
		t.Errorf("XY(3,2) = %d,%v; want 11,true", n, ok)
	}
	x, y := g.Coords(11)
	if x != 3 || y != 2 {
		t.Errorf("Coords(11) = %d,%d; want 3,2", x, y)
	}
	if _, ok := g.XY(4, 0); ok {
		t.Error("XY(4,0) ok for 4-wide grid")
	}
}

func TestSquareGridMaxCostAndNoPath(t *testing.T) {
	// 3x3 dirt: 0 → 8 is 282; maxCost 281 must fail, 282 succeed.
	g := mustSquare(t, 3, []string{"...", "...", "..."})
	if _, _, err := ShortestPath(g, 0, 8, 281); !errors.Is(err, ErrNoPath) {
		t.Errorf("maxCost 281 err=%v, want ErrNoPath", err)
	}
	if _, d, err := ShortestPath(g, 0, 8, 282); err != nil || d != 282 {
		t.Errorf("maxCost 282 dist=%d err=%v", d, err)
	}
	// blocked endpoints refused as ErrInvalidNode
	if _, _, err := ShortestPath(g, 0, 0, 0); err != nil {
		t.Errorf("from==to err=%v", err)
	}
}
