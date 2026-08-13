r"""
Passive RS485 sniffer over USB (listen-only, no transmit).

Tap the RS485 A/B bus with a USB-RS485 adapter (FTDI, CH340, etc.).
This script only READS bytes — safe when another device is the Modbus master.

Parses Modbus RTU frames (CRC + length), prints requests/responses, and
optionally decodes Secure Elite 440 (MFM) float registers.

Usage:
  python usb_rs485_sniff.py                    # auto-pick USB COM port
  python usb_rs485_sniff.py COM20              # given port
  python usb_rs485_sniff.py COM20 --id 8       # highlight/decode id 8 only
  python usb_rs485_sniff.py COM20              # logs to mfm/logs/ by default
  python usb_rs485_sniff.py COM20 --no-log     # console only
  python usb_rs485_sniff.py COM20 --raw        # dump every byte chunk (verbose)
  python usb_rs485_sniff.py COM20 --seconds 300
  python usb_rs485_sniff.py COM20 --baud 19200

Wiring:
  USB adapter A/B -> same RS485 pair as the meter/gateway
  Do NOT enable auto-transmit / local echo on the adapter if configurable
"""

from __future__ import annotations

import argparse
import json
import math
import os
import sys
import time
from collections import defaultdict
from datetime import datetime

try:
    import serial
    from serial.tools import list_ports
except ImportError:
    print("pip install pyserial")
    sys.exit(1)

try:
    from mfm_elite440 import FLOAT_MAP, decode, plausible
except ImportError:
    FLOAT_MAP = {}
    def decode(regs, start, word_swap=False):
        return {}
    def plausible(d):
        return False

# Common USB-RS485 adapter VID:PID hints (FTDI, CH340, Prolific, CP210x)
USB_HINTS = ("0403", "1a86", "067b", "10c4", "usb serial", "ch340", "ftdi", "cp210")


def crc16(data: bytes) -> int:
    c = 0xFFFF
    for b in data:
        c ^= b
        for _ in range(8):
            c = (c >> 1) ^ 0xA001 if c & 1 else c >> 1
    return c


def crc_ok(fr: bytes) -> bool:
    return len(fr) >= 4 and (fr[-2] | (fr[-1] << 8)) == crc16(fr[:-2])


def cand_lens(buf: bytearray, i: int) -> list[int]:
    if i + 2 >= len(buf):
        return []
    fn = buf[i + 1]
    if fn in (3, 4):
        lens = [8]
        if buf[i + 2] % 2 == 0:
            lens.insert(0, 3 + buf[i + 2] + 2)
        return lens
    if fn in (0x83, 0x84):
        return [5]
    if fn in (5, 6):
        return [8]
    return []


def consume(buf: bytearray) -> tuple[list[bytes], bytearray]:
    frames: list[bytes] = []
    i = 0
    while i <= len(buf) - 4:
        matched = False
        for L in cand_lens(buf, i):
            if 4 <= L <= len(buf) - i and crc_ok(buf[i : i + L]):
                frames.append(bytes(buf[i : i + L]))
                i += L
                matched = True
                break
        if not matched:
            if len(buf) - i < 400:
                break
            i += 1
    return frames, bytearray(buf[i:])


def sane(v) -> bool:
    return isinstance(v, (int, float)) and math.isfinite(v) and abs(v) < 1e6


def decode_elite(sid: int, addr: int | None, regs: list[int]) -> dict:
    if addr is None or not regs:
        return {}
    for sw in (False, True):
        d = decode(regs, addr, sw)
        if plausible(d):
            return {k: v for k, v in d.items() if sane(v)}
    d = decode(regs, addr, False)
    return {k: v for k, v in d.items() if sane(v)}


def pick_usb_port(explicit: str | None) -> str | None:
    if explicit:
        return explicit
    ports = list(list_ports.comports())
    if not ports:
        return None
    scored: list[tuple[int, str, str]] = []
    for p in ports:
        blob = f"{p.description} {p.manufacturer or ''} {p.hwid or ''}".lower()
        score = sum(1 for h in USB_HINTS if h in blob)
        scored.append((score, p.device, p.description))
    scored.sort(key=lambda x: (-x[0], x[1]))
    return scored[0][1]


def list_ports_human() -> None:
    print("Available COM ports:")
    for p in list_ports.comports():
        print(f"  {p.device:8}  {p.description}")


