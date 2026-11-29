# QFlow — Real-Time Queue & Smart Ticketing System

**QFlow** adalah sistem manajemen antrean dan *ticketing* cerdas secara *real-time* yang dirancang untuk layanan publik dan fasilitas kesehatan (Rumah Sakit, Klinik, Puskesmas, Bank, maupun Dinas Pelayanan Publik) dengan dukungan **multi-branch**, **multi-stage patient journey**, **priority queue anti-starvation**, **WebSocket real-time display**, dan **integrasi perangkat IoT via MQTT**.

Proyek ini dibangun sebagai sistem produksi berstandar industri sekaligus proyek unggulan (*hero project*) untuk mendemonstrasikan kapabilitas **Backend Engineering**, **Fullstack Development**, dan **IoT Integration** secara terpadu.

---

## Mengapa QFlow Menarik Secara Teknis?

1. **Backend Engineering (Concurrency & Consistency):**
   - Menangani *race condition* ketika beberapa loket memanggil tiket secara bersamaan menggunakan PostgreSQL row-level locking (`SELECT ... FOR UPDATE SKIP LOCKED`).
   - Penomoran tiket harian atomik per cabang dan layanan yang reset otomatis tiap pergantian hari sesuai zona waktu cabang.
   - Algoritma *Priority Queue* dengan mekanisme *anti-starvation* (*Weighted Fair Queuing* 2 Prioritas : 1 Reguler) agar antrean reguler tetap bergerak meskipun banyak pasien prioritas.
   - Alur *Multi-Stage Transfer* dalam satu *Patient Journey* (misalnya: **Pendaftaran -> Poli Umum -> Farmasi -> Kasir**) menggunakan satu QR Code pelacakan.
   - Skalabilitas horizontal WebSocket melalui **Gorilla WebSocket** + **Redis Pub/Sub**.

2. **Fullstack Engineering (5 Antarmuka dalam 1 Ekosistem):**
   - **Kiosk Touch UI:** Layar sentuh mandiri untuk mencetak tiket dan QR Code.
   - **TV Lobby Display:** Papan informasi ruang tunggu *fullscreen* dengan pemanggilan suara otomatis (Web Speech API `id-ID` + *audio chime queue*).
   - **Staff Counter Dashboard:** Panel kerja petugas loket (*Call Next, Recall, Serve, Hold, Resume, Skip, Requeue, Transfer*).
   - **Public Mobile QR Tracker:** Pelacakan antrean langsung di ponsel pengunjung melalui QR Code tanpa perlu menginstal aplikasi.
   - **Admin & Analytics Portal:** Manajemen cabang, layanan, loket, perangkat IoT, dan laporan SLA/waktu tunggu.

3. **IoT Engineering (MQTT & Embedded Blueprint):**
   - Komunikasi dua arah antara server dan perangkat loket/kiosk (display OLED/7-Segment, tombol fisik *Next/Recall/Skip*, printer thermal ESC/POS) menggunakan **MQTT**.
   - Pemanfaatan fitur khas MQTT: **Retained Messages** untuk pemulihan tampilan otomatis saat perangkat mati/restart dan **Last Will & Testament (LWT)** untuk deteksi status *offline* perangkat seketika.
   - Dilengkapi **Go IoT Simulator (`cmd/iot-sim`)** agar seluruh alur IoT dapat dijalankan dan didemokan tanpa hardware fisik, plus **blueprint firmware ESP32 (PlatformIO)**.

---

## Ringkasan Tech Stack

| Lapisan | Teknologi | Alasan Pemilihan |
| :--- | :--- | :--- |
| **Backend API & Engine** | **Go + Gin** | Performa tinggi, *goroutine* ringan untuk ribuan koneksi konkuren, binary tunggal untuk deployment mudah. |
| **ORM & Migration** | **GORM + `golang-migrate`** | Produktivitas query standar dengan GORM, namun skema database tetap terkontrol ketat lewat migrasi SQL eksplisit (bukan `AutoMigrate` di produksi). |
| **Real-Time Web** | **Gorilla WebSocket** | Implementasi WebSocket Go yang matang, mendukung kontrol penuh atas *Hub/Room pattern*, *ping/pong heartbeat*, dan *write deadline*. |
| **Database Utama** | **PostgreSQL** | Menjamin konsistensi ACID, mendukung *row-level locking* (`SKIP LOCKED`), tipe data `TIMESTAMPTZ`, `UUID`, dan `JSONB`. |
| **Pub/Sub & Cache** | **Redis** | Sinkronisasi *broadcast* antar instance backend (Pub/Sub), *short-lived WS ticket*, *idempotency deduplication*, serta *rate limiting*. |
| **Message Broker IoT** | **MQTT (Eclipse Mosquitto)** | Protokol ringan untuk mikrokontroler (ESP32), mendukung *Retained Message* & *LWT*. Jauh lebih tepat guna dan hemat resource dibanding Apache Kafka yang dirancang untuk *high-throughput log streaming*. |
| **Frontend** | **SvelteKit (Svelte 5)** | Ringan, reaktivitas *fine-grained* dengan Svelte 5 Runes (`$state`, `$derived`), serta pemisahan *route group* yang bersih untuk 5 antarmuka berbeda. |
| **IoT & Simulator** | **Go (`eclipse/paho.mqtt.golang`) + ESP32 (PlatformIO)** | Simulator CLI untuk pengujian lokal/CI tanpa hardware, sekaligus cetak biru firmware C++ untuk perangkat nyata. |

