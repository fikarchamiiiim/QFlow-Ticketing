# AGENTS.md — Engineering Guidelines & QFlow System Rules

This document is the operational guide for developer agents building and maintaining **QFlow — Real-Time Queue & Smart Ticketing System**. All implementations must comply with the specifications in the project reference documents.

---

## 1. Project Overview & Source of Truth

**QFlow** is a *real-time* queue management and *ticketing* system for public services and healthcare facilities with support for **multi-branch**, **multi-stage patient journeys**, **anti-starvation priority queues**, **WebSocket real-time displays**, and **IoT integration via MQTT**.

### Reference Document Map
1. [`README.md`](README.md) — Ecosystem summary, high-level architecture, tech stack, and monorepo structure plan.
2. [`docs/01-business-requirements-and-flows.md`](docs/01-business-requirements-and-flows.md) — Entity hierarchy, RBAC matrix, ticket *state machine*, business rules (`BR-01` through `BR-07`), *sequence diagrams*, and summary of the 5 interfaces.
3. [`docs/02-system-architecture-and-tech-spec.md`](docs/02-system-architecture-and-tech-spec.md) — ADRs, Go Clean Architecture, ERD & 10 PostgreSQL tables, *concurrency* patterns, REST API contracts, Gorilla WebSocket + Redis Pub/Sub protocol, MQTT topic specifications + Go IoT Simulator + ESP32 blueprint, SvelteKit architecture, observability, and testing strategy.
4. [`docs/03-sprint-roadmap.md`](docs/03-sprint-roadmap.md) — 6-week Sprint execution plan, *Definition of Done* (DoD), and *acceptance criteria* per *story*.

> **Current Repository Status:** The repository initially contains technical documentation (`README.md` and `docs/`). Code implementation must be built following the target monorepo structure and Sprint 1–6 phases in [`docs/03-sprint-roadmap.md`](docs/03-sprint-roadmap.md).

---

## 2. Tech Stack & Mandatory Architecture Decisions (ADR)

| Layer | Technology Choice | Mandatory Rules & Constraints |
| :--- | :--- | :--- |
| **Backend API & Engine** | **Go + Gin** | Use Clean Architecture in `backend/internal/{config,domain,repository/postgres,repository/redis,service,handler,middleware,ws,mqtt,metrics}`. **Layer rule:** `domain/` and `service/` **must not** import or depend on `gin` or the HTTP layer. |
| **Database & Migration (`ADR-03`)** | **PostgreSQL 16 + GORM + `golang-migrate`** | Use GORM for standard CRUD/queries and `db.Transaction` with *raw/explicit row-level locking* for ticket allocation. All schema changes must go through explicit SQL files (`up.sql` & `down.sql`) in `backend/migrations/`. **Strict prohibition:** Never use `AutoMigrate` to manage the production schema. |
| **Real-Time Web (`ADR-02`)** | **Gorilla WebSocket + Redis 7 Pub/Sub** | Use `github.com/gorilla/websocket` with the `Hub -> Room -> Client` pattern, synchronized across backend instances via Redis Pub/Sub per `branch_id`. |
| **IoT Messaging (`ADR-01`)** | **MQTT (Eclipse Mosquitto 2) + Paho Go** | Use `eclipse/paho.mqtt.golang` for *Backend <-> IoT* communication, accompanied by the Go IoT Simulator (`cmd/iot-sim`) and ESP32 PlatformIO firmware blueprint (`iot/esp32-counter-node/`). **Prohibition:** Do not replace the IoT broker with Apache Kafka. |
| **Frontend** | **SvelteKit (Svelte 5) + TypeScript + Tailwind CSS** | Use Svelte 5 Runes (`$state`, `$derived`, `$effect`) with *route group* separation for the 5 user interfaces in `frontend/`. |

---

## 3. Target Monorepo Structure

