"""Inline screens. Client callbacks carry the public key, filter and page."""

from collections import Counter

from aiogram.exceptions import TelegramBadRequest
from aiogram.types import InlineKeyboardButton, InlineKeyboardMarkup, Message

from wg_bot.peers.listing import paginate_clients
from wg_bot.telegram.keyboards import (
    BTN_HELP,
    BTN_VPN_LOAD,
    CB_REMOVE_ASK,
    CB_ROTATE_ASK,
    build_callback_data,
)
from wg_bot.telegram.status_format import is_client_online


def button(text, *parts):
    return InlineKeyboardButton(text=text, callback_data=build_callback_data(*parts))


def keyboard(*rows):
    return InlineKeyboardMarkup(inline_keyboard=list(rows))


async def present(
    message: Message, text: str, markup: InlineKeyboardMarkup, *, edit: bool, html: bool = False
):
    options = {"reply_markup": markup, "parse_mode": "HTML" if html else None}
    if not edit or (isinstance(message, Message) and (message.photo or message.document)):
        await message.answer(text, **options)
        return
    try:
        await message.edit_text(text, **options)
    except TelegramBadRequest as exc:
        if "message is not modified" in exc.message.lower():
            return
        if not any(
            reason in exc.message.lower()
            for reason in (
                "message to edit not found",
                "message can't be edited",
            )
        ):
            raise
        await message.answer(text, **options)


def status_keyboard(admin: bool):
    rows = [[button("Клиенты в сети", "ui:list:online:0")]]
    if admin:
        rows.append([button(BTN_VPN_LOAD, "ui:load")])
    else:
        rows.append([button("Мои клиенты", "ui:list:all:0")])
    rows.append([button("Обновить", "ui:status")])
    return keyboard(*rows)


def more_keyboard():
    return keyboard(
        [button(BTN_VPN_LOAD, "ui:load")],
        [button("🌍 Маршрутизация", "eu:page:0")],
        [button("Диагностика", "ui:diagnostics")],
        [button("Операторы", "ui:operators:0")],
        [button(BTN_HELP, "ui:help")],
        [button("К статусу", "ui:status")],
    )


def pagination(page, total, *prefix):
    row = []
    if page:
        row.append(button("Назад", *prefix, page - 1))
    row.append(button(f"{page + 1} / {total}", *prefix, page))
    if page + 1 < total:
        row.append(button("Далее", *prefix, page + 1))
    return row


def client_list(clients, threshold, page=0, scope="all", *, search=False):
    online = {c["pubkey"] for c in clients if is_client_online(c, online_threshold_sec=threshold)}
    if scope == "online":
        clients = [c for c in clients if c["pubkey"] in online]
    group, page, total = paginate_clients(clients, page)
    title = "Результаты поиска" if search else "Клиенты"
    text = f"<b>{title} · {len(clients)}</b>\n\nВ сети {len(online)} · Не в сети {len(clients) - len(online)}"
    if scope == "online":
        text = f"🟢 <b>Клиенты в сети · {len(clients)}</b>"
    if not clients:
        text += (
            "\n\nСейчас никто не подключён."
            if scope == "online"
            else "\n\nДобавьте первого клиента."
        )
    rows = []
    names = Counter(" ".join(c["name"].split())[:30] for c in clients)
    for c in group:
        state = "в сети" if c["pubkey"] in online else "офлайн"
        name = " ".join(c["name"].split())[:30]
        if names[name] > 1 or not name:
            name = f"{name[:18]} · {c['ip'] or c['pubkey'][:8]}"
        rows.append([button(f"{name} · {state}", "ui:card", scope, page, c["pubkey"])])
    if search and total > 1:
        text += f"\nПоказаны первые {len(group)}. Уточните запрос."
    elif total > 1:
        rows.append(pagination(page, total, "ui:list", scope))
    if scope == "online" or search:
        rows.append([button("Все клиенты", "ui:list:all:0")])
    else:
        rows.append([button("Добавить клиента", "ui:add")])
    rows.append([button("К статусу", "ui:status")])
    return text, keyboard(*rows)


def card_keyboard(c, scope, page, *, manage, settings):
    key = c["pubkey"]
    local = c["peer_exists"] and c["has_local_conf"] and c["storage_name"]
    rows = []
    if settings and manage:
        if local:
            rows.append([button("Сменить ключи", CB_ROTATE_ASK, key)])
        rows.append([button("Удалить клиента", CB_REMOVE_ASK, key)])
        rows.append([button("К карточке", "ui:card", scope, page, key)])
    else:
        if c["peer_exists"]:
            rows.append([button("Статистика", "ui:stat", scope, page, key)])
        if manage and local:
            rows.append([button("Получить профиль", "profile", key)])
        if manage:
            rows.append([button("Управление клиентом", "ui:edit", scope, page, key)])
    rows.append([button("К списку", "ui:list", scope, page)])
    return keyboard(*rows)


def help_screen(admin: bool):
    text = (
        "<b>Как подключиться</b>\n\n"
        "Добавьте клиента и укажите имя устройства. "
        "Импортируйте файл .conf в приложение VPN или отсканируйте QR-код.\n\n"
        "<i>Храните файл и QR-код в секрете.</i>"
    )
    return text, keyboard(
        [button("Добавить клиента", "ui:add")],
        [button("Все команды", "ui:commands")],
        [button("К управлению", "ui:more")] if admin else [button("К статусу", "ui:status")],
    )


def clients_back():
    return keyboard([button("К списку", "ui:list:all:0")])


def operators_back():
    return keyboard([button("К операторам", "ui:operators:0")])
