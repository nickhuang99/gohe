package h3m

import "fmt"

// This file implements the GH "取景" (framing) stage: turning the strategic
// map of a parsed .h3m into a tactical battlefield viewport.
//
// A frame is a Width x Height rectangle cut from one level of the strategic
// map (odd-r offset grid, row-major index y*Width+x — the same convention as
// gohe's hexgrid field). The blocked mask of a frame is the union of:
//
//   - object templates' 6x8 passability bitmaps (bit 0 = blocked) expanded to
//     map coordinates with the object anchor at the sprite's bottom-right
//     tile (row 5, col 7): tile (obj.X-(7-col), obj.Y-(5-row));
//   - water terrain (TerrainType 8), which is impassable in the adventure map;
//   - the map boundary (a window is always clamped inside the map, and BFS
//     never leaves the window, so off-map tiles are unreachable).
//
// See devdoc/GH-R4-framing-tactics.md and the GH study §2.3 for the numbers.

// Blocked is the per-level impassable mask of a strategic map.
// Blocked[z][y*Size+x] is true when the tile cannot be stood on.
type Blocked struct {
	Size   int
	Levels int
	Cells  [][]bool // [z][y*Size+x]
}

// At reports whether (x,y,z) is blocked (out-of-range reports true: off-map
// is never standable).
func (b *Blocked) At(x, y, z int) bool {
	if b == nil || z < 0 || z >= b.Levels {
		return true
	}
	if x < 0 || y < 0 || x >= b.Size || y >= b.Size {
		return true
	}
	return b.Cells[z][y*b.Size+x]
}

// ComputeBlocked builds the impassable mask of m: water terrain, the zero
// bits of every object template's 6x8 passability bitmap (expanded from the
// object's bottom-right anchor), and the map boundary (off-map = blocked).
//
// Interaction objects (monsters, resources, …) are NOT special-cased: the
// single rule is "template passability 0-bit = blocked", exactly as the GH
// study §2.2/§4.1 measured. A hero standing on a cell covered by another
// object's bitmap is handled at frame time (the hero's own cell is forced
// standable — see Frame.Reach).
func ComputeBlocked(m *Map) *Blocked {
	b := &Blocked{Size: m.Size, Levels: len(m.Tiles), Cells: make([][]bool, len(m.Tiles))}
	for z := range m.Tiles {
		cells := make([]bool, m.Size*m.Size)
		for y := 0; y < m.Size; y++ {
			for x := 0; x < m.Size; x++ {
				if m.Tiles[z][y][x].TerrainType == TerrainWater {
					cells[y*m.Size+x] = true
				}
			}
		}
		b.Cells[z] = cells
	}
	for i := range m.Objects {
		o := &m.Objects[i]
		if o.TemplateIdx < 0 || o.TemplateIdx >= len(m.Templates) {
			continue
		}
		// Objects whose anchor is outside the map are skipped entirely, like
		// the GH study's frame.py (they are not placed on the map). Expanding
		// only their in-bounds bitmap tiles would disagree with §2.3 on maps
		// that carry such entries (Little Labyrinth has 2).
		if o.Z < 0 || o.Z >= b.Levels || o.X < 0 || o.Y < 0 || o.X >= m.Size || o.Y >= m.Size {
			continue
		}
		t := &m.Templates[o.TemplateIdx]
		cells := b.Cells[o.Z]
		for row := 0; row < 6; row++ {
			for col := 0; col < 8; col++ {
				if t.Passable(row, col) {
					continue
				}
				tx := o.X - (7 - col)
				ty := o.Y - (5 - row)
				if tx < 0 || ty < 0 || tx >= m.Size || ty >= m.Size {
					continue
				}
				cells[ty*m.Size+tx] = true
			}
		}
	}
	return b
}

// Frame is one tactical viewport cut from the strategic map.
type Frame struct {
	// W, H are the window dimensions (W must be odd for hexgrid.NewField).
	W, H int
	// X0, Y0 are the strategic-map coordinates of the window's top-left cell.
	X0, Y0 int
	// Z is the map level.
	Z int
	// CX, CY is the hero's strategic-map coordinate; local (CX-X0, CY-Y0).
	CX, CY int
	// Size is the strategic map size the frame was cut from.
	Size int
	// Cells is the frame's blocked mask, row-major [y*W+x]; the hero's own
	// cell is forced standable (false) when the window is cut.
	Cells []bool
}

// HeroLocal returns the hero's cell inside the frame (CX-X0, CY-Y0).
func (f *Frame) HeroLocal() (x, y int) { return f.CX - f.X0, f.CY - f.Y0 }

