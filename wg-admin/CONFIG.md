# Конфигурация wg-admin

Сервис `wg-admin` конфигурируется через параметры командной строки и структуру директорий.

## Способы конфигурации

### 1. Параметры командной строки

Сервис поддерживает параметры:

```bash
wg-admin [flags]

Flags:
  -socket string
        Unix socket path (default "/var/run/wg-admin.sock")
  -socket-group string
        Group name for Unix socket access (optional; sets socket mode 0660 and chown root:group)
  -config-dir string
        Configuration directory (default "/etc/wireguard/wg-admin")
  -system-config-dir string
        WireGuard system config directory (default "/etc/wireguard")
  -backup-retain int
        Maximum number of config backups to keep (default 20)
  -allowed-uids string
        Comma-separated list of UIDs allowed to call mutating API endpoints (empty = no restriction)
  -interface string
        WireGuard interface name (default "wg0")
```

#### Примеры использования:

```bash
# Запуск с параметрами по умолчанию
wg-admin

# Использование другого интерфейса
wg-admin -interface wg1

# Использование другого пути к сокету
wg-admin -socket /tmp/wg-admin.sock

# Использование другой директории конфигурации
wg-admin -config-dir /opt/wg-admin

# Комбинация параметров
wg-admin -socket /var/run/wg1-admin.sock -config-dir /etc/wireguard/wg1-admin -interface wg1
```

### 2. Конфигурация через systemd

#### Базовый unit файл

Создайте файл `/etc/systemd/system/wg-admin.service`:

```ini
[Unit]
Description=WireGuard admin API
After=network.target

[Service]
ExecStart=/usr/local/bin/wg-admin
User=root
Group=root
RuntimeDirectory=wg-admin

[Install]
WantedBy=multi-user.target
```

#### С кастомными параметрами

```ini
[Unit]
Description=WireGuard admin API
After=network.target

[Service]
# Пример: использование другого интерфейса
ExecStart=/usr/local/bin/wg-admin -interface wg1

# Или другой сокет и директория
# ExecStart=/usr/local/bin/wg-admin -socket /var/run/wg1-admin.sock -config-dir /etc/wireguard/wg1-admin -interface wg1

User=root
Group=root
RuntimeDirectory=wg-admin

[Install]
WantedBy=multi-user.target
```

После изменения unit файла:

```bash
sudo systemctl daemon-reload
sudo systemctl restart wg-admin
```

### 3. Структура директорий

Сервис автоматически создает следующую структуру директорий:

```
/etc/wireguard/wg-admin/
├── peers/          # JSON файлы с конфигурацией peer-ов
│   └── <public_key>.json
├── interfaces/     # Базовые конфигурации интерфейсов
│   └── wg0.base.conf
├── metadata/       # Метаданные (зарезервировано)
└── backups/        # Резервные копии конфигураций
    └── wg0.conf-YYYYMMDD-HHMMSS.nnnnnnnnn
```

Директории создаются автоматически при первом запуске с правами `755`.

### 4. Конфигурация peer-ов

Peer-ы хранятся в JSON файлах:

```json
{
  "public_key": "base64_encoded_public_key_44_chars",
  "allowed_ips": ["10.8.0.2/32"],
  "persistent_keepalive": 25,
  "description": "iPhone Alex",
  "endpoint": "1.2.3.4:51820"
}
```

Файлы создаются автоматически через API, но можно создать вручную.

### 5. Базовая конфигурация интерфейса

Сервис ищет базовую конфигурацию интерфейса в следующем порядке:

1. `/etc/wireguard/wg-admin/interfaces/wg0.base.conf`
2. `/etc/wireguard/wg0.conf` (системный конфиг)

Если ни один не найден, создается минимальная конфигурация с секцией `[Interface]`.

#### Пример базовой конфигурации:

Создайте файл `/etc/wireguard/wg-admin/interfaces/wg0.base.conf`:

```ini
[Interface]
PrivateKey = <your_private_key>
Address = 10.8.0.1/24
ListenPort = 51820

# Дополнительные параметры интерфейса
# PostUp = iptables -A FORWARD -i wg0 -j ACCEPT
# PostDown = iptables -D FORWARD -i wg0 -j ACCEPT
```

**Важно:** Peer-ы добавляются автоматически через API, не нужно редактировать этот файл вручную.

### 6. Права доступа к сокету

По умолчанию сокет создается с правами `660` (rw-rw----).

Для доступа из Docker или других приложений:

```bash
# Создать группу
sudo groupadd wg-admin

# Установить права на сокет (после запуска сервиса)
sudo chown root:wg-admin /var/run/wg-admin.sock
sudo chmod 660 /var/run/wg-admin.sock

# Добавить пользователя в группу
sudo usermod -aG wg-admin $USER

# Для Docker контейнера
# Запустите контейнер с группой: --group-add $(getent group wg-admin | cut -d: -f3)
```

### 7. Примеры конфигурации для разных сценариев

#### Множественные интерфейсы WireGuard

Для управления несколькими интерфейсами создайте отдельные unit файлы:

**`/etc/systemd/system/wg-admin-wg0.service`:**
```ini
[Unit]
Description=WireGuard admin API for wg0
After=network.target

[Service]
ExecStart=/usr/local/bin/wg-admin -socket /var/run/wg0-admin.sock -config-dir /etc/wireguard/wg0-admin -interface wg0
User=root
Group=root

[Install]
WantedBy=multi-user.target
```

**`/etc/systemd/system/wg-admin-wg1.service`:**
```ini
[Unit]
Description=WireGuard admin API for wg1
After=network.target

[Service]
ExecStart=/usr/local/bin/wg-admin -socket /var/run/wg1-admin.sock -config-dir /etc/wireguard/wg1-admin -interface wg1
User=root
Group=root

[Install]
WantedBy=multi-user.target
```

#### Тестирование/разработка

Для локального тестирования:

```bash
# Запуск с тестовыми путями
wg-admin -socket /tmp/wg-admin-test.sock -config-dir /tmp/wg-admin-test -interface wg0
```

### 8. Проверка конфигурации

После настройки проверьте:

```bash
# Статус сервиса
sudo systemctl status wg-admin

# Логи
sudo journalctl -u wg-admin -f

# Проверка сокета
ls -l /var/run/wg-admin.sock

# Проверка структуры директорий
ls -la /etc/wireguard/wg-admin/
```

### 9. Переменные окружения

**Примечание:** В текущей версии переменные окружения не поддерживаются напрямую. Используйте параметры командной строки или systemd unit файл.

Для использования переменных окружения можно создать wrapper скрипт:

```bash
#!/bin/bash
# /usr/local/bin/wg-admin-wrapper.sh

SOCKET=${WG_ADMIN_SOCKET:-/var/run/wg-admin.sock}
CONFIG_DIR=${WG_ADMIN_CONFIG_DIR:-/etc/wireguard/wg-admin}
INTERFACE=${WG_ADMIN_INTERFACE:-wg0}

exec /usr/local/bin/wg-admin -socket "$SOCKET" -config-dir "$CONFIG_DIR" -interface "$INTERFACE"
```

И использовать в systemd:

```ini
[Service]
ExecStart=/usr/local/bin/wg-admin-wrapper.sh
Environment="WG_ADMIN_SOCKET=/var/run/wg-admin.sock"
Environment="WG_ADMIN_CONFIG_DIR=/etc/wireguard/wg-admin"
Environment="WG_ADMIN_INTERFACE=wg0"
```

## Резюме

- **Параметры командной строки** — основной способ конфигурации
- **Systemd unit файл** — для постоянной конфигурации
- **Структура директорий** — создается автоматически
- **Права доступа** — настраиваются вручную для безопасности
- **Множественные интерфейсы** — через отдельные unit файлы

