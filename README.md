# HPCL solar MFM → LoRa gateway

Go service for **Radxa ROCK Pi S0** (RK3308, 40-pin header). It polls a **Modbus RTU MFM** over RS-485 and transmits the reading on a **LoRa-02 SX1278 433 MHz** radio.

Hardware SPI (`/dev/spidev2.0`) can see the chip, but LoRa mode writes do not stick on this board. The service therefore **bit-bangs SPI on GPIO** (`spi_dev: gpio`).

```
MFM (RS-485) ──► TTL-RS485 ──► UART0 (ttyS0 pins 8/10) ──► mfm-lora ──► GPIO SPI ──► SX1278 ──► 433 MHz
```

**Remote install (systemd, boot-start, journal logs):** **[docs/DEPLOY.md](docs/DEPLOY.md)**

## Hardware

| Item | Notes |
| --- | --- |
| Radxa ROCK Pi S0 | RK3308, 3.3 V GPIO, 40-pin header |
| MFM with RS-485 | Modbus RTU, typically 9600 8N1 slave 1 |
| 3.3 V RS-485 transceiver | **MAX3485** or auto-direction TTL-UART-to-RS-485 (3.3 V) |
| Ai-Thinker **Ra-02 / LoRa-02** SX1278 | 433 MHz, SPI, **3.3 V only** |
| 433 MHz antenna | Connect **before** transmitting or the PA can be damaged |
| Twisted pair for RS-485 | A/B (+/−), GND recommended |

Do **not** feed 5 V into the LoRa module. ROCK Pi S0 UART is 3.3 V — use a 3.3 V transceiver, not a bare 5 V MAX485.

---

## Pin connections (ROCK Pi S0 40-pin header)

Physical pin numbers match the Raspberry Pi 40-pin layout. SPI is driven by GPIO bit-bang (`configs/config.yaml`: `spi_dev: gpio`).

```
  3.3V   1 ■ ■ 2   5V
 I2C1    3 ■ ■ 4   5V
 I2C1    5 ■ ■ 6   GND
         7 ■ ■ 8   UART0_TX   ──► RS485 DI   (/dev/ttyS0)
   GND   9 ■ ■ 10  UART0_RX   ◄── RS485 RO   (/dev/ttyS0)
 DE/RE  11 ■ ■ 12
 RESET  13 ■ ■ 14  GND
        15 ■ ■ 16
  3.3V  17 ■ ■ 18  DIO0       ◄── LoRa DIO0
  MOSI  19 ■ ■ 20  GND
  MISO  21 ■ ■ 22
   SCK  23 ■ ■ 24  NSS        ──► LoRa NSS
   GND  25 ■ ■ 26
```

### LoRa-02 SX1278 (GPIO bit-bang SPI)

| LoRa-02 pin | Header pin | Linux gpiod |
| --- | --- | --- |
| **3.3V** | **1** or **17** | — |
| **GND** | **9**, **20** or **25** | — |
| **MOSI** | **19** | `gpiochip1:23` |
| **MISO** | **21** | `gpiochip1:22` |
| **SCK** | **23** | `gpiochip1:24` |
| **NSS** | **24** | `gpiochip1:25` |
| **RESET** | **13** | `gpiochip2:3` |
| **DIO0** | **18** | `gpiochip2:15` |
| DIO1–DIO5 | leave unconnected | |
| **ANT** | 433 MHz antenna | required |

### MFM RS-485 (UART0 + MAX3485)

Tie MAX3485 **DE** and **RE** together (DE is active-high, RE is active-low).

| MAX3485 | Header pin | Linux |
| --- | --- | --- |
| VCC | **1** or **17** | |
| GND | **6** or **9** | |
| **DI** | **8** (UART0 TX) | `/dev/ttyS0` TX |
| **RO** | **10** (UART0 RX) | `/dev/ttyS0` RX |
| **DE + RE** | **11** | `gpiochip2:14` |
| **A** | MFM RS-485 **A** (+) | | |
| **B** | MFM RS-485 **B** (−) | | |

Sniff-only: RO (pin 10), GND, A, B, and 3.3 V are enough; keep DE/RE low (pin 11 or module jumper).

Do **not** enable `rk3308-uart2-m0` — that UART is pins **19/21** and steals LoRa MOSI/MISO.

Auto-direction UART-RS-485 module: wire VCC, GND, TXD←pin 8, RXD→pin 10, A, B and set `mfm.de_pin: ""` in config.

