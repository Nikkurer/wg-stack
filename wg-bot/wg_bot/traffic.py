"""Fetch history from the local collector and render a PNG for Telegram."""

from datetime import datetime, timezone
from io import BytesIO
import math

import httpx
from PIL import Image, ImageDraw, ImageFont

PERIOD_LABELS = {"24h": "24 часа", "7d": "7 дней", "30d": "30 дней", "all": "Всё время"}


DETAIL_VIEWS = {
    "all": [("30d", "hour", "30 дней · подробнее")],
    "30d": [("7d", "hour", "7 дней · по часам")],
    "7d": [("24h", "10min", "24 часа · по 10 мин")],
    "24h": [("24h", "10min", "24 часа · по 10 мин"), ("1h", "minute", "1 час · по минутам")],
}
DETAIL_BUCKETS = {
    (period, bucket) for views in DETAIL_VIEWS.values() for period, bucket, _ in views
}
REPORT_LABELS = {**PERIOD_LABELS, "1h": "1 час"}
CHART_MAX_BARS = 240


async def fetch_vpn_load(socket_path, period):
    async with httpx.AsyncClient(
        transport=httpx.AsyncHTTPTransport(uds=socket_path), timeout=10,
    ) as client:
        response = await client.get("http://wg-mon/v1/traffic/load", params={"period": period})
    response.raise_for_status()
    return response.json()


async def fetch_traffic(socket_path, public_key, period, *, bucket=None):
    params = {"public_key": public_key, "period": period}
    if bucket:
        params["bucket"] = bucket
    async with httpx.AsyncClient(
        transport=httpx.AsyncHTTPTransport(uds=socket_path), timeout=5,
    ) as client:
        response = await client.get(
            "http://wg-mon/v1/traffic", params=params,
        )
    if response.status_code == 404:
        return None
    response.raise_for_status()
    return response.json()


def traffic_chart(series, format_bytes):
    image = Image.new("RGB", (1600, 760), "#ffffff")
    draw = ImageDraw.Draw(image)
    font = ImageFont.load_default(size=36)
    colors = {"rx": "#2356b6", "tx": "#128059"}
    axis_color = "#26313f"
    incomplete_color = "#e6e9ed"
    left, top, right, bottom = 245, 120, 1552, 626
    legend = (
        ("RX Client to server", colors["rx"]),
        ("TX Server to client", colors["tx"]),
        ("Incomplete interval", incomplete_color),
    )
    x = left
    for label, color in legend:
        draw.rectangle((x, 43, x + 23, 66), fill=color)
        draw.text((x + 36, 55), label, font=font, fill=axis_color, anchor="lm")
        x += 74 + round(draw.textlength(label, font=font))
    # Bound the number of bars for an all-time report spanning years.
    step = max(1, math.ceil(len(series) / CHART_MAX_BARS))
    groups = [series[index:index + step] for index in range(0, len(series), step)]
    bars = [
        (
            {key: sum(point[key] or 0 for point in group) for key in colors},
            any(point["flags"] or point["rx"] is None for point in group),
        )
        for group in groups
    ]
    maximum = max((value for totals, _ in bars for value in totals.values()), default=0)
    width = (right - left) / max(1, len(bars))
    for index, (_, incomplete) in enumerate(bars):
        if incomplete:
            start = round(left + index * width)
            end = round(left + (index + 1) * width) - 1
            draw.rectangle((start, top, end, bottom), fill=incomplete_color)
    for index in range(5):
        y = bottom - index * (bottom - top) / 4
        draw.line((left, y, right, y), fill="#ccd4de", width=2)
        draw.text(
            (left - 18, y), format_bytes(maximum * index / 4),
            font=font, fill=axis_color, anchor="rm",
        )
    for index, (totals, _) in enumerate(bars):
        x = left + index * width
        for offset, (key, color) in enumerate(colors.items()):
            if totals[key]:
                height = max(1, round(totals[key] / maximum * (bottom - top)))
                start = round(x + offset * width / 2)
                end = round(x + (offset + 1) * width / 2) - 1
                draw.rectangle((start, bottom - height, end, bottom - 1), fill=color)
    if series:
        ticks = [(0, left, "lt")]
        if len(groups) > 2:
            middle = len(groups) // 2
            ticks.append((middle, left + middle * width, "mt"))
        if len(groups) > 1:
            ticks.append((len(groups) - 1, right, "rt"))
        for index, x, anchor in ticks:
            time = datetime.fromtimestamp(groups[index][0]["start"], timezone.utc)
            draw.text(
                (x, 652), time.strftime("%m-%d %H:%M"),
                font=font, fill=axis_color, anchor=anchor,
            )
    draw.text((left, 706), "UTC", font=font, fill=axis_color, anchor="lt")
    output = BytesIO()
    image.save(output, format="PNG")
    return output.getvalue()
