# Техническое задание v1.0

**Проект:** wg-install  
**Назначение:** Ansible-плейбук установки и настройки WireGuard на RU и EU серверах (каскадный VPN)  
**Статус:** согласовано, готово к реализации  
**Дата:** 2026-06-15

---

## 1. Цель и область применения

Разработать Ansible-плейбук для автоматической установки и настройки WireGuard на двух серверах:

- **RU** — entry-нода в РФ, split-маршрутизация, SNAT для локального трафика
- **EU** — exit-нода в Европе, NAT для выхода в интернет

### В scope

- Установка WireGuard, BIRD 2, nftables
- Настройка туннеля RU↔EU
- BGP + fallback маршрутизации через antifilter.download
- IPv4 и IPv6 (в рамках ограничений серверов, см. раздел 4)
- Генерация серверных ключей из Ansible Vault
- Полная перезапись правил firewall

### Вне scope

- Заполнение inventory (заказчик)
- Создание client peers и конфигов клиентов
- Запуск плейбука (заказчик)
- Мониторинг, web-UI, биллинг

---

## 2. Архитектура

### 2.1. Схема

```
Клиент ──443/udp──► RU (wg-ru-clients)
                         │
            ┌────────────┼────────────┐
            │            │            │
      РФ IPv4       antifilter    не-РФ IPv4
      (ru.zone)     (BGP/lst)     (default)
            │            │            │
            ▼            └──────┬───────┘
      SNAT RU                   │
      direct                    ▼
                         wg-ru-eu ──51821/udp──► EU (wg-eu-ru)
                                                    │
                                               SNAT EU
                                                    ▼
                                               Интернет

Клиент ──443/udp──► EU (wg-eu-clients) ──► SNAT EU ──► Интернет

IPv6 RU-клиентов: весь трафик ──► wg-ru-eu ──► EU (на RU нет публичного IPv6)
```

### 2.2. Роли серверов

| Сервер | WireGuard-интерфейсы | Демоны |
|--------|----------------------|--------|
| **RU** | `wg-ru-clients`, `wg-ru-eu` | BIRD 2, nftables |
| **EU** | `wg-eu-ru`, `wg-eu-clients` | nftables |

Клиенты могут подключаться к RU или EU независимо. Client peers добавляются вручную.

---

## 3. Сетевая топология

### 3.1. IPv4

| Назначение | Подсеть | Адрес сервера |
|------------|---------|---------------|
| RU-клиенты | `10.245.80.0/24` | RU: `10.245.80.1` |
| Туннель RU↔EU | `10.245.81.0/30` | RU: `.1`, EU: `.2` |
| EU-клиенты | `10.66.68.0/24` | EU: `10.66.68.1` |

EU-клиенты — отдельная подсеть (не `10.245.80.0/24`), чтобы избежать конфликтов маршрутизации и SNAT.

### 3.2. IPv6

| Назначение | Подсеть | Комментар |
|------------|---------|-----------|
| RU-клиенты | ULA `fd66:66::/64` | gw `fd66:66::1`; выход только через EU |
| Туннель RU↔EU | ULA `fd66:67::/64` | RU: `::1`, EU: `::2` |
| EU-кliенты | GUA из `/64` EU | gw `::1`; адреса из публичного `/64` EU |

**Ограничение:** на RU-сервере нет публичного IPv6. На EU-сервере есть IPv6 `/64`.

### 3.3. Порты

| Сервис | Порт | Протокол |
|--------|------|----------|
| WireGuard клиенты (RU, EU) | **443** | UDP (маскировка под QUIC/HTTP3) |
| Туннель RU↔EU | **51821** | UDP (listen на EU, доступ с IP RU) |

### 3.4. MTU

WireGuard-интерфейсы: `1420` (настраивается переменной `wg_mtu`).

---

## 4. Маршрутизация на RU-сервере (BIRD 2)

### 4.1. Политика IPv4

| Класс трафика | Маршрут | SNAT |
|---------------|---------|------|
| РФ-сегмент (ipdeny `ru.zone`), не в antifilter | Direct через публичный IF | RU |
| Не-РФ (всё, что не в `ru.zone`) | `wg-ru-eu` → EU | EU |
| Префиксы BGP antifilter | `wg-ru-eu` → EU | EU |
| СНГ (не RU) | Через EU (как «не-РФ») | EU |

**Объединённое правило:**

```
EU-туннель ← (назначение ∉ РФ-сегмент) ∪ (назначение ∈ BGP/lst antifilter)
RU-выход   ← (назначение ∈ РФ-сегмент) ∧ (назначение ∉ antifilter)
```

**Приоритет (longest prefix match):** antifilter `/32` > ru.zone > default `0.0.0.0/0` → EU.

