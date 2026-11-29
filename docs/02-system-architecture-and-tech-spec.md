# Dokumen 02 — System Architecture & Technical Specification (QFlow)

Dokumen ini merupakan cetak biru teknis (*engineering blueprint*) untuk implementasi **QFlow** menggunakan **Go (Gin, GORM, Gorilla WebSocket, Paho MQTT)**, **PostgreSQL**, **Redis**, **Mosquitto MQTT**, dan **SvelteKit (Svelte 5)**.

---

## 1. Arsitektur Sistem & Keputusan Teknis (ADR)

### Diagram Arsitektur Komponen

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

### Architecture Decision Records (ADR) Ringkas

1. **ADR-01: Memilih MQTT (Mosquitto) + Redis dibanding Apache Kafka**
   - **Konteks:** Sistem membutuhkan komunikasi ke perangkat mikrokontroler IoT (display loket, tombol fisik, thermal printer) serta *broadcast real-time* ke layar web.
   - **Keputusan:** Gunakan **MQTT** untuk komunikasi *Backend <-> IoT* dan **Redis Pub/Sub** untuk sinkronisasi *WebSocket* antar instance backend.
   - **Alasan:** ESP32 memiliki memori terbatas dan tidak dapat berkomunikasi langsung dengan Kafka. MQTT menyediakan *Retained Message* (display loket langsung sinkron saat menyala ulang) dan *Last Will & Testament* (deteksi otomatis device mati). Kafka akan menambah kompleksitas operasional dan konsumsi RAM yang tidak relevan untuk skala ratusan hingga ribuan tiket per hari per cabang.

2. **ADR-02: Gorilla WebSocket + Redis Pub/Sub dengan Room Pattern**
   - **Konteks:** Layar TV Display, Staff Counter, dan QR Tracker perlu pembaruan sub-detik, namun data Cabang A tidak boleh dikirim ke Cabang B, dan backend harus siap dijalankan lebih dari 1 replika.
   - **Keputusan:** Gunakan `github.com/gorilla/websocket` dengan arsitektur **Hub -> Room -> Client**, dihubungkan lewat Redis Pub/Sub per `branch_id`.
   - **Alasan:** Gorilla memberi kendali penuh atas *read/write pump*, *heartbeat ping/pong*, *backpressure* (drop *slow consumer* alih-alih memblokir hub), dan isolasi *room* yang presisi.

3. **ADR-03: GORM + `golang-migrate` + Explicit Row-Level Locking**
   - **Konteks:** Operasi `Call Next Ticket` dan pencetakan nomor antrean sangat rentan terhadap *race condition* jika dua petugas atau dua kiosk bekerja bersamaan.
   - **Keputusan:** Gunakan GORM untuk operasi CRUD/query standar, **`golang-migrate`** (SQL murni) untuk seluruh perubahan skema, dan **`SELECT ... FOR UPDATE SKIP LOCKED`** di dalam transaksi GORM (`db.Transaction`) untuk alokasi tiket.
   - **Alasan:** `AutoMigrate` tidak aman untuk constraint kompleks/indeks parsial di produksi, sedangkan locking eksplisit menjamin tidak pernah ada dua loket yang memanggil tiket yang sama.

---

## 2. Struktur Monorepo & Clean Architecture Go

```text
backend/
├── cmd/
│   ├── api/main.go                  # Entrypoint server (HTTP, WS, MQTT, graceful shutdown)
│   ├── seeder/main.go               # Inisialisasi data demo cabang, layanan, loket, user
│   └── iot-sim/main.go              # CLI simulator perangkat IoT via MQTT
├── internal/
│   ├── config/                      # Env loader & validation
│   ├── domain/                      # Struct entity, enum status, domain errors, interface
│   ├── repository/
│   │   ├── postgres/                # Implementasi GORM + SQL locking
│   │   └── redis/                   # WS ticket store, priority streak, idempotency, rate limit
│   ├── service/                     # Logika bisnis murni (tanpa ketergantungan HTTP/Gin)
│   ├── handler/                     # Gin controllers, request/response DTO, mapping error
│   ├── middleware/                  # JWT auth, RBAC, branch isolation, idempotency, slog
│   ├── ws/                          # Gorilla Hub, Client pump, Room manager, Redis bridge
│   ├── mqtt/                        # Paho client, LWT listener, button command router
│   └── metrics/                     # Prometheus collectors
└── migrations/                      # 000001_init.up.sql, 000001_init.down.sql, dst.
```

