package mfm

import (
	"errors"
	"io"
)

var ErrStopped = errors.New("listen stopped")

// ReadRTUFrame gathers UART bytes until a read returns no data (inter-frame
// idle). The serial port should use a short read timeout (~3.5 character times).
func ReadRTUFrame(r io.Reader, stop <-chan struct{}) ([]byte, error) {
	tmp := make([]byte, 128)
	var buf []byte
	for {
		select {
		case <-stop:
			return nil, ErrStopped
		default:
		}
		n, err := r.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			if len(buf) > 512 {
				buf = buf[:0]
			}
			continue
		}
		if len(buf) > 0 {
			out := append([]byte(nil), buf...)
			return out, nil
		}
		if err == io.EOF {
			return nil, io.EOF
		}
		if err != nil {
			return nil, err
		}
	}
}
