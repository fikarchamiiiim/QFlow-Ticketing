# Document 02 — System Architecture & Technical Specification (QFlow)

This document serves as the *engineering blueprint* for implementing **QFlow** using **Go (Gin, GORM, Gorilla WebSocket, Paho MQTT)**, **PostgreSQL**, **Redis**, **Mosquitto MQTT**, and **SvelteKit (Svelte 5)**.

---

## 1. System Architecture & Architecture Decision Records (ADR)

### Component Architecture Diagram

```mermaid
flowchart TB
    subgraph Edge["Client & Edge Devices"]
        SK["SvelteKit Apps (Kiosk, Display, Staff, Admin, Tracker)"]
        ESP["ESP32 Node (OLED + Buttons + Buzzer)"]
        SIM["Go IoT Simulator (cmd/iot-sim)"]
    end

    subgraph App["Go Backend Service (Modular Monolith)"]
        GIN["Gin HTTP Router + Middlewares"]
        CTRL["REST Handlers"]
        SVC["Domain Services (Queue, Journey, ETA, Analytics)"]
        REPO["GORM Repositories + Raw SQL Locking"]
        HUB["Gorilla WS Hub & Room Registry"]
        MQTTB["MQTT Bridge (Paho Go)"]
    end

    subgraph Data["Infrastructure Services"]
        PG[("PostgreSQL 16")]
        RED[("Redis 7 (Pub/Sub, Cache, Rate Limit, Tickets)")]
        MOSQ["Eclipse Mosquitto 2 (MQTT Broker)"]
    end

    SK -->|"REST + Auth"| GIN
    SK <-->|"Gorilla WebSocket"| HUB
    GIN --> CTRL --> SVC --> REPO --> PG
    SVC --> RED
    SVC -->|"Publish Event"| HUB
    SVC -->|"Publish IoT Cmd"| MQTTB
    HUB <-->|"Redis Pub/Sub"| RED
    MQTTB <-->|"MQTT QoS 1"| MOSQ
    MOSQ <-->|"MQTT QoS 1 + LWT"| ESP
    MOSQ <-->|"MQTT QoS 1 + LWT"| SIM
```

### Concise Architecture Decision Records (ADR)

1. **ADR-01: Choosing MQTT (Mosquitto) + Redis over Apache Kafka**
   - **Context:** The system requires communication with IoT microcontroller devices (counter displays, physical buttons, thermal printers) as well as *real-time* web screen broadcasts.
   - **Decision:** Use **MQTT** for *Backend <-> IoT* communication and **Redis Pub/Sub** for *WebSocket* synchronization across backend instances.
   - **Rationale:** ESP32 microcontrollers have limited memory and cannot communicate directly with Kafka. MQTT provides *Retained Messages* (counter displays sync immediately on reboot) and *Last Will & Testament* (automatic offline device detection). Kafka would add operational complexity and RAM overhead irrelevant for a scale of hundreds to thousands of tickets per day per branch.

2. **ADR-02: Gorilla WebSocket + Redis Pub/Sub with Room Pattern**
   - **Context:** TV Displays, Staff Counters, and QR Trackers require sub-second updates, while Branch A data must never leak to Branch B, and the backend must support running multiple replicas.
   - **Decision:** Use `github.com/gorilla/websocket` with a **Hub -> Room -> Client** architecture, connected via Redis Pub/Sub per `branch_id`.
   - **Rationale:** Gorilla gives full control over *read/write pumps*, *ping/pong heartbeats*, *backpressure* (dropping *slow consumers* instead of blocking the hub), and precise *room* isolation.

3. **ADR-03: GORM + `golang-migrate` + Explicit Row-Level Locking**
   - **Context:** `Call Next Ticket` and ticket numbering operations are highly susceptible to *race conditions* when two staff members or two kiosks operate simultaneously.
   - **Decision:** Use GORM for standard CRUD/queries, **`golang-migrate`** (pure SQL) for all schema changes, and **`SELECT ... FOR UPDATE SKIP LOCKED`** inside GORM transactions (`db.Transaction`) for ticket allocation.
   - **Rationale:** `AutoMigrate` is unsafe for complex constraints/partial indexes in production, whereas explicit locking guarantees two counters can never claim the same ticket.

---

## 2. Monorepo Structure & Go Clean Architecture

