package hw

import "fmt"

// Pin is a single GPIO line used for LoRa RESET/DIO0 or RS485 DE/RE.
type Pin interface {
	Set(high bool) error
	Get() (bool, error)
	Close() error
}

// NopPin is used when a pin is not wired (auto-direction RS485) or in dry-run.
type NopPin struct{}

func (NopPin) Set(bool) error { return nil }
func (NopPin) Get() (bool, error) { return false, nil }
func (NopPin) Close() error       { return nil }

func ParsePinSpec(spec string) (chip string, line int, linuxNum int, err error) {
	if spec == "" {
		return "", 0, 0, fmt.Errorf("empty pin spec")
	}
	var n int
	if _, err := fmt.Sscanf(spec, "gpiochip%d:%d", &n, &line); err == nil {
		return fmt.Sprintf("gpiochip%d", n), line, n*32 + line, nil
	}
	if _, err := fmt.Sscanf(spec, "%d", &linuxNum); err == nil {
		return fmt.Sprintf("gpiochip%d", linuxNum/32), linuxNum % 32, linuxNum, nil
	}
	return "", 0, 0, fmt.Errorf("invalid pin spec %q (use 15 or gpiochip0:15)", spec)
}
