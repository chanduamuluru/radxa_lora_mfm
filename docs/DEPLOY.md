# Deploy mfm-lora on Radxa ROCK Pi S0

Remote site service: **listen** to Modbus RTU on RS-485 (A/B) and forward each request/response over **LoRa-02 SX1278 433 MHz**.

Login: `rock` / `rock` (SSH). Board example: `10.118.12.74`.

---

## 1. Hardware

Use **3.3 V** only on LoRa and the TTL-RS485 module. Fit the 433 MHz antenna before TX.

### TTL RS-485 (auto-direction) — UART0

Module labels are from the **converter**, not the SoC. Swap 8/10 if you see no UART data.

| TTL module | ROCK Pi S0 header | Notes |
| --- | --- | --- |
| **TXD** (data out of converter) | **10** | UART0 RX — this is the only pin that hears A/B |
| **RXD** (data into converter) | **8** | UART0 TX — unused in sniff mode |
| **GND** | **6** or **9** | required |
| **VCC** | **1** or **17** | 3.3 V |
| **A / B** | live RS-485 pair | same pair the USB sniffer uses |

Do **not** enable overlay `rk3308-uart2-m0` (that is pins 19/21 and steals LoRa MOSI/MISO).

### LoRa-02 SX1278 (GPIO bit-bang SPI)

| LoRa pin | Header | Linux |
| --- | --- | --- |
| MOSI | 19 | `gpiochip1:23` |
| MISO | 21 | `gpiochip1:22` |
| SCK | 23 | `gpiochip1:24` |
| NSS | 24 | `gpiochip1:25` |
| RESET | 13 | `gpiochip2:3` |
| DIO0 | 18 | `gpiochip2:15` |
| 3.3V / GND | 17 / 20 | |
| ANT | 433 MHz antenna | required |

`/dev/ttyS0` is also the Linux serial console. The systemd unit **masks** `serial-getty@ttyS0` so login on the debug UART is disabled. Use **SSH** after install.

---

## 2. Build on Windows (ARM64)

```powershell
cd D:\Hpcl\Hpcl_solar_mfm
$env:GOOS="linux"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"
go build -o bin/mfm-lora ./cmd/mfm-lora
```

---

## 3. Copy files to the board

```powershell
ssh rock@10.118.12.74 "mkdir -p /home/rock/hpcl"
scp bin/mfm-lora configs/config.yaml deploy/mfm-lora.service deploy/install.sh docs/DEPLOY.md rock@10.118.12.74:/home/rock/hpcl/
ssh rock@10.118.12.74 "mv /home/rock/hpcl/config.yaml /home/rock/hpcl/mfm-lora.yaml"
```

Or from the repo with Python/paramiko as used in development.

---

## 4. Install as a systemd service

On the ROCK Pi S0:

```bash
chmod +x /home/rock/hpcl/install.sh /home/rock/hpcl/mfm-lora
sudo /home/rock/hpcl/install.sh /home/rock/hpcl
```

That does:

1. Installs `/opt/hpcl/mfm-lora` and `/etc/hpcl/mfm-lora.yaml`
2. Installs `/etc/systemd/system/mfm-lora.service`
3. Masks `serial-getty@ttyS0` (frees pins 8/10)
4. `systemctl enable --now mfm-lora` (starts on boot, restarts on crash)

Config in use: `mfm.mode: sniff`, `mfm.port: /dev/ttyS0`, `lora.spi_dev: gpio`, 433 MHz.

---

## 5. Logs (remote site)

```bash
# live
sudo journalctl -u mfm-lora -f

# last boot
sudo journalctl -u mfm-lora -b

# last 100 lines
sudo journalctl -u mfm-lora -n 100 --no-pager

# only LoRa TX
sudo journalctl -u mfm-lora -g "lora tx"

# only parsed Modbus frames
sudo journalctl -u mfm-lora -g "rs485 frame"
```

Healthy lines look like:

```
rs485 sniff started  uart=/dev/ttyS0 baud=9600 lora=true
rs485 frame  n=8  hex=0a03008b000ab49c
lora tx  seq=4 slave=10 addr=139 cnt=10 lora_bytes=62
```

---

## 6. Service commands

```bash
sudo systemctl status mfm-lora
sudo systemctl restart mfm-lora
sudo systemctl stop mfm-lora
sudo systemctl disable mfm-lora    # stop auto-start (does not unmask getty)
```

After a config edit:

```bash
sudo nano /etc/hpcl/mfm-lora.yaml
sudo systemctl restart mfm-lora
```

One-shot tests (stop the service first):

```bash
sudo systemctl stop mfm-lora
sudo /opt/hpcl/mfm-lora -config /etc/hpcl/mfm-lora.yaml -bus-test -duration 20s
sudo /opt/hpcl/mfm-lora -config /etc/hpcl/mfm-lora.yaml -lora-test
sudo systemctl start mfm-lora
```

---

## 7. Update the binary later

```powershell
scp bin/mfm-lora rock@10.118.12.74:/home/rock/hpcl/mfm-lora
```

```bash
sudo install -m 755 /home/rock/hpcl/mfm-lora /opt/hpcl/mfm-lora
sudo systemctl restart mfm-lora
```

---

## 8. Troubleshooting

| Symptom | Action |
| --- | --- |
| `uart_bytes=0` | Swap header **8 and 10**; check 3.3 V and GND on the TTL module |
| `Permission denied` on `/dev/ttyS0` | Run as root (the service does); getty must stay masked |
| `sx1278 version 0x00` | LoRa 3.3 V/GND/NSS; keep `spi_dev: gpio` |
| `opmode write 0x83 readback 0x09` | Retry is normal; if TX never succeeds, power-cycle the radio |
| No LoRa at RX | Antenna both sides; SF7 / BW 125 kHz / sync `0x12` / 433 MHz — see `docs/LORA_PAYLOAD_SPEC.md` |
| Getty back after image flash | Re-run `install.sh` so `serial-getty@ttyS0` is masked again |

Do not enable `rk3308-uart2-m0` or `rk3308-uart1` — they share LoRa SPI pins.
