package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nickhuang99/gohe/internal/battlesim/ghdemo"
	"github.com/nickhuang99/gohe/internal/battlesim/ghvisual"
)

// ghDemoCommand implements `h3sim gh-demo [<map.h3m>] [x y z] [--map map.h3m] [--hero x,y,z] [--png DIR] [--gif FILE]`:
// the GH R6 end-to-end demo — one real .h3m map, a 19x33 frame around one
// hero, sideA = the hero's carried stacks (creature ids from the h3m hero
// properties), sideB = the nearest MONSTER object on the hero's level, one
// battle, then the 19x33 ASCII framing mask ('#' = obstacle, 'H' = hero)
// and the result line winner=... rounds=... aliveA=... aliveB=....
//
// Flags may appear before OR after the map path (flag.Parse stops at the
// first positional argument), so they are picked out by hand, like
// h3mInfoCommand does.
func ghDemoCommand(args []string, stdout, stderr io.Writer) int {
	mapPath, heroArg, pngDir, gifPath := "", "", "", ""
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Fprintln(stdout, "usage: h3sim gh-demo [<map.h3m>] [x y z] [--map map.h3m] [--hero x,y,z] [--png DIR] [--gif FILE]")
			return 0
		case a == "--map" || a == "--hero" || a == "--png" || a == "--gif":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "h3sim gh-demo: %s needs a value\n", a)
				return 2
			}
			i++
			switch a {
			case "--map":
				mapPath = args[i]
			case "--hero":
				heroArg = args[i]
			case "--png":
				pngDir = args[i]
			case "--gif":
				gifPath = args[i]
			}
		case strings.HasPrefix(a, "--map="):
			mapPath = strings.TrimPrefix(a, "--map=")
		case strings.HasPrefix(a, "--hero="):
			heroArg = strings.TrimPrefix(a, "--hero=")
		case strings.HasPrefix(a, "--png="):
			pngDir = strings.TrimPrefix(a, "--png=")
		case strings.HasPrefix(a, "--gif="):
			gifPath = strings.TrimPrefix(a, "--gif=")
		default:
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(stderr, "h3sim gh-demo: unknown flag %q\n", a)
				return 2
			}
			pos = append(pos, a)
		}
	}
	if len(pos) > 0 && mapPath == "" {
		mapPath = pos[0]
		pos = pos[1:]
	}
	if len(pos) == 3 {
		heroArg = strings.Join(pos, ",")
		pos = nil
	}
	if len(pos) != 0 {
		fmt.Fprintf(stderr, "h3sim gh-demo: unexpected arguments %v\n", pos)
		return 2
	}
	if mapPath == "" {
		fmt.Fprintln(stderr, "h3sim gh-demo: a <map.h3m> argument (or --map) is required")
		return 2
	}
	if _, err := os.Stat(mapPath); err != nil {
		fmt.Fprintf(stderr, "h3sim gh-demo: %v\n", err)
		return 1
	}
	var sel *[3]int
	if heroArg != "" {
		var x, y, z int
		if n, err := fmt.Sscanf(heroArg, "%d,%d,%d", &x, &y, &z); err != nil || n != 3 {
			fmt.Fprintf(stderr, "h3sim gh-demo: --hero %q: want x,y,z\n", heroArg)
			return 2
		}
		sel = &[3]int{x, y, z}
	}
	if pngDir == "" && gifPath == "" {
		out, err := ghdemo.Play(mapPath, sel)
		if err != nil {
			fmt.Fprintf(stderr, "h3sim gh-demo: %v\n", err)
			return 1
		}
		fmt.Fprint(stdout, out.Render())
		return 0
	}
	out, vis, err := ghdemo.PlayVisual(mapPath, sel)
	if err != nil {
		fmt.Fprintf(stderr, "h3sim gh-demo: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, out.Render())
	if err := WriteVisual(vis, pngDir, gifPath, stdout); err != nil {
		fmt.Fprintf(stderr, "h3sim gh-demo: %v\n", err)
		return 1
	}
	return 0
}

// WriteVisual writes the frame PNGs into dir (frame0.png, frame1.png, …,
// one per snapshot: start + every round) and/or one animated GIF to gifPath,
// printing "png <path> <bytes> sha256=<hex>" / "gif <path> <bytes> sha256=<hex>"
// lines to stdout.
func WriteVisual(vis *ghdemo.Visual, pngDir, gifPath string, stdout io.Writer) error {
	if len(vis.Frames) == 0 {
		return fmt.Errorf("no frames captured")
	}
	if pngDir != "" {
		if err := os.MkdirAll(pngDir, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", pngDir, err)
		}
		for i, fr := range vis.Frames {
			data, err := ghvisual.PNG(fr)
			if err != nil {
				return fmt.Errorf("frame %d: %w", i, err)
			}
			path := filepath.Join(pngDir, fmt.Sprintf("frame%d.png", i))
			if err := os.WriteFile(path, data, 0o644); err != nil {
				return fmt.Errorf("write %s: %w", path, err)
			}
			fmt.Fprintf(stdout, "png %s %d sha256=%s\n", path, len(data), sha256Hex(data))
		}
	}
	if gifPath != "" {
		data, err := ghvisual.GIF(vis.Frames, 80)
		if err != nil {
			return fmt.Errorf("gif: %w", err)
		}
		if dir := filepath.Dir(gifPath); dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("mkdir %s: %w", dir, err)
			}
		}
		if err := os.WriteFile(gifPath, data, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", gifPath, err)
		}
		fmt.Fprintf(stdout, "gif %s %d sha256=%s\n", gifPath, len(data), sha256Hex(data))
	}
	return nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
