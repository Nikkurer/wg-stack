from types import SimpleNamespace
from unittest.mock import AsyncMock, Mock

import pytest
from aiogram import Bot, Dispatcher, F
from aiogram.filters import Command, StateFilter
from aiogram.types import Update
from functools import partial

from wg_bot.telegram.handlers.routes import (
    RouteInput, cb_routes, cmd_routes, enter_domain, hostname, route_action, token,
)


def test_hostname():
    assert hostname("https://WWW.Example.org:443/p?q=private#link") == "www.example.org"
    assert hostname("пример.рф.") == "xn--e1afmkfd.xn--p1ai"
    for raw in ("ftp://a.com", "https://x@a.com", "a.com:8080", "x y", "a.com\\abc"):
        with pytest.raises(ValueError):
            hostname(raw)


async def test_old_button_cannot_remove_another_entry():
    api = SimpleNamespace(eu_routes=AsyncMock(return_value={"domains": [
        dict(name="new.example", ips=[], stale=True, active=False)]}))
    text, _ = await route_action(["remove", token("old.example")], api)
    assert "уже удалён" in text
    api.eu_routes.assert_awaited_once_with()


async def test_private_flow():
    bot = Bot(token="123456:fake")
    bot.session = AsyncMock()
    dp = Dispatcher()
    um = Mock()
    um.is_admin.return_value = False
    item = dict(name="example.org", ips=["1.1.1.1"], active=True, stale=False)
    api = SimpleNamespace(eu_routes=AsyncMock(return_value=dict(domains=[item], http=200)))
    dp.message.register(partial(cmd_routes, api=api, um=um), Command("routes"))
    dp.callback_query.register(partial(cb_routes, api=api, um=um), F.data.startswith("eu:"))
    dp.message.register(partial(enter_domain, api=api, um=um), StateFilter(RouteInput.domain), F.text)

    async def press(text, chat="private"):
        actor = dict(id=42, first_name="Operator", is_bot=False)
        msg = {"chat": dict(id=42, type=chat), "message_id": 1, "date": 12345, "from": actor, "text": text}
        if text.startswith("eu:"):
            update = Update(update_id=2, callback_query={
                "id": "test", "from": actor, "message": msg, "chat_instance": "chat", "data": text})
        else:
            update = Update(update_id=1, message=msg)
        await dp.feed_update(bot, update)
        return bot.session.await_args.args[1].text

    key = token("example.org")
    assert "запрещён" in await press("/routes")
    assert "запрещён" in await press("eu:remove:" + key)
    um.is_admin.return_value = True
    assert "запрещён" in await press("eu:page:0", "group")
    api.eu_routes.assert_not_awaited()
    assert "Маршрутизация" in await press("/routes")
    await press("eu:add")
    assert "Через EU" in await press("https://Example.org/path?q=1")
    api.eu_routes.assert_awaited_with("add", "example.org")
    assert "HTTP 200" in await press("eu:check:" + key)
    assert "Убрать" in await press("eu:ask:" + key)
    await press("eu:remove:" + key)
    api.eu_routes.assert_awaited_with("remove", "example.org")
    await press("eu:add")
    um.is_admin.return_value = False
    assert "запрещён" in await press("example.org")
    api.eu_routes.assert_awaited_with("remove", "example.org")