// CenterFrame cuts the clamped centre window around (cx,cy,z): the window is
// W x H and X0 = clamp(cx-W/2, 0, Size-W), Y0 = clamp(cy-H/2, 0, Size-H).
// The hero's own cell is forced standable in f.Cells (the GH study §9 risk
// 4: 16/37 Adiado heroes sit under another object's bitmap; a hero always
// stands on its own tile).
func CenterFrame(m *Map, b *Blocked, cx, cy, z, W, H int) (*Frame, error) {
	if W < 1 || H < 1 {
		return nil, fmt.Errorf("frame: width=%d height=%d must be positive", W, H)
	}
	if z < 0 || z >= b.Levels || z >= len(m.Tiles) {
		return nil, fmt.Errorf("frame: level %d outside map (levels=%d)", z, len(m.Tiles))
	}
	if m.Size < W || m.Size < H {
		return nil, fmt.Errorf("frame: %dx%d window does not fit in a %dx%d map", W, H, m.Size, m.Size)
	}
	if cx < 0 || cy < 0 || cx >= m.Size || cy >= m.Size {
		return nil, fmt.Errorf("frame: hero (%d,%d) outside the %dx%d map", cx, cy, m.Size, m.Size)
	}
	x0 := clampInt(cx-W/2, 0, m.Size-W)
	y0 := clampInt(cy-H/2, 0, m.Size-H)
	return cutFrame(m, b, cx, cy, z, W, H, x0, y0), nil
}

// cutFrame copies the W x H window at (x0,y0) into a Frame and forces the
// hero's cell standable.
func cutFrame(m *Map, b *Blocked, cx, cy, z, W, H, x0, y0 int) *Frame {
	f := &Frame{W: W, H: H, X0: x0, Y0: y0, Z: z, CX: cx, CY: cy, Size: m.Size, Cells: make([]bool, W*H)}
	src := b.Cells[z]
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			f.Cells[y*W+x] = src[(y0+y)*m.Size+(x0+x)]
		}
	}
	f.Cells[(cy-y0)*W+(cx-x0)] = false
	return f
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Free is the number of standable cells in the frame (hero cell included).
func (f *Frame) Free() int {
	n := 0
	for _, bl := range f.Cells {
		if !bl {
			n++
		}
	}
	return n
}

// BlockedCount is the number of blocked cells in the frame.
func (f *Frame) BlockedCount() int { return len(f.Cells) - f.Free() }

// Reach is the number of cells reachable from the hero's cell by 4-neighbour
// flood fill over standable cells of the frame (the GH study §2.3 metric).
// A frame with no blocked cells has Reach == Free.
func (f *Frame) Reach() int {
	seen, n := f.floodFill()
	_ = seen
	return n
}

// ReachMask returns the reachable set, row-major [y*W+x].
func (f *Frame) ReachMask() []bool {
	seen, _ := f.floodFill()
	return seen
}

func (f *Frame) floodFill() ([]bool, int) {
	seen := make([]bool, f.W*f.H)
	hx, hy := f.HeroLocal()
	if hx < 0 || hy < 0 || hx >= f.W || hy >= f.H {
		return seen, 0
	}
	if f.Cells[hy*f.W+hx] {
		return seen, 0
	}
	queue := make([]int, 0, f.W*f.H)
	start := hy*f.W + hx
	seen[start] = true
	queue = append(queue, start)
	n := 0
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		n++
		x, y := cur%f.W, cur/f.W
		try := func(nx, ny int) {
			if nx < 0 || ny < 0 || nx >= f.W || ny >= f.H {
				return
			}
			ni := ny*f.W + nx
			if seen[ni] || f.Cells[ni] {
				return
			}
			seen[ni] = true
			queue = append(queue, ni)
		}
		try(x+1, y)
		try(x-1, y)
		try(x, y+1)
		try(x, y-1)
	}
	return seen, n
}

// Closed reports whether the hero's connected component is a proper subset
// of the frame's free cells (reach < free): the window is "闭锁" and the
// caller may try the sliding fallback.
func (f *Frame) Closed() bool { return f.Reach() < f.Free() }

