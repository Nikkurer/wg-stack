# wg-install

Ansible-плейбук для установки каскадного WireGuard VPN на двух серверах:

- **RU** — entry-нода, split-маршрутизация (BIRD 2 + antifilter BGP)
- **EU** — exit-нода, NAT в интернет (только туннель от RU, без прямых клиентов)

Подробная спецификация: [`docs/TZ.md`](docs/TZ.md).

## Требования

- Ansible 2.14+ (локально, через pyenv или venv)
- WireGuard tools (`wg`) для генерации ключей
- Ubuntu 24.04 / 26.04 на серверах
- SSH-доступ `deploy` с sudo

## Быстрый старт

### 1. Inventory

Клонируйте приватный `wg-stack-config` рядом с `wg-stack`. Команды Make из
`wg-stack/wg-install` автоматически используют его `inventory/hosts.yml`:

```bash
make syntax-check
make verify
```

Другой файл можно выбрать явно, например `make verify WG_INVENTORY=/path/to/hosts.yml`.

При прямом запуске Ansible укажите тот же путь через `-i` или
`ANSIBLE_INVENTORY`. Каталог `group_vars` должен лежать рядом с `hosts.yml`.
Для редактирования зашифрованного файла во внешнем inventory используйте
`ansible-vault edit`. Команды генерации ключей ниже предназначены для
первичной настройки локального inventory и записывают ключи в открытом виде.

Для локального inventory подготовьте файлы из примеров и запускайте команды с
`WG_INVENTORY=inventory/hosts.yml`:

```bash
cp inventory/hosts.yml.example inventory/hosts.yml
cp inventory/group_vars/all/vars.yml.example inventory/group_vars/all/vars.yml
cp inventory/group_vars/eu.yml.example inventory/group_vars/eu.yml
cp inventory/group_vars/ru.yml.example inventory/group_vars/ru.yml
```

Заполните `ssh_domain` и реальные IP, интерфейсы, BGP-параметры и пути к SSH-ключу в `inventory/group_vars/all/vars.yml`. SSH-подключение идёт на `<имя_хоста>.<ssh_domain>` (например `wgrutest.example.com`).

**Важно:** используйте каталог `inventory/group_vars/all/`, а не файл `all.yml` рядом с ним — иначе Ansible проигнорирует переменные из `all/`.

### 2. Ключи WireGuard

```bash
make vault-keys
```

Скрипт создаёт `inventory/group_vars/all/vault.yml` (не перезаписывает существующий; для принудительной перегенерации: `FORCE=1 make vault-keys`).

Публичные ключи из вывода скрипта добавьте в inventory:

- `wg_ru_eu_public_key` → `inventory/group_vars/eu.yml`
- `wg_eu_ru_public_key` → `inventory/group_vars/ru.yml`

Для production зашифруйте vault:

```bash
ansible-vault encrypt inventory/group_vars/all/vault.yml
```

### 3. Деплой

Порядок: **EU → RU**.

```bash
make syntax-check
make ping
make deploy          # полный деплой
# или по отдельности:
make deploy-eu
make deploy-ru
```

С vault-паролем:

```bash
PYENV_VERSION=ansible ansible-playbook playbooks/site.yml --ask-vault-pass
```

### 4. Проверка

```bash
make verify
```

## Кто управляет клиентами AmneziaWG

По умолчанию `amneziawg_peer_owner: ansible`: список `amneziawg_clients` и ключи
`vault_amneziawg_clients` определяют peer'ы RU. Старый `wg_admin_enabled: true`
не переключает владельца. Для API выберите **явно** `amneziawg_peer_owner: wg-admin`
в RU group vars; пример: `docs/examples/wg-admin.yml.example`.

Выберите источник артефактов по инструкции ниже. Роль проверяет запуск и CLI
кандидата на целевой ОС перед заменой рабочего бинарника.

**Первое переключение.** Остановите внешние изменения пиров; не запускайте две
раскатки одновременно. Сделайте закрытую резервную копию финального конфига,
живых пиров и state. Перенесите существующие peer'ы inventory/диска/runtime в
совместимое storage wg-admin поддерживаемым для вашего билда способом, сверив
ключи, AllowedIPs и настройки. Только затем уберите записи `amneziawg_clients`
из активного inventory (не удаляйте ключи или рабочий конфиг). При отсутствии
пиров достаточно пустого storage. Автоимпорта и автоматического сброса нет.

