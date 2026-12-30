// Package ghvisual renders a GH R6/R7 battle as pure-Go PNG / GIF frames: one
// picture per battle snapshot ("start" and after every round) — the 19x33
// strategic frame the battle stands on (obstacles, hero cell, side A stacks,
// side B stacks) with the result numbers (winner/rounds/aliveA/aliveB) drawn
// in the top-left corner.
//
// Zero dependencies: only image, image/color, image/png, image/gif,
// image/draw and image/font-dependent-free bitmap glyphs from the standard
// library. Every pixel is deterministic: the same frames produce the same
// PNG bytes on every run (sha256 pinned in ghvisual_test.go).
package ghvisual

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"unicode"
)

// Frame is one snapshot to draw: the 19x33 grid plus the stacks alive at that
// moment and the result/side numbers for the corner label.
type Frame struct {
	// W, H are the grid dimensions (19x33 on the GH frame).
	W, H int
	// Cells is the blocked mask, row-major [y*W+x] (true = obstacle '#').
	Cells []bool
	// Hero local cell (heroX, heroY inside the frame).
	HeroX, HeroY int
	// Stacks: side 'A' or 'B', slot, qty, position (linear hex index).
	Stacks []StackMark
	// Phase is the snapshot label ("start", "round 1", …).
	Phase string
	// Round is the battle round number (0 = start).
	Round int
	// Winner/Rounds/AliveA/AliveB are printed in the corner label. On the
	// "start" frame Winner is "" and Rounds is 0 (the battle is not over yet;
	// AliveA/AliveB are the live totals at that moment).
	Winner string
	Rounds int
	AliveA int
	AliveB int
}

// StackMark is one stack on the frame: side, slot, surviving quantity and its
// head position (linear hex index on the frame's W-wide grid).
type StackMark struct {
	Side string // "A" or "B"
	Slot int
	Qty  int
	Pos  int
	// DoubleWide marks a two-hex stack (the second hex is drawn too).
	DoubleWide bool
}

// Cell is one rendered grid cell, side = cellPx.
const (
	cellPx   = 18
	marginPx = 10
	labelPx  = 146 // header band above the grid: phase + winner line + alive line
)

// Palette: flat colours, no gradients/anti-aliasing — PNG bytes are stable.
var (
	colBG        = color.RGBA{18, 20, 26, 255}
	colFree      = color.RGBA{54, 64, 78, 255}
	colObstacle  = color.RGBA{118, 86, 58, 255}
	colSideCol   = color.RGBA{32, 36, 44, 255}
	colHero      = color.RGBA{240, 200, 60, 255}
	colSideA     = color.RGBA{70, 130, 220, 255}
	colSideAFill = color.RGBA{216, 228, 246, 255}
	colSideB     = color.RGBA{205, 70, 70, 255}
	colSideBFill = color.RGBA{250, 222, 222, 255}
	colGridLine  = color.RGBA{30, 34, 42, 255}
	colText      = color.RGBA{232, 236, 242, 255}
	colTextDim   = color.RGBA{150, 158, 170, 255}
)

// 5x7 bitmap glyphs for the characters the frames use (digits, the three
// stack/hero letters, and the label words' letters are drawn by a 5x7 font
// table below — pure Go, no font dependency).
type glyph [7]string

// Letters used anywhere in a frame: the label words and the cell marks.
const labelChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789=. -:/_()"

var font5x7 = map[rune]glyph{}

