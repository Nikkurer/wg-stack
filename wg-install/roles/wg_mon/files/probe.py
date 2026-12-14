"""One systemd timer tick. Keep the latest result and incident start across restarts."""
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from types import SimpleNamespace
import ipaddress
import json
import os
import subprocess
import sys
import time

import client_egress


def command(*argv):
    return subprocess.run(argv, check=True, timeout=10, capture_output=True, text=True).stdout


def checks(cfg):
    container = cfg["container"]
    for device in ("wg-ru-clients", "wg-ru-eu"):
        yield device, 60, lambda dev=device: command("docker", "exec", "amneziawg-" + dev, "awg", "show", dev, "public-key")
    yield "tunnel", 60, lambda: command("ping", "-I", "wg-ru-eu", "-c", "1", "-W", "3", cfg["tunnel"])
    yield "client", 60, lambda: command("docker", "exec", container, "ping", "-c", "1", "-W", "3", cfg["gateway"])
    yield "dns", 60, lambda: command("docker", "exec", container, "nslookup", cfg["domain"], cfg["dns"])
    yield "bgp", 300, lambda: "Established" in command("birdc", "show", "protocols", "all", "antifilter")
    args = SimpleNamespace(container=container, interface="wg0", ru_poll_interval=float(cfg["poll"]))
    for key in ("eu4", "eu6", "ru4"):
        if cfg.get(key):
            node = key[:2].upper()
            url = cfg["ru_url" if node == "RU" else "eu_url"]
            address = ipaddress.ip_interface(cfg[key])
            yield key, 300, lambda n=node, u=url, a=address: client_egress.check(args, n, u, a)


def sample(job):
    name, run = job
    try:
        return name, run() is not False
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as exc:
        print(name, exc, file=sys.stderr)
        return name, False


def record(old, ok, now):
    failures = old.get("failures", 0)
    return {
        "checked": now,
        "failures": 0 if ok else failures + 1,
        "since": 0 if ok else old.get("since") or now,
        "recovered": now if ok and failures >= 3 else old.get("recovered", 0),
    }


def tick(cfg, previous, now):
    state = {}
    jobs = []
    for name, interval, run in checks(cfg):
        old = previous.get(name, {})
        if interval == 300 and 0 <= now - old.get("checked", 0) < 270 and old:
            state[name] = old
        else:
            jobs.append((name, run))
    with ThreadPoolExecutor(max_workers=10) as pool:
        for name, ok in pool.map(sample, jobs):
            state[name] = record(previous.get(name, {}), ok, now)
    return state


if __name__ == "__main__":
    cfg = json.loads(Path(sys.argv[1]).read_text())
    path = Path(sys.argv[2])
    try:
        previous = json.loads(path.read_text())
    except (FileNotFoundError, json.JSONDecodeError):
        previous = {}
    state = tick(cfg, previous, int(time.time()))
    tmp = path.with_suffix(".tmp")
    tmp.write_text(json.dumps(state))
    os.chmod(tmp, 0o640)
    tmp.replace(path)
