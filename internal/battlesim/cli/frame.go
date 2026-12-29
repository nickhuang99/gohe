package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/nickhuang99/gohe/internal/battlesim/h3m"
	"github.com/nickhuang99/gohe/internal/battlesim/hexgrid"
)

// frameCommand implements `h3sim frame <map.h3m> [flags]`: the GH R4 framing
// algorithm over every hero of a parsed .h3m map.
//
//	--hero x,y,z   cut one hero's frame (--size WxH, default 19x33) and print
//	               its blocked mask as row strings ('#'=blocked, '.'=free,
//	               'H'=hero), plus free/reach numbers
//	--stats        all HERO (class 34) objects: centre window + sliding best
//	               window free/reach numbers (the GH study §2.3 table)
//	--size WxH     frame size (default 19x33; W must be odd and >= 5)
//	--deploy       with --hero: print the 7-slot deployment for the attacker
//	               (tactics level of the hero, defender none) and the
//	               defender column range
//	--json         machine-readable output
func frameCommand(args []string, stdout, stderr io.Writer) int {
	jsonOut := false
	stats := false
	deploy := false
	heroArg := ""
	W, H := 19, 33
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Fprintln(stdout, "usage: h3sim frame <map.h3m> [--hero x,y,z] [--stats] [--deploy] [--size WxH] [--json]")
			return 0
		case a == "-json" || a == "--json":
			jsonOut = true
		case a == "--stats":
			stats = true
		case a == "--deploy":
			deploy = true
		case a == "--hero" || a == "--size":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "h3sim frame: %s needs a value\n", a)
				return 2
			}
			i++
			if a == "--hero" {
				heroArg = args[i]
			} else {
				if _, err := fmt.Sscanf(args[i], "%dx%d", &W, &H); err != nil {
					fmt.Fprintf(stderr, "h3sim frame: --size %q: want WxH (e.g. 19x33)\n", args[i])
					return 2
				}
			}
		case strings.HasPrefix(a, "--hero="):
			heroArg = strings.TrimPrefix(a, "--hero=")
		case strings.HasPrefix(a, "--size="):
			if _, err := fmt.Sscanf(strings.TrimPrefix(a, "--size="), "%dx%d", &W, &H); err != nil {
				fmt.Fprintf(stderr, "h3sim frame: bad --size %q: want WxH\n", a)
				return 2
			}
		default:
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(stderr, "h3sim frame: unknown flag %q\n", a)
				return 2
			}
			positional = append(positional, a)
		}
	}
	if len(positional) != 1 {
		fmt.Fprintln(stderr, "h3sim frame: exactly one <map.h3m> argument is required")
		return 2
	}
	path := positional[0]
	if _, err := os.Stat(path); err != nil {
		fmt.Fprintf(stderr, "h3sim frame: %v\n", err)
		return 1
	}
	m, err := h3m.Open(path)
	if err != nil {
		fmt.Fprintf(stderr, "h3sim frame: %v\n", err)
		return 1
	}
	if stats {
		return frameStatsOutput(m, W, H, jsonOut, stdout, stderr)
	}
	if heroArg != "" {
		return frameHeroOutput(m, heroArg, W, H, deploy, jsonOut, stdout, stderr)
	}
	fmt.Fprintln(stderr, "h3sim frame: give --hero x,y,z or --stats")
	return 2
}

type heroFrameOut struct {
	X           int      `json:"x"`
	Y           int      `json:"y"`
	Z           int      `json:"z"`
	X0          int      `json:"x0"`
	Y0          int      `json:"y0"`
	Width       int      `json:"width"`
	Height      int      `json:"height"`
	Free        int      `json:"free"`
	Blocked     int      `json:"blocked"`
	Reach       int      `json:"reach"`
	Closed      bool     `json:"closed"`
	Rows        []string `json:"blocked_rows"`
	DeployAtt   []int    `json:"deploy_attacker,omitempty"`
	DeployDefLo int      `json:"deploy_defender_lo,omitempty"`
	DeployDefHi int      `json:"deploy_defender_hi,omitempty"`
}

