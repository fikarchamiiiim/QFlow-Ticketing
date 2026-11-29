# Dokumen 03 — Sprint Roadmap (QFlow)

Roadmap ini disusun untuk **6 Sprint Mingguan (1 minggu per sprint)**, dioptimalkan untuk pengembang tunggal (*solo developer*) yang ingin membangun sistem berkualitas produksi sekaligus siap dipamerkan sebagai proyek unggulan portfolio.

Struktur perencanaan menggunakan hirarki: **Sprint -> Epic -> User Story (beserta Acceptance Criteria) -> Sub-task**.

---

## Ringkasan Timeline & Target Demo

| Sprint | Durasi | Fokus Utama | Target Demo Akhir Sprint |
| :--- | :--- | :--- | :--- |
| **Sprint 1** | Minggu 1 | Fondasi Monorepo, Infra Docker, Auth RBAC & Master Data | Login admin, kelola cabang/layanan/loket via API & DB ter-migrasi rapi. |
| **Sprint 2** | Minggu 2 | Core Queue Engine, Concurrency Locking & Patient Journey | Cetak tiket atomik, Call Next anti-race, Priority 2:1, Hold, Skip, Transfer antar poli lulus `go test -race`. |
| **Sprint 3** | Minggu 3 | Real-Time WebSocket Engine (Gorilla + Redis Pub/Sub) | 2 instance Go API terhubung ke Redis; event panggilan tiket langsung masuk ke klien WS dalam <150ms. |
| **Sprint 4** | Minggu 4 | SvelteKit Frontend (Kiosk, TV Display + TTS, Staff, QR Tracker) | Demo alur lengkap di browser: ambil tiket di Kiosk -> panggil di Staff -> bunyi di TV -> pantau di HP via QR. |
| **Sprint 5** | Minggu 5 | Integrasi IoT (MQTT Bridge, Go IoT Simulator & Blueprint ESP32) | Tombol simulator/ESP32 memanggil tiket & layar virtual menampilkan nomor + struk ESC/POS tercetak via MQTT. |
| **Sprint 6** | Minggu 6 | Admin Analytics, Observabilitas, Load Test `k6` & Portfolio Launch | Dashboard grafik SLA, metrik Prometheus, laporan load test `k6`, dan 1-command `docker-compose up` siap demo. |

### Definition of Done (DoD) Global
Sebuah *Story* dinyatakan selesai hanya jika:
1. Kode terimplementasi bersih dan lolos `golangci-lint` / `svelte-check`.
2. Unit test / integration test terkait ditulis dan lulus tanpa error (`go test -race ./...`).
3. Migrasi database (jika ada) memiliki file `up.sql` dan `down.sql` yang teruji.
4. Kontrak API/Event terdokumentasi dan diuji manual maupun otomatis.

---

## Sprint 1 (Minggu 1): Foundation, Infrastructure, Auth & Master Data

**Tujuan Sprint:** Menyiapkan lingkungan pengembangan lokal yang deterministik serta fondasi autentikasi multi-branch dan data master.

### Epic 1.1: Monorepo Bootstrap & Local Dev Infrastructure
- **Story 1.1.1 — Setup Struktur Monorepo & Docker Compose Lokal**
  - *Sebagai developer, saya ingin menjalankan PostgreSQL, Redis, dan Eclipse Mosquitto dengan satu perintah agar pengembangan cepat dan konsisten.*
  - **Acceptance Criteria:**
    - `docker-compose up -d` menyalakan PostgreSQL 16, Redis 7, dan Mosquitto 2 dengan status *healthy*.
    - `Makefile` menyediakan target `up`, `down`, `migrate-up`, `migrate-down`, `test`, `lint`, `seed`.
  - **Sub-tasks:**
    - [ ] Inisialisasi struktur folder `/backend`, `/frontend`, `/iot`, `/deploy`, `/docs`.
    - [ ] Buat `docker-compose.yml` dan `.env.example` dengan konfigurasi port & volume persisten.
    - [ ] Buat konfigurasi dasar `deploy/mosquitto/mosquitto.conf` dan `aclfile`.
    - [ ] Setup GitHub Actions CI awal (Go test + build check + Svelte check).

