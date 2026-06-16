# API Документация

Сервис `wg-admin` предоставляет HTTP API через Unix socket для управления WireGuard peer-ами и интерфейсами.

## Общая информация

- **Протокол:** HTTP over Unix socket
- **Content-Type:** `application/json`
- **Формат ответов:** JSON
- **Путь к сокету по умолчанию:** `/var/run/wg-admin.sock`
- **Авторизация:** доступ к сокету через права файловой системы; опционально флаг `-allowed-uids` ограничивает mutating endpoints по UID клиента (Linux, SO_PEERCRED)

## Формат ответов

Все ответы имеют следующую структуру:

### Успешный ответ

```json
{
  "status": "ok",
  "data": { ... }
}
```

### Ошибка

```json
{
  "status": "error",
  "message": "Описание ошибки"
}
```

## Endpoints

### Управление peer-ами

#### POST /peer/add

Добавляет нового peer-а в конфигурацию WireGuard.

**Запрос:**

```json
{
  "public_key": "base64_encoded_public_key_44_chars",
  "allowed_ips": ["10.8.0.2/32"],
  "persistent_keepalive": 25,
  "description": "iPhone Alex",
  "endpoint": "1.2.3.4:51820"
}
```

**Параметры:**

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| `public_key` | string | Да | Base64-encoded публичный ключ WireGuard (44 символа) |
| `allowed_ips` | array[string] | Да | Список CIDR адресов (IPv4/IPv6) |
| `persistent_keepalive` | integer | Нет | Интервал keepalive в секундах (0-65535) |
| `description` | string | Нет | Описание peer-а |
| `endpoint` | string | Нет | Endpoint в формате `host:port` |

**Ответ:**

```json
{
  "status": "ok"
}
```

**Ошибки:**

- `400 Bad Request` - Неверный формат данных или валидация не прошла
- `500 Internal Server Error` - Ошибка при добавлении peer-а или применении конфигурации

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/peer/add \
  -H "Content-Type: application/json" \
  -d '{
    "public_key": "base64_key_here",
    "allowed_ips": ["10.8.0.2/32"],
    "persistent_keepalive": 25,
    "description": "My Device",
    "endpoint": "1.2.3.4:51820"
  }'
```

---

#### POST /peer/remove

Удаляет peer-а из конфигурации WireGuard.

**Запрос:**

```json
{
  "public_key": "base64_encoded_public_key_44_chars"
}
```

**Параметры:**

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| `public_key` | string | Да | Base64-encoded публичный ключ peer-а |

**Ответ:**

```json
{
  "status": "ok"
}
```

**Ошибки:**

- `400 Bad Request` - Неверный формат public_key
- `404 Not Found` - Peer не найден
- `500 Internal Server Error` - Ошибка при удалении или применении конфигурации

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/peer/remove \
  -H "Content-Type: application/json" \
  -d '{
    "public_key": "base64_key_here"
  }'
```

---

#### POST /peer/update

Обновляет параметры существующего peer-а.

**Запрос:**

```json
{
  "public_key": "base64_encoded_public_key_44_chars",
  "allowed_ips": ["10.8.0.3/32"],
  "persistent_keepalive": 30,
  "description": "Updated description",
  "endpoint": "5.6.7.8:51820"
}
```

**Параметры:**

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| `public_key` | string | Да | Base64-encoded публичный ключ peer-а |
| `allowed_ips` | array[string] | Нет | Новый список CIDR адресов |
| `persistent_keepalive` | integer | Нет | Новый интервал keepalive |
| `description` | string | Нет | Новое описание |
| `endpoint` | string | Нет | Новый endpoint |

**Примечание:** Обновляются только переданные параметры. Остальные остаются без изменений. Чтобы **очистить** `description` или `endpoint`, передайте пустую строку `""` — поле будет удалено из хранимого peer-а.

**Ответ:**

```json
{
  "status": "ok"
}
```

**Ошибки:**

- `400 Bad Request` - Неверный формат данных или валидация не прошла
- `404 Not Found` - Peer не найден
- `500 Internal Server Error` - Ошибка при обновлении или применении конфигурации

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/peer/update \
  -H "Content-Type: application/json" \
  -d '{
    "public_key": "base64_key_here",
    "allowed_ips": ["10.8.0.3/32"],
    "persistent_keepalive": 30
  }'
