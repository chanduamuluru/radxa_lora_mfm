//go:build linux

package hw

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Minimal GPIO character-device v1 ioctls. See include/uapi/linux/gpio.h
const (
	gpioMaxNameSize   = 32
	gpioHandleMaxLines = 64
	gpioGetLinehandle = 0xc16cb403
	gpioHandleGetLineValues = 0xc040b408
	gpioHandleSetLineValues = 0xc040b409
	gpioLineflagInput  = 1 << 0
	gpioLineflagOutput = 1 << 1
)

type gpioHandleRequest struct {
	lineOffsets     [gpioHandleMaxLines]uint32
	flags           uint32
	defaultValues   [gpioHandleMaxLines]uint8
	consumerLabel   [gpioMaxNameSize]byte
	lines           uint32
	fd              int32
}

type gpioHandleData struct {
	values [gpioHandleMaxLines]uint8
}

type gpiodPin struct {
	chip *os.File
	fd   int
}

func requestGpiodLine(chip *os.File, line int, output bool, initialHigh bool) (Pin, error) {
	var req gpioHandleRequest
	req.lineOffsets[0] = uint32(line)
	req.lines = 1
	copy(req.consumerLabel[:], []byte("mfm-lora"))
	if output {
		req.flags = gpioLineflagOutput
		if initialHigh {
			req.defaultValues[0] = 1
		}
	} else {
		req.flags = gpioLineflagInput
	}
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, chip.Fd(), gpioGetLinehandle, uintptr(unsafe.Pointer(&req)))
	if errno != 0 {
		return nil, fmt.Errorf("GPIO_GET_LINEHANDLE %s line %d: %v", chip.Name(), line, errno)
	}
	return &gpiodPin{chip: chip, fd: int(req.fd)}, nil
}

func (p *gpiodPin) Set(high bool) error {
	var data gpioHandleData
	if high {
		data.values[0] = 1
	}
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(p.fd), gpioHandleSetLineValues, uintptr(unsafe.Pointer(&data)))
	if errno != 0 {
		return fmt.Errorf("set gpio: %v", errno)
	}
	return nil
}

func (p *gpiodPin) Get() (bool, error) {
	var data gpioHandleData
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(p.fd), gpioHandleGetLineValues, uintptr(unsafe.Pointer(&data)))
	if errno != 0 {
		return false, fmt.Errorf("get gpio: %v", errno)
	}
	return data.values[0] != 0, nil
}

func (p *gpiodPin) Close() error {
	_ = unix.Close(p.fd)
	return p.chip.Close()
}