- **Story 1.1.2 — Setup Go Service Skeleton & SQL Migration Pipeline**
  - *Sebagai developer, saya ingin struktur Clean Architecture Go dan migrasi SQL eksplisit agar skema database terkontrol.*
  - **Acceptance Criteria:**
    - Server Gin merespons `GET /healthz` dan `GET /readyz` (cek koneksi PG & Redis).
    - `make migrate-up` dan `make migrate-down` berjalan bersih tanpa error.
  - **Sub-tasks:**
    - [ ] Inisialisasi `go.mod` dengan `gin`, `gorm`, `golang-migrate`, `go-redis`, `godotenv`/`envconfig`.
    - [ ] Tulis `000001_init_schema.up.sql` dan `.down.sql` untuk 10 tabel inti beserta indeks kinerja.
    - [ ] Implementasi loader konfigurasi, `log/slog` logger, dan *graceful shutdown* di `cmd/api/main.go`.

### Epic 1.2: Authentication & Multi-Branch RBAC
- **Story 1.2.1 — Sistem Login JWT & Refresh Token**
  - *Sebagai user (admin/staff), saya ingin login secara aman dan tetap terautentikasi tanpa menyimpan token sensitif di localStorage secara rentan.*
  - **Acceptance Criteria:**
    - `POST /api/v1/auth/login` memverifikasi hash bcrypt/argon2id dan mengembalikan Access Token (15 menit) + Refresh Token di `HttpOnly` cookie.
    - `POST /api/v1/auth/refresh` menerbitkan Access Token baru; `logout` merevokasi token di Redis.
  - **Sub-tasks:**
    - [ ] Buat `UserRepository` dan `AuthService` (hashing password, JWT signing/parsing).
    - [ ] Buat handler `login`, `refresh`, `logout`, dan `/auth/me`.
    - [ ] Tulis unit test untuk skenario password salah, token kedaluwarsa, dan token ter-revoke.

- **Story 1.2.2 — Middleware RBAC & Isolasi Cabang (`Branch Scope`)**
  - *Sebagai sistem, saya harus memastikan `branch_admin` dan `counter_staff` hanya bisa mengakses data cabangnya sendiri.*
  - **Acceptance Criteria:**
    - Request dari `branch_admin` Cabang A ke resource Cabang B ditolak dengan `403 FORBIDDEN`.
    - `super_admin` dapat mengakses seluruh cabang.
  - **Sub-tasks:**
    - [ ] Implementasi `AuthMiddleware()`, `RequireRoles(...)`, dan `BranchScopeMiddleware()`.
    - [ ] Implementasi `DeviceTokenMiddleware()` untuk autentikasi layar Kiosk dan TV Display.

### Epic 1.3: Master Data Cabang, Layanan & Loket
- **Story 1.3.1 — CRUD Cabang, Layanan/Poli & Konfigurasi Jam Buka**
  - *Sebagai admin, saya ingin mengelola cabang dan layanan beserta prefix huruf dan jam operasionalnya.*
  - **Acceptance Criteria:**
    - Validasi menolak `prefix` duplikat dalam cabang yang sama dan menolak `close_time <= open_time`.
    - Pengaturan `timezone`, `max_recall`, dan `priority_ratio_limit` tersimpan dan terbaca benar.
  - **Sub-tasks:**
    - [ ] Implementasi repository, service, dan handler `branches` & `services`.
    - [ ] Tulis unit test validasi input dan keunikan prefix per cabang.

- **Story 1.3.2 — Manajemen Loket & Mapping Layanan (`counter_services`)**
  - *Sebagai branch admin, saya ingin membuat loket dan menentukan layanan apa saja yang dilayani loket tersebut.*
  - **Acceptance Criteria:**
    - Satu loket bisa di-assign ke 1 atau beberapa `service_id`.
    - Petugas dapat mengubah status loket (`OPEN`, `PAUSED`, `CLOSED`).
  - **Sub-tasks:**
    - [ ] Implementasi `CounterRepository`, `CounterService`, dan endpoint `counters` serta `users`.
    - [ ] Buat `cmd/seeder` untuk mengisi 2 cabang demo (*RS Sehat Pusat* & *RS Sehat Selatan*), layanan (*Pendaftaran, Poli Umum, Poli Gigi, Farmasi*), loket, dan akun demo.

---

## Sprint 2 (Minggu 2): Core Queue Engine, Priority, Concurrency & Patient Journey