---

## 3. Desain Database (PostgreSQL)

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

### Spesifikasi Tabel & Indeks Kritis

1. **`branches`**
   - Kolom: `id UUID PK`, `code VARCHAR(20) UNIQUE NOT NULL`, `name VARCHAR(120) NOT NULL`, `address TEXT`, `timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Jakarta'`, `max_recall INT NOT NULL DEFAULT 3`, `recall_cooldown_seconds INT NOT NULL DEFAULT 10`, `requeue_grace_minutes INT NOT NULL DEFAULT 60`, `is_active BOOLEAN NOT NULL DEFAULT true`, `created_at TIMESTAMPTZ`, `updated_at TIMESTAMPTZ`.

2. **`services`**
   - Kolom: `id UUID PK`, `branch_id UUID FK -> branches(id)`, `code VARCHAR(30) NOT NULL`, `name VARCHAR(120) NOT NULL`, `prefix VARCHAR(5) NOT NULL`, `avg_service_seconds INT NOT NULL DEFAULT 300`, `priority_ratio_limit INT NOT NULL DEFAULT 2`, `open_time TIME NOT NULL DEFAULT '07:00:00'`, `close_time TIME NOT NULL DEFAULT '17:00:00'`, `is_active BOOLEAN NOT NULL DEFAULT true`, `created_at`, `updated_at`.
   - Constraint: `UNIQUE(branch_id, code)`, `UNIQUE(branch_id, prefix)`.

3. **`counters`**
   - Kolom: `id UUID PK`, `branch_id UUID FK -> branches(id)`, `code VARCHAR(20) NOT NULL`, `name VARCHAR(80) NOT NULL`, `status VARCHAR(20) NOT NULL DEFAULT 'CLOSED'` (`OPEN`, `PAUSED`, `CLOSED`), `assigned_user_id UUID NULL FK -> users(id)`, `current_ticket_id UUID NULL`, `created_at`, `updated_at`.
   - Constraint: `UNIQUE(branch_id, code)`.

4. **`counter_services`**
   - Kolom: `counter_id UUID FK -> counters(id) ON DELETE CASCADE`, `service_id UUID FK -> services(id) ON DELETE CASCADE`, `priority_weight INT NOT NULL DEFAULT 1`.
   - Primary Key: `(counter_id, service_id)`.

5. **`users`**
   - Kolom: `id UUID PK`, `branch_id UUID NULL FK -> branches(id)` (`NULL` untuk `super_admin`), `username VARCHAR(60) UNIQUE NOT NULL`, `full_name VARCHAR(120) NOT NULL`, `password_hash TEXT NOT NULL`, `role VARCHAR(30) NOT NULL` (`super_admin`, `branch_admin`, `counter_staff`), `is_active BOOLEAN NOT NULL DEFAULT true`, `created_at`, `updated_at`.

6. **`ticket_sequences`**
   - Kolom: `branch_id UUID NOT NULL`, `service_id UUID NOT NULL`, `queue_date DATE NOT NULL`, `last_number INT NOT NULL DEFAULT 0`, `priority_streak INT NOT NULL DEFAULT 0`.
   - Primary Key: `(branch_id, service_id, queue_date)`.

7. **`ticket_journeys`**
   - Kolom: `id UUID PK`, `branch_id UUID FK -> branches(id)`, `tracking_token VARCHAR(32) UNIQUE NOT NULL`, `visitor_label VARCHAR(100) NULL`, `status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE'` (`ACTIVE`, `COMPLETED`, `CANCELLED`), `started_at TIMESTAMPTZ NOT NULL`, `completed_at TIMESTAMPTZ NULL`.

