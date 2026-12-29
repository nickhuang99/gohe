package cli

import (
	"bytes"
	"path/filepath"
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