USB-RS-485 dongle: set `mfm.port: /dev/ttyUSB0` and `mfm.de_pin: ""`. LoRa pins stay as above.

If the meter never answers, swap A and B. Add 120 Ω termination on long cables.

---

## Bus sniff (default)

With RS-485 **A/B** connected, the ROCK Pi S0 **listens only** (`mfm.mode: sniff`). DE stays low so the transceiver never talks. Every Modbus RTU frame on the wire is paired (request + response) and sent on LoRa.

```bash
/home/rock/hpcl/mfm-lora -config /home/rock/hpcl/mfm-lora.yaml -bus-test -duration 20s
/home/rock/hpcl/mfm-lora -config /home/rock/hpcl/mfm-lora.yaml
```

`mode: poll` makes this board the Modbus master instead (replays the USB-sniff request list). Do not poll if another master is already on the bus.

## UART on ROCK Pi S0

Header pins **8 / 10** are **UART0** (`/dev/ttyS0`). That port is also the Linux serial console. Sniff/poll uses it at 9600; stop `serial-getty@ttyS0` first:

```bash
sudo systemctl stop serial-getty@ttyS0
sudo /home/rock/hpcl/mfm-lora -config /home/rock/hpcl/mfm-lora.yaml
```

| Overlay | Pins | Device | Use |
| --- | --- | --- | --- |
| UART0 (default) | 8 TX, 10 RX | `/dev/ttyS0` | RS-485 |
| `rk3308-uart2-m0` | 19 TX, 21 RX | `/dev/ttyS2` | **conflicts with LoRa** |
| `rk3308-uart3-m1` | 33 TX, 15 RX | `/dev/ttyS3` | spare if 8/10 cannot be used |

SPI overlay is **not required** for LoRa: the radio is GPIO bit-bang (`spi_dev: gpio`).

---

## Build (cross-compile on Windows → ARM64)

```powershell
cd D:\Hpcl\Hpcl_solar_mfm
go test ./internal/...
$env:GOOS="linux"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"
go build -o bin/mfm-lora ./cmd/mfm-lora
go build -o bin/lora-rx  ./cmd/lora-rx
```

Install on the ROCK Pi S0 as a boot service: **[docs/DEPLOY.md](docs/DEPLOY.md)**

Dry-run on any PC (no radio):

```bash
go run ./cmd/mfm-lora -config configs/config.yaml -dry-run
```

---

## MFM requests (from USB sniff)

The service does **not** guess a single meter map. It replays every **unique** Modbus RTU request from:

`samples/usb_sniff_COM20_id8_20260813_115307.csv`

That capture is a multi-drop RS-485 bus (slaves **1–11** and **30**). There are **26** distinct FC03 frames. Each round:

1. Send one unique request
2. Wait for the **full** RTU response (byte-count + CRC), retry twice on timeout
3. Forward that complete response on LoRa immediately (one radio packet per response)
4. Move to the next unique request — a failed slave does not drop the others

`cover_supersets: false` (default) sends all 26 unique queries.  
`cover_supersets: true` keeps only the largest read when one range contains another (15 queries, still lossless).

Copy the `samples/` folder next to the config on the ROCK Pi S0, or keep `sniff_file` pointing at the CSV.

List what will be sent (no hardware):

```powershell
go run ./cmd/mfm-lora -config configs/config.yaml -dry-run
```

---

## LoRa air spec (for a separate RX project)

This repo is **TX only**. Payload layout and RF parameters for an independent receiver:

**[docs/LORA_PAYLOAD_SPEC.md](docs/LORA_PAYLOAD_SPEC.md)**

---

## Troubleshooting

| Symptom | Check |
| --- | --- |
| `sx1278 version 0x00` | 3.3 V, GND, MOSI/MISO swapped, NSS pin 24; keep `spi_dev: gpio` |
| `sx1278 version` not `0x12` | wrong GPIO chip:line for SCK/MOSI/MISO/NSS |
| `lora tx timeout` / opmode `0x0F` | LoRa mode bit did not stick — use bit-bang SPI, not spidev |
| `uart_bytes=0` | swap TTL TXD/RXD on pins 8/10; GND common |
| Modbus timeout | baud/parity/slave id, A/B swap; stop/mask serial-getty@ttyS0 |
| No LoRa at receiver | antenna on **both** sides, same SF/BW/sync, 433 MHz |
| Permission denied | user in `gpio`/`dialout`, or run as root |