8. **`tickets`**
   - Kolom: `id UUID PK`, `branch_id UUID FK`, `journey_id UUID FK -> ticket_journeys(id)`, `service_id UUID FK`, `counter_id UUID NULL FK -> counters(id)`, `transferred_from_ticket_id UUID NULL FK -> tickets(id)`, `queue_date DATE NOT NULL`, `sequence_number INT NOT NULL`, `ticket_number VARCHAR(20) NOT NULL`, `priority VARCHAR(20) NOT NULL DEFAULT 'REGULAR'` (`EMERGENCY`, `PRIORITY`, `REGULAR`), `status VARCHAR(20) NOT NULL DEFAULT 'WAITING'`, `recall_count INT NOT NULL DEFAULT 0`, `hold_reason TEXT NULL`, `last_called_at TIMESTAMPTZ NULL`, `called_at TIMESTAMPTZ NULL`, `serving_started_at TIMESTAMPTZ NULL`, `held_at TIMESTAMPTZ NULL`, `resumed_at TIMESTAMPTZ NULL`, `skipped_at TIMESTAMPTZ NULL`, `requeued_at TIMESTAMPTZ NULL`, `completed_at TIMESTAMPTZ NULL`, `service_duration_seconds INT NULL`, `created_at TIMESTAMPTZ NOT NULL`, `updated_at TIMESTAMPTZ NOT NULL`.
   - Unique Constraint: `UNIQUE(branch_id, service_id, queue_date, sequence_number)`.
   - Indeks Kinerja Kritis:
     - `idx_tickets_call_next`: `CREATE INDEX idx_tickets_call_next ON tickets (branch_id, service_id, queue_date, priority, created_at) WHERE status = 'WAITING';`
     - `idx_tickets_journey`: `CREATE INDEX idx_tickets_journey ON tickets (journey_id, created_at);`
     - `idx_tickets_analytics`: `CREATE INDEX idx_tickets_analytics ON tickets (branch_id, queue_date, status, completed_at);`

9. **`ticket_events`** (Immutable Audit Log)
   - Kolom: `id BIGSERIAL PK`, `ticket_id UUID FK -> tickets(id)`, `branch_id UUID NOT NULL`, `event_type VARCHAR(40) NOT NULL`, `from_status VARCHAR(20) NULL`, `to_status VARCHAR(20) NOT NULL`, `actor_type VARCHAR(20) NOT NULL` (`USER`, `KIOSK`, `IOT`, `SYSTEM`), `actor_id VARCHAR(64) NOT NULL`, `counter_id UUID NULL`, `metadata JSONB NOT NULL DEFAULT '{}'`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`.

10. **`iot_devices`**
    - Kolom: `id UUID PK`, `branch_id UUID FK -> branches(id)`, `device_uid VARCHAR(64) UNIQUE NOT NULL`, `device_type VARCHAR(30) NOT NULL` (`COUNTER_DISPLAY`, `COUNTER_BUTTON`, `KIOSK_PRINTER`, `KIOSK_BUTTON`), `counter_id UUID NULL FK -> counters(id)`, `auth_secret_hash TEXT NOT NULL`, `status VARCHAR(20) NOT NULL DEFAULT 'OFFLINE'` (`ONLINE`, `OFFLINE`), `firmware_version VARCHAR(32) NULL`, `last_seen_at TIMESTAMPTZ NULL`, `telemetry JSONB NOT NULL DEFAULT '{}'`, `created_at`, `updated_at`.

---

### Strategi Concurrency & Anti-Race Condition

#### A. Atomic Daily Ticket Sequence
Mencegah nomor ganda meskipun 10 kiosk mencetak tiket secara bersamaan pada milidetik yang sama:

```sql
INSERT INTO ticket_sequences (branch_id, service_id, queue_date, last_number, priority_streak)
VALUES ($1, $2, $3, 1, 0)
ON CONFLICT (branch_id, service_id, queue_date)
DO UPDATE SET last_number = ticket_sequences.last_number + 1
RETURNING last_number;
```

#### B. Atomic `CallNextTicket` dengan `FOR UPDATE SKIP LOCKED` & Anti-Starvation
Di dalam `db.Transaction(func(tx *gorm.DB) error { ... })`:
1. Kunci baris `counters` target (`SELECT ... FROM counters WHERE id = $1 FOR UPDATE`) untuk memastikan loket berstatus `OPEN` dan `current_ticket_id IS NULL`.
2. Kunci baris `ticket_sequences` untuk layanan terkait agar pembaruan `priority_streak` bersifat serial per layanan.
3. Cek apakah ada tiket `EMERGENCY` (`status = 'WAITING'`). Jika ada, pilih tiket tersebut.
4. Jika tidak ada `EMERGENCY`:
   - Bila `priority_streak < priority_ratio_limit` (default `2`), cari tiket `PRIORITY` (`FOR UPDATE SKIP LOCKED LIMIT 1`). Jika ketemu, naikkan `priority_streak + 1`.
   - Bila `priority_streak >= priority_ratio_limit`, cari tiket `REGULAR` (`FOR UPDATE SKIP LOCKED LIMIT 1`). Jika ketemu, reset `priority_streak = 0`.
   - Jika bucket pilihan kosong, lakukan *fallback* ke bucket lain yang tersedia.
5. Contoh klausa GORM untuk pengambilan baris aman tanpa saling menunggu:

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
- **HTTP Kiosk & Counter API:** Mendukung header `Idempotency-Key`. Disimpan di Redis (`qflow:idem:{key}`, TTL 60 detik) beserta response cache agar *double-click* atau *network retry* tidak menerbitkan dua tiket.
- **Tombol IoT MQTT:** Firmware menyertakan `event_id` (UUID/counter lokal) pada payload tombol. Backend memeriksa Redis `SETNX qflow:iot:dedup:{deviceUid}:{eventId} 1 EX 15` sebelum mengeksekusi aksi.

---

## 4. Kontrak REST API

Seluruh endpoint berada di bawah prefix `/api/v1` dan menggunakan format envelope JSON standar:

```json
// Sukses
{
  "data": { ... },
  "meta": { "timestamp": "2026-11-28T08:10:00+07:00", "request_id": "req_9f1a2b" }
}

