#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VAULT_FILE="${ROOT}/inventory/group_vars/all/vault.yml"
command -v wg >/dev/null || { echo 'error: wg is required' >&2; exit 1; }
[[ ! -e "$VAULT_FILE" || "${FORCE:-}" == 1 ]] || { echo "error: $VAULT_FILE exists (set FORCE=1)" >&2; exit 1; }
gen_key() { wg genkey; }
gen_pub() { printf '%s' "$1" | wg pubkey; }
RU_CLIENTS=$(gen_key); RU_EU=$(gen_key); EU_RU=$(gen_key)
CLIENTS_HP=$(gen_key); TUNNEL_HP=$(gen_key)
RU_CLIENTS_PUB=$(gen_pub "$RU_CLIENTS")
mkdir -p "$(dirname "$VAULT_FILE")"
cat > "$VAULT_FILE" <<YAML
---
vault_wg_ru_clients_private_key: "$RU_CLIENTS"
vault_wg_ru_eu_private_key: "$RU_EU"
vault_wg_eu_ru_private_key: "$EU_RU"
vault_amneziawg_ru_clients_private_key: "$RU_CLIENTS"
vault_amneziawg_ru_eu_private_key: "$RU_EU"
vault_amneziawg_eu_ru_private_key: "$EU_RU"
vault_amneziawg_ru_clients_public_key: "$RU_CLIENTS_PUB"
vault_amneziawg_clients_header_protection_key: "$CLIENTS_HP"
vault_amneziawg_tunnel_header_protection_key: "$TUNNEL_HP"
vault_amneziawg_clients: {}
YAML
chmod 600 "$VAULT_FILE"
echo "Written: $VAULT_FILE"
echo "Encrypt with: ansible-vault encrypt $VAULT_FILE"
