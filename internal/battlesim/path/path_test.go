package path

import (
	"errors"
	"math"
	"testing"
)

// edgeGraph is a hand-built Graph for the generic Dijkstra tests.
type edgeGraph struct {
	edges   [][]Edge
	blocked []bool
}

func (g *edgeGraph) Size() int              { return len(g.edges) }
func (g *edgeGraph) Neighbors(n int) []Edge { return g.edges[n] }
func (g *edgeGraph) Blocked(n int) bool     { return n < 0 || n >= len(g.blocked) || g.blocked[n] }

// 0 -1- 1 -1- 2 -10- 4
//
//	\1- 3 -1-/
func TestShortestPathBasic(t *testing.T) {
	g := &edgeGraph{
		edges: [][]Edge{
			{{1, 1}, {3, 1}},
			{{2, 1}},
			{{4, 10}},
			{{2, 1}},
			nil,
		},
		blocked: make([]bool, 5),
	}
	got, dist, err := ShortestPath(g, 0, 4, -1)
	if err != nil {
		t.Fatalf("ShortestPath: %v", err)
	}
	if dist != 12 {
		t.Errorf("dist = %d, want 12 (1+1+10)", dist)
	}
	if len(got) != 4 || got[0] != 0 || got[3] != 4 || got[2] != 2 {
		t.Errorf("path = %v, want 4 nodes 0 … 2 4", got)
	}

	// maxCost below the shortest distance → ErrNoPath.
	if _, _, err := ShortestPath(g, 0, 4, 11); !errors.Is(err, ErrNoPath) {
		t.Errorf("maxCost=11 err = %v, want ErrNoPath", err)
	}
	// maxCost exactly at the distance → found.
	if _, d, err := ShortestPath(g, 0, 4, 12); err != nil || d != 12 {
		t.Errorf("maxCost=12: dist=%d err=%v, want 12,nil", d, err)
	}
	// A closer target passes its own maxCost.
	if _, d, err := ShortestPath(g, 0, 2, 3); err != nil || d != 2 {
		t.Errorf("maxCost=3 to 2: dist=%d err=%v, want 2,nil", d, err)
	}

	// from == to → [from], 0.
	p, d, err := ShortestPath(g, 2, 2, 0)
	if err != nil || d != 0 || len(p) != 1 || p[0] != 2 {
		t.Errorf("from==to: p=%v d=%d err=%v", p, d, err)
	}
}

func TestShortestPathPreferredRoute(t *testing.T) {
	// 0 -> 1 -> 2 costs 1+1 = 2; 0 -> 2 direct costs 5 → must pick 0,1,2.
	g := &edgeGraph{
		edges: [][]Edge{
			{{1, 1}, {2, 5}},
			{{2, 1}},
			nil,
		},
		blocked: make([]bool, 3),
	}
	got, dist, err := ShortestPath(g, 0, 2, -1)
	if err != nil {
		t.Fatal(err)
	}
	if dist != 2 || len(got) != 3 || got[0] != 0 || got[1] != 1 || got[2] != 2 {
		t.Errorf("path=%v dist=%d, want [0 1 2] 2", got, dist)
	}
}

func TestShortestPathErrors(t *testing.T) {
	g := &edgeGraph{
		edges: [][]Edge{
			{{1, 1}},
			nil,
			nil,
		},
		blocked: []bool{false, false, true},
	}
	if _, _, err := ShortestPath(g, -1, 1, -1); !errors.Is(err, ErrInvalidNode) {
		t.Errorf("from=-1 err=%v, want ErrInvalidNode", err)
	}
	if _, _, err := ShortestPath(g, 0, 3, -1); !errors.Is(err, ErrInvalidNode) {
		t.Errorf("to=3 err=%v, want ErrInvalidNode", err)
	}
	// Blocked target → invalid, not "no path".
	if _, _, err := ShortestPath(g, 0, 2, -1); !errors.Is(err, ErrInvalidNode) {
		t.Errorf("blocked target err=%v, want ErrInvalidNode", err)
	}
	// Unreachable (no edges to 2) → ErrNoPath.
	g2 := &edgeGraph{
		edges:   [][]Edge{{{1, 1}}, nil, nil},
		blocked: make([]bool, 3),
	}
	if _, _, err := ShortestPath(g2, 0, 2, -1); !errors.Is(err, ErrNoPath) {
		t.Errorf("unreachable err=%v, want ErrNoPath", err)
	}
	// Negative edge cost → error.
	g3 := &edgeGraph{
		edges:   [][]Edge{{{1, -3}}, nil},
		blocked: make([]bool, 2),
	}
	if _, _, err := ShortestPath(g3, 0, 1, -1); err == nil {
		t.Error("negative edge cost: want error, got nil")
	}
	// Out-of-range edge endpoint → ErrInvalidNode.
	g4 := &edgeGraph{
		edges:   [][]Edge{{{9, 1}}, nil},
		blocked: make([]bool, 2),
	}
	if _, _, err := ShortestPath(g4, 0, 1, -1); !errors.Is(err, ErrInvalidNode) {
		t.Errorf("out-of-range edge err=%v, want ErrInvalidNode", err)
	}
}

func TestShortestPathBlockedSkipped(t *testing.T) {
	// 0 -> 1 (1), 0 -> 2 (1), 1 -> 3 (1), 2 -> 3 (1); node 1 blocked → path via 2.
	g := &edgeGraph{
		edges: [][]Edge{
			{{1, 1}, {2, 1}},
			{{3, 1}},
			{{3, 1}},
			nil,
		},
		blocked: []bool{false, true, false, false},
	}
	got, dist, err := ShortestPath(g, 0, 3, -1)
	if err != nil {
		t.Fatal(err)
	}
	if dist != 2 || len(got) != 3 || got[1] != 2 {
		t.Errorf("path=%v dist=%d, want [0 2 3] 2", got, dist)
	}
}

func TestDiagonalCost(t *testing.T) {
	cases := []struct {
		base, want int
	}{
		{100, 141}, // dirt/grass: 141.42
		{150, 212}, // sand/snow: 212.13
		{175, 247}, // swamp: 247.49
		{125, 176}, // rough: 176.78
		{75, 106},  // dirtRoad: 106.07
		{65, 91},   // gravelRoad: 91.92
		{50, 70},   // cobblestoneRoad: 70.71
	}
	for _, c := range cases {
		if got := DiagonalCost(c.base); got != c.want {
			t.Errorf("DiagonalCost(%d) = %d, want %d", c.base, got, c.want)
		}
		if got := int(float64(c.base) * math.Sqrt2); got != c.want {
			t.Errorf("reference int(%d*sqrt2) = %d, want %d", c.base, got, c.want)
		}
	}
}
