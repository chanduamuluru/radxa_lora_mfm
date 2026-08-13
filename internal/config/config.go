package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Duration time.Duration

func (d *Duration) UnmarshalYAML(value *yaml.Node) error {
	var s string
	if err := value.Decode(&s); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", s, err)
	}
	*d = Duration(parsed)
	return nil
}

func (d Duration) Std() time.Duration { return time.Duration(d) }

type Config struct {
	SiteID       string    `yaml:"site_id"`
	PollInterval Duration  `yaml:"poll_interval"`
	LogLevel     string    `yaml:"log_level"`
	MFM          MFMConfig `yaml:"mfm"`
	LoRa         LoRaConfig `yaml:"lora"`
}

type MFMConfig struct {
	Port     string   `yaml:"port"`
	Baud     int      `yaml:"baud"`
	DataBits int      `yaml:"data_bits"`
	Parity   string   `yaml:"parity"` // N, E, O
	StopBits int      `yaml:"stop_bits"`
	SlaveID  byte     `yaml:"slave_id"`
	Timeout  Duration `yaml:"timeout"`
	Retries  int      `yaml:"retries"`
	Gap      Duration `yaml:"gap"`
	// Mode is "sniff" (listen A/B only, never master-TX) or "poll" (query meters).
	Mode string `yaml:"mode"`
	// DEPin controls MAX3485 DE/RE. Empty for auto-direction RS485 adapters.
	// Accepts Linux GPIO number ("15") or "gpiochip0:15". Keep low in sniff mode.
	DEPin string `yaml:"de_pin"`
	// SniffFile is the USB sniffer CSV. Unique req frames are loaded from it.
	SniffFile      string   `yaml:"sniff_file"`
	CoverSupersets bool     `yaml:"cover_supersets"`
	Requests       []string `yaml:"requests"` // fallback hex frames if sniff_file is missing
	Blocks         []Block  `yaml:"blocks"`
}

type Block struct {
	Name     string  `yaml:"name"`
	Function int     `yaml:"function"` // 3 = holding, 4 = input
	Address  uint16  `yaml:"address"`
	Count    uint16  `yaml:"count"`
	Values   []Value `yaml:"values"`
}

type Value struct {
	Name      string  `yaml:"name"`
	Offset    uint16  `yaml:"offset"` // register offset inside the block
	Type      string  `yaml:"type"`   // float32, uint16, int16, uint32, int32
	Scale     float64 `yaml:"scale"`
	ByteOrder string  `yaml:"byte_order"` // ABCD (default), DCBA, BADC, CDAB
}

type LoRaConfig struct {
	// SPIDev is /dev/spidev2.0, or "gpio" to bit-bang MOSI/MISO/SCK/NSS.
	SPIDev     string `yaml:"spi_dev"`
	SPISpeedHz int    `yaml:"spi_speed_hz"`
	SPISCK     string `yaml:"spi_sck"`
	SPIMOSI    string `yaml:"spi_mosi"`
	SPIMISO    string `yaml:"spi_miso"`
	SPINSS     string `yaml:"spi_nss"`
	ResetPin   string `yaml:"reset_pin"`
	DIO0Pin    string `yaml:"dio0_pin"`
	FrequencyHz      uint32 `yaml:"frequency_hz"`
	SpreadingFactor  uint8  `yaml:"spreading_factor"`
	BandwidthHz      uint32 `yaml:"bandwidth_hz"`
	CodingRate       uint8  `yaml:"coding_rate"` // 5..8 means 4/5 .. 4/8
	TxPowerDBm       int    `yaml:"tx_power_dbm"`
	SyncWord         byte   `yaml:"sync_word"`
	PreambleLength   uint16 `yaml:"preamble_length"`
	Payload          string `yaml:"payload"` // json or binary
	TxRetry          int    `yaml:"tx_retry"`
}

