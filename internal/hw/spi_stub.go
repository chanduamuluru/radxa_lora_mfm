//go:build !linux

package hw

import "fmt"

type SPI struct{}

func OpenSPI(path string, speedHz int) (*SPI, error) {
	return nil, fmt.Errorf("spi is only supported on linux (%s)", path)
}

func (s *SPI) Transfer(tx []byte) ([]byte, error) { return nil, fmt.Errorf("spi stub") }
func (s *SPI) Close() error                       { return nil }
