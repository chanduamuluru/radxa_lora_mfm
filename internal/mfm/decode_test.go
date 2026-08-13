package mfm

import (
	"math"
	"testing"

	"hpcl-solar-mfm/internal/config"
)

func TestDecodeFloat32ABCD(t *testing.T) {
	bits := math.Float32bits(230.5)
	regs := []byte{byte(bits >> 24), byte(bits >> 16), byte(bits >> 8), byte(bits)}
	v := config.Value{Name: "vl1", Offset: 0, Type: "float32", ByteOrder: "ABCD", Scale: 1}
	got, err := decodeValue(regs, v)
	if err != nil {
		t.Fatal(err)
	}
	if got != 230.5 {
		t.Fatalf("got %v", got)
	}
}
