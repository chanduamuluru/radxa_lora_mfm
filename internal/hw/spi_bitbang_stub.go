//go:build !linux

package hw

import "fmt"

type BitBangSPI struct{}

func OpenBitBangSPI(sck, mosi, miso, nss string) (*BitBangSPI, error) {
	return nil, fmt.Errorf("gpio spi is only supported on linux")
}

func (b *BitBangSPI) Transfer(tx []byte) ([]byte, error) { return nil, fmt.Errorf("spi stub") }
func (b *BitBangSPI) Close() error                       { return nil }
