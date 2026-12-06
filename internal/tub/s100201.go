package tub

import "encoding/binary"

var s100201 = datapointLayout{
	name:         "S100201",
	statusSize:   17,
	writableSize: 14,
	maskSize:     2,
	decode:       parseS100201,
	fields: map[string]wireField{
		"power":            {0, 0, 0, packed},
		"heat_power":       {1, 0, 1, packed},
		"filter_power":     {2, 0, 2, packed},
		"wave_power":       {3, 0, 3, packed},
		"locked":           {4, 0, 4, packed},
		"earth":            {5, 0, 5, packed},
		"temp_set_unit":    {6, 0, 6, packed},
		"temp_set":         {7, 1, 0, byteValue},
		"heat_appm_min":    {8, 2, 0, wordValue},
		"heat_timer_min":   {9, 4, 0, wordValue},
		"filter_appm_min":  {10, 6, 0, wordValue},
		"filter_timer_min": {11, 8, 0, wordValue},
		"wave_appm_min":    {12, 10, 0, wordValue},
		"wave_timer_min":   {13, 12, 0, wordValue},
	},
}

var errorBits = [...]string{
	"E01_flow_switch_stuck",
	"E02_no_water_flow",
	"E03_water_under_4c",
	"E04_water_over_50c",
	"E05_temp_sensor_fault",
	"END_sleep_mode",
	"GCF_ground_fault",
	"E08_temp_switch_failure",
}

func parseS100201(d []byte) *Status {
	b0 := d[0]

	s := &Status{
		Power:          b0&0x01 != 0,
		HeatPower:      b0&0x02 != 0,
		FilterPower:    b0&0x04 != 0,
		WavePower:      b0&0x08 != 0,
		Locked:         b0&0x10 != 0,
		Earth:          b0&0x20 != 0,
		TempSet:        d[1],
		HeatAppmMin:    binary.BigEndian.Uint16(d[2:4]),
		HeatTimerMin:   binary.BigEndian.Uint16(d[4:6]),
		FilterAppmMin:  binary.BigEndian.Uint16(d[6:8]),
		FilterTimerMin: binary.BigEndian.Uint16(d[8:10]),
		WaveAppmMin:    binary.BigEndian.Uint16(d[10:12]),
		WaveTimerMin:   binary.BigEndian.Uint16(d[12:14]),
		TempNow:        d[14],
		HeatTempReach:  d[15]&0x01 != 0,
		Errors:         decodeErrors(d[16]),
	}
	if b0&0x40 != 0 {
		s.TempSetUnit, s.TempUnit = 1, "C"
	} else {
		s.TempSetUnit, s.TempUnit = 0, "F"
	}
	return s
}

func decodeErrors(b byte) []string {
	out := []string{}
	for i, name := range errorBits {
		if b&(1<<i) != 0 {
			out = append(out, name)
		}
	}
	return out
}
