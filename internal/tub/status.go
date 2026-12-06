package tub

import (
	"bytes"
	"fmt"
)

// Status is one decoded snapshot of the tub's state.
// JSON tags match the existing API surface so the existing frontend works unchanged.
type Status struct {
	Power          bool     `json:"power"`
	HeatPower      bool     `json:"heat_power"`
	FilterPower    bool     `json:"filter_power"`
	WavePower      bool     `json:"wave_power"`
	Locked         bool     `json:"locked"`
	Earth          bool     `json:"earth"`
	TempSetUnit    int      `json:"temp_set_unit"` // 0=F, 1=C (raw)
	TempUnit       string   `json:"temp_unit"`     // "C" or "F" (friendly)
	TempSet        uint8    `json:"temp_set"`
	HeatAppmMin    uint16   `json:"heat_appm_min"`
	HeatTimerMin   uint16   `json:"heat_timer_min"`
	FilterAppmMin  uint16   `json:"filter_appm_min"`
	FilterTimerMin uint16   `json:"filter_timer_min"`
	WaveAppmMin    uint16   `json:"wave_appm_min"`
	WaveTimerMin   uint16   `json:"wave_timer_min"`
	TempNow        uint8    `json:"temp_now"`
	HeatTempReach  bool     `json:"heat_temp_reach"`
	Errors         []string `json:"errors"`

	layout   *datapointLayout
	writable []byte // Owned copy of the writable datapoints, in wire order.
}

// SupportsFilterTimers reports whether the controller has writable filter
// reservation and duration timers.
func (s *Status) SupportsFilterTimers() bool {
	if s.layout == nil {
		return false
	}
	_, ok := s.layout.fields["filter_timer_min"]
	return ok
}

// ParseStatus decodes a cmd 0x0091 p0 payload into a Status.
// p0[0] is 0x03 (response to read) or 0x04 (auto-pushed state-change report).
// Both carry product-specific datapoints starting at p0[1].
func ParseStatus(p0 []byte) (*Status, error) {
	if len(p0) == 0 {
		return nil, fmt.Errorf("status payload too short: %d bytes", len(p0))
	}
	if p0[0] != 0x03 && p0[0] != 0x04 {
		return nil, fmt.Errorf("expected status magic 0x03/0x04, got 0x%02x", p0[0])
	}
	d := p0[1:]
	for _, layout := range []*datapointLayout{&s100201, &airjetV01} {
		if len(d) == layout.statusSize {
			status := layout.decode(d)
			status.layout = layout
			status.writable = bytes.Clone(d[:layout.writableSize])
			return status, nil
		}
	}
	return nil, fmt.Errorf("unsupported status payload length: %d bytes", len(p0))
}

// Map renders the status as the attribute map the HTTP API and CLI compare
// against. Single source of truth so the two call sites can't drift apart.
func (s *Status) Map() map[string]any {
	if s == nil {
		return nil
	}
	return map[string]any{
		"power":            s.Power,
		"heat_power":       s.HeatPower,
		"filter_power":     s.FilterPower,
		"wave_power":       s.WavePower,
		"locked":           s.Locked,
		"earth":            s.Earth,
		"temp_set_unit":    s.TempSetUnit,
		"temp_set":         int(s.TempSet),
		"heat_appm_min":    int(s.HeatAppmMin),
		"heat_timer_min":   int(s.HeatTimerMin),
		"filter_appm_min":  int(s.FilterAppmMin),
		"filter_timer_min": int(s.FilterTimerMin),
		"wave_appm_min":    int(s.WaveAppmMin),
		"wave_timer_min":   int(s.WaveTimerMin),
		// Read-only fields. Write paths only ever look up the attrs a request
		// asked for (all writable), so these extra keys are inert there — but
		// `tubctl watch` diffs the whole map and needs them to report changes.
		"temp_now":        int(s.TempNow),
		"heat_temp_reach": s.HeatTempReach,
		"errors":          s.Errors,
	}
}
