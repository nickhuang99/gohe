<!-- doc-class: historical -->
# GH R7 — pure-Go PNG/GIF visualization of `h3sim gh-demo` + VCMI makeBFS path semantics

Status: implemented, tested, reproducible. All commands below were run in this
clone (`/home/nick/workspace/01a2c6dd-2dc3-7817-bc2f-7d9046ef9fad`, branch
`master`, cut at `886a655`).

## 1. What changed

| Path | Change |
|---|---|
| `internal/battlesim/ghvisual/ghvisual.go` | new package: pure-Go (stdlib only: `image`, `image/color`, `image/draw`, `image/png`, `image/gif`) renderer for one 19x33 battle snapshot. Cell pitch 18 px, 5x7 bitmap font (no external font/asset), flat deterministic palette. PNG + animated GIF encoders. |
| `internal/battlesim/ghvisual/ghvisual_test.go` | pixel-pins (free/obstacle/hero/side-A/side-B/side-column/background), PNG size + determinism, GIF determinism. |
| `internal/battlesim/ghdemo/visual.go` | `Demo.VisualFrames()` / `PlayVisual()`: runs the same scenario with the battle's `Observe` hook and captures one frame per snapshot (`start`, `round 1`, …), plus the final result numbers. |
| `internal/battlesim/ghdemo/visual_test.go` | pins ≥2 frames, 19x33, hero at local (11,27), 5 side-A stacks + 1 side-B monster in frame 0, corner numbers, identical PNG bytes on repeat. |
| `internal/battlesim/cli/gh_demo.go` | `h3sim gh-demo … --png DIR --gif FILE`: without them behaviour is unchanged (ASCII + result line only). With them writes `frame0.png`, `frame1.png`, … + `demo.gif` and prints `png <path> <bytes> sha256=<hex>` / `gif …` lines. |
| `internal/battlesim/cli/gh_demo_test.go` | CLI visual test: files exist, printed sha256 equals file sha256, two runs byte-identical; missing-value exit 2. |
| `scripts/gh-demo` | **always rebuilds a stale `bin/h3sim`**: rebuilds when the binary is missing, when any `.go` in `cmd/` or `internal/` is newer (`find … -newer`), or when `GH_DEMO_REBUILD=1`. Runs the demo with `--png devdoc/gh-demo-out --gif devdoc/gh-demo-out/demo.gif`. |
| `internal/battlesim/path/makebfs.go` | new VCMI makeBFS implementation on `hexgrid.Field` (see §3). Old `path` API untouched (`ShortestPath`, `Graph`, `HexGrid`, `SquareGrid`). |
| `internal/battlesim/path/makebfs_ref_test.go` + `testdata/bfs-cases-1500.txt.gz`, `testdata/bfs-vcmi-1500.txt.gz` | comparison test against the 1500 VCMI 1.8.0 harness reference samples. |
| `devdoc/gh-demo-out/` | committed outputs of `bash scripts/gh-demo`: `frame0.png`, `frame1.png`, `frame2.png`, `demo.gif`. |

No CGO, no third-party module (`go.mod` unchanged: module `github.com/nickhuang99/gohe`, go 1.24.0, zero requires).

## 2. Visual output (`bash scripts/gh-demo`)

One command from the repo root:

```
bash scripts/gh-demo
```

emits the unchanged GH R6 ASCII header + 19x33 mask + `result: winner=A rounds=2 aliveA=409 aliveB=0`,
then writes into `devdoc/gh-demo-out/`:

| File | Size | Bytes | sha256 (run 1 = run 2) |
|---|---|---|---|
| `frame0.png` | 362x760 | 3896 | `d38b670a0719256889dabaea168d4f69151372331f8b68741ac58fbe8c7f3ba6` |
| `frame1.png` | 362x760 | 3964 | `e270c8b29c00b1ce2376a96a75ecdd33f31be14f3ba92eaf22531f5571c5bfe3` |
| `frame2.png` | 362x760 | 3892 | `27dffa76a8aaa71a4d07ccefa5c0132088ac5fba6e549a08a7fe426c49ee8536` |
| `demo.gif` | 362x760, 3 frames | 39683 | `b76f5ab949420e29fa6fdd3c82e93b1aae6a9896f1d5b0f1c729d4958bcd4bdc` |

Frame count: **3** (battle `start`, `round 1`, `round 2`; the demo battle ends in 2 rounds).
Image geometry: `margin 10 px` both sides, `10 + 146 + 33*18 + 10 = 760` px tall,
`10*2 + 19*18 = 362` px wide.

Frame contents (verified by vision analysis of `frame1.png` and by pixel-pinned tests):
- top band: phase (`START` / `ROUND 1` / `ROUND 2`) and the corner result label
  `winner=A rounds=2 aliveA=409 aliveB=0` (printed on every frame so every PNG carries the battle result);
