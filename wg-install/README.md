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

```bash
cp inventory/hosts.yml.example inventory/hosts.yml
cp inventory/group_vars/all/vars.yml.example inventory/group_vars/all/vars.yml
cp inventory/group_vars/eu.yml.example inventory/group_vars/eu.yml
cp inventory/group_vars/ru.yml.example inventory/group_vars/ru.yml
cp inventory/group_vars/tg_proxy.yml.example inventory/group_vars/tg_proxy.yml
```

Заполните `ansible_domain` и реальные IP, интерфейсы, BGP-параметры и пути к SSH-ключу в `inventory/group_vars/all/vars.yml`. SSH-подключение идёт на `<имя_хоста>.<ansible_domain>` (например `wgrutest.example.com`).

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

## Client peers (wg-admin)

Плейбук деплоит на RU только секцию `[Interface]` в `wg-ru-clients.conf`. **Peer'ы управляются через [wg-admin](https://github.com/Nikkurer/wg-admin)** — роль `wg_admin` ставит бинарник, systemd unit и storage в `/etc/wireguard/wg-admin/`.

Включение в `inventory/group_vars/ru.yml`:

```yaml
wg_admin_enabled: true
wg_admin_group_members:
  - deploy
```

Полный пример переменных: [`docs/examples/wg-admin.yml.example`](docs/examples/wg-admin.yml.example)

### Добавить клиента

На RU-сервере (пользователь из `wg_admin_group_members`):

```bash
# сгенерировать ключи на клиенте
wg genkey | tee privatekey | wg pubkey > publickey

# добавить peer (выделит IP из пула)
docs/examples/wg-admin-peer-add.sh "$(cat publickey)" alice

# или вручную через curl
curl --unix-socket /run/wg-admin/wg-admin.sock \
  -X POST http://localhost/peer/add \
  -H 'Content-Type: application/json' \
  -d '{"public_key":"<CLIENT_PUBKEY>","description":"alice"}'
```

Клиентский конфиг собирается вручную: `[Interface]` с приватным ключом клиента, `[Peer]` с публичным ключом RU, `Endpoint = <RU_IP>:443`, `AllowedIPs = 0.0.0.0/0, ::/0`, `DNS = 10.245.80.1`.

**Обычный деплoy** сохраняет peer'ы в wg-admin storage; при старте wg-admin делает reconcile в live WireGuard.

Чтобы **сбросить всех клиентов** (очистить storage и peer'ы):

```bash
ansible-playbook playbooks/site.yml --limit ru --tags wireguard_reset_clients
```

## Доменная маршрутизация (RU)

Для доменов `*.ru`, `*.su`, `*.рф` с зарубежным IP трафик идёт через RU-exit (дополняет `ru.zone` и antifilter).

**Приоритет:** antifilter → domain TLD override → ru.zone → default → EU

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

## Теги Ansible

```bash
ansible-playbook playbooks/site.yml --tags wireguard   # только WireGuard
ansible-playbook playbooks/site.yml --tags nftables    # только firewall
ansible-playbook playbooks/site.yml --tags bird        # только BIRD (RU)
ansible-playbook playbooks/site.yml --tags domain_ru   # DNS + domain routing (RU)
ansible-playbook playbooks/site.yml --tags wg_admin       # только wg-admin
ansible-playbook playbooks/site.yml --tags telego        # только telego MTProxy
ansible-playbook playbooks/site.yml --tags wireguard_client  # WG-клиент на Linux-хосте
ansible-playbook playbooks/site.yml --limit ru --tags wireguard_reset_clients  # сброс client peer'ов (RU)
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
| `make ping` | SSH ping EU и RU |
| `make deploy` | Полный деплой |
| `make deploy-eu` | Только EU |
| `make deploy-ru` | Только RU |
| `make verify` | Проверки на живых серверах |

## AmneziaWG deployment

Основной playbook разворачивает AmneziaWG 3.1 в трёх отдельных Docker-контейнерах: `wg-ru-clients`, `wg-ru-eu` и `wg-eu-ru`. Используется `network_mode: host`; встроенный DNS образа отключён (`USE_DNS=false`), поэтому доменная маршрутизация остаётся в host-level `dns_domain_ru`.

Образ по умолчанию: `ghcr.io/ayastrebov/docker-amneziawg:3.1.20260812`. Тег `3.1.20261116` у этого репозитория в GHCR отсутствует; перед production нужно подтвердить выбранный доступный тег и при необходимости заменить его в `inventory/group_vars/all/vars.yml`.

Секреты создаются вспомогательным скриптом и затем шифруются: `scripts/generate-amneziawg-vault-keys.sh`, `ansible-vault encrypt inventory/group_vars/all/vault.yml`. Клиентские записи пока задаются через `amneziawg_clients` и `vault_amneziawg_clients`; peer-конфиги генерируются Ansible.

Проверки: `make syntax-check`, затем `make deploy-eu`, `make deploy-ru` и `make verify`.
