"""Admin-only VPN load report and its inline controls."""

import asyncio
from datetime import datetime
from html import escape

import httpx
from aiogram.types import (
    BufferedInputFile,
    CallbackQuery,
    InlineKeyboardButton,
    InlineKeyboardMarkup,
    InputMediaPhoto,
    Message,
)

from wg_bot.load_chart import (
    DIRECTIONS,
    MOSCOW,
    cumulative_traffic,
    cumulative_traffic_png,
    load_rates,
    vpn_load_png,
)
from wg_bot.peers.service import ClientService, ClientServiceError
from wg_bot.telegram import views
from wg_bot.telegram.handlers.peers import format_bytes
from wg_bot.telegram.keyboards import build_callback_data, compact_ui
from wg_bot.telegram.private_chat import is_private_chat
from wg_bot.traffic import fetch_vpn_load
from wg_bot.users import UserManager

CB_LOAD = "vpn-load"
PERIODS = {"1h": "1 ч", "24h": "24 ч", "7d": "7 дн", "30d": "30 дн"}
PAGE_SIZE = 8


def _keyboard(period, direction):
    return InlineKeyboardMarkup(
        inline_keyboard=[
            [
                InlineKeyboardButton(
                    text=("✓ " if item == period else "") + label,
                    callback_data=build_callback_data(CB_LOAD, item, direction),
                )
                for item, label in PERIODS.items()
            ],
            [
                InlineKeyboardButton(
                    text=("✓ " if item == direction else "") + label,
                    callback_data=build_callback_data(CB_LOAD, period, item),
                )
                for item, label in DIRECTIONS.items()
            ],
            [views.button("Трафик по клиентам", CB_LOAD, period, "traffic")],
            [
                views.button("Обновить", CB_LOAD, period, direction),
                views.button("К статусу", "ui:status"),
            ],
        ]
    )


async def show_vpn_load(
    message: Message, service: ClientService, um: UserManager, *, actor_id=None
):
    if not is_private_chat(message) or not um.is_admin(
        message.from_user.id if actor_id is None else actor_id
    ):
        await message.answer("Доступ запрещён.")
        return
    await _show_report(message, service, "1h" if compact_ui() else "24h", "both")


async def cb_vpn_load(callback: CallbackQuery, service: ClientService, um: UserManager):
    if not is_private_chat(callback) or not um.is_admin(callback.from_user.id):
        await callback.answer("Доступ запрещён.", show_alert=True)
        return
    parts = (callback.data or "").split(":")
    if (
        len(parts) not in (3, 4)
        or parts[1] not in PERIODS
        or not isinstance(callback.message, Message)
    ):
        await callback.answer("Отчёт недоступен.", show_alert=True)
        return
    _, period, mode, *page_arg = parts
    if mode == "traffic":
        try:
            page = int(page_arg[0]) if page_arg else 0
        except ValueError:
            await callback.answer("Отчёт недоступен.", show_alert=True)
            return
        await callback.answer()
        await _show_report(
            callback.message, service, period, mode, edit=bool(page_arg), page=page,
        )
    elif mode == "cumulative" and not page_arg:
        await callback.answer()
        await _show_report(callback.message, service, period, mode, edit=bool(callback.message.photo))
    elif mode in DIRECTIONS and not page_arg:
        await callback.answer()
        await _show_report(callback.message, service, period, mode, edit=True)
    else:
        await callback.answer("Отчёт недоступен.", show_alert=True)


