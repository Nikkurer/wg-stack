"""Refuse offline rendering if restarting would discard live peer configuration."""

import ipaddress
from pathlib import Path
import subprocess
import sys


def peers(config):
    records = []
    current = None
    for raw in config.splitlines():
        line = raw.partition('#')[0].strip()
        if not line:
            continue
        if line.startswith('['):
            current = {} if line.lower() == '[peer]' else None
            if current is not None:
                records.append(current)
        elif current is not None:
            key, value = line.split('=', 1)
            key = key.strip().lower()
            if key == 'allowedips':
                current.setdefault(key, set()).update(
                    str(ipaddress.ip_network(prefix.strip())) for prefix in value.split(',')
                )
            elif key in current:
                raise ValueError('duplicate peer field')
            else:
                current[key] = value.strip()
    result = {}
    for record in records:
        key = record.pop('publickey')
        if key in result:
            raise ValueError('duplicate peer')
        result[key] = record
    return result


def covered(live, disk):
    for key, settings in live.items():
        if key not in disk:
            return False
        expected = dict(disk[key])
        actual = dict(settings)
        if 'endpoint' not in expected:
            actual.pop('endpoint', None)
        if actual != expected:
            return False
    return True


def main(path):
    if not Path('/sys/class/net/wg-ru-clients').exists():
        return
    runtime = subprocess.run(
        ['docker', 'exec', 'amneziawg-wg-ru-clients', 'awg', 'showconf', 'wg-ru-clients'],
        check=True, capture_output=True, text=True,
    )
    disk = path.read_text() if path.exists() else ''
    if not covered(peers(runtime.stdout), peers(disk)):
        raise ValueError('runtime differs')


if __name__ == '__main__':
    try:
        main(Path(sys.argv[1]))
    except (OSError, ValueError, KeyError, subprocess.CalledProcessError):
        sys.exit('Cannot prove live peers are preserved on disk; migrate/compare peers before retrying.')
