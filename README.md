# QFlow — Real-Time Queue & Smart Ticketing System

**QFlow** is a real-time smart queue management and ticketing system designed for public services and healthcare facilities (Hospitals, Clinics, Community Health Centers, Banks, and Public Service Agencies) with support for **multi-branch**, **multi-stage patient journeys**, **anti-starvation priority queues**, **WebSocket real-time displays**, and **IoT device integration via MQTT**.

This project is built as an industry-standard production system and flagship portfolio project demonstrating integrated **Backend Engineering**, **Fullstack Development**, and **IoT Integration** capabilities.

---

## Why Is QFlow Technically Interesting?

1. **Backend Engineering (Concurrency & Consistency):**
   - Prevents *race conditions* when multiple counters call tickets concurrently using PostgreSQL row-level locking (`SELECT ... FOR UPDATE SKIP LOCKED`).
   - Atomic daily ticket numbering per branch and service that resets automatically at midnight according to the branch timezone.
   - *Priority Queue* algorithm with an *anti-starvation* mechanism (*Weighted Fair Queuing* 2 Priority : 1 Regular) so regular queues keep moving even when many priority patients arrive.
   - *Multi-Stage Transfer* workflow within a single *Patient Journey* (e.g., **Registration -> General Clinic -> Pharmacy -> Cashier**) using a single tracking QR Code.
   - Horizontal WebSocket scalability via **Gorilla WebSocket** + **Redis Pub/Sub**.

2. **Fullstack Engineering (5 Interfaces in 1 Ecosystem):**
   - **Kiosk Touch UI:** Self-service touchscreen for printing tickets and QR Codes.
   - **TV Lobby Display:** Fullscreen waiting room board with automated voice announcements (Web Speech API `id-ID` + *audio chime queue*).
   - **Staff Counter Dashboard:** Counter officer workstation (*Call Next, Recall, Serve, Hold, Resume, Skip, Requeue, Transfer*).
   - **Public Mobile QR Tracker:** Live queue tracking on visitors' phones via QR Code without installing an app.
   - **Admin & Analytics Portal:** Management of branches, services, counters, IoT devices, and SLA/wait-time reports.

3. **IoT Engineering (MQTT & Embedded Blueprint):**
   - Bidirectional communication between the server and counter/kiosk hardware (OLED/7-Segment displays, physical *Next/Recall/Skip* buttons, ESC/POS thermal printers) using **MQTT**.
   - Leverages key MQTT features: **Retained Messages** for automatic display recovery after power loss/restart, and **Last Will & Testament (LWT)** for instant *offline* device detection.
   - Includes a **Go IoT Simulator (`cmd/iot-sim`)** so the entire IoT flow can be run and demonstrated without physical hardware, plus an **ESP32 firmware blueprint (PlatformIO)**.

---

## Tech Stack Summary

| Layer | Technology | Rationale |
| :--- | :--- | :--- |
| **Backend API & Engine** | **Go + Gin** | High performance, lightweight *goroutines* for thousands of concurrent connections, single binary for easy deployment. |
| **ORM & Migration** | **GORM + `golang-migrate`** | Productivity for standard queries with GORM, while keeping the database schema strictly controlled via explicit SQL migrations (never `AutoMigrate` in production). |
| **Real-Time Web** | **Gorilla WebSocket** | Mature Go WebSocket implementation with full control over the *Hub/Room pattern*, *ping/pong heartbeats*, and *write deadlines*. |
| **Primary Database** | **PostgreSQL** | Guarantees ACID consistency, supports *row-level locking* (`SKIP LOCKED`), `TIMESTAMPTZ`, `UUID`, and `JSONB` types. |
| **Pub/Sub & Cache** | **Redis** | Cross-instance broadcast synchronization (Pub/Sub), *short-lived WS tickets*, *idempotency deduplication*, and *rate limiting*. |
| **IoT Message Broker** | **MQTT (Eclipse Mosquitto)** | Lightweight protocol for microcontrollers (ESP32) supporting *Retained Messages* & *LWT*. Far more purpose-built and resource-efficient than Apache Kafka, which targets *high-throughput log streaming*. |
| **Frontend** | **SvelteKit (Svelte 5)** | Lightweight, *fine-grained* reactivity with Svelte 5 Runes (`$state`, `$derived`), and clean *route group* separation for 5 distinct interfaces. |
| **IoT & Simulator** | **Go (`eclipse/paho.mqtt.golang`) + ESP32 (PlatformIO)** | CLI simulator for local/CI testing without hardware, alongside a C++ firmware blueprint for real devices. |

---

## High-Level Architecture

