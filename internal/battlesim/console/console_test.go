package console

import (
	"strings"
	"testing"

	"github.com/nickhuang99/gohe/internal/battlesim/battle"
	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

func TestRenderArchangelVsHalberdierSnapshot(t *testing.T) {
	b, err := battle.New(battle.Options{
		SideA: []battle.SideSlot{{Creature: "13", Qty: 10}},
		SideB: []battle.SideSlot{{Creature: "1", Qty: 100}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := Render(b, nil)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) < 11+1+1 {
		t.Fatalf("render has only %d lines", len(lines))
	}
	// 17 columns ruler + 11 grid rows; each grid row carries 17 3-char tokens.
	gridRows := 0
	for _, ln := range lines {
		if strings.HasPrefix(ln, "y=") {
			gridRows++
			// token count = (len - prefix)/4 + 1
			body := strings.TrimPrefix(ln, "y= 0 ")
			if strings.HasPrefix(ln, "y= 1 ") || strings.HasPrefix(ln, "y= 3 ") {
				body = strings.TrimPrefix(ln, "y= 1  ") // odd rows indented by one space
			}
			_ = body
		}
	}
	if gridRows != hexgrid.Height {
		t.Fatalf("grid rows = %d want %d", gridRows, hexgrid.Height)
	}
	// header + 11 rows + active line + move line + 2 stack lines = 16
	if len(lines) != 1+hexgrid.Height+2+2 {
		t.Fatalf("line count = %d\n%s", len(lines), got)
	}
	// active stack marker, reachable '+' and melee-position 'x' must be present
	if !strings.Contains(got, "A0*") {
		t.Fatalf("active stack token missing:\n%s", got)
	}
	if !strings.Contains(got, " + ") {
		t.Fatalf("move range token missing:\n%s", got)
	}
	if !strings.Contains(got, " x ") {
		t.Fatalf("attack range token missing:\n%s", got)
	}
	if !strings.Contains(got, "B0 ") {
		t.Fatalf("defender stack token missing:\n%s", got)
	}
	if !strings.Contains(got, "active: side A slot 0 Archangel x10 at hex 86 (speed 18)") {
		t.Fatalf("active line wrong:\n%s", got)
	}
	if !strings.Contains(got, "attackable targets: 1") {
		t.Fatalf("target count wrong:\n%s", got)
	}

	// exact golden snapshot (the 17x11 odd-r diagram at battle start)
	want := strings.Join([]string{
		"     x0  x1  x2  x3  x4  x5  x6  x7  x8  x9  x10 x11 x12 x13 x14 x15 x16",
		"y= 0 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###",
		"y= 1  ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###",
		"y= 2 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###",
		"y= 3  ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###",
		"y= 4 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   x   x  ###",
		"y= 5  ### A0*  +   +   +   +   +   +   +   +   +   +   +   +   x  B0  ###",
		"y= 6 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   x   x  ###",
		"y= 7  ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###",
		"y= 8 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###",
		"y= 9  ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###",
		"y=10 ###  .   +   +   +   +   +   +   +   +   +   +   +   +   +   +  ###",
		"active: side A slot 0 Archangel x10 at hex 86 (speed 18)",
		"move range: 154 hex(es) | melee positions: 5 | attackable targets: 1 [Halberdier(slot 0, qty 100, hex 100)]",
		"  A0 Archangel      qty=10   hp=2500/250 hex=86  <- active",
		"  B0 Halberdier     qty=100  hp=1000/10 hex=100",
	}, "\n")
	got = strings.TrimRight(got, "\n")
	if got != want {
		t.Fatalf("snapshot mismatch:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestRenderAfterBattleEnd(t *testing.T) {
	b, err := battle.New(battle.Options{
		SideA: []battle.SideSlot{{Creature: "13", Qty: 10}},
		SideB: []battle.SideSlot{{Creature: "1", Qty: 100}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.Run()
	got := Render(b, nil)
	if strings.Contains(got, "Halberdier") || strings.Contains(got, "B0") {
		t.Fatalf("dead stack must not be listed:\n%s", got)
	}
	if !strings.Contains(got, "A0*") || !strings.Contains(got, "attackable targets: 0") {
		t.Fatalf("surviving stack must remain rendered:\n%s", got)
	}
}

func TestRender9x7Field(t *testing.T) {
	field, err := hexgrid.NewField(hexgrid.Geometry{Width: 9, Height: 7})
	if err != nil {
		t.Fatal(err)
	}
	b, err := battle.New(battle.Options{
		SideA: []battle.SideSlot{{Creature: "13", Qty: 10}},
		SideB: []battle.SideSlot{{Creature: "1", Qty: 100}},
		Field: field,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := Render(b, nil)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	gridRows := 0
	for _, ln := range lines {
		if strings.HasPrefix(ln, "y=") {
			gridRows++
		}
	}
	if gridRows != 7 {
		t.Fatalf("grid rows = %d want 7\n%s", gridRows, got)
	}
	if len(lines) != 1+7+2+2 {
		t.Fatalf("line count = %d\n%s", len(lines), got)
	}
	if !strings.Contains(got, "     x0  x1  x2  x3  x4  x5  x6  x7  x8 \n") {
		t.Fatalf("9-column ruler missing:\n%s", got)
	}
	if !strings.Contains(got, "A0*") {
		t.Fatalf("active stack token missing:\n%s", got)
	}
	if !strings.Contains(got, "Archangel x10 at hex 28") || !strings.Contains(got, "Halberdier") {
		t.Fatalf("stacks missing:\n%s", got)
	}
}

func TestRenderAttackableTargetsDeterministic(t *testing.T) {
	// Regression: the attackable-targets legend iterated a map[*battle.Stack]bool,
	// so its list order was randomised run to run. With several targets in range,
	// the rendered output must be byte-identical across runs and ordered by
	// side then slot.
	b, err := battle.New(battle.Options{
		SideA: []battle.SideSlot{{Creature: "13", Qty: 10}},
		SideB: []battle.SideSlot{
			{Creature: "1", Qty: 100},
			{Creature: "1", Qty: 100},
			{Creature: "1", Qty: 100},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	active := b.Stacks[0]
	first := Render(b, active)
	wantFrag := "[Halberdier(slot 0, qty 100, hex "
	if !strings.Contains(first, "attackable targets: 3") || !strings.Contains(first, wantFrag) {
		t.Fatalf("expected 3 attackable targets in legend:\n%s", first)
	}
	// slots 0,1,2 must appear in that order in the legend line.
	legend := ""
	for _, ln := range strings.Split(first, "\n") {
		if strings.Contains(ln, "attackable targets:") {
			legend = ln
			break
		}
	}
	i0 := strings.Index(legend, "slot 0")
	i1 := strings.Index(legend, "slot 1")
	i2 := strings.Index(legend, "slot 2")
	if i0 < 0 || i1 < 0 || i2 < 0 || !(i0 < i1 && i1 < i2) {
		t.Fatalf("attackable targets not ordered by slot: %q", legend)
	}
	for i := 0; i < 30; i++ {
		if got := Render(b, active); got != first {
			t.Fatalf("render #%d differs (nondeterministic target order):\n--- got ---\n%s\n--- want ---\n%s", i, got, first)
		}
	}
}

func TestRenderCellWidthWidensGutter(t *testing.T) {
	b, err := battle.New(battle.Options{
		SideA: []battle.SideSlot{{Creature: "13", Qty: 10}},
		SideB: []battle.SideSlot{{Creature: "1", Qty: 100}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	narrow := RenderStyle(b, nil, Style{CellWidth: 4})
	wide := RenderStyle(b, nil, Style{CellWidth: 6})
	if narrow != Render(b, nil) {
		t.Fatal("Style{4} must equal the default Render")
	}
	nl := strings.Split(narrow, "\n")
	wl := strings.Split(wide, "\n")
	if len(nl) != len(wl) {
		t.Fatalf("line counts differ: %d vs %d", len(nl), len(wl))
	}
	// the y= lines grow by 2 spaces per gap (17 hexes → 16 gaps)
	if len(wl[1]) != len(nl[1])+2*16 {
		t.Fatalf("wide row len=%d narrow=%d", len(wl[1]), len(nl[1]))
	}
	// clamped below the minimum token+gutter width
	if got := RenderStyle(b, nil, Style{CellWidth: 1}); got != narrow {
		t.Fatal("CellWidth below min must clamp to 4")
	}
}

func TestRenderObstacleToken(t *testing.T) {
	b, err := battle.New(battle.Options{
		SideA:     []battle.SideSlot{{Creature: "13", Qty: 10}},
		SideB:     []battle.SideSlot{{Creature: "1", Qty: 100}},
		Obstacles: []hexgrid.Hex{103},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := Render(b, b.Stacks[0])
	if !strings.Contains(got, " # ") {
		t.Fatalf("obstacle token missing:\n%s", got)
	}
	// the obstacle cell is on row y=6, column x=1 (linear 103 = 1 + 6*17)
	line := ""
	for _, ln := range strings.Split(got, "\n") {
		if strings.HasPrefix(ln, "y= 6 ") {
			line = ln
			break
		}
	}
	if line == "" {
		t.Fatalf("row y=6 missing:\n%s", got)
	}
	// prefix "y= 6 " (5 chars) then 17 tokens of width 3 + gutter 1: x=1 at 5+4
	if len(line) < 5+4+3 || line[5+4:5+4+3] != " # " {
		t.Fatalf("row y=6 obstacle cell = %q\n%s", line, got)
	}
}
