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
