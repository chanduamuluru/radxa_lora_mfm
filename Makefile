APP := mfm-lora
RX  := lora-rx
GOOS ?= linux
GOARCH ?= arm64

.PHONY: build rx test tidy

build:
	GOOS=$(GOOS) GOARCH=$(GOARCH) CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/$(APP) ./cmd/mfm-lora

rx:
	GOOS=$(GOOS) GOARCH=$(GOARCH) CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/$(RX) ./cmd/lora-rx

test:
	go test ./internal/...

tidy:
	go mod tidy
