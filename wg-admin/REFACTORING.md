# План рефакторинга wg-mgt

Документ основан на повторном аудите кодовой базы (архитектура, производительность, безопасность, переусложнение). Цель — довести сервис от «рабочего прототипа» до production-ready без big-bang переписывания.

**Принципы:**
- Малые инкрементальные PR, каждый с тестами
- Обратная совместимость API (JSON-контракты из `openapi.yaml`) — unless explicitly noted
- Сначала security hotfixes, затем корректность, затем архитектура
- Не добавлять зависимости без необходимости (stdlib-first)

---

## Фаза 0 — Подготовка (1–2 дня)

**Цель:** зафиксировать текущее поведение и baseline для регрессий.

| # | Задача | Файлы | Критерий готовности |
|---|--------|-------|---------------------|
| 0.1 | Поднять покрытие `internal/wg` с 35% до ≥60% | `internal/wg/manager_test.go` | Тесты парсинга `parsePeerLine`, mock exec |
| 0.2 | Integration-тесты config apply (mock wg) | `internal/config/` | Rollback-сценарии покрыты end-to-end через handler |
| 0.3 | Зафиксировать «контрактные» тесты API | `internal/api/handler_test.go` | Snapshot текущих JSON-ответов для list/status |
| 0.4 | Добавить `-system-config-dir` в backlog (не реализовывать) | `REFACTORING.md` | Решение: отдельный флаг vs derive from `-config-dir` |

**Не делать:** рефакторинг структуры пакетов до завершения фазы 1.

---

## Фаза 1 — Security hotfixes (2–3 дня)

**Цель:** закрыть критические уязвимости без изменения API.

### 1.1 Socket permissions

**Проблема:** `Chmod(0660)` в `defer` при shutdown, не после `Listen`.

```
main.go:97-102  →  Chmod + Chown сразу после net.Listen
```

| Действие | Детали |
|----------|--------|
| `Chmod(*socketPath, 0660)` | Сразу после успешного `Listen` |
| `Chown` (optional) | Если добавлен флаг `-socket-group`, иначе документировать ручной `chown root:wg-admin` |
| Удалить `defer Chmod` | Или оставить как no-op safety net |
| Обновить `wg-admin.service` | `SupplementaryGroups=`, `RuntimeDirectoryMode=0750` |
| Обновить README, CONFIG.md | Согласовать с реальным поведением |

### 1.2 Hardening validation

**Файл:** `internal/validation/validator.go`

| Функция | Изменение |
|---------|-----------|
| `ValidateEndpoint` | Reject `\n`, `\r`, `\t`, control chars; `strconv.Atoi` port 1–65535; allowlist regex `^[a-zA-Z0-9._-]+(:[0-9]+)?$` или split с поддержкой `[ipv6]:port` |
| `ValidatePublicKey` | Reject `/` в key (filename safety) |
| `ValidateAllowedIPs` | Optional: block `0.0.0.0/0`, `::/0` через флаг `-allow-default-route` |
| Новый `SanitizeConfigValue(s string)` | Общая проверка для полей, попадающих в `.conf` |

**Тесты:** расширить `validator_test.go` — injection payloads, IPv6 endpoint.

### 1.3 File permissions

| Файл | Было | Станет |
|------|------|--------|
| `storage/peer.go` Save | `0644` | `0600` |
| `config/manager.go` WriteFile | `0644` | `0600` |
| `wg/manager.go` CreateBackup | `0644` | `0600` |
| `main.go` MkdirAll | `0755` | `0750` для peers/backups |

### 1.4 Error sanitization

**Файл:** `internal/api/handler.go`

- Клиенту: generic `"internal error"` / `"invalid input"` (HTTP 4xx/5xx без изменения)
- Серверу: полная ошибка в `logger.Error`
- `wg/manager.go`: не включать `CombinedOutput()` в error string для API; логировать отдельно

### 1.5 Request body limit

```go
r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB
```

Добавить во все POST handlers или middleware-обёртку.

### 1.6 SO_PEERCRED (минимальный audit)

