"""Start, help and reply-menu routing."""

from aiogram.fsm.context import FSMContext
from aiogram.types import (
    Message,
)

from wg_bot.config import BotConfig
from wg_bot.peers.service import ClientService
from wg_bot.telegram import views
from wg_bot.telegram.handlers.load import show_vpn_load
from wg_bot.telegram.handlers.operators import cmd_listusers
from wg_bot.telegram.handlers.peers import cmd_listclients, prompt_add_client
from wg_bot.telegram.handlers.status import cmd_drift, cmd_status
from wg_bot.telegram.keyboards import (
    BTN_ADD_CLIENT,
    BTN_CLIENTS,
    BTN_DRIFT,
    BTN_HELP,
    BTN_MORE,
    BTN_OPERATORS,
    BTN_STATUS,
    BTN_VPN_LOAD,
    compact_ui,
    main_menu,
)
from wg_bot.users import UserManager
from wg_bot.wg_admin_client import WgAdminClient


async def cmd_start(
    message: Message,
    um: UserManager,
    service: ClientService,
    wg_admin: WgAdminClient,
    state: FSMContext,
):
    """Приветствие и reply-меню по роли."""
    if not um.is_user(message.from_user.id):
        await message.answer(
            "Access denied.\nОбратитесь к администратору, чтобы получить доступ к боту."
        )
        return
    await state.clear()
    user = message.from_user
    um.update_user_profile(
        user.id,
        first_name=user.first_name,
        last_name=user.last_name,
        username=user.username,
    )
    is_admin = um.is_admin(message.from_user.id)
    await message.answer(
        "WireGuard · Управление VPN\nВыберите действие в меню. Справка — /help",
        reply_markup=main_menu(is_admin=is_admin),
    )
    if compact_ui():
        await cmd_status(message, wg_admin, service.cfg, service, um)


async def handle_menu(
    message: Message,
    state: FSMContext,
    wg_admin: WgAdminClient,
    cfg: BotConfig,
    service: ClientService,
    um: UserManager,
):
    """Маршрутизация нажатий reply-меню к существующим handlers."""
    if not um.is_user(message.from_user.id):
        await message.answer("Access denied.")
        return

    text = message.text
    await state.clear()

    if text == BTN_STATUS:
        await cmd_status(message, wg_admin, cfg, service, um)
    elif text == BTN_CLIENTS:
        await cmd_listclients(message, service, um)
    elif text == BTN_MORE and um.is_admin(message.from_user.id):
        await message.answer("Управление VPN", reply_markup=views.more_keyboard())
    elif text == BTN_HELP:
        await cmd_help(message, um)
    elif text == BTN_ADD_CLIENT:
        await prompt_add_client(message, state)
    elif text == BTN_DRIFT:
        await cmd_drift(message, wg_admin, um)
    elif text == BTN_VPN_LOAD:
        await show_vpn_load(message, service, um)
    elif text == BTN_OPERATORS:
        await cmd_listusers(message, um)


async def cmd_help(message: Message, um: UserManager):
    """Обработчик команды /help."""
    if not um.is_user(message.from_user.id):
        await message.answer("Access denied.")
        return
    await message.answer(
        help_text(um.is_admin(message.from_user.id)),
        reply_markup=main_menu(is_admin=um.is_admin(message.from_user.id)),
    )


def help_text(is_admin: bool) -> str:
    lines = [
        "Управление WireGuard\n",
        "Меню:",
        f"  {BTN_STATUS} — статус VPN-сервера и сводка по клиентам",
        f"  {BTN_CLIENTS} — список клиентов (на карточке — статистика)",
        f"  {BTN_HELP} — эта справка",
        f"  {BTN_ADD_CLIENT} — создать нового клиента",
    ]
    if is_admin:
        if compact_ui():
            lines.append("Дополнительные функции — в меню «Ещё».")
        lines += [
            "  /health — состояние VPN, DNS и маршрутов",
            f"  {BTN_VPN_LOAD} (/vpnload) — графики скорости VPN и отдельных клиентов",
            "  /drift — проверить расхождения между хранилищем и WireGuard",
            f"  {BTN_OPERATORS} — добавить или удалить оператора",
            "",
            "Вы можете управлять всеми клиентами.",
            "",
            "Команды:",
            "  /addclient <name> — создать клиента",
            "  /resumeprofile <name> — завершить выдачу профиля",
            "  /findpeer <запрос> — поиск по имени, адресу или ключу",
            "  /peeradd <key> — зарегистрировать публичный ключ",
            "  /peeredit <key> — изменить поля пира",
            "  /ippool — посмотреть занятые адреса",
            "  /interface — управление интерфейсом и восстановление",
            "  /removeclient <name> — удалить клиента",
            "  /rotateclient <name> — ротация ключей",
            "  /adduser <id> <admin|user> — добавить оператора (admin — только superadmin)",
            "  /removeuser <id> — удалить оператора",
        ]
    else:
        lines += [
            "",
            "Вы можете управлять только своими клиентами.",
            "",
            "Команды:",
            "  /addclient <name> — создать клиента",
            "  /resumeprofile <name> — завершить выдачу профиля",
            "  /findpeer <запрос> — поиск по имени, адресу или ключу",
            "  /removeclient <name> — удалить своего клиента",
            "  /rotateclient <name> — ротация ключей своего клиента",
        ]
    lines += ["", "Если кнопки меню не видны — отправьте /start."]
    return "\n".join(lines)
