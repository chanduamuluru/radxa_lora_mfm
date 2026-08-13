//go:build linux

package hw

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// OpenPin opens a GPIO as output (or input). Spec is a Linux GPIO number
// ("15") or a gpiod spec ("gpiochip0:15").
func OpenPin(spec string, output bool, initialHigh bool) (Pin, error) {
	if spec == "" {
		return NopPin{}, nil
	}
	chip, line, linuxNum, err := ParsePinSpec(spec)
	if err != nil {
		return nil, err
	}

	if _, err := os.Stat("/dev/" + chip); err == nil {
		if p, err := openGpiod(chip, line, output, initialHigh); err == nil {
			return p, nil
		}
	}
	return openSysfs(linuxNum, output, initialHigh)
}

type sysfsPin struct {
	n       int
	value   *os.File
	exported bool
}

func openSysfs(n int, output bool, initialHigh bool) (Pin, error) {
	dir := filepath.Join("/sys/class/gpio", fmt.Sprintf("gpio%d", n))
	exported := false
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if err := os.WriteFile("/sys/class/gpio/export", []byte(strconv.Itoa(n)), 0644); err != nil {
			return nil, fmt.Errorf("gpio export %d: %w (need root or gpio group)", n, err)
		}
		exported = true
		deadline := time.Now().Add(500 * time.Millisecond)
		for {
			if _, err := os.Stat(filepath.Join(dir, "value")); err == nil {
				break
			}
			if time.Now().After(deadline) {
				return nil, fmt.Errorf("gpio%d did not appear after export", n)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	dirName := "in"
	if output {
		dirName = "out"
	}
	if err := os.WriteFile(filepath.Join(dir, "direction"), []byte(dirName), 0644); err != nil {
		return nil, fmt.Errorf("gpio%d direction: %w", n, err)
	}
	flag := os.O_RDWR
	if !output {
		flag = os.O_RDONLY
	}
	f, err := os.OpenFile(filepath.Join(dir, "value"), flag, 0)
	if err != nil {
		return nil, fmt.Errorf("gpio%d value: %w", n, err)
	}
	p := &sysfsPin{n: n, value: f, exported: exported}
	if output {
		if err := p.Set(initialHigh); err != nil {
			_ = p.Close()
			return nil, err
		}
	}
	return p, nil
}

func (p *sysfsPin) Set(high bool) error {
	b := []byte{'0', '\n'}
	if high {
		b[0] = '1'
	}
	if _, err := p.value.Seek(0, 0); err != nil {
		return err
	}
	_, err := p.value.Write(b)
	return err
}

func (p *sysfsPin) Get() (bool, error) {
	if _, err := p.value.Seek(0, 0); err != nil {
		return false, err
	}
	var buf [8]byte
	n, err := p.value.Read(buf[:])
	if err != nil {
		return false, err
	}
	s := strings.TrimSpace(string(buf[:n]))
	return s == "1", nil
}

func (p *sysfsPin) Close() error {
	_ = p.value.Close()
	if p.exported {
		_ = os.WriteFile("/sys/class/gpio/unexport", []byte(strconv.Itoa(p.n)), 0644)
	}
	return nil
}

// openGpiod talks to /dev/gpiochipN using the GPIO character-device ioctl
// (Linux 4.8+). Kept dependency-free so the binary runs on stock ROCK Pi S0 images.
func openGpiod(chip string, line int, output bool, initialHigh bool) (Pin, error) {
	f, err := os.OpenFile("/dev/"+chip, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	p, err := requestGpiodLine(f, line, output, initialHigh)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return p, nil
}
