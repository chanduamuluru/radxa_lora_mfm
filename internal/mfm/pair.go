package mfm

import "time"

// Pair is one sniffed request and its response (response may be empty).
type Pair struct {
	Req, Resp []byte
	Slave     byte
	Func      byte
	Addr      uint16
	Count     uint16
}

// Pairer matches a master request with the following slave reply on a half-duplex bus.
type Pairer struct {
	Wait    time.Duration
	pending []byte
	since   time.Time
}

func (p *Pairer) Push(frame []byte, now time.Time) []Pair {
	var out []Pair
	if p.Wait <= 0 {
		p.Wait = 200 * time.Millisecond
	}
	if len(p.pending) > 0 && now.Sub(p.since) >= p.Wait {
		out = append(out, unpaired(p.pending))
		p.pending = nil
	}
	if IsReadRequest(frame) {
		if len(p.pending) > 0 {
			out = append(out, unpaired(p.pending))
		}
		p.pending = append([]byte(nil), frame...)
		p.since = now
		return out
	}
	if IsReadResponse(frame) && len(p.pending) > 0 && p.pending[0] == frame[0] {
		meta := Request{}
		if r, err := RequestFromFrame(p.pending); err == nil {
			meta = r
		} else {
			s, fn, addr, cnt := FrameMeta(p.pending)
			meta = Request{Slave: s, Func: fn, Addr: addr, Count: cnt, Frame: p.pending}
		}
		out = append(out, Pair{
			Req:   append([]byte(nil), p.pending...),
			Resp:  append([]byte(nil), frame...),
			Slave: meta.Slave,
			Func:  meta.Func,
			Addr:  meta.Addr,
			Count: meta.Count,
		})
		p.pending = nil
		return out
	}
	s, fn, addr, cnt := FrameMeta(frame)
	out = append(out, Pair{
		Req:   nil,
		Resp:  append([]byte(nil), frame...),
		Slave: s,
		Func:  fn,
		Addr:  addr,
		Count: cnt,
	})
	return out
}

func (p *Pairer) Flush(now time.Time) []Pair {
	if len(p.pending) == 0 {
		return nil
	}
	if p.Wait > 0 && now.Sub(p.since) < p.Wait {
		return nil
	}
	out := []Pair{unpaired(p.pending)}
	p.pending = nil
	return out
}

func unpaired(req []byte) Pair {
	s, fn, addr, cnt := FrameMeta(req)
	return Pair{Req: append([]byte(nil), req...), Slave: s, Func: fn, Addr: addr, Count: cnt}
}