```

---

#### POST /peer/rotate

Атомарно заменяет public key peer-а, сохраняя все остальные параметры (allowed_ips, description, endpoint, persistent_keepalive). После ротации конфигурация применяется через `wg syncconf`. Активные сессии со старым ключом будут разорваны — клиенту нужен новый конфиг.

**Запрос:**

```json
{
  "old_public_key": "base64_encoded_old_public_key",
  "new_public_key": "base64_encoded_new_public_key"
}
```

**Параметры:**

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| `old_public_key` | string | Да | Текущий public key peer-а |
| `new_public_key` | string | Да | Новый public key (должен отличаться от старого) |

**Ответ:**

```json
{
  "status": "ok"
}
```

**Ошибки:**

- `400 Bad Request` — невалидный ключ, ключи совпадают, или `new_public_key` уже занят
- `403 Forbidden` — UID клиента не в списке `-allowed-uids` (если флаг задан)
- `404 Not Found` — peer со `old_public_key` не найден
- `500 Internal Server Error` — ошибка применения конфигурации (storage откатывается)

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/peer/rotate \
  -H "Content-Type: application/json" \
  -d '{
    "old_public_key": "old_base64_key_here",
    "new_public_key": "new_base64_key_here"
  }'
```

---

### Управление конфигурацией

#### POST /config/restore

Восстанавливает system config (`{system-config-dir}/{interface}.conf`) из backup и применяет его через `wg syncconf`. JSON-файлы peer-ов в storage **не изменяются** — после restore возможен drift между storage и runtime (см. `GET /peer/drift`).

Перед restore создаётся backup текущего system config.

**Запрос:**

```json
{
  "backup": "wg0.conf-20250613-143022"
}
```

| Параметр | Тип | Обязательный | Описание |
|----------|-----|--------------|----------|
| `backup` | string | Нет | Имя файла backup. Если не указан — восстанавливается последний backup |

**Ответ:**

```json
{
  "status": "ok",
  "data": {
    "restored_from": "wg0.conf-20250613-143022"
  }
}
```

**Ошибки:**

- `400 Bad Request` — невалидное имя backup (path traversal, неверный формат)
- `403 Forbidden` — UID клиента не в списке `-allowed-uids` (если флаг задан)
- `404 Not Found` — backup не найден
- `500 Internal Server Error` — ошибка применения конфигурации

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/config/restore \
  -H "Content-Type: application/json" \
  -d '{"backup":"wg0.conf-20250613-143022"}'
```

Восстановить последний backup:

```bash
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/config/restore \
  -H "Content-Type: application/json" \
  -d '{}'
```

---

#### GET /peer/list

Возвращает список всех peer-ов с их текущим статусом.

**Запрос:**

Нет параметров.

**Ответ:**

```json
{
  "status": "ok",
  "data": {
    "peers": [
      {
        "public_key": "base64_encoded_public_key",
        "allowed_ips": ["10.8.0.2/32"],
        "latest_handshake": 1690000100,
        "transfer_rx": 123123,
        "transfer_tx": 22222,
        "endpoint": "1.2.3.4:32768",
        "persistent_keepalive": 25,
        "description": "iPhone Alex"
      },
      {
        "public_key": "another_base64_key",
        "allowed_ips": ["10.8.0.3/32"],
        "latest_handshake": null,
        "transfer_rx": 0,
        "transfer_tx": 0,
        "endpoint": "",
        "persistent_keepalive": null,
        "description": "Laptop"
      }
    ]
  }
}
```

**Поля ответа:**

| Поле | Тип | Описание |
|------|-----|----------|
| `public_key` | string | Публичный ключ peer-а |
| `allowed_ips` | array[string] | Список разрешенных IP адресов |
| `latest_handshake` | integer\|null | Unix timestamp последнего handshake (null если не было) |
| `transfer_rx` | integer | Получено байт |
| `transfer_tx` | integer | Отправлено байт |
| `endpoint` | string | Текущий endpoint peer-а |
| `persistent_keepalive` | integer\|null | Интервал keepalive |
| `description` | string | Описание peer-а |

**Ошибки:**

- `500 Internal Server Error` - Ошибка при получении списка peer-ов

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock http://localhost/peer/list
```

