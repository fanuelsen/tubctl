package tub

import (
	"bytes"
	"testing"
)

// Map must include the read-only fields so `tubctl watch` can diff them —
// without temp_now in the map, watch never reports water-temperature changes.
func TestMapIncludesReadOnlyFields(t *testing.T) {
	s := &Status{TempNow: 37, TempSet: 38, HeatTempReach: true, Errors: []string{"E02_no_water_flow"}}
	m := s.Map()

	if got, ok := m["temp_now"]; !ok || got != 37 {
		t.Errorf("temp_now = %v (present=%v), want 37", got, ok)
	}
	if got, ok := m["heat_temp_reach"]; !ok || got != true {
		t.Errorf("heat_temp_reach = %v (present=%v), want true", got, ok)
	}
	if got, ok := m["errors"]; !ok {
		t.Errorf("errors missing from map, want %v", s.Errors)
	} else if e, isSlice := got.([]string); !isSlice || len(e) != 1 || e[0] != "E02_no_water_flow" {
		t.Errorf("errors = %v, want [E02_no_water_flow]", got)
	}
}

func TestOriginalControlPreservesReservedBit(t *testing.T) {
	payload := make([]byte, 18)
	payload[0], payload[1] = 3, 0x81
	status, err := ParseStatus(payload)
	if err != nil {
		t.Fatal(err)
	}
	payload[1] = 0 // The caller can reuse its receive buffer.
	control, err := EncodeControl(map[string]any{"power": false}, status)
	if err != nil {
		t.Fatal(err)
	}
	if control[3] != 0x80 {
		t.Errorf("packed controls = %#x, want 0x80", control[3])
	}
}

func TestS100201ControlPreservesUnselectedTimers(t *testing.T) {
	payload := []byte{3, 0x45, 38, 0, 12, 0, 13, 0, 14, 0, 15, 0, 16, 0, 17, 32, 0, 0}
	status, err := ParseStatus(payload)
	if err != nil {
		t.Fatal(err)
	}
	control, err := EncodeControl(map[string]any{"wave_timer_min": 300, "heat_power": true}, status)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{1, 0x20, 2, 0x47, 38, 0, 12, 0, 13, 0, 14, 0, 15, 0, 16, 1, 44}
	if !bytes.Equal(control, want) {
		t.Fatalf("control = %x, want %x", control, want)
	}
}