```mermaid
flowchart TB
    subgraph Clients["Frontend Apps (SvelteKit / Svelte 5)"]
        Kiosk["Kiosk Touch UI"]
        Display["TV Lobby Display + TTS"]
        Staff["Staff Counter Dashboard"]
        Tracker["Mobile QR Tracker"]
        Admin["Admin & Analytics Portal"]
    end

    subgraph IoT["IoT Layer (MQTT Clients)"]
        Sim["Go IoT Simulator (cmd/iot-sim)"]
        ESP["ESP32 Counter Display & Physical Buttons"]
        Printer["Thermal Printer ESC/POS"]
    end

    subgraph Backend["Go Backend Cluster (Gin + Gorilla WS)"]
        API["REST API & Auth Middleware"]
        QueueSvc["Core Queue & Journey Engine"]
        WSHub["Gorilla WebSocket Hub (Room-based)"]
        MQTTBridge["MQTT Bridge Service"]
    end

    subgraph Infra["Data & Messaging Infrastructure"]
        PG[("PostgreSQL (ACID + SKIP LOCKED)")]
        Redis[("Redis (WS Pub/Sub, Cache, Rate Limit)")]
        Broker["MQTT Broker (Eclipse Mosquitto)"]
    end

    Kiosk & Staff & Admin -->|"HTTPS REST"| API
    Tracker -->|"HTTPS REST + WS"| API
    Clients <-->|"WSS (Gorilla WebSocket)"| WSHub

    API --> QueueSvc
    QueueSvc --> PG
    QueueSvc --> Redis
    WSHub <-->|"Pub/Sub per Branch"| Redis
    QueueSvc -->|"Broadcast Events"| WSHub
    QueueSvc <-->|"Command & Display Sync"| MQTTBridge

    MQTTBridge <-->|"TCP/TLS MQTT"| Broker
    Broker <-->|"MQTT QoS 1 + LWT"| Sim
    Broker <-->|"MQTT QoS 1 + LWT"| ESP
    Broker -->|"Print Payload"| Printer
```

---

## Documentation Index

All business designs, technical specifications, and execution plans are organized in the following documents:

1. [**Document 01 — Business Requirements & Flows**](docs/01-business-requirements-and-flows.md)
   - *Multi-Branch* organizational hierarchy and RBAC matrix.
   - Ticket lifecycle *State Machine* (`WAITING` through `COMPLETED` / `TRANSFERRED` / `SKIPPED`).
   - Detailed business rules (`BR-01` to `BR-07`): daily numbering, *Priority Anti-Starvation*, *recall* limits, *hold/resume*, *multi-stage transfer*, and ETA formula.
   - End-to-end flow diagrams (*Sequence Diagrams*) and summary of the 5 user interfaces.

2. [**Document 02 — System Architecture & Technical Specification**](docs/02-system-architecture-and-tech-spec.md)
   - *Architecture Decision Records* (ADR) for choosing MQTT+Redis, Gorilla WS, and GORM+`golang-migrate`.
   - Monorepo folder structure and Go *Clean Architecture*.
   - Full ERD & specifications for 10 PostgreSQL tables + *concurrency* pattern snippets (`SKIP LOCKED`, *atomic sequence*, *idempotency*).
   - Complete REST API contracts, *short-lived WS ticket* flow, *Gorilla WebSocket Hub* protocol, and JSON *event* catalog.
   - MQTT topic specifications, Go IoT Simulator architecture, and ESP32 hardware/firmware *blueprint*.
   - SvelteKit frontend strategy, observability, security, and testing (`go test -race`, `k6`).

3. [**Document 03 — Sprint Roadmap (6 Weeks)**](docs/03-sprint-roadmap.md)
   - 6 weekly Sprint execution plan (tailored for a *solo developer*) from infrastructure *bootstrap* to *load testing* and portfolio launch.
   - Structured hierarchy: **Sprint -> Epic -> User Story (with Acceptance Criteria) -> Sub-task**.

---

## Monorepo Structure

