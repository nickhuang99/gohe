package ghdemo

import (
	"bytes"
	"testing"

	"github.com/nickhuang99/gohe/internal/battlesim/ghvisual"
)

// TestGHDemoVisualFrames pins the GH R7 frame capture on the committed map:
// at least two frames (start + one per round), the 19x33 grid with the hero
// cell at local (11,27), obstacles from the frame mask, both sides present in
// frame 0, and byte-identical PNG output on repeated runs.
func TestGHDemoVisualFrames(t *testing.T) {
	out, vis, err := PlayVisual(littleMap, nil)
	if err != nil {
		t.Fatalf("PlayVisual: %v", err)
	}
	if len(vis.Frames) < 2 {
		t.Fatalf("frames = %d, want >= 2 (start + rounds)", len(vis.Frames))
	}
	// The result line is the same as Play()'s (ASCII/result untouched).
	if out.ResultLine != "winner=A rounds=2 aliveA=409 aliveB=0" {
		t.Errorf("result line = %q", out.ResultLine)
	}
	if vis.ResultLine != out.ResultLine {
		t.Errorf("visual result line = %q, want %q", vis.ResultLine, out.ResultLine)
	}
	first := vis.Frames[0]
	if first.Phase != "start" || first.Round != 0 {
		t.Errorf("frame0 phase=%q round=%d, want start/0", first.Phase, first.Round)
	}
	if first.W != FrameW || first.H != FrameH {
		t.Errorf("frame0 size = %dx%d, want %dx%d", first.W, first.H, FrameW, FrameH)
	}
	if first.HeroX != 11 || first.HeroY != 27 {
		t.Errorf("hero local = (%d,%d), want (11,27)", first.HeroX, first.HeroY)
	}
	// obstacles: 157 blocked cells (the frame's blocked count), mask is 19x33
	blocked := 0
	for _, b := range first.Cells {
		if b {
			blocked++
		}
	}
	if blocked == 0 {
		t.Error("frame0 cells have no obstacles")
	}
	// frame 0 carries both sides (5 side A stacks + 1 side B monster)
	sideA, sideB := 0, 0
	for _, s := range first.Stacks {
		switch s.Side {
		case "A":
			sideA++
		case "B":
			sideB++
		}
	}
	if sideA != 5 || sideB != 1 {
		t.Errorf("frame0 stacks: sideA=%d sideB=%d, want 5 and 1", sideA, sideB)
	}
	// every frame prints the final result numbers in its corner label
	for i, fr := range vis.Frames {
		if fr.Winner != "A" || fr.Rounds != 2 || fr.AliveA != 409 || fr.AliveB != 0 {
			t.Errorf("frame %d corner numbers = %s/%d/%d/%d, want A/2/409/0",
				i, fr.Winner, fr.Rounds, fr.AliveA, fr.AliveB)
		}
	}
	// phase labels: start, round 1, round 2
	if last := vis.Frames[len(vis.Frames)-1]; last.Phase != "round 2" {
		t.Errorf("last frame phase = %q, want round 2", last.Phase)
	}
	// determinism: two captures produce identical PNG bytes for every frame
	_, vis2, err := PlayVisual(littleMap, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(vis2.Frames) != len(vis.Frames) {
		t.Fatalf("second capture frames = %d, want %d", len(vis2.Frames), len(vis.Frames))
	}
	for i := range vis.Frames {
		a, err := ghvisual.PNG(vis.Frames[i])
		if err != nil {
			t.Fatal(err)
		}
		b, err := ghvisual.PNG(vis2.Frames[i])
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("frame %d PNG differs between two captures", i)
		}
		if len(a) == 0 {
			t.Fatalf("frame %d PNG is empty", i)
		}
	}
}
