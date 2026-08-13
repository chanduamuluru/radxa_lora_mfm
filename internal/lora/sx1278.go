package lora

import (
	"fmt"
	"strings"
	"time"

	"hpcl-solar-mfm/internal/config"
	"hpcl-solar-mfm/internal/hw"
)

const (
	regFifo           = 0x00
	regOpMode         = 0x01
	regFrfMSB         = 0x06
	regFrfMid         = 0x07
	regFrfLSB         = 0x08
	regPaConfig       = 0x09
	regOcp            = 0x0B
	regLna            = 0x0C
	regFifoAddrPtr    = 0x0D
	regFifoTxBase     = 0x0E
	regFifoRxBase     = 0x0F
	regFifoRxCurrent  = 0x10
	regIrqFlags       = 0x12
	regRxNbBytes      = 0x13
	regPktSNR         = 0x19
	regPktRSSI        = 0x1A
	regModemConfig1   = 0x1D
	regModemConfig2   = 0x1E
	regPreambleMSB    = 0x20
	regPreambleLSB    = 0x21
	regPayloadLength  = 0x22
	regModemConfig3   = 0x26
	regSyncWord       = 0x39
	regDioMapping1    = 0x40
	regVersion        = 0x42
	regPaDac          = 0x4D

	modeLongRange = 0x80
	modeSleep     = 0x00
	modeStdby     = 0x01
	modeTx        = 0x03
	modeRxCont    = 0x05

	irqTxDone = 0x08
	irqRxDone = 0x40
	irqRxTimeout = 0x80
	irqPayloadCrcError = 0x20

	paBoost = 0x80
	fxOsc   = 32_000_000.0
)

type Radio struct {
	spi   hw.SPIBus
	reset hw.Pin
	dio0  hw.Pin
	cfg   config.LoRaConfig
}

func openBus(cfg config.LoRaConfig) (hw.SPIBus, error) {
	dev := strings.ToLower(strings.TrimSpace(cfg.SPIDev))
	if dev == "" || dev == "gpio" || dev == "bitbang" {
		return hw.OpenBitBangSPI(cfg.SPISCK, cfg.SPIMOSI, cfg.SPIMISO, cfg.SPINSS)
	}
	return hw.OpenSPI(cfg.SPIDev, cfg.SPISpeedHz)
}

func Open(cfg config.LoRaConfig) (*Radio, error) {
	spi, err := openBus(cfg)
	if err != nil {
		return nil, err
	}
	rst, err := hw.OpenPin(cfg.ResetPin, true, true)
	if err != nil {
		_ = spi.Close()
		return nil, fmt.Errorf("lora reset pin: %w", err)
	}
	dio0, err := hw.OpenPin(cfg.DIO0Pin, false, false)
	if err != nil {
		_ = rst.Close()
		_ = spi.Close()
		return nil, fmt.Errorf("lora dio0 pin: %w", err)
	}
	r := &Radio{spi: spi, reset: rst, dio0: dio0, cfg: cfg}
	if err := r.init(); err != nil {
		_ = r.Close()
		return nil, err
	}
	return r, nil
}

func (r *Radio) Close() error {
	if r.reset != nil {
		_ = r.reset.Close()
	}
	if r.dio0 != nil {
		_ = r.dio0.Close()
	}
	if r.spi != nil {
		return r.spi.Close()
	}
	return nil
}

func (r *Radio) init() error {
	if err := r.hardwareReset(); err != nil {
		return err
	}
	ver, err := r.read(regVersion)
	if err != nil {
		return err
	}
	if ver != 0x12 {
		return fmt.Errorf("sx1278 version 0x%02X (want 0x12) — check SPI wiring, 3.3V, and NSS", ver)
	}
	if err := r.setMode(modeSleep); err != nil {
		return err
	}
	time.Sleep(10 * time.Millisecond)
	if err := r.write(regOpMode, modeLongRange|modeSleep); err != nil {
		return err
	}
	time.Sleep(10 * time.Millisecond)

	if err := r.setFrequency(r.cfg.FrequencyHz); err != nil {
		return err
	}
	if err := r.write(regFifoTxBase, 0x00); err != nil {
		return err
	}
	if err := r.write(regFifoRxBase, 0x00); err != nil {
		return err
	}
	if err := r.write(regLna, 0x23); err != nil { // LNA gain max + boost
		return err
	}
	if err := r.setModem(); err != nil {
		return err
	}
	if err := r.setTxPower(r.cfg.TxPowerDBm); err != nil {
		return err
	}
	sync := r.cfg.SyncWord
	if sync == 0 {
		sync = 0x12
	}
	if err := r.write(regSyncWord, sync); err != nil {
		return err
	}
	pre := r.cfg.PreambleLength
	if pre == 0 {
		pre = 8
	}
	if err := r.write(regPreambleMSB, byte(pre>>8)); err != nil {
		return err
	}
	if err := r.write(regPreambleLSB, byte(pre)); err != nil {
		return err
	}
	if err := r.setMode(modeStdby); err != nil {
		return err
	}
	op, err := r.read(regOpMode)
	if err != nil {
		return err
	}
	if op&modeLongRange == 0 {
		return fmt.Errorf("sx1278 not in LoRa mode after init (opmode 0x%02X)", op)
	}
	return nil
}

