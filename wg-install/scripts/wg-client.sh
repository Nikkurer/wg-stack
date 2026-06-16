#!/usr/bin/env bash
# Manage WireGuard client peers on RU/EU servers.
# Usage: sudo ./wg-client.sh add alice
set -euo pipefail

CONFIG_FILE="/etc/wg/client-manager.conf"
CLIENTS_DIR="/var/lib/wg/clients"
PEERS_BEGIN="# BEGIN wg-client peers"
PEERS_END="# END wg-client peers"

usage() {
  cat <<'EOF'
Usage: wg-client.sh <command> [options]

Commands:
  add <name>              Add client, print config (keys stored in /var/lib/wg/clients/)
  remove <name>           Remove client by name
  list                    List clients
  config <name>           Print client config again
  help                    Show this help

Options:
  --ipv4 A.B.C.D          Fixed IPv4 (default: next free in subnet)
  --endpoint HOST         Override server endpoint (default: from config or public IP)
  --dns IP                DNS for client config (default: 10.245.80.1 on RU, 8.8.8.8 on EU)
  --no-ipv6               Skip IPv6 in peer and client config

Examples:
  sudo wg-client.sh add alice
  sudo wg-client.sh add bob --ipv4 10.245.80.50
  sudo wg-client.sh config alice > alice.conf
  sudo wg-client.sh remove alice

Optional /etc/wg/client-manager.conf:
  WG_ENDPOINT="vpn.example.com"
  WG_DNS="8.8.8.8"
  WG_CLIENT_PORT="443"
  WG_MTU="1420"
EOF
}

die() {
  echo "error: $*" >&2
  exit 1
}

require_root() {
  [[ "${EUID}" -eq 0 ]] || die "run as root (sudo)"
}

require_wg() {
  command -v wg >/dev/null || die "wireguard-tools (wg) not found"
}

load_config() {
  WG_DNS=""
  WG_CLIENT_PORT="443"
  WG_MTU="1420"
  WG_ENDPOINT=""
  WG_NO_IPV6="0"

  if [[ -f "${CONFIG_FILE}" ]]; then
    # shellcheck disable=SC1090
    source "${CONFIG_FILE}"
  fi
}

detect_role() {
  if ip link show wg-ru-clients &>/dev/null; then
    ROLE="ru"
    IFACE="wg-ru-clients"
    CONF="/etc/wireguard/wg-ru-clients.conf"
    IPV4_PREFIX="10.245.80.0/24"
    IPV4_BASE="10.66.66"
    IPV6_BASE="fd66:66::"
    if [[ -z "${WG_DNS}" ]]; then
      WG_DNS="10.245.80.1"
    fi
  elif ip link show wg-eu-clients &>/dev/null; then
    ROLE="eu"
    IFACE="wg-eu-clients"
    CONF="/etc/wireguard/wg-eu-clients.conf"
    IPV4_PREFIX="10.66.68.0/24"
    IPV4_BASE="10.66.68"
    if [[ "${WG_NO_IPV6}" != "1" ]]; then
      detect_eu_ipv6_prefix
    else
      IPV6_BASE=""
    fi
    if [[ -z "${WG_DNS}" ]]; then
      WG_DNS="8.8.8.8"
    fi
  else
    die "wg-ru-clients or wg-eu-clients interface not found"
  fi
}

detect_eu_ipv6_prefix() {
  local local6 prefix
  local6=$(ip -6 addr show dev "${IFACE}" scope global 2>/dev/null | awk '/inet6/ {print $2; exit}' | cut -d/ -f1)
  [[ -n "${local6}" ]] || die "no IPv6 on ${IFACE}; set WG_IPV6_PREFIX in ${CONFIG_FILE} or use --no-ipv6"
  prefix="${local6%:*}::"
  IPV6_BASE="${prefix}"
}

server_public_key() {
  wg show "${IFACE}" public-key
}

server_endpoint() {
  if [[ -n "${WG_ENDPOINT}" ]]; then
    echo "${WG_ENDPOINT}"
    return
  fi
  local ip
  ip=$(curl -4 -fsS --max-time 5 ifconfig.me 2>/dev/null || true)
  [[ -n "${ip}" ]] || die "set WG_ENDPOINT in ${CONFIG_FILE}"
  echo "${ip}"
}

