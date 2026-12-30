package path

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

// GH R7: the VCMI makeBFS reference comparison.
//
// testdata/bfs-cases-1500.txt.gz  — 1500 deterministic cases (SplitMix64
//   generator, vcres_bfs --gen 1500 of the VC C2 line): random accessibility
//   (ACC/SIDE_COLUMN/ALIVE_STACK/OBSTACLE/GATE/UNAVAILABLE), start, double-wide,
//   side, canUseGate, flying, bypassEnemyStacks, destructibleEnemyTurns costs,
//   stoppers and knownAccessible. Protocol per line:
//   CASE id start dw side canUseGate flying bypass ignore gateState nstop
//        <stops...> 187 <acc...> 187 <turns...> nk <known...>
// testdata/bfs-vcmi-1500.txt.gz — the SAME 1500 cases run through the REAL
//   VCMI 1.8.0 headless harness (/home/nick/.gopi/sessions/
//   01a2c6a5-32fe-76bb-8b2e-d269168ca07f/vcmi_harness/vcmi_makebfs_harness.cpp
//   linked against the prebuilt libvcmi.so; VCMI source unmodified):
//   CASE id <187 distances> | <187 predecessors>
//   sha256 (uncompressed, 1500 lines) 40fcbd5ed7ab1fed0bc6d1a4b2f3a39b14ce16b3438d501fa1031e64e2660b31
//
// Both files are committed so `go test ./...` re-runs the comparison on any
// clone with no external binary.

const (
	refCaseFile  = "testdata/bfs-cases-1500.txt.gz"
	refVCMIFile  = "testdata/bfs-vcmi-1500.txt.gz"
	refCaseCount = 1500
)

type refCase struct {
	id         string
	start      int
	dw         int
	side       int
	canUseGate int
	flying     int
	bypass     int
	ignore     int
	gateState  int
	stops      []int
	acc        []int
	turns      []int16
	known      []int
}

func readGzipLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("gzip %s: %v", path, err)
	}
	defer zr.Close()
	var out []string
	sc := bufio.NewScanner(zr)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if sc.Text() != "" {
			out = append(out, sc.Text())
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}
	return out
}

func fields(t *testing.T, line string) []string {
	t.Helper()
	return strings.Fields(line)
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	v, err := strconv.Atoi(s)
	if err != nil {
		t.Fatalf("atoi %q: %v", s, err)
	}
	return v
}

func parseCase(t *testing.T, line string) refCase {
	t.Helper()
	f := fields(t, line)
	if len(f) < 11 || f[0] != "CASE" {
		t.Fatalf("bad case line prefix: %.60q", line)
	}
	c := refCase{id: f[1]}
	c.start = atoi(t, f[2])
	c.dw = atoi(t, f[3])
	c.side = atoi(t, f[4])
	c.canUseGate = atoi(t, f[5])
	c.flying = atoi(t, f[6])
	c.bypass = atoi(t, f[7])
	c.ignore = atoi(t, f[8])
	c.gateState = atoi(t, f[9])
	nstop := atoi(t, f[10])
	i := 11
	for k := 0; k < nstop; k++ {
		c.stops = append(c.stops, atoi(t, f[i]))
		i++
	}
	nacc := atoi(t, f[i])
	i++
	for k := 0; k < nacc; k++ {
		c.acc = append(c.acc, atoi(t, f[i]))
		i++
	}
	nt := atoi(t, f[i])
	i++
	for k := 0; k < nt; k++ {
		c.turns = append(c.turns, int16(atoi(t, f[i])))
		i++
	}
	nk := atoi(t, f[i])
	i++
	for k := 0; k < nk; k++ {
		c.known = append(c.known, atoi(t, f[i]))
		i++
	}
	if i != len(f) {
		t.Fatalf("case %s: %d trailing fields", c.id, len(f)-i)
	}
	return c
}

