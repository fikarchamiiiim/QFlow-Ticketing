# Document 03 — Sprint Roadmap (QFlow)

This roadmap is structured into **6 Weekly Sprints (1 week per sprint)**, optimized for a *solo developer* looking to build a production-quality system ready to showcase as a flagship portfolio project.

The planning structure follows the hierarchy: **Sprint -> Epic -> User Story (with Acceptance Criteria) -> Sub-task**.

---

## Timeline Summary & Demo Targets

| Sprint | Duration | Primary Focus | End-of-Sprint Demo Target |
| :--- | :--- | :--- | :--- |
| **Sprint 1** | Week 1 | Monorepo Foundation, Docker Infra, RBAC Auth & Master Data | Admin login, manage branches/services/counters via API & cleanly migrated DB. |
| **Sprint 2** | Week 2 | Core Queue Engine, Concurrency Locking & Patient Journey | Atomic ticket issuance, race-free Call Next, Priority 2:1, Hold, Skip, cross-clinic Transfer passing `go test -race`. |
| **Sprint 3** | Week 3 | Real-Time WebSocket Engine (Gorilla + Redis Pub/Sub) | 2 Go API instances connected to Redis; ticket call events reach WS clients in <150ms. |
| **Sprint 4** | Week 4 | SvelteKit Frontend (Kiosk, TV Display + TTS, Staff, QR Tracker) | Full browser flow demo: take ticket at Kiosk -> call at Staff -> announce on TV -> track on phone via QR. |
| **Sprint 5** | Week 5 | IoT Integration (MQTT Bridge, Go IoT Simulator & ESP32 Blueprint) | Simulator/ESP32 buttons call tickets & virtual screen displays number + ESC/POS receipt printed via MQTT. |
| **Sprint 6** | Week 6 | Admin Analytics, Observability, `k6` Load Test & Portfolio Launch | SLA chart dashboard, Prometheus metrics, `k6` load test report, and 1-command `docker-compose up` demo-ready. |

### Global Definition of Done (DoD)
A *Story* is considered complete only when:
1. Code is cleanly implemented and passes `golangci-lint` / `svelte-check`.
2. Relevant unit / integration tests are written and pass without errors (`go test -race ./...`).
3. Database migrations (if any) have tested `up.sql` and `down.sql` files.
4. API/Event contracts are documented and verified manually and automatically.

---

## Sprint 1 (Week 1): Foundation, Infrastructure, Auth & Master Data

**Sprint Goal:** Set up a deterministic local development environment along with the multi-branch authentication and master data foundation.

### Epic 1.1: Monorepo Bootstrap & Local Dev Infrastructure
- **Story 1.1.1 — Local Monorepo Structure & Docker Compose Setup**
  - *As a developer, I want to start PostgreSQL, Redis, and Eclipse Mosquitto with a single command so development is fast and consistent.*
  - **Acceptance Criteria:**
    - `docker-compose up -d` starts PostgreSQL 16, Redis 7, and Mosquitto 2 with *healthy* status.
    - `Makefile` provides `up`, `down`, `migrate-up`, `migrate-down`, `test`, `lint`, `seed` targets.
  - **Sub-tasks:**
    - [ ] Initialize `/backend`, `/frontend`, `/iot`, `/deploy`, `/docs` folder structure.
    - [ ] Create `docker-compose.yml` and `.env.example` with port & persistent volume configs.
    - [ ] Create base configuration `deploy/mosquitto/mosquitto.conf` and `aclfile`.
    - [ ] Set up initial GitHub Actions CI (Go test + build check + Svelte check).

- **Story 1.1.2 — Go Service Skeleton & SQL Migration Pipeline Setup**
  - *As a developer, I want a Go Clean Architecture structure and explicit SQL migrations so the database schema stays tightly controlled.*
  - **Acceptance Criteria:**
    - Gin server responds to `GET /healthz` and `GET /readyz` (checking PG & Redis connections).
    - `make migrate-up` and `make migrate-down` run cleanly without errors.
  - **Sub-tasks:**
    - [ ] Initialize `go.mod` with `gin`, `gorm`, `golang-migrate`, `go-redis`, `godotenv`/`envconfig`.
    - [ ] Write `000001_init_schema.up.sql` and `.down.sql` for the 10 core tables and performance indexes.
    - [ ] Implement config loader, `log/slog` logger, and *graceful shutdown* in `cmd/api/main.go`.

