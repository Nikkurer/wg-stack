#!/usr/bin/env bash
# Add a WireGuard client peer via wg-admin API on the RU server.
# Requires membership in the wg-admin group (Unix socket access).

set -euo pipefail

SOCKET="${WG_ADMIN_SOCKET:-/run/wg-admin/wg-admin.sock}"
PUBKEY="${1:?usage: $0 <client-public-key> [description]}"

curl --fail --silent --show-error \
  --unix-socket "$SOCKET" \
  -X POST "http://localhost/peer/add" \
  -H 'Content-Type: application/json' \
  -d "$(jq -n --arg pk "$PUBKEY" --arg desc "${2:-}" \
    '{public_key: $pk, description: $desc}')"

echo
echo "Allocated IPs:"
curl --fail --silent --unix-socket "$SOCKET" "http://localhost/ip/allocated" | jq .
