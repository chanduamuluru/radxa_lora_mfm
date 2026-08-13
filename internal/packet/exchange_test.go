package packet

import (
	"bytes"
	"testing"
)

func TestExchangeRoundTrip(t *testing.T) {
	req := []byte{0x07, 0x03, 0x00, 0x64, 0x00, 0x3e, 0x85, 0xa3}
	resp := make([]byte, 5+124) // FC03 count 62
	resp[0], resp[1], resp[2] = 0x07, 0x03, 124
	in := Exchange{
		SiteID:    "HPCL-01",
		Seq:       4,
		Timestamp: 1710000000,
		Slave:     7,
		Func:      3,
		Addr:      100,
		Count:     62,
		Req:       req,
		Resp:      resp,
	}
	raw, err := EncodeExchange(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > 255 {
		t.Fatalf("frame %d > 255", len(raw))
	}
	out, err := DecodeExchange(raw)
	if err != nil {
		t.Fatal(err)
	}
	if out.Slave != 7 || out.Count != 62 || !bytes.Equal(out.Resp, resp) {
		t.Fatalf("got %+v", out)
	}
}
