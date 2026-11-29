# AGENTS.md — Panduan Rekayasa & Aturan Sistem QFlow

Dokumen ini adalah panduan operasional bagi agen pengembang untuk membangun dan memelihara **QFlow — Real-Time Queue & Smart Ticketing System**. Semua implementasi harus mematuhi spesifikasi yang tertuang di dokumen acuan proyek.

---

## 1. Ringkasan Proyek & Sumber Kebenaran (`Source of Truth`)

**QFlow** adalah sistem manajemen antrean dan *ticketing* *real-time* untuk layanan publik dan fasilitas kesehatan dengan dukungan **multi-branch**, **multi-stage patient journey**, **priority queue anti-starvation**, **WebSocket real-time display**, dan **integrasi IoT via MQTT**.

### Peta Dokumen Acuan
1. [`README.md`](README.md) — Ringkasan ekosistem, arsitektur tingkat tinggi, tech stack, dan rencana struktur monorepo.
2. [`docs/01-business-requirements-and-flows.md`](docs/01-business-requirements-and-flows.md) — Hirarki entitas, matriks RBAC, *state machine* tiket, aturan bisnis (`BR-01` s.d. `BR-07`), *sequence diagrams*, dan ringkasan 5 antarmuka.
3. [`docs/02-system-architecture-and-tech-spec.md`](docs/02-system-architecture-and-tech-spec.md) — ADR, Clean Architecture Go, ERD & 10 tabel PostgreSQL, pola *concurrency*, kontrak REST API, protokol Gorilla WebSocket + Redis Pub/Sub, spesifikasi topik MQTT + Go IoT Simulator + blueprint ESP32, arsitektur SvelteKit, observabilitas, dan strategi testing.
4. [`docs/03-sprint-roadmap.md`](docs/03-sprint-roadmap.md) — Rencana eksekusi 6 Sprint mingguan, *Definition of Done* (DoD), serta *acceptance criteria* per *story*.

> **Status Repositori Saat Ini:** Repositori baru berisi dokumentasi teknis (`README.md` dan `docs/`). Implementasi kode harus dibangun mengikuti struktur monorepo target dan tahapan Sprint 1–6 pada [`docs/03-sprint-roadmap.md`](docs/03-sprint-roadmap.md).

---

## 2. Tech Stack & Keputusan Arsitektur Wajib (ADR)

| Lapisan | Pilihan Teknologi | Aturan & Batasan Wajib |
| :--- | :--- | :--- |
| **Backend API & Engine** | **Go + Gin** | Gunakan Clean Architecture di `backend/internal/{config,domain,repository/postgres,repository/redis,service,handler,middleware,ws,mqtt,metrics}`. **Aturan layer:** `domain/` dan `service/` **tidak boleh** mengimpor atau bergantung pada `gin` maupun layer HTTP. |
| **Database & Migration (`ADR-03`)** | **PostgreSQL 16 + GORM + `golang-migrate`** | Gunakan GORM untuk CRUD/query standar dan `db.Transaction` dengan *raw/explicit row-level locking* untuk alokasi tiket. Seluruh perubahan skema wajib melalui file SQL eksplisit (`up.sql` & `down.sql`) di `backend/migrations/`. **Larangan keras:** Jangan gunakan `AutoMigrate` untuk mengelola skema produksi. |
| **Real-Time Web (`ADR-02`)** | **Gorilla WebSocket + Redis 7 Pub/Sub** | Gunakan `github.com/gorilla/websocket` dengan pola `Hub -> Room -> Client`, disinkronkan antar instance backend melalui Redis Pub/Sub per `branch_id`. |
| **IoT Messaging (`ADR-01`)** | **MQTT (Eclipse Mosquitto 2) + Paho Go** | Gunakan `eclipse/paho.mqtt.golang` untuk komunikasi *Backend <-> IoT*, disertai Go IoT Simulator (`cmd/iot-sim`) dan blueprint firmware ESP32 PlatformIO (`iot/esp32-counter-node/`). **Larangan:** Jangan mengganti broker IoT dengan Apache Kafka. |
| **Frontend** | **SvelteKit (Svelte 5) + TypeScript + Tailwind CSS** | Gunakan Svelte 5 Runes (`$state`, `$derived`, `$effect`) dengan pemisahan *route group* untuk 5 antarmuka pengguna di `frontend/`. |

