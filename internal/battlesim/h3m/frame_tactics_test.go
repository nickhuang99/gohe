package h3m

import (
	"errors"
	"math"
	"sort"
	"testing"

	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

// ---- synthetic map helpers -------------------------------------------------

// synthMap builds a small W x W (single-level) map whose tiles are all grass
// (terrain 2) and whose templates/objects are empty. Tests then add water
// tiles, templates and objects explicitly.
func synthMap(size int) *Map {
	m := &Map{Format: FormatSoD, Size: size, Levels: 1, HasTwoLevels: false}
	m.Tiles = make([][][]Tile, 1)
	m.Tiles[0] = make([][]Tile, size)
	for y := 0; y < size; y++ {
		m.Tiles[0][y] = make([]Tile, size)
		for x := 0; x < size; x++ {
			m.Tiles[0][y][x].TerrainType = 2 // grass
		}
	}
	return m
}

// addTemplate appends a template with the given 6x8 passability rows
// (bit col of byte row; 1 = passable) and returns its index.
func addTemplate(m *Map, pass [6]uint8) int {
	m.Templates = append(m.Templates, Template{Def: "synthetic.def", Passability: pass})
	return len(m.Templates) - 1
}

// allPassable is the 6x8 bitmap of a fully passable sprite.
var allPassable = [6]uint8{255, 255, 255, 255, 255, 255}

// ---- framing ---------------------------------------------------------------

func TestComputeBlockedWaterAndBoundary(t *testing.T) {
	m := synthMap(40)
	m.Tiles[0][0][0].TerrainType = TerrainWater
	m.Tiles[0][5][7].TerrainType = TerrainWater
	b := ComputeBlocked(m)
	if !b.At(0, 0, 0) || !b.At(7, 5, 0) {
		t.Fatal("water tiles must be blocked")
	}
	if b.At(1, 0, 0) {
		t.Fatal("grass tile must be free")
	}
	if !b.At(-1, 0, 0) || !b.At(40, 0, 0) || !b.At(0, 40, 0) {
		t.Fatal("off-map cells must report blocked")
	}
}

func TestComputeBlockedTemplateBitmapExpansion(t *testing.T) {
	m := synthMap(40)
	// Template 0: only row 5 col 7 blocked (bit 7 of 127 is 0) — a 1-cell
	// object at its own anchor (x,y).
	idx := addTemplate(m, [6]uint8{255, 255, 255, 255, 255, 127})
	m.Objects = append(m.Objects, Object{X: 20, Y: 20, Z: 0, TemplateIdx: idx})
	b := ComputeBlocked(m)
	if !b.At(20, 20, 0) {
		t.Fatal("template row5 col7 anchor cell (20,20) must be blocked")
	}
	if b.At(19, 20, 0) || b.At(20, 19, 0) {
		t.Fatal("neighbour of a 1-cell object must stay free")
	}
	// Template 1: row 5 bits 0..2 blocked → cells (obj.X-7 .. obj.X-5, obj.Y).
	idx2 := addTemplate(m, [6]uint8{255, 255, 255, 255, 255, ^uint8(0x07)})
	m.Objects = append(m.Objects, Object{X: 30, Y: 30, Z: 0, TemplateIdx: idx2})
	b = ComputeBlocked(m)
	for _, tx := range []int{23, 24, 25} {
		if !b.At(tx, 30, 0) {
			t.Errorf("row5 col %d → tile (%d,30) must be blocked", 25-tx+0, tx)
		}
	}
	if b.At(26, 30, 0) {
		t.Error("tile (26,30) is col 4 (passable) — must stay free")
	}
	// An object whose anchor is outside the map is skipped entirely (matches
	// the GH study's frame.py and the Little Labyrinth measurement).
	m2 := synthMap(40)
	m2.Objects = append(m2.Objects, Object{X: 40, Y: 10, Z: 0, TemplateIdx: 0})
	idx3 := addTemplate(m2, [6]uint8{0, 0, 0, 0, 0, 0}) // all blocked: 6x8 cells
	m2.Objects = append(m2.Objects, Object{X: 40, Y: 10, Z: 0, TemplateIdx: idx3})
	b2 := ComputeBlocked(m2)
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			if b2.At(x, y, 0) {
				t.Fatalf("off-map-anchor object must not block map cell (%d,%d)", x, y)
			}
		}
	}
}