---

#### GET /peer/drift

Сравнивает peer-ы в storage (JSON-файлы) с runtime-состоянием WireGuard (`wg show dump`). Полезно после `POST /config/restore` или ручных изменений конфигурации.

**Запрос:**

Нет параметров.

**Ответ:**

```json
{
  "status": "ok",
  "data": {
    "in_sync": false,
    "only_in_storage": [
      {
        "public_key": "base64_key",
        "allowed_ips": ["10.8.0.5/32"]
      }
    ],
    "only_in_wireguard": [
      {
        "public_key": "base64_key",
        "allowed_ips": ["10.8.0.6/32"]
      }
    ],
    "mismatch": [
      {
        "public_key": "base64_key",
        "storage": {
          "public_key": "base64_key",
          "allowed_ips": ["10.8.0.2/32"]
        },
        "wireguard": {
          "public_key": "base64_key",
          "allowed_ips": ["10.8.0.3/32"]
        }
      }
    ]
  }
}
```

| Поле | Описание |
|------|----------|
| `in_sync` | `true`, если расхождений нет |
| `only_in_storage` | Peer есть в JSON, но отсутствует в WG |
| `only_in_wireguard` | Peer есть в WG, но отсутствует в JSON |
| `mismatch` | Peer есть в обоих источниках, но `allowed_ips` различаются |

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock http://localhost/peer/drift
```

---

#### POST /peer/import-from-wg

Импортирует peer-ы из runtime WireGuard (`wg show`) в storage (JSON-файлы). Конфигурация WireGuard **не изменяется**. Полезно для миграции с ручной настройки WG.

**Запрос:**

Нет параметров.

**Поведение:**

- Peer только в WireGuard → создаётся JSON в storage
- Peer в обоих источниках, но `allowed_ips` различаются → storage обновляется из WireGuard
- Peer только в storage → не удаляется
- Интерфейс DOWN → `400 Bad Request`

**Ответ:**

```json
{
  "status": "ok",
  "data": {
    "imported": ["base64_key_new"],
    "updated": ["base64_key_existing"]
  }
}
```

**Ошибки:**

- `400 Bad Request` — интерфейс DOWN
- `403 Forbidden` — UID клиента не в списке `-allowed-uids` (если флаг задан)
- `500 Internal Server Error` — ошибка импорта

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/peer/import-from-wg
```

Для полной синхронизации storage → WireGuard после импорта вызовите `POST /interface/reload`.

---

### Управление интерфейсами

#### POST /interface/reload

Применяет текущую сгенерированную конфигурацию к интерфейсу через `wg syncconf <interface> <config>`. Эквивалентно регенерации конфига из хранимых peer-ов и hot-reload без полного перезапуска `wg-quick`.

**Запрос:**

Нет параметров.

**Ответ:**

```json
{
  "status": "ok"
}
```

**Ошибки:**

- `403 Forbidden` — UID клиента не в списке `-allowed-uids` (если флаг задан)
- `500 Internal Server Error` - Ошибка при применении конфигурации

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/interface/reload
```

---

#### POST /interface/restart

Перезапускает интерфейс WireGuard через `systemctl restart wg-quick@<interface>`.

**Запрос:**

Нет параметров.

**Ответ:**

```json
{
  "status": "ok"
}
```

**Ошибки:**

- `500 Internal Server Error` - Ошибка при перезапуске интерфейса

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/interface/restart
```

---

#### POST /interface/up

Поднимает интерфейс WireGuard через `wg-quick up <interface>`.

**Запрос:**

Нет параметров.

**Ответ:**

```json
{
  "status": "ok"
}
```

**Ошибки:**

- `500 Internal Server Error` - Ошибка при поднятии интерфейса

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/interface/up
```

---

#### POST /interface/down

Опускает интерфейс WireGuard через `wg-quick down <interface>`.

**Запрос:**

Нет параметров.

**Ответ:**

```json
{
  "status": "ok"
}
```

**Ошибки:**

- `500 Internal Server Error` - Ошибка при опускании интерфейса

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock -X POST http://localhost/interface/down
```

