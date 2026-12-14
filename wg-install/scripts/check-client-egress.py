#!/usr/bin/env python3
"""Check the source IP seen beyond the exit node from an AmneziaWG client."""
import argparse
import ipaddress
import subprocess
import sys


def check(container, interface, url, expected):
    address = expected.ip
    family = f"IPv{address.version}"
    result = subprocess.run(
        [
            "docker", "exec", container, "curl", f"-{address.version}",
            "--interface", f"if!{interface}", "--noproxy", "*",
            "--fail", "--silent", "--show-error", "--max-time", "15", url,
        ],
        capture_output=True, text=True, timeout=25,
    )
    if result.returncode:
        raise RuntimeError(f"{family}: {result.stderr.strip() or 'curl failed'}")
    observed = ipaddress.ip_address(result.stdout.strip())
    if observed != address:
        raise RuntimeError(f"{family}: expected EU {address}, observed {observed}")
    print(f"{family} EU {observed}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--container", required=True)
    parser.add_argument("--interface", default="wg0")
    parser.add_argument("--url", default="https://ifconfig.me/ip")
    parser.add_argument("--ipv4", required=True, type=ipaddress.IPv4Interface)
    parser.add_argument("--ipv6", type=ipaddress.IPv6Interface)
    args = parser.parse_args()
    failed = False
    for expected in [args.ipv4, args.ipv6]:
        if expected is None:
            continue
        try:
            check(args.container, args.interface, args.url, expected)
        except (ValueError, RuntimeError, OSError, subprocess.TimeoutExpired) as exc:
            print(exc, file=sys.stderr)
            failed = True
    return int(failed)


if __name__ == "__main__":
    sys.exit(main())
