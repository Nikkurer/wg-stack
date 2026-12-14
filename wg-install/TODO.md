# TODO

## P1

- [ ] Выделять IPv4 и IPv6 одной операцией в wg-admin.
- [ ] Поддержать второй пул в роли wg_admin.
- [ ] После миграции убрать вычисление IPv6 из wg-bot.
- [ ] Явно изолировать клиентов и проверить IPv4 и IPv6.
- [ ] Проверять фактический выход клиента через EU.

Каждый пункт закрываем после проверки с новым клиентом в отдельном контейнере AmneziaWG. Обновляем README и фиксируем результат отдельным коммитом.

## P2

- [ ] Проверить покрытие wg-mon и дополнить мониторинг VPN и уведомления о восстановлении.
- [ ] Реализовать сегменты через wg-admin, AmneziaWG и wg-bot при появлении потребности.
- [ ] Добавить site-to-site для infra при появлении удалённой сети.

## Резервирование

- [ ] Резервный EU.
- [ ] Резервный RU.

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

### Перед реализацией

Согласовать направление доступа между admin и infra. Учесть маршруты в wg-vpn,
AllowedIPs и NAT на EU, DNS на RU, права выдачи в боте и тесты матрицы доступа.