### Epic 1.2: Authentication & Multi-Branch RBAC
- **Story 1.2.1 — JWT Login & Refresh Token System**
  - *As a user (admin/staff), I want to log in securely and stay authenticated without vulnerably storing sensitive tokens in localStorage.*
  - **Acceptance Criteria:**
    - `POST /api/v1/auth/login` verifies bcrypt/argon2id hashes and returns an Access Token (15 minutes) + Refresh Token in an `HttpOnly` cookie.
    - `POST /api/v1/auth/refresh` issues a new Access Token; `logout` revokes the token in Redis.
  - **Sub-tasks:**
    - [ ] Create `UserRepository` and `AuthService` (password hashing, JWT signing/parsing).
    - [ ] Create handlers for `login`, `refresh`, `logout`, and `/auth/me`.
    - [ ] Write unit tests for wrong password, expired token, and revoked token scenarios.

- **Story 1.2.2 — RBAC Middleware & Branch Isolation (`Branch Scope`)**
  - *As a system, I must ensure `branch_admin` and `counter_staff` can only access data belonging to their own branch.*
  - **Acceptance Criteria:**
    - Requests from Branch A's `branch_admin` to Branch B resources are rejected with `403 FORBIDDEN`.
    - `super_admin` can access all branches.
  - **Sub-tasks:**
    - [ ] Implement `AuthMiddleware()`, `RequireRoles(...)`, and `BranchScopeMiddleware()`.
    - [ ] Implement `DeviceTokenMiddleware()` for Kiosk and TV Display screen authentication.

### Epic 1.3: Master Data — Branches, Services & Counters
- **Story 1.3.1 — Branch, Service/Clinic CRUD & Operating Hours Configuration**
  - *As an admin, I want to manage branches and services along with their letter prefixes and operating hours.*
  - **Acceptance Criteria:**
    - Validation rejects duplicate `prefix` within the same branch and rejects `close_time <= open_time`.
    - `timezone`, `max_recall`, and `priority_ratio_limit` settings are persisted and read accurately.
  - **Sub-tasks:**
    - [ ] Implement `branches` & `services` repositories, services, and handlers.
    - [ ] Write unit tests for input validation and prefix uniqueness per branch.

- **Story 1.3.2 — Counter Management & Service Mapping (`counter_services`)**
  - *As a branch admin, I want to create counters and configure which services each counter serves.*
  - **Acceptance Criteria:**
    - One counter can be assigned to 1 or multiple `service_id`s.
    - Staff can toggle counter status (`OPEN`, `PAUSED`, `CLOSED`).
  - **Sub-tasks:**
    - [ ] Implement `CounterRepository`, `CounterService`, and `counters` & `users` endpoints.
    - [ ] Create `cmd/seeder` to seed 2 demo branches (*RS Sehat Pusat* & *RS Sehat Selatan*), services (*Registration, General Clinic, Dental Clinic, Pharmacy*), counters, and demo accounts.

---

## Sprint 2 (Week 2): Core Queue Engine, Priority, Concurrency & Patient Journey

**Sprint Goal:** Build the core queue engine immune to *race conditions* and supporting all hospital/public service scenarios.

### Epic 2.1: Atomic Ticket Issuance & Daily Sequence Engine
- **Story 2.1.1 — Ticket Issuance with Atomic Daily Numbering & Idempotency**
  - *As a visitor (via Kiosk), I want to receive a guaranteed unique queue number that automatically resets to 001 every day.*
  - **Acceptance Criteria:**
    - `{prefix}-{001}` numbers never duplicate even when 50 requests arrive concurrently.
    - Resubmitting with the same `Idempotency-Key` within 60 seconds returns the same ticket without creating a new row.
    - Requests outside branch `open_time`–`close_time` are rejected with `422 SERVICE_CLOSED`.
  - **Sub-tasks:**
    - [ ] Implement `NextSequenceAtomic` using `INSERT ... ON CONFLICT DO UPDATE ... RETURNING` in PostgreSQL.
    - [ ] Create a cryptographically secure `tracking_token` generator for `ticket_journeys`.
    - [ ] Implement Redis-backed `Idempotency` middleware/helper.
    - [ ] Create `GET /kiosk/:branchCode/menu` and `POST /kiosk/:branchCode/tickets` endpoints.