При обычном RU-деплое Ansible владеет только `<state>/interfaces/wg-ru-clients.base.conf`
(полная секция `[Interface]`, включая параметры AmneziaWG). Финальный
`/opt/amneziawg/wg-ru-clients/config/wg_confs/wg-ru-clients.conf` создаёт и меняет
только wg-admin. При изменениях, требующих рестарта интерфейса, роль останавливает
API, проверяет runtime против диска, устанавливает base и вызывает wg-admin
с `-render-only`. При конфликте дисковых пиров со storage контейнер не перезапускается;
API остаётся остановленным. Исправьте несовпадение и повторите полный RU-деплой.
После успешного рендера роль запускает контейнер, ждёт AWG-интерфейс, затем запускает
API. Без изменений финальный файл не рендерится и сервисы не рестартуют.
`wg-ru-eu` этим режимом не управляется. Пиры добавляйте через Unix API wg-admin.

**Возврат к Ansible** — отдельная ручная миграция, а не смена одного флага.
Остановите и отключите API, сохраните state и финальный файл, перенесите **все**
актуальные пиры в inventory/vault и сравните будущую конфигурацию. Уберите unit,
архивируйте state, выполните `systemctl daemon-reload` и только после проверки снимите `.wg-admin-owner` в каталоге
контейнера. Иначе роль откажется перезаписывать финальный файл.

## Доменная маршрутизация (RU)

Для доменов `*.ru`, `*.su`, `*.рф` с зарубежным IP трафик идёт через RU-exit (дополняет `ru.zone` и antifilter).

Явные исключения `domain_force_eu` направляют трафик через EU даже для адресов из ru.zone.
Для остальных адресов сохраняется обычный порядок antifilter → domain TLD override → ru.zone → default → EU.

В приватном `inventory/group_vars/ru.yml` задайте список точных имён, например
`domain_force_eu: [example.org, www.example.org]`. Для уже настроенного RU-шлюза
можно применить только тег `domain_force_eu` плейбука `site.yml`.
По умолчанию пустой список при включённой роли удаляет маршруты исключений и отключает таймер.

Для управления через wg-admin и Telegram включите `domain_force_eu_managed: true`.
В этом режиме `domain_force_eu` задаёт только начальные имена при первом запуске.
Текущий список и последние рабочие IPv4 хранятся в
`{{ wg_admin_config_dir }}/force-eu/domains.json`. Сохраните этот файл при переезде.
Ansible не заменяет его, даже когда список пуст. Таймер остаётся включённым.
При отключении управляемого режима снова применяется список inventory.
Проверка HTTPS требует работающего контейнера `wg-health-client` с curl.
Она показывает статус GET для пути `/` без перехода по редиректам.
Загрузка тела ограничена одним байтом, поэтому эта проверка не подтверждает
полную загрузку страницы. Таймаут запроса составляет 4 секунды.

Для независимого выбора локальных сборок задайте `wg_admin_artifact_source: local`
и путь `wg_admin_binary_src` к результату `make wg-admin-linux-amd64`.
Для бота доступны `wg_bot_artifact_source: local` и `wg_bot_local_image` с тегом
уже загруженного на сервер образа. Без этих настроек действует `wg_artifact_source`.

Раз в минуту `wg-force-eu.timer` запрашивает A-записи через DNS шлюза с учётом кеша.
В таблице VPN зарезервированы маршруты /32 с proto 196 и metric 15 через wg-ru-eu.
Они действуют для всех VPN-клиентов и всех сайтов на том же IP. Другие ответы CDN,
которые видит только клиент, могут не попасть в список. При ошибке DNS прежние
маршруты сохраняются до успешного обновления. Проверка IPv4 на шлюзе через
`ip -4 route show table wg-vpn proto 196` и `journalctl -u wg-force-eu.service`.

Клиенты **должны** использовать DNS `10.245.80.1`. Убедитесь, что в клиентском конфиге указан `DNS = 10.245.80.1`.

Настройка в `inventory/group_vars/ru.yml`:

```yaml
domain_ru_enabled: true
domain_ru_tlds: [ru, su, xn--p1ai]
domain_ru_upstream_dns: [8.8.8.8, 1.1.1.1]
```