**Tujuan Sprint:** Membangun mesin antrean inti yang kebal terhadap *race condition* dan mendukung seluruh skenario layanan rumah sakit/publik.

### Epic 2.1: Atomic Ticket Issuance & Daily Sequence Engine
- **Story 2.1.1 — Pengambilan Tiket dengan Nomor Harian Atomik & Idempotency**
  - *Sebagai pengunjung (via Kiosk), saya ingin mendapatkan nomor antrean yang pasti unik dan otomatis kembali ke 001 setiap hari.*
  - **Acceptance Criteria:**
    - Nomor format `{prefix}-{001}` tidak pernah ganda meski 50 request datang bersamaan.
    - Pengiriman ulang dengan `Idempotency-Key` yang sama dalam 60 detik mengembalikan tiket yang sama tanpa membuat baris baru.
    - Permintaan di luar `open_time`–`close_time` cabang ditolak dengan `422 SERVICE_CLOSED`.
  - **Sub-tasks:**
    - [ ] Implementasi `NextSequenceAtomic` menggunakan `INSERT ... ON CONFLICT DO UPDATE ... RETURNING` di PostgreSQL.
    - [ ] Buat generator `tracking_token` kriptografis aman untuk `ticket_journeys`.
    - [ ] Implementasi middleware/helper `Idempotency` berbasis Redis.
    - [ ] Buat endpoint `GET /kiosk/:branchCode/menu` dan `POST /kiosk/:branchCode/tickets`.

### Epic 2.2: Priority Queue & Full Ticket State Machine
- **Story 2.2.1 — Atomic `Call Next` dengan `SKIP LOCKED` & Anti-Starvation (2:1)**
  - *Sebagai petugas loket, saya ingin memanggil antrean berikutnya tanpa bentrok dengan loket lain dan tetap adil antara pasien prioritas dan reguler.*
  - **Acceptance Criteria:**
    - 10 loket yang memanggil `call-next` secara paralel tidak pernah mendapatkan tiket yang sama.
    - Urutan pemanggilan memprioritaskan `EMERGENCY`, lalu menerapkan rasio 2 `PRIORITY` : 1 `REGULAR` (dengan *fallback* jika salah satu kosong).
    - Jika loket masih memegang tiket `CALLED`/`SERVING`, request ditolak dengan `409 COUNTER_BUSY`.
  - **Sub-tasks:**
    - [ ] Implementasi fungsi seleksi prioritas dan update `priority_streak` dalam transaksi `ticket_sequences`.
    - [ ] Implementasi query `SELECT ... FOR UPDATE SKIP LOCKED LIMIT 1` via GORM clauses.
    - [ ] Buat endpoint `POST /counters/:counterId/call-next`.

- **Story 2.2.2 — Aksi Siklus Hidup Lengkap (`Recall`, `Serve`, `Hold`, `Resume`, `Skip`, `Requeue`, `Complete`)**
  - *Sebagai petugas loket, saya membutuhkan kontrol penuh atas setiap kondisi pengunjung di lapangan.*
  - **Acceptance Criteria:**
    - `Recall` ditolak jika `recall_count >= branch.max_recall` atau masih dalam cooldown.
    - `Hold` melepaskan loket sehingga petugas dapat memanggil tiket lain sementara pasien melengkapi berkas.
    - `Resume` mengembalikan tiket `HOLD` ke `SERVING` saat loket idle.
    - `Requeue` hanya diizinkan pada hari yang sama dan dalam `requeue_grace_minutes`.
    - Transisi tidak valid ditolak dengan `409 INVALID_STATE_TRANSITION`.
  - **Sub-tasks:**
    - [ ] Implementasi *state transition guard matrix* di layer `domain`.
    - [ ] Implementasi seluruh method service & handler (`recall`, `serve`, `hold`, `resume`, `skip`, `requeue`, `complete`, `cancel`).
    - [ ] Tulis unit test tabel (*table-driven tests*) untuk setiap kombinasi transisi valid dan invalid.

