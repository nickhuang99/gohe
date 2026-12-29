// Package log defines the structured battle event stream: one JSON object per
// line (JSONL). Every event carries seq/round/type; attack events carry the
// damage range, the applied damage, the defender state after the hit, and the
// per-factor breakdown (attack 11 additive factors, defense 11 multiplicative
// factors) so a reader can re-derive the number without re-running the sim.
package log

import (
	"encoding/json"
	"io"
	"sync"
)

// Event types.
const (
	TypeBattleStart = "battle_start"
	TypeRoundStart  = "round_start"
	TypeTurn        = "turn"
	TypeMove        = "move"
	TypeWait        = "wait"
	TypeDefend      = "defend"
	TypeMelee       = "melee"
	TypeShot        = "shot"
	TypeRetaliation = "retaliation"
	TypeRoundEnd    = "round_end"
	TypeResult      = "result"
	// TypeSnapshot is one per-round battlefield snapshot emitted when the
	// Battle's Observe hook is set (Phase "start" before round 1 and "round"
	// after each round): alive stacks with qty/HP/position plus the total
	// strength per side. The `--trace` CLI flag writes these to the JSONL log.
	TypeSnapshot = "snapshot"
)

// Factors is the per-factor damage breakdown for one strike.
type Factors struct {
	AttackTotal  float64  `json:"attack_total"`
	DefenseTotal float64  `json:"defense_total"`
	BaseMin      int      `json:"base_min"`
	BaseMax      int      `json:"base_max"`
	Attack       []Factor `json:"attack"`
	Defense      []Factor `json:"defense"`
}

// Factor is one named factor and its value.
type Factor struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

// Event is one JSONL record. Omitted fields stay absent (pointer/omitempty),
// so the shape stays close to tools/vcmi_quickbattle/cli.py's event objects.
type Event struct {
	Seq   int    `json:"seq"`
	Round int    `json:"round"`
	Type  string `json:"type"`

	// attacker/defender (attack events) or unit (turn events)
	Attacker     string `json:"attacker,omitempty"`
	AttackerSide *int   `json:"attacker_side,omitempty"`
	Defender     string `json:"defender,omitempty"`
	DefenderSide *int   `json:"defender_side,omitempty"`
	Strike       int    `json:"strike,omitempty"`

	DamageMin      *int `json:"damage_min,omitempty"`
	DamageMax      *int `json:"damage_max,omitempty"`
	Damage         *int `json:"damage,omitempty"`
	DefenderLeft   *int `json:"defender_left,omitempty"`
	DefenderHPLeft *int `json:"defender_hp_left,omitempty"`
	Killed         *int `json:"killed,omitempty"`

	Factors *Factors `json:"factors,omitempty"`

	// turn / move events
	Unit     string `json:"unit,omitempty"`
	Side     *int   `json:"side,omitempty"`
	Slot     *int   `json:"slot,omitempty"`
	Action   string `json:"action,omitempty"`
	From     *int   `json:"from,omitempty"`
	To       *int   `json:"to,omitempty"`
	Distance *int   `json:"distance,omitempty"`
	Target   string `json:"target,omitempty"`

	// snapshot event
	Phase    string          `json:"phase,omitempty"`
	SnapA    *int            `json:"snap_alive_a,omitempty"`
	SnapB    *int            `json:"snap_alive_b,omitempty"`
	TotalHPA *int            `json:"total_hp_a,omitempty"`
	TotalHPB *int            `json:"total_hp_b,omitempty"`
	Stacks   []StackSnapshot `json:"stacks,omitempty"`

	// result event
	Winner  string         `json:"winner,omitempty"`
	Rounds  *int           `json:"rounds,omitempty"`
	AliveA  *int           `json:"aliveA,omitempty"`
	AliveB  *int           `json:"aliveB,omitempty"`
	StacksA []StackSummary `json:"stacksA,omitempty"`
	StacksB []StackSummary `json:"stacksB,omitempty"`
}

// StackSnapshot is one alive stack in a per-round snapshot.
type StackSnapshot struct {
	Side    string `json:"side"`
	Slot    int    `json:"slot"`
	Name    string `json:"name"`
	Qty     int    `json:"qty"`
	HP      int    `json:"hp"`
	MaxHP   int    `json:"max_hp"`
	Pos     int    `json:"pos"`
	FirstHP int    `json:"first_hp"`
}

// StackSummary is the end-of-battle per-stack state (cli.py stacksA/stacksB).
type StackSummary struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Qty  int    `json:"qty"`
	HP   int    `json:"hp"`
	Pos  int    `json:"pos"`
}

// Writer appends events as JSON lines.
type Writer struct {
	mu   sync.Mutex
	w    io.Writer
	seq  int
	enc  *json.Encoder
	err  error
	keep bool
	buf  [][]byte
}

// Keep makes the writer retain each encoded line so Events() can return the
// same events as JSON values (the Python CLI's top-level "events" array).
func (w *Writer) Keep() {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.keep = true
	w.mu.Unlock()
}

// Events returns the retained lines as raw JSON values (nil when Keep was
// never called).
func (w *Writer) Events() []json.RawMessage {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.keep {
		return nil
	}
	out := make([]json.RawMessage, len(w.buf))
	for i, b := range w.buf {
		out[i] = json.RawMessage(append([]byte(nil), b...))
	}
	return out
}

// NewWriter wraps w; nil w discards.
func NewWriter(w io.Writer) *Writer {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return &Writer{w: w, enc: enc}
}

// Emit assigns seq and writes one line. A nil writer is a no-op sink.
func (w *Writer) Emit(ev Event) {
	if w == nil || w.w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	ev.Seq = w.seq
	w.seq++
	if w.keep {
		b, err := json.Marshal(ev)
		if err != nil {
			if w.err == nil {
				w.err = err
			}
			return
		}
		w.buf = append(w.buf, b)
		if _, err := w.w.Write(append(b, '\n')); err != nil && w.err == nil {
			w.err = err
		}
		return
	}
	if err := w.enc.Encode(ev); err != nil && w.err == nil {
		w.err = err
	}
}

// Err returns the first write error seen by Emit, if any.
func (w *Writer) Err() error {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}
