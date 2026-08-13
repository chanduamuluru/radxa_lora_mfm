package mfm

import "testing"

func TestCRC16KnownVector(t *testing.T) {
	// Slave 1, FC 3, addr 0, qty 2 → CRC bytes C4 0B (Modbus low-byte first)
	frame := []byte{0x01, 0x03, 0x00, 0x00, 0x00, 0x02}
	with := appendCRC(frame)
	if len(with) != 8 || with[6] != 0xC4 || with[7] != 0x0B {
		t.Fatalf("frame=%X want ...C40B", with)
	}
	if !checkCRC(with) {
		t.Fatal("checkCRC failed on valid frame")
	}
}