### Epic 2.3: Multi-Stage Transfer (Patient Journey), ETA & Audit Log
- **Story 2.3.1 — Transfer Antar Layanan dalam 1 Patient Journey**
  - *Sebagai dokter/petugas pendaftaran, saya ingin memindahkan pasien ke poli atau farmasi tanpa membuat pasien kehilangan pelacakan QR awalnya.*
  - **Acceptance Criteria:**
    - `POST /tickets/:id/transfer` menandai tiket saat ini `TRANSFERRED` dan menerbitkan tiket baru di `target_service_id` dengan `journey_id` yang sama.
    - `GET /public/track/:trackingToken` mengembalikan seluruh rangkaian tahap perjalanan pasien secara kronologis.
  - **Sub-tasks:**
    - [ ] Implementasi transaksi `TransferTicket` (update tiket lama + atomic sequence layanan tujuan + insert tiket baru).
    - [ ] Implementasi endpoint `GET /public/track/:trackingToken`.

- **Story 2.3.2 — Kalkulator Estimasi Waktu Tunggu (ETA) & Audit Trail**
  - *Sebagai pengunjung, saya ingin mengetahui perkiraan waktu tunggu secara realistis.*
  - **Acceptance Criteria:**
    - ETA dihitung dari rata-rata 20 tiket selesai terakhir dibagi jumlah loket `OPEN` (fallback ke `service.avg_service_seconds`).
    - Setiap perubahan status tiket tercatat ke `ticket_events` dalam transaksi yang sama.
  - **Sub-tasks:**
    - [ ] Implementasi `ETACalculator` dengan caching singkat di Redis (TTL 10 detik) agar tidak membebani DB.
    - [ ] Pastikan seluruh method mutasi tiket menulis baris `ticket_events`.
    - [ ] Tulis integration test konkurensi menggunakan `testcontainers-go` dan jalankan dengan `go test -race`.

---

## Sprint 3 (Minggu 3): Real-Time WebSocket Engine (Gorilla + Redis Pub/Sub)

**Tujuan Sprint:** Membangun infrastruktur komunikasi *real-time* yang aman, terisolasi per cabang/room, dan siap di-scale secara horizontal.

### Epic 3.1: Gorilla WebSocket Hub, Room Manager & Auth Ticket
- **Story 3.1.1 — Implementasi Gorilla WebSocket Hub & Read/Write Pump**
  - *Sebagai sistem, saya ingin mengelola ratusan koneksi WebSocket secara stabil tanpa kebocoran goroutine.*
  - **Acceptance Criteria:**
    - Mendukung `Ping/Pong` heartbeat (`54s`/`60s`), `WriteWait` `10s`, dan pemutusan otomatis untuk *slow consumer* yang buffer channel-nya penuh.
    - Room terpisah untuk `display`, `staff`, `counter:{id}`, dan `journey:{token}`.
  - **Sub-tasks:**
    - [ ] Implementasi `ws.Hub`, `ws.Client`, `readPump()`, dan `writePump()` dengan `github.com/gorilla/websocket`.
    - [ ] Implementasi registry room berbasis `sync.RWMutex` yang aman dari *data race*.

- **Story 3.1.2 — Short-Lived WebSocket Auth Ticket & Initial `SNAPSHOT_SYNC`**
  - *Sebagai tim keamanan, saya ingin autentikasi WS tidak menaruh JWT di URL dan client langsung sinkron sesaat setelah terhubung.*
  - **Acceptance Criteria:**
    - `POST /api/v1/ws/ticket` menghasilkan tiket acak TTL 30 detik di Redis; tiket langsung hangus setelah dipakai (`GETDEL`).
    - Begitu koneksi `GET /ws?ticket=...` diterima, server mengirim event `SNAPSHOT_SYNC` sesuai tipe room client.
  - **Sub-tasks:**
    - [ ] Implementasi endpoint `POST /api/v1/ws/ticket` dan validasi scope room berdasarkan role/token.
    - [ ] Implementasi `SnapshotService` untuk merangkai state awal display/staff/journey.