```text
qflow-ticketing/
├── README.md
├── AGENTS.md                        # Engineering guidelines & QFlow domain rules
├── Makefile                         # Targets: up, up-all, down, migrate-up/down, seed, test, lint, run-iot-sim, load-test, check-all
├── docker-compose.yml               # PostgreSQL 16, Redis 7, Eclipse Mosquitto 2, Migrator, Go API, SvelteKit Frontend
├── .env.example
├── docs/
│   ├── 01-business-requirements-and-flows.md
│   ├── 02-system-architecture-and-tech-spec.md
│   ├── 03-sprint-roadmap.md
│   └── openapi.yaml                 # OpenAPI 3.0.3 REST API specification (served at /docs)
├── deploy/
│   ├── mosquitto/
│   │   ├── mosquitto.conf
│   │   └── aclfile
│   ├── prometheus/
│   │   └── prometheus.yml
│   └── k6/
│       └── queue_load_test.js
├── backend/
│   ├── Dockerfile                   # Multi-stage Go builder (api, migrate, seeder) -> Alpine runtime
│   ├── cmd/
│   │   ├── api/                     # Main REST + Gorilla WebSocket + MQTT Bridge server
│   │   ├── migrate/                 # golang-migrate SQL up/down runner
│   │   ├── seeder/                  # CLI to seed multi-branch demo data & accounts
│   │   └── iot-sim/                 # CLI IoT Simulator (3 virtual counters + kiosk ESC/POS printer)
│   ├── internal/
│   │   ├── config/
│   │   ├── domain/                  # Entities, state enums, guard matrix, domain errors
│   │   ├── repository/              # Postgres (GORM + row locking) & Redis (WS ticket, idem, ETA, rate limit, dedup)
│   │   ├── service/                 # Business logic: queue, journey, ETA, auth, device auth, analytics
│   │   ├── handler/                 # Gin HTTP handlers, DTO validation, /docs OpenAPI UI
│   │   ├── middleware/              # JWT Auth, Device Token, RBAC, Branch Scope, Rate Limit, Idempotency, slog
│   │   ├── metrics/                 # Prometheus collectors
│   │   ├── ws/                      # Gorilla WebSocket Hub, Client, Room, Redis Pub/Sub
│   │   └── mqtt/                    # Paho MQTT client, topic router, LWT handler
│   └── migrations/                  # SQL up/down migrations (golang-migrate)
├── frontend/
│   ├── Dockerfile                   # Multi-stage Node SvelteKit (@sveltejs/adapter-node)
│   └── src/
│       ├── lib/
│       │   ├── api/                 # Typed fetch client + JWT auto-refresh on HTTP 401
│       │   ├── ws/                  # WebSocket client + exponential backoff + SNAPSHOT_SYNC
│       │   ├── stores/              # Svelte 5 runes reactive stores
│       │   └── audio/               # Queue chime + Web Speech API TTS (id-ID)
│       └── routes/
│           ├── (kiosk)/             # Ticket printing touchscreen
│           ├── (display)/           # Fullscreen waiting room TV
│           ├── (staff)/             # Counter staff workstation
│           ├── (admin)/             # Admin portal, IoT management & analytics
│           └── (public)/            # Visitor mobile QR tracker
└── iot/
    └── esp32-counter-node/          # PlatformIO firmware blueprint + SSD1306 OLED pinout schematic
```

---

## Quick Start (1-Command Docker Compose)

Start all core services (`PostgreSQL 16`, `Redis 7`, `Mosquitto 2`, `migrator + seeder`, `Go API :8080`, and `SvelteKit Frontend :3000`) with one command:

```bash
cp .env.example .env
docker compose up -d --build
```

Verify service readiness:

```bash
docker compose ps
curl -s http://localhost:8080/readyz
```

For separate local development (infra only in Docker, backend/frontend run manually):

```bash
make up          # Start postgres, redis, mosquitto
make migrate-up  # Apply SQL migrations
make seed        # Seed demo data: 2 branches, services, counters, accounts, & devices
make run-api     # Run Go backend (:8080)
make check-all   # Run go test -race, golangci-lint, svelte-check, vite build
```

---

## 5 Web Interfaces & Access URLs

| Interface | Local URL (Docker / Dev) | Purpose & Key Features |
| :--- | :--- | :--- |
| **Main Portal** | `http://localhost:3000/` | Quick links to Kiosk, TV Display, Staff Console, Admin Portal, and Login. |
| **Kiosk Ticketing** | `http://localhost:3000/kiosk/RS-PUSAT` | Print service tickets (Regular/Priority/Emergency), operating hours protection, QR receipt modal (auto-resets in 8 seconds). |
| **Waiting Room TV Display** | `http://localhost:3000/display/RS-PUSAT` | Scroll-free 16:9 screen, **"Aktifkan Layar & Suara"** (Activate Screen & Sound) button + FIFO *chime* & Web Speech API (`id-ID`). |
| **Staff Counter Console** | `http://localhost:3000/staff/counter` | Counter staff login; *Call Next*, *Recall*, *Start Serve*, *Hold/Resume*, *Skip/Requeue*, *Transfer*, *Complete*. |
| **Admin Portal & Analytics** | `http://localhost:3000/admin` | Admin login; SLA dashboard (`Wait`/`Service` averages), throughput, *live* IoT device status, master CRUD, CSV export. |
| **Public QR Tracker** | `http://localhost:3000/track/<tracking_token>` | Track *multi-stage patient journeys* in *real-time* via WebSocket without logging in. |

---

