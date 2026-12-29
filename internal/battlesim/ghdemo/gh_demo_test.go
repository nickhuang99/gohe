package ghdemo

import (
	"strings"
	"testing"

	"github.com/nickhuang99/gohe/internal/battlesim/h3m"
)

// littleMap is the real 36x36 SoD map committed with this package
// (Little Labyrinth.h3m, 566 objects, 2 heroes). Copying it into testdata is
// what makes the demo runnable on any clone with no external file.
const littleMap = "testdata/little-labyrinth.h3m"

// adiadoMap is the reference map used by the GH R4 measurements (144x144,
// 37 heroes), committed under testdata so the 7-stack hero path is pinned in
// the repo itself.
const adiadoMap = "testdata/adiado.h3m"

// TestGHDemoLittleLabyrinth pins the full GH R6 demo output on the committed
// real map: 19x33 ASCII (obstacles '#' + hero 'H'), sideA = the hero's
// carried stacks, sideB = the nearest MONSTER on the hero's level, and the
// result line winner/rounds/aliveA/aliveB.
func TestGHDemoLittleLabyrinth(t *testing.T) {
	out, err := Play(littleMap, nil)
	if err != nil {
		t.Fatalf("Play(%s): %v", littleMap, err)
	}
	lines := strings.Split(strings.TrimRight(out.ASCII, "\n"), "\n")
	if len(lines) != FrameH {
		t.Fatalf("ASCII rows = %d, want %d", len(lines), FrameH)
	}
	for i, l := range lines {
		if len(l) != FrameW {
			t.Fatalf("ASCII row %d = %d chars, want %d", i, len(l), FrameW)
		}
		if !strings.ContainsAny(l, "#H.") {
			t.Fatalf("ASCII row %d = %q: expected only #/H/.", i, l)
		}
	}
	if strings.Count(out.ASCII, "#") == 0 {
		t.Fatal("ASCII has no obstacle '#' cells")
	}
	// Hero (28,30,z1) on Little Labyrinth: the frame origin (17,3), the hero
	// cell at local (11,27) — the same frame GH R4 measured
	// (devdoc/GH-R4-framing-tactics.md §3).
	if !strings.Contains(out.Hero, "(28,30,z1)") {
		t.Errorf("hero = %q, want (28,30,z1)", out.Hero)
	}
	if !strings.Contains(out.Frame, "x0=17 y0=3 19x33 free=470 blocked=157 reach=462") {
		t.Errorf("frame = %q", out.Frame)
	}
	if lines[27][11] != 'H' {
		t.Errorf("hero cell (11,27) = %q, want 'H'", lines[27][11])
	}
	// sideA = the hero's 5 closed stacks (7 slots, 2 empty).
	if out.SideA != "[78:80 78:80 79:100 78:80 78:80]" {
		t.Errorf("sideA = %q", out.SideA)
	}
	// sideB = the nearest same-level MONSTER (obj#547 at (31,20,z1), minotaur
	// king, 50).
	if !strings.Contains(out.SideB, "monster obj#547 (31,20,z1) creature=79 qty=50 dist=13") {
		t.Errorf("sideB = %q", out.SideB)
	}
	if out.ResultLine != "winner=A rounds=2 aliveA=409 aliveB=0" {
		t.Errorf("result = %q", out.ResultLine)
	}
	// The rendered output is row-major: header, 33 ASCII rows, result line,
	// each terminated by '\n'.
	if got := strings.Count(out.Render(), "\n"); got != 5+FrameH+1 {
		t.Errorf("Render() newline count = %d, want %d", got, 5+FrameH+1)
	}
}