func init() {
	// Digits and the handful of uppercase letters a legible corner label needs.
	g := func(rows ...string) glyph {
		var gl glyph
		for i := 0; i < len(rows) && i < 7; i++ {
			gl[i] = rows[i]
		}
		return gl
	}
	digits := map[rune]glyph{
		'0': g("01110", "10001", "10011", "10101", "11001", "10001", "01110"),
		'1': g("00100", "01100", "00100", "00100", "00100", "00100", "01110"),
		'2': g("01110", "10001", "00001", "00110", "01000", "10000", "11111"),
		'3': g("11110", "00001", "00001", "01110", "00001", "00001", "11110"),
		'4': g("00010", "00110", "01010", "10010", "11111", "00010", "00010"),
		'5': g("11111", "10000", "11110", "00001", "00001", "10001", "01110"),
		'6': g("00110", "01000", "10000", "11110", "10001", "10001", "01110"),
		'7': g("11111", "00001", "00010", "00100", "01000", "01000", "01000"),
		'8': g("01110", "10001", "10001", "01110", "10001", "10001", "01110"),
		'9': g("01110", "10001", "10001", "01111", "00001", "00010", "01100"),
	}
	for r, gl := range digits {
		font5x7[r] = gl
	}
	letters := map[rune]glyph{
		'A': g("01110", "10001", "10001", "11111", "10001", "10001", "10001"),
		'B': g("11110", "10001", "10001", "11110", "10001", "10001", "11110"),
		'D': g("11110", "10001", "10001", "10001", "10001", "10001", "11110"),
		'E': g("11111", "10000", "10000", "11110", "10000", "10000", "11111"),
		'F': g("11111", "10000", "10000", "11110", "10000", "10000", "10000"),
		'H': g("10001", "10001", "10001", "11111", "10001", "10001", "10001"),
		'I': g("01110", "00100", "00100", "00100", "00100", "00100", "01110"),
		'L': g("10000", "10000", "10000", "10000", "10000", "10000", "11111"),
		'N': g("10001", "11001", "10101", "10011", "10001", "10001", "10001"),
		'O': g("01110", "10001", "10001", "10001", "10001", "10001", "01110"),
		'P': g("11110", "10001", "10001", "11110", "10000", "10000", "10000"),
		'R': g("11110", "10001", "10001", "11110", "10100", "10010", "10001"),
		'S': g("01111", "10000", "10000", "01110", "00001", "00001", "11110"),
		'T': g("11111", "00100", "00100", "00100", "00100", "00100", "00100"),
		'U': g("10001", "10001", "10001", "10001", "10001", "10001", "01110"),
		'V': g("10001", "10001", "10001", "10001", "10001", "01010", "00100"),
		'W': g("10001", "10001", "10001", "10101", "10101", "10101", "01010"),
		'X': g("10001", "10001", "01010", "00100", "01010", "10001", "10001"),
		'Y': g("10001", "10001", "01010", "00100", "00100", "00100", "00100"),
		'M': g("10001", "11011", "10101", "10101", "10001", "10001", "10001"),
		'C': g("01110", "10001", "10000", "10000", "10000", "10001", "01110"),
		'G': g("01110", "10001", "10000", "10111", "10001", "10001", "01110"),
		'K': g("10001", "10010", "10100", "11000", "10100", "10010", "10001"),
		'Q': g("01110", "10001", "10001", "10001", "10101", "10010", "01101"),
		'J': g("00111", "00010", "00010", "00010", "00010", "10010", "01100"),
		'Z': g("11111", "00001", "00010", "00100", "01000", "10000", "11111"),
	}
	for r, gl := range letters {
		font5x7[r] = gl
		switch r {
		case 'A', 'B', 'H', 'W', 'R', 'D', 'S', 'L', 'O', 'N':
			// lowercase forms reuse the uppercase glyph so mixed-case labels
			// ("winner=", "rounds=", "aliveA=", "aliveB=") stay legible.
			font5x7[r+'a'-'A'] = gl
		}
	}
	font5x7['='] = g("00000", "00000", "11111", "00000", "11111", "00000", "00000")
	font5x7[':'] = g("00000", "00100", "00000", "00000", "00100", "00000", "00000")
	font5x7[' '] = g()
	font5x7['.'] = g("00000", "00000", "00000", "00000", "00000", "00000", "00100")
	font5x7['-'] = g("00000", "00000", "00000", "11111", "00000", "00000", "00000")
	font5x7['/'] = g("00001", "00010", "00010", "00100", "01000", "01000", "10000")
	font5x7['('] = g("00110", "01000", "01000", "01000", "01000", "01000", "00110")
	font5x7[')'] = g("01100", "00010", "00010", "00010", "00010", "00010", "01100")
}

// textWidth is the pixel width of s at scale px (5 wide + 1 gap per glyph).
func textWidth(s string, px int) int {
	if len(s) == 0 {
		return 0
	}
	return (len(s)*6 - 1) * px
}

// drawText draws s at (x,y) with each font pixel as a px*px block. Unknown
// runes are skipped (never a panic).
func drawText(img *image.RGBA, x, y int, s string, px int, col color.Color) {
	cur := x
	for _, r := range s {
		gl, ok := font5x7[r]
		if !ok {
			gl, ok = font5x7[unicode.ToUpper(r)]
		}
		if ok {
			for row := 0; row < 7; row++ {
				for cx := 0; cx < 5 && cx < len(gl[row]); cx++ {
					if gl[row][cx] == '1' {
						fillRect(img, cur+cx*px, y+row*px, px, px, col)
					}
				}
			}
		}
		cur += 6 * px
	}
}

