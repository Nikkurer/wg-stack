# План рефакторинга VPN на AmneziaWG 3.1

## Цель

Перевести VPN-автоматизацию проекта на AmneziaWG 3.1 в Docker. Существующая маршрутизация RU→EU, BIRD, nftables, policy routing и host-level DNS должны сохранить текущую модель работы.

Режим обычного WireGuard не сохраняется. Новая автоматизация сразу ориентирована на AmneziaWG.

## Принятые решения

### Docker

Используется готовый образ:

```yaml
amneziawg_image: "ghcr.io/ayastrebov/docker-amneziawg:3.1.20261116"
amneziawg_network_mode: host
```

Образ не собирается локально. Kernel-модуль AmneziaWG отдельно не устанавливается: контейнер использует автоматический fallback на bundled `amneziawg-go`.

Для каждого интерфейса запускается отдельный контейнер:

- RU-клиенты: `wg-ru-clients`;
- RU↔EU на RU: `wg-ru-eu`;
- RU↔EU на EU: `wg-eu-ru`.

`network_mode: host` обязателен: интерфейсы должны появляться в сетевом namespace хоста, где работают BIRD, nftables, DNS и policy routing.

Каждый контейнер получает собственный каталог конфигурации:

```text
/opt/amneziawg/<interface>/config/wg_confs/<interface>.conf
```

Контейнеры запускаются в client mode. Переменные `PEERS` и `PEERDNS` не задаются.

### Systemd и lifecycle

Для контейнеров создаются отдельные systemd units:

```text
amneziawg-wg-ru-clients.service
amneziawg-wg-ru-eu.service
amneziawg-wg-eu-ru.service
```

Каждый unit отвечает за один контейнер и проверяет:

- контейнер запущен;
- соответствующий интерфейс существует;
- конфигурация успешно применена.

Handshake не используется как условие автоматического перезапуска. Он проверяется отдельными задачами `verify.yml`.

Порядок обновления и миграции:

1. EU: контейнер `wg-eu-ru`;
2. RU: контейнер `wg-ru-eu`;
3. RU: контейнер `wg-ru-clients`.

При обновлении сохраняется предыдущий tag/digest образа для отката.

### AWG-параметры

Параметры генерируются Ansible один раз и сохраняются в Ansible Vault. Повторный запуск не должен менять их автоматически.

Базовый профиль AWG 3.1:

```yaml
AWG_VERSION: "3.1"
AWG_RANDOM_TRAILERS: "on"
AWG_DISABLE_COOKIES: "off"
AWG_JC: 5
AWG_JMIN: 40
AWG_JMAX: 250
AWG_S1: 16
AWG_S2: 16
AWG_S3: 16
AWG_S4: 16
AWG_H1: "10000000-19999999"
AWG_H2: "20000000-29999999"
AWG_H3: "30000000-39999999"
AWG_H4: "40000000-49999999"
AWG_CONTENT_PADDING: "0"
MTU: 1280
```

`S1`–`S4` имеют одинаковое значение, поскольку включены `RandomTrailers`. `ContentPaddingAddition` отключён, чтобы не добавлять постоянное padding поверх random trailers. `DisableCookies` выключен для сохранения защиты от flood.

Профили параметров разделяются:

- клиентский интерфейс RU и все его клиенты;
- туннель RU↔EU и его оба конца.

`HeaderProtectionKey` для этих профилей разные. Внутри каждого профиля ключ одинаковый на всех соответствующих концах.

### Vault и ключи

В Vault хранятся:

```yaml
vault_amneziawg_ru_clients_private_key: "..."
vault_amneziawg_ru_eu_private_key: "..."
vault_amneziawg_eu_ru_private_key: "..."

vault_amneziawg_clients_header_protection_key: "..."
vault_amneziawg_tunnel_header_protection_key: "..."

vault_amneziawg_clients:
  alice:
    private_key: "..."
    public_key: "..."
  bob:
    private_key: "..."
    public_key: "..."
```

До доработки `wg-admin` Ansible полностью управляет клиентами:

- генерирует ключи нового клиента один раз;
- вычисляет и сохраняет public key;
- назначает адрес;
- создаёт серверный peer;
- создаёт готовый клиентский конфиг;
- не меняет ключи и адреса существующих клиентов при повторном запуске.

Клиентский список в inventory:

```yaml
amneziawg_clients:
  - name: alice
    address: 10.245.80.10/32
  - name: bob
    address: 10.245.80.11/32
```

Удаление клиента выполняется отдельным Ansible-тегом или явным удалением из inventory с контролируемой процедурой очистки. Автоматическое удаление peer’ов при случайном исчезновении записи нужно запретить до появления отдельного механизма подтверждения.

### DNS

Встроенный DNS образа отключается во всех контейнерах:

```yaml
USE_DNS: "false"
```

Не используются:

- `PEERS`;
- `PEERDNS=auto`;
- встроенный dnsmasq контейнера.

DNS остаётся на хосте и обслуживается текущей ролью `dns_domain_ru` через адрес `10.245.80.1`. Клиентские конфиги получают:

```ini
DNS = 10.245.80.1
```

Это сохраняет связку DNS → ipset → policy routing для доменов `.ru`, `.su` и `.рф`.

### IPv6

На первом этапе IPv6 forwarding отключён. IPv6-параметры не являются частью первой миграции и должны быть добавлены отдельным изменением после проверки IPv4-сценариев.

### Firewall и порты

Из-за `network_mode: host` в Compose не используется `ports:`. Порты открываются firewall хоста:

- RU-клиенты: UDP `443`;
- RU↔EU: UDP `443`;
- EU принимает туннель на UDP `443`.

TCP `443` для telego остаётся отдельным сервисом и не конфликтует с UDP `443`.

## Предлагаемая структура новой автоматизации

Существующие роли специфичные для обычного WireGuard не переиспользуются напрямую. Создаются отдельные роли:

```text
roles/amneziawg_common/
roles/amneziawg_ru/
roles/amneziawg_eu/
roles/amneziawg_clients/
```

Назначение ролей:

- `amneziawg_common`: Docker, каталоги, image, общие systemd helpers и параметры;
- `amneziawg_ru`: `wg-ru-clients`, `wg-ru-eu`, серверные конфиги и их units;
- `amneziawg_eu`: `wg-eu-ru`, конфиг и unit;
- `amneziawg_clients`: генерация client peers и готовых клиентских конфигов.

BIRD, nftables, `dns_domain_ru`, telego и прочие соседние утилиты на первом этапе не изменяются. Их зависимости переключаются на новые AWG systemd units только там, где это необходимо для порядка запуска.

## Этапы реализации

1. Добавить переменные и примеры Vault для AmneziaWG.
2. Реализовать генерацию AWG-параметров Ansible с сохранением в Vault.
3. Добавить общую роль Docker и проверку фиксированного image tag.
4. Добавить отдельные контейнеры и systemd units для интерфейсов.
5. Перенести конфиги RU↔EU на AWG 3.1.
6. Реализовать Ansible-список клиентов и генерацию ключей.
7. Реализовать серверные и клиентские конфиги `wg-ru-clients`.
8. Отключить встроенный DNS контейнеров и сохранить host-level DNS.
9. Обновить зависимости BIRD, nftables, policy routing и DNS на новые units.
10. Обновить `verify.yml` для контейнеров, интерфейсов и handshake.
11. Добавить runbook миграции, обновления и отката.
12. Провести проверку на тестовых хостах перед production-переключением.

## Критерии готовности

- Все три AWG-контейнера запускаются независимо.
- Интерфейсы сохраняют имена и адреса текущей схемы.
- RU↔EU handshake устанавливается.
- Клиентский handshake устанавливается с AWG 3.1.
- BIRD видит `wg-ru-eu` и устанавливает BGP.
- DNS `10.245.80.1` работает без встроенного DNS контейнера.
- Домены `.ru` маршрутизируются через текущую host-level policy routing.
- Зарубежный трафик клиентов идёт через EU.
- IPv6 forwarding остаётся отключённым.
- Повторный Ansible-запуск не меняет ключи, адреса и AWG-параметры.
- Откат на предыдущий image tag документирован и проверен.
