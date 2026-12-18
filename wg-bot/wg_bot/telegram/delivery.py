"""Send a client profile and its QR code to Telegram."""

import io
from html import escape

import qrcode
from aiogram.types import (
    BufferedInputFile,
    Message,
)

from wg_bot.peers.service import ClientService, CreateClientResult
from wg_bot.telegram import views
from wg_bot.telegram.keyboards import compact_ui


async def send_client_profile(message: Message, service: ClientService, result: CreateClientResult):
    async def send_document(profile: CreateClientResult):
        name = profile.record.name
        await message.answer_document(
            document=BufferedInputFile(profile.conf_text.encode(), filename=f"{name}.conf"),
            caption=f"<b>{escape(name)} · Профиль готов</b>\n\nИмпортируйте файл в приложение VPN. Не пересылайте его другим людям.",
            parse_mode="HTML",
        )

    async def send_qr(profile: CreateClientResult):
        name = profile.record.name
        qr = qrcode.QRCode(error_correction=qrcode.constants.ERROR_CORRECT_M)
        qr.add_data(profile.conf_text)
        qr.make(fit=True)
        img = qr.make_image(fill_color="black", back_color="white")
        bio = io.BytesIO()
        img.save(bio, "PNG")
        photo_file = BufferedInputFile(bio.getvalue(), filename=f"{name}.png")
        links = (
            views.keyboard(
                [views.button("К клиенту", "ui:card:all:0", profile.record.pubkey)],
                [views.button("К списку", "ui:list:all:0")],
            )
            if compact_ui()
            else None
        )
        await message.answer_photo(
            photo=photo_file,
            caption=f"<b>{escape(name)} · QR-код</b>\n\nДля подключения с другого устройства отсканируйте код в приложении VPN.",
            parse_mode="HTML",
            reply_markup=links,
        )

    await service.deliver_profile(result, send_document=send_document, send_qr=send_qr)
