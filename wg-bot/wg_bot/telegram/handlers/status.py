"""VPN status and drift commands."""

import logging
import traceback
from datetime import UTC, datetime

from aiogram.types import (
    Message,
)

from wg_bot.config import BotConfig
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
        return "✅ Хранилище и WireGuard совпадают."

    lines = ["⚠️ Хранилище и WireGuard расходятся:", ""]

    if report.only_in_storage:
        lines.append("📦 Только в storage wg-admin:")
        for p in report.only_in_storage:
            ips = ", ".join(p.allowed_ips) or "—"
            lines.append(f"  • {p.public_key[:16]}... ({ips})")
        lines.append("")

    if report.only_in_wireguard:
        lines.append("🔌 Только в WireGuard runtime:")
        for p in report.only_in_wireguard:
            ips = ", ".join(p.allowed_ips) or "—"
            lines.append(f"  • {p.public_key[:16]}... ({ips})")
        lines.append("")

    if report.mismatch:
        lines.append("🔀 Расхождение полей:")
        for m in report.mismatch:
            s_ips = ", ".join(m.storage.allowed_ips) or "—"
            w_ips = ", ".join(m.wireguard.allowed_ips) or "—"
            lines.append(
                f"  • {m.public_key[:16]}...\n    storage: {s_ips}\n    wireguard: {w_ips}"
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
        await message.answer("Access denied.")
        return

    is_admin = um.is_admin(actor_id)
    try:
        status = await wg_admin.interface_status()
        clients = await sorted_clients(service)
        if not is_admin:
            clients = filter_clients_for_actor(clients, actor_id, um)
        drift_report = None
        if is_admin:
            drift_report = await wg_admin.detect_drift()
        text = format_status_message(
            status=status,
            clients=clients,
            cfg=cfg,
            is_admin=is_admin,
            online_threshold_sec=cfg.status_online_threshold_sec,
            drift_report=drift_report,
            compact=compact_ui(),
        )
        if compact_ui():
            text += datetime.now(UTC).strftime("\n\nОбновлено в %H:%M UTC")
    except (WgAdminError, ClientServiceError) as e:
        infoLog.error("Status failed: %s", e)
        text = format_status_error(is_admin=is_admin, error=str(e))
    except Exception as e:
        infoLog.error("Status failed: %s", traceback.format_exc())
        text = format_status_error(is_admin=is_admin, error=str(e))
    if compact_ui() or edit:
        await views.present(message, text, views.status_keyboard(is_admin), edit=edit)
    else:
        await message.answer(text)


async def cmd_drift(message: Message, wg_admin: WgAdminClient, um: UserManager, *, actor_id=None):
    """Обработчик команды /drift."""
    if not um.is_admin(message.from_user.id if actor_id is None else actor_id):
        await message.answer("Access denied.")
        return
    try:
        report = await wg_admin.detect_drift()
        await message.answer(format_drift_report(report))
    except WgAdminError as e:
        infoLog.error("Drift check failed: %s", e)
        await message.answer(format_drift_error(e))