### Epic 3.2: Redis Pub/Sub Scaling & Event Integration
- **Story 3.2.1 — Integrasi Event Bus Queue Service -> Redis Pub/Sub -> WS Hub**
  - *Sebagai arsitek sistem, saya ingin broadcast event tetap bekerja meskipun ada lebih dari 1 instance backend Go.*
  - **Acceptance Criteria:**
    - Mutasi tiket di Instance A berhasil diterima oleh klien WebSocket yang terhubung ke Instance B dalam waktu < 150ms.
    - Seluruh event memakai JSON envelope standar (`event_id`, `type`, `branch_id`, `timestamp`, `version`, `payload`).
  - **Sub-tasks:**
    - [ ] Definisikan kontrak event struct di `internal/ws/events.go`.
    - [ ] Implementasi Redis Pub/Sub subscriber & publisher untuk channel `qflow:ws:branch:{branchId}` dan `qflow:ws:journey:{token}`.
    - [ ] Hubungkan seluruh mutasi di `QueueService` dan `CounterService` agar memicu event broadcast setelah transaksi DB *commit*.

### Epic 3.3: Pengujian Konkurensi & Reliabilitas Real-Time
- **Story 3.3.1 — Automated Race & Multi-Instance WebSocket Tests**
  - *Sebagai developer, saya ingin memastikan tidak ada data race pada Hub maupun kegagalan sinkronisasi saat koneksi putus-nyambung.*
  - **Acceptance Criteria:**
    - Simulasi 100 client WS *connect/disconnect* secara acak sambil menerima broadcast lolos `go test -race`.
  - **Sub-tasks:**
    - [ ] Tulis test *stress connect/disconnect* dan *slow consumer eviction* untuk `ws.Hub`.
    - [ ] Tulis test integrasi 2 instance Hub terhubung melalui 1 Redis testcontainer.

---

## Sprint 4 (Minggu 4): SvelteKit Frontend — Operational Apps

**Tujuan Sprint:** Membangun 4 antarmuka operasional utama di SvelteKit (Svelte 5) yang terhubung penuh dengan REST API dan Gorilla WebSocket.

### Epic 4.1: SvelteKit Foundation & Real-Time Store
- **Story 4.1.1 — Setup SvelteKit, Tailwind CSS & WebSocket Client Manager**
  - *Sebagai developer frontend, saya ingin modul WebSocket tunggal yang otomatis reconnect dengan exponential backoff dan resync snapshot.*
  - **Acceptance Criteria:**
    - Saat server dimatikan lalu dinyalakan ulang, UI otomatis meminta tiket WS baru, terhubung kembali, dan menyinkronkan state dari `SNAPSHOT_SYNC`.
    - Token auth dikelola aman dan refresh token berjalan transparan pada HTTP `401`.
  - **Sub-tasks:**
    - [ ] Inisialisasi proyek SvelteKit (TypeScript, Svelte 5, Tailwind CSS).
    - [ ] Buat typed API client (`src/lib/api/client.ts`) dengan auto-refresh interceptor.
    - [ ] Buat `WSClient` (`src/lib/ws/socket.svelte.ts`) dengan state reaktif status koneksi (`CONNECTED`, `RECONNECTING`, `DISCONNECTED`).

### Epic 4.2: Kiosk Touch UI & Public Mobile QR Tracker
- **Story 4.2.1 — Kiosk Layar Sentuh & Struk QR Preview**
  - *Sebagai pengunjung, saya dapat memilih layanan serta kategori prioritas dengan mudah dan mendapatkan nomor + QR Code.*
  - **Acceptance Criteria:**
    - Tombol besar ramah sentuhan, menampilkan jumlah antrean & estimasi tunggu tiap layanan.
    - Layanan yang sedang tutup otomatis nonaktif (*disabled*) dengan keterangan jam operasional.
    - Modal struk menampilkan nomor besar, QR Code SVG, dan otomatis kembali ke menu utama dalam 8 detik.
  - **Sub-tasks:**
    - [ ] Bangun halaman `(kiosk)/kiosk/[branchCode]` dan komponen kartu layanan.
    - [ ] Integrasikan library QR Code generator (client-side SVG) + tombol *print view* browser sebagai fallback.

- **Story 4.2.2 — Mobile QR Tracker untuk Pengunjung**
  - *Sebagai pengunjung, saya ingin memantau giliran saya dan progres perpindahan antar poli langsung dari HP tanpa refresh.*
  - **Acceptance Criteria:**
    - Halaman `/track/[trackingToken]` responsif untuk layar ponsel, memperbarui posisi antrean dan status (`WAITING`, `CALLED`, `SERVING`, `TRANSFERRED`) secara *real-time*.
    - Ketika status berubah menjadi `CALLED`, tampilkan banner mencolok berisi nama loket tujuan beserta getar/notifikasi visual.
  - **Sub-tasks:**
    - [ ] Bangun halaman `(public)/track/[token]` lengkap dengan komponen *timeline journey*.
    - [ ] Hubungkan ke room WS `journey:{token}` dan tampilkan indikator *live connection*.

