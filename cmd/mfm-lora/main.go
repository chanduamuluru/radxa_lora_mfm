package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"hpcl-solar-mfm/internal/config"
	"hpcl-solar-mfm/internal/lora"
	"hpcl-solar-mfm/internal/mfm"
	"hpcl-solar-mfm/internal/packet"
	"hpcl-solar-mfm/internal/rs485"
)

func main() {
	cfgPath := flag.String("config", "configs/config.yaml", "path to YAML config")
	dryRun := flag.Bool("dry-run", false, "list unique sniff requests and sample LoRa frames (no hardware)")
	once := flag.Bool("once", false, "poll the bus once, then exit")
	loraTest := flag.Bool("lora-test", false, "init SX1278 and send one test packet, then exit")
	sniff := flag.Bool("sniff", false, "listen RS-485 A/B and forward frames over LoRa")
	busTest := flag.Bool("bus-test", false, "print sniffed RS-485 frames only (no LoRa)")
	duration := flag.Duration("duration", 0, "exit after this time (0 = until SIGINT)")
	portOverride := flag.String("port", "", "override mfm.port (e.g. /dev/ttyS0)")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	setupLog(cfg.LogLevel)
	if *portOverride != "" {
		cfg.MFM.Port = *portOverride
	}

	if *loraTest {
		if err := runLoRaTest(cfg); err != nil {
			slog.Error("lora-test", "err", err)
			os.Exit(1)
		}
		return
	}

	mode := cfg.MFM.Mode
	if *sniff || *busTest {
		mode = "sniff"
	}

	if mode == "sniff" && !*dryRun {
		if err := runSniff(cfg, *busTest, *duration); err != nil {
			slog.Error("sniff", "err", err)
			os.Exit(1)
		}
		return
	}

	reqs, err := mfm.RequestsFromConfig(cfg.MFM)
	if err != nil {
		slog.Error("requests", "err", err)
		os.Exit(1)
	}
	slog.Info("loaded unique mfm requests", "count", len(reqs), "sniff", cfg.MFM.SniffFile, "cover", cfg.MFM.CoverSupersets)

	if *dryRun {
		if err := runDry(cfg, reqs); err != nil {
			slog.Error("dry-run", "err", err)
			os.Exit(1)
		}
		return
	}

	if err := runPoll(cfg, reqs, *once); err != nil {
		slog.Error("poll", "err", err)
		os.Exit(1)
	}
}

func runSniff(cfg *config.Config, busOnly bool, duration time.Duration) error {
	port, err := rs485.Open(cfg.MFM)
	if err != nil {
		return err
	}
	defer port.Close()

	var radio *lora.Radio
	if !busOnly {
		radio, err = lora.Open(cfg.LoRa)
		if err != nil {
			return err
		}
		defer radio.Close()
	}

	stop := make(chan struct{})
	var stopOnce sync.Once
	shutdown := func() { stopOnce.Do(func() { close(stop) }) }
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		select {
		case <-sig:
			shutdown()
		case <-stop:
		}
	}()
	if duration > 0 {
		go func() {
			t := time.NewTimer(duration)
			defer t.Stop()
			select {
			case <-t.C:
				shutdown()
			case <-stop:
			}
		}()
	}

	slog.Info("rs485 sniff started",
		"site", cfg.SiteID,
		"uart", cfg.MFM.Port,
		"baud", cfg.MFM.Baud,
		"lora", !busOnly,
		"freq_hz", cfg.LoRa.FrequencyHz,
	)

	pairer := &mfm.Pairer{Wait: 300 * time.Millisecond}
	var seq uint32
	frames, ok, fail := 0, 0, 0
	rawBytes := 0
	tmp := make([]byte, 4096)
	var buf []byte
	for {
		select {
		case <-stop:
			for _, p := range pairer.Flush(time.Now().Add(time.Hour)) {
				_ = forwardPair(cfg, radio, busOnly, &seq, p, &ok, &fail)
			}
			slog.Info("sniff stopped", "uart_bytes", rawBytes, "uart_frames", frames, "lora_ok", ok, "lora_fail", fail)
			return nil
		default:
		}
		n, err := port.Read(tmp)
		now := time.Now()
		if n > 0 {
			rawBytes += n
			show := n
			if show > 24 {
				show = 24
			}
			slog.Debug("uart rx", "n", n, "hex", hex.EncodeToString(tmp[:show]))
			buf = append(buf, tmp[:n]...)
			var got [][]byte
			got, buf = mfm.ConsumeRTU(buf)
			if len(buf) > 100000 {
				buf = buf[len(buf)-8000:]
			}
			for _, raw := range got {
				frames++
				slog.Info("rs485 frame", "n", len(raw), "hex", hex.EncodeToString(raw))
				for _, p := range pairer.Push(raw, now) {
					if ferr := forwardPair(cfg, radio, busOnly, &seq, p, &ok, &fail); ferr != nil {
						slog.Error("forward", "err", ferr)
					}
				}
			}
			continue
		}
		if err != nil {
			select {
			case <-stop:
				continue
			default:
			}
			return err
		}
		for _, p := range pairer.Flush(now) {
			if ferr := forwardPair(cfg, radio, busOnly, &seq, p, &ok, &fail); ferr != nil {
				slog.Error("forward", "err", ferr)
			}
		}
	}
}

