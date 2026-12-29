// Package cli is the h3sim command line: `h3sim run --scenario X.json
// [--ascii] [--log events.jsonl] [--out result.json]`.
package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nickhuang99/gohe/internal/battlesim/battle"
	"github.com/nickhuang99/gohe/internal/battlesim/console"
	"github.com/nickhuang99/gohe/internal/battlesim/log"
	"github.com/nickhuang99/gohe/internal/battlesim/scenario"
)

const usageText = `h3sim — zero-dependency Heroes III Quick-Battle simulator (headless)

Usage:
  h3sim run --scenario X.json [--ascii] [--log events.jsonl] [--out result.json]
            [--width N] [--height N] [--cell-width N] [--frame file.json]
  h3sim h3m-info <path> [--json]
  h3sim frame <map.h3m> [--hero x,y,z] [--stats] [--deploy] [--size WxH] [--json]
  h3sim gh-demo --map <map.h3m> [--hero x,y,z]
  h3sim version
`

// Run is the CLI entry point; it returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usageText)
		return 0
	case "version":
		fmt.Fprintln(stdout, "h3sim 0.1.0 (zero-dependency Go port of tools/vcmi_quickbattle)")
		return 0
	case "run":
		return runCommand(args[1:], stdout, stderr)
	case "h3m-info":
		return h3mInfoCommand(args[1:], stdout, stderr)
	case "frame":
		return frameCommand(args[1:], stdout, stderr)
	case "gh-demo":
		return ghDemoCommand(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "h3sim: unknown command %q\n%s", args[0], usageText)
		return 2
	}
}

func runCommand(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	scenarioPath := fs.String("scenario", "", "scenario JSON file ('-' reads stdin)")
	ascii := fs.Bool("ascii", false, "print the console battlefield diagram (start + each round)")
	widthFlag := fs.Int("width", 0, "battlefield width (default 17; must be odd, >= 5; overrides scenario JSON)")
	heightFlag := fs.Int("height", 0, "battlefield height (default 11; >= 3; overrides scenario JSON)")
	cellWidthFlag := fs.Int("cell-width", 0, "console cell pitch in characters (default 4; allowed 4..16, otherwise an error)")
	logPath := fs.String("log", "", "write the JSONL event stream to this file ('-' writes stdout)")
	traceFlag := fs.Bool("trace", false, "emit battle_start + per-round snapshot events (alive stacks qty/HP/pos, per-side totals) in the JSONL log")
	outPath := fs.String("out", "", "write the result JSON to this file instead of stdout")
	framePath := fs.String("frame", "", "strategic-map frame JSON ({"+"\"frame\":{width,height,x0,y0},\"cells\":...}"+" or {width,height,x0,y0,blocked}); its width/height size the battlefield and blocked cells become obstacles")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *scenarioPath == "" {
		fmt.Fprintln(stderr, "h3sim run: --scenario is required")
		return 2
	}
	var data []byte
	var err error
	if *scenarioPath == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(*scenarioPath)
	}
	if err != nil {
		fmt.Fprintf(stderr, "h3sim run: reading scenario: %v\n", err)
		return 1
	}

	var lw *log.Writer
	var logFile *os.File
	switch *logPath {
	case "":
		lw = log.NewWriter(nil)
	case "-":
		lw = log.NewWriter(stdout)
	default:
		logFile, err = os.Create(*logPath)
		if err != nil {
			fmt.Fprintf(stderr, "h3sim run: creating log: %v\n", err)
			return 1
		}
		defer func() { _ = logFile.Close() }() //stylegate:ignore opening the log file for writing already failed loudly above; a close error on this newly-created regular file cannot be reported from a deferred call that has no error channel
		lw = log.NewWriter(logFile)
	}
	if logFile != nil {
		lw.Keep()
	}

	var observe func(b *battle.Battle, phase string)

	var frameRaw []byte
	if *framePath != "" {
		frameRaw, err = os.ReadFile(*framePath)
		if err != nil {
			fmt.Fprintf(stderr, "h3sim run: reading frame: %v\n", err)
			return 1
		}
	}
	if *widthFlag != 0 || *heightFlag != 0 || *cellWidthFlag != 0 || *traceFlag || frameRaw != nil {
		data, err = applyOverrides(data, *widthFlag, *heightFlag, *cellWidthFlag, *traceFlag, frameRaw)
		if err != nil {
			fmt.Fprintf(stderr, "h3sim run: %v\n", err)
			return 2
		}
	}
	if *ascii {
		observe = func(b *battle.Battle, phase string) {
			if phase == "round" {
				fmt.Fprintf(stdout, "\n== after round %d ==\n", b.Round)
			} else {
				fmt.Fprintln(stdout, "== battle start ==")
			}
			fmt.Fprint(stdout, console.RenderStyle(b, nil, console.Style{CellWidth: b.CellWidth}))
		}
	}
	out, b, err := scenario.Run(data, lw, observe)
	if err != nil {
		fmt.Fprintf(stderr, "h3sim run: %v\n", err)
		return 1
	}
	if *ascii && b != nil && out != nil {
		fmt.Fprintf(stdout, "\n== result: winner=%s rounds=%d aliveA=%d aliveB=%d ==\n", out.Winner, out.Rounds, out.AliveA, out.AliveB)
	}
	text, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		fmt.Fprintf(stderr, "h3sim run: encoding result: %v\n", err)
		return 1
	}
	text = append(text, '\n')
	if *outPath != "" {
		if err := os.WriteFile(*outPath, text, 0o644); err != nil {
			fmt.Fprintf(stderr, "h3sim run: writing result: %v\n", err)
			return 1
		}
	} else if !strings.EqualFold(*logPath, "-") {
		if _, err := stdout.Write(text); err != nil {
			fmt.Fprintf(stderr, "h3sim run: writing result: %v\n", err)
			return 1
		}
	}
	return 0
}

// applyOverrides merges CLI geometry/cell flags into the scenario JSON document
// (a JSON object) before scenario.Run parses it — the ONE validation path
// (hexgrid.NewField) stays in scenario.Options, so an illegal size is refused
// with its cause instead of silently falling back to 17x11.
func applyOverrides(data []byte, width, height, cellWidth int, trace bool, frameRaw []byte) ([]byte, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("scenario JSON: %w", err)
	}
	set := func(key string, v int) error {
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("encoding %s: %w", key, err)
		}
		doc[key] = raw
		return nil
	}
	if width != 0 {
		if err := set("width", width); err != nil {
			return nil, err
		}
	}
	if height != 0 {
		if err := set("height", height); err != nil {
			return nil, err
		}
	}
	if cellWidth != 0 {
		if err := set("cell_width", cellWidth); err != nil {
			return nil, err
		}
	}
	if trace {
		doc["trace"] = json.RawMessage("true")
	}
	if frameRaw != nil {
		fr, err := scenario.ParseFrame(frameRaw)
		if err != nil {
			return nil, err
		}
		canon, err := fr.Canonical()
		if err != nil {
			return nil, err
		}
		doc["frame"] = json.RawMessage(canon)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("encoding scenario JSON: %w", err)
	}
	return out, nil
}
