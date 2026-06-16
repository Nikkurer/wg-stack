#!/usr/bin/env bash
# Merge client peer blocks from an existing wg-ru-clients.conf into a new template.
set -euo pipefail

OLD_CONF="${1:?old config path}"
NEW_CONF="${2:?new template path}"
DEST="${3:?destination path}"
BEGIN='# BEGIN wg-client peers'
END='# END wg-client peers'

peers="$(mktemp)"
tmp="$(mktemp)"
trap 'rm -f "$peers" "$tmp"' EXIT

if [[ -f "${OLD_CONF}" ]]; then
  awk -v begin="${BEGIN}" -v end="${END}" '
    BEGIN { in_if=0; in_peer=0 }
    /^\[Interface\]/ { in_if=1; next }
    in_if && /^\[/ { in_if=0 }
    in_if { next }
    $0 == begin { next }
    $0 == end { next }
    /^\[Peer\]/ {
      if (seen_peer) print ""
      seen_peer=1
      in_peer=1
    }
    in_peer { print }
    in_peer && /^[[:space:]]*$/ { print; in_peer=0 }
  ' "${OLD_CONF}" > "${peers}"
fi

awk -v begin="${BEGIN}" -v end="${END}" -v peers="${peers}" '
  $0 == begin {
    print
    while ((getline line < peers) > 0) print line
    skip=1
    next
  }
  skip && $0 == end { skip=0; print; next }
  !skip { print }
' "${NEW_CONF}" > "${tmp}"

install -m 600 "${tmp}" "${DEST}"