```text
qflow-ticketing/
├── README.md
├── AGENTS.md
├── Makefile                         # Targets: up, down, migrate-up, migrate-down, test, lint, seed
├── docker-compose.yml               # PostgreSQL 16, Redis 7, Eclipse Mosquitto 2 (+ apps when packaged)
├── .env.example
├── docs/
│   ├── 01-business-requirements-and-flows.md
│   ├── 02-system-architecture-and-tech-spec.md
│   └── 03-sprint-roadmap.md
├── deploy/
│   ├── mosquitto/
│   │   ├── mosquitto.conf
│   │   └── aclfile
│   ├── prometheus/
│   └── k6/
│       └── queue_load_test.js
├── backend/
│   ├── cmd/
│   │   ├── api/main.go              # Entrypoint: REST + Gorilla WS + MQTT Bridge + graceful shutdown
│   │   ├── seeder/main.go           # Seed 2 demo branches, services, counters, and accounts
│   │   └── iot-sim/main.go          # CLI simulator for 3 counters + 1 kiosk printer via MQTT
│   ├── internal/
│   │   ├── config/
│   │   ├── domain/                  # Entities, state enums, domain errors, state transition guard matrix
│   │   ├── repository/
│   │   │   ├── postgres/            # GORM + explicit locking queries
│   │   │   └── redis/               # WS ticket, idempotency, rate limit, ETA cache, IoT dedup
│   │   ├── service/                 # Pure business logic (Queue, Journey, ETA, Auth, Analytics)
│   │   ├── handler/                 # Gin HTTP handlers, DTO validation, error mapping
│   │   ├── middleware/              # JWT auth, RBAC, BranchScope, DeviceToken, Idempotency, slog
│   │   ├── ws/                      # Gorilla Hub, Client read/write pump, Room manager, Redis Pub/Sub
│   │   ├── mqtt/                    # Paho MQTT client, LWT listener, button command router
│   │   └── metrics/                 # Prometheus collectors
│   └── migrations/                  # 000001_init_schema.up.sql, 000001_init_schema.down.sql, etc.
├── frontend/
│   └── src/
│       ├── lib/
│       │   ├── api/client.ts        # Typed fetch client + auto-refresh on HTTP 401
│       │   ├── ws/socket.svelte.ts  # WSClient + exponential backoff + jitter + SNAPSHOT_SYNC
│       │   ├── stores/              # Svelte 5 runes reactive stores
│       │   └── audio/announcer.ts   # FIFO audio chime + Web Speech API TTS (id-ID)
│       └── routes/
│           ├── (kiosk)/kiosk/[branchCode]/+page.svelte
│           ├── (display)/display/[branchCode]/+page.svelte
│           ├── (staff)/staff/counter/+page.svelte
│           ├── (admin)/admin/...
│           └── (public)/track/[token]/+page.svelte
└── iot/
    └── esp32-counter-node/          # platformio.ini, src/main.cpp, README.md wiring pinout
```

---

## 4. Business Rules & Critical Domain Invariants (`BR-01` to `BR-07`)

1. **Branch Isolation & RBAC (`BR-07`):**
   - All database/API queries, WebSocket rooms, and MQTT topics must be isolated per `branch_id` or `branch_code`. Events from one branch must never leak to another branch.
   - System roles: `super_admin` (all branches), `branch_admin` (1 branch), `counter_staff` (1 branch & assigned counter), `kiosk_device` (1 branch via Device Token), `display_device` (1 branch via Device Token), `iot_hardware` (1 branch & its own ACL topics), `visitor` (1 `journey` via `tracking_token`).
   - Cross-branch access by `branch_admin` or `counter_staff` must be rejected with `403 FORBIDDEN`.

2. **Atomic Daily Numbering (`BR-01`):**
   - Ticket number format: `{service.prefix}-{NNN}` (3 digits, e.g. `A-001`, `B-014`).
   - Unique per `(branch_id, service_id, queue_date)`. `queue_date` is calculated using `branch.timezone` (default `Asia/Jakarta`).
   - Automatic daily reset at day rollover without a *cronjob* using an atomic upsert on `ticket_sequences`:
     ```sql
     INSERT INTO ticket_sequences (branch_id, service_id, queue_date, last_number, priority_streak)
     VALUES ($1, $2, $3, 1, 0)
     ON CONFLICT (branch_id, service_id, queue_date)
     DO UPDATE SET last_number = ticket_sequences.last_number + 1
     RETURNING last_number;
     ```

