package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hpcl-solar-mfm/internal/config"
	"hpcl-solar-mfm/internal/lora"
	"hpcl-solar-mfm/internal/packet"
)

func main() {
	cfgPath := flag.String("config", "configs/config.yaml", "path to YAML config")
	timeout := flag.Duration("timeout", 30*time.Second, "receive timeout per listen cycle")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	radio, err := lora.Open(cfg.LoRa)
	if err != nil {
		slog.Error("lora", "err", err)
		os.Exit(1)
	}
	defer radio.Close()
	slog.Info("listening", "freq_hz", cfg.LoRa.FrequencyHz, "sf", cfg.LoRa.SpreadingFactor)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	for {
		select {
		case <-stop:
			return
		default:
		}
		pkt, err := radio.Receive(*timeout)
		if err != nil {
			slog.Warn("rx", "err", err)
			continue
		}
		if ex, err := packet.DecodeExchange(pkt.Payload); err == nil {
			fmt.Printf("%s rssi=%d snr=%.1f\n", ex.String(), pkt.RSSI, pkt.SNR)
			continue
		}
		reading, decErr := packet.Decode(pkt.Payload)
		if decErr != nil {
			fmt.Printf("raw (%d bytes) rssi=%d snr=%.1f: %s\n",
				len(pkt.Payload), pkt.RSSI, pkt.SNR, hex.EncodeToString(pkt.Payload))
			continue
		}
		fmt.Printf("site=%s seq=%d ts=%d rssi=%d snr=%.1f values=%v\n",
			reading.SiteID, reading.Seq, reading.Timestamp, pkt.RSSI, pkt.SNR, reading.Values)
	}
}
