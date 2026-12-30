package ghdemo

import (
	"fmt"

	"github.com/nickhuang99/gohe/internal/battlesim/battle"
	"github.com/nickhuang99/gohe/internal/battlesim/ghvisual"
	"github.com/nickhuang99/gohe/internal/battlesim/h3m"
	"github.com/nickhuang99/gohe/internal/battlesim/log"
	"github.com/nickhuang99/gohe/internal/battlesim/scenario"
)

// GH R7: the same battle Play runs, captured as PNG/GIF frames.
//
// Frames: one at battle start (phase "start") plus one after every round
// (phase "round N"). Every frame carries the 19x33 strategic frame's obstacle
// mask, the hero cell, the living stacks (side A as 'A' squares, side B as
// 'B' squares) and the corner result line winner=/rounds=/aliveA=/aliveB=
// filled from the final result (identical to Play's ResultLine()).
//
// Deterministic: the capture order is the battle's own (Stacks order = side
// then slot), so two runs produce identical frames and identical PNG bytes.
type Visual struct {
	Frames     []ghvisual.Frame
	ResultLine string
	Result     *Result
}

// VisualFrames runs the demo battle with an Observe hook and returns one
// Frame per snapshot: start, round 1, round 2, … up to the end of the battle.
func (d *Demo) VisualFrames() (*Visual, error) {
	data, err := d.ScenarioDocument()
	if err != nil {
		return nil, err
	}
	hx, hy := d.Frame.HeroLocal()
	var snaps []ghvisual.Frame
	observe := func(b *battle.Battle, phase string) {
		fr := ghvisual.Frame{
			W: FrameW, H: FrameH,
			Cells: d.Frame.Cells,
			HeroX: hx, HeroY: hy,
			Round: b.Round,
		}
		if phase == "start" {
			fr.Phase = "start"
		} else {
			fr.Phase = fmt.Sprintf("round %d", b.Round)
		}
		for _, s := range b.Stacks {
			if !s.Alive() {
				continue
			}
			side := "A"
			if s.Side != 0 {
				side = "B"
			}
			fr.Stacks = append(fr.Stacks, ghvisual.StackMark{
				Side: side, Slot: s.Slot, Qty: s.Count(),
				Pos: int(s.Position), DoubleWide: s.DoubleWide(),
			})
		}
		snaps = append(snaps, fr)
	}
	out, _, err := scenario.Run(data, log.NewWriter(nil), observe)
	if err != nil {
		return nil, err
	}
	res := &Result{
		Winner: out.Winner, Rounds: out.Rounds, AliveA: out.AliveA, AliveB: out.AliveB,
		FrameX0: d.Frame.X0, FrameY0: d.Frame.Y0,
		Free: d.Frame.Free(), Blocked: d.Frame.BlockedCount(), Reach: d.Frame.Reach(),
	}
	line := res.ResultLine()
	for i := range snaps {
		snaps[i].Winner = out.Winner
		snaps[i].Rounds = out.Rounds
		snaps[i].AliveA = out.AliveA
		snaps[i].AliveB = out.AliveB
	}
	return &Visual{Frames: snaps, ResultLine: line, Result: res}, nil
}

// PlayVisual is Play + the captured visual frames: the same map/hero
// resolution as Play, then the battle captured frame by frame.
func PlayVisual(mapPath string, heroSel *[3]int) (*Output, *Visual, error) {
	m, err := h3m.Open(mapPath)
	if err != nil {
		return nil, nil, err
	}
	d, err := Prepare(m, mapPath, heroSel)
	if err != nil {
		return nil, nil, err
	}
	vis, err := d.VisualFrames()
	if err != nil {
		return nil, nil, err
	}
	out := &Output{
		ASCII:      d.ASCII(),
		ResultLine: vis.ResultLine,
		Map:        fmt.Sprintf("%s (%dx%d, levels=%d, objects=%d, heroes=%d)", m.Name, m.Size, m.Size, m.Levels, len(m.Objects), len(m.Heroes)),
		Hero:       fmt.Sprintf("(%d,%d,z%d) type=%d owner=%d tactics=%d", d.Hero.X, d.Hero.Y, d.Hero.Z, d.Hero.Type, d.Hero.Owner, d.Hero.TacticsLevel()),
		Frame:      fmt.Sprintf("x0=%d y0=%d %dx%d free=%d blocked=%d reach=%d", vis.Result.FrameX0, vis.Result.FrameY0, FrameW, FrameH, vis.Result.Free, vis.Result.Blocked, vis.Result.Reach),
		SideA:      stackLine(d.SideA),
		SideB:      fmt.Sprintf("monster obj#%d (%d,%d,z%d) creature=%d qty=%d dist=%d def=%s", d.Monster.ObjectIndex, d.Monster.X, d.Monster.Y, d.Monster.Z, d.SideB.CreatureID, d.SideB.Quantity, d.Monster.Distance, d.Monster.Def),
	}
	return out, vis, nil
}