---

## Arsitektur Tingkat Tinggi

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
        ESP["ESP32 Loket Display & Tombol Fisik"]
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

## Indeks Dokumentasi

Seluruh rancangan bisnis, spesifikasi teknis, dan rencana pengerjaan tersusun dalam dokumen berikut:

1. [**Dokumen 01 — Business Requirements & Flows**](docs/01-business-requirements-and-flows.md)
   - Struktur organisasi *Multi-Branch* dan matriks RBAC.
   - *State Machine* siklus hidup tiket (`WAITING` hingga `COMPLETED` / `TRANSFERRED` / `SKIPPED`).
   - Aturan bisnis detail (`BR-01` s.d. `BR-07`): penomoran harian, *Priority Anti-Starvation*, batas *recall*, *hold/resume*, *multi-stage transfer*, dan rumus ETA.
   - Diagram alur *end-to-end* (*Sequence Diagrams*) dan ringkasan 5 antarmuka pengguna.

2. [**Dokumen 02 — System Architecture & Technical Specification**](docs/02-system-architecture-and-tech-spec.md)
   - *Architecture Decision Records* (ADR) pemilihan MQTT+Redis, Gorilla WS, dan GORM+`golang-migrate`.
   - Struktur folder monorepo dan *Clean Architecture* Go.
   - ERD lengkap & spesifikasi 10 tabel PostgreSQL + cuplikan pola *concurrency* (`SKIP LOCKED`, *atomic sequence*, *idempotency*).
   - Kontrak REST API lengkap, skema *short-lived WS ticket*, protokol *Gorilla WebSocket Hub*, serta daftar *event* JSON.
   - Spesifikasi topik MQTT, arsitektur Go IoT Simulator, dan *blueprint* hardware/firmware ESP32.
   - Strategi frontend SvelteKit, observabilitas, keamanan, dan pengujian (`go test -race`, `k6`).

3. [**Dokumen 03 — Sprint Roadmap (6 Minggu)**](docs/03-sprint-roadmap.md)
   - Rencana eksekusi 6 Sprint mingguan (cocok untuk *solo developer*) dari *bootstrap* infrastruktur hingga *load testing* dan peluncuran portfolio.
   - Terstruktur lengkap: **Sprint -> Epic -> User Story (dengan Acceptance Criteria) -> Sub-task**.

---

## Struktur Monorepo

