package rs485

import (
	"fmt"
	"io"
	"strings"
	"time"

	"go.bug.st/serial"

	"hpcl-solar-mfm/internal/config"
	"hpcl-solar-mfm/internal/hw"
)

type Port struct {
	rw   serial.Port
	de   hw.Pin
	baud int
}

func Open(cfg config.MFMConfig) (*Port, error) {
	mode := &serial.Mode{
		BaudRate: cfg.Baud,
		DataBits: cfg.DataBits,
		StopBits: serial.OneStopBit,
		Parity:   serial.NoParity,
	}
	if cfg.StopBits == 2 {
		mode.StopBits = serial.TwoStopBits
	}
	switch strings.ToUpper(cfg.Parity) {
	case "E", "EVEN":
		mode.Parity = serial.EvenParity
	case "O", "ODD":
		mode.Parity = serial.OddParity
	}
	sp, err := serial.Open(cfg.Port, mode)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", cfg.Port, err)
	}
	if err := sp.SetReadTimeout(50 * time.Millisecond); err != nil {
		_ = sp.Close()
		return nil, err
	}
	de, err := hw.OpenPin(cfg.DEPin, true, false) // receive by default
	if err != nil {
		_ = sp.Close()
		return nil, fmt.Errorf("rs485 DE pin: %w", err)
	}
	return &Port{rw: sp, de: de, baud: cfg.Baud}, nil
}

func (p *Port) Close() error {
	_ = p.de.Close()
	return p.rw.Close()
}

func (p *Port) Write(b []byte) (int, error) {
	if err := p.de.Set(true); err != nil {
		return 0, err
	}
	time.Sleep(time.Millisecond)
	n, err := p.rw.Write(b)
	charBits := 11
	delay := time.Duration(len(b)*charBits) * time.Second / time.Duration(p.baud)
	time.Sleep(delay + 2*time.Millisecond)
	if derr := p.de.Set(false); derr != nil && err == nil {
		err = derr
	}
	return n, err
}

func (p *Port) Read(b []byte) (int, error) {
	return p.rw.Read(b)
}

func (p *Port) Drain() error {
	return p.rw.ResetInputBuffer()
}

func (p *Port) ReadFull(buf []byte, timeout time.Duration) (int, error) {
	deadline := time.Now().Add(timeout)
	n := 0
	for n < len(buf) {
		if time.Now().After(deadline) {
			if n == 0 {
				return 0, io.EOF
			}
			return n, nil
		}
		c, err := p.rw.Read(buf[n:])
		if c > 0 {
			n += c
			continue
		}
		if err != nil && err != io.EOF {
			return n, err
		}
		time.Sleep(2 * time.Millisecond)
	}
	return n, nil
}

var _ io.ReadWriter = (*Port)(nil)