// Error
{
  "error": {
    "code": "INVALID_STATE_TRANSITION",
    "message": "Tiket B-015 tidak dapat di-Complete karena status saat ini adalah CALLED",
    "details": { "current_status": "CALLED", "expected_status": "SERVING" }
  }
}
```

### Kode Error Standar
`UNAUTHORIZED`, `FORBIDDEN`, `NOT_FOUND`, `VALIDATION_ERROR`, `BRANCH_CLOSED`, `SERVICE_CLOSED`, `QUEUE_EMPTY`, `COUNTER_BUSY`, `COUNTER_NOT_OPEN`, `MAX_RECALL_REACHED`, `RECALL_COOLDOWN`, `INVALID_STATE_TRANSITION`, `REQUEUE_WINDOW_EXPIRED`, `RATE_LIMITED`.

### Mekanisme Autentikasi
- **User (`super_admin`, `branch_admin`, `counter_staff`):** JWT Access Token (`15 menit`) di header `Authorization: Bearer <token>` + Refresh Token (`7 hari`) via `HttpOnly` cookie.
- **Device Web (`kiosk_device`, `display_device`):** Header `X-Device-Token` yang di-generate oleh Admin per perangkat/layar.
- **WebSocket Auth Ticket:** Klien memanggil `POST /api/v1/ws/ticket` (memakai JWT atau `X-Device-Token`, atau publik khusus `tracking_token`) untuk mendapatkan *single-use ticket* acak di Redis berumur **30 detik**. Koneksi `GET /ws?ticket=...` memakai tiket ini agar JWT tidak pernah tercatat di URL log proxy.

### Daftar Endpoint API

#### A. Auth & WebSocket Ticket
| Method | Endpoint | Akses | Deskripsi |
| :--- | :--- | :--- | :--- |
| `POST` | `/auth/login` | Publik | Login username & password, mengembalikan Access Token + Refresh Cookie. |
| `POST` | `/auth/refresh` | Cookie | Memperbarui Access Token. |
| `POST` | `/auth/logout` | Authenticated | Revoke refresh token di Redis. |
| `POST` | `/ws/ticket` | Auth / Device / Tracker | Menerbitkan *short-lived single-use* WS ticket (TTL 30s) sesuai hak akses room. |

#### B. Master Data (Cabang, Layanan, Loket, User)
| Method | Endpoint | Akses | Deskripsi |
| :--- | :--- | :--- | :--- |
| `GET/POST` | `/branches` | `super_admin` | Daftar & tambah cabang. |
| `GET/PATCH` | `/branches/:branchId` | `super_admin`, `branch_admin` | Detail & ubah pengaturan cabang (`max_recall`, `timezone`, dll). |
| `GET/POST` | `/branches/:branchId/services` | Admin / Kiosk / Display | Daftar & tambah layanan/poli cabang. |
| `PATCH/DELETE` | `/services/:serviceId` | `super_admin`, `branch_admin` | Update jam buka, prefix, rasio prioritas, atau nonaktifkan layanan. |
| `GET/POST` | `/branches/:branchId/counters` | Admin / Staff | Daftar & buat loket serta mapping `service_ids`. |
| `PATCH` | `/counters/:counterId` | Admin / Staff | Update nama, mapping layanan, atau status loket (`OPEN`, `PAUSED`, `CLOSED`). |
| `GET/POST` | `/users` | `super_admin`, `branch_admin` | Manajemen akun petugas dan admin cabang. |

#### C. Kiosk & Public QR Tracker
| Method | Endpoint | Akses | Deskripsi |
| :--- | :--- | :--- | :--- |
| `GET` | `/kiosk/:branchCode/menu` | `kiosk_device` / Publik | Daftar layanan aktif, status buka/tutup, jumlah antrean menunggu, dan estimasi tunggu. |
| `POST` | `/kiosk/:branchCode/tickets` | `kiosk_device` / Staff | Terbitkan tiket baru (mendukung `Idempotency-Key`, body: `service_id`, `priority`, `print_slip`). |
| `GET` | `/public/track/:trackingToken` | Publik | Mengambil status *journey* lengkap, tiket aktif, posisi antrean, riwayat poli sebelumnya, dan ETA. |
| `GET` | `/display/:branchCode/snapshot` | `display_device` / Staff | Mengambil snapshot awal loket aktif, 5 panggilan terakhir, dan antrean menunggu per layanan. |

#### D. Counter & Ticket Operations
| Method | Endpoint | Akses | Deskripsi |
| :--- | :--- | :--- | :--- |
| `POST` | `/counters/:counterId/call-next` | `counter_staff` | Memanggil tiket `WAITING` berikutnya secara atomik (`SKIP LOCKED` + anti-starvation). |
| `POST` | `/tickets/:ticketId/recall` | `counter_staff` | Memanggil ulang tiket `CALLED` (cek `max_recall` & cooldown). |
| `POST` | `/tickets/:ticketId/serve` | `counter_staff` | Mengubah `CALLED` -> `SERVING`. |
| `POST` | `/tickets/:ticketId/hold` | `counter_staff` | Mengubah `SERVING` -> `HOLD` (body: `reason`), membebaskan loket. |
| `POST` | `/tickets/:ticketId/resume` | `counter_staff` | Mengubah `HOLD` -> `SERVING` pada loket yang sedang idle. |
| `POST` | `/tickets/:ticketId/skip` | `counter_staff` | Mengubah `CALLED` / `HOLD` -> `SKIPPED`. |
| `POST` | `/tickets/:ticketId/requeue` | `counter_staff` / Admin | Mengembalikan `SKIPPED` -> `WAITING` dalam batas toleransi cabang. |
| `POST` | `/tickets/:ticketId/complete` | `counter_staff` | Menyelesaikan tiket `SERVING` -> `COMPLETED` dan menutup *journey*. |
| `POST` | `/tickets/:ticketId/transfer` | `counter_staff` | Menyelesaikan tahap ini (`TRANSFERRED`) dan membuat tiket lanjutan pada `target_service_id` dalam *journey* yang sama. |
| `POST` | `/tickets/:ticketId/cancel` | `branch_admin`, `super_admin` | Membatalkan tiket bermasalah (`CANCELLED`). |

#### E. IoT Devices & Analytics
| Method | Endpoint | Akses | Deskripsi |
| :--- | :--- | :--- | :--- |
| `GET/POST` | `/branches/:branchId/devices` | Admin | Daftar perangkat IoT (beserta status `ONLINE`/`OFFLINE` & telemetry) dan registrasi device baru. |
| `POST` | `/devices/:deviceId/rotate-secret` | Admin | Regenerasi secret MQTT perangkat. |
| `GET` | `/branches/:branchId/analytics/summary` | Admin | Metrik harian/rentang tanggal: total tiket, rata-rata waktu tunggu, rata-rata durasi layanan, *no-show rate*, *peak hours*. |
| `GET` | `/branches/:branchId/analytics/export` | Admin | Ekspor riwayat tiket & SLA dalam format `text/csv`. |

---

## 5. Desain Real-Time WebSocket (Gorilla WebSocket + Redis Pub/Sub)

### Arsitektur Hub, Room & Parameter Koneksi
Setiap instance backend menjalankan satu `Hub` Gorilla WebSocket yang memetakan client ke dalam **Room**:
- `branch:{branchId}:display` — Khusus TV Lobby Display (menerima panggilan aktif, perubahan loket, ringkasan antrean).
- `branch:{branchId}:staff` — Seluruh petugas di cabang (menerima antrean baru, status loket lain, perangkat IoT).
- `branch:{branchId}:counter:{counterId}` — Spesifik loket tertentu (misal jika petugas menekan tombol IoT fisik, UI web loket tsb ikut sinkron).
- `journey:{trackingToken}` — Room privat untuk ponsel pengunjung yang memindai QR Code.

**Parameter Operasional Gorilla WebSocket:**
- `ReadBufferSize`: `1024`, `WriteBufferSize`: `1024`
- `MaxMessageSize`: `4096` bytes (client terutama hanya mengirim `PING`/ack)
- `WriteWait`: `10 * time.Second`
- `PongWait`: `60 * time.Second`
- `PingPeriod`: `54 * time.Second` (`(PongWait * 9) / 10`)
- `SendChannelBuffer`: `128` pesan per client. Jika channel penuh (*slow consumer*), client diputus secara paksa dan di-unregister agar tidak menahan memori atau memblokir goroutine Hub.

### Skalabilitas Horizontal via Redis Pub/Sub
1. Ketika `QueueService` di **Backend Instance A** mengubah state tiket, ia menerbitkan JSON Event ke Redis channel `qflow:ws:branch:{branchId}` (dan `qflow:ws:journey:{token}` jika relevan).
2. Seluruh instance backend (**Instance A & Instance B**) berlangganan (*subscribe*) ke channel Redis tersebut dan meneruskannya ke client lokal yang terhubung di masing-masing instance.

### Kontrak JSON Event Envelope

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

### Katalog Event Types

| Event Type | Target Room | Trigger | Data Penting pada `payload` |
| :--- | :--- | :--- | :--- |
| `SNAPSHOT_SYNC` | Client baru terkoneksi | Saat koneksi WS berhasil | `counters[]`, `waiting_counts_by_service`, `recent_calls[]`, atau `journey_detail` (untuk tracker). |
| `TICKET_CREATED` | `staff`, `display` | Tiket diterbitkan (Kiosk/IoT/Transfer) | `ticket_id`, `ticket_number`, `service_id`, `priority`, `waiting_count`. |
| `TICKET_CALLED` | `display`, `staff`, `journey` | Petugas `Call Next` | `ticket_number`, `counter`, `service`, `recall_count`, `play_tts: true`. |
| `TICKET_RECALLED` | `display`, `staff`, `journey` | Petugas `Recall` | `ticket_number`, `counter`, `recall_count`, `play_tts: true`. |
| `TICKET_SERVING` | `display`, `staff`, `journey` | `Start Serving` atau `Resume` | `ticket_id`, `ticket_number`, `counter_id`, `serving_started_at`. |
| `TICKET_HELD` | `display`, `staff`, `journey` | Petugas `Hold` | `ticket_id`, `ticket_number`, `hold_reason`. |
| `TICKET_SKIPPED` | `display`, `staff`, `journey` | Petugas `Skip` | `ticket_id`, `ticket_number`, `skipped_at`. |
| `TICKET_REQUEUED` | `staff`, `journey` | Petugas `Requeue` | `ticket_id`, `ticket_number`, `new_position`. |
| `TICKET_COMPLETED` | `display`, `staff`, `journey` | Petugas `Complete` | `ticket_id`, `ticket_number`, `service_duration_seconds`. |
| `TICKET_TRANSFERRED` | `display`, `staff`, `journey` | Petugas `Transfer` | `old_ticket`, `new_ticket`, `target_service`, `eta_seconds`. |
| `COUNTER_STATUS_CHANGED` | `display`, `staff` | Loket `OPEN`/`PAUSED`/`CLOSED` | `counter_id`, `counter_code`, `status`, `active_counters_count`. |
| `IOT_DEVICE_STATUS` | `staff` (admin) | Status LWT / Heartbeat berubah | `device_uid`, `status` (`ONLINE`/`OFFLINE`), `telemetry`. |

---

## 6. Desain Integrasi IoT & Protokol MQTT

### Struktur Topik MQTT, QoS & Retained Policy

| Topik MQTT | Arah | QoS | Retained | Fungsi |
| :--- | :--- | :--- | :--- | :--- |
| `qflow/{branchCode}/counter/{counterCode}/display` | BE -> Device | `1` | **Yes** | Mengirim nomor aktif ke layar LED/OLED loket. `Retained=true` agar perangkat yang baru menyala otomatis menampilkan nomor terakhir. |
| `qflow/{branchCode}/counter/{counterCode}/command` | Device -> BE | `1` | No | Perintah dari tombol fisik di meja loket (`CALL_NEXT`, `RECALL`, `SKIP`). |
| `qflow/{branchCode}/kiosk/{deviceUid}/button` | Device -> BE | `1` | No | Menekan tombol fisik kiosk (misal tombol cepat "Ambil Antrean Umum"). |
| `qflow/{branchCode}/kiosk/{deviceUid}/print` | BE -> Device | `1` | No | Mengirim data struk (nomor, layanan, QR URL, waktu) ke printer thermal ESC/POS. |
| `qflow/{branchCode}/device/{deviceUid}/status` | Device -> BE | `1` | **Yes** | Status koneksi: `ONLINE` saat connect, dan otomatis `OFFLINE` oleh broker via **Last Will & Testament (LWT)** jika device putus mendadak. |
| `qflow/{branchCode}/device/{deviceUid}/heartbeat` | Device -> BE | `0` | No | Telemetri periodik tiap 30 detik (`rssi`, `uptime_sec`, `free_heap`, `fw_version`). |

### Contoh Payload MQTT

**1. Display Loket (`.../counter/C2/display`):**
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

**2. Tombol Fisik Loket (`.../counter/C2/command`):**
```json
{
  "device_uid": "esp32-c2-01",
  "event_id": "btn-000142",
  "action": "CALL_NEXT",
  "ts": 1795828532
}
```

**3. Printer Thermal Kiosk (`.../kiosk/kiosk-01/print`):**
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

**4. Keamanan MQTT:**
- Setiap perangkat memiliki `username` = `device_uid` dan `password` = secret token yang di-hash di database & file password Mosquitto (`mosquitto_passwd` atau plugin auth HTTP/Go).
- **ACL Mosquitto:** Perangkat hanya boleh *publish* ke topik `command`/`button`/`status`/`heartbeat` miliknya sendiri dan hanya boleh *subscribe* ke topik `display`/`print` miliknya sendiri.
- Untuk lingkungan produksi, aktifkan **MQTT over TLS (port 8883)**.

### Go IoT Simulator (`cmd/iot-sim`)
Simulator CLI berbasis Go (`eclipse/paho.mqtt.golang`) yang memungkinkan developer dan reviewer portfolio menguji integrasi IoT penuh tanpa perangkat keras:
- **Mode Multi-Node:** Menjalankan simulasi 3 loket virtual (`C1`, `C2`, `C3`) dan 1 printer kiosk virtual (`kiosk-sim-01`) secara bersamaan.
- **Mode Interaktif Terminal:** Menampilkan panel teks *real-time* nomor di setiap loket, menerima input keyboard (`1` = Call Next Loket 1, `r1` = Recall Loket 1, `k` = Tekan tombol fisik Kiosk), serta mencetak pratinjau struk ASCII + QR Code di terminal saat event `.../print` masuk.
- **Simulasi LWT & Heartbeat:** Mengirim heartbeat rutin tiap 30s dan mendukung perintah `disconnect` mendadak (*ungraceful*) untuk membuktikan mekanisme LWT broker mengubah status perangkat menjadi `OFFLINE` di dashboard admin.

### Blueprint Hardware & Firmware ESP32 (PlatformIO)
- **Komponen:**
  - MCU: `ESP32 DevKit V1` (Wi-Fi bawaan, dukungan TLS & `PubSubClient` / `AsyncMqttClient`).
  - Display: `OLED 0.96" I2C (SSD1306)` atau `MAX7219 8-Digit 7-Segment / Dot Matrix`.
  - Input: 3x *Tactile Push Button* (`CALL_NEXT`, `RECALL`, `SKIP`) dengan *internal pull-up* (`INPUT_PULLUP`) dan *software debounce* 50ms.
  - Feedback: 1x *Active Buzzer* + 1x LED indikator koneksi MQTT.