### Epic 4.3: TV Lobby Display Board & Audio TTS Engine
- **Story 4.3.1 — Layar Display Ruang Tunggu & Sistem Antrean Suara**
  - *Sebagai pengunjung di ruang tunggu, saya dapat melihat dan mendengar panggilan nomor antrean dengan jelas.*
  - **Acceptance Criteria:**
    - Layout *fullscreen* bebas scroll pada resolusi 1080p; kartu nomor yang baru dipanggil berkedip dan naik ke sorotan utama.
    - Tersedia tombol awal "Aktifkan Audio"; panggilan yang datang berdekatan masuk ke antrean suara berurutan (*chime* + `SpeechSynthesis` `id-ID`) tanpa bertabrakan.
  - **Sub-tasks:**
    - [ ] Bangun `src/lib/audio/announcer.ts` (FIFO queue + chime audio + `speechSynthesis` Bahasa Indonesia).
    - [ ] Bangun halaman `(display)/display/[branchCode]` dan komponen kartu loket + daftar tunggu berikutnya.

### Epic 4.4: Staff Counter Workstation
- **Story 4.4.1 — Dashboard Kerja Petugas Loket**
  - *Sebagai petugas loket, saya ingin memproses antrean secara cepat menggunakan tombol maupun shortcut keyboard.*
  - **Acceptance Criteria:**
    - Petugas bisa memilih loket, toggle `OPEN`/`PAUSED`/`CLOSED`, melihat daftar antrean `WAITING` & `HOLD`, serta menjalankan seluruh aksi tiket.
    - Modal `Transfer` memungkinkan pemilihan layanan tujuan dan prioritas sebelum konfirmasi.
    - Timer durasi pelayanan berjalan *real-time* saat status `SERVING`.
  - **Sub-tasks:**
    - [ ] Bangun halaman login `/login` dan halaman `(staff)/staff/counter`.
    - [ ] Implementasi komponen `ActiveTicketPanel`, `WaitingQueueList`, `HoldList`, dan `TransferModal`.
    - [ ] Tambahkan *keyboard shortcuts* (misal `Space`/`Enter` untuk aksi utama dengan konfirmasi aman).

---

## Sprint 5 (Minggu 5): IoT Integration (MQTT, Go Simulator & ESP32 Blueprint)

**Tujuan Sprint:** Menghubungkan ekosistem web dengan dunia fisik melalui broker MQTT, simulator CLI, dan cetak biru firmware ESP32.

### Epic 5.1: Backend MQTT Bridge & IoT Device Management
- **Story 5.1.1 — Paho MQTT Bridge & Handler Status Perangkat (LWT + Heartbeat)**
  - *Sebagai backend, saya harus merespons perintah tombol IoT dan memantau kesehatan perangkat secara otomatis.*
  - **Acceptance Criteria:**
    - Ketika perangkat putus mendadak, pesan LWT `OFFLINE` langsung memperbarui tabel `iot_devices` dan mengirim event `IOT_DEVICE_STATUS` ke WebSocket Admin.
    - Pesan tombol yang dikirim dua kali dalam 2 detik dengan `event_id` sama ter-deduplikasi di Redis.
  - **Sub-tasks:**
    - [ ] Implementasi `internal/mqtt/client.go` dengan auto-reconnect & subscription handler.
    - [ ] Implementasi `CommandHandler` untuk memetakan pesan `.../command` ke `QueueService` (`CALL_NEXT`, `RECALL`, `SKIP`) dan `.../button` ke `IssueTicket`.
    - [ ] Tambahkan hook di `QueueService` agar setiap pembaruan tiket loket menerbitkan payload *Retained* ke `.../counter/{code}/display` dan payload `.../print` saat tiket dicetak dari kiosk fisik.