3. **Ticket State Machine & Audit Trail:**
   - Valid statuses: `WAITING`, `CALLED`, `SERVING`, `HOLD`, `SKIPPED`, `COMPLETED`, `TRANSFERRED`, `CANCELLED`.
   - Terminal statuses: `COMPLETED`, `TRANSFERRED`, `CANCELLED`.
   - Enforce the *state transition guard matrix* in the `domain` layer. Invalid transitions must be rejected with `409 INVALID_STATE_TRANSITION`:
     - `ISSUE_TICKET` -> `WAITING`
     - `WAITING` -> `CALLED` (`CALL_NEXT`), `CANCELLED` (`CANCEL`)
     - `CALLED` -> `CALLED` (`RECALL`), `SERVING` (`START_SERVE`), `SKIPPED` (`SKIP`), `CANCELLED` (`CANCEL`)
     - `SERVING` -> `HOLD` (`HOLD`), `COMPLETED` (`COMPLETE`), `TRANSFERRED` (`TRANSFER`)
     - `HOLD` -> `SERVING` (`RESUME`), `SKIPPED` (`SKIP`), `CANCELLED` (`CANCEL`)
     - `SKIPPED` -> `WAITING` (`REQUEUE`)
   - **Mandatory Audit Log:** Every ticket creation or status change **must** insert an *immutable* row into `ticket_events` (`actor_type`: `USER`, `KIOSK`, `IOT`, `SYSTEM`) **within the same DB transaction**.

4. **Concurrency `CallNextTicket` & Priority Anti-Starvation (`BR-02`):**
   - Execute inside `db.Transaction`:
     1. Lock the target `counters` row (`SELECT ... FROM counters WHERE id = $1 FOR UPDATE`) to ensure `status = 'OPEN'` (`409 COUNTER_NOT_OPEN` otherwise) and `current_ticket_id IS NULL` (`409 COUNTER_BUSY` if occupied).
     2. Lock the related service's `ticket_sequences` row so `priority_streak` updates are serialized per service.
     3. Evaluate priority:
        - Check `EMERGENCY` (`status = 'WAITING'`) first (`created_at ASC`).
        - If no `EMERGENCY` exists, apply *Weighted Fair Queuing* with limit `service.priority_ratio_limit` (default **2 `PRIORITY` : 1 `REGULAR`**):
          - If `priority_streak < priority_ratio_limit` and a `PRIORITY` ticket exists, pick `PRIORITY` and increment `priority_streak`.
          - If `priority_streak >= priority_ratio_limit` and a `REGULAR` ticket exists, pick `REGULAR` and reset `priority_streak = 0`.
          - If the chosen bucket is empty, automatically *fall back* to the other available bucket.
     4. Claim the ticket using `SELECT ... FOR UPDATE SKIP LOCKED` ordered by `COALESCE(requeued_at, created_at) ASC LIMIT 1` so parallel counters never claim the same ticket.

5. **Recall, Hold/Resume, & Requeue (`BR-03`, `BR-04`):**
   - `CALL_NEXT` sets `recall_count = 1`, `called_at`, `last_called_at`.
   - `RECALL` is only valid when `recall_count < branch.max_recall` (default `3`, if exceeded -> `MAX_RECALL_REACHED`) and `branch.recall_cooldown_seconds` has elapsed (default `10s`, otherwise -> `RECALL_COOLDOWN`).
   - `HOLD` stores `hold_reason` & `held_at` and clears `counters.current_ticket_id` so the counter can serve another ticket. `RESUME` rebinds the `HOLD` ticket to an idle counter.
   - `REQUEUE` (`SKIPPED` -> `WAITING`) is only valid on the same `queue_date` and within `branch.requeue_grace_minutes` (default `60` minutes, if expired -> `REQUEUE_WINDOW_EXPIRED`), clears `counter_id`, and sets `requeued_at`.