// SlidingBest searches every W x H window that contains the hero, in
// ascending (X0, Y0) order, and returns the one with the greatest Reach.
// Ties keep the first candidate encountered (identical to the GH study's
// sliding_window.py). W and H must fit in the map.
func SlidingBest(m *Map, b *Blocked, cx, cy, z, W, H int) (*Frame, error) {
	if W < 1 || H < 1 {
		return nil, fmt.Errorf("frame: width=%d height=%d must be positive", W, H)
	}
	if z < 0 || z >= b.Levels || z >= len(m.Tiles) {
		return nil, fmt.Errorf("frame: level %d outside map (levels=%d)", z, len(m.Tiles))
	}
	if m.Size < W || m.Size < H {
		return nil, fmt.Errorf("frame: %dx%d window does not fit in a %dx%d map", W, H, m.Size, m.Size)
	}
	if cx < 0 || cy < 0 || cx >= m.Size || cy >= m.Size {
		return nil, fmt.Errorf("frame: hero (%d,%d) outside the %dx%d map", cx, cy, m.Size, m.Size)
	}
	xLo, xHi := maxInt(0, cx-W+1), minInt(cx, m.Size-W)
	yLo, yHi := maxInt(0, cy-H+1), minInt(cy, m.Size-H)
	var best *Frame
	bestReach := -1
	for x0 := xLo; x0 <= xHi; x0++ {
		for y0 := yLo; y0 <= yHi; y0++ {
			f := cutFrame(m, b, cx, cy, z, W, H, x0, y0)
			if r := f.Reach(); r > bestReach {
				best, bestReach = f, r
			}
		}
	}
	return best, nil
}

// FrameFor returns the centre window when it is open (reach == free) and
// the sliding best window otherwise — the GH study's "中心窗口为主、闭锁时滑动
// 搜索兜底" policy. The returned bool reports whether the sliding fallback
// was used.
func FrameFor(m *Map, b *Blocked, cx, cy, z, W, H int) (*Frame, bool, error) {
	center, err := CenterFrame(m, b, cx, cy, z, W, H)
	if err != nil {
		return nil, false, err
	}
	if !center.Closed() {
		return center, false, nil
	}
	best, err := SlidingBest(m, b, cx, cy, z, W, H)
	if err != nil {
		return nil, false, err
	}
	return best, true, nil
}

// Rows renders the frame's blocked mask as H row strings of W characters:
// '#' = blocked, '.' = free, 'H' = the hero cell. The form is accepted by
// scenario.ParseFrame (blocked row strings: '#' or '1' = blocked).
func (f *Frame) Rows() []string {
	rows := make([]string, f.H)
	hx, hy := f.HeroLocal()
	for y := 0; y < f.H; y++ {
		row := make([]byte, f.W)
		for x := 0; x < f.W; x++ {
			switch {
			case x == hx && y == hy:
				row[x] = 'H'
			case f.Cells[y*f.W+x]:
				row[x] = '#'
			default:
				row[x] = '.'
			}
		}
		rows[y] = string(row)
	}
	return rows
}

// BlockedIndices returns the linear hex indices (y*W+x) of the blocked cells
// inside the frame (all columns, including the side columns — the caller
// feeding battle.Options.Obstacles goes through scenario.Frame.Obstacles,
// which drops the side columns).
func (f *Frame) BlockedIndices() []int {
	var out []int
	for i, bl := range f.Cells {
		if bl {
			out = append(out, i)
		}
	}
	return out
}

// HeroFrameStat is one hero's framing measurement (GH study §2.3).
type HeroFrameStat struct {
	HeroIndex int
	X, Y, Z   int
	Closed    bool // centre window: reach < free

	CenterX0, CenterY0 int
	CenterFree         int
	CenterReach        int
	CenterFreeFraction float64

	BestX0, BestY0 int // sliding best window (max reach over all windows containing the hero)
	BestFree       int
	BestReach      int
}

// FrameStats returns the framing measurements of every HERO (class 34)
// object in m at frame size W x H: the centre window (CenterX0/Y0, Free,
// Reach, Closed) and the sliding best window (BestX0/Y0, BestReach — max
// reach over all W x H windows containing the hero). The numbers match the
// GH study §2.3 (framing_stats.py / sliding_window.py).
func FrameStats(m *Map, W, H int) ([]HeroFrameStat, error) {
	b := ComputeBlocked(m)
	out := make([]HeroFrameStat, 0, len(m.Heroes))
	for i := range m.Heroes {
		h := &m.Heroes[i]
		if h.Z < 0 || h.Z >= b.Levels {
			continue
		}
		center, err := CenterFrame(m, b, h.X, h.Y, h.Z, W, H)
		if err != nil {
			return nil, err
		}
		best, err := SlidingBest(m, b, h.X, h.Y, h.Z, W, H)
		if err != nil {
			return nil, err
		}
		cf, cr := center.Free(), center.Reach()
		out = append(out, HeroFrameStat{
			HeroIndex: i,
			X:         h.X, Y: h.Y, Z: h.Z,
			Closed:   cr < cf,
			CenterX0: center.X0, CenterY0: center.Y0,
			CenterFree:         cf,
			CenterReach:        cr,
			CenterFreeFraction: float64(cf) / float64(W*H),
			BestX0:             best.X0, BestY0: best.Y0,
			BestFree:  best.Free(),
			BestReach: best.Reach(),
		})
	}
	return out, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
