package mfm

import (
	"fmt"
	"io"
	"time"
)

type Exchange struct {
	Req  Request
	Resp []byte // full RTU response including CRC
	Err  error
}

type Client struct {
	rw      io.ReadWriter
	timeout time.Duration
	retries int
	gap     time.Duration
	reqs []Request
}

func New(rw io.ReadWriter, timeout time.Duration, retries int, gap time.Duration, reqs []Request) *Client {
	if retries < 1 {
		retries = 1
	}
	return &Client{
		rw:      rw,
		timeout: timeout,
		retries: retries,
		gap:     gap,
		reqs:    reqs,
	}
}

func (c *Client) Requests() []Request { return c.reqs }

// PollAll sends every unique request and returns every response (or error) in order.
// A failed slave does not skip the rest of the bus.
func (c *Client) PollAll() []Exchange {
	out := make([]Exchange, 0, len(c.reqs))
	for _, req := range c.reqs {
		ex := Exchange{Req: req}
		var last error
		for attempt := 0; attempt < c.retries; attempt++ {
			resp, err := c.transact(req)
			if err == nil {
				ex.Resp = resp
				last = nil
				break
			}
			last = err
			time.Sleep(20 * time.Millisecond)
		}
		ex.Err = last
		out = append(out, ex)
		if c.gap > 0 {
			time.Sleep(c.gap)
		}
	}
	return out
}

func (c *Client) transact(req Request) ([]byte, error) {
	if d, ok := c.rw.(interface{ Drain() error }); ok {
		_ = d.Drain()
	}
	if _, err := c.rw.Write(req.Frame); err != nil {
		return nil, fmt.Errorf("write slave %d: %w", req.Slave, err)
	}
	hdr := make([]byte, 3)
	if err := readExact(c.rw, hdr, c.timeout); err != nil {
		return nil, fmt.Errorf("slave %d header: %w", req.Slave, err)
	}
	if hdr[0] != req.Slave {
		return nil, fmt.Errorf("slave %d: got id 0x%02X", req.Slave, hdr[0])
	}
	if hdr[1]&0x80 != 0 {
		rest := make([]byte, 3)
		if err := readExact(c.rw, rest, c.timeout); err != nil {
			return nil, fmt.Errorf("slave %d exception body: %w", req.Slave, err)
		}
		frame := append(append([]byte{}, hdr...), rest...)
		if !checkCRC(frame) {
			return frame, fmt.Errorf("slave %d exception crc", req.Slave)
		}
		return frame, fmt.Errorf("slave %d modbus exception 0x%02X", req.Slave, rest[0])
	}
	if hdr[1] != req.Func {
		return nil, fmt.Errorf("slave %d func 0x%02X want 0x%02X", req.Slave, hdr[1], req.Func)
	}
	n := int(hdr[2])
	if n <= 0 || n > 250 {
		return nil, fmt.Errorf("slave %d bad byte count %d", req.Slave, n)
	}
	rest := make([]byte, n+2)
	if err := readExact(c.rw, rest, c.timeout); err != nil {
		return nil, fmt.Errorf("slave %d data: %w", req.Slave, err)
	}
	frame := append(hdr, rest...)
	if !checkCRC(frame) {
		return nil, fmt.Errorf("slave %d bad crc", req.Slave)
	}
	return frame, nil
}

func readExact(r io.Reader, buf []byte, timeout time.Duration) error {
	if rf, ok := r.(interface {
		ReadFull([]byte, time.Duration) (int, error)
	}); ok {
		n, err := rf.ReadFull(buf, timeout)
		if n == len(buf) {
			return nil
		}
		if err != nil {
			return err
		}
		return fmt.Errorf("short read %d/%d", n, len(buf))
	}
	deadline := time.Now().Add(timeout)
	n := 0
	for n < len(buf) {
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout after %d/%d bytes", n, len(buf))
		}
		c, err := r.Read(buf[n:])
		if c > 0 {
			n += c
			continue
		}
		if err != nil && err != io.EOF {
			return err
		}
		time.Sleep(2 * time.Millisecond)
	}
	return nil
}
