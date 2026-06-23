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

2. Скопируйте systemd unit из примера:
```bash
sudo cp wg-admin.service.example /etc/systemd/system/wg-admin.service
```

3. Создайте необходимые директории (опционально, создаются автоматически):
```bash
sudo mkdir -p /etc/wireguard/wg-admin/{peers,interfaces,backups}
sudo chmod 750 /etc/wireguard/wg-admin
```

**Примечание:** Директории создаются автоматически при первом запуске сервиса.

4. Настройте права на сокет (рекомендуется для доступа из Docker):
```bash
sudo groupadd wg-admin
sudo systemctl start wg-admin   # сокет создаётся с правами 0660
sudo chown root:wg-admin /var/run/wg-admin.sock   # если не используется -socket-group
```

Или укажите группу при запуске:
```bash
wg-admin -socket-group wg-admin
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
```

**Подробная документация:**
- [CONFIG.md](CONFIG.md) - Детальная документация по конфигурации
- [openapi.yaml](openapi.yaml) - Спецификация API (OpenAPI 3.1)

## Структура проекта

```
wg-admin/
├── main.go                 # Точка входа
├── internal/
│   ├── api/               # HTTP handlers
│   ├── config/            # Управление конфигурациями
│   ├── logger/            # Логирование
│   ├── service/           # Бизнес-логика peer/interface
│   ├── storage/           # Хранение peer-ов
│   ├── validation/        # Валидация входных данных
│   └── wg/                # Взаимодействие с WireGuard
├── go.mod
├── README.md              # Основная документация
├── openapi.yaml           # Спецификация API (OpenAPI 3.1)
├── CONFIG.md              # Детальная документация по конфигурации
├── wg-admin.service.example  # Пример systemd unit файла
└── specs.md               # Техническое задание
```

## Структура данных

Peer-ы хранятся в JSON файлах (имя файла — SHA256 от public key):
```
/etc/wireguard/wg-admin/peers/<sha256>.json
```

Legacy-файлы `{public_key}.json` автоматически мигрируются при чтении.

Резервные копии конфигураций:
```
/etc/wireguard/wg-admin/backups/wg0.conf-YYYYMMDD-HHMMSS
```

## Безопасность

- Сервис работает только через Unix socket (нет сетевого доступа)
- Доступ к сокету контролируется правами файловой системы (режим 0660, опционально `-socket-group`)
- Опционально `-allowed-uids` ограничивает mutating endpoints по UID клиента (Linux)
- Все входные данные валидируются
- При ошибках применения конфигурации выполняется откат
- Создаются резервные копии перед изменениями (ротация через `-backup-retain`)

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
# Запуск всех тестов
go test ./...

# С покрытием кода
go test ./... -cover

# Подробный вывод
go test ./... -v
```

**Покрытие тестами:**
- validation: 92.0%
- storage: 79.7%
- api: 83.3%
- config: 75.1%
- wg: 41.7%

## Документация

- [README.md](README.md) - Основная документация (этот файл)
- [openapi.yaml](openapi.yaml) - Спецификация API (OpenAPI 3.1)
- [CONFIG.md](CONFIG.md) - Подробная документация по конфигурации
- [specs.md](specs.md) - Техническое задание

## Лицензия

MIT

