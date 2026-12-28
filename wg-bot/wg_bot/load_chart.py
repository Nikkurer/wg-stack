"""Render both VPN load panels on a common time axis."""

from colorsys import hsv_to_rgb
from datetime import datetime, timedelta, timezone
from io import BytesIO
from itertools import accumulate
from math import ceil

from PIL import Image, ImageDraw, ImageFont

DIRECTIONS = {"both": "Сумма", "rx": "От клиентов", "tx": "К клиентам"}
BACKGROUND = "#15283e"
GRID = "#36516b"
TOTAL_COLORS = {"both": "#79bcff", "rx": "#61ddc1", "tx": "#79bcff"}
INK = "#f0f6ff"
MOSCOW = timezone(timedelta(hours=3))


def load_rates(report, direction):
    """Return one rate per client and the sum of available rates for each bucket."""
    factor = 8 / (report["resolution"] * 1_000_000)
    fields = ("rx", "tx") if direction == "both" else (direction,)
    totals = [None] * ((report["end"] - report["start"]) // report["resolution"])
    clients = []
    for client in report["clients"]:
        rates = []
        for index, point in enumerate(client["series"]):
            rate = None if point is None else sum(point[field] for field in fields) * factor
            rates.append(rate)
            if rate is not None:
                totals[index] = (totals[index] or 0) + rate
        clients.append(rates)
    return totals, clients


def chart_font(size):
    for name in ("DejaVuSans.ttf", "/System/Library/Fonts/Supplemental/Arial.ttf"):
        try:
            return ImageFont.truetype(name, size)
        except OSError:
            continue
    return ImageFont.load_default(size=size)


def _client_color(index):
    rgb = hsv_to_rgb((0.46 + index * 0.61803398875) % 1, (0.56, 0.68)[index % 2], 0.98)
    return tuple(round(channel * 255) for channel in rgb)


def _smooth_run(points, scale):
    """Interpolate one uninterrupted run through the original, evenly spaced points."""
    slopes = [next_y - y for (_, y), (_, next_y) in zip(points, points[1:])]
    # A zero tangent preserves each local extremum. The harmonic mean
    # keeps the curve between the two sample values on monotone segments.
    tangents = [slopes[0]]
    for before, after in zip(slopes, slopes[1:]):
        tangents.append(2 * before * after / (before + after) if before * after > 0 else 0)
    tangents.append(slopes[-1])

    curve = [points[0]]
    for index, ((x, y), (next_x, next_y)) in enumerate(zip(points, points[1:])):
        width = next_x - x
        steps = max(3, ceil(width / (2 * scale)))
        for step in range(1, steps):
            t = step / steps
            change = t * t * (3 - 2 * t)
            tangent = t * (1 - t) * (
                (1 - t) * tangents[index] - t * tangents[index + 1]
            )
            curve.append((x + width * t, y + change * (next_y - y) + tangent))
        curve.append((next_x, next_y))
    return curve


def _draw_lines(image, box, series, maximum):
    left, top, right, bottom = box
    scale = 3
    padding = 3
    width, height = right - left, bottom - top
    size = (width + 2 * padding, height + 2 * padding)
    overlay = Image.new("RGBA", (size[0] * scale, size[1] * scale))
    draw = ImageDraw.Draw(overlay)
    stroke = (5 if len(series) == 1 else 3) * scale

    def draw_run(run, color):
        if not run:
            return
        if len(run) > 1:
            draw.line(_smooth_run(run, scale), fill=color, width=stroke, joint="curve")
        for x, y in (run[0], run[-1]) if len(run) > 1 else run:
            radius = (stroke - 1) / 2
            draw.ellipse((x - radius, y - radius, x + radius, y + radius), fill=color)

    for rates, color in series:
        run = []
        for index, value in enumerate(rates):
            if value is None:
                draw_run(run, color)
                run.clear()
                continue
            x = padding + width * (index + 0.5) / len(rates)
            y = padding + height * (1 - value / maximum)
            run.append((x * scale, y * scale))
        draw_run(run, color)

    overlay = overlay.resize(size, Image.Resampling.LANCZOS)
    image.paste(overlay, (left - padding, top - padding), overlay)


def _draw_panel(image, draw, box, title, series, font):
    left, top, right, bottom = box
    axis, heading = font
    draw.text((left, top - 46), title, font=heading, fill=INK)
    maximum = max((value for rates, _ in series for value in rates if value is not None), default=0) or 1
    for step in range(5):
        y = bottom - (bottom - top) * step / 4
        draw.line((left, y, right, y), fill=GRID, width=2)
        draw.text((left - 16, y), f"{maximum * step / 4:.3g}", font=axis, fill=INK, anchor="rm")

    if any(value is not None for rates, _ in series for value in rates):
        _draw_lines(image, box, series, maximum)
    else:
        draw.text(((left + right) / 2, (top + bottom) / 2), "Нет полных замеров",
                  font=heading, fill=INK, anchor="mm")


def vpn_load_png(report, names, direction):
    totals, rates = load_rates(report, direction)
    clients = report["clients"]
    palette = [_client_color(index) for index in range(len(clients))]
    columns = 3
    image = Image.new("RGB", (1600, 980 + ceil(len(clients) / columns) * 39), BACKGROUND)
    draw = ImageDraw.Draw(image)
    draw.rectangle((0, 898, 1600, image.height), fill="#20364c")
    axis, heading, legend = chart_font(27), chart_font(36), chart_font(26)
    left, right = 144, 1545
    _draw_panel(image, draw, (left, 85, right, 370), "Суммарная скорость · Мбит/с",
                [(totals, TOTAL_COLORS[direction])], (axis, heading))
    _draw_panel(image, draw, (left, 480, right, 790), "По клиентам · Мбит/с",
                list(zip(rates, palette, strict=True)), (axis, heading))
    peak = max(
        ((index, rate) for index, rate in enumerate(totals) if rate is not None),
        key=lambda item: item[1],
        default=None,
    )
    if peak is not None:
        index, rate = peak
        start = report["start"] + index * report["resolution"]
        end = start + report["resolution"]
        first = datetime.fromtimestamp(start, MOSCOW)
        last = datetime.fromtimestamp(end, MOSCOW)
        end_format = "%H:%M" if first.date() == last.date() else "%d.%m %H:%M"
        peak_label = f"Макс. {rate:.3g} Мбит/с · {first:%d.%m %H:%M}–{last:{end_format}} МСК"
        draw.text((right, 45), peak_label, font=axis, fill=INK, anchor="rt")
    for value in range(5):
        x = left + (right - left) * value / 4
        for top, bottom in ((85, 370), (480, 790)):
            draw.line((x, bottom + 3, x, bottom + 11), fill=INK, width=2)
        seconds = report["start"] + (report["end"] - report["start"]) * value / 4
        stamp = datetime.fromtimestamp(seconds, MOSCOW).strftime("%d.%m %H:%M")
        draw.text((x, 819), stamp, font=axis, fill=INK, anchor=("lt" if value == 0 else "rt" if value == 4 else "mt"))
    draw.text((left, 862), f"МСК · {DIRECTIONS[direction]} · Пиковая скорость по клиентам", font=axis, fill=INK)
    for index, (client, color, client_rates) in enumerate(zip(clients, palette, rates, strict=True)):
        key = client["public_key"]
        label = " ".join(names.get(key, "").split()) or key[:12]
        label = f"{index + 1}. {label}"
        maximum = max((value for value in client_rates if value is not None), default=None)
        suffix = f" · {maximum:.3g} Мбит/с" if maximum is not None else " · нет данных"
        available = 450 - draw.textlength(suffix, font=legend)
        if draw.textlength(label, font=legend) > available:
            while label and draw.textlength(label + "…", font=legend) > available:
                label = label[:-1]
            label += "…"
        x, y = 55 + index % columns * 516, 927 + index // columns * 39
        draw.line((x, y, x + 24, y), fill=color, width=5)
        draw.text((x + 35, y), label + suffix, font=legend, fill=INK, anchor="lm")
    output = BytesIO()
    image.save(output, format="PNG")
    return output.getvalue()


def cumulative_traffic(report):
    """Return measured byte totals at each bucket boundary, starting at zero."""
    series = []
    for client in sorted(report["clients"], key=lambda item: item["public_key"]):
        samples = client["series"]
        if any(point is not None for point in samples):
            totals = list(accumulate(
                (point["rx"] + point["tx"] if point is not None else 0 for point in samples),
                initial=0,
            ))
            series.append((client["public_key"], totals))
    return series


def cumulative_traffic_png(report, names, series, format_bytes):
    """Draw cumulative volumes as stacked steps, adding bytes at the end of each bucket."""
    columns = 3
    image = Image.new("RGB", (1600, 715 + ceil(len(series) / columns) * 39), BACKGROUND)
    draw = ImageDraw.Draw(image)
    axis, heading, legend = chart_font(27), chart_font(38), chart_font(25)
    left, top, right, bottom = 220, 100, 1545, 590
    total = sum(values[-1] for _, values in series)
    maximum = total or 1
    bucket_count = (report["end"] - report["start"]) // report["resolution"]
    draw.text((left, 32), "Накопленный трафик по клиентам", font=heading, fill=INK)

    def boundary(values):
        path = [(left, bottom - values[0] / maximum * (bottom - top))]
        for index, value in enumerate(values[1:], 1):
            x = left + index / bucket_count * (right - left)
            path.extend([(x, path[-1][1]), (x, bottom - value / maximum * (bottom - top))])
        return path

    base = [0] * (bucket_count + 1)
    lower = boundary(base)
    for index, (_, values) in enumerate(series):
        base = [below + value for below, value in zip(base, values, strict=True)]
        upper = boundary(base)
        if values[-1]:
            draw.polygon(upper + lower[::-1], fill=_client_color(index))
        lower = upper

    for step in range(5):
        y = bottom - (bottom - top) * step / 4
        draw.line((left, y, right, y), fill=GRID if not step else "#637d96", width=1)
        value = total * step / 4
        draw.text((left - 15, y), format_bytes(value), font=axis, fill=INK, anchor="rm")
        x = left + (right - left) * step / 4
        stamp = datetime.fromtimestamp(
            report["start"] + (report["end"] - report["start"]) * step / 4, MOSCOW,
        )
        anchor = "lt" if step == 0 else "rt" if step == 4 else "mt"
        draw.text((x, bottom + 20), f"{stamp:%d.%m %H:%M}", font=axis, fill=INK, anchor=anchor)
    draw.text((left, 657), "МСК · От клиентов и к клиентам", font=axis, fill=INK)
    draw.text((55, 692), "Линии под графиком — в масштабе каждого клиента", font=legend, fill=INK)

    for index, (key, values) in enumerate(series):
        x, y = 55 + index % columns * 516, 721 + index // columns * 39
        label = " ".join(names.get(key, "").split()) or key[:12]
        suffix = f" · {format_bytes(values[-1])}"
        while draw.textlength(label + suffix, font=legend) > 360:
            label = label[:-2].rstrip("…") + "…"
        color = _client_color(index)
        points = [
            (x + step * 95 / bucket_count, y + 23 - value * 19 / (values[-1] or 1))
            for step, value in enumerate(values)
        ]
        draw.line(points, fill=color, width=3)
        draw.text((x + 108, y), label + suffix, font=legend, fill=INK)

    output = BytesIO()
    image.save(output, format="PNG")
    return output.getvalue()