func (r *Radio) hardwareReset() error {
	_ = r.reset.Set(true)
	time.Sleep(10 * time.Millisecond)
	_ = r.reset.Set(false)
	time.Sleep(10 * time.Millisecond)
	_ = r.reset.Set(true)
	time.Sleep(10 * time.Millisecond)
	return nil
}

func (r *Radio) setFrequency(hz uint32) error {
	frf := uint64(hz) * (1 << 19) / uint64(fxOsc)
	if err := r.write(regFrfMSB, byte(frf>>16)); err != nil {
		return err
	}
	if err := r.write(regFrfMid, byte(frf>>8)); err != nil {
		return err
	}
	return r.write(regFrfLSB, byte(frf))
}

func (r *Radio) setModem() error {
	bw := bwBits(r.cfg.BandwidthHz)
	cr := r.cfg.CodingRate - 4 // 5..8 -> 1..4
	if cr < 1 {
		cr = 1
	}
	cfg1 := (bw << 4) | (cr << 1) // explicit header
	sf := r.cfg.SpreadingFactor
	cfg2 := (sf << 4) | 0x04 // CRC on
	ldro := byte(0)
	if sf >= 11 && r.cfg.BandwidthHz <= 125_000 {
		ldro = 0x08
	}
	cfg3 := ldro | 0x04 // AGC auto on
	if err := r.write(regModemConfig1, cfg1); err != nil {
		return err
	}
	if err := r.write(regModemConfig2, cfg2); err != nil {
		return err
	}
	return r.write(regModemConfig3, cfg3)
}

func bwBits(hz uint32) byte {
	switch hz {
	case 7_800:
		return 0
	case 10_400:
		return 1
	case 15_600:
		return 2
	case 20_800:
		return 3
	case 31_250:
		return 4
	case 41_700:
		return 5
	case 62_500:
		return 6
	case 250_000:
		return 8
	case 500_000:
		return 9
	default:
		return 7 // 125 kHz
	}
}

func (r *Radio) setTxPower(dbm int) error {
	if dbm < 2 {
		dbm = 2
	}
	if dbm > 20 {
		dbm = 20
	}
	if dbm > 17 {
		if err := r.write(regPaDac, 0x87); err != nil {
			return err
		}
		if err := r.write(regOcp, 0x3B); err != nil { // OCP 240 mA
			return err
		}
		return r.write(regPaConfig, paBoost|0x0F)
	}
	if err := r.write(regPaDac, 0x84); err != nil {
		return err
	}
	if err := r.write(regOcp, 0x2B); err != nil { // OCP 100 mA
		return err
	}
	return r.write(regPaConfig, paBoost|byte(dbm-2))
}

func (r *Radio) setMode(mode byte) error {
	want := modeLongRange | mode
	cur, err := r.read(regOpMode)
	if err != nil {
		return err
	}
	if cur&modeLongRange == 0 {
		// LongRangeMode can only be changed from sleep.
		if err := r.write(regOpMode, modeSleep); err != nil {
			return err
		}
		time.Sleep(time.Millisecond)
		if err := r.write(regOpMode, modeLongRange|modeSleep); err != nil {
			return err
		}
		time.Sleep(time.Millisecond)
	}
	if err := r.write(regOpMode, want); err != nil {
		return err
	}
	time.Sleep(time.Millisecond)
	got, err := r.read(regOpMode)
	if err != nil {
		return err
	}
	if got&0x87 != want&0x87 {
		return fmt.Errorf("opmode write 0x%02X readback 0x%02X", want, got)
	}
	return nil
}