func forwardPair(cfg *config.Config, radio *lora.Radio, busOnly bool, seq *uint32, p mfm.Pair, ok, fail *int) error {
	if len(p.Req) == 0 && len(p.Resp) == 0 {
		return nil
	}
	*seq++
	if busOnly || radio == nil {
		slog.Info("bus pair",
			"seq", *seq,
			"slave", p.Slave,
			"addr", p.Addr,
			"cnt", p.Count,
			"req", hex.EncodeToString(p.Req),
			"resp", hex.EncodeToString(p.Resp),
		)
		*ok++
		return nil
	}
	frame, err := packet.EncodeExchange(packet.NewExchange(
		cfg.SiteID, *seq, p.Slave, p.Func, p.Addr, p.Count, p.Req, p.Resp,
	))
	if err != nil {
		*fail++
		return err
	}
	var last error
	for i := 0; i < cfg.LoRa.TxRetry; i++ {
		last = radio.Send(frame)
		if last == nil {
			*ok++
			slog.Info("lora tx",
				"seq", *seq,
				"slave", p.Slave,
				"addr", p.Addr,
				"cnt", p.Count,
				"req", hex.EncodeToString(p.Req),
				"resp", hex.EncodeToString(p.Resp),
				"lora_bytes", len(frame),
			)
			return nil
		}
		slog.Warn("lora tx retry", "attempt", i+1, "err", last, "slave", p.Slave)
		time.Sleep(200 * time.Millisecond)
	}
	*fail++
	return fmt.Errorf("lora tx failed seq=%d: %w", *seq, last)
}

func runPoll(cfg *config.Config, reqs []mfm.Request, once bool) error {
	port, err := rs485.Open(cfg.MFM)
	if err != nil {
		return err
	}
	defer port.Close()

	radio, err := lora.Open(cfg.LoRa)
	if err != nil {
		return err
	}
	defer radio.Close()

	client := mfm.New(port, cfg.MFM.Timeout.Std(), cfg.MFM.Retries, cfg.MFM.Gap.Std(), reqs)
	slog.Info("mfm-lora poll started",
		"site", cfg.SiteID,
		"uart", cfg.MFM.Port,
		"spi", cfg.LoRa.SPIDev,
		"freq_hz", cfg.LoRa.FrequencyHz,
		"interval", cfg.PollInterval.Std(),
		"requests", len(reqs),
	)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	var seq uint32
	poll := func() {
		start := time.Now()
		exchanges := client.PollAll()
		ok, fail := 0, 0
		for _, ex := range exchanges {
			if ex.Err != nil || len(ex.Resp) == 0 {
				fail++
				slog.Error("mfm resp missing",
					"slave", ex.Req.Slave,
					"addr", ex.Req.Addr,
					"cnt", ex.Req.Count,
					"err", ex.Err,
				)
				continue
			}
			p := mfm.Pair{Req: ex.Req.Frame, Resp: ex.Resp, Slave: ex.Req.Slave, Func: ex.Req.Func, Addr: ex.Req.Addr, Count: ex.Req.Count}
			if err := forwardPair(cfg, radio, false, &seq, p, &ok, &fail); err != nil {
				slog.Error("forward", "err", err)
			}
		}
		slog.Info("bus round done", "ok", ok, "fail", fail, "took", time.Since(start))
	}

	poll()
	if once {
		return nil
	}
	for {
		timer := time.NewTimer(cfg.PollInterval.Std())
		select {
		case <-stop:
			timer.Stop()
			slog.Info("shutting down")
			return nil
		case <-timer.C:
			poll()
		}
	}
}

func runLoRaTest(cfg *config.Config) error {
	slog.Info("opening sx1278",
		"spi", cfg.LoRa.SPIDev,
		"sck", cfg.LoRa.SPISCK,
		"mosi", cfg.LoRa.SPIMOSI,
		"miso", cfg.LoRa.SPIMISO,
		"nss", cfg.LoRa.SPINSS,
		"rst", cfg.LoRa.ResetPin,
		"dio0", cfg.LoRa.DIO0Pin,
	)
	radio, err := lora.Open(cfg.LoRa)
	if err != nil {
		return err
	}
	defer radio.Close()
	if err := radio.Send([]byte("HPCL")); err != nil {
		return fmt.Errorf("short tx: %w", err)
	}
	slog.Info("lora short tx ok")
	raw, err := packet.EncodeExchange(packet.NewExchange(
		cfg.SiteID, 1, 3, 3, 100, 18,
		[]byte{0x03, 0x03, 0x00, 0x64, 0x00, 0x12, 0x85, 0xFA},
		[]byte{0x03, 0x03, 0x06, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
	))
	if err != nil {
		return err
	}
	if err := radio.Send(raw); err != nil {
		return fmt.Errorf("full tx: %w", err)
	}
	slog.Info("lora test tx ok", "bytes", len(raw), "freq_hz", cfg.LoRa.FrequencyHz)
	return nil
}

func runDry(cfg *config.Config, reqs []mfm.Request) error {
	fmt.Printf("unique requests: %d (cover_supersets=%v)\n", len(reqs), cfg.MFM.CoverSupersets)
	for i, r := range reqs {
		fmt.Printf("  %2d  slave=%-2d  fc=%02X  addr=%-3d  cnt=%-3d  %s\n",
			i+1, r.Slave, r.Func, r.Addr, r.Count, hex.EncodeToString(r.Frame))
	}
	if len(reqs) == 0 {
		return nil
	}
	r := reqs[0]
	fake := append([]byte{r.Slave, r.Func, byte(r.Count * 2)}, make([]byte, int(r.Count)*2)...)
	fake = append(fake, 0, 0) // dummy crc for size check
	raw, err := packet.EncodeExchange(packet.NewExchange(cfg.SiteID, 1, r.Slave, r.Func, r.Addr, r.Count, r.Frame, fake))
	if err != nil {
		return err
	}
	fmt.Printf("sample LoRa frame for slave %d cnt %d: %d bytes (limit 255)\n", r.Slave, r.Count, len(raw))
	return nil
}

func setupLog(level string) {
	var lv slog.Level
	switch level {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: lv})))
}