- **Mapping Pin Dasar (Referensi):**
  - `GPIO 21 (SDA)` & `GPIO 22 (SCL)` -> OLED SSD1306
  - `GPIO 12`, `GPIO 13`, `GPIO 14` -> Tombol `CALL_NEXT`, `RECALL`, `SKIP` (active LOW ke GND)
  - `GPIO 27` -> Buzzer (bunyi singkat saat ada tiket baru dipanggil)
  - `GPIO 2` -> LED Built-in (berkedip lambat saat *reconnecting*, menyala stabil saat MQTT *connected*)
- **Siklus Kerja Firmware:**
  1. Koneksi Wi-Fi -> Sinkron waktu NTP (untuk validasi TLS & timestamp).
  2. Connect MQTT dengan `LWT` diarahkan ke `.../status` (`OFFLINE`, QoS 1, Retained).
  3. Setelah terhubung, publish `ONLINE` ke `.../status` (Retained) dan subscribe ke `.../display`.
  4. Loop utama non-blocking: baca debounce tombol -> kirim `command` JSON dengan `event_id` inkremental -> kirim `heartbeat` tiap 30 detik.

---

## 7. Arsitektur Frontend (SvelteKit / Svelte 5)

### Pemisahan Route Groups
- `src/routes/(kiosk)/kiosk/[branchCode]/+page.svelte`: Layout bersih tanpa navigasi admin, mendukung *fullscreen API*.
- `src/routes/(display)/display/[branchCode]/+page.svelte`: Layout TV 16:9 responsif (grid loket aktif + sidebar daftar tunggu + ticker bawah).
- `src/routes/(staff)/staff/counter/+page.svelte`: Dilindungi auth guard `counter_staff`; memakai Svelte 5 `$state` untuk status loket, daftar `WAITING`, daftar `HOLD`, dan modal `Transfer`.
- `src/routes/(admin)/admin/...`: Dashboard metrik, CRUD master data, monitor perangkat IoT.
- `src/routes/(public)/track/[token]/+page.svelte`: Halaman mobile-first ringan untuk pasien.