```text
qflow-ticketing/
├── README.md
├── AGENTS.md                        # Panduan rekayasa & aturan domain QFlow
├── Makefile                         # Target: up, up-all, down, migrate-up/down, seed, test, lint, run-iot-sim, load-test, check-all
├── docker-compose.yml               # PostgreSQL 16, Redis 7, Eclipse Mosquitto 2, Migrator, Go API, SvelteKit Frontend
├── .env.example
├── docs/
│   ├── 01-business-requirements-and-flows.md
│   ├── 02-system-architecture-and-tech-spec.md
│   ├── 03-sprint-roadmap.md
│   └── openapi.yaml                 # Spesifikasi REST API OpenAPI 3.0.3 (disajikan di /docs)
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
│   │   ├── migrate/                 # Runner golang-migrate SQL up/down
│   │   ├── seeder/                  # CLI untuk seed data demo multi-branch & akun
│   │   └── iot-sim/                 # CLI IoT Simulator (3 loket virtual + printer ESC/POS kiosk)
│   ├── internal/
│   │   ├── config/
│   │   ├── domain/                  # Entity, enum state, guard matrix, error domain
│   │   ├── repository/              # Postgres (GORM + row locking) & Redis (WS ticket, idem, ETA, rate limit, dedup)
│   │   ├── service/                 # Business logic antrean, journey, ETA, auth, device auth, analytics
│   │   ├── handler/                 # Gin HTTP handlers, DTO validation, /docs OpenAPI UI
│   │   ├── middleware/              # Auth JWT, Device Token, RBAC, Branch Scope, Rate Limit, Idempotency, slog
│   │   ├── metrics/                 # Prometheus collectors
│   │   ├── ws/                      # Gorilla WebSocket Hub, Client, Room, Redis Pub/Sub
│   │   └── mqtt/                    # Paho MQTT client, topic router, LWT handler
│   └── migrations/                  # SQL up/down migrations (golang-migrate)
├── frontend/
│   ├── Dockerfile                   # Multi-stage Node SvelteKit (@sveltejs/adapter-node)
│   └── src/
│       ├── lib/
│       │   ├── api/                 # Typed fetch client + auto-refresh JWT pada HTTP 401
│       │   ├── ws/                  # WebSocket client + exponential backoff + SNAPSHOT_SYNC
│       │   ├── stores/              # Svelte 5 runes reactive stores
│       │   └── audio/               # Queue chime + Web Speech API TTS (id-ID)
│       └── routes/
│           ├── (kiosk)/             # Layar sentuh cetak tiket
│           ├── (display)/           # TV ruang tunggu fullscreen
│           ├── (staff)/             # Workstation petugas loket
│           ├── (admin)/             # Portal admin, manajemen IoT & analytics
│           └── (public)/            # Mobile QR tracker pengunjung
└── iot/
    └── esp32-counter-node/          # Blueprint firmware PlatformIO + skema pinout OLED SSD1306
```

---

## Quick Start (1-Command Docker Compose)

Jalankan seluruh layanan inti (`PostgreSQL 16`, `Redis 7`, `Mosquitto 2`, `migrator + seeder`, `Go API :8080`, dan `SvelteKit Frontend :3000`) dengan satu perintah:

```bash
cp .env.example .env
docker compose up -d --build
```

Verifikasi kesiapan layanan:

```bash
docker compose ps
curl -s http://localhost:8080/readyz
```

Untuk pengembangan lokal terpisah (infra saja di Docker, backend/frontend dijalankan manual):

```bash
make up          # Jalankan postgres, redis, mosquitto
make migrate-up  # Terapkan migrasi SQL
make seed        # Isi data demo 2 cabang, layanan, loket, akun, & device
make run-api     # Jalankan backend Go (:8080)
make check-all   # Jalankan go test -race, golangci-lint, svelte-check, vite build
```

---

## 5 Antarmuka Web & URL Akses

| Antarmuka | URL Lokal (Docker / Dev) | Peruntukan & Fitur Utama |
| :--- | :--- | :--- |
| **Portal Utama** | `http://localhost:3000/` | Tautan cepat ke Kiosk, Display TV, Staff Console, Admin Portal, dan Login. |
| **Kiosk Ticketing** | `http://localhost:3000/kiosk/RS-PUSAT` | Cetak tiket layanan (Regular/Priority/Emergency), proteksi jam buka, modal struk QR (auto-reset 8 detik). |
| **TV Display Ruang Tunggu** | `http://localhost:3000/display/RS-PUSAT` | Layar 16:9 bebas scroll, tombol **"Aktifkan Layar & Suara"** + FIFO *chime* & Web Speech API (`id-ID`). |
| **Staff Counter Console** | `http://localhost:3000/staff/counter` | Login petugas loket; *Call Next*, *Recall*, *Start Serve*, *Hold/Resume*, *Skip/Requeue*, *Transfer*, *Complete*. |
| **Admin Portal & Analytics** | `http://localhost:3000/admin` | Login admin; SLA dashboard (`Wait`/`Service` average), throughput, status *live* perangkat IoT, CRUD master, ekspor CSV. |
| **Public QR Tracker** | `http://localhost:3000/track/<tracking_token>` | Lacak *multi-stage patient journey* secara *real-time* via WebSocket tanpa login. |

---

## Akun Demo & Device Token (Seeder)

Data bawaan dari `backend/cmd/seeder`:

