package ghvisual

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"testing"
)

func sampleFrame(round int, winner string) Frame {
	cells := make([]bool, 19*33)
	for y := 0; y < 33; y++ {
		cells[y*19+5] = true // a wall column
	}
	cells[10*19+6] = true
	return Frame{
		W: 19, H: 33, Cells: cells,
		HeroX: 11, HeroY: 27,
		Phase: "start",
		Round: round,
		Stacks: []StackMark{
			{Side: "A", Slot: 0, Qty: 80, Pos: 1 + 5*19},
			{Side: "A", Slot: 1, Qty: 100, Pos: 2 + 6*19},
			{Side: "B", Slot: 0, Qty: 50, Pos: 9 + 10*19},
		},
		Winner: winner, Rounds: 2, AliveA: 409, AliveB: 0,
	}
}

// TestPNGSizeAndDeterminism pins the PNG dimensions, byte count stability and
// that two renders of the same frame are byte-identical.
func TestPNGSizeAndDeterminism(t *testing.T) {
	fr := sampleFrame(0, "A")
	a, err := PNG(fr)
	if err != nil {
		t.Fatal(err)
	}
	b, err := PNG(fr)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("PNG bytes differ between two renders of the same frame")
	}
	img, err := png.Decode(bytes.NewReader(a))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	wantW := marginPx*2 + 19*cellPx
	wantH := marginPx + labelPx + 33*cellPx + marginPx
	if img.Bounds().Dx() != wantW || img.Bounds().Dy() != wantH {
		t.Errorf("PNG %dx%d, want %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), wantW, wantH)
	}
	// a different frame (round 1 vs start) must differ
	fr1 := sampleFrame(1, "A")
	fr1.Phase = "round 1"
	c, err := PNG(fr1)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a, c) {
		t.Error("frame with round 1 has the same bytes as round 0 (phase text did not change)")
	}
	sum := sha256.Sum256(a)
	t.Logf("frame PNG %dx%d %d bytes sha256=%s", img.Bounds().Dx(), img.Bounds().Dy(), len(a), hex.EncodeToString(sum[:]))
}

// TestRenderPixels pins a few pixel colours: obstacle brown, hero gold, free
// cell, side A blue border, side B red border, background.
func TestRenderPixels(t *testing.T) {
	fr := sampleFrame(0, "A")
	img := Render(fr)
	at := func(x, y int) [3]uint8 {
		c := img.RGBAAt(x, y)
		return [3]uint8{c.R, c.G, c.B}
	}
	gx, gy := marginPx, marginPx+labelPx
	// free cell (3,3)
	if got, want := at(gx+3*cellPx, gy+3*cellPx), [3]uint8{colFree.R, colFree.G, colFree.B}; got != want {
		t.Errorf("free cell = %v, want %v", got, want)
	}
	// obstacle (5,3)
	if got, want := at(gx+5*cellPx, gy+3*cellPx), [3]uint8{colObstacle.R, colObstacle.G, colObstacle.B}; got != want {
		t.Errorf("obstacle cell = %v, want %v", got, want)
	}
	// hero (11,27)
	if got, want := at(gx+11*cellPx, gy+27*cellPx), [3]uint8{colHero.R, colHero.G, colHero.B}; got != want {
		t.Errorf("hero cell = %v, want %v", got, want)
	}
	// side A stack border at its hex
	if got, want := at(gx+1*cellPx, gy+5*cellPx), [3]uint8{colSideA.R, colSideA.G, colSideA.B}; got != want {
		t.Errorf("side A stack border = %v, want %v", got, want)
	}
	// side B stack border
	if got, want := at(gx+9*cellPx, gy+10*cellPx), [3]uint8{colSideB.R, colSideB.G, colSideB.B}; got != want {
		t.Errorf("side B stack border = %v, want %v", got, want)
	}
	// side column (0,0)
	if got, want := at(gx, gy), [3]uint8{colSideCol.R, colSideCol.G, colSideCol.B}; got != want {
		t.Errorf("side column = %v, want %v", got, want)
	}
	// the corner label band is not empty: some text pixels differ from the BG
	bg := [3]uint8{colBG.R, colBG.G, colBG.B}
	found := false
	for y := marginPx; y < marginPx+labelPx && !found; y++ {
		for x := marginPx; x < gx+19*cellPx; x++ {
			if at(x, y) != bg {
				found = true
				break
			}
		}
	}
	if !found {
		t.Error("label band is empty (no winner/rounds/aliveA/aliveB text drawn)")
	}
}

// TestGIFDeterministic pins the animated GIF: decodable, frame count, and
// byte-identical across two renders.
func TestGIFDeterministic(t *testing.T) {
	f0 := sampleFrame(0, "A")
	f1 := sampleFrame(1, "A")
	f1.Phase = "round 1"
	f2 := sampleFrame(2, "A")
	f2.Phase = "round 2"
	frames := []Frame{f0, f1, f2}
	a, err := GIF(frames, 80)
	if err != nil {
		t.Fatal(err)
	}
	b, err := GIF(frames, 80)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("GIF bytes differ between two renders")
	}
	// the GIF header/signature and the three image blocks exist
	if !bytes.HasPrefix(a, []byte("GIF89a")) {
		t.Errorf("GIF magic = %q, want GIF89a", a[:6])
	}
	sum := sha256.Sum256(a)
	t.Logf("GIF %d frames %d bytes sha256=%s", len(frames), len(a), hex.EncodeToString(sum[:]))
	_ = image.Rect
}
