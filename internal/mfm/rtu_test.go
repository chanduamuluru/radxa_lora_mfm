package mfm

import (
	"bytes"
	"encoding/hex"
	"io"
	"strings"
	"testing"
	"time"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	s = strings.ReplaceAll(s, " ", "")
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestClassifyCSVFrames(t *testing.T) {
	req := mustHex(t, "03 03 00 64 00 12 85 fa")
	resp := mustHex(t, "03 03 24 2d e0 45 e7 54 8e 45 08 ae c5 45 1a 58 6e 45 2b c2 08 c1 76 32 bc 43 4f b6 c9 c3 53 81 39 c1 2e be 77 3f 7f 83 70")
	if !IsReadRequest(req) {
		t.Fatal("req")
	}
	if !IsReadResponse(resp) {
		t.Fatal("resp")
	}
	s, fn, addr, cnt := FrameMeta(req)
	if s != 3 || fn != 3 || addr != 100 || cnt != 18 {
		t.Fatalf("meta %d %d %d %d", s, fn, addr, cnt)
	}
}

func TestPairerReqResp(t *testing.T) {
	req := mustHex(t, "03 03 00 64 00 12 85 fa")
	resp := mustHex(t, "03 03 24 2d e0 45 e7 54 8e 45 08 ae c5 45 1a 58 6e 45 2b c2 08 c1 76 32 bc 43 4f b6 c9 c3 53 81 39 c1 2e be 77 3f 7f 83 70")
	p := &Pairer{Wait: 300 * time.Millisecond}
	t0 := time.Unix(0, 0)
	if got := p.Push(req, t0); len(got) != 0 {
		t.Fatalf("hold req: %#v", got)
	}
	got := p.Push(resp, t0.Add(20*time.Millisecond))
	if len(got) != 1 || !bytes.Equal(got[0].Req, req) || !bytes.Equal(got[0].Resp, resp) {
		t.Fatalf("pair %#v", got)
	}
}

func TestPairerRetryRequest(t *testing.T) {
	req := mustHex(t, "06 03 00 64 00 12 85 af")
	p := &Pairer{Wait: 200 * time.Millisecond}
	t0 := time.Unix(0, 0)
	_ = p.Push(req, t0)
	got := p.Push(req, t0.Add(5*time.Second))
	if len(got) != 1 || len(got[0].Resp) != 0 || !bytes.Equal(got[0].Req, req) {
		t.Fatalf("unpaired first req: %#v", got)
	}
}

func TestConsumeRTU(t *testing.T) {
	req := mustHex(t, "08 03 00 63 00 4a 34 ba")
	buf := append([]byte{0x00}, req...)
	frames, rest := ConsumeRTU(buf)
	if len(frames) != 1 || !bytes.Equal(frames[0], req) {
		t.Fatalf("frames=%x rest=%x", frames, rest)
	}
}

func TestConsumeRTUSkipsBadStart(t *testing.T) {
	// ttyS0 console 0x0d plus a real request that arrived in one chunk.
	req := mustHex(t, "0a 03 00 8b 00 0a b4 9c")
	buf := append([]byte{0x07, 0x0d, 0x06}, req...)
	frames, _ := ConsumeRTU(buf)
	if len(frames) != 1 || !bytes.Equal(frames[0], req) {
		t.Fatalf("got %d frames %x", len(frames), frames)
	}
}

func TestReadRTUFrame(t *testing.T) {
	req := mustHex(t, "03 03 00 64 00 12 85 fa")
	r := &chunkReader{chunks: [][]byte{req[:3], req[3:], nil}}
	got, err := ReadRTUFrame(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, req) {
		t.Fatalf("%x", got)
	}
}

type chunkReader struct {
	chunks [][]byte
	i      int
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if c.i >= len(c.chunks) {
		return 0, io.EOF
	}
	ch := c.chunks[c.i]
	c.i++
	if len(ch) == 0 {
		return 0, nil
	}
	n := copy(p, ch)
	return n, nil
}
