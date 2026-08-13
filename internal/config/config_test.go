package config

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLoadExample(t *testing.T) {
	path := filepath.Join("..", "..", "configs", "config.yaml")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SiteID != "HPCL-01" {
		t.Fatalf("site %s", cfg.SiteID)
	}
	if cfg.PollInterval.Std() != 20*time.Second {
		t.Fatalf("poll %s", cfg.PollInterval.Std())
	}
	if cfg.MFM.SniffFile == "" {
		t.Fatal("sniff_file missing")
	}
	if cfg.LoRa.Payload != "raw" || cfg.LoRa.FrequencyHz != 433_000_000 {
		t.Fatalf("unexpected lora %#v", cfg.LoRa)
	}
	if cfg.MFM.Retries != 2 {
		t.Fatalf("retries %d", cfg.MFM.Retries)
	}
	if cfg.MFM.Mode != "sniff" {
		t.Fatalf("mode %s", cfg.MFM.Mode)
	}
}