6. **Multi-Stage Transfer & Single QR (`BR-05`):**
   - Each Kiosk visitor receives 1 `ticket_journeys` entity with a cryptographically secure random `tracking_token` (16–24 URL-safe characters, **never sequential UUIDs**).
   - `TRANSFER` (only from `SERVING`) validates `target_service_id != service_id` in the same branch and that the target service is active; within a single DB transaction: mark the old ticket as `TRANSFERRED` (set `completed_at`), draw an atomic number in the target service, and create a new ticket with the same `journey_id` and `transferred_from_ticket_id` populated.

7. **Estimated Wait Time / ETA (`BR-06`):**
   - Compute `avg_duration` from the average `service_duration_seconds` of the last 20 `COMPLETED`/`TRANSFERRED` tickets today; if fewer than 3 tickets have completed today, use `service.avg_service_seconds`.
   - `active_counters = max(number of OPEN counters linked to service_id, 1)`.
   - For a `WAITING` ticket at queue position `P`: `ETA (seconds) = ceil(P / active_counters) * avg_duration`. Cache briefly in Redis (10-second TTL).

8. **Operating Hours (`BR-07`):**
   - Reject Kiosk ticket issuance if the branch is inactive (`BRANCH_CLOSED`), or the branch local time (`branch.timezone`) is outside `service.open_time`–`service.close_time`, or `service.is_active = false` (`422 SERVICE_CLOSED`).

---

## 5. Database Schema & Critical Indexes

All migrations in `backend/migrations/` must include **10 core tables**:
1. `branches` (`code` UNIQUE, `timezone`, `max_recall`, `recall_cooldown_seconds`, `requeue_grace_minutes`, `is_active`)
2. `services` (`UNIQUE(branch_id, code)`, `UNIQUE(branch_id, prefix)`, `avg_service_seconds`, `priority_ratio_limit`, `open_time`, `close_time`, `is_active`)
3. `counters` (`UNIQUE(branch_id, code)`, `status` IN `OPEN`/`PAUSED`/`CLOSED`, `assigned_user_id`, `current_ticket_id`)
4. `counter_services` (PK `(counter_id, service_id)`, `priority_weight`)
5. `users` (`branch_id` NULL for `super_admin`, `username` UNIQUE, `password_hash`, `role`, `is_active`)
6. `ticket_sequences` (PK `(branch_id, service_id, queue_date)`, `last_number`, `priority_streak`)
7. `ticket_journeys` (`tracking_token` UNIQUE, `status` IN `ACTIVE`/`COMPLETED`/`CANCELLED`, `started_at`, `completed_at`)
8. `tickets` (`UNIQUE(branch_id, service_id, queue_date, sequence_number)`, `priority` IN `EMERGENCY`/`PRIORITY`/`REGULAR`, `status`, lifecycle timestamps, `service_duration_seconds`)
9. `ticket_events` (`BIGSERIAL` PK, immutable audit log: `event_type`, `from_status`, `to_status`, `actor_type`, `actor_id`, `counter_id`, `metadata` JSONB)
10. `iot_devices` (`device_uid` UNIQUE, `device_type` IN `COUNTER_DISPLAY`/`COUNTER_BUTTON`/`KIOSK_PRINTER`/`KIOSK_BUTTON`, `auth_secret_hash`, `status` IN `ONLINE`/`OFFLINE`, `firmware_version`, `last_seen_at`, `telemetry` JSONB)

**Mandatory Critical Indexes:**
- `idx_tickets_call_next`: `CREATE INDEX idx_tickets_call_next ON tickets (branch_id, service_id, queue_date, priority, created_at) WHERE status = 'WAITING';`
- `idx_tickets_journey`: `CREATE INDEX idx_tickets_journey ON tickets (journey_id, created_at);`
- `idx_tickets_analytics`: `CREATE INDEX idx_tickets_analytics ON tickets (branch_id, queue_date, status, completed_at);`

---

## 6. REST API Contract, Authentication, Idempotency & Rate Limiting

