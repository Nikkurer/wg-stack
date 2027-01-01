"""Private EU routing controls. Callback tokens never depend on list order."""
from hashlib import sha256
from urllib.parse import urlsplit

from aiogram.fsm.state import State, StatesGroup
from aiogram.types import Message

from wg_bot.telegram.private_chat import is_private_chat
from wg_bot.telegram.views import button, keyboard, pagination, present
from wg_bot.wg_admin_client import WgAdminError


class RouteInput(StatesGroup):
    domain = State()


def hostname(raw):
    raw = raw.strip()
    if not raw or any(c.isspace() for c in raw) or "\\" in raw:
        raise ValueError
    parsed = urlsplit(raw if "://" in raw else "https://" + raw)
    if (parsed.scheme not in ("http", "https") or parsed.username is not None
            or not parsed.hostname or parsed.port not in (None, 80, 443)):
        raise ValueError
    return parsed.hostname.removesuffix(".").encode("idna").decode().lower()


def token(name):
    return sha256(name.encode()).hexdigest()[:24]


def status(item):
    if item["stale"]:
        return "🟠 DNS не обновлён"
    return "🟢 Через EU" if item["active"] else "🔴 Маршрут не активен"


def listing(items, page=0, notice=""):
    pages = max(1, (len(items) + 7) // 8)
    page = min(page, pages - 1)
    text = f"🌍 Маршрутизация · Через EU\n\nДоменов — {len(items)}. Для всех клиентов VPN."
    if notice:
        text += "\n\n" + notice
    rows = [[button(status(i)[0] + " " + i["name"], "eu:view", token(i["name"]))]
            for i in items[page * 8:page * 8 + 8]]
    if pages > 1:
        rows.append(pagination(page, pages, "eu:page"))
    rows.extend([[button("＋ Добавить домен", "eu:add")],
                 [button("Обновить маршруты", "eu:refresh")],
                 [button("К управлению", "ui:more")]])
    return text, keyboard(*rows)


def card(item, http=None):
    key = token(item["name"])
    text = f'{item["name"]}\n{status(item)}\nIPv4 — {", ".join(item["ips"]) or "нет адресов"}'
    if http is not None:
        text += f"\nHTTPS через VPN · HTTP {http}" if http else "\nHTTPS · нет ответа"
    return text, keyboard(
        [button("Проверить маршрут и HTTPS", "eu:check", key)],
        [button("Удалить", "eu:ask", key)],
        [button("К списку", "eu:page:0")],
    )


def error_screen(exc):
    text = {
        "dns": "Нет публичного IPv4 или DNS временно недоступен. Домен не добавлен.",
        "invalid": "Нужен домен или ссылка HTTP/HTTPS, например example.org.",
        "limit": "В списке уже 64 домена.",
        "missing": "Домен уже удалён.",
    }.get(str(exc), "Не удалось получить ответ от wg-admin. Проверьте список.")
    return text, keyboard([button("К списку", "eu:page:0")])


async def cmd_routes(message, state, api, um):
    if not is_private_chat(message) or not um.is_admin(message.from_user.id):
        await message.answer("Доступ запрещён.")
        return
    await state.clear()
    try:
        screen = listing((await api.eu_routes())["domains"])
    except WgAdminError as exc:
        screen = error_screen(exc)
    await present(message, *screen, edit=False)


async def enter_domain(message, state, api, um):
    await state.clear()
    if not is_private_chat(message) or not um.is_admin(message.from_user.id):
        await message.answer("Доступ запрещён.")
        return
    try:
        name = hostname(message.text)
        data = await api.eu_routes("add", name)
        screen = card(next(i for i in data["domains"] if i["name"] == name))
    except ValueError:
        screen = error_screen(WgAdminError("invalid"))
    except WgAdminError as exc:
        screen = error_screen(exc)
    await present(message, *screen, edit=False)


async def route_action(parts, api):
    match parts:
        case ["page", n] if n.isdecimal() and len(n) <= 3:
            return listing((await api.eu_routes())["domains"], int(n))
        case ["refresh"]:
            return listing((await api.eu_routes("refresh"))["domains"], notice="Проверка завершена.")
        case ["view" | "ask" | "remove" | "check" as action, key]:
            data = await api.eu_routes()
            item = next((i for i in data["domains"] if token(i["name"]) == key), None)
            if not item:
                return listing(data["domains"], notice="Домен уже удалён.")
            name = item["name"]
            if action == "ask":
                return f"Убрать {name} из исключений для всех клиентов VPN?", keyboard(
                    [button("Да, удалить", "eu:remove", key), button("Отмена", "eu:view", key)]
                )
            if action == "remove":
                result = await api.eu_routes("remove", name)
                return listing(result["domains"], notice=f"Удалено исключение для {name}.")
            if action == "check":
                result = await api.eu_routes("check", name)
                return card(next(i for i in result["domains"] if i["name"] == name), result.get("http"))
            return card(item)
        case _:
            raise WgAdminError("invalid")


async def cb_routes(callback, state, api, um):
    message = callback.message
    if not isinstance(message, Message) or not is_private_chat(callback) or not um.is_admin(callback.from_user.id):
        await callback.answer("Доступ запрещён.", show_alert=True)
        return
    current = await state.get_state()
    if current and current != RouteInput.domain.state:
        await callback.answer("Завершите ввод или отмените через /start.", show_alert=True)
        return
    await callback.answer()
    await state.clear()
    if callback.data == "eu:add":
        await state.set_state(RouteInput.domain)
        screen = (
            "Пришлите домен или ссылку. Сохранится только имя сайта, без пути и параметров.\n\n"
            "Все VPN-клиенты будут ходить через EU к этому IPv4, включая другие сайты на нём. "
            "Поддомены добавляются отдельно.",
            keyboard([button("Отмена", "eu:page:0")]),
        )
    else:
        try:
            screen = await route_action(callback.data.split(":")[1:], api)
        except WgAdminError as exc:
            screen = error_screen(exc)
    await present(message, *screen, edit=True)
