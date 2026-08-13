package packet

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"time"
)

const (
	binaryMagic   = "HPCL"
	binaryVersion = 1
	maxLoRaBytes  = 255
)

// Reading is one MFM poll, ready to send over LoRa.
type Reading struct {
	SiteID    string             `json:"sid"`
	Seq       uint32             `json:"seq"`
	Timestamp int64              `json:"ts"`
	Values    map[string]float64 `json:"-"`
}

type jsonPayload struct {
	V   int                `json:"v"`
	SID string             `json:"sid"`
	Seq uint32             `json:"seq"`
	TS  int64              `json:"ts"`
	M   map[string]float64 `json:"m"`
}

func NewReading(siteID string, seq uint32, values map[string]float64) Reading {
	return Reading{
		SiteID:    siteID,
		Seq:       seq,
		Timestamp: time.Now().Unix(),
		Values:    values,
	}
}

func roundValues(in map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(in))
	for k, v := range in {
		out[k] = math.Round(v*1000) / 1000
	}
	return out
}

func EncodeJSON(r Reading) ([]byte, error) {
	body, err := json.Marshal(jsonPayload{
		V:   1,
		SID: r.SiteID,
		Seq: r.Seq,
		TS:  r.Timestamp,
		M:   roundValues(r.Values),
	})
	if err != nil {
		return nil, err
	}
	if len(body) > maxLoRaBytes {
		return nil, fmt.Errorf("json payload %d bytes exceeds LoRa limit %d", len(body), maxLoRaBytes)
	}
	return body, nil
}

func DecodeJSON(raw []byte) (Reading, error) {
	var p jsonPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Reading{}, err
	}
	return Reading{
		SiteID:    p.SID,
		Seq:       p.Seq,
		Timestamp: p.TS,
		Values:    p.M,
	}, nil
}

// Binary layout (little endian):
//
//	magic[4] ver[1] seq[4] unix[4] sidLen[1] sid[sidLen]
//	n[1] {nameLen[1] name[nameLen] float32le[4]} * n
func EncodeBinary(r Reading) ([]byte, error) {
	if len(r.SiteID) > 255 {
		return nil, fmt.Errorf("site_id too long")
	}
	keys := make([]string, 0, len(r.Values))
	for k := range r.Values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	buf := bytes.NewBuffer(make([]byte, 0, 64))
	buf.WriteString(binaryMagic)
	buf.WriteByte(binaryVersion)
	_ = binary.Write(buf, binary.LittleEndian, r.Seq)
	_ = binary.Write(buf, binary.LittleEndian, uint32(r.Timestamp))
	buf.WriteByte(byte(len(r.SiteID)))
	buf.WriteString(r.SiteID)
	buf.WriteByte(byte(len(keys)))
	for _, k := range keys {
		if len(k) > 255 {
			return nil, fmt.Errorf("metric name %q too long", k)
		}
		buf.WriteByte(byte(len(k)))
		buf.WriteString(k)
		_ = binary.Write(buf, binary.LittleEndian, math.Float32bits(float32(r.Values[k])))
	}
	out := buf.Bytes()
	if len(out) > maxLoRaBytes {
		return nil, fmt.Errorf("binary payload %d bytes exceeds LoRa limit %d", len(out), maxLoRaBytes)
	}
	return out, nil
}

func DecodeBinary(raw []byte) (Reading, error) {
	if len(raw) < 15 {
		return Reading{}, fmt.Errorf("binary packet too short")
	}
	if string(raw[:4]) != binaryMagic {
		return Reading{}, fmt.Errorf("bad magic")
	}
	if raw[4] != binaryVersion {
		return Reading{}, fmt.Errorf("unsupported version %d", raw[4])
	}
	off := 5
	seq := binary.LittleEndian.Uint32(raw[off:])
	off += 4
	ts := binary.LittleEndian.Uint32(raw[off:])
	off += 4
	sidLen := int(raw[off])
	off++
	if off+sidLen+1 > len(raw) {
		return Reading{}, fmt.Errorf("truncated site id")
	}
	sid := string(raw[off : off+sidLen])
	off += sidLen
	n := int(raw[off])
	off++
	values := make(map[string]float64, n)
	for i := 0; i < n; i++ {
		if off >= len(raw) {
			return Reading{}, fmt.Errorf("truncated metric list")
		}
		nl := int(raw[off])
		off++
		if off+nl+4 > len(raw) {
			return Reading{}, fmt.Errorf("truncated metric")
		}
		name := string(raw[off : off+nl])
		off += nl
		bits := binary.LittleEndian.Uint32(raw[off:])
		off += 4
		values[name] = float64(math.Float32frombits(bits))
	}
	return Reading{
		SiteID:    sid,
		Seq:       seq,
		Timestamp: int64(ts),
		Values:    values,
	}, nil
}

func Encode(r Reading, format string) ([]byte, error) {
	if format == "binary" {
		return EncodeBinary(r)
	}
	return EncodeJSON(r)
}

