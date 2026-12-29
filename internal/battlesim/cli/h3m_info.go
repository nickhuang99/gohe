package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/nickhuang99/gohe/internal/battlesim/h3m"
)

// h3mInfoCommand implements `h3sim h3m-info <path>`: parse a .h3m map and
// print a debug summary (counts, terrain histogram, heroes, class histogram).
func h3mInfoCommand(args []string, stdout, stderr io.Writer) int {
	// Flags may appear before OR after the path (flag.Parse stops at the
	// first positional argument), so pick them out by hand.
	jsonOut := false
	var positional []string
	for _, a := range args {
		switch a {
		case "-json", "--json":
			jsonOut = true
		case "-h", "--help":
			fmt.Fprintln(stdout, "usage: h3sim h3m-info <path> [--json]")
			return 0
		default:
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(stderr, "h3sim h3m-info: unknown flag %q\n", a)
				return 2
			}
			positional = append(positional, a)
		}
	}
	if len(positional) != 1 {
		fmt.Fprintln(stderr, "h3sim h3m-info: exactly one <path> argument is required")
		return 2
	}
	path := positional[0]
	if _, err := os.Stat(path); err != nil {
		fmt.Fprintf(stderr, "h3sim h3m-info: %v\n", err)
		return 1
	}
	m, err := h3m.Open(path)
	if err != nil {
		fmt.Fprintf(stderr, "h3sim h3m-info: %v\n", err)
		return 1
	}
	info := summarizeMap(m)
	if jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(info); err != nil {
			fmt.Fprintf(stderr, "h3sim h3m-info: %v\n", err)
			return 1
		}
		return 0
	}
	fmt.Fprintf(stdout, "%s\n", m.String())
	fmt.Fprintf(stdout, "  file: %s\n", path)
	fmt.Fprintf(stdout, "  tiles[z][y][x]: %d x %d x %d\n", len(m.Tiles), m.Size, m.Size)
	fmt.Fprintf(stdout, "  heroes: %d  prisons(62): %d  hero-placeholders(214-obj): %d\n",
		len(m.Heroes), info.Prisons, info.HeroPlaceholders)
	fmt.Fprintf(stdout, "  terrain level0:")
	for _, th := range info.Terrain0 {
		fmt.Fprintf(stdout, " %s=%d", terrainName(th.Type), th.Count)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "  object classes:")
	for _, ch := range info.Classes {
		fmt.Fprintf(stdout, " %d=%d", ch.Class, ch.Count)
	}
	fmt.Fprintln(stdout)
	if len(m.Heroes) > 0 {
		fmt.Fprintf(stdout, "  heroes:")
		for _, h := range m.Heroes {
			fmt.Fprintf(stdout, " [%d,%d,%d owner=%d type=%d skills=%d tactics=%d]",
				h.X, h.Y, h.Z, h.Owner, h.Type, len(h.SecondarySkills), h.TacticsLevel())
		}
		fmt.Fprintln(stdout)
	}
	return 0
}

type terrainCount struct {
	Type  uint8 `json:"type"`
	Count int   `json:"count"`
}

type classCount struct {
	Class uint32 `json:"class"`
	Count int    `json:"count"`
}

type mapSummary struct {
	Format           uint32         `json:"format"`
	Size             int            `json:"size"`
	Levels           int            `json:"levels"`
	Name             string         `json:"name"`
	Templates        int            `json:"templates"`
	Objects          int            `json:"objects"`
	Heroes           int            `json:"heroes"`
	Prisons          int            `json:"prisons"`
	HeroPlaceholders int            `json:"hero_placeholders"`
	TimedEvents      int            `json:"timed_events"`
	Terrain0         []terrainCount `json:"terrain_level0"`
	Classes          []classCount   `json:"object_classes"`
}

func summarizeMap(m *h3m.Map) mapSummary {
	s := mapSummary{
		Format:      m.Format,
		Size:        m.Size,
		Levels:      m.Levels,
		Name:        m.Name,
		Templates:   len(m.Templates),
		Objects:     len(m.Objects),
		Heroes:      len(m.Heroes),
		TimedEvents: len(m.TimedEvents),
	}
	tc := map[uint8]int{}
	for y := 0; y < m.Size; y++ {
		for x := 0; x < m.Size; x++ {
			tc[m.Tiles[0][y][x].TerrainType]++
		}
	}
	types := make([]int, 0, len(tc))
	for k := range tc {
		types = append(types, int(k))
	}
	sort.Ints(types)
	for _, k := range types {
		s.Terrain0 = append(s.Terrain0, terrainCount{Type: uint8(k), Count: tc[uint8(k)]})
	}
	cc := map[uint32]int{}
	for i := range m.Objects {
		cc[m.Objects[i].Class]++
		if m.Objects[i].Class == 62 {
			s.Prisons++
		}
	}
	classes := make([]int, 0, len(cc))
	for k := range cc {
		classes = append(classes, int(k))
	}
	sort.Ints(classes)
	for _, k := range classes {
		s.Classes = append(s.Classes, classCount{Class: uint32(k), Count: cc[uint32(k)]})
	}
	for i := range m.Objects {
		if m.Objects[i].Kind == h3m.PropHeroPlaceholder {
			s.HeroPlaceholders++
		}
	}
	return s
}

func terrainName(t uint8) string {
	names := []string{"dirt", "sand", "grass", "snow", "swamp", "rough", "subterranean", "lava", "water", "rock"}
	if int(t) < len(names) {
		return names[t]
	}
	return fmt.Sprintf("t%d", t)
}