### Audio & Text-to-Speech (TTS) Engine pada TV Display
Browser modern memblokir pemutaran audio otomatis sebelum ada interaksi pengguna (*Autoplay Policy*):
- Layar `/display/[branchCode]` menyediakan tombol awal **"Aktifkan Layar & Suara"** (1x klik saat TV dinyalakan oleh petugas pagi hari).
- **Audio Announcement Queue:** Jika dua loket menekan `Call Next` dalam selisih 1 detik, event dimasukkan ke *FIFO Queue* audio di sisi client agar suara tidak saling bertumpuk:
  1. Putar file audio chime singkat (`/audio/dingdong.mp3`).
  2. Panggil `window.speechSynthesis` dengan bahasa `id-ID`: *"Nomor antrean B kosong satu lima, silakan menuju ke Loket dua"*.
  3. Lanjutkan ke item antrean suara berikutnya setelah event `onend` selesai.

---

## 8. Observabilitas, Keamanan, Pengujian & Deployment

- **Structured Logging:** Memakai `log/slog` (format JSON di production) yang menyertakan `request_id`, `branch_id`, `user_id`, dan `latency_ms`.
- **Prometheus Metrics (`/metrics`):**
  - `qflow_http_requests_total` & `qflow_http_request_duration_seconds`
  - `qflow_ws_active_connections` (per `branch_id`)
  - `qflow_tickets_issued_total` & `qflow_ticket_wait_seconds` (histogram)
  - `qflow_mqtt_messages_total` & `qflow_iot_devices_online`