func (r *Radio) Send(payload []byte) error {
	if len(payload) == 0 {
		return fmt.Errorf("empty payload")
	}
	if len(payload) > 255 {
		return fmt.Errorf("payload %d > 255", len(payload))
	}
	if err := r.setMode(modeStdby); err != nil {
		return err
	}
	if err := r.write(regFifoAddrPtr, 0x00); err != nil {
		return err
	}
	if err := r.write(regPayloadLength, byte(len(payload))); err != nil {
		return err
	}
	if err := r.writeBurst(regFifo, payload); err != nil {
		return err
	}
	if err := r.write(regIrqFlags, 0xFF); err != nil {
		return err
	}
	if err := r.write(regDioMapping1, 0x40); err != nil { // DIO0 = TxDone
		return err
	}
	if err := r.setMode(modeTx); err != nil {
		return err
	}
	time.Sleep(2 * time.Millisecond)
	deadline := time.Now().Add(8 * time.Second)
	var lastFlags, lastMode byte
	for time.Now().Before(deadline) {
		flags, err := r.read(regIrqFlags)
		if err != nil {
			return err
		}
		lastFlags = flags
		if flags&irqTxDone != 0 {
			_ = r.write(regIrqFlags, 0xFF)
			return r.setMode(modeStdby)
		}
		if r.dio0 != nil {
			if high, err := r.dio0.Get(); err == nil && high {
				_ = r.write(regIrqFlags, 0xFF)
				return r.setMode(modeStdby)
			}
		}
		lastMode, _ = r.read(regOpMode)
		time.Sleep(5 * time.Millisecond)
	}
	ver, _ := r.read(regVersion)
	_ = r.setMode(modeStdby)
	return fmt.Errorf("lora tx timeout irq=0x%02X opmode=0x%02X ver=0x%02X", lastFlags, lastMode, ver)
}

type RxPacket struct {
	Payload []byte
	RSSI    int
	SNR     float64
}

func (r *Radio) Receive(timeout time.Duration) (*RxPacket, error) {
	if err := r.setMode(modeStdby); err != nil {
		return nil, err
	}
	if err := r.write(regFifoAddrPtr, 0x00); err != nil {
		return nil, err
	}
	if err := r.write(regIrqFlags, 0xFF); err != nil {
		return nil, err
	}
	if err := r.write(regDioMapping1, 0x00); err != nil { // DIO0 = RxDone
		return nil, err
	}
	if err := r.setMode(modeRxCont); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		flags, err := r.read(regIrqFlags)
		if err != nil {
			return nil, err
		}
		if flags&irqPayloadCrcError != 0 {
			_ = r.write(regIrqFlags, 0xFF)
			continue
		}
		if flags&irqRxDone != 0 {
			n, err := r.read(regRxNbBytes)
			if err != nil {
				return nil, err
			}
			cur, err := r.read(regFifoRxCurrent)
			if err != nil {
				return nil, err
			}
			if err := r.write(regFifoAddrPtr, cur); err != nil {
				return nil, err
			}
			data, err := r.readBurst(regFifo, int(n))
			if err != nil {
				return nil, err
			}
			snrReg, _ := r.read(regPktSNR)
			rssiReg, _ := r.read(regPktRSSI)
			snr := float64(int8(snrReg)) / 4.0
			rssi := int(rssiReg) - 164
			if snr < 0 {
				rssi = rssi + int(snr)
			}
			_ = r.write(regIrqFlags, 0xFF)
			_ = r.setMode(modeStdby)
			return &RxPacket{Payload: data, RSSI: rssi, SNR: snr}, nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = r.setMode(modeStdby)
	return nil, fmt.Errorf("lora rx timeout")
}

func (r *Radio) write(addr, val byte) error {
	_, err := r.spi.Transfer([]byte{addr | 0x80, val})
	return err
}

func (r *Radio) read(addr byte) (byte, error) {
	rx, err := r.spi.Transfer([]byte{addr & 0x7F, 0x00})
	if err != nil {
		return 0, err
	}
	return rx[1], nil
}

func (r *Radio) writeBurst(addr byte, data []byte) error {
	tx := make([]byte, 1+len(data))
	tx[0] = addr | 0x80
	copy(tx[1:], data)
	_, err := r.spi.Transfer(tx)
	return err
}

func (r *Radio) readBurst(addr byte, n int) ([]byte, error) {
	tx := make([]byte, 1+n)
	tx[0] = addr & 0x7F
	rx, err := r.spi.Transfer(tx)
	if err != nil {
		return nil, err
	}
	out := make([]byte, n)
	copy(out, rx[1:])
	return out, nil
}

func airtime(nbytes int, cfg config.LoRaConfig) time.Duration {
	sf := int(cfg.SpreadingFactor)
	if sf < 6 {
		sf = 7
	}
	// Generous upper bound: SF12/125kHz/255 bytes is well under 4s.
	return time.Duration((20*sf*(nbytes/16+2))+500) * time.Millisecond
}