### Epic 2.2: Priority Queue & Full Ticket State Machine
- **Story 2.2.1 — Atomic `Call Next` with `SKIP LOCKED` & Anti-Starvation (2:1)**
  - *As a counter staff member, I want to call the next queue without colliding with other counters while keeping priority and regular patients fairly balanced.*
  - **Acceptance Criteria:**
    - 10 counters calling `call-next` in parallel never receive the same ticket.
    - Call order prioritizes `EMERGENCY`, then applies a 2 `PRIORITY` : 1 `REGULAR` ratio (with *fallback* if either bucket is empty).
    - If a counter still holds a `CALLED`/`SERVING` ticket, the request is rejected with `409 COUNTER_BUSY`.
  - **Sub-tasks:**
    - [ ] Implement priority selection logic and `priority_streak` updates inside the `ticket_sequences` transaction.
    - [ ] Implement `SELECT ... FOR UPDATE SKIP LOCKED LIMIT 1` query via GORM clauses.
    - [ ] Create `POST /counters/:counterId/call-next` endpoint.

- **Story 2.2.2 — Full Lifecycle Actions (`Recall`, `Serve`, `Hold`, `Resume`, `Skip`, `Requeue`, `Complete`)**
  - *As a counter staff member, I need full control over every visitor situation on the ground.*
  - **Acceptance Criteria:**
    - `Recall` is rejected if `recall_count >= branch.max_recall` or still in cooldown.
    - `Hold` frees the counter so staff can call another ticket while the patient completes paperwork.
    - `Resume` returns a `HOLD` ticket to `SERVING` when the counter is idle.
    - `Requeue` is only allowed on the same day and within `requeue_grace_minutes`.
    - Invalid transitions are rejected with `409 INVALID_STATE_TRANSITION`.
  - **Sub-tasks:**
    - [ ] Implement the *state transition guard matrix* in the `domain` layer.
    - [ ] Implement all service methods & handlers (`recall`, `serve`, `hold`, `resume`, `skip`, `requeue`, `complete`, `cancel`).
    - [ ] Write *table-driven unit tests* for every valid and invalid transition combination.

### Epic 2.3: Multi-Stage Transfer (Patient Journey), ETA & Audit Log
- **Story 2.3.1 — Cross-Service Transfer Within 1 Patient Journey**
  - *As a doctor/registration officer, I want to transfer patients to a clinic or pharmacy without losing their original QR tracking.*
  - **Acceptance Criteria:**
    - `POST /tickets/:id/transfer` marks the current ticket `TRANSFERRED` and issues a new ticket in `target_service_id` with the same `journey_id`.
    - `GET /public/track/:trackingToken` returns the entire chronological sequence of patient journey stages.
  - **Sub-tasks:**
    - [ ] Implement `TransferTicket` transaction (update old ticket + atomic sequence on target service + insert new ticket).
    - [ ] Implement `GET /public/track/:trackingToken` endpoint.

- **Story 2.3.2 — Estimated Wait Time (ETA) Calculator & Audit Trail**
  - *As a visitor, I want to see a realistic estimated wait time.*
  - **Acceptance Criteria:**
    - ETA is calculated from the average of the last 20 completed tickets divided by the number of `OPEN` counters (falling back to `service.avg_service_seconds`).
    - Every ticket status change is recorded in `ticket_events` within the same transaction.
  - **Sub-tasks:**
    - [ ] Implement `ETACalculator` with short-lived Redis caching (10-second TTL) to avoid DB load.
    - [ ] Ensure all ticket mutation methods write `ticket_events` rows.
    - [ ] Write concurrency integration tests using `testcontainers-go` and run with `go test -race`.

---

## Sprint 3 (Week 3): Real-Time WebSocket Engine (Gorilla + Redis Pub/Sub)

