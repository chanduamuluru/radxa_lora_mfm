//go:build linux

package hw

import (
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	spiIOCWrMode        = 0x40016b01
	spiIOCWrBitsPerWord = 0x40016b03
	spiIOCWrMaxSpeedHz  = 0x40046b04
	spiIOCMessage1      = 0x40206b00
)

type spiIOCTransfer struct {
	txBuf       uint64
	rxBuf       uint64
	length      uint32
	speedHz     uint32
	delayUsecs  uint16
	bitsPerWord uint8
	csChange    uint8
	txNBits     uint8
	rxNBits     uint8
	wordDelay   uint8
	pad         uint8
}

type SPI struct {
	f     *os.File
	speed uint32
}

func OpenSPI(path string, speedHz int) (*SPI, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	s := &SPI{f: f, speed: uint32(speedHz)}
	var mode uint8
	var bits uint8 = 8
	spd := uint32(speedHz)
	if err := ioctlPtr(f, spiIOCWrMode, &mode); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("spi mode: %w", err)
	}
	if err := ioctlPtr(f, spiIOCWrBitsPerWord, &bits); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("spi bits: %w", err)
	}
	if err := ioctlPtr(f, spiIOCWrMaxSpeedHz, &spd); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("spi speed: %w", err)
	}
	return s, nil
}

func (s *SPI) Transfer(tx []byte) ([]byte, error) {
	if len(tx) == 0 {
		return nil, fmt.Errorf("empty spi transfer")
	}
	rx := make([]byte, len(tx))
	txPtr, rxPtr := &tx[0], &rx[0]
	tr := spiIOCTransfer{
		txBuf:       uint64(uintptr(unsafe.Pointer(txPtr))),
		rxBuf:       uint64(uintptr(unsafe.Pointer(rxPtr))),
		length:      uint32(len(tx)),
		speedHz:     s.speed,
		bitsPerWord: 8,
	}
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, s.f.Fd(), spiIOCMessage1, uintptr(unsafe.Pointer(&tr)))
	runtime.KeepAlive(tx)
	runtime.KeepAlive(rx)
	if errno != 0 {
		return nil, fmt.Errorf("spi transfer: %v", errno)
	}
	return rx, nil
}

func (s *SPI) Close() error {
	return s.f.Close()
}

func ioctlPtr(f *os.File, req uintptr, ptr any) error {
	var p unsafe.Pointer
	switch v := ptr.(type) {
	case *uint8:
		p = unsafe.Pointer(v)
	case *uint32:
		p = unsafe.Pointer(v)
	default:
		return fmt.Errorf("ioctl type")
	}
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, f.Fd(), req, uintptr(p))
	if errno != 0 {
		return errno
	}
	return nil
}
