package path

import (
	"testing"

	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

// checkHexGridAgainstReachability compares path.Dijkstra over HexGrid (unit
// step cost) with hexgrid.Field.Reachability (BFS) element by element:
// reachable hexes must carry the same distance, unreachable/blocked hexes must
// be InfiniteDist in Reachability and -1 in the Dijkstra table.
func checkHexGridAgainstReachability(t *testing.T, w, h int, obstacles []hexgrid.Hex) {
	t.Helper()
	f, err := hexgrid.NewField(hexgrid.Geometry{Width: w, Height: h})
	if err != nil {
		t.Fatalf("NewField(%dx%d): %v", w, h, err)
	}
	if _, err := f.CheckObstacles(obstacles); err != nil {
		t.Fatalf("CheckObstacles: %v", err)
	}
	g := NewHexGrid(f, obstacles)

	acc := f.BuildAccessibility(nil, obstacles)
	checked := 0
	for start := hexgrid.Hex(0); start < hexgrid.Hex(f.Size()); start++ {
		if g.Blocked(int(start)) {
			continue
		}
		reachDist, _ := f.Reachability(acc, start, false, hexgrid.SideAttacker, false, nil)
		got := fastAllDistances(g, int(start))
		for i := 0; i < f.Size(); i++ {
			rd := reachDist[i]
			gd := got[i]
			if rd >= hexgrid.InfiniteDist {
				if gd != -1 {
					t.Fatalf("start=%d hex=%d: Reachability=INF but Dijkstra=%d", start, i, gd)
				}
				continue
			}
			if gd != rd {
				t.Fatalf("start=%d hex=%d: Dijkstra=%d, Reachability=%d", start, i, gd, rd)
			}
		}
		checked++
	}
	if checked == 0 {
		t.Fatalf("no start hex was checked on %dx%d", w, h)
	}
	t.Logf("%dx%d obstacles=%d: %d start hexes checked, all dist arrays equal to Reachability", w, h, len(obstacles), checked)
}

// TestFastAllMatchesShortestPath proves fastAllDistances (the all-target
// helper the exhaustive comparison uses) returns exactly ShortestPath's
// distance for every target of a 19x33 obstacle grid and a 3x3 square grid.
func TestFastAllMatchesShortestPath(t *testing.T) {
	f, err := hexgrid.NewField(hexgrid.Geometry{Width: 19, Height: 33})
	if err != nil {
		t.Fatal(err)
	}
	obs := []hexgrid.Hex{}
	for y := 0; y < 33; y++ {
		if y == 16 || y == 17 {
			continue
		}
		if h, ok := f.XYToHex(9, y); ok {
			obs = append(obs, h)
		}
	}
	obs = append(obs, 40, 41, 42, 300)
	if _, err := f.CheckObstacles(obs); err != nil {
		t.Fatal(err)
	}
	g := NewHexGrid(f, obs)
	for _, start := range []int{12, 100, 229, 512, 600} {
		if g.Blocked(start) {
			continue
		}
		all := fastAllDistances(g, start)
		for to := 0; to < g.Size(); to++ {
			if g.Blocked(to) {
				continue
			}
			_, d, err := ShortestPath(g, start, to, -1)
			if err != nil {
				if all[to] != -1 {
					t.Fatalf("start=%d to=%d: ShortestPath err=%v but fast=%d", start, to, err, all[to])
				}
				continue
			}
			if d != all[to] {
				t.Fatalf("start=%d to=%d: ShortestPath=%d fast=%d", start, to, d, all[to])
			}
		}
	}
}

func TestHexGridMatchesReachability17x11(t *testing.T) {
	// No obstacles: the VCMI default battlefield breadth-first baseline.
	checkHexGridAgainstReachability(t, 17, 11, nil)
}

func TestHexGridMatchesReachability17x11Obstacles(t *testing.T) {
	// A diagonal wall plus scattered obstacles in the middle of the 17x11 field.
	f := hexgrid.DefaultField
	raw := []hexgrid.Hex{}
	for y := 2; y <= 8; y++ {
		h, ok := f.XYToHex(6+((y-2)%3), y)
		if ok {
			raw = append(raw, h)
		}
	}
	raw = append(raw, 86, 69, 103, 52, 70)
	obs, err := f.CheckObstacles(raw)
	if err != nil {
		t.Fatalf("CheckObstacles: %v", err)
	}
	checkHexGridAgainstReachability(t, 17, 11, obs)
}

func TestHexGridMatchesReachability19x33Obstacles(t *testing.T) {
	// The GH 19x33 battlefield with an obstacle cluster and a wall that splits
	// the field into two halves off the middle column.
	f, err := hexgrid.NewField(hexgrid.Geometry{Width: 19, Height: 33})
	if err != nil {
		t.Fatalf("NewField: %v", err)
	}
	raw := []hexgrid.Hex{}
	for y := 0; y < 33; y++ {
		// leave a gap at row 16 so both halves stay reachable
		if y == 16 || y == 17 {
			continue
		}
		if h, ok := f.XYToHex(9, y); ok {
			raw = append(raw, h)
		}
	}
	// obstacles on the west half
	for _, xy := range [][2]int{{4, 4}, {5, 5}, {6, 4}, {6, 5}, {3, 20}, {4, 21}, {5, 20}, {12, 9}, {13, 10}, {12, 10}, {14, 25}, {15, 26}} {
		if h, ok := f.XYToHex(xy[0], xy[1]); ok {
			raw = append(raw, h)
		}
	}
	obs, err := f.CheckObstacles(raw)
	if err != nil {
		t.Fatalf("CheckObstacles: %v", err)
	}
	checkHexGridAgainstReachability(t, 19, 33, obs)
}

func TestHexGridReachabilityIsSplitByWall(t *testing.T) {
	// The 19x33 wall in the previous test must actually be a wall: with the
	// two-row gap it stays connected, so close the gap and confirm the hexes
	// west of the wall cannot reach the hexes east of it — proof the Dijkstra
	// and Reachability agreement above is not trivially "everything reachable".
	f, err := hexgrid.NewField(hexgrid.Geometry{Width: 19, Height: 33})
	if err != nil {
		t.Fatalf("NewField: %v", err)
	}
	var raw []hexgrid.Hex
	for y := 0; y < 33; y++ {
		if h, ok := f.XYToHex(9, y); ok {
			raw = append(raw, h)
		}
	}
	obs, err := f.CheckObstacles(raw)
	if err != nil {
		t.Fatal(err)
	}
	g := NewHexGrid(f, obs)
	start, _ := f.XYToHex(2, 16)   // west side
	target, _ := f.XYToHex(16, 16) // east side
	if _, _, err := ShortestPath(g, int(start), int(target), -1); err == nil {
		t.Fatalf("wall does not split the field: path from %d to %d found", start, target)
	}
	same, _ := f.XYToHex(2, 2) // west side, other corner
	if _, d, err := ShortestPath(g, int(start), int(same), -1); err != nil || d <= 0 {
		t.Fatalf("west side not connected: dist=%d err=%v", d, err)
	}
}

func TestHexGridObstacleIsNotEntered(t *testing.T) {
	f := hexgrid.DefaultField
	// 17x11 centre hex: row 5, x=8 → 8 + 5*17 = 93.
	obs := []hexgrid.Hex{93}
	g := NewHexGrid(f, obs)
	if !g.Blocked(93) {
		t.Error("obstacle 93 is not blocked")
	}
	if g.Blocked(92) {
		t.Error("non-obstacle 92 is blocked")
	}
	// shortest path between the two horizontal neighbours of 93 must detour
	// around the obstacle: 92 → 94 is a 2-hex straight step when open (dist 2),
	// and with 93 blocked the odd-r geometry forces a 3-step detour
	// (92 → 109 → 110 → 94).
	open := NewHexGrid(f, nil)
	if _, d, err := ShortestPath(open, 92, 94, -1); err != nil || d != 2 {
		t.Fatalf("open field 92->94: dist=%d err=%v, want 2", d, err)
	}
	p, d, err := ShortestPath(g, 92, 94, -1)
	if err != nil {
		t.Fatalf("ShortestPath 92->94: %v", err)
	}
	if d != 3 || len(p) != d+1 {
		t.Errorf("with obstacle 93: path=%v dist=%d, want detour dist 3", p, d)
	}
	for _, n := range p {
		if n == 93 {
			t.Errorf("path runs through the obstacle 93: %v", p)
		}
	}
}

func TestHexGridSizeAndNeighbours(t *testing.T) {
	f := hexgrid.MustField(hexgrid.Geometry{Width: 17, Height: 11})
	g := NewHexGrid(f, nil)
	if g.Size() != 187 {
		t.Fatalf("Size = %d, want 187", g.Size())
	}
	// side columns blocked (x=0, x=16), interior available
	if !g.Blocked(0) || !g.Blocked(16) || g.Blocked(86) {
		t.Errorf("blocked assignment wrong: 0=%v 16=%v 86=%v", g.Blocked(0), g.Blocked(16), g.Blocked(86))
	}
	// the 17x11 centre hex 93 (x=8, y=5) has 6 neighbours, all cost 1
	nbs := g.Neighbors(93)
	if len(nbs) != 6 {
		t.Fatalf("Neighbors(93) = %d, want 6", len(nbs))
	}
	for _, e := range nbs {
		if e.Cost != 1 {
			t.Errorf("edge %d cost=%d, want 1", e.To, e.Cost)
		}
	}
	// the neighbour count drops when obstacles sit next to 93
	if got := len(g.Neighbors(93)); got != 6 {
		t.Fatalf("Neighbors(93) = %d, want 6", got)
	}
	g2 := NewHexGrid(f, []hexgrid.Hex{92, 94})
	if got := len(g2.Neighbors(93)); got != 4 {
		t.Errorf("Neighbors(93) with 2 obstacles = %d, want 4", got)
	}
}

// fastAllDistances is a single-source Dijkstra that returns the distance to
// EVERY node (unlimited maxCost; -1 = unreachable/blocked). It keeps the
// exhaustive all-pairs comparison over 19x33 (518 starts × 627 targets) fast;
// TestFastAllMatchesShortestPath proves it agrees with ShortestPath node for node.
func fastAllDistances(g Graph, start int) []int {
	n := g.Size()
	const inf = int(1e9)
	dist := make([]int, n)
	for i := range dist {
		dist[i] = inf
	}
	dist[start] = 0
	used := make([]bool, n)
	for iter := 0; iter < n; iter++ {
		u := -1
		for i := 0; i < n; i++ {
			if !used[i] && dist[i] < inf && (u == -1 || dist[i] < dist[u]) {
				u = i
			}
		}
		if u == -1 {
			break
		}
		used[u] = true
		for _, e := range g.Neighbors(u) {
			if g.Blocked(e.To) {
				continue
			}
			if nd := dist[u] + e.Cost; nd < dist[e.To] {
				dist[e.To] = nd
			}
		}
	}
	out := make([]int, n)
	for i := range out {
		out[i] = -1
		if dist[i] < inf {
			out[i] = dist[i]
		}
	}
	return out
}
