package hexgrid

import (
	"errors"
	"strings"
	"testing"
)

func TestFieldConstants(t *testing.T) {
	if Width != 17 || Height != 11 || Size != 187 {
		t.Fatalf("field constants: %d x %d = %d", Width, Height, Size)
	}
	// BattleHex.h constants: GATE_BRIDGE 94 etc. are geometry facts of the grid.
	if x, y := Hex(94).X(), Hex(94).Y(); x != 9 || y != 5 {
		t.Fatalf("hex 94 = (%d,%d), want (9,5)", x, y)
	}
}

func TestCoordinates(t *testing.T) {
	h, ok := XYToHex(1, 5)
	if !ok || h != 86 {
		t.Fatalf("XYToHex(1,5) = %d,%v want 86", h, ok)
	}
	if h.X() != 1 || h.Y() != 5 {
		t.Fatalf("hex 86 coords = (%d,%d)", h.X(), h.Y())
	}
	h, ok = XYToHex(15, 5)
	if !ok || h != 100 || h.X() != 15 || h.Y() != 5 {
		t.Fatalf("hex 100 = %d (%d,%d)", h, h.X(), h.Y())
	}
	if _, ok := XYToHex(17, 0); ok {
		t.Fatal("x=17 must be out of range")
	}
	if (Hex(86)).Available() != true || (Hex(0)).Available() || (Hex(16)).Available() || Invalid.Available() {
		t.Fatal("Available: only x in 1..15 valid hexes")
	}
	if (Hex(-1)).Available() || (Hex(187)).Available() {
		t.Fatal("out-of-range hex must not be Available")
	}
}

func TestNeighboursOddR(t *testing.T) {
	// hex 86 = (1,5), y odd (odd-r: odd rows shift right).
	cases := []struct {
		d    Dir
		want Hex
	}{{TopLeft, 68}, {TopRight, 69}, {Right, 87}, {BottomRight, 103}, {BottomLeft, 102}, {Left, 85}}
	for _, c := range cases {
		got, ok := MoveInDirection(86, c.d, true)
		if !ok || got != c.want {
			t.Fatalf("86 dir %d = %d,%v want %d", c.d, got, ok, c.want)
		}
	}
	// y even (103 = (1,6)): TOP_LEFT stays x -> 86, TOP_RIGHT x+1 -> 87
	if got, ok := MoveInDirection(103, TopLeft, true); !ok || got != 86 {
		t.Fatalf("103 TOP_LEFT = %d", got)
	}
	if got, ok := MoveInDirection(103, TopRight, true); !ok || got != 87 {
		t.Fatalf("103 TOP_RIGHT = %d", got)
	}
	if _, ok := MoveInDirection(85, Left, true); ok {
		t.Fatal("85 LEFT leaves the grid and must fail with mustBeValid=true")
	}
	// mustBeValid=false stores nx+ny*Width verbatim (BattleHex.h L128-141)
	if got, _ := MoveInDirection(85, Left, false); got != -1+5*17 {
		t.Fatalf("85 LEFT raw = %d", got)
	}
	// only-available neighbours of 86 (column 0/16 excluded):
	nb := NeighbouringTiles(86)
	want := map[Hex]bool{69: true, 87: true, 103: true}
	if len(nb) != len(want) {
		t.Fatalf("NeighbouringTiles(86) = %v", nb)
	}
	for _, h := range nb {
		if !want[h] {
			t.Fatalf("unexpected neighbour %d", h)
		}
	}
	all := AllNeighbouringTiles(86)
	if len(all) != 6 {
		t.Fatalf("AllNeighbouringTiles(86) = %v", all)
	}
}

func TestDistance(t *testing.T) {
	cases := [][3]int{{86, 86, 0}, {86, 100, 14}, {86, 94, 8}, {86, 101, 15}, {86, 87, 1}, {100, 86, 14}}
	for _, c := range cases {
		if got := Distance(Hex(c[0]), Hex(c[1])); got != c[2] {
			t.Fatalf("Distance(%d,%d)=%d want %d", c[0], c[1], got, c[2])
		}
	}
	for _, a := range []Hex{1, 18, 52, 86} {
		for _, b := range []Hex{5, 37, 99, 151} {
			if Distance(a, b) != Distance(b, a) {
				t.Fatalf("distance not symmetric: %d %d", a, b)
			}
		}
	}
}

