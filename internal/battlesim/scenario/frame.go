package scenario

import (
	"encoding/json"
	"fmt"

	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

// Frame describes a battlefield viewport cut from a strategic map (the GH
// "取景框"): Width/Height are the hex field dimensions (odd-r offset grid,
// row-major hex index y*Width+x), X0/Y0 are the strategic-map origin the
// frame was cut from, and the blocked cells become battle.Options.Obstacles.
//
// On-disk forms accepted by ParseFrame:
//
//  1. The raw strategic-map frame snapshot:
//     {"frame":{"x0":118,"y0":106,"width":19,"height":33},
//     "cells":[[{"x":118,"y":106,"blocked":true,...}, ...], ...]}
//     cell coordinates are map coordinates (local = (x-X0, y-Y0)).
//  2. A bare frame object:
//     {"width":19,"height":33,"x0":118,"y0":106,
//     "blocked":[hex index, ...]  |  [[x,y], ...]  |  ["########....##", ...]}
//     blocked numbers are linear hex indices (y*Width+x), pairs are local
//     (x,y) cell coordinates, and strings are Height row strings of Width
//     characters ('#' or '1' = blocked, anything else = free).
//
// Blocked cells on the side columns x=0 and x=Width-1 are ignored: those
// columns are the untraversable side columns console renders as "###", and
// hexgrid.CheckObstacles refuses them as obstacles.
type Frame struct {
	Width   int             `json:"width"`
	Height  int             `json:"height"`
	X0      int             `json:"x0,omitempty"`
	Y0      int             `json:"y0,omitempty"`
	Blocked json.RawMessage `json:"blocked,omitempty"`
	Cells   json.RawMessage `json:"cells,omitempty"`
}

// ParseFrame decodes either frame JSON form (see Frame).
func ParseFrame(data []byte) (*Frame, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("frame JSON: %w", err)
	}
	if raw, ok := doc["frame"]; ok {
		var f Frame
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, fmt.Errorf("frame JSON: frame: %w", err)
		}
		if c, ok := doc["cells"]; ok {
			f.Cells = c
		}
		return &f, nil
	}
	var f Frame
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("frame JSON: %w", err)
	}
	return &f, nil
}

// rawCells is the cells[row][col] snapshot form.
type rawCells [][]struct {
	X       int  `json:"x"`
	Y       int  `json:"y"`
	Blocked bool `json:"blocked"`
}

// Obstacles converts the frame's blocked cells into hex indices on the
// frame's own Width x Height grid. Side-column cells (x=0, x=Width-1) are
// skipped; out-of-range coordinates, wrong row lengths and malformed blocked
// entries are errors (never silently dropped).
func (f *Frame) Obstacles() ([]hexgrid.Hex, error) {
	if f.Width <= 0 || f.Height <= 0 {
		return nil, fmt.Errorf("frame: width=%d height=%d must be positive", f.Width, f.Height)
	}
	var raw []hexgrid.Hex
	add := func(x, y int) {
		raw = append(raw, hexgrid.Hex(y*f.Width+x))
	}
	if len(f.Blocked) > 0 {
		var entries []json.RawMessage
		if err := json.Unmarshal(f.Blocked, &entries); err != nil {
			return nil, fmt.Errorf("frame: blocked: expected a JSON array: %w", err)
		}
		if len(entries) > 0 {
			// Row-string form: the first entry is a JSON string.
			var first string
			if err := json.Unmarshal(entries[0], &first); err == nil {
				if len(entries) != f.Height {
					return nil, fmt.Errorf("frame: blocked has %d row strings, want height=%d", len(entries), f.Height)
				}
				for y, e := range entries {
					var row string
					if err := json.Unmarshal(e, &row); err != nil {
						return nil, fmt.Errorf("frame: blocked[%d]: %w", y, err)
					}
					if len(row) != f.Width {
						return nil, fmt.Errorf("frame: blocked[%d] has %d characters, want width=%d", y, len(row), f.Width)
					}
					for x := 0; x < len(row); x++ {
						if row[x] == '#' || row[x] == '1' {
							add(x, y)
						}
					}
				}
			} else {
				for i, e := range entries {
					var h int
					if err := json.Unmarshal(e, &h); err == nil {
						if h < 0 || h >= f.Width*f.Height {
							return nil, fmt.Errorf("frame: blocked[%d]=%d is outside the %dx%d grid (0..%d)", i, h, f.Width, f.Height, f.Width*f.Height-1)
						}
						raw = append(raw, hexgrid.Hex(h))
						continue
					}
					var pair []int
					if err := json.Unmarshal(e, &pair); err != nil || len(pair) != 2 {
						return nil, fmt.Errorf("frame: blocked[%d]: expected a hex index, [x,y] pair or row strings", i)
					}
					x, y := pair[0], pair[1]
					if x < 0 || x >= f.Width || y < 0 || y >= f.Height {
						return nil, fmt.Errorf("frame: blocked[%d]=[%d,%d] is outside the %dx%d grid", i, x, y, f.Width, f.Height)
					}
					add(x, y)
				}
			}
		}
	}
	if len(f.Cells) > 0 {
		var cells rawCells
		if err := json.Unmarshal(f.Cells, &cells); err != nil {
			return nil, fmt.Errorf("frame: cells: %w", err)
		}
		for r, row := range cells {
			for c, cell := range row {
				if !cell.Blocked {
					continue
				}
				x, y := cell.X-f.X0, cell.Y-f.Y0
				if x < 0 || x >= f.Width || y < 0 || y >= f.Height {
					return nil, fmt.Errorf("frame: cells[%d][%d] at map (%d,%d) is outside the frame origin (%d,%d) + %dx%d",
						r, c, cell.X, cell.Y, f.X0, f.Y0, f.Width, f.Height)
				}
				add(x, y)
			}
		}
	}
	out := make([]hexgrid.Hex, 0, len(raw))
	seen := make(map[hexgrid.Hex]bool, len(raw))
	for _, h := range raw {
		x := int(h) % f.Width
		if x == 0 || x == f.Width-1 {
			continue // side column: already rendered "###", not an obstacle hex
		}
		if seen[h] {
			continue
		}
		seen[h] = true
		out = append(out, h)
	}
	return out, nil
}

// Canonical returns a bare frame object with blocked as linear hex indices
// (the form written into a scenario document by `h3sim run --frame`).
func (f *Frame) Canonical() ([]byte, error) {
	obs, err := f.Obstacles()
	if err != nil {
		return nil, err
	}
	if obs == nil {
		obs = []hexgrid.Hex{}
	}
	doc := struct {
		Width   int           `json:"width"`
		Height  int           `json:"height"`
		X0      int           `json:"x0,omitempty"`
		Y0      int           `json:"y0,omitempty"`
		Blocked []hexgrid.Hex `json:"blocked"`
	}{Width: f.Width, Height: f.Height, X0: f.X0, Y0: f.Y0, Blocked: obs}
	return json.Marshal(doc)
}
