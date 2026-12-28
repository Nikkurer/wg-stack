from io import BytesIO
from types import SimpleNamespace
from unittest.mock import AsyncMock

import pytest
from PIL import Image

from wg_bot.load_chart import _smooth_run, cumulative_traffic, load_rates, vpn_load_png
from wg_bot.telegram.command_menu import ADMIN_COMMANDS, VIEWER_COMMANDS
from wg_bot.telegram.handlers import load
from wg_bot.telegram.keyboards import BTN_VPN_LOAD, main_menu


@pytest.fixture
def report():
    return {
        "start": 60,
        "end": 240,
        "resolution": 60,
        "clients": [
            {"public_key": "one", "series": [{"rx": 7_500_000, "tx": 15_000_000}, None, None]},
            {"public_key": "two", "series": [{"rx": 15_000_000, "tx": 7_500_000}, {"rx": 0, "tx": 0}, None]},
        ],
    }


def test_vpn_load_rates_and_png(report):
    assert load_rates(report, "both") == ([6, 0, None], [[3, None, None], [3, 0, None]])
    assert load_rates(report, "rx") == ([3, 0, None], [[1, None, None], [2, 0, None]])
    assert load_rates(report, "tx") == ([3, 0, None], [[2, None, None], [1, 0, None]])
    with Image.open(BytesIO(vpn_load_png(report, {"one": "Телефон"}, "both"))) as image:
        assert image.format == "PNG"
        assert image.width == 1600
        assert image.height > 980


def test_smooth_run_preserves_samples_and_local_extrema():
    points = [(0, 40), (30, 39), (60, 2), (90, 60), (120, 60), (150, 45)]
    curve = _smooth_run(points, scale=3)
    assert len(curve) > len(points)
    assert all(point in curve for point in points)
    for (x, y), (next_x, next_y) in zip(points, points[1:]):
        assert all(
            min(y, next_y) <= value <= max(y, next_y)
            for position, value in curve
            if x <= position <= next_x
        )


def test_vpn_load_menu_is_admin_only(monkeypatch):
    monkeypatch.setenv("WGBOT_UI", "classic")
    for admin in (True, False):
        menu = main_menu(is_admin=admin)
        assert any(button.text == BTN_VPN_LOAD for row in menu.keyboard for button in row) is admin
        assert menu.is_persistent is admin
    assert "vpnload" in {command.command for command in ADMIN_COMMANDS}
    assert "vpnload" not in {command.command for command in VIEWER_COMMANDS}


@pytest.mark.asyncio
@pytest.mark.parametrize("admin,chat", [(False, "private"), (True, "group")])
async def test_vpn_load_blocks_menu_and_callbacks(admin, chat, monkeypatch):
    render = AsyncMock()
    monkeypatch.setattr(load, "_show_report", render)
    um = SimpleNamespace(is_admin=lambda _: admin)
    user = SimpleNamespace(id=1)
    message = SimpleNamespace(chat=SimpleNamespace(type=chat), from_user=user, answer=AsyncMock())
    callback = SimpleNamespace(message=message, from_user=user, data="vpn-load:24h:traffic:1", answer=AsyncMock())
    await load.show_vpn_load(message, None, um)
    await load.cb_vpn_load(callback, None, um)
    message.answer.assert_awaited_once()
    callback.answer.assert_awaited_once()
    render.assert_not_called()


@pytest.mark.asyncio
async def test_vpn_load_refresh_edits_media_with_selected_options(monkeypatch, report):
    fetch = AsyncMock(return_value=report)
    monkeypatch.setattr(load, "fetch_vpn_load", fetch)
    service = SimpleNamespace(cfg=SimpleNamespace(wg_mon_socket="/mon.sock"), list_clients_merged=AsyncMock(return_value=[]))
    message = SimpleNamespace(edit_media=AsyncMock())
    await load._show_report(message, service, "1h", "tx", edit=True)
    fetch.assert_awaited_once_with("/mon.sock", "1h")
    media, = message.edit_media.call_args.args
    assert "К клиентам" in media.caption
    keyboard = message.edit_media.call_args.kwargs["reply_markup"].inline_keyboard
    assert keyboard[-1][0].callback_data == "vpn-load:1h:tx"
    assert keyboard[-2][0].callback_data == "vpn-load:1h:traffic"


@pytest.mark.asyncio
async def test_client_traffic_summary_ranks_measured_clients(monkeypatch, report):
    report["clients"][1]["series"][1] = {"rx": 0, "tx": 1_000_000}
    report["clients"].append({"public_key": "missing", "series": [None, None, None]})
    monkeypatch.setattr(load, "fetch_vpn_load", AsyncMock(return_value=report))
    service = SimpleNamespace(
        cfg=SimpleNamespace(wg_mon_socket="/mon.sock"),
        list_clients_merged=AsyncMock(return_value=[
            {"pubkey": "two", "display_name": "<Телефон>"},
        ]),
    )
    message = SimpleNamespace(answer=AsyncMock())
    await load._show_report(message, service, "24h", "traffic")

    body, = message.answer.call_args.args
    assert "1. <b>&lt;Телефон&gt;</b>" in body
    assert "2. <b>one…</b>" in body
    assert "(66%)" in body
    assert "Всего по всем клиентам · 43.87 MiB" in body
    assert "От клиентов 21.46 MiB · К клиентам 22.41 MiB" in body
    assert "missing" not in body
    assert message.answer.call_args.kwargs["protect_content"]
    keyboard = message.answer.call_args.kwargs["reply_markup"].inline_keyboard
    assert keyboard[-1][0].callback_data == "vpn-load:24h:cumulative"


@pytest.mark.asyncio
async def test_cumulative_traffic_plot_uses_measured_bytes(monkeypatch, report):
    report["clients"][1]["series"][1] = {"rx": 0, "tx": 1_000_000}
    report["clients"].append({"public_key": "missing", "series": [None] * 3})
    assert cumulative_traffic(report) == [
        ("one", [0, 22_500_000, 22_500_000, 22_500_000]),
        ("two", [0, 22_500_000, 23_500_000, 23_500_000]),
    ]
    monkeypatch.setattr(load, "fetch_vpn_load", AsyncMock(return_value=report))
    service = SimpleNamespace(
        cfg=SimpleNamespace(wg_mon_socket="/mon.sock"),
        list_clients_merged=AsyncMock(return_value=[]),
    )
    message = SimpleNamespace(answer_photo=AsyncMock())
    await load._show_report(message, service, "24h", "cumulative")

    photo, = message.answer_photo.call_args.args
    options = message.answer_photo.call_args.kwargs
    assert "Всего по всем клиентам · 43.87 MiB" in options["caption"]
    assert options["protect_content"]
    with Image.open(BytesIO(photo.data)) as image:
        assert image.format == "PNG"
        assert image.getpixel((1400, 400)) != image.getpixel((1400, 200))