func TestMeleeAndReverse(t *testing.T) {
	if got := MeleeAttackHexes(94, false, SideAttacker, 76, false, SideDefender); len(got) != 1 || got[0] != 76 {
		t.Fatalf("MeleeAttackHexes(94,76) = %v", got)
	}
	if got := MeleeAttackHexes(86, false, SideAttacker, 100, false, SideDefender); len(got) != 0 {
		t.Fatalf("86 vs 100 must not melee: %v", got)
	}
	if got := MeleeAttackHexes(86, false, SideAttacker, 86, false, SideDefender); len(got) != 0 {
		t.Fatalf("overlap must be empty: %v", got)
	}
	if !IsHexInFront(86, 87, SideAttacker) || IsHexInFront(86, 87, SideDefender) || !IsHexInFront(86, 85, SideDefender) {
		t.Fatal("IsHexInFront: RIGHT is front for attacker, LEFT for defender")
	}
	// attacker at 87 (right of defender 86) is behind a defender-side-attacking... :
	// attacker at 86, defender at 85 (defender to the LEFT of attacker) -> reversed for attacker side
	if !IsToReverse(86, SideAttacker, 85, false, false, SideDefender) {
		t.Fatal("defender at 85 from attacker 86 must be reversed")
	}
	if IsToReverse(86, SideAttacker, 87, false, false, SideDefender) {
		t.Fatal("defender at 87 (in front) is not reversed")
	}
}

func TestReachability(t *testing.T) {
	acc := BaseAccessibility()
	dist, _ := Reachability(acc, 86, false, SideAttacker, false, []Hex{86})
	if dist[69] != 1 || dist[87] != 1 || dist[103] != 1 {
		t.Fatalf("bfs neighbours: %d %d %d", dist[69], dist[87], dist[103])
	}
	if dist[0] != InfiniteDist {
		t.Fatalf("side column reachable: %d", dist[0])
	}
	avail := AvailableHexes(dist, 4)
	seen := map[Hex]bool{}
	for _, h := range avail {
		if seen[h] || dist[h] > 4 {
			t.Fatalf("bad avail hex %d (dist %d)", h, dist[h])
		}
		seen[h] = true
	}
	// blocked by enemy at 100
	acc2 := BuildAccessibility([]Hex{86, 100}, nil)
	acc2[86] = AccAccessible
	d2, _ := Reachability(acc2, 86, false, SideAttacker, false, []Hex{86})
	if d2[100] < InfiniteDist/2 {
		t.Fatalf("occupied hex reachable: %d", d2[100])
	}
	if d2[86] != 0 {
		t.Fatalf("own hex must be 0, got %d", d2[86])
	}
	// flying: distance is hex distance, not BFS path
	acc3 := BuildAccessibility([]Hex{86}, nil)
	acc3[86] = AccAccessible
	d3, _ := Reachability(acc3, 86, false, SideAttacker, true, []Hex{86})
	if d3[100] != Distance(86, 100) {
		t.Fatalf("flying dist[100]=%d want %d", d3[100], Distance(86, 100))
	}
	if got := AvailableHexes(dist, 0); len(got) != 1 || got[0] != 86 {
		t.Fatalf("speed 0 avail = %v", got)
	}
}

func TestLayouts(t *testing.T) {
	if got := DefaultPositions("attacker", 1, FormationLoose); len(got) != 1 || got[0] != 86 {
		t.Fatalf("attacker 1 = %v", got)
	}
	if got := DefaultPositions("defender", 1, FormationLoose); len(got) != 1 || got[0] != 100 {
		t.Fatalf("defender 1 = %v", got)
	}
	a := DefaultPositions("attacker", 7, FormationLoose)
	wantA := []Hex{1, 35, 69, 86, 103, 137, 171}
	for i := range wantA {
		if a[i] != wantA[i] {
			t.Fatalf("attacker 7 = %v", a)
		}
	}
	d := DefaultPositions("defender", 7, FormationLoose)
	wantD := []Hex{15, 49, 83, 100, 117, 151, 185}
	for i := range wantD {
		if d[i] != wantD[i] {
			t.Fatalf("defender 7 = %v", d)
		}
	}
	for _, h := range append(append([]Hex{}, a...), d...) {
		if !h.Available() {
			t.Fatalf("layout hex %d not available", h)
		}
	}
}

