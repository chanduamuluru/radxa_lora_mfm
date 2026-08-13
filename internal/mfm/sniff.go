package mfm

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strings"
)

// LoadSniffRequests reads the USB sniffer CSV and returns every request frame
// in capture order (duplicates included). Use Unique or Covering afterwards.
func LoadSniffRequests(path string) ([]Request, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open sniff %s: %w", path, err)
	}
	defer f.Close()
	return parseSniff(f)
}

func parseSniff(r io.Reader) ([]Request, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("sniff header: %w", err)
	}
	kindCol, hexCol := -1, -1
	for i, h := range header {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "kind":
			kindCol = i
		case "hex":
			hexCol = i
		}
	}
	if kindCol < 0 || hexCol < 0 {
		return nil, fmt.Errorf("sniff csv needs kind and hex columns")
	}
	var out []Request
	line := 1
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("sniff line %d: %w", line, err)
		}
		line++
		if kindCol >= len(rec) || hexCol >= len(rec) {
			continue
		}
		if strings.ToLower(strings.TrimSpace(rec[kindCol])) != "req" {
			continue
		}
		frame, err := ParseHexFrame(rec[hexCol])
		if err != nil {
			return nil, fmt.Errorf("sniff line %d: %w", line, err)
		}
		req, err := RequestFromFrame(frame)
		if err != nil {
			return nil, fmt.Errorf("sniff line %d: %w", line, err)
		}
		out = append(out, req)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no req rows in sniff")
	}
	return out, nil
}