**Sprint Goal:** Build a secure, branch/room-isolated, horizontally scalable *real-time* communication infrastructure.

### Epic 3.1: Gorilla WebSocket Hub, Room Manager & Auth Ticket
- **Story 3.1.1 — Gorilla WebSocket Hub & Read/Write Pump Implementation**
  - *As a system, I want to manage hundreds of WebSocket connections stably without goroutine leaks.*
  - **Acceptance Criteria:**
    - Supports `Ping/Pong` heartbeats (`54s`/`60s`), `WriteWait` `10s`, and automatic eviction of *slow consumers* whose channel buffer is full.
    - Separate rooms for `display`, `staff`, `counter:{id}`, and `journey:{token}`.
  - **Sub-tasks:**
    - [ ] Implement `ws.Hub`, `ws.Client`, `readPump()`, and `writePump()` with `github.com/gorilla/websocket`.
    - [ ] Implement a `sync.RWMutex`-protected room registry free of *data races*.

- **Story 3.1.2 — Short-Lived WebSocket Auth Ticket & Initial `SNAPSHOT_SYNC`**
  - *As the security team, I want WS authentication to avoid placing JWTs in URLs and ensure clients sync immediately upon connecting.*
  - **Acceptance Criteria:**
    - `POST /api/v1/ws/ticket` generates a random 30-second TTL ticket in Redis; the ticket is immediately invalidated upon use (`GETDEL`).
    - As soon as `GET /ws?ticket=...` is accepted, the server sends a `SNAPSHOT_SYNC` event matching the client's room type.
  - **Sub-tasks:**
    - [ ] Implement `POST /api/v1/ws/ticket` endpoint and room scope validation by role/token.
    - [ ] Implement `SnapshotService` to assemble initial display/staff/journey state.

### Epic 3.2: Redis Pub/Sub Scaling & Event Integration
- **Story 3.2.1 — Event Bus Integration: Queue Service -> Redis Pub/Sub -> WS Hub**
  - *As a system architect, I want event broadcasts to work seamlessly even with more than 1 Go backend instance.*
  - **Acceptance Criteria:**
    - Ticket mutations on Instance A are received by WebSocket clients connected to Instance B in < 150ms.
    - All events use the standard JSON envelope (`event_id`, `type`, `branch_id`, `timestamp`, `version`, `payload`).
  - **Sub-tasks:**
    - [ ] Define event struct contracts in `internal/ws/events.go`.
    - [ ] Implement Redis Pub/Sub subscriber & publisher for `qflow:ws:branch:{branchId}` and `qflow:ws:journey:{token}` channels.
    - [ ] Wire all mutations in `QueueService` and `CounterService` to trigger event broadcasts after DB transaction *commit*.

### Epic 3.3: Concurrency & Real-Time Reliability Testing
- **Story 3.3.1 — Automated Race & Multi-Instance WebSocket Tests**
  - *As a developer, I want to verify there are no data races in the Hub or sync failures during intermittent disconnects.*
  - **Acceptance Criteria:**
    - Simulating 100 WS clients randomly *connecting/disconnecting* while receiving broadcasts passes `go test -race`.
  - **Sub-tasks:**
    - [ ] Write *stress connect/disconnect* and *slow consumer eviction* tests for `ws.Hub`.
    - [ ] Write integration test with 2 Hub instances connected via 1 Redis testcontainer.

---

## Sprint 4 (Week 4): SvelteKit Frontend — Operational Apps

**Sprint Goal:** Build the 4 primary operational interfaces in SvelteKit (Svelte 5) fully connected to the REST API and Gorilla WebSocket.

### Epic 4.1: SvelteKit Foundation & Real-Time Store
- **Story 4.1.1 — SvelteKit, Tailwind CSS & WebSocket Client Manager Setup**
  - *As a frontend developer, I want a single WebSocket module that automatically reconnects with exponential backoff and resyncs snapshots.*
  - **Acceptance Criteria:**
    - When the server is restarted, the UI automatically requests a new WS ticket, reconnects, and syncs state from `SNAPSHOT_SYNC`.
    - Auth tokens are managed securely and token refresh runs transparently on HTTP `401`.
  - **Sub-tasks:**
    - [ ] Initialize SvelteKit project (TypeScript, Svelte 5, Tailwind CSS).
    - [ ] Create typed API client (`src/lib/api/client.ts`) with auto-refresh interceptor.
    - [ ] Create `WSClient` (`src/lib/ws/socket.svelte.ts`) with reactive connection state (`CONNECTED`, `RECONNECTING`, `DISCONNECTED`).