```text
backend/
├── cmd/
│   ├── api/main.go                  # Server entrypoint (HTTP, WS, MQTT, graceful shutdown)
│   ├── seeder/main.go               # Initialize demo branches, services, counters, users
│   └── iot-sim/main.go              # CLI IoT device simulator via MQTT
├── internal/
│   ├── config/                      # Env loader & validation
│   ├── domain/                      # Entity structs, status enums, domain errors, interfaces
│   ├── repository/
│   │   ├── postgres/                # GORM + SQL locking implementations
│   │   └── redis/                   # WS ticket store, priority streak, idempotency, rate limit
│   ├── service/                     # Pure business logic (no HTTP/Gin dependencies)
│   ├── handler/                     # Gin controllers, request/response DTOs, error mapping
│   ├── middleware/                  # JWT auth, RBAC, branch isolation, idempotency, slog
│   ├── ws/                          # Gorilla Hub, Client pump, Room manager, Redis bridge
│   ├── mqtt/                        # Paho client, LWT listener, button command router
│   └── metrics/                     # Prometheus collectors
└── migrations/                      # 000001_init.up.sql, 000001_init.down.sql, etc.
```

---

## 3. Database Design (PostgreSQL)

### Entity-Relationship Diagram (ERD)

```mermaid
erDiagram
    branches ||--o{ services : has
    branches ||--o{ counters : has
    branches ||--o{ users : employs
    branches ||--o{ iot_devices : owns
    branches ||--o{ ticket_journeys : hosts
    branches ||--o{ tickets : issues

    services ||--o{ counter_services : mapped_to
    counters ||--o{ counter_services : serves
    users ||--o| counters : assigned_to

    services ||--o{ ticket_sequences : tracks_daily
    ticket_journeys ||--o{ tickets : contains
    services ||--o{ tickets : categorizes
    counters ||--o{ tickets : handles_at
    tickets ||--o{ ticket_events : logs
    tickets ||--o| tickets : transferred_from
    counters ||--o{ iot_devices : displays_on

    branches {
        uuid id PK
        varchar code UK
        varchar name
        varchar timezone
        int max_recall
        int requeue_grace_minutes
        boolean is_active
    }
    services {
        uuid id PK
        uuid branch_id FK
        varchar code
        varchar name
        varchar prefix
        int avg_service_seconds
        int priority_ratio_limit
        time open_time
        time close_time
        boolean is_active
    }
    counters {
        uuid id PK
        uuid branch_id FK
        varchar code
        varchar name
        varchar status
        uuid current_ticket_id FK
        uuid assigned_user_id FK
    }
    ticket_journeys {
        uuid id PK
        uuid branch_id FK
        varchar tracking_token UK
        varchar status
        timestamptz started_at
        timestamptz completed_at
    }
    tickets {
        uuid id PK
        uuid branch_id FK
        uuid journey_id FK
        uuid service_id FK
        uuid counter_id FK
        uuid transferred_from_ticket_id FK
        date queue_date
        int sequence_number
        varchar ticket_number
        varchar priority
        varchar status
        int recall_count
        timestamptz created_at
    }
```

### Table Specifications & Critical Indexes

1. **`branches`**
   - Columns: `id UUID PK`, `code VARCHAR(20) UNIQUE NOT NULL`, `name VARCHAR(120) NOT NULL`, `address TEXT`, `timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Jakarta'`, `max_recall INT NOT NULL DEFAULT 3`, `recall_cooldown_seconds INT NOT NULL DEFAULT 10`, `requeue_grace_minutes INT NOT NULL DEFAULT 60`, `is_active BOOLEAN NOT NULL DEFAULT true`, `created_at TIMESTAMPTZ`, `updated_at TIMESTAMPTZ`.

2. **`services`**
   - Columns: `id UUID PK`, `branch_id UUID FK -> branches(id)`, `code VARCHAR(30) NOT NULL`, `name VARCHAR(120) NOT NULL`, `prefix VARCHAR(5) NOT NULL`, `avg_service_seconds INT NOT NULL DEFAULT 300`, `priority_ratio_limit INT NOT NULL DEFAULT 2`, `open_time TIME NOT NULL DEFAULT '07:00:00'`, `close_time TIME NOT NULL DEFAULT '17:00:00'`, `is_active BOOLEAN NOT NULL DEFAULT true`, `created_at`, `updated_at`.
   - Constraints: `UNIQUE(branch_id, code)`, `UNIQUE(branch_id, prefix)`.

3. **`counters`**
   - Columns: `id UUID PK`, `branch_id UUID FK -> branches(id)`, `code VARCHAR(20) NOT NULL`, `name VARCHAR(80) NOT NULL`, `status VARCHAR(20) NOT NULL DEFAULT 'CLOSED'` (`OPEN`, `PAUSED`, `CLOSED`), `assigned_user_id UUID NULL FK -> users(id)`, `current_ticket_id UUID NULL`, `created_at`, `updated_at`.
   - Constraint: `UNIQUE(branch_id, code)`.