---

## 3. Struktur Monorepo Target

```text
qflow-ticketing/
├── README.md
├── AGENTS.md
├── Makefile                         # Target: up, down, migrate-up, migrate-down, test, lint, seed
├── docker-compose.yml               # PostgreSQL 16, Redis 7, Eclipse Mosquitto 2 (+ apps saat packaging)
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
│   │   ├── api/main.go              # Entrypoint REST + Gorilla WS + MQTT Bridge + graceful shutdown
│   │   ├── seeder/main.go           # Seed 2 cabang demo, layanan, loket, dan akun
│   │   └── iot-sim/main.go          # CLI simulator 3 loket + 1 printer kiosk via MQTT
│   ├── internal/
│   │   ├── config/
│   │   ├── domain/                  # Entity, enum state, domain errors, state transition guard matrix
│   │   ├── repository/
│   │   │   ├── postgres/            # GORM + explicit locking queries
│   │   │   └── redis/               # WS ticket, idempotency, rate limit, ETA cache, IoT dedup
│   │   ├── service/                 # Pure business logic (Queue, Journey, ETA, Auth, Analytics)
│   │   ├── handler/                 # Gin HTTP handlers, DTO validation, error mapping
│   │   ├── middleware/              # JWT auth, RBAC, BranchScope, DeviceToken, Idempotency, slog
│   │   ├── ws/                      # Gorilla Hub, Client read/write pump, Room manager, Redis Pub/Sub
│   │   ├── mqtt/                    # Paho MQTT client, LWT listener, button command router
│   │   └── metrics/                 # Prometheus collectors
│   └── migrations/                  # 000001_init_schema.up.sql, 000001_init_schema.down.sql, dst.
├── frontend/
│   └── src/
│       ├── lib/
│       │   ├── api/client.ts        # Typed fetch client + auto-refresh pada HTTP 401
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

## 4. Aturan Bisnis & Invarian Domain Kritis (`BR-01` s.d. `BR-07`)

1. **Isolasi Cabang & RBAC (`BR-07`):**
   - Seluruh query database/API, room WebSocket, dan topik MQTT wajib diisolasi per `branch_id` atau `branch_code`. Kejadian satu cabang tidak boleh bocor ke cabang lain.
   - Role sistem: `super_admin` (semua cabang), `branch_admin` (1 cabang), `counter_staff` (1 cabang & loket yang ditugaskan), `kiosk_device` (1 cabang via Device Token), `display_device` (1 cabang via Device Token), `iot_hardware` (1 cabang & topik ACL sendiri), `visitor` (1 `journey` via `tracking_token`).
   - Akses lintas cabang oleh `branch_admin` atau `counter_staff` wajib ditolak dengan `403 FORBIDDEN`.

2. **Penomoran Harian Atomik (`BR-01`):**
   - Format nomor tiket: `{service.prefix}-{NNN}` (3 digit, contoh `A-001`, `B-014`).
   - Unik per `(branch_id, service_id, queue_date)`. `queue_date` dihitung menurut `branch.timezone` (default `Asia/Jakarta`).
   - Reset harian otomatis saat pergantian hari tanpa *cronjob* menggunakan upsert atomik pada `ticket_sequences`:
     ```sql
     INSERT INTO ticket_sequences (branch_id, service_id, queue_date, last_number, priority_streak)
     VALUES ($1, $2, $3, 1, 0)
     ON CONFLICT (branch_id, service_id, queue_date)
     DO UPDATE SET last_number = ticket_sequences.last_number + 1
     RETURNING last_number;
     ```

3. **State Machine Tiket & Audit Trail:**
   - Status valid: `WAITING`, `CALLED`, `SERVING`, `HOLD`, `SKIPPED`, `COMPLETED`, `TRANSFERRED`, `CANCELLED`.
   - Status terminal: `COMPLETED`, `TRANSFERRED`, `CANCELLED`.
   - Terapkan *state transition guard matrix* di layer `domain`. Transisi yang tidak valid wajib ditolak dengan `409 INVALID_STATE_TRANSITION`:
     - `ISSUE_TICKET` -> `WAITING`
     - `WAITING` -> `CALLED` (`CALL_NEXT`), `CANCELLED` (`CANCEL`)
     - `CALLED` -> `CALLED` (`RECALL`), `SERVING` (`START_SERVE`), `SKIPPED` (`SKIP`), `CANCELLED` (`CANCEL`)
     - `SERVING` -> `HOLD` (`HOLD`), `COMPLETED` (`COMPLETE`), `TRANSFERRED` (`TRANSFER`)
     - `HOLD` -> `SERVING` (`RESUME`), `SKIPPED` (`SKIP`), `CANCELLED` (`CANCEL`)
     - `SKIPPED` -> `WAITING` (`REQUEUE`)
   - **Audit Log Wajib:** Setiap pembuatan atau perubahan status tiket **harus** menyisipkan baris *immutable* ke `ticket_events` (`actor_type`: `USER`, `KIOSK`, `IOT`, `SYSTEM`) **di dalam transaksi DB yang sama**.

4. **Concurrency `CallNextTicket` & Priority Anti-Starvation (`BR-02`):**
   - Jalankan di dalam `db.Transaction`:
     1. Kunci baris `counters` target (`SELECT ... FROM counters WHERE id = $1 FOR UPDATE`) untuk memastikan `status = 'OPEN'` (`409 COUNTER_NOT_OPEN` jika tidak) dan `current_ticket_id IS NULL` (`409 COUNTER_BUSY` jika terisi).
     2. Kunci baris `ticket_sequences` layanan terkait agar pembaruan `priority_streak` bersifat serial per layanan.
     3. Evaluasi prioritas:
        - Cek `EMERGENCY` (`status = 'WAITING'`) terlebih dahulu (`created_at ASC`).
        - Jika tidak ada `EMERGENCY`, terapkan *Weighted Fair Queuing* dengan batas `service.priority_ratio_limit` (default **2 `PRIORITY` : 1 `REGULAR`**):
          - Jika `priority_streak < priority_ratio_limit` dan ada tiket `PRIORITY`, pilih `PRIORITY` lalu increment `priority_streak`.
          - Jika `priority_streak >= priority_ratio_limit` dan ada tiket `REGULAR`, pilih `REGULAR` lalu reset `priority_streak = 0`.
          - Jika bucket pilihan kosong, lakukan *fallback* otomatis ke bucket lain yang tersedia.
     4. Ambil tiket dengan `SELECT ... FOR UPDATE SKIP LOCKED` dan urutan `COALESCE(requeued_at, created_at) ASC LIMIT 1` agar loket paralel tidak pernah mengklaim tiket yang sama.

5. **Recall, Hold/Resume, & Requeue (`BR-03`, `BR-04`):**
   - `CALL_NEXT` mengisi `recall_count = 1`, `called_at`, `last_called_at`.
   - `RECALL` hanya sah jika `recall_count < branch.max_recall` (default `3`, jika melebihi -> `MAX_RECALL_REACHED`) dan sudah melewati `branch.recall_cooldown_seconds` (default `10s`, jika belum -> `RECALL_COOLDOWN`).
   - `HOLD` menyimpan `hold_reason` & `held_at` serta mengosongkan `counters.current_ticket_id` agar loket dapat melayani tiket lain. `RESUME` mengikat kembali tiket `HOLD` ke loket yang sedang idle.
   - `REQUEUE` (`SKIPPED` -> `WAITING`) hanya valid pada `queue_date` yang sama dan dalam batas `branch.requeue_grace_minutes` (default `60` menit, jika lewat -> `REQUEUE_WINDOW_EXPIRED`), melepas `counter_id`, serta mengisi `requeued_at`.

6. **Multi-Stage Transfer & Single QR (`BR-05`):**
   - Setiap pengunjung dari Kiosk memperoleh 1 entitas `ticket_journeys` dengan `tracking_token` acak yang aman secara kriptografis (16–24 karakter URL-safe, **bukan UUID sekuensial**).
   - `TRANSFER` (hanya dari `SERVING`) memvalidasi `target_service_id != service_id` pada cabang yang sama dan layanan tujuan aktif; dalam satu transaksi DB: ubah tiket lama menjadi `TRANSFERRED` (`completed_at` terisi), ambil nomor atomik di layanan tujuan, dan buat tiket baru dengan `journey_id` yang sama serta `transferred_from_ticket_id` terisi.

7. **Estimasi Waktu Tunggu / ETA (`BR-06`):**
   - Hitung `avg_duration` dari rata-rata `service_duration_seconds` pada 20 tiket `COMPLETED`/`TRANSFERRED` terakhir hari ini; jika belum ada minimal 3 tiket selesai hari ini, gunakan `service.avg_service_seconds`.
   - `active_counters = max(jumlah loket OPEN terhubung ke service_id, 1)`.
   - Untuk posisi antrean ke-`P` yang `WAITING`: `ETA (detik) = ceil(P / active_counters) * avg_duration`. Cache singkat di Redis (TTL 10 detik).

8. **Jam Operasional (`BR-07`):**
   - Tolak penerbitan tiket di Kiosk jika cabang tidak aktif (`BRANCH_CLOSED`) atau waktu lokal cabang (`branch.timezone`) berada di luar `service.open_time`–`service.close_time` maupun `service.is_active = false` (`422 SERVICE_CLOSED`).

---

## 5. Skema Database & Indeks Kritis

Seluruh migrasi di `backend/migrations/` wajib mencakup **10 tabel inti**:
1. `branches` (`code` UNIQUE, `timezone`, `max_recall`, `recall_cooldown_seconds`, `requeue_grace_minutes`, `is_active`)
2. `services` (`UNIQUE(branch_id, code)`, `UNIQUE(branch_id, prefix)`, `avg_service_seconds`, `priority_ratio_limit`, `open_time`, `close_time`, `is_active`)
3. `counters` (`UNIQUE(branch_id, code)`, `status` IN `OPEN`/`PAUSED`/`CLOSED`, `assigned_user_id`, `current_ticket_id`)
4. `counter_services` (PK `(counter_id, service_id)`, `priority_weight`)
5. `users` (`branch_id` NULL untuk `super_admin`, `username` UNIQUE, `password_hash`, `role`, `is_active`)
6. `ticket_sequences` (PK `(branch_id, service_id, queue_date)`, `last_number`, `priority_streak`)
7. `ticket_journeys` (`tracking_token` UNIQUE, `status` IN `ACTIVE`/`COMPLETED`/`CANCELLED`, `started_at`, `completed_at`)
8. `tickets` (`UNIQUE(branch_id, service_id, queue_date, sequence_number)`, `priority` IN `EMERGENCY`/`PRIORITY`/`REGULAR`, `status`, timestamps siklus hidup, `service_duration_seconds`)
9. `ticket_events` (`BIGSERIAL` PK, audit log immutable: `event_type`, `from_status`, `to_status`, `actor_type`, `actor_id`, `counter_id`, `metadata` JSONB)
10. `iot_devices` (`device_uid` UNIQUE, `device_type` IN `COUNTER_DISPLAY`/`COUNTER_BUTTON`/`KIOSK_PRINTER`/`KIOSK_BUTTON`, `auth_secret_hash`, `status` IN `ONLINE`/`OFFLINE`, `firmware_version`, `last_seen_at`, `telemetry` JSONB)

**Indeks Kritis yang Wajib Ada:**
- `idx_tickets_call_next`: `CREATE INDEX idx_tickets_call_next ON tickets (branch_id, service_id, queue_date, priority, created_at) WHERE status = 'WAITING';`
- `idx_tickets_journey`: `CREATE INDEX idx_tickets_journey ON tickets (journey_id, created_at);`
- `idx_tickets_analytics`: `CREATE INDEX idx_tickets_analytics ON tickets (branch_id, queue_date, status, completed_at);`

---

## 6. Kontrak REST API, Autentikasi, Idempotency & Rate Limiting

### Format Envelope & Error
- Semua endpoint REST berada di bawah prefix `/api/v1`.
- **Sukses:** `{"data": ..., "meta": {"timestamp": "...", "request_id": "..."}}`
- **Error:** `{"error": {"code": "...", "message": "...", "details": {...}}}`
- **Kode Error Standar:** `UNAUTHORIZED`, `FORBIDDEN`, `NOT_FOUND`, `VALIDATION_ERROR`, `BRANCH_CLOSED`, `SERVICE_CLOSED`, `QUEUE_EMPTY`, `COUNTER_BUSY`, `COUNTER_NOT_OPEN`, `MAX_RECALL_REACHED`, `RECALL_COOLDOWN`, `INVALID_STATE_TRANSITION`, `REQUEUE_WINDOW_EXPIRED`, `RATE_LIMITED`.

### Endpoint Kanonik Penting
- **Auth & WS:** `POST /auth/login`, `POST /auth/refresh`, `POST /auth/logout`, `GET /auth/me` (mengacu Story 1.2.1), `POST /ws/ticket`
- **Master Data:** `GET/POST /branches`, `GET/PATCH /branches/:branchId`, `GET/POST /branches/:branchId/services`, `PATCH/DELETE /services/:serviceId`, `GET/POST /branches/:branchId/counters`, `PATCH /counters/:counterId`, `GET/POST /users`
- **Kiosk, Display & Tracker:** `GET /kiosk/:branchCode/menu`, `POST /kiosk/:branchCode/tickets` (gunakan path dengan `:branchCode`, bukan `/kiosk/tickets`), `GET /public/track/:trackingToken`, `GET /display/:branchCode/snapshot`
- **Operasi Loket & Tiket:** `POST /counters/:counterId/call-next`, `POST /tickets/:ticketId/recall`, `POST /tickets/:ticketId/serve`, `POST /tickets/:ticketId/hold`, `POST /tickets/:ticketId/resume`, `POST /tickets/:ticketId/skip`, `POST /tickets/:ticketId/requeue`, `POST /tickets/:ticketId/complete`, `POST /tickets/:ticketId/transfer`, `POST /tickets/:ticketId/cancel`
- **IoT & Analytics:** `GET/POST /branches/:branchId/devices`, `POST /devices/:deviceId/rotate-secret`, `GET /branches/:branchId/analytics/summary`, `GET /branches/:branchId/analytics/export` (`text/csv`)

### Autentikasi & Keamanan
- **User:** Password di-hash dengan `bcrypt` atau `argon2id`. JWT Access Token (`15 menit`) di `Authorization: Bearer <token>` + Refresh Token (`7 hari`) via `HttpOnly` cookie (revokasi tersimpan di Redis).
- **Device Web (`kiosk_device`, `display_device`):** Header `X-Device-Token`.
- **WebSocket Ticket:** Klien memanggil `POST /api/v1/ws/ticket` untuk memperoleh tiket acak *single-use* di Redis (TTL **30 detik**, konsumsi dengan `GETDEL`), lalu terhubung ke `GET /ws?ticket=...`. **Jangan pernah menaruh JWT di URL WebSocket.**

### Idempotency, Deduplication & Rate Limit (Redis)
- **HTTP Idempotency:** Endpoint penerbitan tiket Kiosk & mutasi kritis mendukung header `Idempotency-Key` yang disimpan di Redis (`qflow:idem:{key}`, TTL `60s`) beserta cached response.
- **IoT Deduplication:** Firmware menyertakan `event_id`; backend memeriksa `SETNX qflow:iot:dedup:{deviceUid}:{eventId} 1 EX 15` sebelum mengeksekusi aksi.
- **Rate Limiting:**
  - `POST /kiosk/*/tickets`: maksimal `30 req/menit` per IP/Device.
  - `GET /public/track/*`: maksimal `60 req/menit` per IP.
  - Kelebihan kuota mengembalikan `429 RATE_LIMITED` dengan header `Retry-After`.

---

## 7. Aturan Real-Time WebSocket & MQTT IoT

> **Aturan Transaksi Mutlak:** Event WebSocket maupun command MQTT **hanya boleh diterbitkan setelah transaksi PostgreSQL berhasil commit**. Jangan pernah broadcast dari dalam transaksi yang masih bisa *rollback*.

### Gorilla WebSocket Hub & Redis Pub/Sub
- **Parameter Koneksi:**
  - `ReadBufferSize`: `1024`, `WriteBufferSize`: `1024`, `MaxMessageSize`: `4096` bytes
  - `WriteWait`: `10 * time.Second`, `PongWait`: `60 * time.Second`, `PingPeriod`: `54 * time.Second`
  - `SendChannelBuffer`: `128` pesan/client — jika penuh (*slow consumer*), putuskan dan *unregister* client agar Hub tidak terblokir.
- **Rooms:** `branch:{branchId}:display`, `branch:{branchId}:staff`, `branch:{branchId}:counter:{counterId}`, `journey:{trackingToken}`. Registry room wajib dilindungi `sync.RWMutex` dan bebas data race.
- **Redis Pub/Sub Channels:** `qflow:ws:branch:{branchId}` dan `qflow:ws:journey:{token}`.
- **Envelope Event JSON:**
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
- **Event Types Standar:** `SNAPSHOT_SYNC` (wajib dikirim otomatis saat koneksi WS awal/reconnect), `TICKET_CREATED`, `TICKET_CALLED`, `TICKET_RECALLED`, `TICKET_SERVING`, `TICKET_HELD`, `TICKET_SKIPPED`, `TICKET_REQUEUED`, `TICKET_COMPLETED`, `TICKET_TRANSFERRED`, `COUNTER_STATUS_CHANGED`, `IOT_DEVICE_STATUS`.

### Spesifikasi Topik MQTT, QoS & Retained Policy

| Topik MQTT | Arah | QoS | Retained | Fungsi |
| :--- | :--- | :--- | :--- | :--- |
| `qflow/{branchCode}/counter/{counterCode}/display` | BE -> Device | `1` | **Yes** | Nomor aktif di layar loket (otomatis pulih saat device nyala ulang; kirim idle `"---"` saat selesai/skip). |
| `qflow/{branchCode}/counter/{counterCode}/command` | Device -> BE | `1` | No | Perintah tombol fisik loket (`CALL_NEXT`, `RECALL`, `SKIP`) dengan `event_id`. |
| `qflow/{branchCode}/kiosk/{deviceUid}/button` | Device -> BE | `1` | No | Tombol fisik kiosk cetak tiket cepat. |
| `qflow/{branchCode}/kiosk/{deviceUid}/print` | BE -> Device | `1` | No | Payload cetak printer thermal ESC/POS (`ticket_number`, `service_name`, `priority`, `qr_url`, `eta_minutes`, `issued_at`). |
| `qflow/{branchCode}/device/{deviceUid}/status` | Device -> BE | `1` | **Yes** | Status `ONLINE` saat connect dan `OFFLINE` via **Last Will & Testament (LWT)**; update `iot_devices` & broadcast `IOT_DEVICE_STATUS`. |
| `qflow/{branchCode}/device/{deviceUid}/heartbeat` | Device -> BE | `0` | No | Telemetri tiap 30 detik (`rssi`, `uptime_sec`, `free_heap`, `fw_version`). |

- **Keamanan MQTT:** Setiap perangkat memakai `username = device_uid` dan `password = auth_secret` ter-hash. Konfigurasikan ACL ketat di `deploy/mosquitto/aclfile` (publish hanya ke `command`/`button`/`status`/`heartbeat` miliknya; subscribe hanya ke `display`/`print` miliknya) serta TLS port `8883` untuk produksi.
- **Simulator & Firmware:** `cmd/iot-sim` harus mendukung 3 loket virtual (`C1`, `C2`, `C3`) + 1 printer kiosk virtual (`kiosk-sim-01`), pratinjau struk ASCII + QR, simulasi *ungraceful disconnect* (LWT), dan *duplicate button press* (dedup). Blueprint ESP32 di `iot/esp32-counter-node/` memakai PlatformIO (`PubSubClient`, `ArduinoJson`, `Adafruit SSD1306`), debounce 50ms, dan loop non-blocking.

---

## 8. Panduan Frontend SvelteKit (Svelte 5)

- **State & Styling:** Gunakan Svelte 5 Runes (`$state`, `$derived`, `$effect`), TypeScript ketat, dan Tailwind CSS.
- **Route Groups:**
  - `(kiosk)/kiosk/[branchCode]` — Layar sentuh cetak tiket; nonaktifkan layanan yang sedang tutup dengan info jam buka; modal struk QR otomatis kembali ke menu utama setelah **8 detik**.
  - `(display)/display/[branchCode]` — TV ruang tunggu 16:9 bebas scroll; sediakan tombol awal **"Aktifkan Layar & Suara"** (untuk Autoplay Policy browser).
  - `(staff)/staff/counter` — Dilindungi auth guard `counter_staff`; panel loket, daftar `WAITING` & `HOLD`, modal `Transfer`, timer `SERVING` *real-time*, dan *keyboard shortcuts*.
  - `(admin)/admin/...` — CRUD cabang, layanan, loket, user, perangkat IoT (live `ONLINE`/`OFFLINE`), grafik SLA, dan ekspor CSV.
  - `(public)/track/[token]` — Melayani URL publik `/track/<tracking_token>` tanpa login, menampilkan timeline *journey* dan status antrean *real-time*.
- **Modul Inti:**
  - `src/lib/api/client.ts`: Typed fetch client dengan interceptor auto-refresh token pada HTTP `401`.
  - `src/lib/ws/socket.svelte.ts`: Mengelola koneksi WS dengan *exponential backoff + jitter*, otomatis meminta tiket WS baru (`POST /api/v1/ws/ticket`), dan menimpa state lokal saat menerima `SNAPSHOT_SYNC`.
  - `src/lib/audio/announcer.ts`: *FIFO audio queue* agar panggilan bersamaan tidak bertabrakan — putar `/audio/dingdong.mp3` lalu `window.speechSynthesis` (`lang = 'id-ID'`) dan tunggu `onend` sebelum item berikutnya.

---

## 9. Observabilitas, Graceful Shutdown & Quality Gates (DoD)

### Observabilitas & Lifecycle
- **Structured Logging:** Gunakan `log/slog` (format JSON di production) yang menyertakan `request_id`, `branch_id`, `user_id`, dan `latency_ms`.
- **Health Checks:**
  - `GET /healthz` — Liveness probe proses Go.
  - `GET /readyz` — Readiness probe memeriksa koneksi aktif PostgreSQL, Redis, dan Broker MQTT.
- **Prometheus `/metrics`:** `qflow_http_requests_total`, `qflow_http_request_duration_seconds`, `qflow_ws_active_connections`, `qflow_tickets_issued_total`, `qflow_ticket_wait_seconds`, `qflow_mqtt_messages_total`, `qflow_iot_devices_online`.
- **Graceful Shutdown (`SIGINT`/`SIGTERM`):**
  1. Drain server HTTP (maksimal `10 detik`).
  2. Kirim *close frame* dan tutup seluruh koneksi Gorilla WebSocket.
  3. Putuskan koneksi MQTT client secara bersih.
  4. Tutup pool koneksi Redis dan PostgreSQL.

### Definition of Done (DoD) & Verifikasi Wajib
Setiap fitur/story hanya dianggap selesai apabila seluruh gerbang kualitas berikut terpenuhi:
1. **Lint & Typecheck:**
   - Backend Go lolos `golangci-lint`.
   - Frontend SvelteKit lolos `svelte-check`.
2. **Pengujian & Race Detector (`go test -race ./...`):**
   - *Table-driven unit tests* untuk state transition guard matrix, aturan priority anti-starvation (2:1 + `EMERGENCY` + fallback), validasi cabang/layanan, dan kalkulasi ETA.
   - *Integration concurrency tests* menggunakan `testcontainers-go` (PostgreSQL & Redis): minimal 20 goroutine paralel `IssueTicket` (0 nomor duplikat), 10 goroutine paralel `CallNextTicket` (0 *double-call*), stress test 100 client `ws.Hub` (*slow consumer eviction*), dan broadcast lintas 2 instance Hub via Redis Pub/Sub.
3. **Migrasi Database:**
   - Setiap skema baru wajib memiliki `up.sql` dan `down.sql` yang teruji bersih lewat `make migrate-up` dan `make migrate-down`.
4. **Target `Makefile` Standar:**
   - Sediakan minimal target: `up`, `down`, `migrate-up`, `migrate-down`, `test`, `lint`, `seed`.
5. **Load Test & Target SLO (`k6`):**
   - Skrip di `deploy/k6/queue_load_test.js` mensimulasikan **200 koneksi WS aktif + 50 req/detik REST** selama 2 menit.
   - Target SLO wajib tercapai: **p95 REST latency `< 100 ms`**, **p95 WebSocket event propagation `< 150 ms`**, dan **0 error 5xx**.
