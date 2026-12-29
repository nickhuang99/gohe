package log

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestWriterEmitsOneJSONObjectPerLineWithSeq(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	dmg := 1000
	w.Emit(Event{Round: 1, Type: TypeRoundStart})
	w.Emit(Event{Round: 1, Type: TypeMelee, Attacker: "Archangel", Defender: "Halberdier", Damage: &dmg})
	w.Emit(Event{Round: 1, Type: TypeResult, Winner: "A"})
	if w.Err() != nil {
		t.Fatal(w.Err())
	}
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("lines = %d", len(lines))
	}
	for i, ln := range lines {
		var ev map[string]any
		if err := json.Unmarshal([]byte(ln), &ev); err != nil {
			t.Fatalf("line %d not JSON: %v", i, err)
		}
		if int(ev["seq"].(float64)) != i {
			t.Fatalf("line %d seq = %v", i, ev["seq"])
		}
		if _, ok := ev["type"].(string); !ok {
			t.Fatalf("line %d missing type", i)
		}
	}
	// optional fields are omitted when unset (attacker absent on round_start)
	if strings.Contains(lines[0], "attacker") {
		t.Fatalf("round_start should omit attacker: %s", lines[0])
	}
}

func TestNilWriterIsNoop(t *testing.T) {
	var w *Writer
	w.Emit(Event{Type: TypeRoundStart})
	if w.Err() != nil {
		t.Fatal("nil writer must not error")
	}
}