func TestDoubleWide(t *testing.T) {
	// Archangel-like double-wide: attacker at 86 covers 86 and 85; surrounding
	// hexes of a double-wide attacker are 8 tiles, all available.
	if hx := OccupiedHex(86, true, SideAttacker); hx != 85 {
		t.Fatalf("occupant of attacker 86 = %d", hx)
	}
	if hx := OccupiedHex(86, true, SideDefender); hx != 87 {
		t.Fatalf("occupant of defender 86 = %d", hx)
	}
	if got := UnitHexes(86, true, SideAttacker); len(got) != 2 || got[0] != 86 || got[1] != 85 {
		t.Fatalf("UnitHexes = %v", got)
	}
	sur := SurroundingHexes(86, true, SideAttacker)
	for _, h := range sur {
		if !h.Available() {
			t.Fatalf("surrounding hex %d not available", h)
		}
	}
	for _, want := range []Hex{69, 87, 103} {
		found := false
		for _, h := range sur {
			if h == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("surrounding missing %d: %v", want, sur)
		}
	}
}

func TestFieldValidation(t *testing.T) {
	// zero geometry resolves to the VCMI default
	f, err := NewField(Geometry{})
	if err != nil || !f.IsDefault() || f.Width() != 17 || f.Height() != 11 || f.Size() != 187 {
		t.Fatalf("zero geometry = %v %v", f, err)
	}
	// invalid: even width, too narrow, too short, overflow
	for _, g := range []Geometry{{Width: 10, Height: 7}, {Width: 4, Height: 11}, {Width: 17, Height: 2}, {Width: 51, Height: 81}, {Width: -1, Height: 7}} {
		if _, err := NewField(g); err == nil {
			t.Fatalf("NewField(%+v) must fail", g)
		} else if !errors.Is(err, ErrInvalidField) {
			t.Fatalf("NewField(%+v) error %v must wrap ErrInvalidField", g, err)
		}
	}
	// boundary: 4096 hexes is the limit; one more is not
	if _, err := NewField(Geometry{Width: 65, Height: 63}); err != nil {
		t.Fatalf("65x63=4095 must be allowed: %v", err)
	}
	if _, err := NewField(Geometry{Width: 65, Height: 65}); err == nil {
		t.Fatal("65x65=4225 must overflow")
	}
}

func TestField9x7Geometry(t *testing.T) {
	f, err := NewField(Geometry{Width: 9, Height: 7})
	if err != nil {
		t.Fatal(err)
	}
	if f.Width() != 9 || f.Height() != 7 || f.Size() != 63 || f.IsDefault() {
		t.Fatalf("field = %dx%d size=%d", f.Width(), f.Height(), f.Size())
	}
	h, ok := f.XYToHex(1, 3)
	if !ok || h != 28 {
		t.Fatalf("XYToHex(1,3)=%d,%v want 28", h, ok)
	}
	if f.X(h) != 1 || f.Y(h) != 3 {
		t.Fatalf("coords = (%d,%d)", f.X(h), f.Y(h))
	}
	if _, ok := f.XYToHex(9, 0); ok {
		t.Fatal("x=9 out of range on 9-wide field")
	}
	// side columns are 0 and 8
	if f.Available(0) || f.Available(8) || !f.Available(1) {
		t.Fatal("Available must reject the two side columns")
	}
	if !f.Valid(62) || f.Valid(63) {
		t.Fatal("Valid bound on 9x7")
	}
	// neighbours of (1,3) (odd row): (1,2)=19, (2,3)=29, (1,4)=37; the three
	// column-0 hexes (18, 27, 36) are side columns and excluded from the
	// Available-only neighbourhood (BattleHexArray.cpp L35-54).
	nb := f.NeighbouringTiles(28)
	want := map[Hex]bool{19: true, 29: true, 37: true}
	if len(nb) != len(want) {
		t.Fatalf("neigh(28)=%v", nb)
	}
	for _, x := range nb {
		if !want[x] {
			t.Fatalf("unexpected neighbour %d", x)
		}
	}
	// default positions fit inside the field and are available
	for _, side := range []string{"attacker", "defender"} {
		for _, fm := range []string{FormationLoose, FormationTight} {
			pos := f.DefaultPositions(side, 7, fm)
			if len(pos) != 7 {
				t.Fatalf("%s/%s len=%d", side, fm, len(pos))
			}
			for _, h := range pos {
				if !f.Available(h) {
					t.Fatalf("%s/%s hex %d not available", side, fm, h)
				}
			}
		}
	}
	// reachability on 9x7
	acc := f.BuildAccessibility(nil, nil)
	dist, _ := f.Reachability(acc, 28, false, SideAttacker, false, []Hex{28})
	if dist[0] != InfiniteDist {
		t.Fatalf("side column reachable: %d", dist[0])
	}
	if len(f.AvailableHexes(dist, 4)) == 0 {
		t.Fatal("no available hexes within speed 4")
	}
}