### Envelope & Error Format
- All REST endpoints live under the `/api/v1` prefix.
- **Success:** `{"data": ..., "meta": {"timestamp": "...", "request_id": "..."}}`
- **Error:** `{"error": {"code": "...", "message": "...", "details": {...}}}`
- **Standard Error Codes:** `UNAUTHORIZED`, `FORBIDDEN`, `NOT_FOUND`, `VALIDATION_ERROR`, `BRANCH_CLOSED`, `SERVICE_CLOSED`, `QUEUE_EMPTY`, `COUNTER_BUSY`, `COUNTER_NOT_OPEN`, `MAX_RECALL_REACHED`, `RECALL_COOLDOWN`, `INVALID_STATE_TRANSITION`, `REQUEUE_WINDOW_EXPIRED`, `RATE_LIMITED`.

### Key Canonical Endpoints
- **Auth & WS:** `POST /auth/login`, `POST /auth/refresh`, `POST /auth/logout`, `GET /auth/me` (per Story 1.2.1), `POST /ws/ticket`
- **Master Data:** `GET/POST /branches`, `GET/PATCH /branches/:branchId`, `GET/POST /branches/:branchId/services`, `PATCH/DELETE /services/:serviceId`, `GET/POST /branches/:branchId/counters`, `PATCH /counters/:counterId`, `GET/POST /users`
- **Kiosk, Display & Tracker:** `GET /kiosk/:branchCode/menu`, `POST /kiosk/:branchCode/tickets` (use the path with `:branchCode`, not `/kiosk/tickets`), `GET /public/track/:trackingToken`, `GET /display/:branchCode/snapshot`
- **Counter & Ticket Operations:** `POST /counters/:counterId/call-next`, `POST /tickets/:ticketId/recall`, `POST /tickets/:ticketId/serve`, `POST /tickets/:ticketId/hold`, `POST /tickets/:ticketId/resume`, `POST /tickets/:ticketId/skip`, `POST /tickets/:ticketId/requeue`, `POST /tickets/:ticketId/complete`, `POST /tickets/:ticketId/transfer`, `POST /tickets/:ticketId/cancel`
- **IoT & Analytics:** `GET/POST /branches/:branchId/devices`, `POST /devices/:deviceId/rotate-secret`, `GET /branches/:branchId/analytics/summary`, `GET /branches/:branchId/analytics/export` (`text/csv`)

### Authentication & Security
- **User:** Passwords hashed with `bcrypt` or `argon2id`. JWT Access Token (`15 minutes`) in `Authorization: Bearer <token>` + Refresh Token (`7 days`) via `HttpOnly` cookie (revocation stored in Redis).
- **Web Devices (`kiosk_device`, `display_device`):** `X-Device-Token` header.
- **WebSocket Ticket:** Clients call `POST /api/v1/ws/ticket` to obtain a *single-use* random ticket in Redis (TTL **30 seconds**, consumed with `GETDEL`), then connect to `GET /ws?ticket=...`. **Never put JWTs in the WebSocket URL.**

### Idempotency, Deduplication & Rate Limiting (Redis)
- **HTTP Idempotency:** Kiosk ticket issuance & critical mutation endpoints support the `Idempotency-Key` header stored in Redis (`qflow:idem:{key}`, TTL `60s`) along with the cached response.
- **IoT Deduplication:** Firmware includes `event_id`; the backend checks `SETNX qflow:iot:dedup:{deviceUid}:{eventId} 1 EX 15` before executing the action.
- **Rate Limiting:**
  - `POST /kiosk/*/tickets`: max `30 req/minute` per IP/Device.
  - `GET /public/track/*`: max `60 req/minute` per IP.
  - Exceeding the quota returns `429 RATE_LIMITED` with a `Retry-After` header.

---

## 7. Real-Time WebSocket & MQTT IoT Rules

> **Absolute Transaction Rule:** WebSocket events and MQTT commands **may only be published after the PostgreSQL transaction commits**. Never broadcast from inside a transaction that can still *roll back*.

### Gorilla WebSocket Hub & Redis Pub/Sub
- **Connection Parameters:**
  - `ReadBufferSize`: `1024`, `WriteBufferSize`: `1024`, `MaxMessageSize`: `4096` bytes
  - `WriteWait`: `10 * time.Second`, `PongWait`: `60 * time.Second`, `PingPeriod`: `54 * time.Second`
  - `SendChannelBuffer`: `128` messages/client — if full (*slow consumer*), disconnect and *unregister* the client so the Hub is never blocked.
