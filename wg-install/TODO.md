# TODO

## VPN-сегменты (отложено)

**Статус:** спроектировано, реализация не начата.

### Идея

Один интерфейс `wg-ru-clients` (`:443`), несколько логических сетей (сегментов). Исходящая маршрутизация (BIRD, antifilter, `wg-vpn`, domain_ru) — **одинаковая** для всех. Разделение — east-west через nftables.

### Сегменты (черновик)

| Сегмент | IPv4 | Назначение |
|---------|------|------------|
| `users` | `10.245.80.0/24` | обычные VPN-клиенты |
| `admin` | `10.66.70.0/24` | администраторы |
| `infra` | `10.66.71.0/24` | серверы, site-to-site |

IPv6 ULA: `fd66:{N}::/64` для каждого сегмента, gateway `::1`.

### Принятые решения

- **admin → users:** доступ не нужен
- **site-to-site:** отдельный сегмент `infra` (`allow_site_to_site: true`), не `--remote` внутри `admin`
- **DNS:** общий `10.245.80.1` (dnsmasq / domain_ru) для всех сегментов
- **`isolate_peers`:** `true` только для `users`; для `admin` и `infra` — peer'ы видят друг друга внутри сегмента

### Матрица east-west (`reach`)

| from \ to | users | admin | infra |
|-----------|-------|-------|-------|
| users | gateway/DNS* | ✗ | ✗ |
| admin | ✗ | ✓ | ✗ |
| infra | ✗ | ✓ | ✓ |

\* users: `isolate_peers` — нет доступа друг к другу, только к `10.245.80.1` (DNS)

### Модель inventory (черновик)

```yaml
wg_segments:
  - name: users
    ipv4_prefix: "10.245.80.0/24"
    ipv6_prefix: "fd66:66::/64"
    gateway:
      ipv4: "10.245.80.1"
      ipv6: "fd66:66::1"
    dns: true
    reach: [users]
    isolate_peers: true

  - name: admin
    ipv4_prefix: "10.66.70.0/24"
    ipv6_prefix: "fd66:70::/64"
    gateway:
      ipv4: "10.66.70.1"
      ipv6: "fd66:70::1"
    client_defaults:
      dns: "10.245.80.1"
    reach: [admin]
    isolate_peers: false

  - name: infra
    ipv4_prefix: "10.66.71.0/24"
    ipv6_prefix: "fd66:71::/64"
    gateway:
      ipv4: "10.66.71.1"
      ipv6: "fd66:71::1"
    client_defaults:
      dns: "10.245.80.1"
    reach: [infra, admin]
    isolate_peers: false
    allow_site_to_site: true
```

### Задачи реализации

- [ ] § «VPN segments» в `docs/TZ.md`
- [ ] `wg_segments` в `inventory/group_vars/all/vars.yml.example` + производные переменные
- [ ] `wireguard_ru`: multi-Address на `wg-ru-clients`, `/etc/wg/segments.yml`
- [ ] `nftables` RU: генерация `reach` + `isolate_peers` + multi-prefix NAT
- [ ] `wireguard_eu` + `nftables` EU: AllowedIPs и SNAT для всех prefixes
- [ ] `wg-client.sh`: `--segment`, `--remote` (infra), `segments list`
- [ ] `dns_domain_ru`: allow users → `10.245.80.1:53` при `isolate_peers`
- [ ] `verify.yml`: egress per segment, east-west drop между сегментами
- [ ] `README.md`: описание сегментов и runbook добавления нового

### Runbook: добавление нового сегмента

1. Добавить блок в `wg_segments` (inventory)
2. `make deploy-eu` → `make deploy-ru`
3. `sudo wg-client add … --segment <name>`

---

## wg-admin

**Статус:** реализовано (роль `wg_admin`, peer'ы только через wg-admin API).

См. [`docs/examples/wg-admin.yml.example`](docs/examples/wg-admin.yml.example) и раздел «Client peers» в README.

### Отложено в wg-admin

- **`-ip-pool` IPv6:** auto-allocation после доработки wg-admin
- Peer с IPv6: пока только вручную через `allowed_ips` в API (если нужно)

---

## Другое (отложено ранее)

- **Отказоустойчивость (HA):** резерв EU / RU, healthcheck — обсуждалось, не спроектировано
- **Обфускация RU↔EU (AmneziaWG и т.п.):** не нужна, пока туннель стабилен