- 19x33 grid: dark free cells, brown obstacle cells (the frame's blocked mask),
  dark side columns (x=0 and x=18), yellow hero cell with `H` at local (11,27);
- stacks: blue-bordered `A` squares (5 hero stacks, side A) and red-bordered `B`
  square (the nearest MONSTER, side B); a double-wide stack would cover both its hexes.

Reproducibility (two consecutive runs, files byte-identical):

```
rm -rf devdoc/gh-demo-out && bash scripts/gh-demo > /tmp/ghdemo-run1.log
cat devdoc/gh-demo-out/*.png devdoc/gh-demo-out/demo.gif | sha256sum   # /tmp/ghdemo-run1.sha
bash scripts/gh-demo > /tmp/ghdemo-run2.log
diff /tmp/ghdemo-run1.log /tmp/ghdemo-run2.log                          # empty
diff /tmp/ghdemo-run1.sha /tmp/ghdemo-run2.sha                          # empty → "IDENTICAL ACROSS TWO RUNS"
```

Observed on this clone: both diffs empty, sha256 printed identical on both runs:

```
png .../devdoc/gh-demo-out/frame0.png 3896 sha256=d38b670a0719256889dabaea168d4f69151372331f8b68741ac58fbe8c7f3ba6
png .../devdoc/gh-demo-out/frame1.png 3964 sha256=e270c8b29c00b1ce2376a96a75ecdd33f31be14f3ba92eaf22531f5571c5bfe3
png .../devdoc/gh-demo-out/frame2.png 3892 sha256=27dffa76a8aaa71a4d07ccefa5c0132088ac5fba6e549a08a7fe426c49ee8536
gif .../devdoc/gh-demo-out/demo.gif  39683 sha256=b76f5ab949420e29fa6fdd3c82e93b1aae6a9896f1d5b0f1c729d4958bcd4bdc
```

Stale-binary fix verified: `touch -d 2020-01-01 bin/h3sim && bash scripts/gh-demo`
rebuilt `bin/h3sim` (its mtime became newer than all sources) and ran the demo
instead of failing with `h3sim: unknown command "gh-demo"`.
`GH_DEMO_REBUILD=1 bash scripts/gh-demo` forces a rebuild.

## 3. VCMI makeBFS semantics (`internal/battlesim/path/makebfs.go`)

Read-only reference: VCMI 1.8.0 `lib/battle/CBattleInfoCallback.cpp:1340-1441`
(`makeBFS`, `isInObstacle`, `getStoppers`), `lib/battle/AccessibilityInfo.cpp:19-62`
(`tileAccessibleWithGate`, `accessible`), `lib/battle/BattleHex.h:53,190-206`
(`GATE_BRIDGE = 94`, `getDistance`). VCMI source was not modified and nothing
from it is imported or copied.

`MakeBFS(f *hexgrid.Field, acc []int, p MakeBFSParams) MakeBFSResult` gives:

- FIFO queue (slice head index, no heap), unit step `+1`, strict `<` on distance
  (first-found predecessor wins);
- `accessibleCache` precomputed for every hex: `tileAccessibleWithGate(acc, turns, tile, CanUseGate)`
  plus, for a double-wide mover, the second hex `hexgrid.OccupiedHex(tile, true, side)`
  must also be accessible;
- accessibility numbering is VCMI's `EAccessibility` (0 ACCESSIBLE, 1 ALIVE_STACK,
  2 OBSTACLE, 3 DESTRUCTIBLE_WALL, 4 GATE, 5 UNAVAILABLE, 6 SIDE_COLUMN);
  `FromHexgridAccessibility` converts `hexgrid.BuildAccessibility` output for callers;
- **ALIVE_STACK** is accessible only when `DestructibleEnemyTurns[tile] >= 0`
  (`tileAccessibleWithGate`); with `BypassEnemyStacks` the step into such a tile costs
  `+ DestructibleEnemyTurns[tile]` turns;
- **obstacles / stoppers**: a popped hex whose unit footprint (`UnitHexes(cur, doubleWide, side)`,
  ignoring `KnownAccessible` hexes — `checkParams.ignoreKnownAccessible = true`) touches a
  stopper is not expanded (it keeps the distance/predecessor it got before its turn);
  the `GATE_BRIDGE` (94) stopper only blocks when `GateState != DESTROYED && !CanUseGate`,
  and `GateOpened`/`GateDestroyed` drops 94 from the stopper set (getStoppers);
- **GATE** tiles are accessible only with `CanUseGate` (defender perspective);
- **flying** (`Flying`): no BFS — every accessible hex gets `f.Distance(start, h)`
  (geometric hex distance, `BattleHex::getDistance`) and predecessor = start
  (`getFlyingReachability`).