- **Rooms:** `branch:{branchId}:display`, `branch:{branchId}:staff`, `branch:{branchId}:counter:{counterId}`, `journey:{trackingToken}`. The room registry must be protected by `sync.RWMutex` and be data-race free.
- **Redis Pub/Sub Channels:** `qflow:ws:branch:{branchId}` and `qflow:ws:journey:{token}`.
- **JSON Event Envelope:**
  ```json
  {
    "event_id": "evt_01JDR9X2K8M5P3Q",
    "type": "TICKET_CALLED",
    "branch_id": "...",
    "timestamp": "2026-11-28T08:15:32.410+07:00",
    "version": 1,
    "payload": {}
  }
  ```
- **Standard Event Types:** `SNAPSHOT_SYNC` (must be sent automatically on initial WS connect/reconnect), `TICKET_CREATED`, `TICKET_CALLED`, `TICKET_RECALLED`, `TICKET_SERVING`, `TICKET_HELD`, `TICKET_SKIPPED`, `TICKET_REQUEUED`, `TICKET_COMPLETED`, `TICKET_TRANSFERRED`, `COUNTER_STATUS_CHANGED`, `IOT_DEVICE_STATUS`.

### MQTT Topic Specifications, QoS & Retained Policy

| MQTT Topic | Direction | QoS | Retained | Purpose |
| :--- | :--- | :--- | :--- | :--- |
| `qflow/{branchCode}/counter/{counterCode}/display` | BE -> Device | `1` | **Yes** | Active number on counter display (auto-recovers on device reboot; send idle `"---"` on complete/skip). |
| `qflow/{branchCode}/counter/{counterCode}/command` | Device -> BE | `1` | No | Physical counter button commands (`CALL_NEXT`, `RECALL`, `SKIP`) with `event_id`. |
| `qflow/{branchCode}/kiosk/{deviceUid}/button` | Device -> BE | `1` | No | Physical kiosk quick-print button. |
| `qflow/{branchCode}/kiosk/{deviceUid}/print` | BE -> Device | `1` | No | ESC/POS thermal printer payload (`ticket_number`, `service_name`, `priority`, `qr_url`, `eta_minutes`, `issued_at`). |
| `qflow/{branchCode}/device/{deviceUid}/status` | Device -> BE | `1` | **Yes** | `ONLINE` status on connect and `OFFLINE` via **Last Will & Testament (LWT)**; updates `iot_devices` & broadcasts `IOT_DEVICE_STATUS`. |
| `qflow/{branchCode}/device/{deviceUid}/heartbeat` | Device -> BE | `0` | No | Telemetry every 30 seconds (`rssi`, `uptime_sec`, `free_heap`, `fw_version`). |

- **MQTT Security:** Each device uses `username = device_uid` and hashed `password = auth_secret`. Configure strict ACLs in `deploy/mosquitto/aclfile` (publish only to its own `command`/`button`/`status`/`heartbeat`; subscribe only to its own `display`/`print`) and TLS port `8883` for production.
- **Simulator & Firmware:** `cmd/iot-sim` must support 3 virtual counters (`C1`, `C2`, `C3`) + 1 virtual kiosk printer (`kiosk-sim-01`), ASCII receipt + QR preview, *ungraceful disconnect* simulation (LWT), and *duplicate button press* simulation (dedup). The ESP32 blueprint in `iot/esp32-counter-node/` uses PlatformIO (`PubSubClient`, `ArduinoJson`, `Adafruit SSD1306`), 50ms debounce, and a non-blocking loop.

---

## 8. SvelteKit Frontend Guidelines (Svelte 5)

