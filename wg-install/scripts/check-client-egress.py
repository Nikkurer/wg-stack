#!/usr/bin/env python3
"""Check the source IP seen beyond the exit node from an AmneziaWG client."""
import argparse
import ipaddress
import re
import subprocess
import time
import sys


def parse_address(body):
    # myip.ru also shows a hostname, which can itself look like an IP.
    if body.lstrip().startswith("<"):
        match = re.search(
            r"<th>\s*Ваш IP-адрес\s*</th>\s*</tr>\s*<tr>\s*<td>\s*([0-9.]+)\s*</td>",
            body, re.IGNORECASE,
        )
        if not match:
            raise ValueError("missing IP field in HTML response")
        return ipaddress.IPv4Address(match.group(1))
    return ipaddress.ip_address(body.strip())


def fetch(container, interface, url, version):
    result = subprocess.run(
        [
            "docker", "exec", container, "curl", f"-{version}",
            "--interface", f"if!{interface}", "--noproxy", "*",
            "--fail", "--silent", "--show-error", "--max-time", "15", url,
        ],
        capture_output=True, text=True, timeout=25,
    )
    if result.returncode:
        raise RuntimeError(result.stderr.strip() or "curl failed")
    return parse_address(result.stdout)


def check(args, node, url, expected):
    address = expected.ip
    observed = fetch(args.container, args.interface, url, address.version)
    # dnsmasq updates the ipset before the RU route monitor installs the /32.
    if node == "RU" and observed != address:
        time.sleep(args.ru_poll_interval + 1)
        observed = fetch(args.container, args.interface, url, address.version)
    if observed != address:
        raise RuntimeError(f"expected {address}, observed {observed}")
    print(f"IPv{address.version} {node} {observed}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--container", required=True)
    parser.add_argument("--interface", default="wg0")
    parser.add_argument("--url", default="https://ifconfig.me/ip")
    parser.add_argument("--ipv4", required=True, type=ipaddress.IPv4Interface)
    parser.add_argument("--ipv6", type=ipaddress.IPv6Interface)
    parser.add_argument("--ru-ipv4", type=ipaddress.IPv4Interface)
    parser.add_argument("--ru-url", default="https://myip.ru/index_small.php")
    parser.add_argument("--ru-poll-interval", type=float, default=2)
    args = parser.parse_args()
    failed = False
    for node, url, expected in [
        ("EU", args.url, args.ipv4),
        ("EU", args.url, args.ipv6),
        ("RU", args.ru_url, args.ru_ipv4),
    ]:
        if expected is None:
            continue
        try:
            check(args, node, url, expected)
        except (ValueError, RuntimeError, OSError, subprocess.TimeoutExpired) as exc:
            print(f"IPv{expected.version} {node}: {exc}", file=sys.stderr)
            failed = True
    return int(failed)


if __name__ == "__main__":
    sys.exit(main())