4. **`counter_services`**
   - Columns: `counter_id UUID FK -> counters(id) ON DELETE CASCADE`, `service_id UUID FK -> services(id) ON DELETE CASCADE`, `priority_weight INT NOT NULL DEFAULT 1`.
   - Primary Key: `(counter_id, service_id)`.

5. **`users`**
   - Columns: `id UUID PK`, `branch_id UUID NULL FK -> branches(id)` (`NULL` for `super_admin`), `username VARCHAR(60) UNIQUE NOT NULL`, `full_name VARCHAR(120) NOT NULL`, `password_hash TEXT NOT NULL`, `role VARCHAR(30) NOT NULL` (`super_admin`, `branch_admin`, `counter_staff`), `is_active BOOLEAN NOT NULL DEFAULT true`, `created_at`, `updated_at`.

6. **`ticket_sequences`**
   - Columns: `branch_id UUID NOT NULL`, `service_id UUID NOT NULL`, `queue_date DATE NOT NULL`, `last_number INT NOT NULL DEFAULT 0`, `priority_streak INT NOT NULL DEFAULT 0`.
   - Primary Key: `(branch_id, service_id, queue_date)`.

7. **`ticket_journeys`**
   - Columns: `id UUID PK`, `branch_id UUID FK -> branches(id)`, `tracking_token VARCHAR(32) UNIQUE NOT NULL`, `visitor_label VARCHAR(100) NULL`, `status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'` (`ACTIVE`, `COMPLETED`, `CANCELLED`), `started_at TIMESTAMPTZ NOT NULL`, `completed_at TIMESTAMPTZ NULL`.

8. **`tickets`**
   - Columns: `id UUID PK`, `branch_id UUID FK`, `journey_id UUID FK -> ticket_journeys(id)`, `service_id UUID FK`, `counter_id UUID NULL FK -> counters(id)`, `transferred_from_ticket_id UUID NULL FK -> tickets(id)`, `queue_date DATE NOT NULL`, `sequence_number INT NOT NULL`, `ticket_number VARCHAR(20) NOT NULL`, `priority VARCHAR(20) NOT NULL DEFAULT 'REGULAR'` (`EMERGENCY`, `PRIORITY`, `REGULAR`), `status VARCHAR(20) NOT NULL DEFAULT 'WAITING'`, `recall_count INT NOT NULL DEFAULT 0`, `hold_reason TEXT NULL`, `last_called_at TIMESTAMPTZ NULL`, `called_at TIMESTAMPTZ NULL`, `serving_started_at TIMESTAMPTZ NULL`, `held_at TIMESTAMPTZ NULL`, `resumed_at TIMESTAMPTZ NULL`, `skipped_at TIMESTAMPTZ NULL`, `requeued_at TIMESTAMPTZ NULL`, `completed_at TIMESTAMPTZ NULL`, `service_duration_seconds INT NULL`, `created_at TIMESTAMPTZ NOT NULL`, `updated_at TIMESTAMPTZ NOT NULL`.
   - Unique Constraint: `UNIQUE(branch_id, service_id, queue_date, sequence_number)`.
   - Critical Performance Indexes:
     - `idx_tickets_call_next`: `CREATE INDEX idx_tickets_call_next ON tickets (branch_id, service_id, queue_date, priority, created_at) WHERE status = 'WAITING';`
     - `idx_tickets_journey`: `CREATE INDEX idx_tickets_journey ON tickets (journey_id, created_at);`
     - `idx_tickets_analytics`: `CREATE INDEX idx_tickets_analytics ON tickets (branch_id, queue_date, status, completed_at);`

