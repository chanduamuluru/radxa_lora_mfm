package mfm

// ValidCRC reports a complete Modbus RTU frame (CRC-16/Modbus).
func ValidCRC(f []byte) bool { return checkCRC(f) }

// IsReadRequest reports a standard Modbus RTU read (FC01–04), 8 bytes + CRC.
func IsReadRequest(f []byte) bool {
	if len(f) != 8 || !checkCRC(f) {
		return false
	}
	fn := f[1]
	return fn == 1 || fn == 2 || fn == 3 || fn == 4
}

// IsReadResponse reports a matching read reply or exception.
func IsReadResponse(f []byte) bool {
	if len(f) < 5 || !checkCRC(f) {
		return false
	}
	if f[1]&0x80 != 0 {
		return len(f) == 5
	}
	fn := f[1]
	if fn != 1 && fn != 2 && fn != 3 && fn != 4 {
		return false
	}
	return len(f) == 5+int(f[2])
}

// ConsumeRTU pulls complete CRC-valid Modbus frames from a byte stream
// the same way samples/usb_rs485_sniff.py does.
func ConsumeRTU(buf []byte) (frames [][]byte, rest []byte) {
	i := 0
	for i <= len(buf)-4 {
		lens := candLens(buf, i)
		matched := false
		for _, L := range lens {
			if L >= 4 && i+L <= len(buf) && checkCRC(buf[i:i+L]) {
				frames = append(frames, append([]byte(nil), buf[i:i+L]...))
				i += L
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		wait := false
		for _, L := range lens {
			if i+L > len(buf) {
				wait = true
				break
			}
		}
		if wait && len(lens) > 0 {
			break
		}
		i++
	}
	return frames, append([]byte(nil), buf[i:]...)
}

func candLens(buf []byte, i int) []int {
	if i+2 >= len(buf) {
		return nil
	}
	fn := buf[i+1]
	switch fn {
	case 3, 4:
		lens := []int{8}
		if buf[i+2]%2 == 0 {
			lens = []int{3 + int(buf[i+2]) + 2, 8}
		}
		return lens
	case 0x83, 0x84:
		return []int{5}
	case 1, 2, 5, 6:
		return []int{8}
	default:
		return nil
	}
}

func FrameMeta(f []byte) (slave, fn byte, addr, count uint16) {
	if len(f) < 2 {
		return 0, 0, 0, 0
	}
	slave, fn = f[0], f[1]&0x7F
	if IsReadRequest(f) {
		addr = uint16(f[2])<<8 | uint16(f[3])
		count = uint16(f[4])<<8 | uint16(f[5])
		return slave, fn, addr, count
	}
	if IsReadResponse(f) && f[1]&0x80 == 0 && len(f) >= 3 {
		count = uint16(f[2]) / 2
	}
	return slave, fn, addr, count
}
