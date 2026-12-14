# wg-admin

Сервис управления WireGuard и клиентским интерфейсом AmneziaWG из `wg-install`. HTTP API доступен через Unix socket. По умолчанию используется обычный WireGuard; существующие установки не переключаются автоматически.

## AmneziaWG из wg-install

### Локальная консоль wgctl (CLI и TUI)

`wgctl` запускается на RU-узле от имени оператора с доступом к сокету `wg-admin`. Для установки через `wg-install` укажите `amneziawg_peer_owner: wg-admin`, `wg_admin_binary_src` и `wgctl_binary_src` (абсолютные пути к Linux-бинарникам на контроллере). Установщик ставит `qrencode` и рендерит `/etc/wgctl/client.conf.tpl` для группы сокета. `wgctl` не требует Docker, sudo или доступа к серверному приватному ключу.

```sh
wgctl tui
wgctl client add alice                         # вывести профиль и QR, не архивировать
wgctl client add bob --out bob.conf --archive  # файл 0600, QR и абсолютный путь архивной копии
wgctl client export bob --out bob-copy.conf
wgctl client qr bob
wgctl --json client list
wgctl status; wgctl ip; wgctl drift
wgctl client update alice --description laptop
wgctl client remove laptop --yes
```

`--no-archive` действует по умолчанию. При `--out bob.conf`, `--archive` и `client export bob --out copy.conf` рядом с каждым сохраняемым `.conf` появляется одноимённый `.png` с правами `0600`. Без `--out` и `--archive` после успешной выдачи постоянных копий нет. В JSON QR передаётся как `qr_png_base64`, без вызова просмотрщика. И конфигурация, и PNG содержат приватный ключ: не записывайте сессию выдачи.

Для экранного просмотра **на сервере, где запускается `wgctl`**, нужны `mcat` (проверено с CLI версии 0.6.9), `qrencode` и `less` с поддержкой `--mouse`. QR строится как PNG с полями `-m2`. В TUI текст профиля открывается в `less`: прокрутка колесом, стрелками или Page Up/Down; `q` закрывает текст. Сам QR открывается отдельно в интерактивном `mcat`, в CLI — выводится через `mcat` без пейджера. Для старых архивов достаточно исходного `.conf`: `client qr` не требует заранее сохранённого PNG.

Архив личный для пользователя: `$XDG_STATE_HOME/wgctl` или `~/.local/state/wgctl` (`0700`, профили `0600`). Путь можно задать глобальным `--archive-dir`. Архив — снимок на момент выдачи: изменение описания или отзыв пира не переименовывают и не удаляют ранее сохранённые копии. Имя в `export`/`qr` — имя **при выдаче**. Если описание неоднозначно, для изменения/отзыва используйте публичный ключ.

Если связь с API или вывод оборвались после начала выдачи, повторите `client add` от того же пользователя с тем же именем, каталогом и режимом архива. Закрытая временная запись `.pending` позволяет завершить выдачу с исходным ключом; после успешной выдачи она удаляется, в том числе без архива. Не удаляйте такую запись, пока не сверили уже зарегистрированный пир. Не пытайтесь повторно зарегистрировать клиента из-под другого пользователя. После успешной **одноразовой** выдачи получить эту копию снова можно только из файла, который вы сами сохранили.

