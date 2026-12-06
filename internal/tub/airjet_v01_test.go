package tub

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
)

func TestAirjetV01StatusAndControl(t *testing.T) {
	// Captured read response from an idle Airjet_V01 at 34°C.
	payload, err := hex.DecodeString("0307260000000000000000000000000000000000000022ea24ea240000001e00006a002804281422049700000000")
	if err != nil {
		t.Fatal(err)
	}
	status, err := ParseStatus(payload)
	if err != nil {
		t.Fatal(err)
	}
	if status.TempNow != 34 || status.TempSet != 38 || status.TempUnit != "C" ||
		!status.Power || !status.Locked || status.HeatPower || status.FilterPower {
		t.Fatalf("unexpected status: %+v", status)
	}

	// Exercise the control mask and verify that the configuration bytes and
	// the other packed flags survive an update to the target and heater.
	control, err := EncodeControl(map[string]any{"temp_set": 37, "heat_power": true}, status)
	if err != nil {
		t.Fatal(err)
	}
	want := append([]byte{1, 0, 0, 3, 0, 7, 37, 1}, payload[4:39]...)
	if !bytes.Equal(control, want) {
		t.Fatalf("control = %x, want %x", control, want)
	}
	if _, err := EncodeControl(map[string]any{"filter_timer_min": 15}, status); !errors.Is(err, ErrUnsupportedAttribute) {
		t.Fatalf("unsupported filter timer: got %v, want ErrUnsupportedAttribute", err)
	}

	// A push uses the same layout and can carry both E32 and actual faults.
	payload[0], payload[42], payload[45] = 4, 0x80, 0x22
	status, err = ParseStatus(payload)
	if err != nil {
		t.Fatal(err)
	}
	if !status.HeatTempReach || len(status.Errors) != 2 || status.Errors[0] != "E02_filter_flow_switch_fault" || status.Errors[1] != "E06" {
		t.Fatalf("unexpected push status: %+v", status)
	}
}

func TestAirjetV01TimerAndBubbleControl(t *testing.T) {
	// Start with the lock and power bits set. Changing the unit must preserve both.
	payload := make([]byte, 46)
	payload[0], payload[1] = 3, 5
	status, err := ParseStatus(payload)
	if err != nil {
		t.Fatal(err)
	}
	control, err := EncodeControl(map[string]any{
		"temp_set_unit": 1, "wave_power": true,
		"heat_appm_min": 300, "heat_timer_min": 600,
	}, status)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 43)
	copy(want, []byte{1, 0, 0, 0x68, 2, 7, 0, 0, 0, 100, 0, 1, 44, 2, 88})
	if !bytes.Equal(control, want) {
		t.Fatalf("control = %x, want %x", control, want)
	}

	// A second command from the same snapshot must retain its original values.
	control, err = EncodeControl(map[string]any{"locked": false}, status)
	if err != nil {
		t.Fatal(err)
	}
	if control[5] != 1 || control[9] != 0 {
		t.Errorf("encoding mutated the snapshot: %x", control)
	}
}
