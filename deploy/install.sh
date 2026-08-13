#!/bin/bash
# Run on the ROCK Pi S0 as root (or via sudo).
set -euo pipefail

SRC="${1:-/home/rock/hpcl}"

install -d /opt/hpcl /etc/hpcl
install -m 755 "$SRC/mfm-lora" /opt/hpcl/mfm-lora
install -m 644 "$SRC/mfm-lora.yaml" /etc/hpcl/mfm-lora.yaml
if [[ -f "$SRC/DEPLOY.md" ]]; then
  install -m 644 "$SRC/DEPLOY.md" /opt/hpcl/DEPLOY.md
fi
install -m 644 "$SRC/mfm-lora.service" /etc/systemd/system/mfm-lora.service

systemctl stop mfm-lora.service 2>/dev/null || true
pkill -x mfm-lora 2>/dev/null || true

# Pins 8/10 are UART0. Getty on ttyS0 would steal the RS-485 port after reboot.
systemctl stop serial-getty@ttyS0.service 2>/dev/null || true
systemctl disable serial-getty@ttyS0.service 2>/dev/null || true
systemctl mask serial-getty@ttyS0.service 2>/dev/null || true

systemctl daemon-reload
systemctl enable --now mfm-lora.service
sleep 2
systemctl --no-pager --full status mfm-lora.service
echo
echo "Logs: sudo journalctl -u mfm-lora -f"
