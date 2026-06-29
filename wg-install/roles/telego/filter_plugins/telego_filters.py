"""Ansible filters for telego proxy links."""

from __future__ import annotations

import re
from typing import Any


def telego_normalize_proxy_link(link: str, server: str = "", port: str = "") -> str:
    """Replace server and port in a tg:// or https:// t.me proxy link."""
    if not link:
        return link

    normalized = link
    if server:
        normalized = re.sub(r"server=[^&]+", f"server={server}", normalized)
    if port:
        normalized = re.sub(r"port=\d+", f"port={port}", normalized)
    return normalized


class FilterModule:
    def filters(self) -> dict[str, Any]:
        return {
            "telego_normalize_proxy_link": telego_normalize_proxy_link,
        }