- **Health Checks:**
  - `GET /healthz`: Liveness probe proses Go.
  - `GET /readyz`: Readiness probe memeriksa koneksi aktif ke PostgreSQL, Redis, dan status terhubung ke Broker MQTT.
- **Rate Limiting (Redis Sliding Window / Fixed Window):**
  - `POST /kiosk/*/tickets`: Maksimal 30 req/menit per IP/Device agar tidak disalahgunakan.
  - `GET /public/track/*`: Maksimal 60 req/menit per IP.
- **Strategi Testing & Target SLO:**
  1. **Unit Tests:** Logika priority anti-starvation, validasi state transition, kalkulasi ETA.
  2. **Concurrency Race Tests (`go test -race`):** Simulasi 20 goroutine memanggil `IssueTicket` dan 10 goroutine memanggil `CallNextTicket` secara paralel di PostgreSQL (`testcontainers-go`) untuk membuktikan 0 nomor duplikat dan 0 *double-call*.
  3. **Load Test (`k6`):** Simulasi 200 koneksi WebSocket aktif + 50 req/detik trafik REST. Target **SLO**: p95 REST latency `< 100 ms`, p95 WebSocket event propagation `< 150 ms`.
- **Graceful Shutdown:** Saat menerima `SIGINT`/`SIGTERM`, backend menutup server HTTP (tunggu request aktif maksimal 10 detik), mengirim *close frame* ke seluruh klien WebSocket, memutuskan koneksi MQTT secara bersih, lalu menutup pool Redis dan PostgreSQL.
