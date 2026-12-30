package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nickhuang99/gohe/internal/battlesim/ghdemo"
)

// TestGHDemoCLI pins the `h3sim gh-demo` CLI entry point: the output bytes
// equal ghdemo.Play().Render() for the same map, and the error paths return
// the documented exit codes.
func TestGHDemoCLI(t *testing.T) {
	little := filepath.Join("..", "ghdemo", "testdata", "little-labyrinth.h3m")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gh-demo", "--map", little}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr=%q", code, stderr.String())
	}
	out, err := ghdemo.Play(little, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stdout.String() != out.Render() {
		t.Fatalf("CLI output differs from Play().Render()")
	}
	// Positional map + hero coordinates form.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gh-demo", little, "28", "30", "1"}, &stdout, &stderr); code != 0 {
		t.Fatalf("positional hero exit %d, stderr=%q", code, stderr.String())
	}
	if stdout.String() != out.Render() {
		t.Fatalf("positional hero output differs from default hero output")
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gh-demo", "--map", filepath.Join(t.TempDir(), "nope.h3m")}, &stdout, &stderr); code != 1 {
		t.Errorf("missing map exit = %d, want 1", code)
	}
	if code := Run([]string{"gh-demo"}, &stdout, &stderr); code != 2 {
		t.Errorf("missing argument exit = %d, want 2", code)
	}
	if code := Run([]string{"gh-demo", "--map", little, "--hero", "bogus"}, &stdout, &stderr); code != 2 {
		t.Errorf("bad hero exit = %d, want 2", code)
	}
}

// TestGHDemoCLIVisual pins `h3sim gh-demo --png DIR --gif FILE`: the PNGs
// are written (frame0.png, frame1.png, …), the GIF is written, one
// "png <path> <bytes> sha256=<hex>" line per frame on stdout, and two runs
// produce byte-identical files.
func TestGHDemoCLIVisual(t *testing.T) {
	little := filepath.Join("..", "ghdemo", "testdata", "little-labyrinth.h3m")
	dir := t.TempDir()
	pngDir := filepath.Join(dir, "out")
	gifPath := filepath.Join(dir, "demo.gif")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gh-demo", "--map", little, "--png", pngDir, "--gif", gifPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "result: winner=A rounds=2 aliveA=409 aliveB=0") {
		t.Errorf("stdout missing result line:\n%s", stdout.String())
	}
	sha := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
		if !strings.HasPrefix(line, "png ") && !strings.HasPrefix(line, "gif ") {
			continue
		}
		f := strings.Fields(line)
		// png <path> <bytes> sha256=<hex>
		if len(f) != 4 || !strings.HasPrefix(f[3], "sha256=") {
			t.Fatalf("bad output line: %q", line)
		}
		sha[f[1]] = strings.TrimPrefix(f[3], "sha256=")
	}
	f0 := filepath.Join(pngDir, "frame0.png")
	f1 := filepath.Join(pngDir, "frame1.png")
	for _, p := range []string{f0, f1, gifPath} {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("missing output %s: %v", p, err)
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != sha[p] {
			t.Errorf("%s sha256 printed %s, file is %s", p, sha[p], got)
		}
	}
	// second run into another dir: identical bytes
	pngDir2 := filepath.Join(dir, "out2")
	gifPath2 := filepath.Join(dir, "demo2.gif")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gh-demo", "--map", little, "--png", pngDir2, "--gif", gifPath2}, &stdout, &stderr); code != 0 {
		t.Fatalf("second run exit %d, stderr=%q", code, stderr.String())
	}
	for _, pair := range [][2]string{{f0, filepath.Join(pngDir2, "frame0.png")}, {f1, filepath.Join(pngDir2, "frame1.png")}, {gifPath, gifPath2}} {
		a, err := os.ReadFile(pair[0])
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(pair[1])
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between two runs", filepath.Base(pair[0]))
		}
	}
}

// TestGHDemoCLIVisualErrors pins the --png/--gif missing-value error path.
func TestGHDemoCLIVisualErrors(t *testing.T) {
	little := filepath.Join("..", "ghdemo", "testdata", "little-labyrinth.h3m")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gh-demo", "--map", little, "--png"}, &stdout, &stderr); code != 2 {
		t.Errorf("--png without value exit = %d, want 2", code)
	}
	if code := Run([]string{"gh-demo", "--map", little, "--gif"}, &stdout, &stderr); code != 2 {
		t.Errorf("--gif without value exit = %d, want 2", code)
	}
}