### Epic 4.2: Kiosk Touch UI & Public Mobile QR Tracker
- **Story 4.2.1 — Touchscreen Kiosk & QR Receipt Preview**
  - *As a visitor, I can easily choose a service and priority category and receive a number + QR Code.*
  - **Acceptance Criteria:**
    - Large touch-friendly buttons displaying queue count & estimated wait time per service.
    - Closed services are automatically *disabled* with operating hours info.
    - Receipt modal shows large ticket number, SVG QR Code, and auto-returns to the main menu in 8 seconds.
  - **Sub-tasks:**
    - [ ] Build `(kiosk)/kiosk/[branchCode]` page and service card components.
    - [ ] Integrate QR Code generator library (client-side SVG) + browser *print view* button as fallback.

- **Story 4.2.2 — Mobile QR Tracker for Visitors**
  - *As a visitor, I want to monitor my turn and cross-clinic transfer progress directly from my phone without refreshing.*
  - **Acceptance Criteria:**
    - `/track/[trackingToken]` page is mobile-responsive, updating queue position and status (`WAITING`, `CALLED`, `SERVING`, `TRANSFERRED`) in *real-time*.
    - When status becomes `CALLED`, display a prominent banner with the target counter name plus vibration/visual alert.
  - **Sub-tasks:**
    - [ ] Build `(public)/track/[token]` page complete with a *journey timeline* component.
    - [ ] Connect to `journey:{token}` WS room and display a *live connection* indicator.

### Epic 4.3: TV Lobby Display Board & Audio TTS Engine
- **Story 4.3.1 — Waiting Room Display Screen & Voice Announcement Queue**
  - *As a visitor in the waiting room, I can clearly see and hear ticket number announcements.*
  - **Acceptance Criteria:**
    - Scroll-free *fullscreen* layout at 1080p; newly called ticket cards blink and move to the main spotlight.
    - Initial "Aktifkan Audio" (Activate Audio) button is present; back-to-back calls enter a sequential voice queue (*chime* + `SpeechSynthesis` `id-ID`) without overlapping.
  - **Sub-tasks:**
    - [ ] Build `src/lib/audio/announcer.ts` (FIFO queue + audio chime + Indonesian `speechSynthesis`).
    - [ ] Build `(display)/display/[branchCode]` page and counter card + upcoming queue list components.

### Epic 4.4: Staff Counter Workstation
- **Story 4.4.1 — Counter Staff Work Dashboard**
  - *As a counter staff member, I want to process queues quickly using buttons or keyboard shortcuts.*
  - **Acceptance Criteria:**
    - Staff can select a counter, toggle `OPEN`/`PAUSED`/`CLOSED`, view `WAITING` & `HOLD` lists, and execute all ticket actions.
    - `Transfer` modal allows selecting target service and priority before confirmation.
    - Service duration timer runs in *real-time* during `SERVING` status.
  - **Sub-tasks:**
    - [ ] Build `/login` page and `(staff)/staff/counter` page.
    - [ ] Implement `ActiveTicketPanel`, `WaitingQueueList`, `HoldList`, and `TransferModal` components.
    - [ ] Add *keyboard shortcuts* (e.g., `Space`/`Enter` for primary actions with safe confirmation).

---

## Sprint 5 (Week 5): IoT Integration (MQTT, Go Simulator & ESP32 Blueprint)

**Sprint Goal:** Connect the web ecosystem with physical hardware via the MQTT broker, CLI simulator, and ESP32 firmware blueprint.