def format_frame(
    f: bytes,
    last_req: dict[int, int],
) -> tuple[str, dict]:
    """Build console line + stats dict for one Modbus RTU frame."""
    uid, fn = f[0], f[1]
    ts = time.strftime("%H:%M:%S")

    stat: dict = {"id": uid, "fn": fn, "len": len(f), "hex": f.hex(" ")}

    if fn in (3, 4) and len(f) == 8:
        addr = (f[2] << 8) | f[3]
        cnt = (f[4] << 8) | f[5]
        last_req[uid] = addr
        stat["kind"] = "req"
        stat["addr"] = addr
        stat["cnt"] = cnt
        line = f"{ts}  id {uid:>3}  REQ   addr={addr} cnt={cnt}  {f.hex(' ')}"
        return line, stat

    if fn in (3, 4) and len(f) > 8 and f[2] == len(f) - 5:
        regs = [(f[3 + 2 * k] << 8) | f[4 + 2 * k] for k in range(f[2] // 2)]
        addr = last_req.get(uid)
        stat["kind"] = "resp"
        stat["addr"] = addr
        stat["regs"] = len(regs)
        stat["regs_list"] = regs
        line = f"{ts}  id {uid:>3}  RESP  addr={addr} n={len(regs)}  {f.hex(' ')}"
        elite = decode_elite(uid, addr, regs)
        if elite:
            bits = []
            for k in ("V1_N", "V2_N", "V3_N", "I1", "I2", "I3",
                      "PF_avg", "P_total_kW", "Frequency_Hz"):
                if k in elite:
                    bits.append(f"{k}={elite[k]}")
            if bits:
                line += "\n            Elite440: " + "  ".join(bits)
            stat["elite"] = elite
        return line, stat

    if fn in (5, 6) and len(f) == 8:
        stat["kind"] = "write"
        line = (f"{ts}  id {uid:>3}  WRITE addr={(f[2]<<8)|f[3]} "
                f"val={(f[4]<<8)|f[5]}  {f.hex(' ')}")
        return line, stat

    if fn in (0x83, 0x84):
        stat["kind"] = "exc"
        line = f"{ts}  id {uid:>3}  EXC   code={f[2]}  {f.hex(' ')}"
        return line, stat

    stat["kind"] = "other"
    line = f"{ts}  id {uid:>3}  FN={fn:02X}  {f.hex(' ')}"
    return line, stat


def main() -> None:
    ap = argparse.ArgumentParser(description="Passive USB RS485 Modbus RTU sniffer")
    ap.add_argument("port", nargs="?", help="COM port (default: auto-detect USB)")
    ap.add_argument("--id", type=int, help="Only show frames from this Modbus id")
    ap.add_argument("--baud", type=int, default=9600)
    ap.add_argument("--parity", default="N", choices="NEO")
    ap.add_argument("--no-log", action="store_true", help="Do not write log files")
    ap.add_argument("--log-dir", default=None, help="Log directory (default: mfm/logs/)")
    ap.add_argument("--raw", action="store_true", help="Print raw byte chunks too")
    ap.add_argument("--seconds", type=float, help="Stop after N seconds")
    ap.add_argument("--list", action="store_true", help="List COM ports and exit")
    args = ap.parse_args()

    if args.list:
        list_ports_human()
        return

    port = pick_usb_port(args.port)
    if not port:
        print("No COM port found. Plug in USB-RS485 adapter or pass COM20")
        list_ports_human()
        sys.exit(1)

    if args.port is None:
        for p in list_ports.comports():
            if p.device == port:
                print(f"Auto-selected {port}  ({p.description})")
                break
    else:
        print(f"Using {port}")

    log_dir = args.log_dir or os.path.join(
        os.path.dirname(os.path.abspath(__file__)), "logs"
    )
    jf = hf = cf = None
    jpath = tpath = cpath = None
    if not args.no_log:
        os.makedirs(log_dir, exist_ok=True)
        stamp = datetime.now().strftime("%Y%m%d_%H%M%S")
        tag = f"_id{args.id}" if args.id else ""
        base = f"usb_sniff_{port}{tag}_{stamp}"
        jpath = os.path.join(log_dir, f"{base}.jsonl")
        tpath = os.path.join(log_dir, f"{base}.txt")
        cpath = os.path.join(log_dir, f"{base}.csv")
        jf = open(jpath, "w", encoding="utf-8")
        hf = open(tpath, "w", encoding="utf-8")
        cf = open(cpath, "w", encoding="utf-8", newline="")
        hf.write(
            f"# USB RS485 sniff {port} @ {args.baud} "
            f"{args.parity}1 listen-only\n"
            f"# started {datetime.now().isoformat()}\n"
        )
        cf.write("ts,id,kind,addr,cnt,regs,hex,V1_N,V2_N,V3_N,I1,I2,I3,"
                 "PF_avg,P_total_kW,Frequency_Hz\n")
        print(f"  logging -> {jpath}")
        print(f"             {tpath}")
        print(f"             {cpath}\n")

    ser = serial.Serial(
        port,
        baudrate=args.baud,
        parity=args.parity,
        stopbits=1,
        bytesize=8,
        timeout=0.05,
    )
    print(f"Sniffing {port} @ {args.baud} 8{args.parity}1  (Ctrl+C to stop)\n")

    buf = bytearray()
    last_req: dict[int, int] = {}
    latest: dict[int, dict] = defaultdict(dict)
    stats = defaultdict(lambda: {"req": 0, "resp": 0, "write": 0, "exc": 0})
    frame_total = 0
    byte_total = 0
    t_end = time.time() + args.seconds if args.seconds else None

    try:
        while True:
            if t_end and time.time() >= t_end:
                print(f"\nDuration {args.seconds}s reached.")
                break

            chunk = ser.read(4096)
            if not chunk:
                time.sleep(0.005)
                continue

            byte_total += len(chunk)
            ts_iso = datetime.now().isoformat(timespec="milliseconds")

            if args.raw:
                print(f"[raw +{len(chunk)}B] {chunk[:64].hex(' ')}"
                      f"{' ...' if len(chunk) > 64 else ''}")

            if hf:
                hf.write(f"{ts_iso} RAW {chunk.hex(' ')}\n")
            if jf:
                jf.write(json.dumps({
                    "ts": ts_iso, "kind": "raw", "n": len(chunk),
                    "hex": chunk.hex(" "),
                }) + "\n")

            buf += chunk
            frames, buf = consume(buf)
            if len(buf) > 100_000:
                buf = buf[-8_000:]

            for f in frames:
                frame_total += 1
                line, st = format_frame(f, last_req)
                uid = f[0]
                if st:
                    k = st.get("kind")
                    if k in stats[uid]:
                        stats[uid][k] += 1
                    if st.get("elite"):
                        latest[uid].update(st["elite"])

                show = args.id is None or uid == args.id
                if show:
                    print(line)

                if not (jf or hf or cf):
                    continue

                if hf:
                    hf.write(line.replace("\n", " | ") + "\n")
                if jf:
                    rec = {"ts": ts_iso, "kind": "frame", **st}
                    jf.write(json.dumps(rec) + "\n")
                if cf and st.get("kind") in ("req", "resp", "write", "exc", "other"):
                    elite = st.get("elite") or {}
                    cf.write(
                        f"{ts_iso},{uid},{st.get('kind','')},"
                        f"{st.get('addr','')},{st.get('cnt','')},"
                        f"{st.get('regs','')},"
                        f"\"{st.get('hex','')}\","
                        f"{elite.get('V1_N','')},{elite.get('V2_N','')},"
                        f"{elite.get('V3_N','')},{elite.get('I1','')},"
                        f"{elite.get('I2','')},{elite.get('I3','')},"
                        f"{elite.get('PF_avg','')},{elite.get('P_total_kW','')},"
                        f"{elite.get('Frequency_Hz','')}\n"
                    )
                if jf:
                    jf.flush()
                if hf:
                    hf.flush()
                if cf:
                    cf.flush()

    except KeyboardInterrupt:
        pass
    finally:
        ser.close()
        if jf:
            jf.close()
        if hf:
            hf.close()
        if cf:
            cf.close()

    print(f"\n==== summary ====")
    print(f"bytes={byte_total}  frames={frame_total}")
    for sid in sorted(stats):
        s = stats[sid]
        print(f"  id {sid:>3}: req={s['req']} resp={s['resp']} "
              f"write={s['write']} exc={s['exc']}")

    if latest:
        print("\n==== latest Elite440 decode per id ====")
        for sid in sorted(latest):
            print(f"\nMeter id {sid}:")
            for k in FLOAT_MAP.values() if FLOAT_MAP else sorted(latest[sid]):
                if k in latest[sid]:
                    print(f"   {k:18} = {latest[sid][k]}")

    if jpath:
        print(f"\nLog files saved under {log_dir}/")


if __name__ == "__main__":
    main()