async def _show_report(message, service, period, direction, *, edit=False, page=0):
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
    start, end = (datetime.fromtimestamp(report[key], MOSCOW) for key in ("start", "end"))
    if direction == "traffic":
        body, markup = _traffic_summary(report, names, period, page, start, end)
        if edit:
            await views.present(message, body, markup, edit=True, html=True)
        else:
            await message.answer(body, parse_mode="HTML", reply_markup=markup, protect_content=True)
        return
    interval = f"<i>{start:%d.%m %H:%M} – {end:%d.%m %H:%M} МСК</i>"
    if direction == "cumulative":
        series = cumulative_traffic(report)
        total = sum(values[-1] for _, values in series)
        headline = f"Всего по всем клиентам · {format_bytes(total)}" if series else "За этот период замеров нет"
        caption = (
            f"<b>{headline}</b>\n"
            f"Накопленный трафик · {PERIODS[period]}\n{interval}\n"
            "Учтены завершённые интервалы с замерами. Верхняя граница — сумма по клиентам."
        )
        png = await asyncio.to_thread(cumulative_traffic_png, report, names, series, format_bytes)
        photo = BufferedInputFile(png, filename="cumulative-traffic.png")
        markup = views.keyboard(
            [views.button(label, CB_LOAD, item, "cumulative")
             for item, label in PERIODS.items() if item != period],
            [views.button("Обновить", CB_LOAD, period, "cumulative"),
             views.button("К сводке", CB_LOAD, period, "traffic")],
        )
    else:
        png = await asyncio.to_thread(vpn_load_png, report, names, direction)
        totals, _ = load_rates(report, direction)
        speed = (
            f"{totals[-1]:.3g} Мбит/с" if totals and totals[-1] is not None else "Нет свежего замера"
        )
        caption = (
            f"<b>{speed}</b> · {DIRECTIONS[direction]}\n"
            f"За последние {report['resolution'] // 60} мин по доступным замерам\n\n"
            f"Нагрузка VPN · {PERIODS[period]}\n{interval}"
        )
        photo = BufferedInputFile(png, filename="vpn-load.png")
        markup = _keyboard(period, direction)
    if edit:
        await message.edit_media(
            InputMediaPhoto(media=photo, caption=caption, parse_mode="HTML"), reply_markup=markup
        )
    else:
        await message.answer_photo(
            photo, caption=caption, parse_mode="HTML", reply_markup=markup, protect_content=True
        )


def _traffic_summary(report, names, period, page, start, end):
    clients = []
    for client in report["clients"]:
        samples = [sample for sample in client["series"] if sample is not None]
        if not samples:
            continue
        rx = sum(sample["rx"] for sample in samples)
        tx = sum(sample["tx"] for sample in samples)
        clients.append((client["public_key"], rx, tx, len(samples)))
    clients.sort(key=lambda item: (-(item[1] + item[2]), item[0]))
    last_page = max(0, (len(clients) - 1) // PAGE_SIZE)
    page = min(max(0, page), last_page)
    offset = page * PAGE_SIZE
    lines = [
        f"<b>Трафик по клиентам · {PERIODS[period]}</b>",
        f"<i>{start:%d.%m %H:%M} – {end:%d.%m %H:%M} МСК</i>",
        "Учтены завершённые интервалы с замерами. В скобках — покрытие периода.",
    ]
    if clients:
        total_rx = sum(rx for _, rx, _, _ in clients)
        total_tx = sum(tx for _, _, tx, _ in clients)
        lines.extend([
            f"\n<b>Всего по всем клиентам · {format_bytes(total_rx + total_tx)}</b>",
            f"От клиентов {format_bytes(total_rx)} · К клиентам {format_bytes(total_tx)}",
        ])
    for pos, (key, rx, tx, count) in enumerate(clients[offset:offset + PAGE_SIZE], offset + 1):
        name = " ".join(names.get(key, f"{key[:8]}…").split())
        name = escape(name if len(name) <= 64 else name[:63] + "…")
        coverage = count * report["resolution"] * 100 // (report["end"] - report["start"])
        lines.append(
            f"\n{pos}. <b>{name}</b> · {format_bytes(rx + tx)} ({coverage}%)\n"
            f"От клиента {format_bytes(rx)} · К клиенту {format_bytes(tx)}"
        )
    if not clients:
        lines.append("\nЗа этот период замеров нет.")
    rows = [[
        views.button(label, CB_LOAD, item, "traffic", 0)
        for item, label in PERIODS.items()
        if item != period
    ]]
    if last_page:
        lines.append(f"\nСтраница {page + 1} из {last_page + 1}")
        pagination = []
        if page > 0:
            pagination.append(views.button("Назад", CB_LOAD, period, "traffic", page - 1))
        if page < last_page:
            pagination.append(views.button("Далее", CB_LOAD, period, "traffic", page + 1))
        rows.append(pagination)
    rows.append([views.button("Накопительный график", CB_LOAD, period, "cumulative")])
    return "\n".join(lines), views.keyboard(*rows)