9. **`ticket_events`** (Immutable Audit Log)
   - Columns: `id BIGSERIAL PK`, `ticket_id UUID FK -> tickets(id)`, `branch_id UUID NOT NULL`, `event_type VARCHAR(40) NOT NULL`, `from_status VARCHAR(20) NULL`, `to_status VARCHAR(20) NOT NULL`, `actor_type VARCHAR(20) NOT NULL` (`USER`, `KIOSK`, `IOT`, `SYSTEM`), `actor_id VARCHAR(64) NOT NULL`, `counter_id UUID NULL`, `metadata JSONB NOT NULL DEFAULT '{}'`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`.

10. **`iot_devices`**
    - Columns: `id UUID PK`, `branch_id UUID FK -> branches(id)`, `device_uid VARCHAR(64) UNIQUE NOT NULL`, `device_type VARCHAR(30) NOT NULL` (`COUNTER_DISPLAY`, `COUNTER_BUTTON`, `KIOSK_PRINTER`, `KIOSK_BUTTON`), `counter_id UUID NULL FK -> counters(id)`, `auth_secret_hash TEXT NOT NULL`, `status VARCHAR(20) NOT NULL DEFAULT 'OFFLINE'` (`ONLINE`, `OFFLINE`), `firmware_version VARCHAR(32) NULL`, `last_seen_at TIMESTAMPTZ NULL`, `telemetry JSONB NOT NULL DEFAULT '{}'`, `created_at`, `updated_at`.

---

### Concurrency & Anti-Race Condition Strategy

#### A. Atomic Daily Ticket Sequence
Prevents duplicate numbers even when 10 kiosks print tickets concurrently in the same millisecond:

```sql
INSERT INTO ticket_sequences (branch_id, service_id, queue_date, last_number, priority_streak)
VALUES ($1, $2, $3, 1, 0)
ON CONFLICT (branch_id, service_id, queue_date)
DO UPDATE SET last_number = ticket_sequences.last_number + 1
RETURNING last_number;
```

#### B. Atomic `CallNextTicket` with `FOR UPDATE SKIP LOCKED` & Anti-Starvation
Inside `db.Transaction(func(tx *gorm.DB) error { ... })`:
1. Lock the target `counters` row (`SELECT ... FROM counters WHERE id = $1 FOR UPDATE`) to ensure the counter status is `OPEN` and `current_ticket_id IS NULL`.
2. Lock the `ticket_sequences` row for the relevant service so `priority_streak` updates are serialized per service.
3. Check if an `EMERGENCY` ticket (`status = 'WAITING'`) exists. If so, select it.
4. If no `EMERGENCY` exists:
   - If `priority_streak < priority_ratio_limit` (default `2`), look for a `PRIORITY` ticket (`FOR UPDATE SKIP LOCKED LIMIT 1`). If found, increment `priority_streak + 1`.
   - If `priority_streak >= priority_ratio_limit`, look for a `REGULAR` ticket (`FOR UPDATE SKIP LOCKED LIMIT 1`). If found, reset `priority_streak = 0`.
   - If the chosen bucket is empty, *fall back* to the other available bucket.
5. Example GORM clause for safe non-blocking row selection:

```go
var ticket domain.Ticket
err := tx.Clauses(clause.Locking{
    Strength: "UPDATE",
    Options:  "SKIP LOCKED",
}).
Where("branch_id = ? AND service_id IN ? AND queue_date = ? AND status = ? AND priority = ?",
    branchID, serviceIDs, queueDate, domain.StatusWaiting, targetPriority).
Order("COALESCE(requeued_at, created_at) ASC").
Limit(1).
Take(&ticket).Error
```

#### C. Idempotency & Deduplication
- **HTTP Kiosk & Counter API:** Supports the `Idempotency-Key` header. Stored in Redis (`qflow:idem:{key}`, 60-second TTL) with the cached response so *double-clicks* or *network retries* do not issue duplicate tickets.
- **MQTT IoT Buttons:** Firmware includes `event_id` (UUID/local counter) in the button payload. The backend checks Redis `SETNX qflow:iot:dedup:{deviceUid}:{eventId} 1 EX 15` before executing the action.

---

## 4. REST API Contract

All endpoints live under the `/api/v1` prefix and use a standard JSON envelope format:

```json
// Success
{
  "data": { ... },
  "meta": { "timestamp": "2026-11-28T08:10:00+07:00", "request_id": "req_9f1a2b" }
}

// Error
{
  "error": {
    "code": "INVALID_STATE_TRANSITION",
    "message": "Ticket B-015 cannot be Completed because its current status is CALLED",
    "details": { "current_status": "CALLED", "expected_status": "SERVING" }
  }
}
```

### Standard Error Codes
`UNAUTHORIZED`, `FORBIDDEN`, `NOT_FOUND`, `VALIDATION_ERROR`, `BRANCH_CLOSED`, `SERVICE_CLOSED`, `QUEUE_EMPTY`, `COUNTER_BUSY`, `COUNTER_NOT_OPEN`, `MAX_RECALL_REACHED`, `RECALL_COOLDOWN`, `INVALID_STATE_TRANSITION`, `REQUEUE_WINDOW_EXPIRED`, `RATE_LIMITED`.

### Authentication Mechanisms
- **User (`super_admin`, `branch_admin`, `counter_staff`):** JWT Access Token (`15 minutes`) in `Authorization: Bearer <token>` header + Refresh Token (`7 days`) via `HttpOnly` cookie.
- **Web Devices (`kiosk_device`, `display_device`):** `X-Device-Token` header generated by Admin per device/screen.
- **WebSocket Auth Ticket:** Clients call `POST /api/v1/ws/ticket` (using JWT, `X-Device-Token`, or public `tracking_token`) to obtain a random *single-use ticket* in Redis valid for **30 seconds**. The `GET /ws?ticket=...` connection uses this ticket so JWTs are never logged in proxy URLs.

### API Endpoint Catalog

#### A. Auth & WebSocket Ticket
| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/auth/login` | Public | Username & password login, returns Access Token + Refresh Cookie. |
| `POST` | `/auth/refresh` | Cookie | Refreshes the Access Token. |
| `POST` | `/auth/logout` | Authenticated | Revokes the refresh token in Redis. |
| `POST` | `/ws/ticket` | Auth / Device / Tracker | Issues a *short-lived single-use* WS ticket (30s TTL) scoped to room permissions. |