### Epic 5.1: Backend MQTT Bridge & IoT Device Management
- **Story 5.1.1 — Paho MQTT Bridge & Device Status Handler (LWT + Heartbeat)**
  - *As the backend, I must respond to IoT button commands and monitor device health automatically.*
  - **Acceptance Criteria:**
    - When a device disconnects unexpectedly, the LWT `OFFLINE` message immediately updates `iot_devices` and emits `IOT_DEVICE_STATUS` to Admin WebSocket.
    - Button messages sent twice within 2 seconds with the same `event_id` are deduplicated in Redis.
  - **Sub-tasks:**
    - [ ] Implement `internal/mqtt/client.go` with auto-reconnect & subscription handlers.
    - [ ] Implement `CommandHandler` mapping `.../command` messages to `QueueService` (`CALL_NEXT`, `RECALL`, `SKIP`) and `.../button` to `IssueTicket`.
    - [ ] Add hooks in `QueueService` so every counter ticket update publishes a *Retained* payload to `.../counter/{code}/display` and a `.../print` payload when issued from a physical kiosk.

- **Story 5.1.2 — IoT Device Registration API & Mosquitto ACL Security**
  - *As an admin, I can register new IoT devices and restrict which MQTT topics they can access.*
  - **Acceptance Criteria:**
    - `POST /branches/:id/devices` generates `device_uid` and `auth_secret`.
    - Mosquitto ACL file restricts devices to their own `branchCode` and `device_uid` topics.
  - **Sub-tasks:**
    - [ ] Implement `iot_devices` CRUD handlers & secret rotation.
    - [ ] Complete Mosquitto authentication & ACL configuration in `deploy/mosquitto/`.

### Epic 5.2: Go IoT Device Simulator (`cmd/iot-sim`)
- **Story 5.2.1 — CLI Simulator for Counter Display, Physical Buttons & Thermal Printer**
  - *As a portfolio reviewer without ESP32 hardware, I want to run a realistic IoT device simulation purely from the terminal.*
  - **Acceptance Criteria:**
    - Running `go run ./cmd/iot-sim` connects 3 virtual counters and 1 virtual kiosk printer to Mosquitto with LWT and 30-second heartbeats.
    - When staff press `Call Next` in the SvelteKit web app, the active number updates immediately in the simulator terminal.
    - Pressing a virtual button in the simulator terminal calls a ticket on the server and immediately updates the web TV Display.
    - Printing a ticket displays a neat ASCII receipt with QR text in the simulator terminal.
  - **Sub-tasks:**
    - [ ] Build `cmd/iot-sim/main.go` with an interactive CLI interface (lightweight TUI / structured logs).
    - [ ] Add flags to simulate *ungraceful disconnect* (LWT test) and *duplicate button press* (dedup test).

### Epic 5.3: ESP32 Firmware Blueprint & Hardware Documentation
- **Story 5.3.1 — PlatformIO Firmware Skeleton & ESP32 Wiring Guide**
  - *As an IoT engineer, I have compile-ready starter code for ESP32 to swap the simulator for physical hardware.*
  - **Acceptance Criteria:**
    - PlatformIO project is available at `iot/esp32-counter-node/` (`platformio.ini`, `src/main.cpp`, `README.md` pinout wiring).
    - Firmware implements non-blocking Wi-Fi/MQTT reconnect, LWT, 50ms hardware button debounce, SSD1306 OLED display, and buzzer beep.
  - **Sub-tasks:**
    - [ ] Create `iot/esp32-counter-node/platformio.ini` with `PubSubClient`, `ArduinoJson`, `Adafruit SSD1306` dependencies.
    - [ ] Write `src/main.cpp` with clear comments for Wi-Fi config, MQTT credentials, and pinout.
    - [ ] Write wiring & component guide in `iot/esp32-counter-node/README.md`.

---

## Sprint 6 (Week 6): Admin Analytics, Observability, Load Testing & Portfolio Launch

**Sprint Goal:** Complete the admin analytics portal, production observability, `k6` performance validation, and portfolio packaging.

