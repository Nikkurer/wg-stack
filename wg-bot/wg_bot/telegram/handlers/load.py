"""Admin-only VPN load report and its inline controls."""

import asyncio
from datetime import datetime

import httpx
from aiogram.types import (
    BufferedInputFile,
    CallbackQuery,
    InlineKeyboardButton,
    InlineKeyboardMarkup,
    InputMediaPhoto,
    Message,
)

from wg_bot.load_chart import DIRECTIONS, MOSCOW, vpn_load_png
from wg_bot.peers.service import ClientService, ClientServiceError
from wg_bot.telegram.keyboards import build_callback_data
from wg_bot.telegram.private_chat import is_private_chat
from wg_bot.traffic import fetch_vpn_load
from wg_bot.users import UserManager

CB_LOAD = "vpn-load"
PERIODS = {"1h": "1 ч", "24h": "24 ч", "7d": "7 дн", "30d": "30 дн"}


def _keyboard(period, direction):
    return InlineKeyboardMarkup(inline_keyboard=[
        [
            InlineKeyboardButton(text=("✓ " if item == period else "") + label,
                                 callback_data=build_callback_data(CB_LOAD, item, direction))
            for item, label in PERIODS.items()
        ],
        [
            InlineKeyboardButton(text=("✓ " if item == direction else "") + label,
                                 callback_data=build_callback_data(CB_LOAD, period, item))
            for item, label in DIRECTIONS.items()
        ],
        [InlineKeyboardButton(text="Обновить", callback_data=build_callback_data(CB_LOAD, period, direction))],
    ])


async def show_vpn_load(message: Message, service: ClientService, um: UserManager, *, actor_id=None):
    if not is_private_chat(message) or not um.is_admin(message.from_user.id if actor_id is None else actor_id):
        await message.answer("Access denied.")
        return
    await _show_report(message, service, "24h", "both")


async def cb_vpn_load(callback: CallbackQuery, service: ClientService, um: UserManager):
    if not is_private_chat(callback) or not um.is_admin(callback.from_user.id):
        await callback.answer("Access denied.", show_alert=True)
        return
    parts = (callback.data or "").split(":")
    if len(parts) != 3 or parts[1] not in PERIODS or parts[2] not in DIRECTIONS or not isinstance(callback.message, Message):
        await callback.answer("Отчёт недоступен.", show_alert=True)
        return
    await callback.answer()
    await _show_report(callback.message, service, *parts[1:], edit=True)


async def _show_report(message, service, period, direction, *, edit=False):
    socket_path = service.cfg.wg_mon_socket
    if not socket_path:
        await message.answer("Сбор истории трафика не настроен.")
        return
    try:
        report = await fetch_vpn_load(socket_path, period)
    except (httpx.HTTPError, ValueError):
        await message.answer("История нагрузки VPN временно недоступна.")
        return
    try:
        profiles = await service.list_clients_merged()
    except ClientServiceError:
        profiles = []
    names = {client["pubkey"]: client["display_name"] for client in profiles}
    png = await asyncio.to_thread(vpn_load_png, report, names, direction)
    start, end = (datetime.fromtimestamp(report[key], MOSCOW) for key in ("start", "end"))
    caption = (
        f"Нагрузка VPN · {PERIODS[period]} · {DIRECTIONS[direction]}\n"
        f"{start:%d.%m.%Y %H:%M} — {end:%d.%m.%Y %H:%M} МСК\n"
        f"Средняя скорость за {report['resolution'] // 60} мин. "
        "Сумма по доступным замерам. Пропуски показаны разрывами."
    )
    photo = BufferedInputFile(png, filename="vpn-load.png")
    markup = _keyboard(period, direction)
    if edit:
        await message.edit_media(InputMediaPhoto(media=photo, caption=caption), reply_markup=markup)
    else:
        await message.answer_photo(photo, caption=caption, reply_markup=markup, protect_content=True)