**Файл:** новый `internal/api/middleware.go` или helper в `main.go`

- На Unix: `syscall.GetsockoptInt(..., SO_PEERCRED)` → логировать `uid`/`pid` на каждую мутацию
- Не блокировать запросы (фаза 1), только audit trail
- Фаза 4: optional allowlist UID

**Критерий фазы 1:** penetration checklist пройден; socket 660 at runtime; endpoint injection blocked; secrets 0600.

---

## Фаза 2 — Корректность и конкурентность (3–4 дня)

**Цель:** устранить race conditions и semantic bugs API.

### 2.1 Mutex на mutations

**Файл:** `internal/config/manager.go`

```go
type Manager struct {
    mu sync.Mutex
    // ...
}

func (m *Manager) AddPeer(...) error {
    m.mu.Lock()
    defer m.mu.Unlock()
    // ...
}
```

- Lock на `AddPeer`, `RemovePeer`, `UpdatePeer`, `ApplyConfig`
- `ListAll` / `GetInterfaceStatus` — read без lock или `RWMutex` (reads параллельны, writes exclusive)

### 2.2 Единый путь UpdatePeer

**Проблема:** handler делает Load+merge, manager снова Load.

**Решение:**

1. Добавить `UpdatePeerFields(publicKey string, patch PeerPatch) error` в `config.Manager`
2. `PeerPatch` — pointers для optional fields (`*string`, `*[]string`, `*int`) — различать unset vs clear
3. Handler: только decode JSON → validate → вызов manager
4. Убрать `peerStorage` из `Handler` (оставить только `configManager` + `wgManager`)

### 2.3 Rollback: документировать ограничения

**Краткосрочно (фаза 2):**
- Если `ApplyConfig` fails → rollback storage (как сейчас)
- Если `ApplyConfig` succeeds, `Rename` fails → log ERROR, не возвращать success silently

**Среднесрочно (фаза 3):**
- После failed rename: повторный syncconf из предыдущего backup

### 2.4 Filename-safe public keys

**Файл:** `internal/storage/peer.go`

```go
func peerFilename(publicKey string) string {
    hash := sha256.Sum256([]byte(publicKey))
    return hex.EncodeToString(hash[:]) + ".json"
}
```

- JSON внутри хранит `public_key` как сейчас
- Migration: при `ListAll`/`Load` поддержать старый формат `{key}.json` → one-time rename
- `ValidatePublicKey`: reject `/` immediately (до migration)

### 2.5 IP overlap validation

**Файлы:**
- Перенести `CheckIPOverlap`, `ValidateNoIPOverlap` из `ip_overlap_test.go` → `validator.go`
- Новый `ValidatePeerAllowedIPsAgainstExisting(newIPs []string, existingPeers []*Peer, excludeKey string)`
- Вызывать из `config.Manager` Add/Update (не только API)

### 2.6 ListAll: не молчать о битых файлах

- Возвращать `([]*Peer, []error)` или логировать + включать `"warnings"` в API response (breaking — opt-in через query `?strict=1`)

**Критерий фазы 2:** `go test -race ./...` проходит; UpdatePeer может очистить endpoint; overlap blocked.

---

## Фаза 3 — Унификация конфигурации (3–5 дней)

**Цель:** один источник правды, убрать hardcoded paths.

### 3.1 Config paths struct

**Файл:** новый `internal/paths/paths.go` или поля в `config.Manager`

```go
type Paths struct {
    ConfigDir       string // -config-dir
    SystemConfigDir string // -system-config-dir, default /etc/wireguard
    PeersDir        string
    InterfacesDir   string
    BackupsDir      string
    SocketPath      string
}

func (p Paths) SystemConfig() string {
    return filepath.Join(p.SystemConfigDir, iface+".conf")
}
```

- Заменить все `fmt.Sprintf("/etc/wireguard/%s.conf", ...)` (3 места)
- CLI: `-system-config-dir` (default `/etc/wireguard`)

### 3.2 Стратегия apply — выбрать одну primary

