package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCLIASCIIAndLog(t *testing.T) {
	dir := t.TempDir()
	scen := filepath.Join(dir, "x.json")
	if err := os.WriteFile(scen, []byte(`{"sideA":[[13,10]],"sideB":[[1,100]]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "events.jsonl")
	outPath := filepath.Join(dir, "out.json")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"run", "--scenario", scen, "--ascii", "--log", logPath, "--out", outPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d stderr=%s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), `"winner"`) {
		t.Fatal("--out must keep the result JSON off stdout")
	}
	if !strings.Contains(stdout.String(), "== battle start ==") || !strings.Contains(stdout.String(), "== after round 1 ==") {
		t.Fatalf("ascii output missing sections:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "A0*") {
		t.Fatalf("ascii output missing active stack:\n%s", stdout.String())
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var res map[string]any
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	if res["winner"] != "A" || res["rounds"].(float64) != 1 {
		t.Fatalf("result = %s", raw)
	}
	ev, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(ev), "\n"), "\n")
	if len(lines) < 5 {
		t.Fatalf("event log lines = %d", len(lines))
	}
	for _, ln := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(ln), &m); err != nil {
			t.Fatalf("bad JSONL line: %s", ln)
		}
	}
}

func TestRunCLIJSONOnlyToStdout(t *testing.T) {
	dir := t.TempDir()
	scen := filepath.Join(dir, "x.json")
	if err := os.WriteFile(scen, []byte(`{"sideA":[[2,10]],"sideB":[[0,40]]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"run", "--scenario", scen}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d %s", code, stderr.String())
	}
	var res map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("stdout not JSON: %v\n%s", err, stdout.String())
	}
	if res["winner"] != "B" || res["rounds"].(float64) != 5 || res["aliveA"].(float64) != 0 || res["aliveB"].(float64) != 30 {
		t.Fatalf("result = %v", res)
	}
}

func TestRunCLIErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"run"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing --scenario exit = %d", code)
	}
	if code := Run([]string{"bogus"}, &stdout, &stderr); code != 2 {
		t.Fatalf("unknown command exit = %d", code)
	}
	dir := t.TempDir()
	scen := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(scen, []byte(`{"sideA":[[1,1]]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if code := Run([]string{"run", "--scenario", scen}, &stdout, &stderr); code != 1 {
		t.Fatalf("invalid scenario exit = %d", code)
	}
	if !strings.Contains(stderr.String(), "sideB") {
		t.Fatalf("stderr should name the cause: %s", stderr.String())
	}
}

func TestVersionAndHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"version"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "h3sim") {
		t.Fatal("version")
	}
	stdout.Reset()
	if code := Run([]string{"-h"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "h3sim run --scenario") {
		t.Fatal("help")
	}
}

func TestRunCLICustomFieldFlags(t *testing.T) {
	dir := t.TempDir()
	scen := filepath.Join(dir, "x.json")
	if err := os.WriteFile(scen, []byte(`{"sideA":[[13,10]],"sideB":[[1,100]]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{"run", "--scenario", scen, "--width", "9", "--height", "7", "--ascii"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "y= 6 ") || strings.Contains(out, "y= 7 ") {
		t.Fatalf("expected 7 rows in ascii output:\n%s", out)
	}
	if !strings.Contains(out, "x0  x1  x2  x3  x4  x5  x6  x7  x8") {
		t.Fatalf("expected 9-column ruler:\n%s", out)
	}
	if !strings.Contains(out, "at hex 28") {
		t.Fatalf("9x7 attacker position missing:\n%s", out)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"run", "--scenario", scen, "--width", "9", "--height", "7", "--ascii", "--cell-width", "5"}, &stdout, &stderr); code != 0 {
		t.Fatalf("cell-width exit %d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "x0   x1   x2") {
		t.Fatalf("--cell-width 5 must widen the gutter:\n%s", stdout.String())
	}
	// CLI path on the GH 19x33 frame: --width/--height override drives the same
	// validation path and the ascii grid has 33 rows of 19 columns.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"run", "--scenario", scen, "--width", "19", "--height", "33", "--ascii"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("19x33 exit %d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "y=32 ") || strings.Contains(stdout.String(), "y=33 ") {
		t.Fatalf("expected 33 rows:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "x18") {
		t.Fatalf("expected 19 columns:\n%s", stdout.String())
	}
	// illegal flag values are refused with a non-zero exit and a named cause
	for _, args := range [][]string{
		{"run", "--scenario", scen, "--width", "10"},
		{"run", "--scenario", scen, "--height", "2"},
		{"run", "--scenario", scen, "--width", "9999"},
	} {
		stderr.Reset()
		code := Run(args, &stdout, &stderr)
		if code == 0 {
			t.Fatalf("%v must fail", args)
		}
		if !strings.Contains(stderr.String(), "invalid battlefield size") {
			t.Fatalf("%v stderr=%s", args, stderr.String())
		}
	}
}

// parseAsciiGrid reads the first rendered grid ("battle start") of --ascii
// output into fh rows of fw three-character tokens. A row line is
// "y=%2d " (5 chars), an optional 1-char indent on odd y, then tokens at a
// fixed 4-char pitch (3-char token + 1-char gutter).
func parseAsciiGrid(t *testing.T, out string, fw, fh int) [][]string {
	t.Helper()
	var grid [][]string
	for _, ln := range strings.Split(out, "\n") {
		if !strings.HasPrefix(ln, "y=") {
			if len(grid) > 0 {
				break
			}
			continue
		}
		y := len(grid)
		rest := ln[5:]
		if y%2 == 1 {
			rest = rest[1:]
		}
		row := make([]string, 0, fw)
		for x := 0; x < fw; x++ {
			p := x * 4
			if p+3 > len(rest) {
				t.Fatalf("row %d truncated at cell %d: %q", y, x, ln)
			}
			row = append(row, rest[p:p+3])
		}
		grid = append(grid, row)
	}
	if len(grid) != fh {
		t.Fatalf("rendered rows = %d, want %d", len(grid), fh)
	}
	return grid
}

func TestRunCLIFrameASCIIMatchesFrameBlocked(t *testing.T) {
	framePath := filepath.Join("..", "scenario", "testdata", "frame-adiado-127-122-19x33.json")
	dir := t.TempDir()
	scen := filepath.Join(dir, "scen.json")
	if err := os.WriteFile(scen, []byte(`{"sideA":[[13,10]],"sideB":[[1,100]],"max_rounds":20}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"run", "--scenario", scen, "--frame", framePath, "--ascii"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d stderr=%s", code, stderr.String())
	}
	grid := parseAsciiGrid(t, stdout.String(), 19, 33)

	// expected non-side-column blocked set straight from the frame snapshot
	raw, err := os.ReadFile(framePath)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Frame struct {
			X0, Y0, Width, Height int
		}
		Cells [][]struct {
			X, Y    int
			Blocked bool `json:"blocked"`
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	want := map[[2]int]bool{}
	for _, row := range doc.Cells {
		for _, c := range row {
			if !c.Blocked {
				continue
			}
			x, y := c.X-doc.Frame.X0, c.Y-doc.Frame.Y0
			if x == 0 || x == doc.Frame.Width-1 {
				continue
			}
			want[[2]int{x, y}] = true
		}
	}
	mismatch := 0
	got := 0
	for y := 0; y < 33; y++ {
		for x := 0; x < 19; x++ {
			tok := grid[y][x]
			if x == 0 || x == 18 {
				if tok != "###" {
					t.Errorf("side column token at (%d,%d) = %q", x, y, tok)
				}
				continue
			}
			isObs := tok == " # "
			if isObs {
				got++
			}
			if isObs != want[[2]int{x, y}] {
				mismatch++
			}
		}
	}
	if mismatch != 0 {
		t.Fatalf("obstacle mismatches = %d (want %d obstacles, got %d)", mismatch, len(want), got)
	}
	if got != len(want) {
		t.Fatalf("rendered obstacles = %d, want %d", got, len(want))
	}
}

func TestRunCLIFrameConflictWithWidthFlag(t *testing.T) {
	framePath := filepath.Join("..", "scenario", "testdata", "frame-adiado-127-122-19x33.json")
	dir := t.TempDir()
	scen := filepath.Join(dir, "scen.json")
	if err := os.WriteFile(scen, []byte(`{"sideA":[[13,10]],"sideB":[[1,100]]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"run", "--scenario", scen, "--frame", framePath, "--width", "17"}, &stdout, &stderr); code == 0 {
		t.Fatalf("expected width conflict error, stdout=%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "conflicts") {
		t.Fatalf("stderr = %s", stderr.String())
	}
}

func TestH3MInfoRequiresArgAndRejectsMissing(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"h3m-info"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing arg exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "one <path>") {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if code := Run([]string{"h3m-info", "/nonexistent/x.h3m"}, &stdout, &stderr); code != 1 {
		t.Fatalf("missing file exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "h3m-info:") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestH3MInfoOnRealMap(t *testing.T) {
	const p = "/home/nick/workspace/h3m-raw/heroesportal/Little Labyrinth.h3m"
	if _, err := os.Stat(p); err != nil {
		t.Skipf("real map not present (%s): %v", p, err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"h3m-info", p, "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d stderr=%s", code, stderr.String())
	}
	var doc struct {
		Size      int `json:"size"`
		Levels    int `json:"levels"`
		Templates int `json:"templates"`
		Objects   int `json:"objects"`
		Heroes    int `json:"heroes"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout.String())
	}
	if doc.Size != 36 || doc.Levels != 2 || doc.Templates != 98 || doc.Objects != 566 || doc.Heroes != 2 {
		t.Fatalf("summary = %+v, want size36 levels2 templates98 objects566 heroes2", doc)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"h3m-info", p}, &stdout, &stderr); code != 0 {
		t.Fatalf("human exit %d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "size=36x36 levels=2") || !strings.Contains(stdout.String(), "templates=98 objects=566 heroes=2") {
		t.Fatalf("human output missing numbers:\n%s", stdout.String())
	}
}

func TestFrameCommandStatsOnRealMap(t *testing.T) {
	const p = "/home/nick/workspace/h3m-raw/heroesportal/Adiado.h3m"
	if _, err := os.Stat(p); err != nil {
		t.Skipf("real map not present (%s): %v", p, err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"frame", p, "--stats", "--size", "19x33", "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d stderr=%s", code, stderr.String())
	}
	var doc struct {
		Heroes int `json:"heroes"`
		Reach  struct {
			Median float64 `json:"median"`
			Min    float64 `json:"min"`
			Max    float64 `json:"max"`
		} `json:"center_reach"`
		Free struct {
			Median float64 `json:"median"`
		} `json:"center_free_fraction"`
		Closed    int `json:"closed_center_frames"`
		BestReach struct {
			Median float64 `json:"median"`
			Max    float64 `json:"max"`
		} `json:"best_reach"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json: %v", err)
	}
	if doc.Heroes != 37 {
		t.Errorf("heroes = %d, want 37", doc.Heroes)
	}
	// GH study §2.3 numbers: centre free fraction median 0.246, reach median
	// 48 (min 1, max 522), 35/37 closed; sliding best reach median 63 max 591.
	if doc.Free.Median < 0.245 || doc.Free.Median > 0.247 {
		t.Errorf("centre free-fraction median = %v, want ~0.246", doc.Free.Median)
	}
	if doc.Reach.Median != 48 || doc.Reach.Min != 1 || doc.Reach.Max != 522 {
		t.Errorf("centre reach = %+v, want median 48 min 1 max 522", doc.Reach)
	}
	if doc.Closed != 35 {
		t.Errorf("closed centre frames = %d, want 35", doc.Closed)
	}
	if doc.BestReach.Median != 63 || doc.BestReach.Max != 591 {
		t.Errorf("sliding best reach = %+v, want median 63 max 591", doc.BestReach)
	}
	// Human output carries the same summary line.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"frame", p, "--stats", "--size", "19x33"}, &stdout, &stderr); code != 0 {
		t.Fatalf("human exit %d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "free_frac: median=0.246") || !strings.Contains(stdout.String(), "reach:     median=48 min=1 max=522") {
		t.Fatalf("human output missing §2.3 numbers:\n%s", stdout.String())
	}
}

func TestFrameCommandHeroAndDeploy(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"frame"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing arg exit = %d, want 2", code)
	}
	if code := Run([]string{"frame", "-h"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "h3sim frame") {
		t.Fatalf("help exit = %d out=%q", code, stdout.String())
	}
	const p = "/home/nick/workspace/h3m-raw/heroesportal/Little Labyrinth.h3m"
	if _, err := os.Stat(p); err != nil {
		t.Skipf("real map not present (%s): %v", p, err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"frame", p, "--hero", "28,30,1", "--size", "19x33", "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("hero exit %d stderr=%s", code, stderr.String())
	}
	var doc struct {
		X0     int      `json:"x0"`
		Y0     int      `json:"y0"`
		Free   int      `json:"free"`
		Reach  int      `json:"reach"`
		Rows   []string `json:"blocked_rows"`
		Closed bool     `json:"closed"`
		Width  int      `json:"width"`
		Height int      `json:"height"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout.String())
	}
	// Little Labyrinth hero 2 at (28,30,z1): centre frame 19x33 — the GH
	// study stat_little_19x33.txt records free=470 (75.0%) reach=462 for this
	// hero; see devdoc/GH-R4-framing-tactics.md §3.
	if doc.Width != 19 || doc.Height != 33 || len(doc.Rows) != 33 || len(doc.Rows[0]) != 19 {
		t.Fatalf("frame shape = %dx%d rows=%d row0=%d", doc.Width, doc.Height, len(doc.Rows), len(doc.Rows[0]))
	}
	if doc.Free != 470 || doc.Reach != 462 || !doc.Closed {
		t.Fatalf("hero(28,30,1) frame = free %d reach %d closed %v, want free 470 reach 462 closed true (GH study stat_little_19x33.txt)", doc.Free, doc.Reach, doc.Closed)
	}
	if doc.X0 != 17 || doc.Y0 != 3 {
		t.Fatalf("frame origin = (%d,%d), want (17,3)", doc.X0, doc.Y0)
	}
	// --deploy prints the attacker's 7 slots inside the tactics range. Hero 2
	// has Advanced Tactics (level 2 → bonus 4 → dist = 5, range 1..5).
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"frame", p, "--hero", "28,30,1", "--size", "19x33", "--deploy"}, &stdout, &stderr); code != 0 {
		t.Fatalf("deploy exit %d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "tactics=2") {
		t.Fatalf("deploy output missing tactics=2:\n%s", stdout.String())
	}
	if code := Run([]string{"frame", p, "--hero", "bad", "--size", "19x33"}, &stdout, &stderr); code != 2 {
		t.Fatalf("bad hero exit = %d, want 2", code)
	}
}

// TestRunCLIDenseFrameErrors: on the Adiado 19x33 frame with only 5 free hexes
// a 7-stack side must make h3sim exit non-zero with the PlaceStacks error
// (side/needed/free), not silently render a battle with Invalid positions.
func TestRunCLIDenseFrameErrors(t *testing.T) {
	framePath := filepath.Join("..", "scenario", "testdata", "frame-adiado-127-122-19x33.json")
	raw, err := os.ReadFile(framePath)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	fr := doc["frame"].(map[string]any)
	x0, y0 := int(fr["x0"].(float64)), int(fr["y0"].(float64))
	keep := map[[2]int]bool{{1, 1}: true, {2, 1}: true, {3, 1}: true, {1, 2}: true, {2, 2}: true}
	cells, _ := doc["cells"].([]any)
	for _, row := range cells {
		for _, c := range row.([]any) {
			cm := c.(map[string]any)
			x, y := int(cm["x"].(float64))-x0, int(cm["y"].(float64))-y0
			blocked := true
			if x > 0 && x < 18 {
				blocked = !keep[[2]int{x, y}]
			}
			cm["blocked"] = blocked
		}
	}
	dir := t.TempDir()
	densePath := filepath.Join(dir, "dense.json")
	patched, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(densePath, patched, 0o644); err != nil {
		t.Fatal(err)
	}
	scen := filepath.Join(dir, "scen.json")
	if err := os.WriteFile(scen, []byte(`{"sideA":[[1,100],[2,100],[3,100],[4,100],[5,100],[6,100],[7,100]],"sideB":[[1,100]],"max_rounds":5}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"run", "--scenario", scen, "--frame", densePath, "--ascii"}, &stdout, &stderr); code == 0 {
		t.Fatalf("dense frame must fail, stdout=%s", stdout.String())
	}
	msg := stderr.String()
	for _, want := range []string{"not enough free hexes", "attacker", "needs 7", "5 free"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("stderr %q missing %q", msg, want)
		}
	}
	if stdout.Len() != 0 {
		t.Fatalf("no battle output expected, got %d bytes", stdout.Len())
	}
}