Old interfaces kept intact: `Graph`, `Edge`, `ShortestPath`, `HexGrid`,
`NewSquareGrid`, `DiagonalCost` and all their tests are unchanged and still green.

### Comparison against the VCMI reference samples

Test: `TestMakeBFSMatchesVCMIReference` in `internal/battlesim/path/makebfs_ref_test.go`
(runs in `go test ./...`, ~0.21 s).

Reference data (committed, gzipped):
- `testdata/bfs-cases-1500.txt.gz` — 1500 deterministic cases (SplitMix64 generator
  from the VC C2 line: random accessibility incl. GATE/ALIVE_STACK/OBSTACLE/UNAVAILABLE,
  start, double-wide, side, canUseGate, flying, bypassEnemyStacks,
  destructibleEnemyTurns, stoppers, knownAccessible). Uncompressed 1,474,801 bytes,
  sha256 `69a9687bb7fe641acc879e4bb32a384514221337b5512fb8ec9c2bd6cfbb6ba2`.
- `testdata/bfs-vcmi-1500.txt.gz` — the same 1500 cases run through the REAL
  VCMI 1.8.0 headless harness (links the prebuilt `libvcmi.so`, VCMI source
  unmodified; harness C++ lives in the VC C2 evidence dir outside any repo).
  Uncompressed 1,849,163 bytes, sha256
  `40fcbd5ed7ab1fed0bc6d1a4b2f3a39b14ce16b3438d501fa1031e64e2660b31`.
  Re-verified in this run: `vcmi_harness < bfs-cases.txt` reproduces that sha256.

Result (measured):

```
makeBFS vs VCMI 1.8.0 harness: 1500/1500 cases, 280500/280500 hex cells identical (distances+predecessors)
```

- samples: **1500** cases (1500 lines out / 1500 lines in)
- grid cells: **187** per case (17x11) → **280,500** cell comparisons, each comparing both distance and predecessor
- agreement: **100.00 %** (1500/1500 cases, 280500/280500 cells)

Plus `TestMakeBFSGroundBFSSemantics` (ground BFS, ALIVE_STACK with/without
destructibleEnemyTurns and bypass cost, stopper blocks expansion, stopper on
knownAccessible ignored, GATE with/without CanUseGate, flying geometric
distance + predecessor=start, double-wide second-hex obstacle) and
`TestMakeBFSPredTree` (predecessor chain invariant on 60 reference cases).

## 4. Verification log

```
$ cd /home/nick/workspace/01a2c6dd-2dc3-7817-bc2f-7d9046ef9fad
$ go build ./... && echo BUILD_OK
BUILD_OK
$ go test ./...
?   	github.com/nickhuang99/gohe/cmd/h3sim	[no test files]
ok  	github.com/nickhuang99/gohe/internal/battlesim/battle
ok  	github.com/nickhuang99/gohe/internal/battlesim/cli
ok  	github.com/nickhuang99/gohe/internal/battlesim/console
ok  	github.com/nickhuang99/gohe/internal/battlesim/damage
ok  	github.com/nickhuang99/gohe/internal/battlesim/ghdemo
ok  	github.com/nickhuang99/gohe/internal/battlesim/ghvisual
ok  	github.com/nickhuang99/gohe/internal/battlesim/h3m
ok  	github.com/nickhuang99/gohe/internal/battlesim/hexgrid
ok  	github.com/nickhuang99/gohe/internal/battlesim/log
ok  	github.com/nickhuang99/gohe/internal/battlesim/path
ok  	github.com/nickhuang99/gohe/internal/battlesim/scenario
```

`bash scripts/gh-demo` (default map = committed
`internal/battlesim/ghdemo/testdata/little-labyrinth.h3m`, hero (28,30,z1)):
ASCII unchanged from R6, `result: winner=A rounds=2 aliveA=409 aliveB=0`,
4 files written, two runs byte-identical (see §2).

## 5. Notes / limits

- Frames are square-grid cells drawn row-major (same layout as the ASCII mask);
  hex offset stagger is not drawn — the frame is a 19x33 cell picture, not a
  hexagonal tiling.
- `demo.gif` palette is the fixed 12-colour frame palette (no quantizer, so
  bytes are stable).
- `MakeBFS` is a new API; it is not yet wired into `battle.Battle.ReachableHexes`
  (the battle code keeps using `hexgrid.Field.Reachability`, unchanged). The
  comparison test belongs to the new API; the old path API and its tests are
  untouched.
- The VCMI harness binary itself is not committed (it links libvcmi.so); the
  committed reference data is sufficient to re-run the comparison on any clone.