**Default route:** `0.0.0.0/0` → `wg-ru-eu`. Исключения — префиксы `ru.zone` → direct.

### 4.2. Политика IPv6 (вариант A)

На RU нет публичного IPv6 → **весь IPv6 трафик RU-клиентов** идёт через EU-туннель.

| Класс | Маршрут |
|-------|---------|
| Default `::/0` | `wg-ru-eu` → EU |
| `ru-ipv6.zone` | Маршруты в kernel (direct), фактический выход через EU |
| BGP antifilter IPv6 | `wg-ru-eu` (если upstream отдаёт) |

Fallback `allyouneed.lst` — **только IPv4**.

### 4.3. РФ-сегмент

| Параметр | Значение |
|----------|----------|
| Источник IPv4 | https://www.ipdeny.com/ipblocks/data/countries/ru.zone |
| Источник IPv6 | https://www.ipdeny.com/ipblocks/data/countries/ru-ipv6.zone |
| Критерий | Страна регистрации IP (зарубежные IP RU-сервисов → EU) |
| Обновление | Раз в сутки (systemd timer / cron) |

### 4.4. BGP antifilter.download

| Параметр | Значение |
|----------|----------|
| Peer IP | `45.154.73.71` |
| Peer AS | `65432` |
| Hold timer | `240` сек |
| Local AS | Задаётся в inventory (любой, кроме `65432`) |
| Export | Запрещён |
| Default route от peer | Фильтровать (не принимать) |
| Peer prefix `45.154.73.71/32` | Static route через основной шлюз (не в туннель) |

**Communities** — переменная `antifilter_communities` в inventory.  
Example default: `["65432:100", "65432:200"]` (subnet.lst + ipsum.lst).

| Community | Список |
|-----------|--------|
| `65432:100` | subnet.lst |
| `65432:200` | ipsum.lst |
| `65432:300` | ip.lst (upstream не использует) |
| `65432:400` | Google IPv4 |
| `65432:500` | community list |

Перенастройка communities: изменить inventory → перекатать плейбук.

### 4.5. Fallback allyouneed.lst

| Параметр | Значение |
|----------|----------|
| URL | https://antifilter.download/list/allyouneed.lst |
| Протокол | Только IPv4 |
| Обновление | Периодически (cron/timer) |
| BGP up | Маршруты **только** из BGP, lst не используется |
| BGP down | Маршруты из lst **подменяют** BGP-маршруты |

---

## 5. WireGuard

### 5.1. Общее (оба сервера)

- Пакет `wireguard` (Ubuntu 24.04 / 26.04 LTS)
- Конфиги: `/etc/wireguard/<interface>.conf`
- systemd: `wg-quick@<interface>`, enabled
- `net.ipv4.ip_forward=1`, `net.ipv6.conf.all.forwarding=1`
- Private keys — из Ansible Vault (не перегенерировать при повторном прогоне)

### 5.2. RU-сервер

**`wg-ru-clients`**
- Listen: `:443/udp`
- Address: `10.245.80.1/24`, `fd66:66::1/64`
- Client peers: **не создаются** плейбуком

**`wg-ru-eu`**
- Peer → EU (`Endpoint`: публичный IP EU, порт `51821`)
- `AllowedIPs`: `0.0.0.0/0`, `::/0`
- PersistentKeepalive: не требуется (RU с белым IP)

### 5.3. EU-сервер

**`wg-eu-ru`**
- Listen: `:51821/udp`
- Address: `10.245.81.2/30`, `fd66:67::2/64`
- Peer → RU (public key из vault)
- `AllowedIPs`: `10.245.80.0/24`, `fd66:66::/64`

**`wg-eu-clients`**
- Listen: `:443/udp`
- Address: `10.66.68.1/24`, GUA `::1/64` (из `/64` EU)
- Client peers: **не создаются** плейбуком

### 5.4. Туннель RU↔EU

Единственный cross-server peer, который плейбук создаёт автоматически.  
Ключи — заранее в Vault, public keys прописываются в peer-секции обоих серверов.

---

## 6. NAT и firewall (nftables)

### 6.1. Принципы

- **nftables** (не iptables-legacy)
- Существующие правила **полностью заменяются**
- Default policy: `input drop`, `forward drop`, `output accept`

### 6.2. NAT

| Сервер | Условие | Действие |
|--------|---------|----------|
| RU | IPv4 из `10.245.80.0/24`, маршрут direct (не через `wg-ru-eu`) | masquerade на публичном IF |
| EU | `10.66.68.0/24`, `fd66:68::/64` (EU-клиенты) | masquerade |
| EU | `10.245.80.0/24`, `fd66:66::/64` (из туннеля RU) | masquerade |
| EU | IPv6 GUA клиентов | masquerade |

### 6.3. RU — входящие порты

