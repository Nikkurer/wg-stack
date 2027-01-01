#!/usr/bin/env python3
"""Reconcile only our host routes, independently of clients' DNS settings."""
import fcntl
import ipaddress
import os
import re
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import json
import subprocess
import sys

PROTO = "196"  # Reserved for this helper in the VPN table.
METRIC = "15"
DEV = "wg-ru-eu"
CURL_FILESIZE_EXCEEDED = 63


def run(*args):
    return subprocess.check_output(args, text=True, timeout=7)


def resolve(server, name):
    answer = run("dig", "+time=2", "+tries=1", "+short", "@" + server, name + ".", "A")
    addresses = set()
    for line in answer.splitlines():
        if line.endswith("."):  # CNAME
            continue
        ip = ipaddress.IPv4Address(line)
        if not ip.is_global or ip.is_multicast:
            raise ValueError(f"{name}: refusing non-public address {ip}")
        addresses.add(str(ip))
    if not addresses:
        raise ValueError(f"{name}: no A records")
    return addresses


def sync(table, gateway, server, names):
    desired = set()
    failures = []
    for name in names:
        try:
            desired.update(resolve(server, name))
        except (ValueError, subprocess.CalledProcessError) as error:
            failures.append(f"{name}: {error}")

    apply(table, gateway, desired, prune=not failures)
    if failures:
        raise SystemExit("; ".join(failures))


def routes(table):
    scope = ("table", table, "proto", PROTO)
    # The tunnel may be down when the last exception is removed.
    rows = json.loads(run("ip", "-j", "-4", "route", "show", *scope))
    current = {}
    for row in rows:
        if row.get("dev") != DEV or row.get("metric") != int(METRIC):
            continue
        prefix = ipaddress.IPv4Network(row["dst"])
        if prefix.prefixlen == 32:
            current[str(prefix.network_address)] = row.get("gateway")

    return current


def apply(table, gateway, desired, prune=True):
    base = ("ip", "-4", "route")
    scope = ("table", table, "proto", PROTO, "dev", DEV)
    current = routes(table)
    for ip in sorted(desired):
        if current.get(ip) != gateway:
            run(*base, "replace", ip + "/32", "via", gateway, *scope, "metric", METRIC)
    if not prune:
        return
    for ip in sorted(current.keys() - desired):
        run(*base, "del", ip + "/32", *scope, "metric", METRIC)


CONFIG = Path("/etc/wg-force-eu.json")
NAME = re.compile(r"(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{1,59})")


def save(path, data):
    with tempfile.NamedTemporaryFile("w", dir=path.parent, delete=False) as f:
        json.dump(data, f, sort_keys=True)
        f.flush()
        os.fsync(f.fileno())
    os.replace(f.name, path)


def lookup(server, name):
    try:
        return sorted(resolve(server, name))
    except (ValueError, subprocess.SubprocessError):
        return []


def probe(name, ip):
    # Only the selected, pinned public A record, no redirects or user-supplied paths.
    address = ipaddress.IPv4Address(ip)
    if not address.is_global or address.is_multicast:
        raise ValueError("invalid probe address")
    # Keep GET semantics (HEAD may return 405), but only measure the status.
    # curl still writes the HTTP code when the body exceeds our one-byte cap.
    try:
        result = run("docker", "exec", "wg-health-client", "curl", "-q", "-4",
                     "--noproxy", "*", "--max-time", "4", "--resolve", f"{name}:443:{ip}",
                     "--max-filesize", "1", "-s", "-o", "/dev/null",
                     "-w", "%{http_code}", f"https://{name}/")
    except subprocess.CalledProcessError as exc:
        if exc.returncode != CURL_FILESIZE_EXCEEDED:
            return 0
        result = exc.output
    except subprocess.TimeoutExpired:
        return 0
    return int(result) if re.fullmatch(r"[2-5][0-9]{2}", result or "") else 0


def manage(cfg, action, name):
    table, gateway = cfg["table"], cfg["gateway"]
    path = Path(cfg["state"])
    with path.with_suffix(".lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        entries = json.loads(path.read_text())
        if action in ("add", "remove", "check"):
            if not NAME.fullmatch(name) or len(name) > 253:
                return {"error": "invalid"}
            if action != "add" and name not in entries:
                return {"error": "missing"}
        if action == "add" and name not in entries and len(entries) >= 64:
            return {"error": "limit"}
        if action == "remove":
            del entries[name]
        if action in ("refresh", "add", "check"):
            names = list(entries) if action == "refresh" else [name]
            with ThreadPoolExecutor(max_workers=8) as pool:
                for key, ips in zip(names, pool.map(lambda n: lookup(cfg["dns"], n), names)):
                    if not ips and action == "add":
                        return {"error": "dns"}
                    old = entries.get(key, {})
                    entries[key] = {"ips": ips or old.get("ips", []), "stale": not ips}
        if action != "list":
            if entries != json.loads(path.read_text()):
                save(path, entries)
            apply(table, gateway, {ip for entry in entries.values() for ip in entry.get("ips", [])})
        current = routes(table)
        items = []
        for key, entry in sorted(entries.items()):
            ips = entry.get("ips", [])
            active = bool(ips) and all(current.get(ip) == gateway for ip in ips)
            items.append(dict(name=key, ips=ips, active=active, stale=entry.get("stale", True)))
    result = {"domains": items}
    if action == "check":
        item = next(i for i in items if i["name"] == name)
        if item["active"] and not item["stale"]:
            ip = item["ips"][0]
            route = json.loads(run("ip", "-j", "-4", "route", "get", ip, "from",
                                   cfg["source"], "iif", "wg-ru-clients"))[0]
            item["active"] = route.get("dev") == DEV and route.get("gateway") == gateway
            if item["active"]:
                result["http"] = probe(name, ip)
    return result


if __name__ == "__main__":
    if sys.argv[1] == "--managed":
        action = sys.argv[2]
        if action not in ("list", "add", "remove", "refresh", "check"):
            raise SystemExit("unknown action")
        print(json.dumps(manage(json.loads(CONFIG.read_text()), action,
                                sys.argv[3] if len(sys.argv) > 3 else "")))
    else:
        sync(*sys.argv[1:4], sys.argv[4:])