### Epic 6.1: Admin Analytics Portal, Device Monitor & Export
- **Story 6.1.1 — Backend Analytics Aggregation & CSV Export**
  - *As a branch admin, I want to view daily service performance metrics and export reports.*
  - **Acceptance Criteria:**
    - Summary endpoint returns total tickets, average wait time, average service duration, `SKIPPED` percentage, hourly distribution, and per-counter performance.
    - Export endpoint generates a valid CSV file openable in Excel/Google Sheets.
  - **Sub-tasks:**
    - [ ] Write indexed SQL aggregation queries on `tickets` (`idx_tickets_analytics`).
    - [ ] Implement `AnalyticsService`, summary handler, and streaming `text/csv` writer.

- **Story 6.1.2 — SvelteKit Admin Dashboard & IoT Health Monitor**
  - *As an admin, I can manage branches, services, counters, users, view SLA charts, and monitor IoT device ONLINE/OFFLINE status live.*
  - **Acceptance Criteria:**
    - `/admin` page displays KPI cards, peak-hour charts, and an IoT device table whose status updates automatically via WebSocket on connect/disconnect.
  - **Sub-tasks:**
    - [ ] Build `(admin)/admin/branches`, `services`, `counters`, `users` CRUD layouts & pages.
    - [ ] Build `(admin)/admin/analytics` (SVG/Chart.js charts + Export CSV button) and `devices` monitor pages.

### Epic 6.2: Observability, Rate Limiting & Load Testing (`k6`)
- **Story 6.2.1 — Prometheus Metrics & Redis Rate Limiter**
  - *As a system operator, I want public endpoints protected from spam and system performance monitored.*
  - **Acceptance Criteria:**
    - `/metrics` endpoint exposes HTTP metrics, active WebSocket connections, and ticket counts.
    - Requests exceeding limits on Kiosk/Tracker receive `429 RATE_LIMITED` with a `Retry-After` header.
  - **Sub-tasks:**
    - [ ] Integrate `prometheus/client_golang` into Gin, WS Hub, and MQTT Bridge.
    - [ ] Implement Redis rate limiter middleware for `/kiosk/*` and `/public/track/*`.

- **Story 6.2.2 — Load Testing (`k6`) & SLO Verification**
  - *As an engineer, I want measured proof of system performance to include in the portfolio README.*
  - **Acceptance Criteria:**
    - `k6` script in `deploy/k6/` simulates 200 WS connections + 50 HTTP req/s for 2 minutes.
    - Results meet SLOs: p95 HTTP `< 100ms`, p95 WS broadcast `< 150ms`, and 0 5xx errors.
  - **Sub-tasks:**
    - [ ] Write `deploy/k6/queue_load_test.js` script.
    - [ ] Run load test, analyze slow queries with `EXPLAIN ANALYZE`, and record test result metrics.

### Epic 6.3: Production Packaging, OpenAPI Docs & Portfolio Showcase
- **Story 6.3.1 — Multi-Stage Dockerfiles, OpenAPI Spec & Demo Documentation**
  - *As a recruiter or new user, I want to try the entire QFlow system with a single command and a clear demo guide.*
  - **Acceptance Criteria:**
    - `docker-compose up --build` starts Backend, Frontend, Postgres, Redis, Mosquitto, and the demo seeder automatically.
    - OpenAPI/Swagger documentation is accessible and the root `README.md` includes load test results, architecture, demo accounts, and instructions for trying Web + IoT Simulator.
  - **Sub-tasks:**
    - [ ] Create multi-stage `Dockerfile`s for Go Backend and SvelteKit Frontend.
    - [ ] Generate OpenAPI 3 specification (`docs/openapi.yaml` or `swaggo/swag`).
    - [ ] Record a short demo video / GIF of the 4 screens + IoT Simulator flow for `README.md`.

---

## Post-MVP Backlog (Optional Future Enhancements)

If the 6-sprint project is complete and you wish to extend it further:
1. **Omnichannel Notifications (WhatsApp / Telegram Bot):** Automatically message patients when 3 numbers remain ahead of them.
2. **Multi-Tenant SaaS Isolation:** Add `organizations` entity and a subscription *self-service onboarding* portal.
3. **Appointment Booking Integration:** Merge *walk-in* Kiosk queues with patients who booked online (*slot-based scheduling*).
4. **AI / Cloud TTS Cache:** Generate natural Indonesian/regional voice announcements once and cache MP3s in object/local storage for more human-like audio than *browser SpeechSynthesis*.