| Порт | Назначение |
|------|------------|
| `443/udp` | WireGuard клиенты |
| `51821/udp` | Исходящий к EU (ответный трафик) |
| `179/tcp` | Исходящий BGP к `45.154.73.71` |
| SSH | Порт из inventory, **без ограничения по IP** |

Forward: `wg-ru-clients` ↔ `wg-ru-eu`, `wg-ru-clients` ↔ WAN.

### 6.4. EU — входящие порты

| Порт | Назначение |
|------|------------|
| `443/udp` | WireGuard клиенты |
| `51821/udp` | Туннель от RU (только source IP = RU public) |
| SSH | Порт из inventory, **без ограничения по IP** |

Forward: `wg-eu-ru` → WAN, `wg-eu-clients` → WAN.

---

## 7. Ключи и секреты (Ansible Vault)

Ключи генерируются **заранее** и хранятся в Vault:

```
vault_wg_ru_clients_private_key
vault_wg_ru_eu_private_key
vault_wg_eu_ru_private_key
vault_wg_eu_clients_private_key
```

Public keys вычисляются из private.  
При повторном прогоне ключи **не перегенерируются**, если уже существуют на сервере.

---

## 8. Inventory (контракт переменных)

Заполняет заказчик. Example:

```yaml
# inventory/group_vars/all.yml
wg_client_port: 443
wg_tunnel_port: 51821
wg_mtu: 1420

# inventory/host_vars/ru.yml
server_role: ru
public_ipv4: "x.x.x.x"
public_interface: eth0
ssh_port: 22
bgp_local_as: 65001
bgp_router_id: "x.x.x.x"
antifilter_communities:
  - "65432:100"
  - "65432:200"

# inventory/host_vars/eu.yml
server_role: eu
public_ipv4: "y.y.y.y"
public_ipv6: "2001:db8::1"       # GUA, /64
public_interface: eth0
ssh_port: 22
wg_eu_clients_ipv6_prefix: "2001:db8:1234::/64"
```

---

## 9. Окружение

| Параметр | Значение |
|----------|----------|
| ОС | Ubuntu 24.04 LTS, Ubuntu 26.04 LTS |
| RU-сервер | Белый IPv4, без публичного IPv6 |
| EU-сервер | Белый IPv4 + IPv6 `/64` |
| Клиентов | ~100 на сегмент (подсеть /64 достаточна) |
| Демон маршрутизации | BIRD 2 |
| Порядок деплоя | EU → RU |

---

## 10. Структура репозитория

```
wg-install/
├── docs/
│   └── TZ.md                    # этот документ
├── ansible.cfg
├── inventory/
│   ├── hosts.yml.example
│   └── group_vars/
│       ├── all.yml.example
│       └── vault.yml.example
├── playbooks/
│   └── site.yml
├── roles/
│   ├── wireguard_common/        # пакеты, sysctl, ключи, systemd
│   ├── wireguard_ru/            # wg-ru-clients, wg-ru-eu
│   ├── wireguard_eu/            # wg-eu-ru, wg-eu-clients
│   ├── bird_antifilter/         # BIRD, ru.zone, allyouneed.lst fallback
│   └── nftables/                # firewall + NAT
└── README.md
```

---

## 11. Критерии приёмки

1. `wg show` — все интерфейсы up, туннель RU↔EU handshake OK
2. BGP-сессия с `45.154.73.71` — Established, маршруты в kernel
3. RU-клиент → RU IP (не antifilter) → exit IP **RU**
4. RU-клиент → зарубежный IP → exit IP **EU**
5. RU-клиент → antifilter IP (в т.ч. в RU-диапазоне) → exit IP **EU**
6. EU-клиент → exit IP **EU** напрямую
7. IPv6 EU-клиентов — GUA из `/64`
8. IPv6 RU-клиентов — через EU
9. BGP down → fallback `allyouneed.lst` работает (IPv4)
10. Повторный прогон — без даунтайма, без перегенерации ключей
11. Изменение `antifilter_communities` в inventory + перекат → новые communities применены

---

## 12. История решений

| Дата | Решение |
|------|---------|
| 2026-06-15 | Клиентский порт 443/udp (QUIC), туннель 51821/udp |
| 2026-06-15 | РФ-сегмент: ipdeny ru.zone, обновление раз в сутки |
| 2026-06-15 | Маршрутизация: default → EU; ru.zone → direct; antifilter → EU |
| 2026-06-15 | Fallback allyouneed.lst при падении BGP (IPv4 only) |
| 2026-06-15 | IPv6 RU-клиентов: весь через EU (вариант A) |
| 2026-06-15 | BIRD 2, ключи в Vault, СНГ через EU |
| 2026-06-15 | SSH без ограничения по IP, firewall полная перезапись |
| 2026-06-15 | Communities antifilter — из inventory |