client_env_path() {
  echo "${CLIENTS_DIR}/$1.env"
}

valid_name() {
  [[ "$1" =~ ^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$ ]] || die "invalid name: $1 (use letters, digits, . _ -)"
}

used_ipv4_hosts() {
  local f host
  shopt -s nullglob
  for f in "${CLIENTS_DIR}"/*.env; do
    # shellcheck disable=SC1090
    source "${f}"
    echo "${IPV4##*.}"
  done
  shopt -u nullglob
  wg show "${IFACE}" allowed-ips 2>/dev/null | awk '{print $2}' | cut -d/ -f1 | awk -F. '{print $4}'
}

next_ipv4_host() {
  local used host
  used=$(used_ipv4_hosts | sort -n | uniq)
  for host in $(seq 2 254); do
    if ! grep -qx "${host}" <<<"${used}"; then
      echo "${host}"
      return
    fi
  done
  die "no free IPv4 addresses in ${IPV4_PREFIX}"
}

client_ipv6_for_host() {
  echo "${IPV6_BASE}${1}/128"
}

ensure_dirs() {
  install -d -m 700 "${CLIENTS_DIR}"
  install -d -m 755 /etc/wg
}

ensure_peer_markers() {
  [[ -f "${CONF}" ]] || die "config not found: ${CONF}"

  if ! grep -qF "${PEERS_BEGIN}" "${CONF}"; then
    printf '\n%s\n%s\n' "${PEERS_BEGIN}" "${PEERS_END}" >> "${CONF}"
  fi
}

render_peer_block() {
  local pubkey="$1" ipv4="$2" ipv6="$3"
  echo "[Peer]"
  echo "PublicKey = ${pubkey}"
  if [[ -n "${ipv6}" ]]; then
    echo "AllowedIPs = ${ipv4}/32, ${ipv6}"
  else
    echo "AllowedIPs = ${ipv4}/32"
  fi
  echo
}

rewrite_peer_section() {
  local tmp peer_file="${CLIENTS_DIR}/.peers.tmp"
  : > "${peer_file}"

  local f
  shopt -s nullglob
  for f in "${CLIENTS_DIR}"/*.env; do
    # shellcheck disable=SC1090
    source "${f}"
    render_peer_block "${PUBLIC_KEY}" "${IPV4}" "${IPV6}" >> "${peer_file}"
  done
  shopt -u nullglob

  tmp=$(mktemp)
  awk -v begin="${PEERS_BEGIN}" -v end="${PEERS_END}" -v peers="${peer_file}" '
    $0 == begin { print; while ((getline line < peers) > 0) print line; skip=1; next }
    skip && $0 == end { skip=0 }
    !skip { print }
  ' "${CONF}" > "${tmp}"
  mv "${tmp}" "${CONF}"
  chmod 600 "${CONF}"
}

apply_peer_live() {
  local pubkey="$1" ipv4="$2" ipv6="$3"
  if [[ -n "${ipv6}" ]]; then
    wg set "${IFACE}" peer "${pubkey}" allowed-ips "${ipv4}/32,${ipv6}"
  else
    wg set "${IFACE}" peer "${pubkey}" allowed-ips "${ipv4}/32"
  fi
}

remove_peer_live() {
  wg set "${IFACE}" peer "$1" remove
}

render_client_config() {
  local name="$1" privkey="$2" ipv4="$3" ipv6="$4"
  local spub endpoint
  spub=$(server_public_key)
  endpoint=$(server_endpoint)

  cat <<EOF
# Client: ${name} (${ROLE})
# Import into WireGuard app or: wg-quick up ./${name}.conf

[Interface]
PrivateKey = ${privkey}
Address = ${ipv4}/32$([[ "${WG_NO_IPV6}" == "1" ]] || echo ", ${ipv6}")
DNS = ${WG_DNS}
MTU = ${WG_MTU}

[Peer]
PublicKey = ${spub}
AllowedIPs = 0.0.0.0/0
Endpoint = ${endpoint}:${WG_CLIENT_PORT}
PersistentKeepalive = 25
EOF
}

cmd_add() {
  local name="$1" fixed_ipv4="${2:-}" priv pubkey host ipv4 ipv6 env_file
  valid_name "${name}"
  env_file=$(client_env_path "${name}")
  [[ ! -e "${env_file}" ]] || die "client '${name}' already exists"

  if [[ -n "${fixed_ipv4}" ]]; then
    [[ "${fixed_ipv4}" == ${IPV4_BASE}.* ]] || die "IPv4 must be in ${IPV4_PREFIX}"
    ipv4="${fixed_ipv4}"
    host="${ipv4##*.}"
    [[ "${host}" -ge 2 && "${host}" -le 254 ]] || die "host part must be 2-254"
    if grep -qFx "${host}" <<<"$(used_ipv4_hosts)"; then
      die "IPv4 ${ipv4} already in use"
    fi
  else
    host=$(next_ipv4_host)
    ipv4="${IPV4_BASE}.${host}"
  fi

  if [[ "${WG_NO_IPV6}" == "1" ]]; then
    ipv6=""
  else
    ipv6=$(client_ipv6_for_host "${host}")
  fi

  priv=$(wg genkey)
  pubkey=$(printf '%s' "${priv}" | wg pubkey)

  umask 077
  cat > "${env_file}" <<EOF
NAME=${name}
IPV4=${ipv4}
IPV6=${ipv6}
PRIVATE_KEY=${priv}
PUBLIC_KEY=${pubkey}
CREATED=$(date -Iseconds)
EOF
  chmod 600 "${env_file}"

  ensure_peer_markers
  rewrite_peer_section
  apply_peer_live "${pubkey}" "${ipv4}" "${ipv6}"

  echo "Added client '${name}' (${ipv4}$([[ -n "${ipv6}" ]] && echo ", ${ipv6}"))" >&2
  echo "Public key: ${pubkey}" >&2
  echo "---" >&2
  render_client_config "${name}" "${priv}" "${ipv4}" "${ipv6}"
}

cmd_remove() {
  local name="$1" env_file pubkey
  valid_name "${name}"
  env_file=$(client_env_path "${name}")
  [[ -f "${env_file}" ]] || die "client '${name}' not found"

  # shellcheck disable=SC1090
  source "${env_file}"
  remove_peer_live "${PUBLIC_KEY}"
  rm -f "${env_file}"
  rewrite_peer_section
  echo "Removed client '${name}'"
}

cmd_list() {
  local f
  shopt -s nullglob
  if [[ -z "$(ls "${CLIENTS_DIR}"/*.env 2>/dev/null)" ]]; then
    echo "No clients."
    return
  fi
  printf "%-20s %-18s %s\n" "NAME" "IPv4" "PUBLIC_KEY"
  for f in "${CLIENTS_DIR}"/*.env; do
    # shellcheck disable=SC1090
    source "${f}"
    printf "%-20s %-18s %s\n" "${NAME}" "${IPV4}" "${PUBLIC_KEY}"
  done
  shopt -u nullglob
}

cmd_config() {
  local name="$1" env_file
  valid_name "${name}"
  env_file=$(client_env_path "${name}")
  [[ -f "${env_file}" ]] || die "client '${name}' not found"
  # shellcheck disable=SC1090
  source "${env_file}"
  render_client_config "${NAME}" "${PRIVATE_KEY}" "${IPV4}" "${IPV6}"
}

main() {
  require_root
  require_wg
  load_config
  detect_role
  ensure_dirs

  local cmd="${1:-help}"
  shift || true

  local fixed_ipv4=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --ipv4)
        fixed_ipv4="$2"
        shift 2
        ;;
      --endpoint)
        WG_ENDPOINT="$2"
        shift 2
        ;;
      --dns)
        WG_DNS="$2"
        shift 2
        ;;
      --no-ipv6)
        WG_NO_IPV6="1"
        shift
        ;;
      *)
        break
        ;;
    esac
  done

  case "${cmd}" in
    add)
      [[ $# -eq 1 ]] || die "usage: wg-client.sh add <name>"
      cmd_add "$1" "${fixed_ipv4}"
      ;;
    remove|rm|del)
      [[ $# -eq 1 ]] || die "usage: wg-client.sh remove <name>"
      cmd_remove "$1"
      ;;
    list|ls)
      cmd_list
      ;;
    config|show)
      [[ $# -eq 1 ]] || die "usage: wg-client.sh config <name>"
      cmd_config "$1"
      ;;
    help|-h|--help)
      usage
      ;;
    *)
      die "unknown command: ${cmd} (try: wg-client.sh help)"
      ;;
  esac
}

main "$@"