- **Story 5.1.2 — API Registrasi Perangkat IoT & Keamanan ACL Mosquitto**
  - *Sebagai admin, saya dapat mendaftarkan perangkat IoT baru dan membatasi topik MQTT yang boleh diakses.*
  - **Acceptance Criteria:**
    - `POST /branches/:id/devices` membuat `device_uid` dan `auth_secret`.
    - File ACL Mosquitto membatasi perangkat hanya pada topik `branchCode` dan `device_uid` miliknya.
  - **Sub-tasks:**
    - [ ] Implementasi handler CRUD `iot_devices` & rotasi secret.
    - [ ] Lengkapi konfigurasi autentikasi & ACL Mosquitto di `deploy/mosquitto/`.

### Epic 5.2: Go IoT Device Simulator (`cmd/iot-sim`)
- **Story 5.2.1 — CLI Simulator Loket Display, Tombol Fisik & Thermal Printer**
  - *Sebagai reviewer portfolio tanpa hardware ESP32, saya ingin menjalankan simulasi perangkat IoT nyata hanya lewat terminal.*
  - **Acceptance Criteria:**
    - Menjalankan `go run ./cmd/iot-sim` menghubungkan 3 loket virtual dan 1 printer kiosk virtual ke Mosquitto lengkap dengan LWT dan heartbeat 30 detik.
    - Ketika petugas menekan `Call Next` di web SvelteKit, nomor aktif langsung berubah di terminal simulator.
    - Menekan tombol virtual di terminal simulator memanggil tiket di server dan langsung memperbarui TV Display web.
    - Cetak tiket menampilkan struk ASCII rapi beserta QR text di terminal simulator.
  - **Sub-tasks:**
    - [ ] Bangun `cmd/iot-sim/main.go` dengan antarmuka CLI interaktif (TUI ringan / log terstruktur).
    - [ ] Tambahkan flag untuk simulasi *ungraceful disconnect* (uji LWT) dan *duplicate button press* (uji deduplikasi).

### Epic 5.3: ESP32 Firmware Blueprint & Hardware Documentation
- **Story 5.3.1 — Kerangka Firmware PlatformIO & Panduan Wiring ESP32**
  - *Sebagai engineer IoT, saya memiliki kode dasar siap compile untuk ESP32 guna menggantikan simulator ke perangkat fisik.*
  - **Acceptance Criteria:**
    - Tersedia proyek PlatformIO di `iot/esp32-counter-node/` (`platformio.ini`, `src/main.cpp`, `README.md` wiring pinout).
    - Firmware menerapkan Wi-Fi/MQTT non-blocking reconnect, LWT, hardware button debounce 50ms, tampilan OLED SSD1306, dan bunyi buzzer.
  - **Sub-tasks:**
    - [ ] Buat `iot/esp32-counter-node/platformio.ini` dengan dependensi `PubSubClient`, `ArduinoJson`, `Adafruit SSD1306`.
    - [ ] Tulis `src/main.cpp` dengan komentar jelas untuk konfigurasi Wi-Fi, kredensial MQTT, dan pinout.
    - [ ] Tulis panduan wiring & komponen di `iot/esp32-counter-node/README.md`.

---

## Sprint 6 (Minggu 6): Admin Analytics, Observability, Load Testing & Portfolio Launch

**Tujuan Sprint:** Menyempurnakan portal analitik admin, observabilitas produksi, validasi performa dengan `k6`, dan pengemasan portfolio.

### Epic 6.1: Admin Analytics Portal, Device Monitor & Export
- **Story 6.1.1 — Backend Analytics Aggregation & CSV Export**
  - *Sebagai branch admin, saya ingin melihat metrik kinerja layanan harian dan mengekspor laporan.*
  - **Acceptance Criteria:**
    - Endpoint summary mengembalikan total tiket, rata-rata waktu tunggu, rata-rata durasi layanan, persentase `SKIPPED`, distribusi per jam, dan performa per loket.
    - Endpoint export menghasilkan file CSV yang valid dibuka di Excel/Google Sheets.
  - **Sub-tasks:**
    - [ ] Tulis query agregasi SQL yang terindeks pada `tickets` (`idx_tickets_analytics`).
    - [ ] Implementasi `AnalyticsService`, handler summary, dan streaming `text/csv` writer.

