#!/usr/bin/env python3
import argparse
import ipaddress
import os
import platform
import re
import subprocess


def mtu_value(value):
    mtu = int(value)
    if not 576 <= mtu <= 65535:
        raise argparse.ArgumentTypeError("MTU must be between 576 and 65535")
    return mtu


def search(probe, lower, upper):
    if not probe(lower) and not probe(lower):
        return None
    best = lower
    left, right = lower + 1, upper
    while left <= right:
        candidate = (left + right) // 2
        if probe(candidate) or probe(candidate):
            best = candidate
            left = candidate + 1
        else:
            right = candidate - 1
    if not probe(best):
        raise ValueError("Best size failed confirmation. Repeat the test on a stable link.")
    if best < upper and (probe(best + 1) or probe(best + 1)):
        raise ValueError("Adjacent larger size passed confirmation. Repeat the test on a stable link.")
    return best


def main():
    parser = argparse.ArgumentParser(description="Probe IPv4 MTU inside an active VPN.")
    parser.add_argument("peer", type=ipaddress.IPv4Address)
    parser.add_argument("--min", dest="lower", type=mtu_value, default=1280)
    parser.add_argument("--max", dest="upper", type=mtu_value, default=1448)
    parser.add_argument("--interface", help="Linux tunnel interface to bind ping to")
    parser.add_argument("--count", type=int, default=20)
    args = parser.parse_args()
    if args.lower > args.upper:
        parser.error("--min must not exceed --max")
    if not 1 <= args.count <= 100:
        parser.error("--count must be between 1 and 100")

    system = platform.system()
    if system == "Linux":
        flags = ["-4", "-M", "do", "-W", "1"]
        if args.interface:
            flags += ["-I", args.interface]
    elif system == "Darwin" and not args.interface:
        flags = ["-D", "-W", "1000"]
    else:
        parser.error("use Linux or macOS (--interface is Linux-only)")

    def probe(mtu):
        command = [
            "ping", *flags, "-n", "-q", "-i", "0.2", "-c", str(args.count),
            "-s", str(mtu - 28), str(args.peer),
        ]
        try:
            result = subprocess.run(
                command, capture_output=True, text=True,
                env={**os.environ, "LC_ALL": "C"}, timeout=args.count + 5,
            )
        except subprocess.TimeoutExpired:
            print(f"MTU {mtu}: ping timed out", flush=True)
            return False
        except OSError as error:
            parser.exit(2, f"{error}\n")

        summary = re.search(r"(\d+) packets transmitted, (\d+) (?:packets )?received", result.stdout)
        if summary:
            sent, received = map(int, summary.groups())
            print(f"MTU {mtu}: {received}/{sent} replies", flush=True)
            return result.returncode == 0 and sent == received == args.count
        else:
            detail = result.stderr.strip() or result.stdout.strip()
            if "message too long" in detail.lower():
                print(f"MTU {mtu}: {detail}", flush=True)
                return False
            raise ValueError(f"MTU {mtu}: ping failed to report packet counts ({detail})")

    try:
        best = search(probe, args.lower, args.upper)
    except ValueError as error:
        print(error)
        return 1
    if best is None:
        print("Minimum size did not pass without losses.")
        return 1
    qualifier = "at least " if best == args.upper else ""
    print(f"Largest confirmed MTU: {qualifier}{best}")
    print(f"MTU_RESULT={best}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