func parseVCMI(t *testing.T, line string) (id string, dist, pred []int) {
	t.Helper()
	f := fields(t, line)
	if len(f) != 2+2*hexgrid.Size+1 {
		t.Fatalf("bad VCMI result line: %d fields (want %d)", len(f), 2+2*hexgrid.Size+1)
	}
	id = f[1]
	if f[2+hexgrid.Size] != "|" {
		t.Fatalf("VCMI result: separator at %d = %q, want |", 2+hexgrid.Size, f[2+hexgrid.Size])
	}
	dist = make([]int, hexgrid.Size)
	pred = make([]int, hexgrid.Size)
	for k := 0; k < hexgrid.Size; k++ {
		dist[k] = atoi(t, f[2+k])
		pred[k] = atoi(t, f[3+hexgrid.Size+k])
	}
	return id, dist, pred
}

// TestMakeBFSMatchesVCMIReference runs all 1500 cases through MakeBFS on the
// 17x11 VCMI field and compares every one of the 187 distances and 187
// predecessors against the VCMI harness output, byte for byte.
func TestMakeBFSMatchesVCMIReference(t *testing.T) {
	cases := readGzipLines(t, refCaseFile)
	refs := readGzipLines(t, refVCMIFile)
	if len(cases) != refCaseCount || len(refs) != refCaseCount {
		t.Fatalf("cases=%d refs=%d, want %d each", len(cases), len(refs), refCaseCount)
	}
	field := hexgrid.DefaultField
	var totalHex, matchHex, matchCase int
	var mismatches []string
	for ci := 0; ci < len(cases); ci++ {
		c := parseCase(t, cases[ci])
		rid, wantDist, wantPred := parseVCMI(t, refs[ci])
		if rid != c.id {
			t.Fatalf("case %d: id %q vs ref %q", ci, c.id, rid)
		}
		p := MakeBFSParams{
			Start:                  hexgrid.Hex(c.start),
			DoubleWide:             c.dw != 0,
			Side:                   hexgrid.Side(c.side),
			CanUseGate:             c.canUseGate != 0,
			Flying:                 c.flying != 0,
			BypassEnemyStacks:      c.bypass != 0,
			IgnoreKnownAccessible:  c.ignore != 0,
			DestructibleEnemyTurns: c.turns,
			KnownAccessible:        hexToHexes(c.known),
			Stoppers:               hexToHexes(c.stops),
			GateState:              c.gateState,
		}
		got := MakeBFS(field, c.acc, p)
		ok := true
		for h := 0; h < hexgrid.Size; h++ {
			totalHex++
			gp := int(got.Predecessors[h])
			if got.Distances[h] == wantDist[h] && gp == wantPred[h] {
				matchHex++
			} else {
				ok = false
				if len(mismatches) < 10 {
					mismatches = append(mismatches, fmt.Sprintf("case %s hex %d: got dist=%d pred=%d, VCMI dist=%d pred=%d",
						c.id, h, got.Distances[h], gp, wantDist[h], wantPred[h]))
				}
			}
		}
		if ok {
			matchCase++
		}
	}
	if matchCase != refCaseCount {
		t.Fatalf("makeBFS vs VCMI: %d/%d cases identical, %d/%d hex cells (dist+pred) identical\n%s",
			matchCase, refCaseCount, matchHex, totalHex, strings.Join(mismatches, "\n"))
	}
	t.Logf("makeBFS vs VCMI 1.8.0 harness: %d/%d cases, %d/%d hex cells identical (distances+predecessors)",
		matchCase, refCaseCount, matchHex, totalHex)
}

func hexToHexes(in []int) []hexgrid.Hex {
	if len(in) == 0 {
		return nil
	}
	out := make([]hexgrid.Hex, len(in))
	for i, h := range in {
		out[i] = hexgrid.Hex(h)
	}
	return out
}