#### B. Master Data (Branches, Services, Counters, Users)
| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `GET/POST` | `/branches` | `super_admin` | List & create branches. |
| `GET/PATCH` | `/branches/:branchId` | `super_admin`, `branch_admin` | Get & update branch settings (`max_recall`, `timezone`, etc.). |
| `GET/POST` | `/branches/:branchId/services` | Admin / Kiosk / Display | List & create branch services/clinics. |
| `PATCH/DELETE` | `/services/:serviceId` | `super_admin`, `branch_admin` | Update operating hours, prefix, priority ratio, or deactivate service. |
| `GET/POST` | `/branches/:branchId/counters` | Admin / Staff | List & create counters with `service_ids` mapping. |
| `PATCH` | `/counters/:counterId` | Admin / Staff | Update name, service mapping, or counter status (`OPEN`, `PAUSED`, `CLOSED`). |
| `GET/POST` | `/users` | `super_admin`, `branch_admin` | Manage counter staff and branch admin accounts. |

#### C. Kiosk & Public QR Tracker
| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/kiosk/:branchCode/menu` | `kiosk_device` / Public | List active services, open/closed status, waiting counts, and ETA. |
| `POST` | `/kiosk/:branchCode/tickets` | `kiosk_device` / Staff | Issue a new ticket (supports `Idempotency-Key`, body: `service_id`, `priority`, `print_slip`). |
| `GET` | `/public/track/:trackingToken` | Public | Fetch full *journey* status, active ticket, queue position, prior clinic history, and ETA. |
| `GET` | `/display/:branchCode/snapshot` | `display_device` / Staff | Fetch initial snapshot of active counters, last 5 calls, and waiting counts per service. |

#### D. Counter & Ticket Operations
| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/counters/:counterId/call-next` | `counter_staff` | Atomically call the next `WAITING` ticket (`SKIP LOCKED` + anti-starvation). |
| `POST` | `/tickets/:ticketId/recall` | `counter_staff` | Recall a `CALLED` ticket (checks `max_recall` & cooldown). |
| `POST` | `/tickets/:ticketId/serve` | `counter_staff` | Transition `CALLED` -> `SERVING`. |
| `POST` | `/tickets/:ticketId/hold` | `counter_staff` | Transition `SERVING` -> `HOLD` (body: `reason`), freeing the counter. |
| `POST` | `/tickets/:ticketId/resume` | `counter_staff` | Transition `HOLD` -> `SERVING` on an idle counter. |
| `POST` | `/tickets/:ticketId/skip` | `counter_staff` | Transition `CALLED` / `HOLD` -> `SKIPPED`. |
| `POST` | `/tickets/:ticketId/requeue` | `counter_staff` / Admin | Return `SKIPPED` -> `WAITING` within the branch grace window. |
| `POST` | `/tickets/:ticketId/complete` | `counter_staff` | Complete ticket `SERVING` -> `COMPLETED` and close the *journey*. |
| `POST` | `/tickets/:ticketId/transfer` | `counter_staff` | Complete current stage (`TRANSFERRED`) and create next ticket on `target_service_id` in the same *journey*. |
| `POST` | `/tickets/:ticketId/cancel` | `branch_admin`, `super_admin` | Cancel a problematic ticket (`CANCELLED`). |

#### E. IoT Devices & Analytics
| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `GET/POST` | `/branches/:branchId/devices` | Admin | List IoT devices (with `ONLINE`/`OFFLINE` status & telemetry) and register new devices. |
| `POST` | `/devices/:deviceId/rotate-secret` | Admin | Regenerate device MQTT secret. |
| `GET` | `/branches/:branchId/analytics/summary` | Admin | Daily/date-range metrics: total tickets, average wait time, average service duration, *no-show rate*, *peak hours*. |
| `GET` | `/branches/:branchId/analytics/export` | Admin | Export ticket & SLA history in `text/csv` format. |

