package packet

import (
	"testing"
)

func TestJSONRoundTrip(t *testing.T) {
	in := Reading{
		SiteID:    "HPCL-01",
		Seq:       9,
		Timestamp: 1710000000,
		Values:    map[string]float64{"vl1": 230.5, "kw": 1.25},
	}
	raw, err := EncodeJSON(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if out.SiteID != in.SiteID || out.Seq != in.Seq || out.Values["vl1"] != 230.5 {
		t.Fatalf("got %+v", out)
	}
}

func TestBinaryRoundTrip(t *testing.T) {
	in := Reading{
		SiteID:    "S1",
		Seq:       3,
		Timestamp: 100,
		Values:    map[string]float64{"hz": 50.0},
	}
	raw, err := EncodeBinary(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if out.SiteID != "S1" || out.Seq != 3 || out.Values["hz"] != 50.0 {
		t.Fatalf("got %+v", out)
	}
}