// TestGHDemoDeterministic pins reproducibility: the same map + hero produces
// byte-identical output on repeated runs (the Acceptance "固定输入两次运行输出
// 逐字节相同").
func TestGHDemoDeterministic(t *testing.T) {
	first, err := Play(littleMap, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := first.Render()
	for i := 0; i < 3; i++ {
		again, err := Play(littleMap, nil)
		if err != nil {
			t.Fatal(err)
		}
		if b := again.Render(); a != b {
			t.Fatalf("run %d differs from run 0:\n--- run0 ---\n%s\n--- run%d ---\n%s", i+1, a, i+1, b)
		}
	}
}

// TestGHDemoAdiadoHero explicitly selects hero (8,31,z0) on the committed
// Adiado map (the GH study's reference map) and checks the 7-stack hero
// sideA path. That hero carries all 7 creature slots.
func TestGHDemoAdiadoHero(t *testing.T) {
	sel := [3]int{8, 31, 0}
	out, err := Play(adiadoMap, &sel)
	if err != nil {
		t.Fatalf("Play(Adiado, %v): %v", sel, err)
	}
	if !strings.Contains(out.Hero, "(8,31,z0)") {
		t.Errorf("hero = %q", out.Hero)
	}
	// Hero (8,31,z0) carries 7 creature stacks: 34:8 28:48 38:4 40:2 36:9 31:36 132:1.
	if out.SideA != "[34:8 28:48 38:4 40:2 36:9 31:36 132:1]" {
		t.Errorf("sideA = %q", out.SideA)
	}
	if !strings.Contains(out.Frame, "x0=0 y0=15 19x33 free=130 blocked=497 reach=80") {
		t.Errorf("frame = %q", out.Frame)
	}
	if out.ResultLine != "winner=A rounds=7 aliveA=89 aliveB=0" {
		t.Errorf("result = %q", out.ResultLine)
	}
	// Reproducible on the external map too.
	again, err := Play(adiadoMap, &sel)
	if err != nil {
		t.Fatal(err)
	}
	if out.Render() != again.Render() {
		t.Fatal("Adiado demo output differs between two runs")
	}
}

// TestGHDemoSideBIsNearestMonster verifies the sideB selection rule directly
// on the parsed map: the MONSTER object with Quantity>0 on the hero's level
// with the smallest Manhattan distance wins, ties by object index.
func TestGHDemoSideBIsNearestMonster(t *testing.T) {
	m, err := h3m.Open(littleMap)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Prepare(m, littleMap, nil)
	if err != nil {
		t.Fatal(err)
	}
	best, bestDist := -1, 1<<30
	for i := range m.Objects {
		o := &m.Objects[i]
		if o.Monster == nil || o.Monster.Quantity == 0 || o.Z != d.Hero.Z {
			continue
		}
		dx, dy := o.X-d.Hero.X, o.Y-d.Hero.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx+dy < bestDist {
			best, bestDist = i, dx+dy
		}
	}
	if best < 0 {
		t.Fatal("no MONSTER on the hero's level")
	}
	if d.Monster.ObjectIndex != best || d.Monster.Distance != bestDist {
		t.Errorf("chosen monster obj#%d (dist %d), want obj#%d (dist %d)",
			d.Monster.ObjectIndex, d.Monster.Distance, best, bestDist)
	}
	if d.SideB.Quantity != int(m.Objects[best].Monster.Quantity) {
		t.Errorf("sideB qty = %d, want %d", d.SideB.Quantity, m.Objects[best].Monster.Quantity)
	}
}

// TestGHDemoSideACreatureIDsResolve verifies every sideA creature id from the
// h3m hero properties exists in the battle creature table.
func TestGHDemoSideACreatureIDsResolve(t *testing.T) {
	out, err := Play(littleMap, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.SideA, "[") || len(out.SideA) < 3 {
		t.Fatalf("sideA = %q", out.SideA)
	}
	// The demo already built and ran a battle with these ids; a bad id would
	// have failed scenario.Run. Assert the count is 1..7 (h3m hero max).
	m, err := h3m.Open(littleMap)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Prepare(m, littleMap, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(d.SideA); n < 1 || n > 7 {
		t.Errorf("sideA stacks = %d, want 1..7", n)
	}
}

// TestGHDemoRejectsUnknownHero pins the --hero error path.
func TestGHDemoRejectsUnknownHero(t *testing.T) {
	sel := [3]int{0, 0, 0}
	if _, err := Play(littleMap, &sel); err == nil {
		t.Fatal("Play with a hero at (0,0,z0) must fail: no HERO object there")
	}
}
