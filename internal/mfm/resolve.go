package mfm

import (
	"fmt"

	"hpcl-solar-mfm/internal/config"
)

func RequestsFromConfig(cfg config.MFMConfig) ([]Request, error) {
	if cfg.SniffFile != "" {
		all, err := LoadSniffRequests(cfg.SniffFile)
		if err == nil {
			if cfg.CoverSupersets {
				return Covering(all), nil
			}
			return Unique(all), nil
		}
		if len(cfg.Requests) == 0 && len(cfg.Blocks) == 0 {
			return nil, err
		}
	}
	if len(cfg.Requests) > 0 {
		out := make([]Request, 0, len(cfg.Requests))
		for i, h := range cfg.Requests {
			frame, err := ParseHexFrame(h)
			if err != nil {
				return nil, fmt.Errorf("requests[%d]: %w", i, err)
			}
			req, err := RequestFromFrame(frame)
			if err != nil {
				return nil, fmt.Errorf("requests[%d]: %w", i, err)
			}
			out = append(out, req)
		}
		if cfg.CoverSupersets {
			return Covering(out), nil
		}
		return Unique(out), nil
	}
	if len(cfg.Blocks) == 0 {
		return nil, fmt.Errorf("no sniff_file, requests, or blocks")
	}
	slave := cfg.SlaveID
	if slave == 0 {
		slave = 1
	}
	out := make([]Request, 0, len(cfg.Blocks))
	for _, b := range cfg.Blocks {
		frame := []byte{
			slave,
			byte(b.Function),
			byte(b.Address >> 8), byte(b.Address),
			byte(b.Count >> 8), byte(b.Count),
		}
		req, err := RequestFromFrame(appendCRC(frame))
		if err != nil {
			return nil, err
		}
		out = append(out, req)
	}
	return Unique(out), nil
}