Команды для сборки `wgctl` и передачи бинарника в `wg-install` приведены в разделе [Сборка wgctl](#сборка-wgctl).

Для `wg-ru-clients` выберите в `wg-install` одного владельца пиров: inventory Ansible **или** `wg-admin`. Во втором режиме используйте роль установщика, а не пример `wg-admin.service` для обычного WireGuard. `wg-ru-eu` этим backend не управляется.

| Кто пишет | Что именно |
|---|---|
| Ansible | `<config-dir>/interfaces/wg-ru-clients.base.conf` — полная секция `[Interface]`, включая AWG-ключи, MTU и Address |
| wg-admin | `<config-dir>/peers/*.json` и итоговый `/opt/amneziawg/wg-ru-clients/config/wg_confs/wg-ru-clients.conf` |

Офлайн-команда перед запуском контейнера (пути должны совпадать с unit):

```sh
wg-admin -backend amneziawg-docker -interface wg-ru-clients \
  -config-dir /etc/wireguard/wg-admin \
  -system-config-dir /opt/amneziawg/wg-ru-clients/config/wg_confs -render-only
```

Команда не обращается к Docker, не открывает сокет, не переписывает идентичный файл и не работает одновременно с демоном. Перед сменой владельца сделайте резервную копию базы, итогового конфига и хранилища. Сопоставьте постоянные `[Peer]` с JSON-записями, включая AllowedIPs, endpoint и keepalive. Неизвестные дисковые пиры, PSK и неподдерживаемые поля нужно разобрать вручную: рендер откажется, а не отбросит их. При изменении `Address`/`MTU` после рендера нужен restart клиентского контейнера.

Демон запускается с теми же флагами без `-render-only`, с сокетом и группой из роли. Операции с пирами применяются через `awg-quick strip` и `awg syncconf` внутри контейнера, без его перезапуска. Клиенту API не нужен доступ к Docker. `/config/restore` в режиме AWG восстанавливает **пиров**, сохраняя нынешнюю базу Ansible; описания отсутствующих в текущем хранилище пиров в `.conf` не сохраняются. Импорт из runtime отключён: выученный endpoint мобильного клиента не является постоянной настройкой. Выдача клиентских приватных ключей и готовых профилей в API не входит.

## Возможности

- Управление peer-ами (добавление, удаление, обновление, ротация ключей, список)
- Гибридное выделение IP: автоматически из пула или вручную через `allowed_ips`
- Просмотр занятых адресов (сервер + peer-ы) через `GET /ip/allocated`
- Генерация конфигурации WireGuard из хранимых peer-ов
- Применение конфигурации через `wg syncconf` (wg-quick-ключи в base config фильтруются)
- Управление интерфейсами (reload, restart, up, down)
- Статус интерфейса и peer-ов (handshake, transfer, endpoint)
- Обнаружение drift между storage и WireGuard, импорт peer-ов из WG
- Reconcile при старте (`-reconcile-on-start`)
- Валидация входных данных (public_key, CIDR, endpoint)
- Автоматические backup-ы и откат при ошибках применения конфигурации
- Логирование всех операций

## Требования

- Go 1.21 или выше
- WireGuard установлен и настроен
- Доступ к командам `wg`, `wg-quick`, `systemctl`
- Права root для запуска сервиса

## Установка

### Сборка через Makefile

Запустите `make` из корня репозитория. Чтобы посмотреть список целей без сборки, выполните `make help`. Бинарники появятся в `dist/` и будут называться так же, как соответствующие индивидуальные цели. Локальная сборка и сборка для Linux не перезаписывают друг друга.

| Что собрать | Для текущей машины | Для Linux amd64 |
|---|---|---|
| `wg-admin` | `make wg-admin` | `make wg-admin-linux-amd64` |
| `wgctl` (CLI и TUI) | `make wgctl` | `make wgctl-linux-amd64` |
| Обе утилиты | `make` или `make all` | `make linux-amd64` |

### Сборка wg-admin

```bash
go build -o wg-admin
```

Кросс-компиляция для Linux:

```bash
GOOS=linux GOARCH=amd64 go build -o wg-admin
```

### Сборка wgctl

Выполняйте команды из корня репозитория `wg-admin` (рядом с `go.mod`), а не из `wg-install`. Для CLI и TUI нужен один бинарник. Для сборки достаточно Go 1.21 или новее; `qrencode` нужен только при выдаче QR-кодов на сервере.

**Для текущей машины** — собрать и проверить запуск без подключения к VPN-серверу:

```bash
mkdir -p dist
go build -o dist/wgctl ./cmd/wgctl
./dist/wgctl help
```

**Для деплоя на `gwru` с контроллера** (в том числе с macOS) выберите архитектуру **сервера**: если `uname -m` на `gwru` выводит `x86_64`, используйте `amd64`; если `aarch64` или `arm64` — `arm64`.

```bash
arch=amd64  # для ARM64 замените на arm64
mkdir -p dist
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -o "dist/wgctl-linux-$arch" ./cmd/wgctl
printf 'wgctl_binary_src: "%s/dist/wgctl-linux-%s"\n' "$(pwd -P)" "$arch"
```

Последняя команда выводит готовую строку для `inventory/group_vars/ru.yml` проекта `wg-install`. Это путь к файлу **на контроллере**. При `amneziawg_peer_owner: wg-admin` установщик скопирует его на `gwru` как `/usr/local/bin/wgctl`. После деплоя проверьте на сервере: `wgctl status` или `wgctl tui`.

### Установка systemd сервиса

1. Скопируйте бинарник:

```bash
sudo cp wg-admin /usr/local/bin/wg-admin
sudo chmod +x /usr/local/bin/wg-admin
```

2. Скопируйте systemd unit:

```bash
sudo cp wg-admin.service /etc/systemd/system/wg-admin.service
```

3. Создайте необходимые директории (опционально, создаются автоматически):

```bash
sudo mkdir -p /etc/wireguard/wg-admin/{peers,interfaces,backups}
sudo chmod 750 /etc/wireguard/wg-admin
```

4. Настройте права на сокет:

```bash
sudo groupadd wg-admin
sudo systemctl start wg-admin
```

Рекомендуется указать группу при запуске (`-socket-group wg-admin`) и использовать `RuntimeDirectory=wg-admin` в unit-файле — сокет будет в `/run/wg-admin/wg-admin.sock`.

5. Запустите сервис:

```bash
sudo systemctl daemon-reload
sudo systemctl enable wg-admin
sudo systemctl start wg-admin
```

## Использование

### Параметры запуска

```bash
wg-admin [flags]

Flags:
  -socket string
        Unix socket path (default "/var/run/wg-admin.sock")
  -socket-group string
        Group name for Unix socket access (optional)
  -config-dir string
        Configuration directory (default "/etc/wireguard/wg-admin")
  -system-config-dir string
        WireGuard system config directory (default "/etc/wireguard")
  -backup-retain int
        Maximum number of config backups to keep (default 20)
  -allowed-uids string
        Comma-separated UIDs allowed for mutating API calls (empty = no restriction)
  -interface string
        WireGuard interface name (default "wg0")
  -reconcile-on-start
        Reconcile drift on startup (default true)
  -reconcile-source string
        Drift reconciliation source: storage or wg (default "storage")
  -ip-pool string
        CIDR for automatic peer IP allocation (default: inferred from Address in base config)
  -ip-pool-v6 string
        Optional IPv6 network paired with the primary IPv4 pool
  -ip-exclude string
        Comma-separated host IPs excluded from automatic allocation
```

### API

Транспорт — HTTP поверх Unix socket (не TCP). Полная спецификация: [openapi.yaml](openapi.yaml).

```bash
# С RuntimeDirectory=wg-admin (рекомендуется)
SOCKET=/run/wg-admin/wg-admin.sock

# Или классический путь
SOCKET=/var/run/wg-admin.sock

curl --unix-socket "$SOCKET" http://localhost/peer/list
```

| Метод | Endpoint | Описание |
|-------|----------|----------|
| `POST` | `/peer/add` | Добавить peer |
| `POST` | `/peer/remove` | Удалить peer |
| `POST` | `/peer/update` | Обновить peer |
| `POST` | `/peer/rotate` | Ротация public key |
| `GET` | `/peer/list` | Список peer-ов (+ runtime-статистика) |
| `GET` | `/peer/drift` | Сравнение storage и WireGuard |
| `POST` | `/peer/import-from-wg` | Импорт peer-ов из WG в storage |
| `POST` | `/config/restore` | Восстановление из backup |
| `POST` | `/interface/reload` | Применить конфиг (`wg syncconf`) |
| `POST` | `/interface/restart` | Перезапуск интерфейса |
| `POST` | `/interface/up` | Поднять интерфейс |
| `POST` | `/interface/down` | Опустить интерфейс |
| `GET` | `/interface/status` | Статус интерфейса |
| `GET` | `/ip/allocated` | Занятые IP (пул, сервер, peer-ы) |

Mutating endpoints (`POST` с изменением состояния) могут дополнительно проверять UID клиента, если задан `-allowed-uids`.

### Выделение IP-адресов

Гибридный режим:

1. **Автоматически** — не передавайте `allowed_ips` в `POST /peer/add`, сервис выделит следующий свободный адрес из основного пула.
2. **Вручную** — передайте `allowed_ips` как раньше.

Пул определяется так:

- явно через `-ip-pool 10.245.80.0/24`, или
- автоматически из `Address` в `{interface}.base.conf` (например `Address = 10.245.80.1/24` → пул `10.245.80.0/24`).

Для dual-stack задайте `-ip-pool 10.245.80.0/24 -ip-pool-v6 fd66:66::/64`.
Один запрос создаёт peer с двумя независимо выбранными адресами (`/32` и `/128`).
Если один пул исчерпан, peer не создаётся. Явные `allowed_ips` и существующие peer-ы не меняются.
В ответе `GET /ip/allocated` дополнительный пул отображается в `data.pool_v6`.

Исключения из автовыделения: `-ip-exclude 10.245.80.5,10.245.80.6`.

**Добавить peer с автовыделением IP:**

```bash
curl --unix-socket "$SOCKET" -X POST http://localhost/peer/add \
  -H 'Content-Type: application/json' \
  -d '{"public_key": "BASE64_PUBLIC_KEY_44_CHARS"}'
```

**Добавить peer с явным IP:**

```bash
curl --unix-socket "$SOCKET" -X POST http://localhost/peer/add \
  -H 'Content-Type: application/json' \
  -d '{"public_key": "...", "allowed_ips": ["10.245.80.10/32"]}'
```

**Посмотреть занятые адреса:**

```bash
curl --unix-socket "$SOCKET" http://localhost/ip/allocated
```

Пример ответа:

```json
{
  "status": "ok",
  "data": {
    "pool": "10.245.80.0/24",
    "server": ["10.245.80.1/24"],
    "peers": [
      {
        "public_key": "...",
        "description": "laptop",
        "allowed_ips": ["10.245.80.10/32"]
      }
    ]
  }
}
```

При автовыделении проверяется, что адрес не пересекается с IP сервера, другими peer-ами и адресами из `-ip-exclude`.

**Подробная документация:**

- [openapi.yaml](openapi.yaml) — спецификация API (OpenAPI 3.1)
- [CONFIG.md](CONFIG.md) — конфигурация и структура файлов

## Структура проекта

```
wg-admin/
├── main.go                      # Точка входа
├── internal/
│   ├── api/                     # HTTP handlers
│   ├── config/                  # Управление конфигурациями
│   ├── fsutil/                  # Проверки прав на директории и сокет
│   ├── ippool/                  # Пул IP и автовыделение
│   ├── logger/                  # Логирование
│   ├── service/                 # Бизнес-логика (peer, drift, reconcile)
│   ├── storage/                 # Хранение peer-ов
│   ├── validation/              # Валидация входных данных
│   └── wg/                      # Взаимодействие с WireGuard
├── openapi.yaml                 # Спецификация API (OpenAPI 3.1)
├── CONFIG.md                    # Документация по конфигурации
└── wg-admin.service             # systemd unit
```

## Структура данных

Peer-ы хранятся в JSON файлах (имя файла — SHA256 от public key):

```
/etc/wireguard/wg-admin/peers/<sha256>.json
```

Base config интерфейса (без peer-секций):

```
/etc/wireguard/wg-admin/interfaces/{interface}.base.conf
```

Legacy-файлы `{public_key}.json` автоматически мигрируются при чтении.

Резервные копии конфигураций:

```
/etc/wireguard/wg-admin/backups/{interface}.conf-YYYYMMDD-HHMMSS.nnnnnnnnn
```

## Безопасность

- Сервис работает только через Unix socket (нет сетевого доступа)
- Доступ к сокету контролируется правами файловой системы (режим 0660, опционально `-socket-group`)
- Опционально `-allowed-uids` ограничивает mutating endpoints по UID клиента (Linux, SO_PEERCRED)
- Все входные данные валидируются
- При ошибках применения конфигурации выполняется откат
- Создаются резервные копии перед изменениями (ротация через `-backup-retain`)

## Логирование

Логи выводятся в stdout/stderr:

```bash
sudo journalctl -u wg-admin -f
```

## Разработка

### Запуск в режиме разработки

```bash
sudo go run main.go -socket /tmp/wg-admin.sock -config-dir /tmp/wg-admin
```

### Тестирование

```bash
go test ./...
go test ./... -cover
go test ./... -v
```

## Документация

- [README.md](README.md) — этот файл
- [openapi.yaml](openapi.yaml) — спецификация API (OpenAPI 3.1)
- [CONFIG.md](CONFIG.md) — конфигурация и файловая структура
- [specs.md](specs.md) — техническое задание

## Лицензия

MIT

### Адреса в профиле wgctl

`wgctl client add` принимает один адрес хоста или пару IPv4 /32 и IPv6 /128.
Оба адреса записываются в строку `Address`. Сетевые префиксы и два адреса
одного семейства при выдаче профиля отклоняются.