func frameHeroOutput(m *h3m.Map, heroArg string, W, H int, deploy bool, jsonOut bool, stdout, stderr io.Writer) int {
	var hx, hy, hz int
	n, err := fmt.Sscanf(heroArg, "%d,%d,%d", &hx, &hy, &hz)
	if err != nil || n != 3 {
		fmt.Fprintf(stderr, "h3sim frame: --hero %q: want x,y,z\n", heroArg)
		return 2
	}
	b := h3m.ComputeBlocked(m)
	fr, err := h3m.CenterFrame(m, b, hx, hy, hz, W, H)
	if err != nil {
		fmt.Fprintf(stderr, "h3sim frame: %v\n", err)
		return 1
	}
	var tacticsLevel int
	for i := range m.Heroes {
		h := &m.Heroes[i]
		if h.X == hx && h.Y == hy && h.Z == hz {
			tacticsLevel = h.TacticsLevel()
			break
		}
	}
	out := heroFrameOut{
		X: hx, Y: hy, Z: hz, X0: fr.X0, Y0: fr.Y0, Width: W, Height: H,
		Free: fr.Free(), Blocked: fr.BlockedCount(), Reach: fr.Reach(),
		Closed: fr.Reach() < fr.Free(), Rows: fr.Rows(),
	}
	if deploy {
		_, dist, _ := h3m.TacticSide(tacticsLevel, 0)
		slots := make([]h3m.Slot, 7)
		// Creature IDs from the hero's 7 army slots are looked up by the
		// caller; here use single-wide slots (the generic 7-slot check).
		pos, derr := h3m.Deploy(fr, hexgrid.SideAttacker, dist, slots)
		if derr != nil {
			fmt.Fprintf(stderr, "h3sim frame: deploy: %v\n", derr)
			return 1
		}
		for _, p := range pos {
			out.DeployAtt = append(out.DeployAtt, int(p))
		}
		lo, hi := h3m.TacticRange(hexgrid.SideDefender, W, dist)
		out.DeployDefLo, out.DeployDefHi = lo, hi
	}
	if jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintf(stderr, "h3sim frame: %v\n", err)
			return 1
		}
		return 0
	}
	fmt.Fprintf(stdout, "hero(%d,%d,z%d) frame@(%d,%d) %dx%d free=%d blocked=%d reach=%d closed=%v\n",
		hx, hy, hz, fr.X0, fr.Y0, W, H, out.Free, out.Blocked, out.Reach, out.Closed)
	for _, r := range out.Rows {
		fmt.Fprintln(stdout, r)
	}
	if deploy {
		fmt.Fprintf(stdout, "tactics=%d attacker deploy=%v defender columns=%d..%d\n",
			tacticsLevel, out.DeployAtt, out.DeployDefLo, out.DeployDefHi)
	}
	return 0
}

type heroStatOut struct {
	X                  int     `json:"x"`
	Y                  int     `json:"y"`
	Z                  int     `json:"z"`
	CenterX0           int     `json:"center_x0"`
	CenterY0           int     `json:"center_y0"`
	CenterFree         int     `json:"center_free"`
	CenterReach        int     `json:"center_reach"`
	CenterFreeFraction float64 `json:"center_free_fraction"`
	Closed             bool    `json:"closed"`
	BestX0             int     `json:"best_x0"`
	BestY0             int     `json:"best_y0"`
	BestFree           int     `json:"best_free"`
	BestReach          int     `json:"best_reach"`
}

type statsSummary struct {
	Map          string        `json:"map"`
	Size         int           `json:"size"`
	Heroes       int           `json:"heroes"`
	Frame        string        `json:"frame"`
	FreeFraction summaryNumber `json:"center_free_fraction"`
	Reach        summaryNumber `json:"center_reach"`
	Closed       int           `json:"closed_center_frames"`
	BestReach    summaryNumber `json:"best_reach"`
	BestFree     summaryNumber `json:"best_free"`
	HeroStats    []heroStatOut `json:"heroes_list"`
}