---

#### GET /interface/status

Возвращает текущий статус интерфейса WireGuard.

**Запрос:**

Нет параметров.

**Ответ:**

```json
{
  "status": "ok",
  "data": {
    "name": "wg0",
    "public_key": "interface_public_key",
    "state": "UP",
    "peers": [
      {
        "public_key": "peer_public_key",
        "allowed_ips": ["10.8.0.2/32"],
        "latest_handshake": 1690000100,
        "transfer_rx": 123456,
        "transfer_tx": 789012,
        "endpoint": "1.2.3.4:32768",
        "persistent_keepalive": 25
      }
    ]
  }
}
```

**Поля ответа:**

| Поле | Тип | Описание |
|------|-----|----------|
| `name` | string | Имя интерфейса |
| `public_key` | string | Публичный ключ интерфейса |
| `state` | string | Состояние интерфейса: `"UP"` или `"DOWN"` |
| `peers` | array[PeerStatus] | Список peer-ов с их статусом (см. GET /peer/list) |

**Ошибки:**

- `500 Internal Server Error` - Ошибка при получении статуса

**Пример с curl:**

```bash
curl --unix-socket /var/run/wg-admin.sock http://localhost/interface/status
```

---

## Валидация данных

### Public Key

- Должен быть валидным Base64
- Должен быть ровно 44 символа
- После декодирования должен быть 32 байта

### Allowed IPs

- Каждый IP должен быть в формате CIDR (например, `10.8.0.2/32`)
- Поддерживаются IPv4 и IPv6
- Список не может быть пустым

### Endpoint

- Формат: `host:port`
- Host может быть IP адресом или hostname
- Port обязателен

### Persistent Keepalive

- Должен быть в диапазоне 0-65535
- Опциональный параметр

## Коды ошибок HTTP

| Код | Описание |
|-----|----------|
| `200 OK` | Успешный запрос |
| `400 Bad Request` | Неверный формат запроса или ошибка валидации |
| `404 Not Found` | Ресурс не найден (peer) |
| `405 Method Not Allowed` | Неверный HTTP метод |
| `500 Internal Server Error` | Внутренняя ошибка сервера |

## Примеры использования

### Python

```python
import requests_unixsocket

session = requests_unixsocket.Session()
url = 'http+unix://%2Fvar%2Frun%2Fwg-admin.sock/peer/add'

response = session.post(url, json={
    'public_key': 'base64_key_here',
    'allowed_ips': ['10.8.0.2/32'],
    'description': 'My Device'
})

print(response.json())
```

### Go

```go
package main

import (
    "bytes"
    "net/http"
    "net/http/httptest"
)

func main() {
    client := &http.Client{
        Transport: &http.Transport{
            Dial: func(network, addr string) (net.Conn, error) {
                return net.Dial("unix", "/var/run/wg-admin.sock")
            },
        },
    }

    reqBody := []byte(`{
        "public_key": "base64_key_here",
        "allowed_ips": ["10.8.0.2/32"]
    }`)

    req, _ := http.NewRequest("POST", "http://localhost/peer/add", bytes.NewBuffer(reqBody))
    req.Header.Set("Content-Type", "application/json")

    resp, _ := client.Do(req)
    // обработка ответа
}
```

### JavaScript/Node.js

```javascript
const http = require('http');
const fs = require('fs');

const socketPath = '/var/run/wg-admin.sock';

const options = {
  socketPath: socketPath,
  path: '/peer/list',
  method: 'GET'
};

const req = http.request(options, (res) => {
  let data = '';
  res.on('data', (chunk) => { data += chunk; });
  res.on('end', () => {
    console.log(JSON.parse(data));
  });
});

req.end();
```

## Примечания

- Все операции с peer-ами автоматически применяют изменения к конфигурации WireGuard
- Перед применением создается резервная копия конфигурации
- При ошибке применения конфигурации выполняется автоматический откат изменений
- Все операции логируются

