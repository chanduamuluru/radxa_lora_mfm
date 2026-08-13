//go:build !linux

package hw

import "fmt"

func OpenPin(spec string, output bool, initialHigh bool) (Pin, error) {
	if spec == "" {
		return NopPin{}, nil
	}
	return nil, fmt.Errorf("gpio is only supported on linux (pin %s)", spec)
}
