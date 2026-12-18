"""VPN status and drift commands."""

import logging
import traceback
from datetime import datetime
from html import escape

import httpx
from aiogram.types import (
    Message,
)

from wg_bot.config import BotConfig
from wg_bot.health import fetch_health
from wg_bot.load_chart import MOSCOW
from wg_bot.peers.ownership import (
    filter_clients_for_actor,
)
from wg_bot.peers.service import ClientService, ClientServiceError
from wg_bot.telegram import views
from wg_bot.telegram.error_messages import (
    format_drift_error,
)
from wg_bot.telegram.handlers.peers import sorted_clients
from wg_bot.telegram.keyboards import compact_ui
from wg_bot.telegram.status_format import format_status_error, format_status_message
from wg_bot.users import UserManager
from wg_bot.wg_admin_client import DriftReport, WgAdminClient, WgAdminError

infoLog = logging.getLogger("wg_bot_info")


def format_drift_report(report: DriftReport) -> str:
    """Форматирует отчёт drift в текст для Telegram."""
    if report.in_sync:
        return "🟢 Конфигурации совпадают."

    lines = ["🟡 Обнаружены расхождения", ""]

    if report.only_in_storage:
        lines.append("Только в хранилище")
        for p in report.only_in_storage:
            ips = ", ".join(p.allowed_ips) or "—"
            lines.append(f"  • {p.public_key[:16]}... ({ips})")
        lines.append("")

    if report.only_in_wireguard:
        lines.append("Только в WireGuard")
        for p in report.only_in_wireguard:
            ips = ", ".join(p.allowed_ips) or "—"
            lines.append(f"  • {p.public_key[:16]}... ({ips})")
        lines.append("")

    if report.mismatch:
        lines.append("Разные адреса")
        for m in report.mismatch:
            s_ips = ", ".join(m.storage.allowed_ips) or "—"
            w_ips = ", ".join(m.wireguard.allowed_ips) or "—"
            lines.append(
                f"  • {m.public_key[:16]}...\n    Хранилище: {s_ips}\n    WireGuard: {w_ips}"
            )

    return "\n".join(lines)


async def cmd_status(
    message: Message,
    wg_admin: WgAdminClient,
    cfg: BotConfig,
    service: ClientService,
    um: UserManager,
    *,
    actor_id: int | None = None,
):
    """Обработчик команды /status."""
    edit = actor_id is not None
    if actor_id is None:
        actor_id = message.from_user.id
    if not um.is_user(actor_id):
        await message.answer("Доступ запрещён.")
        return

    is_admin = um.is_admin(actor_id)
    try:
        status = await wg_admin.interface_status()
        clients = await sorted_clients(service)
        if not is_admin:
            clients = filter_clients_for_actor(clients, actor_id, um)
        drift_report = None
        checks = None
        if is_admin and not compact_ui():
            drift_report = await wg_admin.detect_drift()
        elif is_admin and cfg.wg_mon_socket and cfg.wg_health_enabled:
            try:
                checks = await fetch_health(cfg.wg_mon_socket)
            except (httpx.HTTPError, ValueError):
                infoLog.warning("Health data unavailable for status")
        text = format_status_message(
            status=status,
            clients=clients,
            cfg=cfg,
            is_admin=is_admin,
            online_threshold_sec=cfg.status_online_threshold_sec,
            drift_report=drift_report,
            compact=compact_ui(),
            checks=checks,
        )
        if compact_ui():
            text += datetime.now(MOSCOW).strftime("\n\n<i>Обновлено в %H:%M МСК</i>")
    except (WgAdminError, ClientServiceError) as e:
        infoLog.error("Status failed: %s", e)
        text = status_error(is_admin, e)
    except Exception as e:
        infoLog.error("Status failed: %s", traceback.format_exc())
        text = status_error(is_admin, e)
    if compact_ui() or edit:
        await views.present(
            message, text, views.status_keyboard(is_admin), edit=edit, html=compact_ui()
        )
    else:
        await message.answer(text)


def status_error(admin, error):
    if compact_ui():
        return "<b>Статус VPN недоступен</b>\n\nПопробуйте обновить через минуту."
    return format_status_error(is_admin=admin, error=str(error))


async def show_diagnostics(message, wg_admin, cfg):
    lines = ["<b>Диагностика VPN</b>", ""]
    try:
        status = await wg_admin.interface_status()
        lines.append(
            f"Интерфейс  <code>{escape(status.name or '—')}</code> · {escape(status.state or '—')}"
        )
    except WgAdminError:
        lines.append("Интерфейс · нет данных")
    lines.append(f"Адрес  <code>{escape(cfg.client_endpoint() or 'не задан')}</code>")
    try:
        report = await wg_admin.detect_drift()
        lines.append("Конфигурации совпадают" if report.in_sync else "Есть расхождения")
    except WgAdminError:
        lines.append("Сравнение конфигураций недоступно")
    lines.extend(["", "Подробные проверки узлов и DNS · /health"])
    markup = views.keyboard(
        [views.button("Проверить расхождения", "ui:drift")],
        [views.button("Обновить", "ui:diagnostics"), views.button("Назад", "ui:more")],
    )
    await views.present(message, "\n".join(lines), markup, edit=True, html=True)


async def cmd_drift(message: Message, wg_admin: WgAdminClient, um: UserManager, *, actor_id=None):
    """Обработчик команды /drift."""
    if not um.is_admin(message.from_user.id if actor_id is None else actor_id):
        await message.answer("Доступ запрещён.")
        return
    try:
        report = await wg_admin.detect_drift()
        text = format_drift_report(report)
        if actor_id is not None and len(text) <= 4000:
            await views.present(
                message,
                text,
                views.keyboard([views.button("К диагностике", "ui:diagnostics")]),
                edit=True,
            )
        else:
            for start in range(0, len(text), 4000):
                await message.answer(text[start : start + 4000])
    except WgAdminError as e:
        infoLog.error("Drift check failed: %s", e)
        await message.answer(format_drift_error(e))
