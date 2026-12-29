package scenario

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

func loadAdiadoFrame(t *testing.T) (*Frame, map[hexgrid.Hex]bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "frame-adiado-127-122-19x33.json"))
	if err != nil {
		t.Fatal(err)
	}
	fr, err := ParseFrame(raw)
	if err != nil {
		t.Fatal(err)
	}
	if fr.Width != 19 || fr.Height != 33 || fr.X0 != 118 || fr.Y0 != 106 {
		t.Fatalf("frame header = %dx%d origin (%d,%d)", fr.Width, fr.Height, fr.X0, fr.Y0)
	}
	// Independent expectation straight from the snapshot cells: non-side-column blocked cells.
	var cells rawCells
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(doc["cells"], &cells); err != nil {
		t.Fatal(err)
	}
	want := map[hexgrid.Hex]bool{}
	for _, row := range cells {
		for _, c := range row {
			if !c.Blocked {
				continue
			}
			x, y := c.X-fr.X0, c.Y-fr.Y0
			if x == 0 || x == fr.Width-1 {
				continue
			}
			want[hexgrid.Hex(y*fr.Width+x)] = true
		}
	}
	return fr, want
}

func TestFrameObstaclesFromCells(t *testing.T) {
	fr, want := loadAdiadoFrame(t)
	obs, err := fr.Obstacles()
	if err != nil {
		t.Fatal(err)
	}
	if len(obs) != len(want) || len(want) == 0 {
		t.Fatalf("obstacles=%d want=%d", len(obs), len(want))
	}
	for _, h := range obs {
		if !want[h] {
			t.Fatalf("unexpected obstacle hex %d", h)
		}
		if x := int(h) % fr.Width; x == 0 || x == fr.Width-1 {
			t.Fatalf("obstacle hex %d sits on side column x=%d", h, x)
		}
	}
}

func TestFrameParseAllForms(t *testing.T) {
	fr, want := loadAdiadoFrame(t)
	rows := make([]string, fr.Height)
	for y := 0; y < fr.Height; y++ {
		b := make([]byte, fr.Width)
		for x := 0; x < fr.Width; x++ {
			b[x] = '.'
			if want[hexgrid.Hex(y*fr.Width+x)] {
				b[x] = '#'
			}
		}
		rows[y] = string(b)
	}
	idx := make([]int, 0, len(want))
	for h := range want {
		idx = append(idx, int(h))
	}
	for name, doc := range map[string]any{
		"row-strings": map[string]any{"width": 19, "height": 33, "x0": 118, "y0": 106, "blocked": rows},
		"hex-indices": map[string]any{"width": 19, "height": 33, "blocked": idx},
	} {
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		f2, err := ParseFrame(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		obs, err := f2.Obstacles()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(obs) != len(want) {
			t.Fatalf("%s: got %d obstacles, want %d", name, len(obs), len(want))
		}
		for _, h := range obs {
			if !want[h] {
				t.Fatalf("%s: unexpected hex %d", name, h)
			}
		}
	}
	// side-column cells in the cells form are ignored, not errors
	edge := `{"frame":{"width":5,"height":3},"cells":[[{"x":0,"y":0,"blocked":true},{"x":2,"y":1,"blocked":true},{"x":4,"y":2,"blocked":true}]]}`
	fe, err := ParseFrame([]byte(edge))
	if err != nil {
		t.Fatal(err)
	}
	oe, err := fe.Obstacles()
	if err != nil {
		t.Fatal(err)
	}
	if len(oe) != 1 || oe[0] != hexgrid.Hex(1*5+2) {
		t.Fatalf("edge filter = %v", oe)
	}
}

func TestFrameErrors(t *testing.T) {
	cases := map[string]string{
		"zero-size":       `{"width":0,"height":33}`,
		"index-oob":       `{"width":5,"height":3,"blocked":[15]}`,
		"pair-oob":        `{"width":5,"height":3,"blocked":[[5,0]]}`,
		"row-count":       `{"width":5,"height":3,"blocked":[".....","....."]}`,
		"row-width":       `{"width":5,"height":3,"blocked":["...","...","..."]}`,
		"cell-out-frame":  `{"frame":{"width":5,"height":3,"x0":10,"y0":10},"cells":[[{"x":10,"y":10,"blocked":true},{"x":16,"y":10,"blocked":true}]]}`,
		"bad-blocked":     `{"width":5,"height":3,"blocked":["a"]}`,
	}
	for name, doc := range cases {
		fr, err := ParseFrame([]byte(doc))
		if err != nil {
			continue
		}
		if _, err := fr.Obstacles(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestSpecFrameBuilderFieldAndObstacles(t *testing.T) {
	rawScen, err := os.ReadFile(filepath.Join("testdata", "frame-scenario.json"))
	if err != nil {
		t.Fatal(err)
	}
	spec, err := ParseSpec(rawScen)
	if err != nil {
		t.Fatal(err)
	}
	opts, err := spec.Options()
	if err != nil {
		t.Fatal(err)
	}
	if opts.Field.Width() != 19 || opts.Field.Height() != 33 {
		t.Fatalf("field = %dx%d", opts.Field.Width(), opts.Field.Height())
	}
	fr, want := loadAdiadoFrame(t)
	got, err := fr.Obstacles()
	if err != nil {
		t.Fatal(err)
	}
	if len(opts.Obstacles) != len(got) || len(got) != len(want) {
		t.Fatalf("Options.Obstacles=%d want=%d", len(opts.Obstacles), len(want))
	}
	// every obstacle must pass CheckObstacles on the frame field
	if _, err := opts.Field.CheckObstacles(opts.Obstacles); err != nil {
		t.Fatalf("CheckObstacles: %v", err)
	}
}

func TestSpecFrameWidthConflictAndOverride(t *testing.T) {
	conflict := `{"sideA":[[13,10]],"sideB":[[1,100]],"width":17,"frame":{"width":19,"height":33,"blocked":[]}}`
	if _, err := ParseSpec([]byte(conflict)); err != nil {
		t.Fatal(err)
	}
	spec, _ := ParseSpec([]byte(conflict))
	if _, err := spec.Options(); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("expected width conflict, got %v", err)
	}
	agree := `{"sideA":[[13,10]],"sideB":[[1,100]],"width":19,"height":33,"frame":{"width":19,"height":33,"blocked":[[2,1]]}}`
	spec2, _ := ParseSpec([]byte(agree))
	opts, err := spec2.Options()
	if err != nil {
		t.Fatal(err)
	}
	if len(opts.Obstacles) != 1 || opts.Obstacles[0] != hexgrid.Hex(19+2) {
		t.Fatalf("obstacles = %v", opts.Obstacles)
	}
}