---

## 5. Real-Time WebSocket Design (Gorilla WebSocket + Redis Pub/Sub)

### Hub, Room & Connection Parameters
Each backend instance runs a Gorilla WebSocket `Hub` mapping clients into **Rooms**:
- `branch:{branchId}:display` — For TV Lobby Displays (receives active calls, counter changes, queue summaries).
- `branch:{branchId}:staff` — All staff in the branch (receives new tickets, other counter statuses, IoT device updates).
- `branch:{branchId}:counter:{counterId}` — Counter-specific room (e.g., when staff press a physical IoT button, the counter's web UI stays in sync).
- `journey:{trackingToken}` — Private room for a visitor's phone after scanning the QR Code.

**Gorilla WebSocket Operational Parameters:**
- `ReadBufferSize`: `1024`, `WriteBufferSize`: `1024`
- `MaxMessageSize`: `4096` bytes (clients mainly send `PING`/ack)
- `WriteWait`: `10 * time.Second`
- `PongWait`: `60 * time.Second`
- `PingPeriod`: `54 * time.Second` (`(PongWait * 9) / 10`)
- `SendChannelBuffer`: `128` messages per client. If the channel is full (*slow consumer*), the client is forcefully disconnected and unregistered to avoid holding memory or blocking Hub goroutines.

### Horizontal Scalability via Redis Pub/Sub
1. When `QueueService` on **Backend Instance A** mutates ticket state, it publishes a JSON Event to Redis channel `qflow:ws:branch:{branchId}` (and `qflow:ws:journey:{token}` when applicable).
2. All backend instances (**Instance A & Instance B**) subscribe to those Redis channels and forward events to local clients connected to each instance.

### JSON Event Envelope Contract

```json
{
  "event_id": "evt_01JDR9X2K8M5P3Q",
  "type": "TICKET_CALLED",
  "branch_id": "8c1e7a2b-1111-4444-8888-000000000001",
  "timestamp": "2026-11-28T08:15:32.410+07:00",
  "version": 1,
  "payload": {
    "ticket_id": "tkt_9001",
    "journey_id": "jrn_5001",
    "ticket_number": "B-015",
    "priority": "PRIORITY",
    "service": { "id": "srv_poli_umum", "code": "POLI_UMUM", "name": "Poli Umum" },
    "counter": { "id": "cnt_2", "code": "C2", "name": "Loket 2" },
    "recall_count": 1,
    "status": "CALLED"
  }
}
```

### Event Types Catalog

| Event Type | Target Room | Trigger | Key `payload` Data |
| :--- | :--- | :--- | :--- |
| `SNAPSHOT_SYNC` | Newly connected client | On successful WS connection | `counters[]`, `waiting_counts_by_service`, `recent_calls[]`, or `journey_detail` (for tracker). |
| `TICKET_CREATED` | `staff`, `display` | Ticket issued (Kiosk/IoT/Transfer) | `ticket_id`, `ticket_number`, `service_id`, `priority`, `waiting_count`. |
| `TICKET_CALLED` | `display`, `staff`, `journey` | Staff `Call Next` | `ticket_number`, `counter`, `service`, `recall_count`, `play_tts: true`. |
| `TICKET_RECALLED` | `display`, `staff`, `journey` | Staff `Recall` | `ticket_number`, `counter`, `recall_count`, `play_tts: true`. |
| `TICKET_SERVING` | `display`, `staff`, `journey` | `Start Serving` or `Resume` | `ticket_id`, `ticket_number`, `counter_id`, `serving_started_at`. |
| `TICKET_HELD` | `display`, `staff`, `journey` | Staff `Hold` | `ticket_id`, `ticket_number`, `hold_reason`. |
| `TICKET_SKIPPED` | `display`, `staff`, `journey` | Staff `Skip` | `ticket_id`, `ticket_number`, `skipped_at`. |
| `TICKET_REQUEUED` | `staff`, `journey` | Staff `Requeue` | `ticket_id`, `ticket_number`, `new_position`. |
| `TICKET_COMPLETED` | `display`, `staff`, `journey` | Staff `Complete` | `ticket_id`, `ticket_number`, `service_duration_seconds`. |
| `TICKET_TRANSFERRED` | `display`, `staff`, `journey` | Staff `Transfer` | `old_ticket`, `new_ticket`, `target_service`, `eta_seconds`. |
| `COUNTER_STATUS_CHANGED` | `display`, `staff` | Counter `OPEN`/`PAUSED`/`CLOSED` | `counter_id`, `counter_code`, `status`, `active_counters_count`. |
| `IOT_DEVICE_STATUS` | `staff` (admin) | LWT / Heartbeat status change | `device_uid`, `status` (`ONLINE`/`OFFLINE`), `telemetry`. |

---

## 6. IoT Integration & MQTT Protocol Design

### MQTT Topic Structure, QoS & Retained Policy

| MQTT Topic | Direction | QoS | Retained | Purpose |
| :--- | :--- | :--- | :--- | :--- |
| `qflow/{branchCode}/counter/{counterCode}/display` | BE -> Device | `1` | **Yes** | Sends active number to counter LED/OLED screen. `Retained=true` ensures newly booted devices immediately show the last number. |
| `qflow/{branchCode}/counter/{counterCode}/command` | Device -> BE | `1` | No | Commands from physical counter desk buttons (`CALL_NEXT`, `RECALL`, `SKIP`). |
| `qflow/{branchCode}/kiosk/{deviceUid}/button` | Device -> BE | `1` | No | Physical kiosk button press (e.g., quick button "Take General Queue"). |
| `qflow/{branchCode}/kiosk/{deviceUid}/print` | BE -> Device | `1` | No | Sends receipt data (number, service, QR URL, time) to ESC/POS thermal printer. |
| `qflow/{branchCode}/device/{deviceUid}/status` | Device -> BE | `1` | **Yes** | Connection status: `ONLINE` on connect, and automatically `OFFLINE` by broker via **Last Will & Testament (LWT)** on unexpected disconnect. |
| `qflow/{branchCode}/device/{deviceUid}/heartbeat` | Device -> BE | `0` | No | Periodic telemetry every 30 seconds (`rssi`, `uptime_sec`, `free_heap`, `fw_version`). |

### Sample MQTT Payloads

**1. Counter Display (`.../counter/C2/display`):**
```json
{
  "counter_code": "C2",
  "ticket_number": "B-015",
  "status": "CALLED",
  "priority": "PRIORITY",
  "blink": true,
  "updated_at": "2026-11-28T08:15:32+07:00"
}
```

**2. Counter Physical Button (`.../counter/C2/command`):**
```json
{
  "device_uid": "esp32-c2-01",
  "event_id": "btn-000142",
  "action": "CALL_NEXT",
  "ts": 1795828532
}
```

**3. Kiosk Thermal Printer (`.../kiosk/kiosk-01/print`):**
```json
{
  "ticket_number": "B-015",
  "service_name": "Poli Umum",
  "priority": "PRIORITY",
  "qr_url": "https://qflow.example.com/track/jrn_8f2k9a1x",
  "eta_minutes": 12,
  "issued_at": "2026-11-28T08:09:11+07:00"
}
```

**4. MQTT Security:**
- Each device has `username` = `device_uid` and `password` = secret token hashed in the database & Mosquitto password file (`mosquitto_passwd` or HTTP/Go auth plugin).
- **Mosquitto ACL:** Devices may only *publish* to their own `command`/`button`/`status`/`heartbeat` topics and only *subscribe* to their own `display`/`print` topics.
- For production environments, enable **MQTT over TLS (port 8883)**.

### Go IoT Simulator (`cmd/iot-sim`)
A Go-based CLI simulator (`eclipse/paho.mqtt.golang`) allowing developers and portfolio reviewers to test full IoT integration without physical hardware:
- **Multi-Node Mode:** Runs 3 virtual counters (`C1`, `C2`, `C3`) and 1 virtual kiosk printer (`kiosk-sim-01`) simultaneously.
- **Interactive Terminal Mode:** Renders a *real-time* text panel of each counter's number, accepts keyboard input (`1` = Call Next Counter 1, `r1` = Recall Counter 1, `k` = Press Kiosk physical button), and prints an ASCII receipt + QR Code preview in the terminal when `.../print` events arrive.
- **LWT & Heartbeat Simulation:** Sends periodic heartbeats every 30s and supports an abrupt (*ungraceful*) `disconnect` command to demonstrate the broker LWT mechanism flipping the device status to `OFFLINE` on the admin dashboard.

### ESP32 Hardware & Firmware Blueprint (PlatformIO)
- **Components:**
  - MCU: `ESP32 DevKit V1` (built-in Wi-Fi, TLS & `PubSubClient` / `AsyncMqttClient` support).
  - Display: `OLED 0.96" I2C (SSD1306)` or `MAX7219 8-Digit 7-Segment / Dot Matrix`.
  - Input: 3x *Tactile Push Buttons* (`CALL_NEXT`, `RECALL`, `SKIP`) with *internal pull-up* (`INPUT_PULLUP`) and 50ms *software debounce*.
  - Feedback: 1x *Active Buzzer* + 1x MQTT connection indicator LED.
- **Base Pin Mapping (Reference):**
  - `GPIO 21 (SDA)` & `GPIO 22 (SCL)` -> OLED SSD1306
  - `GPIO 12`, `GPIO 13`, `GPIO 14` -> `CALL_NEXT`, `RECALL`, `SKIP` buttons (active LOW to GND)
  - `GPIO 27` -> Buzzer (short beep when a new ticket is called)
  - `GPIO 2` -> Built-in LED (blinks slowly while *reconnecting*, solid when MQTT *connected*)
- **Firmware Lifecycle:**
  1. Connect Wi-Fi -> Sync NTP time (for TLS validation & timestamps).
  2. Connect MQTT with `LWT` targeting `.../status` (`OFFLINE`, QoS 1, Retained).
  3. Once connected, publish `ONLINE` to `.../status` (Retained) and subscribe to `.../display`.
  4. Non-blocking main loop: read debounced buttons -> send `command` JSON with incremental `event_id` -> send `heartbeat` every 30 seconds.

---

## 7. Frontend Architecture (SvelteKit / Svelte 5)

### Route Group Separation
- `src/routes/(kiosk)/kiosk/[branchCode]/+page.svelte`: Clean layout without admin navigation, supports *fullscreen API*.
- `src/routes/(display)/display/[branchCode]/+page.svelte`: Responsive 16:9 TV layout (active counter grid + waiting list sidebar + bottom ticker).
- `src/routes/(staff)/staff/counter/+page.svelte`: Protected by `counter_staff` auth guard; uses Svelte 5 `$state` for counter status, `WAITING` list, `HOLD` list, and `Transfer` modal.
- `src/routes/(admin)/admin/...`: Metrics dashboard, master data CRUD, IoT device monitor.
- `src/routes/(public)/track/[token]/+page.svelte`: Lightweight mobile-first page for patients.

### Audio & Text-to-Speech (TTS) Engine on TV Display
Modern browsers block automatic audio playback prior to user interaction (*Autoplay Policy*):
- The `/display/[branchCode]` screen provides an initial **"Aktifkan Layar & Suara"** (Activate Screen & Sound) button (1 click when the TV is turned on by morning staff).
- **Audio Announcement Queue:** If two counters press `Call Next` within 1 second of each other, events are queued into a client-side audio *FIFO Queue* so announcements never overlap:
  1. Play a short chime audio file (`/audio/dingdong.mp3`).
  2. Invoke `window.speechSynthesis` with language `id-ID`: *"Nomor antrean B kosong satu lima, silakan menuju ke Loket dua"*.
  3. Proceed to the next audio queue item after the `onend` event fires.

---

## 8. Observability, Security, Testing & Deployment

- **Structured Logging:** Uses `log/slog` (JSON format in production) including `request_id`, `branch_id`, `user_id`, and `latency_ms`.
- **Prometheus Metrics (`/metrics`):**
  - `qflow_http_requests_total` & `qflow_http_request_duration_seconds`
  - `qflow_ws_active_connections` (per `branch_id`)
  - `qflow_tickets_issued_total` & `qflow_ticket_wait_seconds` (histogram)
  - `qflow_mqtt_messages_total` & `qflow_iot_devices_online`
- **Health Checks:**
  - `GET /healthz`: Go process liveness probe.
  - `GET /readyz`: Readiness probe checking active connections to PostgreSQL, Redis, and the MQTT Broker.
- **Rate Limiting (Redis Sliding Window / Fixed Window):**
  - `POST /kiosk/*/tickets`: Max 30 req/minute per IP/Device to prevent abuse.
  - `GET /public/track/*`: Max 60 req/minute per IP.
- **Testing Strategy & SLO Targets:**
  1. **Unit Tests:** Priority anti-starvation logic, state transition validation, ETA calculation.
  2. **Concurrency Race Tests (`go test -race`):** Simulate 20 goroutines calling `IssueTicket` and 10 goroutines calling `CallNextTicket` in parallel on PostgreSQL (`testcontainers-go`) to prove 0 duplicate numbers and 0 *double-calls*.
  3. **Load Test (`k6`):** Simulate 200 active WebSocket connections + 50 req/sec REST traffic. **SLO Targets:** p95 REST latency `< 100 ms`, p95 WebSocket event propagation `< 150 ms`.
- **Graceful Shutdown:** Upon receiving `SIGINT`/`SIGTERM`, the backend drains the HTTP server (waiting for active requests up to 10 seconds), sends *close frames* to all WebSocket clients, cleanly disconnects MQTT, and closes Redis and PostgreSQL pools.
