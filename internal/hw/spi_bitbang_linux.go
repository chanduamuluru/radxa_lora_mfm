//go:build linux

package hw

import (
	"fmt"
	"time"
)

// BitBangSPI drives SX1278 in SPI mode 0 (CPOL=0, CPHA=0), MSB first.
// Use this on ROCK Pi S0 when the SPI controller node exists but pins are not
// muxed, or when spidev transfers never reach the radio.
type BitBangSPI struct {
	sck, mosi, nss Pin
	miso           Pin
	halfBit        time.Duration
}

func OpenBitBangSPI(sck, mosi, miso, nss string) (*BitBangSPI, error) {
	ck, err := OpenPin(sck, true, false) // idle low
	if err != nil {
		return nil, fmt.Errorf("spi sck: %w", err)
	}
	mo, err := OpenPin(mosi, true, false)
	if err != nil {
		_ = ck.Close()
		return nil, fmt.Errorf("spi mosi: %w", err)
	}
	mi, err := OpenPin(miso, false, false)
	if err != nil {
		_ = ck.Close()
		_ = mo.Close()
		return nil, fmt.Errorf("spi miso: %w", err)
	}
	cs, err := OpenPin(nss, true, true) // idle high
	if err != nil {
		_ = ck.Close()
		_ = mo.Close()
		_ = mi.Close()
		return nil, fmt.Errorf("spi nss: %w", err)
	}
	return &BitBangSPI{
		sck:     ck,
		mosi:    mo,
		miso:    mi,
		nss:     cs,
		halfBit: 10 * time.Microsecond,
	}, nil
}

func (b *BitBangSPI) Transfer(tx []byte) ([]byte, error) {
	if len(tx) == 0 {
		return nil, fmt.Errorf("empty spi transfer")
	}
	if err := b.nss.Set(false); err != nil {
		return nil, err
	}
	rx := make([]byte, len(tx))
	for i, v := range tx {
		n, err := b.xferByte(v)
		if err != nil {
			_ = b.nss.Set(true)
			return nil, err
		}
		rx[i] = n
	}
	if err := b.nss.Set(true); err != nil {
		return nil, err
	}
	return rx, nil
}

func (b *BitBangSPI) xferByte(v byte) (byte, error) {
	var r byte
	for i := 7; i >= 0; i-- {
		if err := b.mosi.Set((v>>uint(i))&1 == 1); err != nil {
			return 0, err
		}
		time.Sleep(b.halfBit)
		if err := b.sck.Set(true); err != nil {
			return 0, err
		}
		high, err := b.miso.Get()
		if err != nil {
			return 0, err
		}
		if high {
			r |= 1 << uint(i)
		}
		time.Sleep(b.halfBit)
		if err := b.sck.Set(false); err != nil {
			return 0, err
		}
	}
	return r, nil
}

func (b *BitBangSPI) Close() error {
	_ = b.nss.Set(true)
	_ = b.sck.Close()
	_ = b.mosi.Close()
	_ = b.miso.Close()
	return b.nss.Close()
}