type summaryNumber struct {
	Median float64 `json:"median"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func frameStatsOutput(m *h3m.Map, W, H int, jsonOut bool, stdout, stderr io.Writer) int {
	stats, err := h3m.FrameStats(m, W, H)
	if err != nil {
		fmt.Fprintf(stderr, "h3sim frame: %v\n", err)
		return 1
	}
	if len(stats) == 0 {
		fmt.Fprintln(stderr, "h3sim frame: map has no HERO (class 34) objects")
		return 1
	}
	ff := make([]float64, 0, len(stats))
	cr := make([]float64, 0, len(stats))
	br := make([]float64, 0, len(stats))
	bf := make([]float64, 0, len(stats))
	closed := 0
	list := make([]heroStatOut, 0, len(stats))
	for _, s := range stats {
		ff = append(ff, s.CenterFreeFraction)
		cr = append(cr, float64(s.CenterReach))
		br = append(br, float64(s.BestReach))
		bf = append(bf, float64(s.BestFree))
		if s.Closed {
			closed++
		}
		list = append(list, heroStatOut{
			X: s.X, Y: s.Y, Z: s.Z,
			CenterX0: s.CenterX0, CenterY0: s.CenterY0,
			CenterFree: s.CenterFree, CenterReach: s.CenterReach,
			CenterFreeFraction: s.CenterFreeFraction, Closed: s.Closed,
			BestX0: s.BestX0, BestY0: s.BestY0, BestFree: s.BestFree, BestReach: s.BestReach,
		})
	}
	sum := statsSummary{
		Map: m.Name, Size: m.Size, Heroes: len(stats), Frame: fmt.Sprintf("%dx%d", W, H),
		FreeFraction: summaryNumber{Median: median(ff), Min: minFloat(ff), Max: maxFloat(ff)},
		Reach:        summaryNumber{Median: median(cr), Min: minFloat(cr), Max: maxFloat(cr)},
		Closed:       closed,
		BestReach:    summaryNumber{Median: median(br), Min: minFloat(br), Max: maxFloat(br)},
		BestFree:     summaryNumber{Median: median(bf), Min: minFloat(bf), Max: maxFloat(bf)},
		HeroStats:    list,
	}
	if jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(sum); err != nil {
			fmt.Fprintf(stderr, "h3sim frame: %v\n", err)
			return 1
		}
		return 0
	}
	fmt.Fprintf(stdout, "map=%q size=%d heroes=%d frame=%dx%d\n", m.Name, m.Size, len(stats), W, H)
	fmt.Fprintf(stdout, "free_frac: median=%.3f min=%.3f max=%.3f\n", sum.FreeFraction.Median, sum.FreeFraction.Min, sum.FreeFraction.Max)
	fmt.Fprintf(stdout, "reach:     median=%.0f min=%.0f max=%.0f\n", sum.Reach.Median, sum.Reach.Min, sum.Reach.Max)
	fmt.Fprintf(stdout, "closed frames (component < free): %d/%d\n", closed, len(stats))
	fmt.Fprintf(stdout, "sliding best reach: median=%.0f min=%.0f max=%.0f\n", sum.BestReach.Median, sum.BestReach.Min, sum.BestReach.Max)
	fmt.Fprintf(stdout, "sliding best free:  median=%.0f min=%.0f max=%.0f\n", sum.BestFree.Median, sum.BestFree.Min, sum.BestFree.Max)
	for i, s := range stats {
		if i >= 8 {
			break
		}
		fmt.Fprintf(stdout, " hero(%d,%d,z%d) frame@(%d,%d) total=%d blocked=%d free=%d free%%=%.1f%% reach=%d closed=%v best@(%d,%d) reach=%d\n",
			s.X, s.Y, s.Z, s.CenterX0, s.CenterY0, W*H, W*H-s.CenterFree, s.CenterFree,
			s.CenterFreeFraction*100, s.CenterReach, s.Closed, s.BestX0, s.BestY0, s.BestReach)
	}
	return 0
}

func minFloat(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	m := xs[0]
	for _, v := range xs[1:] {
		if v < m {
			m = v
		}
	}
	return m
}

func maxFloat(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	m := xs[0]
	for _, v := range xs[1:] {
		if v > m {
			m = v
		}
	}
	return m
}
