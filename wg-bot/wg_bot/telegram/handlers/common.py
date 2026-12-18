"""Start, help and reply-menu routing."""

from aiogram.exceptions import TelegramAPIError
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
    MENU_ALIASES,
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
            "Доступ запрещён.\nОбратитесь к администратору, чтобы получить доступ к боту."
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
    menu = main_menu(is_admin=is_admin)
    if not compact_ui():
        await message.answer("WireGuard · Управление VPN\nСправка — /help", reply_markup=menu)
        return
    # Telegram accepts only one markup per message. Install the persistent
    # keyboard separately, then keep just the interactive status in history.
    pending = await message.answer("Обновляю статус…", reply_markup=menu, disable_notification=True)
    await cmd_status(message, wg_admin, service.cfg, service, um)
    try:
        await pending.delete()
    except TelegramAPIError:
        pass  # The status was already delivered.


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
        await message.answer("Доступ запрещён.")
        return

    text = MENU_ALIASES.get(message.text, message.text)
    await state.clear()

    if text == BTN_STATUS:
        await cmd_status(message, wg_admin, cfg, service, um)
    elif text == BTN_CLIENTS:
        await cmd_listclients(message, service, um)
    elif text == BTN_MORE and um.is_admin(message.from_user.id):
        await message.answer(
            "<b>Управление VPN</b>", parse_mode="HTML", reply_markup=views.more_keyboard()
        )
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
        await message.answer("Доступ запрещён.")
        return
    if compact_ui():
        text, markup = views.help_screen(um.is_admin(message.from_user.id))
        await views.present(message, text, markup, edit=False, html=True)
        return
    await message.answer(
        help_text(um.is_admin(message.from_user.id)),
        reply_markup=main_menu(is_admin=um.is_admin(message.from_user.id)),
    )


def help_text(is_admin: bool) -> str:
    lines = [
        "Управление VPN",
        "",
        "/status — состояние VPN",
        "/listclients — список клиентов",
        "/findpeer запрос — найти по имени, адресу или ключу",
        "/addclient имя — добавить устройство",
        "/resumeprofile имя — завершить выдачу профиля",
        "/rotateclient имя — сменить ключи",
        "/removeclient имя — удалить клиента",
    ]
    if is_admin:
        lines += [
            "",
            "Диагностика",
            "/health — проверить узлы, DNS и маршруты",
            "/vpnload — нагрузка VPN",
            "/drift — проверить расхождения",
            "",
            "Администрирование",
            "/listusers — список операторов",
            "/adduser ID роль — добавить оператора (user или admin)",
            "/removeuser ID — удалить оператора",
            "/peeradd ключ — зарегистрировать публичный ключ",
            "/peeredit ключ — изменить параметры клиента",
            "/ippool — занятые адреса",
            "/interface — управление интерфейсом",
        ]
    else:
        lines += ["", "Вы можете управлять только своими клиентами."]
    lines += ["", "/start — вернуть меню"]
    return "\n".join(lines)
