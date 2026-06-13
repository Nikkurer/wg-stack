# wg-admin

Сервис управления WireGuard для локального сервера. Предоставляет HTTP API через Unix socket для управления peer-ами, конфигурациями и интерфейсами WireGuard.

## Возможности

- ✅ Управление peer-ами (добавление, удаление, обновление, список)
- ✅ Генерация конфигурации WireGuard из хранимых peer-ов
- ✅ Применение конфигурации через `wg syncconf`
- ✅ Управление интерфейсами (reload, restart, up, down)
- ✅ Получение статуса интерфейса и peer-ов
- ✅ Валидация входных данных (public_key, CIDR, endpoint)
- ✅ Автоматическое создание резервных копий
- ✅ Откат изменений при ошибках применения конфигурации
- ✅ Логирование всех операций

## Требования

- Go 1.21 или выше
- WireGuard установлен и настроен
- Доступ к командам `wg`, `wg-quick`, `systemctl`
- Права root для запуска сервиса

## Установка

### Сборка

```bash
go build -o wg-admin
```

### Установка systemd сервиса

1. Скопируйте бинарник:
```bash
sudo cp wg-admin /usr/local/bin/wg-admin
sudo chmod +x /usr/local/bin/wg-admin
```

2. Создайте systemd unit файл `/etc/systemd/system/wg-admin.service`:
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

3. Создайте необходимые директории:
```bash
sudo mkdir -p /etc/wireguard/wg-admin/{peers,interfaces,metadata,backups}
sudo chmod 755 /etc/wireguard/wg-admin
```

4. Настройте права на сокет (опционально, для доступа из Docker):
```bash
sudo groupadd wg-admin
sudo chown root:wg-admin /var/run/wg-admin.sock
sudo chmod 660 /var/run/wg-admin.sock
```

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
  -config-dir string
        Configuration directory (default "/etc/wireguard/wg-admin")
  -interface string
        WireGuard interface name (default "wg0")
```

### API Endpoints

Все запросы отправляются через Unix socket в формате HTTP/JSON.

#### POST /peer/add

Добавляет нового peer-а.

```json
{
  "public_key": "base64_encoded_public_key_44_chars",
  "allowed_ips": ["10.8.0.2/32"],
  "persistent_keepalive": 25,
  "description": "iPhone Alex",
  "endpoint": "1.2.3.4:51820"
}
```

Ответ:
```json
{
  "status": "ok"
}
```

#### POST /peer/remove

Удаляет peer-а.

```json
{
  "public_key": "base64_encoded_public_key_44_chars"
}
```

#### POST /peer/update

Обновляет параметры peer-а.

```json
{
  "public_key": "base64_encoded_public_key_44_chars",
  "allowed_ips": ["10.8.0.3/32"],
  "persistent_keepalive": 30
}
```

#### GET /peer/list

Возвращает список всех peer-ов с их статусом.

Ответ:
```json
{
  "status": "ok",
  "data": {
    "peers": [
      {
        "public_key": "...",
        "allowed_ips": ["10.8.0.2/32"],
        "latest_handshake": 1690000100,
        "transfer_rx": 123123,
        "transfer_tx": 22222,
        "endpoint": "1.2.3.4:32768",
        "persistent_keepalive": 25,
        "description": "iPhone Alex"
      }
    ]
  }
}
```

#### POST /interface/reload

Перезагружает интерфейс через `systemctl reload`.

#### POST /interface/restart

Перезапускает интерфейс через `systemctl restart`.

#### POST /interface/up

Поднимает интерфейс через `wg-quick up`.

#### POST /interface/down

Опускает интерфейс через `wg-quick down`.

#### GET /interface/status

Возвращает статус интерфейса.

Ответ:
```json
{
  "status": "ok",
  "data": {
    "name": "wg0",
    "public_key": "...",
    "state": "UP",
    "peers": [...]
  }
}
```

### Пример использования с curl

```bash
# Добавить peer
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/peer/add \
  -H "Content-Type: application/json" \
  -d '{
    "public_key": "base64_key_here",
    "allowed_ips": ["10.8.0.2/32"],
    "description": "My Device"
  }'

# Список peer-ов
curl --unix-socket /var/run/wg-admin.sock http://localhost/peer/list

# Статус интерфейса
curl --unix-socket /var/run/wg-admin.sock http://localhost/interface/status
```

## Структура проекта

```
wg-admin/
├── main.go                 # Точка входа
├── internal/
│   ├── api/               # HTTP handlers
│   ├── config/            # Управление конфигурациями
│   ├── logger/            # Логирование
│   ├── storage/           # Хранение peer-ов
│   ├── validation/        # Валидация входных данных
│   └── wg/                # Взаимодействие с WireGuard
├── go.mod
└── README.md
```

## Структура данных

Peer-ы хранятся в JSON файлах:
```
/etc/wireguard/wg-admin/peers/<public_key>.json
```

Резервные копии конфигураций:
```
/etc/wireguard/wg-admin/backups/wg0.conf-YYYYMMDD-HHMMSS
```

## Безопасность

- Сервис работает только через Unix socket (нет сетевого доступа)
- Доступ к сокету контролируется правами файловой системы
- Все входные данные валидируются
- При ошибках применения конфигурации выполняется откат
- Создаются резервные копии перед изменениями

## Логирование

Логи выводятся в stdout/stderr и могут быть просмотрены через:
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
```

## Лицензия

MIT

