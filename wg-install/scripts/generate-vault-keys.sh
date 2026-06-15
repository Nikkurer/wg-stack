#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VAULT_FILE="${ROOT}/inventory/group_vars/all/vault.yml"

if ! command -v wg >/dev/null; then
  echo "error: wireguard-tools (wg) not found" >&2
  exit 1
fi

if [[ -f "${VAULT_FILE}" && "${FORCE:-}" != "1" ]]; then
  echo "error: ${VAULT_FILE} already exists (set FORCE=1 to overwrite)" >&2
  exit 1
fi

gen_key() {
  wg genkey
}

RU_CLIENTS=$(gen_key)
RU_EU=$(gen_key)
EU_RU=$(gen_key)
EU_CLIENTS=$(gen_key)

mkdir -p "$(dirname "$VAULT_FILE")"

cat > "$VAULT_FILE" <<EOF
---
vault_wg_ru_clients_private_key: "${RU_CLIENTS}"
vault_wg_ru_eu_private_key: "${RU_EU}"
vault_wg_eu_ru_private_key: "${EU_RU}"
vault_wg_eu_clients_private_key: "${EU_CLIENTS}"
EOF

chmod 600 "$VAULT_FILE"

echo "Written: ${VAULT_FILE}"
echo
echo "Public keys (for inventory):"
echo "  wg_ru_eu_public_key (eu.yml): $(printf '%s' "$RU_EU" | wg pubkey)"
echo "  wg_eu_ru_public_key (ru.yml): $(printf '%s' "$EU_RU" | wg pubkey)"
echo
echo "Encrypt for production:"
echo "  ansible-vault encrypt ${VAULT_FILE}"