func fillRect(img *image.RGBA, x, y, w, h int, col color.Color) {
	r := image.Rect(x, y, x+w, y+h).Intersect(img.Bounds())
	draw.Draw(img, r, &image.Uniform{C: col}, image.Point{}, draw.Src)
}

// glyph3x5 is the tiny cell mark font: 'H', 'A', 'B' drawn inside a cell.
var glyph3x5 = map[byte][5]string{
	'H': {"101", "101", "111", "101", "101"},
	'A': {"010", "101", "111", "101", "101"},
	'B': {"110", "101", "110", "101", "110"},
}

func drawCellMark(img *image.RGBA, x, y, px int, ch byte, col color.Color) {
	gl, ok := glyph3x5[ch]
	if !ok {
		return
	}
	// 5x5 pixel box centred in the cell: scale 2 (10x10) for cellPx 18.
	s := 2
	ox := x + (px-3*s)/2
	oy := y + (px-5*s)/2
	for row := 0; row < 5; row++ {
		for cx := 0; cx < 3; cx++ {
			if gl[row][cx] == '1' {
				fillRect(img, ox+cx*s, oy+row*s, s, s, col)
			}
		}
	}
}

// Render draws one frame and returns the RGBA image.
func Render(fr Frame) *image.RGBA {
	w := fr.W
	h := fr.H
	imgW := marginPx*2 + w*cellPx
	imgH := marginPx + labelPx + h*cellPx + marginPx
	img := image.NewRGBA(image.Rect(0, 0, imgW, imgH))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: colBG}, image.Point{}, draw.Src)

	// corner label (top-left band): "phase", "winner= rounds= aliveA= aliveB="
	label := fmt.Sprintf("winner=%s rounds=%d aliveA=%d aliveB=%d", dashIfEmpty(fr.Winner), fr.Rounds, fr.AliveA, fr.AliveB)
	phase := fr.Phase
	if phase == "" {
		phase = fmt.Sprintf("round %d", fr.Round)
	}
	// 3x scale: 7*3 = 21 px tall per line, fits labelPx.
	scale := 3
	if tw := textWidth(label, scale); tw > imgW-marginPx*2 {
		// Shrink the scale until the whole line fits (never clip the label).
		for scale > 1 && textWidth(label, scale) > imgW-marginPx*2 {
			scale--
		}
	}
	// Header line 1: the phase (left) — 4x scale if it fits.
	ps := 4
	for ps > 1 && textWidth(phase, ps) > imgW-marginPx*2 {
		ps--
	}
	drawText(img, marginPx, marginPx, phase, ps, colTextDim)
	// Header lines 2-3: the result line. If one line fits at a readable scale
	// keep it on one line; otherwise split at " aliveA=" (two lines) so the
	// label stays large.
	if textWidth(label, 4) <= imgW-marginPx*2 {
		drawText(img, marginPx, marginPx+7*ps+10, label, 4, colText)
	} else {
		a := fmt.Sprintf("winner=%s rounds=%d", dashIfEmpty(fr.Winner), fr.Rounds)
		b := fmt.Sprintf("aliveA=%d aliveB=%d", fr.AliveA, fr.AliveB)
		ls := 4
		for ls > 1 && (textWidth(a, ls) > imgW-marginPx*2 || textWidth(b, ls) > imgW-marginPx*2) {
			ls--
		}
		y := marginPx + 7*ps + 6
		drawText(img, marginPx, y, a, ls, colText)
		drawText(img, marginPx, y+7*ls+6, b, ls, colText)
	}

	// grid origin
	gx := marginPx
	gy := marginPx + labelPx
	// background cells
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			col := colFree
			if x == 0 || x == w-1 {
				col = colSideCol
			}
			if fr.Cells != nil && y*w+x < len(fr.Cells) && fr.Cells[y*w+x] && x > 0 && x < w-1 {
				col = colObstacle
			}
			fillRect(img, gx+x*cellPx, gy+y*cellPx, cellPx-1, cellPx-1, col)
		}
	}
	// grid lines (1 px gaps already from the -1 width; draw the divider for
	// clarity on the side columns)
	for x := 0; x <= w; x++ {
		fillRect(img, gx+x*cellPx-1, gy, 1, h*cellPx, colGridLine)
	}
	for y := 0; y <= h; y++ {
		fillRect(img, gx, gy+y*cellPx-1, w*cellPx, 1, colGridLine)
	}
	// hero cell
	if fr.HeroX >= 0 && fr.HeroX < w && fr.HeroY >= 0 && fr.HeroY < h {
		cx, cy := fr.HeroX, fr.HeroY
		fillRect(img, gx+cx*cellPx, gy+cy*cellPx, cellPx-1, cellPx-1, colHero)
		drawCellMark(img, gx+cx*cellPx, gy+cy*cellPx, cellPx, 'H', colBG)
	}
	// stacks: A squares with blue border, B squares with red border, the side
	// letter drawn inside (the active stack's slot is not needed to read the
	// frame; the letter says which side owns the stack).
	for _, st := range fr.Stacks {
		if st.Pos < 0 || st.Pos >= w*h {
			continue
		}
		hexes := []int{st.Pos}
		if st.DoubleWide && st.Side == "A" {
			if st.Pos%w > 0 {
				hexes = append(hexes, st.Pos-1)
			}
		} else if st.DoubleWide && st.Side == "B" {
			if st.Pos%w < w-1 {
				hexes = append(hexes, st.Pos+1)
			}
		}
		edge, fill := colSideA, colSideAFill
		mark := byte('A')
		if st.Side == "B" {
			edge, fill, mark = colSideB, colSideBFill, 'B'
		}
		for _, hx := range hexes {
			x, y := hx%w, hx/w
			// hexgrid.CheckObstacles / PlaceStacks never put a stack on a
			// side column; skip defensively.
			if x <= 0 || x >= w-1 {
				continue
			}
			px, py := gx+x*cellPx, gy+y*cellPx
			fillRect(img, px, py, cellPx-1, cellPx-1, edge)
			fillRect(img, px+2, py+2, cellPx-5, cellPx-5, fill)
		}
		// letter on the head hex only
		hx, hy := st.Pos%w, st.Pos/w
		if hx > 0 && hx < w-1 {
			drawCellMark(img, gx+hx*cellPx, gy+hy*cellPx, cellPx, mark, edge)
		}
	}
	return img
}

