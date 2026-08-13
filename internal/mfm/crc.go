package mfm

func crc16(data []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, b := range data {
		crc ^= uint16(b)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}

func appendCRC(frame []byte) []byte {
	c := crc16(frame)
	return append(frame, byte(c), byte(c>>8))
}

func checkCRC(frame []byte) bool {
	if len(frame) < 4 {
		return false
	}
	got := uint16(frame[len(frame)-2]) | uint16(frame[len(frame)-1])<<8
	return got == crc16(frame[:len(frame)-2])
}
