package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nickhuang99/gohe/internal/battlesim/ghdemo"
)

// ghDemoCommand implements `h3sim gh-demo [<map.h3m>] [x y z] [--map map.h3m] [--hero x,y,z]`:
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
	mapPath, heroArg := "", ""
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Fprintln(stdout, "usage: h3sim gh-demo [<map.h3m>] [x y z] [--map map.h3m] [--hero x,y,z]")
			return 0
		case a == "--map" || a == "--hero":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, "h3sim gh-demo: %s needs a value\n", a)
				return 2
			}
			i++
			if a == "--map" {
				mapPath = args[i]
			} else {
				heroArg = args[i]
			}
		case strings.HasPrefix(a, "--map="):
			mapPath = strings.TrimPrefix(a, "--map=")
		case strings.HasPrefix(a, "--hero="):
			heroArg = strings.TrimPrefix(a, "--hero=")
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
	out, err := ghdemo.Play(mapPath, sel)
	if err != nil {
		fmt.Fprintf(stderr, "h3sim gh-demo: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, out.Render())
	return 0
}
