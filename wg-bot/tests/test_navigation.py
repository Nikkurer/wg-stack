"""Exercise the Telegram event path without a Telegram connection."""

import time
from functools import partial
from types import SimpleNamespace
from unittest.mock import AsyncMock, Mock

import pytest
from aiogram import Bot, Dispatcher
from aiogram.exceptions import TelegramBadRequest
from aiogram.methods import AnswerCallbackQuery, EditMessageText, SendMessage
from aiogram.types import Update

from wg_bot.telegram import views
from wg_bot.telegram.delivery import send_client_profile
from wg_bot.telegram.handlers.common import cmd_start, handle_menu
from wg_bot.telegram.handlers.navigation import cb_navigation
from wg_bot.telegram.keyboards import BTN_ADD_CLIENT, BTN_HELP, BTN_MORE, main_menu
from wg_bot.wg_admin_client import DriftReport, InterfaceStatus


def client(index):
    return {
        "name": f"phone-{index}",
        "pubkey": f"{index:043d}=",
        "storage_name": "phone",
        "owner": 42,
        "ip": f"10.0.0.{index}",
        "ip_v6": "",
        "endpoint": "",
        "transfer_tx": 1200,
        "transfer_rx": 300,
        "latest_handshake": time.time(),
        "peer_exists": True,
        "has_local_conf": True,
    }


def actions(markup):
    return [b.callback_data for row in markup.inline_keyboard for b in row]


@pytest.fixture
def ui(monkeypatch):
    monkeypatch.delenv("WGBOT_UI", raising=False)
    bot = Bot(token="123456:fake")
    bot.session = AsyncMock()
    dp = Dispatcher()
    um = Mock()
    um.is_user.side_effect = lambda uid: uid == 42
    um.is_admin.return_value = False
    um.list_users.return_value = []
    clients = [client(i) for i in range(1, 10)]
    service = SimpleNamespace(
        cfg=SimpleNamespace(
            status_online_threshold_sec=180,
            client_endpoint=lambda: "vpn.example:443",
            wg_mon_socket=None,
            wg_health_enabled=False,
        ),
        list_clients_merged=AsyncMock(return_value=clients),
    )
    api = SimpleNamespace(
        interface_status=AsyncMock(return_value=InterfaceStatus("wg0", "", "UP")),
        detect_drift=AsyncMock(return_value=DriftReport(True)),
    )
    dp.callback_query.register(partial(cb_navigation, service=service, wg_admin=api, um=um))
    dp.message.register(partial(cmd_start, service=service, wg_admin=api, um=um))

    async def press(data, *, photo=False):
        bot.session.reset_mock()
        actor = {"id": 42, "first_name": "User", "is_bot": False}
        msg = {
            "chat": {"id": 42, "type": "private"},
            "message_id": 45,
            "date": 12345,
            "from": {"id": bot.id, "first_name": "Bot", "is_bot": True},
            "text": "VPN",
        }
        if photo:
            del msg["text"]
            msg["photo"] = [dict(file_id="file", file_unique_id="id", width=512, height=512)]
        if data == "/start":
            msg.update({"from": actor, "text": data})
            update = Update(update_id=1, message=msg)
        else:
            update = Update(
                update_id=2,
                callback_query={
                    "id": "test",
                    "from": actor,
                    "message": msg,
                    "chat_instance": "test",
                    "data": data,
                },
            )
        await dp.feed_update(bot, update)
        calls = [call.args[1] for call in bot.session.await_args_list]
        if data != "/start":
            assert isinstance(calls[0], AnswerCallbackQuery)
        return calls[-1]

    return SimpleNamespace(press=press, clients=clients, um=um, api=api, cfg=service.cfg, bot=bot)


@pytest.mark.parametrize("admin", [True, False])
def test_compact_role_menu(ui, admin):
    rows = main_menu(is_admin=admin).keyboard
    assert len(rows) == 2
    assert [b.text for b in rows[1]] == [BTN_ADD_CLIENT, BTN_MORE if admin else BTN_HELP]
    assert ("ui:load" in actions(views.status_keyboard(admin))) is admin


