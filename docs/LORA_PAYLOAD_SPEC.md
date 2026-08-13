# HPCL MFM LoRa air interface spec

This document is for a **separate LoRa RX project** on any board. The TX gateway is private SX1278 LoRa (not LoRaWAN). One radio packet = one Modbus transaction. The payload is never fragmented.

---

## 1. Physical / modem (must match)

| Parameter | Value |
| --- | --- |
| Frequency | 433 000 000 Hz (433.0 MHz) |
| Bandwidth | 125 000 Hz |
| Spreading factor | 7 |
| Coding rate | 4/5 |
| Sync word | `0x12` (not LoRaWAN `0x34`) |
| Preamble length | 8 symbols |
| Header mode | Explicit |
| Payload CRC | Enabled (drop CRC-fail packets) |
| IQ inversion | Off |
| Maximum payload | 255 bytes |
| Typical payload | 80–190 bytes |

If frequency, SF, BW, CR, or sync word differ, the RX will hear nothing.

---

## 2. Traffic pattern

- TX sends **one LoRa packet per successful Modbus response**.
- A round is up to **26 packets** (slaves 1–11 and 30), then idle for **20 seconds**.
- Packets are **not** ordered by slave id.
- `seq` increases by 1 for each forwarded response. Gaps in `seq` mean a meter timeout or a dropped TX.

Decode every packet independently.

---

## 3. Payload structure (version 2)

Endianness: **little-endian** for all multi-byte integers.  
Site id: **UTF-8**.  
`req` / `resp`: raw **Modbus RTU** frames including CRC.

```
Offset          Size    Type        Field
------          ----    ----        -----
0               4       ASCII       magic = "HPCL"
4               1       uint8       version = 2
5               4       uint32 LE   seq
9               4       uint32 LE   unix_ts (UTC seconds)
13              1       uint8       sid_len  (N)
14              N       bytes       site_id
14+N            1       uint8       slave
15+N            1       uint8       func          (0x03 = read holding)
16+N            2       uint16 LE   addr          (start register)
18+N            2       uint16 LE   count         (register count)
20+N            1       uint8       req_len  (R)
21+N            R       bytes       req           (full RTU request + CRC)
21+N+R          1       uint8       resp_len (M)
22+N+R          M       bytes       resp          (full RTU response + CRC)
```

```
total_length = 22 + N + R + M
constraint:   1 ≤ total_length ≤ 255
```

Accept a packet only if:

```
payload[0..3] == 'H' 'P' 'C' 'L'
payload[4]    == 2
all slices stay inside payload length
```

---

## 4. Field meanings

| Field | Meaning |
| --- | --- |
| `seq` | Gateway packet counter, starts at 1, increments per successful LoRa TX |
| `unix_ts` | Gateway clock, Unix UTC seconds |
| `site_id` | Plant id, e.g. `HPCL-01` |
| `slave` | Modbus slave id on the RS-485 bus |
| `func` | Modbus function used in the request (normally `0x03`) |
| `addr` | First holding-register address (0-based protocol address) |
| `count` | Number of 16-bit registers requested |
| `req` | Exact bytes written on RS-485 |
| `resp` | Exact bytes read from the meter |

`count` is registers, not bytes. Expected success `resp` length is `5 + 2*count`.

---

## 5. Hex example

Site `HPCL-01` (`N=7`), `seq=1`, slave `3`, `addr=100`, `count=18`.

```
48 50 43 4C              magic "HPCL"
02                       version 2
01 00 00 00              seq = 1
00 00 00 00              unix_ts (example)
07                       sid_len
48 50 43 4C 2D 30 31     "HPCL-01"
03                       slave
03                       func
64 00                    addr = 100
12 00                    count = 18
08                       req_len
03 03 00 64 00 12 85 FA  req (Modbus RTU)
41                       resp_len = 65
03 03 24 ... CRC         resp (Modbus RTU, 3 + 36 data + 2 CRC)
```

---

## 6. Parse steps

```
assert len >= 14
assert payload[0:4] == "HPCL" and payload[4] == 2
seq     = u32le(payload[5:9])
unix_ts = u32le(payload[9:13])
N       = payload[13]
site_id = payload[14 : 14+N]          # UTF-8
off     = 14 + N
slave   = payload[off]
func    = payload[off+1]
addr    = u16le(payload[off+2 : off+4])
count   = u16le(payload[off+4 : off+6])
R       = payload[off+6]
req     = payload[off+7 : off+7+R]
off     = off + 7 + R
M       = payload[off]
resp    = payload[off+1 : off+1+M]
assert off+1+M <= len(payload)
```

Optional: Modbus CRC-16 on `req` and `resp` (poly `0xA001`, init `0xFFFF`, CRC stored low byte first).

---

## 7. Inner Modbus RTU (`resp`)

Success, function 03:

```
[0]       slave
[1]       0x03
[2]       byte_count = 2 * count
[3 ..]    register payload (byte_count bytes)
[end-2]   CRC lo
[end-1]   CRC hi
```

Exception:

```
[0]       slave
[1]       0x83
[2]       exception code
[3..4]    CRC
```

Register payload is a stream of big-endian `uint16` words. 32-bit IEEE-754 values use two registers. If decoded numbers look wrong, try word-swap (CDAB) vs ABCD.

The LoRa link does **not** convert to engineering units. The RX project owns that mapping.

---

## 8. Minimum frame for decoder unit tests

Empty response, site `HPCL-01`, seq 1, slave 3, addr 100, count 18:

```
48 50 43 4C 02
01 00 00 00
00 00 00 00
07 48 50 43 4C 2D 30 31
03 03 64 00 12 00
08 03 03 00 64 00 12 85 FA
00
```