Проверка с клиента:

```bash
curl https://ipv4-internet.yandex.net/api/v0/ip   # RU exit
curl https://2ip.ru                               # RU exit, если IP не в antifilter; иначе EU
curl https://ifconfig.me                          # EU exit
```

IPv6: foreign AAAA для `.ru` по-прежнему выходит через EU (на RU нет публичного IPv6).

## WireGuard client (Linux-сервер)

Роль `wireguard_client` ставит WG-клиент на Linux-хост (например `tg_proxy`) с автозапуском через `wg-quick@<interface>.service`.

Конфиг **берётся готовым из бота** и кладётся в репозиторий локально:

```
roles/wireguard_client/files/wg-clients/tgru.conf
```

```yaml
wg_client_enabled: true
```

Имя интерфейса = имя файла без `.conf` (для `tgru.conf` → `wg-quick@tgru`). Файлы с ключами в `.gitignore`.

```bash
ansible-playbook playbooks/site.yml --tags wireguard_client --limit tgru
```

Примеры: [`docs/examples/wireguard-client.yml.example`](docs/examples/wireguard-client.yml.example), [`docs/examples/wireguard-client.conf.example`](docs/examples/wireguard-client.conf.example).

## Telegram MTProto proxy (telego)

Опциональный [telEgo](https://github.com/Scratch-net/telego) MTProxy в Docker Compose. Включается переменной `telego_enabled` в `group_vars` или `host_vars` нужного хоста.

```yaml
telego_enabled: true
telego_mask_host: www.google.com
telego_users:
  - alice
  - bob
```

При первом деплое роль **сама генерирует секреты** для каждого имени (`telego generate`) и сохраняет их на сервере в `{{ telego_install_dir }}/secrets-state.yml`. В конце плейбука выводятся готовые ссылки `ee` (FakeTLS) и `dd` для Telegram. В ссылках используется **FQDN** (`telego_proxy_fqdn`, по умолчанию `ansible_host` из inventory), не IP.

Полный пример: [`docs/examples/telego.yml.example`](docs/examples/telego.yml.example)

Ручной override секрета (опционально): `telego_secrets: { alice: "..." }`.

По умолчанию прокси слушает **TCP 443** (WireGuard клиенты — **UDP 443**, конфликта нет). nftables открывает порт при `telego_open_firewall: true`.

```bash
ansible-playbook playbooks/site.yml --tags telego,nftables --limit ru   # telego на RU entry
ansible-playbook playbooks/site.yml --tags telego,wireguard_client --limit tg_proxy
```

## Источники артефактов

Для деплоя готовых релизов задайте версии в `group_vars/ru.yml` рабочего
inventory:

```yaml
wg_artifact_source: release
wg_tools_release_version: v0.2.2  # Один релиз для wg-admin и wgctl
wg_mon_release_version: v0.2.0
wg_bot_release_version: v0.4.0
```

Для отчёта «Нагрузка VPN» (`/vpnload`) используйте эти версии и настройте [`WG_MON_SOCKET`](../wg-mon/README.md#запуск) в `wg-bot`.

RU-шлюз скачивает Linux-бинарники для своей архитектуры из
[Nikkurer/wg-stack Releases](https://github.com/Nikkurer/wg-stack/releases)
и проверяет каждый по `SHA256SUMS` соответствующего релиза. Docker Compose
скачивает `ghcr.io/nikkurer/wg-bot:<версия>`. Для загрузки шлюзу нужен HTTPS-доступ
к GitHub Releases и GHCR.

Для разработки укажите `wg_artifact_source: local` или переопределите режим
на один запуск:

```bash
make update-wg-tools VAULT_ARGS='--ask-vault-pass -e wg_artifact_source=local'
make deploy-wg-bot VAULT_ARGS='--ask-vault-pass -e wg_artifact_source=local'
```

В локальном режиме `wg_admin_binary_src`, `wgctl_binary_src` и
`wg_mon_binary_src` указывают на абсолютные пути к готовым Linux-бинарникам
на контроллере. Бот собирается на RU из каталога `wg_bot_source`. Если
на RU уже загружен или собран dev-образ, задайте его тег в
`wg_bot_local_image`, например `wg-bot:dev`. По умолчанию используется
локальный режим.

## Telegram-бот wg-bot

На RU-шлюзе с работающим `wg-admin` задайте в `inventory/group_vars/ru.yml`:

```yaml
wg_bot_enabled: true
wg_bot_allowed_users:
  - 123456789
# wg_bot_source: /absolute/path/to/wg-bot
```

Запишите токен бота в Ansible Vault как `vault_wg_bot_telegram_token`.
Если `wg-admin` ограничивает изменяющие операции по UID, включите UID
контейнера `1000` в разрешённый список и сохраните остальные записи.

Для первой раскатки вместе с API используйте `make deploy-ru`.
Для отдельной установки на настроенном RU-шлюзе или обновления бота:

```bash
PYENV_VERSION=ansible ansible-playbook playbooks/site.yml --limit ru --tags wg_bot
```

В локальном режиме Docker по умолчанию собирает образ из соседнего каталога `../wg-bot`.
Файлы клиентов и состояние хранятся в `/var/lib/wg-bot`.
При `wg_mon_enabled: true` бот также получает доступ к сокету отчётов.

## Теги Ansible

`make update-wg-tools` обновляет `wg-admin` и `wgctl` на настроенном RU-шлюзе.
Если задано `wg_mon_enabled: true`, после них устанавливается или обновляется
коллектор из выбранного источника. Для отдельного запуска есть
`make deploy-wg-mon` и `make deploy-wg-bot`.

### Учёт трафика через wg-mon

На RU-шлюзе с работающим `wg-admin` можно включить сбор статистики трафика.
Добавьте в `inventory/group_vars/ru.yml`:

```yaml
wg_mon_enabled: true
# В режиме release задайте wg_mon_release_version.
# В режиме local задайте wg_mon_binary_src.
```

В режиме `local` укажите абсолютный путь к готовому Linux-бинарнику для
архитектуры шлюза. Собрать его можно из соседнего проекта:

```bash
(cd ../wg-mon && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o /tmp/wg-mon-linux-amd64 .)
```

Для первой установки используйте `make deploy-ru`, а для установки
поверх настроенного API или отдельного обновления коллектора —
`PYENV_VERSION=ansible ansible-playbook playbooks/site.yml --limit ru --tags wg_mon`.
SQLite встроена в бинарник. Коллектор читает Unix-сокет
`wg-admin`, хранит историю в `/var/lib/wg-mon` и выдаёт отчёты через
`/run/wg-mon/wg-mon.sock`. Доступ к сокету отчётов предоставляется группе
`wg-mon`. Обновление бинарника или unit перезапускает только коллектор.

#### Переход с Python-версии

1. На RU-шлюзе остановите коллектор и сделайте закрытую копию всего каталога
   состояния, включая файлы журнала SQLite:

   ```bash
   sudo systemctl stop wg-mon.service
   sudo install -d -m 0700 /root/wg-mon-backups
   sudo cp -a /var/lib/wg-mon "/root/wg-mon-backups/$(date +%Y%m%d-%H%M%S)"
   ```

2. Запустите раскатку с тегом `wg_mon`. Роль заменит прежний unit и запустит
   Go-версию с той же базой `/var/lib/wg-mon/traffic.sqlite3` и тем же сокетом.
3. Проверьте `sudo systemctl status wg-mon.service`,
   `sudo journalctl -u wg-mon.service -n 30` и запрос отчёта через бота.
   После проверки удалите старый пакет Python командой
   `sudo rm -r -- /opt/wg-mon/wg_mon`. Сохраните каталог `/var/lib/wg-mon`,
   пользователя и группу `wg-mon`: они используются Go-версией.

Если на уже настроенном RU изменились только бинарники `wg-admin` и `wgctl`,
обновите их вместе, без полной раскатки:

```bash
PYENV_VERSION=ansible ansible-playbook playbooks/site.yml --limit ru --tags wg_tools
```

Тег требует режима `wg-admin`, работающего API и обоих артефактов из
выбранного источника. Оба кандидата проверяются до замены.
При изменении демона перезапускается только API; обновление одного CLI не требует
рестарта. VPN, пиры, шаблон клиента и пакеты эта команда не изменяет. Для первой
установки или изменения зависимостей используйте `make deploy-ru`.

```bash
ansible-playbook playbooks/site.yml --tags wireguard   # только WireGuard
ansible-playbook playbooks/site.yml --tags nftables    # только firewall
ansible-playbook playbooks/site.yml --tags bird        # только BIRD (RU)
ansible-playbook playbooks/site.yml --tags domain_ru   # DNS + domain routing (RU)
ansible-playbook playbooks/site.yml --tags telego        # только telego MTProxy
ansible-playbook playbooks/site.yml --tags wireguard_client  # WG-клиент на Linux-хосте
ansible-playbook playbooks/site.yml --limit eu         # только EU
ansible-playbook playbooks/site.yml --limit ru         # только RU
```

## Чеклист приёмки (ТЗ §11)

| # | Проверка | Как |
|---|----------|-----|
| 1 | WG интерфейсы up, туннель RU↔EU | `make verify`, `wg show` |
| 2 | BGP Established | `birdc show protocols all antifilter` |
| 3 | RU-клиент → RU IP (ru.zone) | exit IP RU |
| 3b | RU-клиент → `.ru` с foreign IP | exit IP RU (`curl 2ip.ru`) |
| 4 | RU-клиент → зарубежный IP | exit IP EU |
| 5 | RU-клиент → antifilter IP | exit IP EU |
| 6 | RU-клиент IPv6 | через EU |
| 7 | BGP down → fallback lst | `birdc disable antifilter`, проверить маршруты |
| 8 | Повторный прогон без даунтайма | второй `make deploy`, `changed=0` |
| 9 | Смена `antifilter_communities` | изменить inventory + `make deploy-ru` |

## Структура

```
├── playbooks/
│   ├── site.yml       # основной деплой
│   └── verify.yml     # post-deploy проверки
├── roles/
│   ├── wireguard_common/
│   ├── wireguard_eu/
│   ├── wireguard_ru/
│   ├── nftables/
│   ├── bird_antifilter/
│   ├── dns_domain_ru/
│   ├── wg_admin/
│   ├── telego/
│   └── wireguard_client/
├── inventory/         # example-файлы; live inventory в .gitignore
├── scripts/
│   └── generate-vault-keys.sh
└── docs/
    ├── TZ.md
    └── examples/
        ├── wg-admin.yml.example
        ├── telego.yml.example
        ├── wireguard-client.yml.example
        └── wireguard-client.conf.example
```

## Восстановление RU после сбоя маршрутизации

Если SSH пропал из-за default route через туннель (до настройки BIRD):

```bash
sudo systemctl stop bird
sudo wg-quick down wg-ru-eu 2>/dev/null
sudo ip route del default dev wg-ru-eu 2>/dev/null
```

Затем снова `make deploy-ru`.

## Makefile

| Target | Описание |
|--------|----------|
| `make vault-keys` | Сгенерировать ключи в vault |
| `make syntax-check` | Проверить синтаксис playbooks |
| `make ping` | Проверить SSH от имени пользователя подключения, затем выполнить `sudo -n -u root true` на EU и RU без запроса пароля. |
| `make deploy` | Полный деплой |
| `make deploy-eu` | Только EU |
| `make deploy-ru` | Только RU |
| `make verify` | Проверки на живых серверах |
| `make mtu-servers` | Найти максимальный MTU туннеля между шлюзами с временным повышением |
| `make mtu-client` | Проверить текущий MTU с подключённого VPN-клиента до RU |
| `make rollout` | Последовательно: `syntax-check` → `ping` → `deploy` → `verify`. При ошибке следующие шаги не запускаются. |

## AmneziaWG deployment

На RU-шлюзе роль `amneziawg_ru` отключает `tx-udp-segmentation` на `public_interface`.
На `gwru` это устранило просадку скорости скачивания через VPN. Настройку при
загрузке восстанавливает `amneziawg-udp-segmentation.service`. На уже настроенном
RU-шлюзе её можно применить отдельно через `--limit ru --tags udp_segmentation`.

Основной playbook разворачивает AmneziaWG 3.1 в трёх отдельных Docker-контейнерах: `wg-ru-clients`, `wg-ru-eu` и `wg-eu-ru`. Используется `network_mode: host`; встроенный DNS образа отключён (`USE_DNS=false`), поэтому доменная маршрутизация остаётся в host-level `dns_domain_ru`.

Образ по умолчанию: `ghcr.io/ayastrebov/docker-amneziawg:3.1.20260812`. Тег `3.1.20261116` у этого репозитория в GHCR отсутствует; перед production нужно подтвердить выбранный доступный тег и при необходимости заменить его в `inventory/group_vars/all/vars.yml`.

Секреты создаются вспомогательным скриптом и затем шифруются: `scripts/generate-amneziawg-vault-keys.sh`, `ansible-vault encrypt inventory/group_vars/all/vault.yml`. Клиентские записи пока задаются через `amneziawg_clients` и `vault_amneziawg_clients`; peer-конфиги генерируются Ansible.

Проверки: `make syntax-check`, затем `make deploy-eu`, `make deploy-ru` и `make verify`.

### Проверка MTU

На развёрнутом VPN доступны два диагностических запуска:

- `make mtu-servers` проверяет туннель RU↔EU в обе стороны и подтверждает общий размер. Плейбук автоматически поднимает MTU до `MTU_MAX` на каждом шлюзе, где текущее значение ниже, а после проверки восстанавливает исходный MTU. Для изменения нужен sudo. На случай потери SSH плейбук заранее ставит таймер отката на 20 минут.
- `make mtu-client` запускается на подключённом клиенте Linux или macOS и проверяет путь до RU. Например, `make mtu-client MTU_CLIENT_PEER=10.245.80.1 MTU_MIN=1280 MTU_MAX=1400`. Для проверки выше текущего MTU сначала вручную поднимите его на клиенте и на клиентском интерфейсе RU.

Обе команды используют двоичный поиск в диапазоне `MTU_MIN=1280` — `MTU_MAX=1448` по умолчанию. На каждом шаге отправляется 20 IPv4 ICMP-запросов с запретом фрагментации. Неудачная серия повторяется, а найденный размер и следующий байт перепроверяются. Если проходит верхняя граница, результат означает «не менее указанного размера».

Проверки запускаются отдельно от раскатки. Перед сохранением MTU проверьте внешнюю UDP-фрагментацию и скорость под нагрузкой. Для клиента повторите замер в сетях, которыми пользуетесь.

### Автоматическая выдача двух адресов

Для установки с владельцем `wg-admin` выберите сборку с флагом `-ip-pool-v6`
и задайте в inventory `wg_admin_ip_pool_v6: "{{ wg_client_ipv6_prefix }}"`.
Основной пул должен быть IPv4. По умолчанию дополнительный пул выключен
для совместимости со старыми версиями. Роль проверяет наличие флага до установки.

Выполните `make deploy-eu`, затем `make deploy-ru`. При заданном втором пуле RU роль
включает IPv6 forwarding на обоих шлюзах. Команда `make update-wg-tools` обновляет только
бинарники. До обновления бота проверьте `data.pool_v6` в `GET /ip/allocated`
и выдачу пары адресов новому клиенту. Адреса существующих клиентов сохраняются.

При включении второго пула обновите одновременно `wgctl` и `wg-admin`.
В новых шаблонах CLI и бота появится маршрут `::/0`. Для уже выданных
профилей с одним IPv4 старый файл сохраняется. Перед использованием нового
шаблона для такого клиента проверьте наличие IPv6 в его `allowed_ips`.

### Изоляция клиентов на RU

В цепочке `forward` RU отбрасывает пакеты с `wg-ru-clients` к обоим клиентским
префиксам до проверки состояния соединения. Правило действует и при выборе
маршрута через EU. Доступ к самому шлюзу, включая DNS и SSH, регулирует
отдельная цепочка `input`. Перед установкой роль проверяет файл через `nft -c`.

`make verify` проверяет порядок правил на работающем RU. Для проверки пакетами
отправьте ping и ping6 от одного подключённого клиента другому. Ответов быть
не должно, а оба счётчика drop в `sudo nft list chain inet filter forward`
должны вырасти. Проверьте также, что адреса шлюза по-прежнему отвечают.

### Проверка выхода через EU и RU с клиента

`make verify` запускает проверку на хостах с `wg_client_enabled: true`
в контейнере `amneziawg-<wg_client_interface>` (по умолчанию `amneziawg-wg0`).
Без таких хостов клиентская проверка пропускается. Для отдельного локального
контейнера запустите из `wg-install` следующую команду с его именем.

```bash
PYENV_VERSION=ansible ansible-playbook -i ../../wg-stack-config/inventory/hosts.yml \
  --ask-vault-pass playbooks/client-egress.yml \
  -e wg_verify_container=amneziawg-test -e wg_client_interface=wg0 -e wg_verify_ipv6=true
```

Контейнер должен быть подключён к VPN и содержать curl. На хосте нужны Python 3
и Docker. Проверка привязывает запрос к интерфейсу туннеля, отключает прокси
и сравнивает ответ `https://ifconfig.me/ip` с адресами первого EU в inventory.
IPv4 проверяется всегда, IPv6 по умолчанию включён при заданном втором пуле RU.
Для собственного сервиса, возвращающего IP текстом, задайте `wg_verify_url`.
Несовпадение адреса, таймаут или отсутствие маршрута завершают проверку ошибкой.

При включённом `domain_ru_enabled` и наличии `ru` в `domain_ru_tlds` тот же
клиент запрашивает по IPv4 `https://myip.ru/index_small.php`. Поле «Ваш IP-адрес»
должно совпасть с `public_ipv4` первого RU. Для работы доменного правила клиент
должен использовать DNS шлюза RU. При несовпадении скрипт повторяет запрос один
раз через `domain_ru_poll_interval + 1` секунд (по умолчанию 3 секунды), чтобы
монитор успел добавить маршрут. Повторное несовпадение завершает проверку ошибкой.

Для другого сервиса в зоне .ru задайте `wg_verify_ru_url` с ответом в виде IP
текстом. Проверка показывает фактический выход к выбранному сайту. Она сама
по себе не определяет, какое правило выбрало маршрут.

### Постоянная проверка VPN на RU

Включите `wg_mon_enabled: true` и `wg_health_enabled: true` в группе RU.
Нужны владелец `wg-admin`, установленный `wgctl` с шаблоном, маршрутизация
домена ru и сборка wg-mon с `--health-file`. Выполните `make deploy-ru`.
Для IPv6 включите второй пул **до** выдачи профиля.

При первом запуске Ansible через wgctl создаёт peer `wg-health` и сохраняет
его профиль в закрытом каталоге `/etc/wg-health`. Выдачу выполняет первый
пользователь из `wg_admin_group_members` (при пустом списке — root). Через
`wg_health_issuer` можно указать другого пользователя с доступом к API.
Архив выдачи хранится в `/var/lib/wg-health-issue`. Повторный запуск использует
установленный профиль. Контейнер `wg-health-client` работает в собственной сети Docker
на RU. Он проверяет туннель и выходы изнутри сети, но не доступность публичного
порта с внешнего устройства. При смене ключей, адресов или пула обновите
и профиль этого клиента.

Раз в минуту `wg-health.timer` проверяет интерфейсы RU, доступность EU через
туннель, шлюз клиента и DNS. Каждые пять минут проверяются BGP antifilter,
выход через EU и myip.ru через RU. Неудачный внешний запрос может означать
и недоступность самого проверочного сайта. Логи доступны через
`journalctl -u wg-health.service`. Для отключения установите `wg_health_enabled: false`
и выполните `make deploy-wg-mon`, пока wg-mon включён. Профиль и peer сохраняются.

Для уведомлений используйте сборку wg-bot с `/health` и включите `wg_bot_enabled`.
После изменения `wg_health_enabled` обновите и конфигурацию бота через
`make deploy-wg-bot` или выполните полный `make deploy-ru`. Команда `/health`
доступна администраторам в личном чате. Оповещения после трёх неудачных замеров
и при восстановлении получают пользователи из `wg_bot_allowed_users`.

### Связь бота с wg-admin после перезапуска API

Docker монтирует каталог `/run/wg-admin` в контейнер бота. Параметр
`RuntimeDirectoryPreserve=yes` сохраняет каталог при остановке и перезапуске
службы. Сам сокет пересоздаётся внутри него. `make verify` проверяет чтение
состояния интерфейса через API из работающего контейнера бота.

На старых установках обновите unit через `make deploy-ru` до следующего
обновления бинарников. Если бот уже потерял сокет, после запуска API
однократно выполните `sudo docker compose -f /opt/wg-bot/compose.yaml restart wg-bot`.