async def test_start_refresh_and_visibility(ui):
    ui.clients[0]["owner"] = 99
    start = await ui.press("/start")
    assert isinstance(start, SendMessage)
    assert "8 из 8" in start.text
    refresh = await ui.press("ui:status")
    assert isinstance(refresh, EditMessageText)
    assert "wg0" not in refresh.text
    ui.api.detect_drift.assert_not_called()
    ui.um.is_admin.return_value = True
    refresh = await ui.press("ui:status")
    assert "wg0" not in refresh.text and "9 из 9" in refresh.text
    assert "vpn.example" not in refresh.text and "МСК" in refresh.text
    assert refresh.parse_mode == "HTML"
    ui.api.detect_drift.assert_not_called()
    details = await ui.press("ui:diagnostics")
    assert "wg0" in details.text and "vpn.example:443" in details.text
    ui.api.detect_drift.assert_awaited_once()


async def test_navigate_by_key_and_return_to_filtered_page(ui):
    listing = await ui.press("ui:list:online:1")
    assert isinstance(listing, EditMessageText)
    key = ui.clients[-1]["pubkey"]
    open_card = actions(listing.reply_markup)[0]
    assert open_card.endswith(key)
    ui.clients.reverse()
    card = await ui.press(open_card)
    assert "phone-9" in card.text
    buttons = actions(card.reply_markup)
    assert not any(b.startswith(("rotate:", "remove:")) for b in buttons)
    assert buttons[-1] == "ui:list:online:1"
    stats = await ui.press(buttons[0])
    assert actions(stats.reply_markup) == [open_card]
    settings = await ui.press(f"ui:edit:online:1:{key}")
    assert actions(settings.reply_markup) == [
        f"rotate:ask:{key}",
        f"remove:ask:{key}",
        open_card,
        "ui:list:online:1",
    ]
    ui.clients.pop(0)
    stale = await ui.press(open_card)
    assert "phone-9" not in stale.text
    page = await ui.press(actions(stale.reply_markup)[0])
    assert len(actions(page.reply_markup)) == 10


async def test_recheck_ownership_and_pending_issue(ui):
    c = ui.clients[0]
    c["issuance_pending"] = True
    data = f"ui:edit:all:0:{c['pubkey']}"
    card = await ui.press(data)
    assert len(actions(card.reply_markup)) == 2
    c["owner"] = 123
    denied = await ui.press(data)
    assert c["name"] not in denied.text
    assert actions(denied.reply_markup) == ["ui:list:all:0"]


@pytest.mark.parametrize(
    "data", ["ui:diagnostics", "ui:load", "ui:drift", "ui:operators:0", "ui:more"]
)
async def test_admin_only(ui, data):
    denied = await ui.press(data)
    assert isinstance(denied, AnswerCallbackQuery) and denied.show_alert


async def test_operators_and_add_client(ui):
    ui.um.is_admin.return_value = True
    ui.um.list_users.return_value = [{"id": 12, "first_name": "Alex", "role": "user"}]
    operators = await ui.press("ui:operators:0")
    assert "Alex" in operators.text
    assert "userremove:ask:12" in actions(operators.reply_markup)
    add = await ui.press("ui:add")
    assert "Введите имя" in add.text


async def test_online_empty_and_malformed_button(ui):
    for c in ui.clients:
        c["latest_handshake"] = None
    listing = await ui.press("ui:list:online:0")
    assert actions(listing.reply_markup) == ["ui:list:all:0", "ui:status"]
    assert "устарела" in (await ui.press("ui:edit:all:-1:bad")).text


async def test_unchanged_message_and_deleted_message():
    msg = AsyncMock()
    for reason in ("message is not modified", "message to edit not found"):
        msg.edit_text.side_effect = TelegramBadRequest(method=Mock(), message=reason)
        await views.present(msg, "VPN", views.status_keyboard(False), edit=True)
    msg.answer.assert_awaited_once()


async def test_active_dialog_requires_cancel_or_restart(ui):
    await ui.press("ui:add")
    blocked = await ui.press("ui:status")
    assert blocked.show_alert and "/start" in blocked.text
    await ui.press("/start")
    assert isinstance(await ui.press("ui:status"), EditMessageText)


async def test_revoked_access(ui):
    ui.um.is_user.side_effect = None
    ui.um.is_user.return_value = False
    denied = await ui.press("ui:status")
    assert denied.show_alert
    ui.api.interface_status.assert_not_called()


async def test_admin_extra_actions_use_callback_actor(ui):
    ui.um.is_admin.side_effect = lambda uid: uid == 42
    more = await ui.press("ui:more")
    assert "ui:load" in actions(more.reply_markup)
    assert "не настроен" in (await ui.press("ui:load")).text
    assert "совпадают" in (await ui.press("ui:drift")).text
    ui.api.detect_drift.assert_awaited_once()