// TestMakeBFSGroundBFSSemantics pins the four VCMI behaviours the R5 Dijkstra
// arm did not have, on a tiny hand-built field (19x33 is too large for hand
// reasoning; use the 17x11 default).
func TestMakeBFSGroundBFSSemantics(t *testing.T) {
	f := hexgrid.DefaultField
	base := FromHexgridAccessibility(f.BaseAccessibility())
	// 1. plain ground BFS from (5,5) = hex 5+5*17 = 90.
	got := MakeBFS(f, base, MakeBFSParams{Start: 90})
	if got.Distances[90] != 0 {
		t.Errorf("start dist = %d, want 0", got.Distances[90])
	}
	if got.Predecessors[91] != 90 || got.Distances[91] != 1 {
		t.Errorf("right neighbour = dist %d pred %d, want 1, 90", got.Distances[91], got.Predecessors[91])
	}
	if got.Distances[85] != hexgrid.InfiniteDist || got.Predecessors[85] != hexgrid.Invalid {
		t.Errorf("side column hex 85 = dist %d pred %d, want INF/-1", got.Distances[85], got.Predecessors[85])
	}

	// 2. ALIVE_STACK blocks BFS unless DestructibleEnemyTurns[h] >= 0.
	acc := FromHexgridAccessibility(f.BaseAccessibility())
	acc[91] = AccAliveStack
	got = MakeBFS(f, acc, MakeBFSParams{Start: 90})
	if got.Distances[91] != hexgrid.InfiniteDist {
		t.Errorf("ALIVE_STACK (no turns) dist = %d, want INF", got.Distances[91])
	}
	turns := make([]int16, hexgrid.Size)
	for i := range turns {
		turns[i] = -1
	}
	turns[91] = 2
	got = MakeBFS(f, acc, MakeBFSParams{Start: 90, DestructibleEnemyTurns: turns})
	if got.Distances[91] != 1 {
		// The tile is accessible (turns >= 0) at +1...
		t.Errorf("ALIVE_STACK (turns=2, bypass off) dist = %d, want 1", got.Distances[91])
	}
	got = MakeBFS(f, acc, MakeBFSParams{Start: 90, DestructibleEnemyTurns: turns, BypassEnemyStacks: true})
	if got.Distances[91] != 3 { // 1 + 2 turns
		t.Errorf("ALIVE_STACK (turns=2, bypass on) dist = %d, want 3", got.Distances[91])
	}

	// 3. stoppers: a stopped hex carries its distance but does not expand;
	// a stopper on the mover's own knownAccessible hex is ignored.
	mid := hexgrid.Hex(106) // (4,6)
	got = MakeBFS(f, base, MakeBFSParams{Start: 90, Stoppers: []hexgrid.Hex{mid}})
	if got.Distances[mid] == hexgrid.InfiniteDist {
		t.Fatalf("stopped hex %d never reached (want a finite distance)", mid)
	}
	// Its neighbours on the far side must be reached only around it (the
	// stopper can't be crossed), so the distance via it is not usable.
	if got.Distances[123] == got.Distances[mid]+1 {
		t.Errorf("stopper %d expanded to its neighbour 123 (dist %d)", mid, got.Distances[123])
	}
	got = MakeBFS(f, base, MakeBFSParams{Start: 90, Stoppers: []hexgrid.Hex{90}})
	if got.Distances[91] != 1 {
		t.Errorf("stopper on start (knownAccessible) must be ignored: dist[91]=%d, want 1", got.Distances[91])
	}

	// 4. GATE requires CanUseGate.
	gate := hexgrid.Hex(95)
	accG := FromHexgridAccessibility(f.BaseAccessibility())
	accG[gate] = AccGate
	// Walk up to the gate from a neighbour of it, with the gate the ONLY way
	// through: just check the gate's own accessibility from its neighbour.
	nb := hexgrid.Hex(94) // (9,5) is a neighbour of 95? use the field's own neighbour list
	_ = nb
	var gateNb hexgrid.Hex = hexgrid.Invalid
	for _, n := range f.NeighbouringTiles(96) {
		if n == 96 {
			continue
		}
		gateNb = n
		break
	}
	_ = gateNb
	gotNo := MakeBFS(f, accG, MakeBFSParams{Start: 96})
	gotYes := MakeBFS(f, accG, MakeBFSParams{Start: 96, CanUseGate: true})
	if gotNo.Distances[gate] != hexgrid.InfiniteDist {
		t.Errorf("GATE with CanUseGate=false dist = %d, want INF", gotNo.Distances[gate])
	}
	if gotYes.Distances[gate] != 1 {
		t.Errorf("GATE with CanUseGate=true dist = %d, want 1", gotYes.Distances[gate])
	}

	// 5. flying: geometric distance to every accessible hex, predecessor=start.
	gotF := MakeBFS(f, base, MakeBFSParams{Start: 90, Flying: true})
	if gotF.Distances[90] != 0 || gotF.Predecessors[90] != 90 {
		t.Errorf("flying start: dist=%d pred=%d", gotF.Distances[90], gotF.Predecessors[90])
	}
	if gotF.Distances[91] != 1 || gotF.Predecessors[91] != 90 {
		t.Errorf("flying neighbour: dist=%d pred=%d, want 1, 90", gotF.Distances[91], gotF.Predecessors[91])
	}
	far := hexgrid.Hex(160) // (7,9)
	if gotF.Distances[far] != f.Distance(90, far) {
		t.Errorf("flying far: dist=%d, want geometric %d", gotF.Distances[far], f.Distance(90, far))
	}

	// 6. double-wide: the second hex (attacker: pos-1) must be accessible too.
	accD := FromHexgridAccessibility(f.BaseAccessibility())
	accD[89] = AccObstacle // occupiedHex(90, dw, attacker) = 89
	gotD := MakeBFS(f, accD, MakeBFSParams{Start: 90, DoubleWide: true, Side: hexgrid.SideAttacker})
	if gotD.Predecessors[90] != hexgrid.Invalid && gotD.Distances[90] != 0 {
		t.Logf("dw start: dist=%d pred=%d", gotD.Distances[90], gotD.Predecessors[90])
	}
	// VCMI seeds the start at distance 0 and expands it without consulting
	// the cache for the start itself: 91 is still reachable (its own footprint
	// 91+90 is accessible). What the cache does block is any tile whose
	// second hex is the obstacle: 88 (footprint 88+87 fine) vs 89 (89+88) —
	// 89 is an obstacle so cache[89]=false, cache[88] must be true.
	if gotD.Distances[91] != 1 {
		t.Errorf("double-wide mover: dist[91] = %d, want 1", gotD.Distances[91])
	}
	if gotD.Distances[89] != hexgrid.InfiniteDist {
		t.Errorf("double-wide mover: obstacle 89 reached: dist=%d", gotD.Distances[89])
	}
	// A tile whose second hex (tile-1 for attacker) is an obstacle is blocked:
	// put an obstacle on 92 and check the double-wide mover cannot stand on 93.
	accD2 := FromHexgridAccessibility(f.BaseAccessibility())
	accD2[92] = AccObstacle
	gotD2 := MakeBFS(f, accD2, MakeBFSParams{Start: 90, DoubleWide: true, Side: hexgrid.SideAttacker})
	if gotD2.Distances[93] != hexgrid.InfiniteDist {
		t.Errorf("double-wide mover: tile 93 (second hex 92 = obstacle) dist = %d, want INF", gotD2.Distances[93])
	}
}

