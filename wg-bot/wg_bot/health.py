"""Read-only VPN health API and incident delivery to configured superadmins."""
import asyncio
import json
import logging
import time
from pathlib import Path

import httpx
from aiogram.exceptions import TelegramAPIError

from wg_bot.telegram.private_chat import is_private_chat

log = logging.getLogger(__name__)
LABELS = {
    "wg-ru-clients": "Интерфейс клиентов RU",
    "wg-ru-eu": "Интерфейс RU → EU",
    "tunnel": "Туннель RU → EU",
    "client": "Клиент → шлюз RU",
    "dns": "DNS через VPN",
    "bgp": "BGP antifilter",
    "eu4": "Выход EU IPv4",
    "eu6": "Выход EU IPv6",
    "ru4": "Выход RU IPv4 (myip.ru)",
    "monitor": "Данные мониторинга",
}


async def fetch_health(socket):
    async with httpx.AsyncClient(
        transport=httpx.AsyncHTTPTransport(uds=socket), timeout=5,
    ) as client:
        response = await client.get("http://wg-mon/v1/health")
    response.raise_for_status()
    checks = response.json()
    if not isinstance(checks, dict) or not checks:
        raise ValueError("Missing checks")
    for item in checks.values():
        if not isinstance(item, dict) or any(
            type(item.get(field)) is not int or item[field] < 0
            for field in ("checked", "failures", "since", "recovered")
        ):
            raise ValueError("Invalid check")
    return checks


def duration(seconds):
    minutes, seconds = divmod(max(0, seconds), 60)
    return f"{minutes} мин {seconds} с"


async def cmd_health(message, cfg, um):
    if not is_private_chat(message) or not um.is_admin(message.from_user.id):
        await message.answer("Access denied.")
        return
    if not cfg.wg_health_enabled or not cfg.wg_mon_socket:
        await message.answer("Мониторинг VPN не включён.")
        return
    try:
        checks = await fetch_health(cfg.wg_mon_socket)
    except (httpx.HTTPError, ValueError):
        await message.answer("Свежих данных мониторинга нет. Проверьте wg-mon и wg-health.timer.")
        return
    lines = ["<b>Диагностика VPN</b>", ""]
    now = int(time.time())
    for name, label in LABELS.items():
        if name not in checks:
            continue
        item = checks[name]
        count = item["failures"]
        icon = "🔴" if count >= 3 else "🟡" if count else "🟢"
        detail = f"ошибок подряд {count}" if count else "в норме"
        lines.append(f"{icon} {label} · {detail} · {max(0, now - item['checked'])} с назад")
    await message.answer("\n".join(lines), parse_mode="HTML")


class Alerts:
    def __init__(self, path):
        self.path = Path(path)
        try:
            self.open = json.loads(self.path.read_text())
        except FileNotFoundError:
            self.open = {}
        except json.JSONDecodeError:
            log.error("Unreadable VPN incident state")
            self.open = {}
        self.misses = 0
        self.missing_since = 0

    async def poll(self, bot, cfg):
        now = int(time.time())
        try:
            checks = await fetch_health(cfg.wg_mon_socket)
        except (httpx.HTTPError, ValueError):
            if not self.misses:
                self.missing_since = now
            self.misses += 1
            checks = {}
        else:
            self.misses = 0
        checks["monitor"] = {
            "failures": self.misses, "since": self.missing_since, "recovered": 0 if self.misses else now,
        }
        for uid in set(cfg.allowed_users):
            if uid <= 0:
                continue
            active = self.open.get(str(uid), {}).copy()
            lines = []
            for name, label in LABELS.items():
                if name not in checks:
                    continue
                item = checks[name]
                started = active.get(name)
                recovered = item["recovered"]
                # A complete recovery and another incident can occur between polls.
                if started and recovered >= started:
                    lines.append(f"🟢 {label} · восстановлено за {duration(recovered - started)}")
                    del active[name]
                if item["failures"] >= 3 and name not in active:
                    active[name] = item["since"]
                    lines.append(f"🔴 {label} · ошибок подряд {item['failures']}")
            if not lines:
                continue
            try:
                await bot.send_message(uid, "\n".join(lines), protect_content=True)
            except (TelegramAPIError, asyncio.TimeoutError):
                log.warning("VPN notification failed for %s", uid)
                continue
            self.open[str(uid)] = active
            tmp = self.path.with_suffix(".tmp")
            tmp.write_text(json.dumps(self.open))
            tmp.replace(self.path)


async def watch_health(bot, cfg):
    alerts = Alerts(Path(cfg.users_file).with_name("vpn-health.json"))
    while True:
        try:
            await alerts.poll(bot, cfg)
        except Exception:
            log.exception("VPN health notification cycle failed")
        await asyncio.sleep(60)
