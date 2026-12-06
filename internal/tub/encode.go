package tub

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// WritableAttr describes an attribute accepted by the CLI and HTTP API.
type WritableAttr struct{ Name, Kind string }

var Writable = []WritableAttr{
	{"power", "bool"},
	{"heat_power", "bool"},
	{"filter_power", "bool"},
	{"wave_power", "bool"},
	{"locked", "bool"},
	{"earth", "bool"},
	{"temp_set_unit", "enum"},
	{"temp_set", "uint8"},
	{"heat_appm_min", "uint16"},
	{"heat_timer_min", "uint16"},
	{"filter_appm_min", "uint16"},
	{"filter_timer_min", "uint16"},
	{"wave_appm_min", "uint16"},
	{"wave_timer_min", "uint16"},
}

var writableByName = func() map[string]WritableAttr {
	m := make(map[string]WritableAttr, len(Writable))
	for _, a := range Writable {
		m[a.Name] = a
	}
	return m
}()

// ValidateUpdates checks API attribute names, types, and ranges before encoding.
// Availability on the connected controller is checked against its layout.
func ValidateUpdates(updates map[string]any) error {
	for name, v := range updates {
		a, ok := writableByName[name]
		if !ok {
			return fmt.Errorf("unknown writable attribute: %q", name)
		}
		switch a.Kind {
		case "bool", "enum":
			switch x := v.(type) {
			case bool:
			case float64:
				if x != 0 && x != 1 {
					return fmt.Errorf("%s: expected 0 or 1", name)
				}
			case int:
				if x != 0 && x != 1 {
					return fmt.Errorf("%s: expected 0 or 1", name)
				}
			default:
				return fmt.Errorf("%s: expected 0/1 or boolean, got %T", name, v)
			}
		case "uint8":
			if err := checkInt(name, v, 0, 255); err != nil {
				return err
			}
		case "uint16":
			if err := checkInt(name, v, 0, 65535); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkInt verifies v is a whole number in [min,max]. JSON numbers decode as
// float64, so a fractional value (e.g. 38.5) is rejected rather than truncated.
func checkInt(name string, v any, min, max float64) error {
	f, ok := v.(float64)
	if !ok {
		// Accept native ints too (non-JSON callers).
		switch n := v.(type) {
		case int:
			f = float64(n)
		case uint8:
			f = float64(n)
		case uint16:
			f = float64(n)
		default:
			return fmt.Errorf("%s: expected a number, got %T", name, v)
		}
	}
	if f != float64(int64(f)) {
		return fmt.Errorf("%s: expected a whole number, got %v", name, f)
	}
	if f < min || f > max {
		return fmt.Errorf("%s: out of range %d-%d", name, int(min), int(max))
	}
	return nil
}

// Each layout maps API attributes to mask bits and writable byte offsets.
type datapointLayout struct {
	name         string
	statusSize   int
	writableSize int
	maskSize     int
	decode       func([]byte) *Status
	fields       map[string]wireField
}

type fieldEncoding uint8

const (
	packed fieldEncoding = iota
	byteValue
	wordValue
	percentSwitch
)

type wireField struct {
	id, offset, bit uint8
	encoding        fieldEncoding
}

// ErrUnsupportedAttribute identifies a write unavailable on the connected model.
var ErrUnsupportedAttribute = errors.New("unsupported attribute")

// EncodeControl preserves unrequested datapoints from the decoded snapshot.
func EncodeControl(updates map[string]any, current *Status) ([]byte, error) {
	if current == nil || current.layout == nil {
		return nil, errors.New("control requires a decoded status snapshot")
	}
	if err := ValidateUpdates(updates); err != nil {
		return nil, err
	}
	layout := current.layout
	out := make([]byte, 1+layout.maskSize+layout.writableSize)
	out[0] = 1
	values := out[1+layout.maskSize:]
	copy(values, current.writable)
	for name, value := range updates {
		field, ok := layout.fields[name]
		if !ok {
			return nil, fmt.Errorf("%w: %s on %s", ErrUnsupportedAttribute, name, layout.name)
		}
		// The controller reads datapoint flags as a big-endian integer.
		out[layout.maskSize-int(field.id/8)] |= 1 << (field.id % 8)
		n := asUint16(value)
		switch field.encoding {
		case packed:
			values[field.offset] = values[field.offset]&^(1<<field.bit) | byte(n)<<field.bit
		case byteValue:
			values[field.offset] = byte(n)
		case percentSwitch:
			values[field.offset] = byte(n) * 100
		case wordValue:
			binary.BigEndian.PutUint16(values[field.offset:], n)
		}
	}
	return out, nil
}

func asUint16(v any) uint16 {
	switch t := v.(type) {
	case float64:
		return uint16(uint64(t) & 0xffff)
	case int:
		return uint16(uint64(t) & 0xffff)
	case uint8:
		return uint16(t)
	case uint16:
		return t
	case bool:
		if t {
			return 1
		}
		return 0
	}
	return 0
}