**Рекомендация:**

| Операция | Механизм |
|----------|----------|
| Peer CRUD | `wg syncconf` (hot apply, без downtime) |
| `/interface/reload` | Deprecated или alias → `syncconf` из текущего generated config |
| `/interface/restart` | `systemctl restart` — только явный admin action |
| `/interface/up`, `/down` | Оставить `wg-quick` |

Документировать в `openapi.yaml`: reload vs restart vs syncconf.

### 3.3 Backup rotation

**Файл:** `internal/wg/manager.go`

```go
const maxBackups = 20

func (m *Manager) CreateBackup() (string, error) {
    // ... create ...
    pruneOldBackups(backupDir, maxBackups)
}
```

- Sort by mtime, delete oldest
- Optional: `-backup-retain N` flag

### 3.4 Base config lifecycle

- При первом старте: если `{iface}.base.conf` отсутствует → extract `[Interface]` из system config → save to `interfaces/{iface}.base.conf`
- `readBaseConfig` всегда читает только `.base.conf`, не `/etc/wireguard/` напрямую
- System config = generated artifact, не input

### 3.5 metadata/ — решение

**Вариант A (рекомендуется):** удалить создание `metadata/` из `main.go`, обновить specs/CONFIG.

**Вариант B:** использовать для audit log JSON (uid, action, timestamp) — отложить на фазу 5.

**Критерий фазы 3:** multi-instance (`-config-dir` + `-system-config-dir`) работает изолированно; backups bounded.

---

## Фаза 4 — Application layer (4–6 дней)

**Цель:** единый domain service, тонкий HTTP слой.

### 4.1 Новый пакет `internal/service`

```go
type PeerService struct {
    config  config.ConfigManagerInterface
    wg      wg.WGManagerInterface
    storage storage.PeerStorageInterface  // new interface
    logger  logger.LoggerInterface        // optional
    mu      sync.RWMutex
}

func (s *PeerService) AddPeer(ctx context.Context, req AddPeerInput) error
func (s *PeerService) UpdatePeer(ctx context.Context, req UpdatePeerInput) error
func (s *PeerService) RemovePeer(ctx context.Context, publicKey string) error
func (s *PeerService) ListPeers(ctx context.Context) ([]PeerDTO, error)
func (s *PeerService) InterfaceStatus(ctx context.Context) (*InterfaceStatusDTO, error)
```

- Validation внутри service (не в handler)
- Merge logic для Update — в service
- ListPeers merge storage+runtime — в service

### 4.2 Handler slim-down

```go
type Handler struct {
    svc    *service.PeerService
    logger *logger.Logger
}
```

- HTTP concerns only: method check, decode, MaxBytesReader, encode
- Generic `handlePost(path, fn)` / `requireMethod(w, r, POST)`

### 4.3 DTO consolidation

**Файл:** `internal/service/dto.go`

```go
type PeerDTO struct {
    PublicKey           string   `json:"public_key"`
    AllowedIPs          []string `json:"allowed_ips"`
    LatestHandshake     *int64   `json:"latest_handshake,omitempty"`
    // ...
}
```

- Удалить inline `PeerInfo` из handler
- `wg.PeerStatus` остаётся internal; mapping в service

### 4.4 Interfaces — последовательно или убрать

**Рекомендация:** добавить минимальные интерфейсы там, где нужны мocks:

```go
// storage/interface.go
type Store interface {
    Save(*Peer) error
    Load(string) (*Peer, error)
    Delete(string) error
    ListAll() ([]*Peer, error)
    Exists(string) bool
}
```

- Либо убрать `ConfigManagerInterface`/`WGManagerInterface` и мокать только `PeerService` в api-тестах
- Выбрать один подход, не оба

### 4.5 Auth (optional hardening)

- `-allowed-uids 0,1000` — reject requests from other UIDs via SO_PEERCRED
- Логировать rejected attempts

**Критерий фазы 4:** `handler.go` < 150 строк; handler не импортирует `storage` напрямую.

---