| Username | Password | Role | Cabang |
| :--- | :--- | :--- | :--- |
| `superadmin` | `SuperAdmin123!` | `super_admin` | Semua Cabang (`RS-PUSAT`, `RS-SELATAN`) |
| `admin_pusat` | `Password123!` | `branch_admin` | `RS-PUSAT` |
| `staff_pusat_1`, `staff_pusat_2` | `Password123!` | `counter_staff` | `RS-PUSAT` |
| `admin_selatan` | `Password123!` | `branch_admin` | `RS-SELATAN` |
| `staff_selatan_1` | `Password123!` | `counter_staff` | `RS-SELATAN` |

**Web Device Token (`X-Device-Token`):**
- Kiosk RS Pusat: `kiosk-pusat-01:dev-secret-123`
- Display RS Pusat: `display-pusat-01:dev-secret-123`
- Kiosk RS Selatan: `kiosk-selatan-01:dev-secret-123`
- Display RS Selatan: `display-selatan-01:dev-secret-123`

---

## Panduan Uji IoT Simulator & Blueprint ESP32

Jalankan simulator MQTT interaktif untuk 3 loket virtual (`C1`, `C2`, `C3`) dan 1 printer termal Kiosk (`kiosk-sim-01`):

```bash
make run-iot-sim
```

Simulator ini mendemonstrasikan:
- Subscribe retained *topic* layar loket (`qflow/{branchCode}/counter/{counterCode}/display`) dan payload ESC/POS printer Kiosk.
- Publish tombol fisik loket (`CALL_NEXT`, `RECALL`, `SKIP`) dan tombol Kiosk.
- Simulasi *duplicate button press* untuk memverifikasi deduplikasi `event_id` Redis di backend (`15s` TTL).
- Simulasi *ungraceful disconnect* untuk memicu pesan **MQTT Last Will & Testament (LWT)** (`OFFLINE`) yang otomatis memperbarui status perangkat & WebSocket Admin.

Skema perangkat keras ESP32 dan kode PlatformIO tersedia di [`iot/esp32-counter-node/`](iot/esp32-counter-node/).

---

## Observabilitas & Dokumentasi API

- **Liveness & Readiness Probe:** `GET http://localhost:8080/healthz` & `GET http://localhost:8080/readyz` (memeriksa PostgreSQL, Redis, dan Broker MQTT).
- **Prometheus Metrics:** `GET http://localhost:8080/metrics` (ekspos `qflow_http_requests_total`, `qflow_http_request_duration_seconds`, `qflow_ws_active_connections`, `qflow_tickets_issued_total`, `qflow_ticket_wait_seconds`, `qflow_mqtt_messages_total`, `qflow_iot_devices_online`). Konfigurasi scrape tersedia di [`deploy/prometheus/prometheus.yml`](deploy/prometheus/prometheus.yml).
- **OpenAPI 3.0.3 & Swagger UI:** `http://localhost:8080/docs` dan `http://localhost:8080/docs/openapi.yaml`.

---

## Hasil Pengujian Beban (`k6`) & Index PostgreSQL

### Load Test (`make load-test` — `deploy/k6/queue_load_test.js`)
Skenario campuran berjalan **2 menit** secara paralel terhadap stack Docker (`http://localhost:8080`): **200 WebSocket VUs** (`wsSubscriber`) + **50 req/s HTTP konstan** (`restWorkload` ke endpoint kiosk menu, display snapshot, counters, dan analytics summary).

| Metrik | Target SLO | Hasil Terukur | Status |
| :--- | :--- | :--- | :--- |
| `http_req_duration` | `p(95) < 100ms` | `avg=6.39ms`, `med=5.3ms`, `p(90)=6.77ms`, **`p(95)=7.3ms`** | Lulus |
| `http_req_failed` | `rate == 0%` | **`0.00%`** (`0 / 7811` requests) | Lulus |
| `ws_propagation_ms` | `p(95) < 150ms` | `avg=5.83ms`, `med=6ms`, `p(90)=7ms`, **`p(95)=8ms`** | Lulus |
| `checks_succeeded` | `100%` | **`100.00%`** (`9498 / 9498` checks) | Lulus |
| `ws_snapshot_synced` | Sinkronisasi penuh | `1810 / 1810` sesi WebSocket | Lulus |

### Query Plan Index Kritis (`EXPLAIN ANALYZE` di PostgreSQL 16)
- `idx_tickets_call_next` (seleksi antrean `WAITING` prioritas per layanan): `Index Scan using idx_tickets_call_next on tickets`, **Execution Time `0.126 ms`** (`Planning Time: 2.198 ms`).
- `idx_tickets_analytics` (agregasi metrik SLA harian per cabang): `Index Scan using idx_tickets_analytics on tickets`, **Execution Time `0.082 ms`** (`Planning Time: 0.285 ms`).
