"""Private inline navigation. The sender of callback.message is the bot."""

import re

from aiogram.fsm.context import FSMContext
from aiogram.types import CallbackQuery, Message

from wg_bot.peers.ownership import (
    can_manage_client,
    can_view_client,
    format_owner_label,
)
from wg_bot.peers.service import ClientService, ClientServiceError
from wg_bot.telegram import views
from wg_bot.telegram.error_messages import user_facing_error
from wg_bot.telegram.handlers.common import help_text
from wg_bot.telegram.handlers.load import show_vpn_load
from wg_bot.telegram.handlers.operators import show_operators
from wg_bot.telegram.handlers.peers import (
    client_stats,
    find_client_by_pubkey,
    format_bytes,
    format_client_card,
    format_handshake,
    prompt_add_client,
    send_clients_page,
)
from wg_bot.telegram.handlers.status import cmd_drift, cmd_status, show_diagnostics
from wg_bot.telegram.private_chat import is_private_chat
from wg_bot.telegram.status_format import is_client_online
from wg_bot.users import UserManager
from wg_bot.wg_admin_client import WgAdminClient


async def show_card(message, service, um, actor, key, scope, page, action):
    client = await find_client_by_pubkey(service, key)
    if not client or not can_view_client(actor, um, client):
        await views.present(
            message,
            "Клиент больше недоступен.",
            views.keyboard([views.button("К списку", "ui:list", scope, page)]),
            edit=True,
        )
        return
    if action == "stat" and client["peer_exists"]:
        text, rows = client_stats(client, service.cfg.wg_mon_socket)
        rows.append([views.button("К карточке", "ui:card", scope, page, key)])
        await views.present(message, text, views.keyboard(*rows), edit=True, html=True)
        return
    settings = action == "edit"
    manage = can_manage_client(actor, um, client) and not client.get("issuance_pending")
    owner = format_owner_label(client.get("owner"), um) if um.is_admin(actor) else None
    online = is_client_online(client, online_threshold_sec=service.cfg.status_online_threshold_sec)
    title = "🟢 В сети" if online else "⚪ Не в сети"
    if settings and manage:
        title = "Управление клиентом"
    text = format_client_card(client, owner_label=owner, title=title)
    if client["peer_exists"] and not (settings and manage):
        text += (
            f"\nПоследняя связь: {format_handshake(client['latest_handshake'])}"
            f"\nОт клиента: {format_bytes(client['transfer_rx'])}"
            f"\nК клиенту: {format_bytes(client['transfer_tx'])}"
        )
    markup = views.card_keyboard(client, scope, page, manage=manage, settings=settings)
    await views.present(message, text, markup, edit=True, html=True)


async def cb_navigation(
    callback: CallbackQuery,
    state: FSMContext,
    service: ClientService,
    wg_admin: WgAdminClient,
    um: UserManager,
):
    actor = callback.from_user.id
    message = callback.message
    parts = (callback.data or "").split(":")
    if not isinstance(message, Message) or not is_private_chat(callback) or not um.is_user(actor):
        await callback.answer("Доступ запрещён.", show_alert=True)
        return
    admin = um.is_admin(actor)
    if (
        len(parts) > 1
        and parts[1] in {"load", "drift", "operators", "more", "diagnostics"}
        and not admin
    ):
        await callback.answer("Доступ запрещён.", show_alert=True)
        return
    if await state.get_state():
        await callback.answer(
            "Завершите текущий ввод или отмените его через /start.", show_alert=True
        )
        return
    await callback.answer()
    try:
        match parts:
            case ["ui", "status"]:
                await cmd_status(message, wg_admin, service.cfg, service, um, actor_id=actor)
            case ["ui", "more"]:
                await views.present(
                    message, "<b>Управление VPN</b>", views.more_keyboard(), edit=True, html=True
                )
            case ["ui", "help"]:
                text, markup = views.help_screen(admin)
                await views.present(message, text, markup, edit=True, html=True)
            case ["ui", "commands"]:
                back = "ui:help"
                await views.present(
                    message,
                    help_text(admin),
                    views.keyboard([views.button("Назад", back)]),
                    edit=True,
                )
            case ["ui", "load"]:
                await show_vpn_load(message, service, um, actor_id=actor)
            case ["ui", "diagnostics"]:
                await show_diagnostics(message, wg_admin, service.cfg)
            case ["ui", "drift"]:
                await cmd_drift(message, wg_admin, um, actor_id=actor)
            case ["ui", "operators", page] if re.fullmatch(r"[0-9]{1,5}", page):
                await show_operators(message, um, actor, int(page), edit=True)
            case ["ui", "add"]:
                await prompt_add_client(message, state)
            case ["ui", "list", scope, page] if valid_page(scope, page):
                await send_clients_page(
                    message, service, um, int(page), actor_id=actor, scope=scope, edit=True
                )
            case ["ui", action, scope, page, key] if (
                action in {"card", "edit", "stat"}
                and valid_page(scope, page)
                and re.fullmatch(r"[A-Za-z0-9+/]{43}=", key)
            ):
                await show_card(message, service, um, actor, key, scope, int(page), action)
            case _:
                await message.answer("Кнопка устарела. Откройте меню через /start.")
    except ClientServiceError as exc:
        await message.answer(user_facing_error(exc))


def valid_page(scope, page):
    # ui:card:online:9999:<44-byte public key> fits Telegram's 64-byte limit.
    return scope in {"all", "online"} and re.fullmatch(r"[0-9]{1,4}", page) is not None
