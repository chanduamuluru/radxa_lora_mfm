package mfm

import (
	"path/filepath"
	"testing"
)

func TestSniffUniqueRequests(t *testing.T) {
	path := filepath.Join("..", "..", "samples", "usb_sniff_COM20_id8_20260813_115307.csv")
	all, err := LoadSniffRequests(path)
	if err != nil {
		t.Fatal(err)
	}
	u := Unique(all)
	if len(u) != 26 {
		t.Fatalf("unique=%d want 26", len(u))
	}
	c := Covering(all)
	if len(c) != 15 {
		t.Fatalf("covering=%d want 15 (got %v)", len(c), keys(c))
	}
	slaves := map[byte]bool{}
	for _, r := range u {
		slaves[r.Slave] = true
	}
	for _, id := range []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 30} {
		if !slaves[id] {
			t.Fatalf("missing slave %d", id)
		}
	}
}

func TestCoverDropsShortRead(t *testing.T) {
	short, _ := RequestFromFrame(mustFrame("0103006400128418"))
	wide, _ := RequestFromFrame(mustFrame("01030064003e85c5"))
	got := Covering([]Request{short, wide})
	if len(got) != 1 || got[0].Count != 62 {
		t.Fatalf("got %+v", got)
	}
}

func keys(in []Request) []string {
	out := make([]string, len(in))
	for i, r := range in {
		out[i] = r.Key()
	}
	return out
}

func mustFrame(h string) []byte {
	b, err := ParseHexFrame(h)
	if err != nil {
		panic(err)
	}
	return b
}