- **Story 6.1.2 — SvelteKit Admin Dashboard & IoT Health Monitor**
  - *Sebagai admin, saya dapat mengelola cabang, layanan, loket, pengguna, melihat grafik SLA, dan memantau status ONLINE/OFFLINE perangkat IoT secara live.*
  - **Acceptance Criteria:**
    - Halaman `/admin` menampilkan KPI cards, grafik jam sibuk, serta tabel perangkat IoT yang statusnya berubah otomatis via WebSocket saat perangkat putus/nyambung.
  - **Sub-tasks:**
    - [ ] Bangun layout & halaman CRUD `(admin)/admin/branches`, `services`, `counters`, `users`.
    - [ ] Bangun halaman `(admin)/admin/analytics` (grafik SVG/Chart.js + tombol Export CSV) dan `devices` monitor.

### Epic 6.2: Observability, Rate Limiting & Load Testing (`k6`)
- **Story 6.2.1 — Prometheus Metrics & Redis Rate Limiter**
  - *Sebagai operator sistem, saya ingin endpoint publik terlindungi dari spam dan performa sistem terpantau.*
  - **Acceptance Criteria:**
    - Endpoint `/metrics` memaparkan metrik HTTP, koneksi WebSocket aktif, dan jumlah tiket.
    - Request melebihi batas pada Kiosk/Tracker mendapat `429 RATE_LIMITED` dengan header `Retry-After`.
  - **Sub-tasks:**
    - [ ] Integrasikan `prometheus/client_golang` pada Gin, WS Hub, dan MQTT Bridge.
    - [ ] Implementasi Redis rate limiter middleware untuk `/kiosk/*` dan `/public/track/*`.

- **Story 6.2.2 — Pengujian Beban (`k6`) & Verifikasi SLO**
  - *Sebagai engineer, saya ingin bukti terukur performa sistem untuk dicantumkan di README portfolio.*
  - **Acceptance Criteria:**
    - Skrip `k6` di `deploy/k6/` mensimulasikan 200 koneksi WS + 50 req/s HTTP selama 2 menit.
    - Hasil memenuhi SLO: p95 HTTP `< 100ms`, p95 WS broadcast `< 150ms`, dan 0 error 5xx.
  - **Sub-tasks:**
    - [ ] Tulis skrip `deploy/k6/queue_load_test.js`.
    - [ ] Jalankan uji beban, analisis query lambat dengan `EXPLAIN ANALYZE`, dan catat metrik hasil uji.

### Epic 6.3: Production Packaging, OpenAPI Docs & Portfolio Showcase
- **Story 6.3.1 — Multi-Stage Dockerfiles, OpenAPI Spec & Dokumentasi Demo**
  - *Sebagai recruiter atau pengguna baru, saya ingin mencoba seluruh sistem QFlow dengan satu perintah dan panduan demo yang jelas.*
  - **Acceptance Criteria:**
    - `docker-compose up --build` menjalankan Backend, Frontend, Postgres, Redis, Mosquitto, serta seeder demo secara otomatis.
    - Dokumentasi OpenAPI/Swagger dapat diakses dan `README.md` root memuat hasil load test, arsitektur, akun demo, serta panduan mencoba Web + IoT Simulator.
  - **Sub-tasks:**
    - [ ] Buat multi-stage `Dockerfile` untuk Go Backend dan SvelteKit Frontend.
    - [ ] Hasilkan spesifikasi OpenAPI 3 (`docs/openapi.yaml` atau `swaggo/swag`).
    - [ ] Rekam video demo singkat / GIF alur 4 layar + IoT Simulator untuk dipasang di `README.md`.

---

## Post-MVP Backlog (Pengembangan Lanjutan Opsional)

Jika proyek telah selesai 6 sprint dan ingin terus dikembangkan lebih jauh:
1. **Notifikasi Omnichannel (WhatsApp / Telegram Bot):** Mengirim pesan otomatis ke pasien saat antrean tersisa 3 nomor lagi.
2. **Multi-Tenant SaaS Isolation:** Penambahan entitas `organizations` dan portal *self-service onboarding* berlangganan.
3. **Appointment Booking Integration:** Menggabungkan antrean *walk-in* Kiosk dengan pasien yang sudah reservasi online (*slot-based scheduling*).
4. **AI / Cloud TTS Cache:** Meng-generate suara panggilan natural Bahasa Indonesia/Daerah sekali dan menyimpan cache MP3 di object storage/lokal agar kualitas audio lebih manusiawi dibanding *browser SpeechSynthesis*.
