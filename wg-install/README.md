# wg-install

Ansible-плейбук для установки каскадного WireGuard VPN на двух серверах:

- **RU** — entry-нода, split-маршрутизация (BIRD 2 + antifilter BGP)
- **EU** — exit-нода, NAT в интернет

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
```

Заполните реальные IP, интерфейсы, BGP-параметры и пути к SSH-ключу.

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

## Client peers

Плейбук **не создаёт** клиентские peer'ы. Используйте `scripts/wg-client.sh` на сервере:

```bash
sudo cp scripts/wg-client.sh /usr/local/bin/wg-client
sudo cp docs/examples/client-manager.conf.example /etc/wg/client-manager.conf
# отредактируйте WG_ENDPOINT в /etc/wg/client-manager.conf

sudo wg-client add alice              # создать клиента, вывести конфиг
sudo wg-client config alice > alice.conf
sudo wg-client list
sudo wg-client remove alice
```

Конфиг импортируйте в WireGuard app (Mac/iOS/Android). Публичный ключ сервера подставляется автоматически.

Ручной пример peer-секции: [`docs/examples/client-peer-ru.conf.example`](docs/examples/client-peer-ru.conf.example)

## Теги Ansible

```bash
ansible-playbook playbooks/site.yml --tags wireguard   # только WireGuard
ansible-playbook playbooks/site.yml --tags nftables    # только firewall
ansible-playbook playbooks/site.yml --tags bird        # только BIRD (RU)
ansible-playbook playbooks/site.yml --limit eu         # только EU
ansible-playbook playbooks/site.yml --limit ru         # только RU
```

## Чеклист приёмки (ТЗ §11)

| # | Проверка | Как |
|---|----------|-----|
| 1 | WG интерфейсы up, туннель RU↔EU | `make verify`, `wg show` |
| 2 | BGP Established | `birdc show protocols all antifilter` |
| 3 | RU-клиент → RU IP (не antifilter) | exit IP RU (`curl -4 ifconfig.me`) |
| 4 | RU-клиент → зарубежный IP | exit IP EU |
| 5 | RU-клиент → antifilter IP | exit IP EU |
| 6 | EU-клиент → интернет | exit IP EU |
| 7 | EU-клиент IPv6 | GUA из `/64` EU |
| 8 | RU-клиент IPv6 | через EU |
| 9 | BGP down → fallback lst | `birdc disable antifilter`, проверить маршруты |
| 10 | Повторный прогон без даунтайма | второй `make deploy`, `changed=0` |
| 11 | Смена `antifilter_communities` | изменить inventory + `make deploy-ru` |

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
│   └── bird_antifilter/
├── inventory/         # example-файлы; live inventory в .gitignore
├── scripts/
│   └── generate-vault-keys.sh
└── docs/
    ├── TZ.md
    └── examples/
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