func TestFieldDefaultAgreesWithPackageFunctions(t *testing.T) {
	f := DefaultField
	for _, a := range []Hex{1, 18, 86, 100, 171} {
		for _, b := range []Hex{5, 37, 99, 151, 185} {
			if f.Distance(a, b) != Distance(a, b) {
				t.Fatalf("Distance(%d,%d) differs", a, b)
			}
		}
	}
	if got := f.DefaultPositions("attacker", 7, FormationLoose); len(got) != 7 || got[0] != 1 {
		t.Fatalf("field layout = %v", got)
	}
	acc := f.BuildAccessibility([]Hex{86}, nil)
	acc[86] = AccAccessible
	dist, _ := f.Reachability(acc, 86, false, SideAttacker, false, []Hex{86})
	want, _ := Reachability(BuildAccessibility([]Hex{86}, nil), 86, false, SideAttacker, false, []Hex{86})
	for i := range dist {
		if dist[i] != want[i] {
			t.Fatalf("dist[%d] = %d want %d", i, dist[i], want[i])
		}
	}
}

func TestCheckObstaclesAndPlaceStacks(t *testing.T) {
	got, err := DefaultField.CheckObstacles([]Hex{103, 103, 122})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 103 || got[1] != 122 {
		t.Fatalf("dedup obstacles = %v", got)
	}
	for _, bad := range []Hex{-1, 0, 16, 187} {
		if _, err := DefaultField.CheckObstacles([]Hex{bad}); err == nil {
			t.Fatalf("hex %d must be refused", int(bad))
		}
	}
	// no obstacles -> DefaultPositions unchanged
	a, err := DefaultField.PlaceStacks("attacker", 5, FormationLoose, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := DefaultField.DefaultPositions("attacker", 5, FormationLoose); len(a) != len(b) {
		t.Fatalf("PlaceStacks length %d vs %d", len(a), len(b))
	} else {
		for i := range a {
			if a[i] != b[i] {
				t.Fatalf("PlaceStacks[%d] = %d want %d", i, int(a[i]), int(b[i]))
			}
		}
	}
	// obstacle on the 1-stack anchor (86) -> moved, no obstacle used, distinct hexes
	got, err = DefaultField.PlaceStacks("attacker", 3, FormationLoose, []Hex{86})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d", len(got))
	}
	seen := map[Hex]bool{}
	for _, h := range got {
		if h == 86 || !DefaultField.Available(h) || seen[h] {
			t.Fatalf("placed hexes invalid: %v", got)
		}
		seen[h] = true
	}
}

// TestPlaceStacksErrorsWhenFreeHexesRunOut is the minimal regression: a 5x3
// field has 9 available hexes; blocking all but 2 leaves 2 free hexes and a
// 3-stack side must return an error (side/needed/free), not silent Invalid or
// duplicate hexes.
func TestPlaceStacksErrorsWhenFreeHexesRunOut(t *testing.T) {
	f, err := NewField(Geometry{Width: 5, Height: 3})
	if err != nil {
		t.Fatal(err)
	}
	var free []Hex
	var obstacles []Hex
	for i := 0; i < f.Size(); i++ {
		h := Hex(i)
		if !f.Available(h) {
			continue
		}
		if len(free) < 2 {
			free = append(free, h)
		} else {
			obstacles = append(obstacles, h)
		}
	}
	if len(free) != 2 {
		t.Fatalf("free hexes = %v", free)
	}
	got, err := f.PlaceStacks("attacker", 3, FormationLoose, obstacles)
	if err == nil {
		t.Fatalf("expected error, got positions %v", got)
	}
	if !errors.Is(err, ErrNoFreeHex) {
		t.Fatalf("err = %v, want ErrNoFreeHex", err)
	}
	msg := err.Error()
	for _, want := range []string{"attacker", "needs 3", "2 free"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("error %q missing %q", msg, want)
		}
	}
	// 2 stacks fit exactly into the 2 free hexes
	ok, err := f.PlaceStacks("attacker", 2, FormationLoose, obstacles)
	if err != nil {
		t.Fatal(err)
	}
	if len(ok) != 2 || ok[0] == ok[1] {
		t.Fatalf("positions = %v", ok)
	}
}
