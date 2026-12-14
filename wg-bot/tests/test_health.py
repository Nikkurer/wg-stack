from types import SimpleNamespace
from unittest.mock import AsyncMock, patch

import httpx
import pytest

from wg_bot.health import Alerts, cmd_health


def response(failures, recovered=0):
    return {"dns": {"failures": failures, "since": 100 if failures else 0,
                    "checked": 300, "recovered": recovered}}


@pytest.mark.asyncio
async def test_delivery_is_per_superadmin_and_survives_restart(tmp_path):
    cfg = SimpleNamespace(allowed_users=[1, 2], wg_mon_socket="sock")
    bot = AsyncMock()
    bot.send_message.side_effect = [TimeoutError(), None, None, None, None]
    state = tmp_path / "alerts.json"
    values = [response(n) for n in (1, 2, 3, 3, 4)] + [response(0, 400)] * 2
    with patch("wg_bot.health.fetch_health", side_effect=values):
        for count in (0, 0, 2, 3, 3, 5, 5):
            await Alerts(state).poll(bot, cfg)
            assert bot.send_message.await_count == count
    calls = bot.send_message.await_args_list
    assert calls[0].args[0] == calls[2].args[0]
    assert "5 мин 0 с" in calls[-1].args[1]


@pytest.mark.asyncio
async def test_no_false_recovery_when_monitor_missing(tmp_path):
    cfg = SimpleNamespace(allowed_users=[1], wg_mon_socket="sock")
    alerts = Alerts(tmp_path / "alerts.json")
    bot = AsyncMock()
    values = [response(3)] + [httpx.ConnectError("offline")] * 4 + [response(4)]
    with patch("wg_bot.health.fetch_health", side_effect=values):
        for count in (1, 1, 1, 2, 2, 3):
            await alerts.poll(bot, cfg)
            assert bot.send_message.await_count == count
    assert "Данные мониторинга" in bot.send_message.await_args.args[1]
    assert "DNS" not in bot.send_message.await_args.args[1]


@pytest.mark.asyncio
@pytest.mark.parametrize("private,admin", [(False, True), (True, False), (True, True)])
async def test_health_access(private, admin):
    message = SimpleNamespace(chat=SimpleNamespace(type="private" if private else "group"),
                              from_user=SimpleNamespace(id=1), answer=AsyncMock())
    cfg = SimpleNamespace(wg_health_enabled=True, wg_mon_socket="sock")
    with patch("wg_bot.health.fetch_health", return_value=response(1)) as fetch:
        await cmd_health(message, cfg, SimpleNamespace(is_admin=lambda uid: admin))
        assert fetch.await_count == int(private and admin)
        assert ("🟡" if private and admin else "Access denied") in message.answer.await_args.args[0]
