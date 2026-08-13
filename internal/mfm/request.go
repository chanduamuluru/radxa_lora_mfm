package mfm

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// Request is one Modbus RTU read (FC03/FC04) taken from the USB sniff.
type Request struct {
	Slave byte
	Func  byte
	Addr  uint16
	Count uint16
	Frame []byte // full RTU frame including CRC
}

func ParseHexFrame(s string) ([]byte, error) {
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '"' {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if s == "" {
		return nil, fmt.Errorf("empty hex")
	}
	raw, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("hex %q: %w", s, err)
	}
	return raw, nil
}

func RequestFromFrame(frame []byte) (Request, error) {
	if len(frame) < 8 {
		return Request{}, fmt.Errorf("short frame %d bytes", len(frame))
	}
	if !checkCRC(frame) {
		return Request{}, fmt.Errorf("bad crc: %X", frame)
	}
	return Request{
		Slave: frame[0],
		Func:  frame[1],
		Addr:  uint16(frame[2])<<8 | uint16(frame[3]),
		Count: uint16(frame[4])<<8 | uint16(frame[5]),
		Frame: append([]byte(nil), frame...),
	}, nil
}

func (r Request) Key() string {
	return fmt.Sprintf("%d:%d:%d:%d", r.Slave, r.Func, r.Addr, r.Count)
}

func (r Request) Covers(o Request) bool {
	if r.Slave != o.Slave || r.Func != o.Func {
		return false
	}
	return r.Addr <= o.Addr && r.Addr+r.Count >= o.Addr+o.Count
}

// Unique keeps first-seen request frames (exact slave/func/addr/count).
func Unique(in []Request) []Request {
	seen := make(map[string]struct{}, len(in))
	out := make([]Request, 0, len(in))
	for _, r := range in {
		k := r.Key()
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, r)
	}
	return out
}

// Covering drops a request when a later or earlier unique request fully contains it.
// Larger "new" reads from the sniff replace the short ones so no registers are lost.
func Covering(in []Request) []Request {
	u := Unique(in)
	keep := make([]bool, len(u))
	for i := range u {
		keep[i] = true
	}
	for i := range u {
		for j := range u {
			if i == j || !keep[j] {
				continue
			}
			if u[j].Covers(u[i]) && u[j].Count > u[i].Count {
				keep[i] = false
				break
			}
		}
	}
	out := make([]Request, 0, len(u))
	for i, r := range u {
		if keep[i] {
			out = append(out, r)
		}
	}
	return out
}
