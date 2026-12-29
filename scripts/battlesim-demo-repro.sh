#!/usr/bin/env bash
# battlesim-demo-repro.sh — reproducible driver for the Go battlesim vs VCMI
# headless quickbattle demo (devdoc/battlesim-demo.md).
#
# What it does (copy-paste, no hidden state):
#   1. builds `h3sim` from ./cmd/h3sim into "$OUT/h3sim"
#   2. runs the complex scenario (internal/battlesim/scenario/testdata/complex-demo.json)
#      on the Go battlesim with --ascii --trace --log --out
#   3. (when `VCMI_QB_BIN` names the VCMI trace harness) runs the SAME scenario on
#      VCMI 1.7.5 headless quickbattle with VCMI_QB_TRACE=1 and captures its SNAP lines
#   4. (when `ORACLE_JSON` names oracle-results.json) re-runs the 259-cell oracle
#      matrix through the Go binary and prints the agreement numbers
#
# Usage:
#   VCMI_QB_BIN=/path/quickbattle_trace ORACLE_JSON=/path/oracle-results.json \
#     bash scripts/battlesim-demo-repro.sh <out-dir>
#
# The VCMI harness is the local quickbattle_trace build (the same harness the
# oracle task used); it must be run from a directory holding its VCMI build
# (VCMI_QB_CWD, default: the directory of VCMI_QB_BIN).
set -uo pipefail

ROOT="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
OUT="${1:?usage: bash scripts/battlesim-demo-repro.sh <out-dir>}"
SCEN="${SCENARIO:-$ROOT/internal/battlesim/scenario/testdata/complex-demo.json}"
VCMI_QB_BIN="${VCMI_QB_BIN:-}"
VCMI_QB_CWD="${VCMI_QB_CWD:-}"
ORACLE_JSON="${ORACLE_JSON:-}"
H3SIM="${H3SIM:-$OUT/h3sim}"

mkdir -p "$OUT" || { echo "battlesim-demo-repro: cannot create $OUT" >&2; exit 2; }

echo "== 1. build h3sim =="
( cd "$ROOT" && CGO_ENABLED=0 go build -o "$H3SIM" ./cmd/h3sim ) || { echo "battlesim-demo-repro: go build failed" >&2; exit 1; }
"$H3SIM" version

echo "== 2. Go battlesim: ascii + trace + out =="
"$H3SIM" run --scenario "$SCEN" --ascii --trace \
  --log "$OUT/go-trace.jsonl" --out "$OUT/go-result.json" > "$OUT/go-ascii.txt" || { echo "battlesim-demo-repro: h3sim run failed" >&2; exit 1; }
cat "$OUT/go-result.json"

if [ -n "$VCMI_QB_BIN" ]; then
  echo "== 3. VCMI headless quickbattle (same scenario) =="
  qb_cwd="${VCMI_QB_CWD:-$(dirname "$VCMI_QB_BIN")}"
  ( cd "$qb_cwd" && VCMI_QB_TRACE=1 LD_LIBRARY_PATH="$qb_cwd" \
      timeout 300 "$VCMI_QB_BIN" "$SCEN" --seed 424242 \
        > "$OUT/vcmi-result.json" 2> "$OUT/vcmi-trace.err" ) || { echo "battlesim-demo-repro: VCMI quickbattle failed" >&2; exit 1; }
  cat "$OUT/vcmi-result.json"
  echo "VCMI SNAP snapshots: $(grep -c '^SNAP ' "$OUT/vcmi-trace.err")"
else
  echo "== 3. VCMI skipped (VCMI_QB_BIN not set) =="
fi

if [ -n "$ORACLE_JSON" ]; then
  echo "== 4. 259-cell oracle agreement (Go h3sim vs oracle-results.json) =="
  python3 - "$ORACLE_JSON" "$H3SIM" "$OUT/go-oracle-results.json" <<'PY'
import json, subprocess, sys
oracle, h3sim, out = sys.argv[1], sys.argv[2], sys.argv[3]
doc = json.load(open(oracle))
stats = {k: 0 for k in ("n","winner","rounds","rounds_pm1","rounds_pm2","alive","aliveA","aliveB","joint","py_joint")}
rows = []
for c in doc["cells"]:
    inp = c["input"]
    p = subprocess.run([h3sim, "run", "--scenario", "-"], input=json.dumps(inp), capture_output=True, text=True, timeout=120)
    if p.returncode != 0:
        raise SystemExit("h3sim failed on %s: %s" % (c["id"], p.stderr[:200]))
    g = json.loads(p.stdout)
    s = c.get("vcmi_single") or {}
    py = c.get("python") or {}
    def eq(a, b):
        return a == b
    ok = {"winner": eq(g["winner"], s.get("winner")), "rounds": eq(g["rounds"], s.get("rounds")),
          "aliveA": eq(g["aliveA"], s.get("aliveA")), "aliveB": eq(g["aliveB"], s.get("aliveB"))}
    ok["alive"] = ok["aliveA"] and ok["aliveB"]
    ok["joint"] = ok["winner"] and ok["rounds"] and ok["alive"]
    ok["py_joint"] = (g["winner"], g["rounds"], g["aliveA"], g["aliveB"]) == (py.get("winner"), py.get("rounds"), py.get("aliveA"), py.get("aliveB"))
    stats["n"] += 1
    for k in ("winner","rounds","alive","aliveA","aliveB","joint","py_joint"):
        stats[k] += 1 if ok[k] else 0
    stats["rounds_pm1"] += 1 if abs(g["rounds"] - (s.get("rounds") or 0)) <= 1 else 0
    stats["rounds_pm2"] += 1 if abs(g["rounds"] - (s.get("rounds") or 0)) <= 2 else 0
    rows.append({"id": c["id"], "category": c["category"], "go": g, "vcmi_single": s, "cmp": ok})
json.dump({"generated_by": "scripts/battlesim-demo-repro.sh", "stats": stats, "rows": rows}, open(out, "w"), indent=1)
n = stats["n"]
print(json.dumps(stats))
print("agreement: winner %d/%d = %.2f%% | rounds exact %d/%d = %.2f%% | rounds +-1 %d/%d = %.2f%% | alive %d/%d = %.2f%% | joint %d/%d = %.2f%% | Go==Python %d/%d" % (
    stats["winner"], n, 100.0*stats["winner"]/n, stats["rounds"], n, 100.0*stats["rounds"]/n,
    stats["rounds_pm1"], n, 100.0*stats["rounds_pm1"]/n, stats["alive"], n, 100.0*stats["alive"]/n,
    stats["joint"], n, 100.0*stats["joint"]/n, stats["py_joint"], n))
PY
fi

echo "== done: $OUT =="
ls -la "$OUT"