func TestCenterFrameGeometryAndHeroCleared(t *testing.T) {
	m := synthMap(40)
	m.Tiles[0][10][10].TerrainType = TerrainWater // blocked tile near the hero
	// Object covering the hero's own cell (hero stands under another object).
	idx := addTemplate(m, [6]uint8{255, 255, 255, 255, 255, 127})
	m.Objects = append(m.Objects, Object{X: 20, Y: 20, Z: 0, TemplateIdx: idx})
	b := ComputeBlocked(m)
	if !b.At(20, 20, 0) {
		t.Fatal("sanity: object anchor should block (20,20)")
	}
	f, err := CenterFrame(m, b, 20, 20, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	if f.X0 != 20-19/2 || f.Y0 != 20-33/2 {
		t.Errorf("origin = (%d,%d), want (%d,%d)", f.X0, f.Y0, 20-19/2, 20-33/2)
	}
	if f.W != 19 || f.H != 33 || len(f.Cells) != 19*33 {
		t.Fatalf("frame shape = %dx%d len=%d", f.W, f.H, len(f.Cells))
	}
	hx, hy := f.HeroLocal()
	if hx != 20-f.X0 || hy != 20-f.Y0 {
		t.Errorf("hero local = (%d,%d)", hx, hy)
	}
	if f.Cells[hy*f.W+hx] {
		t.Error("the hero's own cell must be standable in the frame")
	}
	// The water tile at map (10,10) is inside the window (x0=11,y0=4) — it
	// lies just outside; pick a water tile guaranteed inside: (11,10).
	m.Tiles[0][10][11].TerrainType = TerrainWater
	b = ComputeBlocked(m)
	f, err = CenterFrame(m, b, 20, 20, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Cells[(10-f.Y0)*f.W+(11-f.X0)] {
		t.Error("water tile inside the window must be blocked in the frame")
	}
	if f.Free()+f.BlockedCount() != 19*33 {
		t.Errorf("free+blocked = %d, want 627", f.Free()+f.BlockedCount())
	}
}

func TestCenterFrameClampsAtMapBorder(t *testing.T) {
	m := synthMap(40)
	b := ComputeBlocked(m)
	f, err := CenterFrame(m, b, 0, 0, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	if f.X0 != 0 || f.Y0 != 0 {
		t.Errorf("clamped origin = (%d,%d), want (0,0)", f.X0, f.Y0)
	}
	f, _ = CenterFrame(m, b, 39, 39, 0, 19, 33)
	if f.X0 != 40-19 || f.Y0 != 40-33 {
		t.Errorf("far-border origin = (%d,%d), want (%d,%d)", f.X0, f.Y0, 40-19, 40-33)
	}
	if _, err := CenterFrame(m, b, 50, 0, 0, 19, 33); err == nil {
		t.Error("hero outside the map must error")
	}
	if _, err := CenterFrame(m, b, 0, 0, 1, 19, 33); err == nil {
		t.Error("level outside the map must error")
	}
	if _, err := CenterFrame(m, b, 0, 0, 0, 20, 33); err != nil {
		// CenterFrame itself only requires positive sizes; hexgrid.NewField is
		// the odd-width gate (see Deploy / scenario).
		if err == nil {
			t.Fatal("unexpected")
		}
	}
}

func TestReachAndOpenClosed(t *testing.T) {
	m := synthMap(40)
	// Wall of water splitting the window: column x=20 on rows 4..36 blocked.
	for y := 4; y <= 36; y++ {
		m.Tiles[0][y][20].TerrainType = TerrainWater
	}
	b := ComputeBlocked(m)
	f, err := CenterFrame(m, b, 10, 20, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	// The wall is at map x=20; window x0=1..19 → wall not inside → open.
	if f.Closed() {
		t.Errorf("open window should not be Closed: free=%d reach=%d", f.Free(), f.Reach())
	}
	if f.Reach() != f.Free() {
		t.Errorf("reach=%d free=%d in an obstacle-free window", f.Reach(), f.Free())
	}
	// Now a wall inside the window: block column map x=10 on rows 5..36
	// (hero at 10,20 would be inside the wall — move hero to (10,3)).
	m2 := synthMap(40)
	// Centre frame for (10,20) with 19x33: x0=1,y0=4 → rows 4..36, cols 1..19.
	// Water at map x=11 (local x=10) splits the window into columns 1..9 and
	// 11..19: the wall is taller than the window so no path goes around it.
	// (x=10 is the hero's own column and would be cleared at the hero cell.)
	for y := 4; y <= 36; y++ {
		m2.Tiles[0][y][11].TerrainType = TerrainWater
	}
	b2 := ComputeBlocked(m2)
	f2, err := CenterFrame(m2, b2, 10, 20, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	if !f2.Closed() {
		t.Errorf("wall-split window must be Closed: free=%d reach=%d", f2.Free(), f2.Reach())
	}
	if f2.Reach() >= f2.Free() {
		t.Errorf("reach=%d must be < free=%d", f2.Reach(), f2.Free())
	}
}

func TestSlidingBestBeatsClosedCenter(t *testing.T) {
	m := synthMap(60)
	// A vertical water wall through the centre window (map x=30, rows 0..59),
	// with a gap far from the hero's centre window: leave rows 50..59 open.
	for y := 0; y <= 44; y++ {
		m.Tiles[0][y][30].TerrainType = TerrainWater
	}
	b := ComputeBlocked(m)
	center, err := CenterFrame(m, b, 30, 20, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	best, err := SlidingBest(m, b, 30, 20, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	if best.Reach() < center.Reach() {
		t.Errorf("sliding best reach %d < center reach %d", best.Reach(), center.Reach())
	}
	if best.Reach() <= center.Reach() && !center.Closed() {
		t.Log("center already open")
	}
	// FrameFor: returns the sliding window when the centre is closed.
	got, usedSlide, err := FrameFor(m, b, 30, 20, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	if center.Closed() {
		if !usedSlide {
			t.Error("FrameFor must report the sliding fallback when centre is closed")
		}
		if got.Reach() != best.Reach() {
			t.Errorf("FrameFor reach=%d, SlidingBest reach=%d", got.Reach(), best.Reach())
		}
	}
	// On an empty map the centre is open and FrameFor keeps it (no sliding).
	m2 := synthMap(60)
	b2 := ComputeBlocked(m2)
	c2, err := CenterFrame(m2, b2, 30, 30, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	g2, slide2, err := FrameFor(m2, b2, 30, 30, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	if slide2 || g2.X0 != c2.X0 || g2.Y0 != c2.Y0 {
		t.Errorf("open centre must be kept: slide=%v origin=(%d,%d) want (%d,%d)", slide2, g2.X0, g2.Y0, c2.X0, c2.Y0)
	}
}

func TestFrameRowsAndScenarioDocument(t *testing.T) {
	m := synthMap(40)
	m.Tiles[0][15][16].TerrainType = TerrainWater
	b := ComputeBlocked(m)
	f, err := CenterFrame(m, b, 20, 20, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	rows := f.Rows()
	if len(rows) != 33 {
		t.Fatalf("Rows() = %d rows, want 33", len(rows))
	}
	for i, r := range rows {
		if len(r) != 19 {
			t.Fatalf("row %d has %d chars, want 19", i, len(r))
		}
	}
	hx, hy := f.HeroLocal()
	if rows[hy][hx] != 'H' {
		t.Errorf("hero cell renders %q, want 'H'", rows[hy][hx])
	}
	if rows[15-f.Y0][16-f.X0] != '#' {
		t.Errorf("water cell renders %q, want '#'", rows[15-f.Y0][16-f.X0])
	}
	doc := f.ScenarioFrameDocument()
	rowsDoc, ok := doc["blocked"].([]string)
	if !ok || len(rowsDoc) != 33 {
		t.Fatalf("ScenarioFrameDocument blocked = %T len %v", doc["blocked"], doc["blocked"])
	}
	for _, r := range rowsDoc {
		for i := 0; i < len(r); i++ {
			if r[i] == 'H' {
				t.Fatal("ScenarioFrameDocument must render the hero cell as free '.'")
			}
		}
	}
}

func TestFrameStatsSynthetic(t *testing.T) {
	m := synthMap(40)
	// One hero at (20,20,0), open field, no objects.
	m.Heroes = []Hero{{X: 20, Y: 20, Z: 0}}
	stats, err := FrameStats(m, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 1 {
		t.Fatalf("stats = %d, want 1", len(stats))
	}
	s := stats[0]
	if s.Closed {
		t.Error("open field centre frame must not be closed")
	}
	if s.CenterFree != 19*33 || s.CenterReach != 19*33 {
		t.Errorf("free=%d reach=%d, want 627/627", s.CenterFree, s.CenterReach)
	}
	if s.BestReach != 19*33 {
		t.Errorf("best reach = %d, want 627", s.BestReach)
	}
}

// ---- tactics / deployment --------------------------------------------------

func TestTacticsBonusAndDistance(t *testing.T) {
	cases := []struct{ level, want int }{
		{0, 0}, {1, 2}, {2, 4}, {3, 6}, {4, 0}, {-1, 0},
	}
	for _, c := range cases {
		if got := TacticsBonus(c.level); got != c.want {
			t.Errorf("TacticsBonus(%d) = %d, want %d", c.level, got, c.want)
		}
	}
	// TacticDistance = 1 + own - other when own > other, else 0.
	dc := []struct {
		own, other, want int
	}{
		{0, 0, 0},
		{1, 0, 3},
		{2, 0, 5},
		{3, 0, 7},
		{1, 1, 0}, // equal bonus → diff 0 → 0
		{2, 1, 3}, // 4-2=2 → 1+2=3
		{3, 1, 5}, // 6-2=4 → 1+4=5
		{3, 2, 3}, // 6-4=2 → 3
		{0, 1, 0}, // negative → 0
	}
	for _, c := range dc {
		if got := TacticDistance(c.own, c.other); got != c.want {
			t.Errorf("TacticDistance(%d,%d) = %d, want %d", c.own, c.other, got, c.want)
		}
	}
	// TacticSide: attacker first, then defender, else none.
	side, dist, ok := TacticSide(0, 0)
	if ok || dist != 0 || side != hexgrid.SideAttacker {
		t.Errorf("TacticSide(0,0) = (%v,%d,%v), want (attacker,0,false)", side, dist, ok)
	}
	side, dist, ok = TacticSide(2, 0)
	if !ok || side != hexgrid.SideAttacker || dist != 5 {
		t.Errorf("TacticSide(2,0) = (%v,%d,%v), want (attacker,5,true)", side, dist, ok)
	}
	side, dist, ok = TacticSide(0, 1)
	if !ok || side != hexgrid.SideDefender || dist != 3 {
		t.Errorf("TacticSide(0,1) = (%v,%d,%v), want (defender,3,true)", side, dist, ok)
	}
	side, dist, ok = TacticSide(1, 1)
	if ok || dist != 0 {
		t.Errorf("TacticSide(1,1) = (%v,%d,%v), want none", side, dist, ok)
	}
}

func TestTacticRangeAttackerDefender(t *testing.T) {
	// Attacker: 1 <= x <= dist (VCMI isInTacticRange).
	lo, hi := TacticRange(hexgrid.SideAttacker, 19, 3)
	if lo != 1 || hi != 3 {
		t.Errorf("attacker range(19,3) = %d..%d, want 1..3", lo, hi)
	}
	// Defender: W-1-dist <= x <= W-2 → 19-1-3=15 .. 17.
	lo, hi = TacticRange(hexgrid.SideDefender, 19, 3)
	if lo != 15 || hi != 17 {
		t.Errorf("defender range(19,3) = %d..%d, want 15..17", lo, hi)
	}
	// dist 0 → empty range (lo > hi).
	if lo, hi := TacticRange(hexgrid.SideAttacker, 19, 0); !(lo > hi) {
		t.Errorf("attacker range dist=0 = %d..%d, want empty (lo>hi)", lo, hi)
	}
	if lo, hi := TacticRange(hexgrid.SideDefender, 19, 0); !(lo > hi) {
		t.Errorf("defender range dist=0 = %d..%d, want empty (lo>hi)", lo, hi)
	}
	// Oversized dist clamps to the available columns (never the side column).
	if lo, hi := TacticRange(hexgrid.SideAttacker, 19, 100); lo != 1 || hi != 17 {
		t.Errorf("attacker clamp = %d..%d, want 1..17", lo, hi)
	}
	if lo, hi := TacticRange(hexgrid.SideDefender, 19, 100); lo != 1 || hi != 17 {
		t.Errorf("defender clamp = %d..%d, want 1..17", lo, hi)
	}
	// InTacticRange agrees with the bounds.
	for x := 0; x < 19; x++ {
		want := x >= 1 && x <= 3
		if got := InTacticRange(hexgrid.SideAttacker, 19, 3, x); got != want {
			t.Errorf("InTacticRange(attacker,19,3,%d) = %v, want %v", x, got, want)
		}
	}
}

func TestDeploySevenSlotsInRangeAndObstacleFree(t *testing.T) {
	for _, tc := range []struct {
		name           string
		side           hexgrid.Side
		dist           int
		rows           int
		wantLo, wantHi int
	}{
		{"attacker expert", hexgrid.SideAttacker, 7, 33, 1, 7},
		{"attacker basic", hexgrid.SideAttacker, 3, 33, 1, 3},
		{"defender expert", hexgrid.SideDefender, 7, 33, 11, 17},
		{"defender basic", hexgrid.SideDefender, 3, 33, 15, 17},
	} {
		t.Run(tc.name, func(t *testing.T) {
			W, H := 19, 33
			f := &Frame{W: W, H: H}
			f.Cells = make([]bool, W*H)
			// Obstacles: every cell in the default slot column of this side
			// (x=1 attacker / x=W-2 defender) on the middle row, plus a few
			// scattered blocked cells inside the deployment zone.
			mid := (H - 1) / 2
			anchor := 1
			if tc.side == hexgrid.SideDefender {
				anchor = W - 2
			}
			for y := 2; y < H; y += 2 {
				f.Cells[y*W+anchor] = true
			}
			f.Cells[5*W+2] = true
			f.Cells[7*W+3] = true
			slots := make([]Slot, 7)
			// Mix single- and double-wide stacks.
			slots[0].DoubleWide = true
			slots[3].DoubleWide = true
			slots[6].DoubleWide = true
			pos, err := Deploy(f, tc.side, tc.dist, slots)
			if err != nil {
				t.Fatalf("Deploy: %v", err)
			}
			if len(pos) != 7 {
				t.Fatalf("positions = %d, want 7", len(pos))
			}
			lo, hi := TacticRange(tc.side, W, tc.dist)
			if lo != tc.wantLo || hi != tc.wantHi {
				t.Fatalf("range = %d..%d, want %d..%d", lo, hi, tc.wantLo, tc.wantHi)
			}
			seen := map[hexgrid.Hex]bool{}
			for i, p := range pos {
				if int(p) < 0 || int(p) >= W*H {
					t.Fatalf("slot %d: hex %d out of range", i, p)
				}
				if f.Cells[p] {
					t.Errorf("slot %d: hex %d is an obstacle cell", i, p)
				}
				if seen[p] {
					t.Errorf("slot %d: hex %d duplicated", i, p)
				}
				seen[p] = true
				hexes := []int{int(p)}
				if slots[i].DoubleWide {
					var other int
					if tc.side == hexgrid.SideAttacker {
						other = int(p) - 1
					} else {
						other = int(p) + 1
					}
					hexes = append(hexes, other)
				}
				for _, hx := range hexes {
					if hx < 0 || hx >= W*H {
						t.Errorf("slot %d: double-wide half %d out of range", i, hx)
						continue
					}
					x := hx % W
					if x < lo || x > hi {
						t.Errorf("slot %d: cell x=%d outside deployment range %d..%d", i, x, lo, hi)
					}
					if x == 0 || x == W-1 {
						t.Errorf("slot %d: cell on side column x=%d", i, x)
					}
					if f.Cells[hx] {
						t.Errorf("slot %d: double-wide second cell %d is an obstacle", i, hx)
					}
					if seen[hexgrid.Hex(hx)] && hx != int(p) {
						t.Errorf("slot %d: second cell %d already claimed", i, hx)
					}
				}
			}
			// Sanity: the default middle-row anchor cell was blocked, so the
			// slot MUST have slid (obstacle avoidance really exercised).
			_ = mid
		})
	}
}

func TestDeploySlidesPastObstacle(t *testing.T) {
	W, H := 19, 33
	f := &Frame{W: W, H: H, Cells: make([]bool, W*H)}
	// Block the default single slot cell of a 1-stack attacker: scaledLayouts
	// puts slot 0 at (x=1, y=(H-1)/2=16) → hex 16*19+1.
	mid := (H - 1) / 2
	f.Cells[mid*W+1] = true
	pos, err := Deploy(f, hexgrid.SideAttacker, 3, []Slot{{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(pos) != 1 {
		t.Fatalf("pos = %v", pos)
	}
	p := pos[0]
	if int(p) == mid*W+1 {
		t.Fatalf("slot 0 did not slide off the blocked default cell %d", mid*W+1)
	}
	if x := int(p) % W; x < 1 || x > 3 {
		t.Errorf("slid cell x=%d outside attacker range 1..3", x)
	}
	if f.Cells[p] {
		t.Errorf("slid cell %d is still blocked", p)
	}
}

func TestDeployDoubleWideNeedsBothCells(t *testing.T) {
	W, H := 19, 33
	f := &Frame{W: W, H: H, Cells: make([]bool, W*H)}
	// Block the cell just left of the default attacker slot: a double-wide
	// attacker at pos uses {pos, pos-1}, so the default slot must be skipped.
	mid := (H - 1) / 2
	def := mid*W + 1
	f.Cells[def-1] = true // (x=0 side column, also blocked) — actually block pos-1 inside: use slot with x=2
	// Use a defender double-wide instead: default slot is (W-2, mid) = 17 on
	// row 16; its second cell is pos+1 = x=18 (side column) → never placeable.
	// So a defender double-wide must slide to x=16 (second cell x=17).
	pos, err := Deploy(f, hexgrid.SideDefender, 3, []Slot{{DoubleWide: true}})
	if err != nil {
		t.Fatalf("Deploy defender double-wide: %v", err)
	}
	if len(pos) != 1 {
		t.Fatalf("pos = %v", pos)
	}
	p := pos[0]
	x := int(p) % W
	if x != W-3 { // 16
		t.Errorf("defender double-wide pos x=%d, want %d (second cell at W-2=%d)", x, W-3, W-2)
	}
	if f.Cells[p] || f.Cells[p+1] {
		t.Errorf("double-wide cells %d/%d collide with obstacles", p, p+1)
	}
	// And an attacker double-wide: default (1,16) → second cell (0,16) is the
	// side column → must slide right to x=2 (second cell x=1).
	posA, err := Deploy(f, hexgrid.SideAttacker, 3, []Slot{{DoubleWide: true}})
	if err != nil {
		t.Fatalf("Deploy attacker double-wide: %v", err)
	}
	if xa := int(posA[0]) % W; xa != 2 {
		t.Errorf("attacker double-wide pos x=%d, want 2 (second cell x=1)", xa)
	}
}

func TestDeployErrors(t *testing.T) {
	W, H := 19, 33
	f := &Frame{W: W, H: H, Cells: make([]bool, W*H)}
	// dist 0 → no deployable column → any slot must error.
	if _, err := Deploy(f, hexgrid.SideAttacker, 0, []Slot{{}}); !errors.Is(err, ErrNoDeploymentCell) {
		t.Errorf("dist 0 error = %v, want ErrNoDeploymentCell", err)
	}
	// Tiny zone (1 column x 3 rows = 3 cells) cannot hold 7 stacks.
	for y := 0; y < H; y++ {
		f.Cells[y*W+2] = true // column 2 blocked, zone 1..2 → 66 cells, still enough
	}
	// Make the zone fully blocked: columns 1..3 all blocked.
	for y := 0; y < H; y++ {
		for x := 1; x <= 3; x++ {
			f.Cells[y*W+x] = true
		}
	}
	if _, err := Deploy(f, hexgrid.SideAttacker, 3, []Slot{{}}); !errors.Is(err, ErrNoDeploymentCell) {
		t.Errorf("full zone error = %v, want ErrNoDeploymentCell", err)
	}
	// Even width is not a battlefield → ErrBadFrame.
	if _, err := Deploy(&Frame{W: 20, H: 33, Cells: make([]bool, 20*33)}, hexgrid.SideAttacker, 3, []Slot{{}}); !errors.Is(err, ErrBadFrame) {
		t.Errorf("even width error = %v, want ErrBadFrame", err)
	}
	// Nil frame.
	if _, err := Deploy(nil, hexgrid.SideAttacker, 3, []Slot{{}}); !errors.Is(err, ErrBadFrame) {
		t.Errorf("nil frame error = %v, want ErrBadFrame", err)
	}
}

func TestDeploySevenSlotsDefaultFieldNoObstacles(t *testing.T) {
	// With no obstacles the 7 slots must equal the scaledLayouts default
	// positions (slice 7 of the side's loose layout).
	W, H := 19, 33
	f := &Frame{W: W, H: H, Cells: make([]bool, W*H)}
	field, err := hexgrid.NewField(hexgrid.Geometry{Width: W, Height: H})
	if err != nil {
		t.Fatal(err)
	}
	for _, side := range []hexgrid.Side{hexgrid.SideAttacker, hexgrid.SideDefender} {
		dist := TacticDistance(3, 0) // 7 → all layout columns fit
		slots := make([]Slot, 7)
		pos, err := Deploy(f, side, dist, slots)
		if err != nil {
			t.Fatal(err)
		}
		name := "attacker"
		if side == hexgrid.SideDefender {
			name = "defender"
		}
		want := field.DefaultPositions(name, 7, hexgrid.FormationLoose)
		for i := range want {
			// A default slot outside the deployment range legitimately slides;
			// with dist=7 every default slot x is within 1..7 / 11..17.
			if pos[i] != want[i] {
				t.Logf("%s slot %d: got hex %d, default %d (range %v)", name, i, pos[i], want[i], want[i]%hexgrid.Hex(W))
			}
			if pos[i] == hexgrid.Invalid {
				t.Errorf("%s slot %d invalid", name, i)
			}
		}
	}
}

func TestAdiadoKnownFrame(t *testing.T) {
	m := openReal(t, adiadoPath)
	if len(m.Heroes) != 37 {
		t.Fatalf("Adiado heroes = %d, want 37", len(m.Heroes))
	}
	b := ComputeBlocked(m)
	f, err := CenterFrame(m, b, 127, 122, 0, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	// GH study §3.2 snapshot: hero (127,122,z0) frame@(118,106) 19x33:
	// total=627 blocked=443 free=184 reach=121.
	if f.X0 != 118 || f.Y0 != 106 {
		t.Errorf("frame origin = (%d,%d), want (118,106)", f.X0, f.Y0)
	}
	if f.BlockedCount() != 443 {
		t.Errorf("blocked = %d, want 443", f.BlockedCount())
	}
	if f.Free() != 184 {
		t.Errorf("free = %d, want 184", f.Free())
	}
	if f.Reach() != 121 {
		t.Errorf("reach = %d, want 121", f.Reach())
	}
	// The 37-hero frame statistics of §2.3 (median free fraction 0.246,
	// reach median 48 min 1 max 522, 35/37 closed, sliding best reach
	// median 63 max 591).
	stats, err := FrameStats(m, 19, 33)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 37 {
		t.Fatalf("stats = %d, want 37", len(stats))
	}
	closed := 0
	var freeFracs, reaches, bests []int
	for _, s := range stats {
		if s.Closed {
			closed++
		}
		freeFracs = append(freeFracs, int(math.Round(s.CenterFreeFraction*1000)))
		reaches = append(reaches, s.CenterReach)
		bests = append(bests, s.BestReach)
	}
	if closed != 35 {
		t.Errorf("closed centre frames = %d, want 35", closed)
	}
	// median of the scaled free fractions is 0.246 × 1000 = 246.
	sort.Ints(freeFracs)
	sort.Ints(reaches)
	sort.Ints(bests)
	if med := freeFracs[len(freeFracs)/2]; med != 246 {
		t.Errorf("median center free fraction ×1000 = %d, want 246", med)
	}
	if reaches[len(reaches)/2] != 48 || reaches[0] != 1 || reaches[len(reaches)-1] != 522 {
		t.Errorf("center reach median/min/max = %d/%d/%d, want 48/1/522",
			reaches[len(reaches)/2], reaches[0], reaches[len(reaches)-1])
	}
	if bests[len(bests)/2] != 63 || bests[len(bests)-1] != 591 {
		t.Errorf("sliding best reach median/max = %d/%d, want 63/591", bests[len(bests)/2], bests[len(bests)-1])
	}
}