func dashIfEmpty(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// PNG encodes one frame as PNG (deterministic: no timestamps in the encoder
// path — image/png writes only the pixel data, IHDR/IDAT/IEND).
func PNG(fr Frame) ([]byte, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, Render(fr)); err != nil {
		return nil, fmt.Errorf("png encode: %w", err)
	}
	return b.Bytes(), nil
}

// GIF encodes frames as one animated GIF (delay in 1/100 s). The palette is
// built from the frames' own colours (no external quantizer), so the bytes are
// deterministic.
func GIF(frames []Frame, delay int) ([]byte, error) {
	if len(frames) == 0 {
		return nil, fmt.Errorf("gif: no frames")
	}
	if delay <= 0 {
		delay = 60
	}
	pal := paletteOf(frames)
	localPal := make(color.Palette, len(pal))
	for i, c := range pal {
		localPal[i] = c
	}
	imgs := make([]*image.Paletted, 0, len(frames))
	for _, fr := range frames {
		rgba := Render(fr)
		paletted := image.NewPaletted(rgba.Bounds(), localPal)
		for y := 0; y < rgba.Bounds().Dy(); y++ {
			for x := 0; x < rgba.Bounds().Dx(); x++ {
				c := rgba.RGBAAt(x, y)
				bestD, bi := 1<<30, 0
				for i, pc := range pal {
					pr, pg, pb, _ := pc.RGBA()
					d := absi(int(pr>>8)-int(c.R)) + absi(int(pg>>8)-int(c.G)) + absi(int(pb>>8)-int(c.B))
					if d < bestD {
						bestD, bi = d, i
					}
				}
				paletted.SetColorIndex(x, y, uint8(bi))
			}
		}
		imgs = append(imgs, paletted)
	}
	var b bytes.Buffer
	g := &gif.GIF{Image: imgs, Delay: make([]int, len(imgs))}
	for i := range imgs {
		g.Delay[i] = delay
	}
	if err := gif.EncodeAll(&b, g); err != nil {
		return nil, fmt.Errorf("gif encode: %w", err)
	}
	return b.Bytes(), nil
}

// paletteOf lists every colour Render can draw, in a fixed order.
func paletteOf(frames []Frame) []color.RGBA {
	return []color.RGBA{colBG, colFree, colObstacle, colSideCol, colHero, colSideA, colSideAFill, colSideB, colSideBFill, colGridLine, colText, colTextDim}
}

func absi(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