// TestMakeBFSPredTreeIsolated checks every reachable hex has a predecessor
// that was reached and whose distance is smaller (except the start and the
// flying case) — a sanity invariant over a sample of the reference cases.
func TestMakeBFSPredTree(t *testing.T) {
	cases := readGzipLines(t, refCaseFile)
	for ci := 0; ci < 60; ci++ {
		c := parseCase(t, cases[ci])
		if c.flying != 0 {
			continue
		}
		p := MakeBFSParams{
			Start: hexgrid.Hex(c.start), DoubleWide: c.dw != 0, Side: hexgrid.Side(c.side),
			CanUseGate: c.canUseGate != 0, BypassEnemyStacks: c.bypass != 0,
			DestructibleEnemyTurns: c.turns, KnownAccessible: hexToHexes(c.known),
			Stoppers: hexToHexes(c.stops), GateState: c.gateState,
		}
		got := MakeBFS(hexgrid.DefaultField, c.acc, p)
		for h := 0; h < hexgrid.Size; h++ {
			if h == c.start || got.Distances[h] >= hexgrid.InfiniteDist {
				continue
			}
			pr := int(got.Predecessors[h])
			if pr < 0 || pr >= hexgrid.Size {
				t.Fatalf("case %s hex %d: reachable but predecessor=%d", c.id, h, pr)
			}
			if got.Distances[pr] >= got.Distances[h] {
				t.Fatalf("case %s hex %d: dist %d !< predecessor %d dist %d", c.id, h, got.Distances[h], pr, got.Distances[pr])
			}
		}
	}
}
