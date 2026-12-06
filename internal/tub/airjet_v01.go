package tub

import (
	"encoding/binary"
	"fmt"
)

var airjetV01 = datapointLayout{
	name:         "Airjet_V01",
	statusSize:   45,
	writableSize: 38,
	maskSize:     4,
	decode:       parseAirjetV01,
	fields: map[string]wireField{
		"power":          {0, 0, 0, packed},
		"temp_set_unit":  {1, 0, 1, packed},
		"locked":         {2, 0, 2, packed},
		"temp_set":       {8, 1, 0, byteValue},
		"heat_power":     {9, 2, 0, byteValue},
		"filter_power":   {10, 3, 0, byteValue},
		"wave_power":     {11, 4, 0, percentSwitch},
		"heat_appm_min":  {13, 6, 0, wordValue},
		"heat_timer_min": {14, 8, 0, wordValue},
	},
}

// Fault numbers and meanings come from the desc fields in the product schema:
// https://usapi.gizwits.com/app/datapoint?product_key=d3ac9226d983470284b5d133cf4fd6b4
// Reserved entries retain their numeric codes if reported by the controller.
var airjetV01Faults = [32]string{
	1:  "E01_flow_switch_closed_at_power_on",
	2:  "E02_filter_flow_switch_fault",
	3:  "E03_low_water_temperature",
	4:  "E04_high_water_temperature",
	5:  "E05_temp_sensor_fault",
	7:  "E07_ground_fault",
	8:  "E08_high_limit_temperature_fault",
	12: "E12_jet_water_leak",
	15: "E15_wifi_module_failure",
	16: "E16_rcd_circuit_failure",
	17: "E17_excess_residual_current",
	18: "E18_excess_ground_current",
}

// Airjet_V01 uses the schema for product d3ac9226d983470284b5d133cf4fd6b4.
// Status begins with the same 38 writable bytes used in control messages.
func parseAirjetV01(d []byte) *Status {
	flags := d[0]
	s := &Status{
		Power:        flags&1 != 0,
		Locked:       flags&4 != 0,
		TempSet:      d[1],
		HeatPower:    d[2] != 0,
		FilterPower:  d[3] != 0,
		WavePower:    d[4] != 0,
		HeatAppmMin:  binary.BigEndian.Uint16(d[6:8]),
		HeatTimerMin: binary.BigEndian.Uint16(d[8:10]),
		TempNow:      d[38],
		TempSetUnit:  int(flags >> 1 & 1),
		TempUnit:     "F",
		Errors:       []string{},
	}
	if s.TempSetUnit == 1 {
		s.TempUnit = "C"
	}

	// The last four bytes are a big-endian fault mask. E32 reports that
	// the target was reached and belongs in status rather than the fault list.
	faults := binary.BigEndian.Uint32(d[41:45])
	s.HeatTempReach = faults&(1<<31) != 0
	for bit := range 31 {
		if faults&(1<<bit) == 0 {
			continue
		}
		code := bit + 1
		name := airjetV01Faults[code]
		if name == "" {
			name = fmt.Sprintf("E%02d", code)
		}
		s.Errors = append(s.Errors, name)
	}
	return s
}