func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	cfg := Default()
	if err := yaml.Unmarshal(raw, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func Default() *Config {
	return &Config{
		SiteID:       "HPCL-01",
		PollInterval: Duration(30 * time.Second),
		LogLevel:     "info",
		MFM: MFMConfig{
			Port:     "/dev/ttyS0",
			Baud:     9600,
			DataBits: 8,
			Parity:   "N",
			StopBits: 1,
			SlaveID:  0,
			Timeout:  Duration(2 * time.Second),
			Retries:  2,
			Gap:      Duration(50 * time.Millisecond),
			Mode:     "sniff",
			DEPin:    "", // auto-direction TTL RS-485 on pins 8/10
			SniffFile: "samples/usb_sniff_COM20_id8_20260813_115307.csv",
			CoverSupersets: false,
		},
		LoRa: LoRaConfig{
			SPIDev:          "gpio",
			SPISpeedHz:      500_000,
			SPISCK:          "gpiochip1:24", // PIN_23
			SPIMOSI:         "gpiochip1:23", // PIN_19
			SPIMISO:         "gpiochip1:22", // PIN_21
			SPINSS:          "gpiochip1:25", // PIN_24
			ResetPin:        "gpiochip2:3",  // PIN_13
			DIO0Pin:         "gpiochip2:15", // PIN_18
			FrequencyHz:     433_000_000,
			SpreadingFactor: 7,
			BandwidthHz:     125_000,
			CodingRate:      5,
			TxPowerDBm:      17,
			SyncWord:        0x12,
			PreambleLength:  8,
			Payload:         "raw",
			TxRetry:         3,
		},
	}
}

func (c *Config) Validate() error {
	if c.SiteID == "" {
		return fmt.Errorf("site_id is required")
	}
	if c.PollInterval.Std() < time.Second {
		c.PollInterval = Duration(time.Second)
	}
	if c.MFM.Baud <= 0 {
		c.MFM.Baud = 9600
	}
	if c.MFM.DataBits == 0 {
		c.MFM.DataBits = 8
	}
	if c.MFM.StopBits == 0 {
		c.MFM.StopBits = 1
	}
	if c.MFM.Retries < 1 {
		c.MFM.Retries = 1
	}
	if c.LoRa.SPISpeedHz <= 0 {
		c.LoRa.SPISpeedHz = 8_000_000
	}
	if c.LoRa.FrequencyHz == 0 {
		c.LoRa.FrequencyHz = 433_000_000
	}
	if c.LoRa.SpreadingFactor < 6 || c.LoRa.SpreadingFactor > 12 {
		return fmt.Errorf("spreading_factor must be 6..12")
	}
	if c.LoRa.CodingRate < 5 || c.LoRa.CodingRate > 8 {
		return fmt.Errorf("coding_rate must be 5..8 (4/5 .. 4/8)")
	}
	if c.LoRa.TxRetry < 1 {
		c.LoRa.TxRetry = 1
	}
	if c.LoRa.Payload == "" {
		c.LoRa.Payload = "raw"
	}
	if c.LoRa.Payload != "json" && c.LoRa.Payload != "binary" && c.LoRa.Payload != "raw" {
		return fmt.Errorf("lora.payload must be json, binary or raw")
	}
	c.MFM.Mode = strings.ToLower(strings.TrimSpace(c.MFM.Mode))
	if c.MFM.Mode == "" {
		c.MFM.Mode = "sniff"
	}
	if c.MFM.Mode != "sniff" && c.MFM.Mode != "poll" {
		return fmt.Errorf("mfm.mode must be sniff or poll")
	}
	if c.MFM.Mode == "poll" && c.MFM.SniffFile == "" && len(c.MFM.Requests) == 0 && len(c.MFM.Blocks) == 0 {
		return fmt.Errorf("poll mode needs mfm.sniff_file, mfm.requests, or mfm.blocks")
	}
	for i, b := range c.MFM.Blocks {
		if b.Function != 3 && b.Function != 4 {
			return fmt.Errorf("mfm.blocks[%d]: function must be 3 or 4", i)
		}
		if b.Count == 0 {
			return fmt.Errorf("mfm.blocks[%d]: count is required", i)
		}
	}
	return nil
}