- **State & Styling:** Use Svelte 5 Runes (`$state`, `$derived`, `$effect`), strict TypeScript, and Tailwind CSS.
- **Route Groups:**
  - `(kiosk)/kiosk/[branchCode]` — Ticket printing touchscreen; disable closed services with opening hours info; QR receipt modal auto-returns to the main menu after **8 seconds**.
  - `(display)/display/[branchCode]` — Scroll-free 16:9 waiting room TV; provide an initial **"Aktifkan Layar & Suara"** (Activate Screen & Sound) button (for browser Autoplay Policy).
  - `(staff)/staff/counter` — Protected by `counter_staff` auth guard; counter panel, `WAITING` & `HOLD` lists, `Transfer` modal, *real-time* `SERVING` timer, and *keyboard shortcuts*.
  - `(admin)/admin/...` — CRUD for branches, services, counters, users, IoT devices (live `ONLINE`/`OFFLINE`), SLA charts, and CSV export.
  - `(public)/track/[token]` — Serves public URL `/track/<tracking_token>` without login, showing the *journey* timeline and *real-time* queue status.
- **Core Modules:**
  - `src/lib/api/client.ts`: Typed fetch client with auto-refresh token interceptor on HTTP `401`.
  - `src/lib/ws/socket.svelte.ts`: Manages WS connections with *exponential backoff + jitter*, automatically requests a new WS ticket (`POST /api/v1/ws/ticket`), and overwrites local state upon receiving `SNAPSHOT_SYNC`.
  - `src/lib/audio/announcer.ts`: *FIFO audio queue* so concurrent calls do not overlap — play `/audio/dingdong.mp3` then `window.speechSynthesis` (`lang = 'id-ID'`) and wait for `onend` before the next item.

---

## 9. Observability, Graceful Shutdown & Quality Gates (DoD)

### Observability & Lifecycle
- **Structured Logging:** Use `log/slog` (JSON format in production) including `request_id`, `branch_id`, `user_id`, and `latency_ms`.
- **Health Checks:**
  - `GET /healthz` — Go process liveness probe.
  - `GET /readyz` — Readiness probe checking active connections to PostgreSQL, Redis, and the MQTT Broker.
- **Prometheus `/metrics`:** `qflow_http_requests_total`, `qflow_http_request_duration_seconds`, `qflow_ws_active_connections`, `qflow_tickets_issued_total`, `qflow_ticket_wait_seconds`, `qflow_mqtt_messages_total`, `qflow_iot_devices_online`.
- **Graceful Shutdown (`SIGINT`/`SIGTERM`):**
  1. Drain HTTP server (max `10 seconds`).
  2. Send *close frames* and close all Gorilla WebSocket connections.
  3. Cleanly disconnect the MQTT client.
  4. Close Redis and PostgreSQL connection pools.

### Definition of Done (DoD) & Mandatory Verification
Every feature/story is only considered complete when all of the following quality gates pass:
1. **Lint & Typecheck:**
   - Go backend passes `golangci-lint`.
   - SvelteKit frontend passes `svelte-check`.
2. **Testing & Race Detector (`go test -race ./...`):**
   - *Table-driven unit tests* for the state transition guard matrix, priority anti-starvation rules (2:1 + `EMERGENCY` + fallback), branch/service validation, and ETA calculation.
   - *Integration concurrency tests* using `testcontainers-go` (PostgreSQL & Redis): at least 20 parallel `IssueTicket` goroutines (0 duplicate numbers), 10 parallel `CallNextTicket` goroutines (0 *double-calls*), 100-client `ws.Hub` stress test (*slow consumer eviction*), and cross-instance broadcast across 2 Hub instances via Redis Pub/Sub.
3. **Database Migrations:**
   - Every new schema must have `up.sql` and `down.sql` tested cleanly via `make migrate-up` and `make migrate-down`.
4. **Standard `Makefile` Targets:**
   - Provide at least these targets: `up`, `down`, `migrate-up`, `migrate-down`, `test`, `lint`, `seed`.
5. **Load Test & SLO Targets (`k6`):**
   - Script at `deploy/k6/queue_load_test.js` simulates **200 active WS connections + 50 REST req/sec** for 2 minutes.
   - Mandatory SLO targets: **p95 REST latency `< 100 ms`**, **p95 WebSocket event propagation `< 150 ms`**, and **0 5xx errors**.
