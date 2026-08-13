package mfm

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"hpcl-solar-mfm/internal/config"
)

func decodeValue(regs []byte, v config.Value) (float64, error) {
	order := strings.ToUpper(v.ByteOrder)
	if order == "" {
		order = "ABCD"
	}
	scale := v.Scale
	if scale == 0 {
		scale = 1
	}
	off := int(v.Offset) * 2
	switch strings.ToLower(v.Type) {
	case "uint16":
		if off+2 > len(regs) {
			return 0, fmt.Errorf("%s: offset past block", v.Name)
		}
		raw := binary.BigEndian.Uint16(regs[off:])
		return float64(raw) * scale, nil
	case "int16":
		if off+2 > len(regs) {
			return 0, fmt.Errorf("%s: offset past block", v.Name)
		}
		raw := int16(binary.BigEndian.Uint16(regs[off:]))
		return float64(raw) * scale, nil
	case "uint32", "int32", "float32":
		if off+4 > len(regs) {
			return 0, fmt.Errorf("%s: offset past block", v.Name)
		}
		u, err := reorder32(regs[off:off+4], order)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", v.Name, err)
		}
		var n float64
		switch strings.ToLower(v.Type) {
		case "uint32":
			n = float64(u)
		case "int32":
			n = float64(int32(u))
		default:
			n = float64(math.Float32frombits(u))
		}
		return n * scale, nil
	default:
		return 0, fmt.Errorf("%s: unsupported type %q", v.Name, v.Type)
	}
}

func reorder32(b []byte, order string) (uint32, error) {
	if len(b) != 4 {
		return 0, fmt.Errorf("need 4 bytes")
	}
	var w [4]byte
	switch order {
	case "ABCD": // big-endian / Modbus default
		copy(w[:], b)
	case "CDAB": // word swap, common on some MFMs
		w[0], w[1], w[2], w[3] = b[2], b[3], b[0], b[1]
	case "BADC": // byte swap within words
		w[0], w[1], w[2], w[3] = b[1], b[0], b[3], b[2]
	case "DCBA": // little-endian
		w[0], w[1], w[2], w[3] = b[3], b[2], b[1], b[0]
	default:
		return 0, fmt.Errorf("unknown byte_order %q", order)
	}
	return binary.BigEndian.Uint32(w[:]), nil
}