## Фаза 5 — Производительность (2–3 дня, по необходимости)

**Цель:** оптимизация только если profiling показал bottleneck.

| # | Оптимизация | Условие применения |
|---|-------------|-------------------|
| 5.1 | Batch read в `ListAll` (errgroup + bounded concurrency) | >50 peers |
| 5.2 | Incremental `wg set` вместо full regen | >100 peers или latency >2s |
| 5.3 | Cache `GetInterfaceStatus` TTL 2–5s | частый polling `/peer/list` |
| 5.4 | Compact JSON (`json.Marshal` vs MarshalIndent) | disk I/O profiling |
| 5.5 | Subprocess timeout via `context.WithTimeout` | зависание wg/ip |
| 5.6 | Убрать duplicate `ip link show` | always |

**Не делать преждевременно:** in-memory peer cache без invalidation strategy.

---

## Фаза 6 — Spec gaps (отдельные PR, по приоритету продукта)

| Feature | Endpoint | Зависимости |
|---------|----------|-------------|
| Key rotation | `POST /peer/rotate` | service layer (фаза 4) |
| Backup restore | `POST /config/restore` | backup rotation (фаза 3) |
| Drift detection | `GET /peer/drift` | ListPeers + compare with wg dump |
| Private key in status | opt-in query param | security review |

---

## Порядок PR (рекомендуемый)

```
PR-1   Фаза 1.1–1.3  Security: socket, validation, file modes
PR-2   Фаза 1.4–1.6  Error sanitization, body limit, SO_PEERCRED logging
PR-3   Фаза 2.1–2.2  Mutex + UpdatePeer unification
PR-4   Фаза 2.4–2.5  Safe filenames + IP overlap
PR-5   Фаза 3.1–3.3  Config paths + backup rotation
PR-6   Фаза 3.4–3.5  Base config lifecycle + metadata cleanup
PR-7   Фаза 4.1–4.3  PeerService + slim handler
PR-8   Фаза 4.4–4.5  Interface cleanup + optional UID auth
PR-9+  Фаза 5–6      Performance + spec gaps (по запросу)
```

Каждый PR:
- `go test ./...`
- `go test -race ./...` (с фазы 2)
- Обновление `openapi.yaml` / `CONFIG.md` / `README.md` только при изменении поведения

---

## Что сознательно НЕ рефакторить

| Элемент | Причина |
|---------|---------|
| `net/http` + `ServeMux` | Достаточно для 9 endpoints |
| JSON file storage | Соответствует specs; SQLite — overkill |
| Custom logger → zap/zerolog | Stdlib wrapper OK после slim-down |
| TCP/HTTPS listener | Out of scope; Unix socket by design |
| Полный переход на `wgctrl` | Новая зависимость; subprocess работает |

---

## Метрики успеха

| Метрика | Сейчас | Цель |
|---------|--------|------|
| `go test -race` | не проверяется | green |
| wg package coverage | 35% | ≥70% |
| Handler lines | ~377 | <150 |
| Hardcoded `/etc/wireguard` | 3+ мест | 0 |
| Critical security findings | 4 | 0 |
| Concurrent peer ops | undefined | serialized, consistent |

---

## Риски и mitigations

| Риск | Mitigation |
|------|------------|
| Filename migration ломает existing peers | Dual-read: hash name + legacy `{key}.json` |
| API breaking change (UpdatePeer clear semantics) | Document in openapi.yaml v2; optional `?v=2` |
| `wg syncconf` vs `wg-quick reload` divergence | Integration test on real WG (manual/CI optional) |
| Scope creep в фазе 4 | PeerService без новых features |

---

## Связь с документацией

После каждой фазы обновлять:

- `README.md` — security section, socket permissions
- `CONFIG.md` — новые флаги (`-system-config-dir`, `-allowed-uids`)
- `openapi.yaml` — UpdatePeer semantics, новые endpoints (фаза 6)
- `specs.md` — только если меняется scope (metadata removal)

---

*Документ создан по результатам аудита. Не является commit-ready spec — требует review перед началом работ.*