async def test_classic_start(ui, monkeypatch):
    monkeypatch.setenv("WGBOT_UI", "classic")
    ui.um.is_admin.return_value = True
    menu = await ui.press("/start")
    assert len(menu.reply_markup.keyboard) == 5
    ui.api.interface_status.assert_not_called()


def test_max_page_and_callback_size():
    c = client(1)
    kb = views.card_keyboard(c, "online", 9999, manage=True, settings=False)
    assert max(len(data.encode()) for data in actions(kb)) == 64


@pytest.mark.parametrize(
    "failed,expected",
    [
        (None, "🟢 VPN работает"),
        ("eu6", "Выходной узел · недоступен"),
        ("client", "Входной узел · недоступен"),
        ("dns", "перебоями"),
    ],
)
async def test_live_gateway_checks(ui, monkeypatch, failed, expected):
    checks = {
        name: {"failures": 3 if failed == name else 0}
        for name in ("wg-ru-clients", "client", "wg-ru-eu", "tunnel", "eu4", "eu6", "dns")
    }
    fetch = AsyncMock(return_value=checks)
    monkeypatch.setattr("wg_bot.telegram.handlers.status.fetch_health", fetch)
    ui.cfg.wg_health_enabled = True
    ui.cfg.wg_mon_socket = "/monitor"
    await ui.press("ui:status")
    fetch.assert_not_called()
    ui.um.is_admin.return_value = True
    status = await ui.press("ui:status")
    assert expected in status.text
    fetch.assert_awaited_once_with("/monitor")
    if failed:
        assert "🟢 VPN работает" not in status.text


async def test_unavailable_health_keeps_client_count(ui, monkeypatch):
    ui.um.is_admin.return_value = True
    ui.cfg.wg_health_enabled = True
    ui.cfg.wg_mon_socket = "/monitor"
    monkeypatch.setattr(
        "wg_bot.telegram.handlers.status.fetch_health", AsyncMock(side_effect=ValueError)
    )
    status = await ui.press("ui:status")
    assert "нет данных" in status.text and "9 из 9" in status.text
    assert "🟢 VPN работает" not in status.text


async def test_escaped_names_and_help(ui):
    c = ui.clients[0]
    c["name"] = "One <two> & three"
    for action in ("card", "stat", "edit"):
        card = await ui.press(f"ui:{action}:all:0:{c['pubkey']}")
        assert "One &lt;two&gt; &amp; three" in card.text
        assert card.parse_mode == "HTML"
    guide = await ui.press("ui:help")
    assert "ui:commands" in actions(guide.reply_markup)
    commands = await ui.press("ui:commands")
    assert "/addclient" in commands.text and "/adduser" not in commands.text
    assert commands.parse_mode is None


async def test_temporary_keyboard_message_removed(ui):
    pending = AsyncMock()
    ui.bot.session.return_value = pending
    await ui.press("/start")
    pending.delete.assert_awaited_once()
    first, second = [call.args[1] for call in ui.bot.session.await_args_list]
    assert first.disable_notification
    assert [b.text for b in first.reply_markup.keyboard[0]] == ["Статус", "Клиенты"]
    assert "ui:status" in actions(second.reply_markup)


@pytest.mark.parametrize("text", ["➕ Клиент", "＋ Клиент"])
async def test_old_and_new_keyboards_enter_same_dialog(ui, text):
    msg = SimpleNamespace(text=text, from_user=SimpleNamespace(id=42), answer=AsyncMock())
    state = AsyncMock()
    await handle_menu(msg, state, ui.api, ui.cfg, None, ui.um)
    state.set_state.assert_awaited_once()
    assert "Имя клиента" in msg.answer.await_args.args[0]


async def test_profile_and_chart_return_to_text(ui):
    profile = SimpleNamespace(
        record=SimpleNamespace(name="phone", pubkey=ui.clients[0]["pubkey"]), conf_text="sample"
    )
    msg = AsyncMock()

    async def deliver(result, send_document, send_qr):
        await send_document(result)
        await send_qr(result)

    await send_client_profile(msg, SimpleNamespace(deliver_profile=deliver), profile)
    assert msg.answer_document.await_args.kwargs["document"].filename == "phone.conf"
    links = actions(msg.answer_photo.await_args.kwargs["reply_markup"])
    for callback in links + ["ui:status"]:
        response = await ui.press(callback, photo=True)
        assert isinstance(response, SendMessage)
        assert response.parse_mode == "HTML"