## Demo Accounts & Device Tokens (Seeder)

Default data from `backend/cmd/seeder`:

| Username | Password | Role | Branch |
| :--- | :--- | :--- | :--- |
| `superadmin` | `SuperAdmin123!` | `super_admin` | All Branches (`RS-PUSAT`, `RS-SELATAN`) |
| `admin_pusat` | `Password123!` | `branch_admin` | `RS-PUSAT` |
| `staff_pusat_1`, `staff_pusat_2` | `Password123!` | `counter_staff` | `RS-PUSAT` |
| `admin_selatan` | `Password123!` | `branch_admin` | `RS-SELATAN` |
| `staff_selatan_1` | `Password123!` | `counter_staff` | `RS-SELATAN` |

**Web Device Tokens (`X-Device-Token`):**
- Kiosk RS Pusat: `kiosk-pusat-01:dev-secret-123`
- Display RS Pusat: `display-pusat-01:dev-secret-123`
- Kiosk RS Selatan: `kiosk-selatan-01:dev-secret-123`
- Display RS Selatan: `display-selatan-01:dev-secret-123`

---

## IoT Simulator & ESP32 Blueprint Testing Guide

Run the interactive MQTT simulator for 3 virtual counters (`C1`, `C2`, `C3`) and 1 Kiosk thermal printer (`kiosk-sim-01`):

```bash
make run-iot-sim
```

This simulator demonstrates:
- Subscribing to the retained counter display *topic* (`qflow/{branchCode}/counter/{counterCode}/display`) and Kiosk ESC/POS printer payload.
- Publishing physical counter button commands (`CALL_NEXT`, `RECALL`, `SKIP`) and Kiosk button presses.
- Simulating *duplicate button presses* to verify backend Redis `event_id` deduplication (`15s` TTL).
- Simulating an *ungraceful disconnect* to trigger the **MQTT Last Will & Testament (LWT)** (`OFFLINE`) message, automatically updating device status & Admin WebSocket.

ESP32 hardware schematics and PlatformIO code are available in [`iot/esp32-counter-node/`](iot/esp32-counter-node/).

---

## Observability & API Documentation

- **Liveness & Readiness Probes:** `GET http://localhost:8080/healthz` & `GET http://localhost:8080/readyz` (checks PostgreSQL, Redis, and MQTT Broker).
- **Prometheus Metrics:** `GET http://localhost:8080/metrics` (exposes `qflow_http_requests_total`, `qflow_http_request_duration_seconds`, `qflow_ws_active_connections`, `qflow_tickets_issued_total`, `qflow_ticket_wait_seconds`, `qflow_mqtt_messages_total`, `qflow_iot_devices_online`). Scrape configuration is available in [`deploy/prometheus/prometheus.yml`](deploy/prometheus/prometheus.yml).
- **OpenAPI 3.0.3 & Swagger UI:** `http://localhost:8080/docs` and `http://localhost:8080/docs/openapi.yaml`.

---

## Load Testing Results (`k6`) & PostgreSQL Indexes

### Load Test (`make load-test` — `deploy/k6/queue_load_test.js`)
Mixed scenario running for **2 minutes** in parallel against the Docker stack (`http://localhost:8080`): **200 WebSocket VUs** (`wsSubscriber`) + **constant 50 req/s HTTP** (`restWorkload` hitting kiosk menu, display snapshot, counters, and analytics summary endpoints).

| Metric | SLO Target | Measured Result | Status |
| :--- | :--- | :--- | :--- |
| `http_req_duration` | `p(95) < 100ms` | `avg=6.39ms`, `med=5.3ms`, `p(90)=6.77ms`, **`p(95)=7.3ms`** | Pass |
| `http_req_failed` | `rate == 0%` | **`0.00%`** (`0 / 7811` requests) | Pass |
| `ws_propagation_ms` | `p(95) < 150ms` | `avg=5.83ms`, `med=6ms`, `p(90)=7ms`, **`p(95)=8ms`** | Pass |
| `checks_succeeded` | `100%` | **`100.00%`** (`9498 / 9498` checks) | Pass |
| `ws_snapshot_synced` | Full synchronization | `1810 / 1810` WebSocket sessions | Pass |

### Critical Index Query Plans (`EXPLAIN ANALYZE` on PostgreSQL 16)
- `idx_tickets_call_next` (selecting priority `WAITING` queue per service): `Index Scan using idx_tickets_call_next on tickets`, **Execution Time `0.126 ms`** (`Planning Time: 2.198 ms`).
- `idx_tickets_analytics` (aggregating daily SLA metrics per branch): `Index Scan using idx_tickets_analytics on tickets`, **Execution Time `0.082 ms`** (`Planning Time: 0.285 ms`).
