# Dokumen 01 — Business Requirements & Alur Bisnis (QFlow)

Dokumen ini menjabarkan kebutuhan fungsional, aturan bisnis, peran pengguna, *state machine* tiket, dan alur interaksi *end-to-end* untuk sistem **QFlow — Real-Time Queue & Smart Ticketing System**.

---

## 1. Ringkasan Bisnis & Cakupan Multi-Branch

QFlow dirancang untuk melayani **1 instansi/organisasi** (misalnya jaringan Rumah Sakit atau Pemerintah Daerah) yang memiliki **banyak cabang atau gedung (`Branch`)**. Setiap cabang beroperasi secara independen dengan jadwal buka/tutup, layanan/poli, loket, petugas, dan perangkat IoT masing-masing, namun tetap terkelola secara terpusat oleh Admin Pusat.

### Hirarki Entitas Operasional

1. **Branch (Cabang / Gedung):** Unit lokasi fisik yang memiliki `code` unik (misal `RS-JKT`, `RS-BDG`), `timezone` (misal `Asia/Jakarta`), serta konfigurasi jam operasional dan aturan antrean.
2. **Service (Layanan / Poli):** Jenis layanan dalam satu cabang, misalnya *Pendaftaran (`A`)*, *Poli Umum (`B`)*, *Poli Gigi (`C`)*, *Farmasi (`F`)*. Setiap layanan memiliki `prefix` huruf, rata-rata durasi layanan awal, serta batas jam penerimaan tiket.
3. **Counter (Loket / Ruang Periksa):** Titik pelayanan fisik (misal *Loket 1*, *Ruang Poli 2*). Satu loket dapat melayani satu atau lebih layanan (*many-to-many* melalui `counter_services`).
4. **Ticket Journey (Perjalanan Pengunjung):** Satu sesi kunjungan pasien dari awal datang hingga selesai seluruh rangkaian layanan (contoh: *Pendaftaran -> Poli Umum -> Farmasi*). Satu *journey* memiliki satu `tracking_token` unik yang menjadi dasar **QR Code tunggal** pengunjung.
5. **Ticket (Nomor Antrean):** Tiket individual pada satu layanan spesifik di dalam sebuah *journey*.

---

## 2. Aktor & Matriks Hak Akses (RBAC)

| Role / Aktor | Deskripsi | Hak Akses Utama | Cakupan Data |
| :--- | :--- | :--- | :--- |
| **`super_admin`** | Administrator tingkat pusat/IT. | CRUD seluruh cabang, layanan, loket, user, perangkat IoT; melihat analitik lintas cabang. | Semua `branch_id` |
| **`branch_admin`** | Kepala operasional / admin cabang. | CRUD layanan, loket, staff, dan perangkat IoT di cabangnya; melihat laporan & analitik cabang; membatalkan/mengatur ulang tiket bermasalah. | Terbatas pada `branch_id` miliknya |
| **`counter_staff`** | Petugas loket / perawat poli / apoteker. | Membuka/menutup/jeda loket; memanggil tiket berikutnya (`Call Next`), `Recall`, `Serve`, `Hold`, `Resume`, `Skip`, `Requeue`, `Complete`, dan `Transfer` ke layanan lain. | Terbatas pada `branch_id` & loket yang ditugaskan |
| **`kiosk_device`** | Mesin layar sentuh cetak tiket (web atau hardware). | Melihat daftar layanan aktif di cabang dan menerbitkan tiket baru (`WAITING`). | Terbatas pada 1 `branch_id` via Device Token |
| **`display_device`** | Layar TV ruang tunggu / panel loby. | Mengambil *snapshot* antrean aktif cabang dan berlangganan pembaruan WebSocket *real-time*. | Terbatas pada 1 `branch_id` via Device Token |
| **`iot_hardware`** | Perangkat ESP32 (Display meja, tombol fisik, printer thermal). | Publish perintah tombol loket/kiosk dan heartbeat via MQTT; menerima payload display/print. | Terbatas pada `branch_id` & topik MQTT miliknya (ACL) |
| **`visitor`** | Pasien / pengunjung umum (tanpa login). | Melihat status tiket, progres *multi-stage journey*, posisi antrean, dan estimasi waktu tunggu via QR `tracking_token`. | Hanya 1 `journey` sesuai token |

---

## 3. Lifecycle & State Machine Tiket

Setiap tiket hanya dapat berada pada **satu status** dalam satu waktu. Seluruh perubahan status bersifat *atomic* di database dan otomatis mencatat jejak audit ke tabel `ticket_events`.

### Diagram State Machine

```mermaid
stateDiagram-v2
    [*] --> WAITING : Tiket dibuat (Kiosk / Transfer / IoT)

    WAITING --> CALLED : Petugas Call Next
    WAITING --> CANCELLED : Dibatalkan sebelum dipanggil

    CALLED --> CALLED : Petugas Recall (recall_count < max_recall)
    CALLED --> SERVING : Pengunjung datang (Start Serving)
    CALLED --> SKIPPED : Tidak hadir setelah batas Recall
    CALLED --> CANCELLED : Dibatalkan Admin

    SERVING --> HOLD : Tunda sementara (lengkapi berkas/tes)
    SERVING --> COMPLETED : Pelayanan selesai total
    SERVING --> TRANSFERRED : Transfer ke layanan/poli lain

    HOLD --> SERVING : Petugas Resume pelayanan
    HOLD --> SKIPPED : Tidak kembali hingga batas waktu
    HOLD --> CANCELLED : Dibatalkan Admin

    SKIPPED --> WAITING : Petugas Requeue (muncul terlambat)

    COMPLETED --> [*]
    TRANSFERRED --> [*]
    CANCELLED --> [*]
```

### Tabel Transisi State yang Valid

| From State | Action / Trigger | To State | Aktor | Validasi Bisnis | Efek Samping |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `(none)` | `ISSUE_TICKET` | `WAITING` | Kiosk / IoT / Staff | Cabang & layanan aktif, masih dalam jam operasional. | Generate nomor harian `{prefix}-{NNN}`, buat `ticket_journey` jika baru, broadcast `TICKET_CREATED`. |
| `WAITING` | `CALL_NEXT` | `CALLED` | Staff / Tombol IoT | Loket status `OPEN`, loket tidak sedang memegang tiket `CALLED`/`SERVING`, tersedia antrean sesuai layanan loket. | Kunci baris dengan `SKIP LOCKED`, isi `counter_id`, `called_at`, `recall_count = 1`, broadcast `TICKET_CALLED` (WS + MQTT). |
| `CALLED` | `RECALL` | `CALLED` | Staff / Tombol IoT | Tiket berada di loket pemanggil; `recall_count < branch.max_recall`. | Increment `recall_count`, perbarui `last_called_at`, broadcast `TICKET_RECALLED` (bunyikan TTS ulang). |
| `CALLED` | `START_SERVE` | `SERVING` | Staff | Tiket berada di loket pemanggil. | Isi `serving_started_at`, hitung wait duration, broadcast `TICKET_SERVING`. |
| `CALLED` | `SKIP` | `SKIPPED` | Staff / Tombol IoT | Tiket berada di loket pemanggil; disarankan `recall_count >= max_recall` atau konfirmasi petugas. | Lepas loket menjadi idle, isi `skipped_at`, broadcast `TICKET_SKIPPED`. |
| `SERVING` | `HOLD` | `HOLD` | Staff | Tiket sedang `SERVING` di loket pemanggil. | Lepas loket menjadi idle agar bisa memanggil tiket lain; catat `hold_reason` & `held_at`, broadcast `TICKET_HELD`. |
| `HOLD` | `RESUME` | `SERVING` | Staff | Loket pemanggil sedang idle (tidak memegang tiket `CALLED`/`SERVING` lain). | Ikat kembali tiket ke `counter_id` pemanggil, isi `resumed_at`, broadcast `TICKET_SERVING`. |
| `HOLD` | `SKIP` | `SKIPPED` | Staff / Admin | Tiket berstatus `HOLD`. | Tandai `SKIPPED`, broadcast `TICKET_SKIPPED`. |
| `SKIPPED` | `REQUEUE` | `WAITING` | Staff / Admin | Masih di tanggal antrean (`queue_date`) yang sama dan dalam batas toleransi cabang (`requeue_grace_minutes`). | Kembalikan status ke `WAITING`, lepas `counter_id`, isi `requeued_at`, broadcast `TICKET_REQUEUED`. |
| `SERVING` | `COMPLETE` | `COMPLETED` | Staff | Tiket sedang `SERVING` di loket pemanggil. | Isi `completed_at`, hitung `service_duration_seconds`, tandai `ticket_journey` sebagai `COMPLETED`, broadcast `TICKET_COMPLETED`. |
| `SERVING` | `TRANSFER` | `TRANSFERRED` | Staff | Tiket sedang `SERVING`, layanan tujuan aktif di cabang yang sama (`target_service_id != service_id`). | Tiket lama -> `TRANSFERRED` (`completed_at` terisi); buat tiket baru di `target_service_id` dengan `journey_id` sama dan `transferred_from_ticket_id` terisi; broadcast `TICKET_TRANSFERRED` + `TICKET_CREATED`. |
| `WAITING` / `CALLED` / `HOLD` | `CANCEL` | `CANCELLED` | Branch/Super Admin | Tiket belum `COMPLETED` / `TRANSFERRED`. | Isi `cancelled_at` & alasan, lepas loket jika terikat, broadcast `TICKET_CANCELLED`. |

---

## 4. Aturan Bisnis Inti (Business Rules)

### BR-01: Penomoran Tiket & Reset Harian
- Nomor antrean diformat sebagai `{service.prefix}-{nomor_3_digit}` (contoh: `A-001`, `B-014`, `F-102`).
- Penomoran bersifat unik per kombinasi `(branch_id, service_id, queue_date)`.
- `queue_date` ditentukan berdasarkan zona waktu cabang (`branch.timezone`, default `Asia/Jakarta`).
- Ketika tanggal lokal cabang berganti (00:00), nomor otomatis dimulai kembali dari `001` tanpa perlu *cronjob* yang rentan gagal, karena urutan disimpan per `queue_date` pada tabel `ticket_sequences`.

### BR-02: Priority Queue & Mekanisme Anti-Starvation
Setiap tiket memiliki tingkat prioritas:
1. **`EMERGENCY` (Level 3):** Pasien gawat darurat / kondisi kritis. Selalu dipanggil paling awal sebelum `PRIORITY` maupun `REGULAR`.
2. **`PRIORITY` (Level 2):** Lansia (>= 60 tahun), ibu hamil, penyandang disabilitas, atau pasien dengan kebutuhan khusus.
3. **`REGULAR` (Level 1):** Pengunjung umum.

**Aturan Anti-Starvation (*Weighted Fair Queuing*):**
- Agar antrean `REGULAR` tidak pernah "kelaparan" (*starvation*) ketika arus pasien `PRIORITY` terus berdatangan, setiap layanan menerapkan rasio giliran yang dapat dikonfigurasi (default **2 `PRIORITY` : 1 `REGULAR`**).
- Sistem melacak jumlah pemanggilan `PRIORITY` berturut-turut (`priority_streak`) per `(branch_id, service_id, queue_date)`:
  - Jika ada tiket `EMERGENCY` berstatus `WAITING`, selalu panggil `EMERGENCY` terlebih dahulu (berdasarkan `created_at ASC`).
  - Jika `priority_streak < 2` dan ada tiket `PRIORITY` berstatus `WAITING`, panggil `PRIORITY` dan naikkan `priority_streak + 1`.
  - Jika `priority_streak >= 2` dan ada tiket `REGULAR` berstatus `WAITING`, panggil `REGULAR` dan reset `priority_streak = 0`.
  - Jika kategori yang terpilih sedang kosong, sistem otomatis *fallback* ke kategori yang tersedia.

### BR-03: Batas Recall, Skip (No-Show) & Requeue
- Saat tiket dipanggil pertama kali (`Call Next`), `recall_count` bernilai `1`.
- Petugas dapat menekan `Recall` hingga maksimal `branch.max_recall` (default `3` kali).
- Terdapat jeda minimal (*cooldown*) antar recall misalnya `10 detik` untuk mencegah spam suara di TV Display.
- Jika pengunjung tetap tidak muncul, petugas menandai tiket sebagai `SKIPPED`.
- Apabila pengunjung datang terlambat masih pada hari yang sama dan dalam jendela toleransi cabang (`branch.requeue_grace_minutes`, default `60 menit`), petugas dapat memanggil aksi `Requeue` sehingga tiket masuk kembali ke status `WAITING` (dengan opsi mempertahankan nomor asli dan diposisikan berdasarkan `requeued_at`).

### BR-04: Hold & Resume
- Berguna saat pengunjung sudah berada di loket (`SERVING`), namun perlu mengurus syarat tambahan sebentar (misal fotokopi KTP atau mengambil sampel lab).
- Aksi `Hold` menyimpan catatan alasan (`hold_reason`), membebaskan loket agar bisa melayani pengunjung lain, namun tidak menggugurkan hak antrean pengunjung tersebut.
- Saat pengunjung kembali, petugas menekan `Resume` ketika loket sedang idle.

### BR-05: Multi-Stage Transfer (Patient Journey & Single QR)
- Setiap pengunjung yang mengambil tiket di Kiosk otomatis dibuatkan satu entitas `ticket_journeys` dengan `tracking_token` (string acak 16-24 karakter yang aman untuk URL, bukan UUID berurutan).
- Ketika proses di layanan tahap 1 selesai dan perlu dilanjutkan ke layanan lain (misalnya *Pendaftaran* -> *Poli Umum* -> *Farmasi*), petugas memilih **Transfer** dan menentukan layanan tujuan (serta prioritasnya).
- Tiket tahap 1 berubah menjadi `TRANSFERRED`, dan sistem otomatis menerbitkan tiket baru di layanan tujuan dengan nomor antrean layanan tujuan (`B-008`) namun tetap terhubung ke `journey_id` yang sama.
- Pengunjung **cukup memindai 1 QR Code** yang diterima sejak awal untuk melihat seluruh tahapan riwayat dan antrean terkininya secara *real-time*.

### BR-06: Estimasi Waktu Tunggu (ETA)
- Sistem menghitung estimasi tunggu per layanan secara dinamis:
  $$\text{Durasi Rata-rata (detik)} = \text{AVG}(\text{service\_duration\_seconds dari 20 tiket COMPLETED/TRANSFERRED terakhir hari ini})$$
  *(Jika belum ada minimal 3 tiket selesai hari ini, gunakan nilai default `service.avg_service_seconds`).*
- Jumlah loket aktif (`active_counters`) = jumlah loket berstatus `OPEN` yang terhubung ke `service_id` tersebut (minimal `1` untuk pembagian agar tidak *division by zero*).
- Untuk tiket pada posisi ke-$P$ di antrean `WAITING`:
  $$\text{ETA (detik)} = \left\lceil \frac{P}{\text{active\_counters}} \right\rceil \times \text{Durasi Rata-rata}$$

### BR-07: Jam Operasional & Isolasi Cabang
- Pengambilan tiket baru di Kiosk ditolak apabila waktu lokal cabang berada di luar `service.open_time` – `service.close_time` atau jika status layanan `is_active = false`.
- Seluruh query API, room WebSocket, dan topik MQTT diisolasi berdasarkan `branch_id` / `branch_code`. Kejadian di Cabang Jakarta tidak pernah bocor ke layar atau petugas di Cabang Bandung.

---

## 5. Diagram Alur Bisnis End-to-End

### Alur 1: Pengambilan Tiket (Kiosk Web / Tombol IoT)

```mermaid
sequenceDiagram
    actor Visitor as Pengunjung
    participant Kiosk as Kiosk UI / Tombol IoT
    participant API as Go Backend (Gin + QueueSvc)
    participant DB as PostgreSQL
    participant WS as Gorilla WS Hub
    participant MQTT as Mosquitto Broker
    participant Printer as Printer Thermal / Simulator

    Visitor->>Kiosk: Pilih Layanan "Poli Umum" + Prioritas (atau tekan tombol IoT)
    Kiosk->>API: POST /api/v1/kiosk/tickets (Idempotency-Key)
    API->>DB: BEGIN TX -> Cek layanan & jam buka
    API->>DB: INSERT/UPDATE ticket_sequences (atomic +1)
    API->>DB: INSERT ticket_journeys + tickets (status=WAITING) + ticket_events
    DB-->>API: Commit (Ticket B-015, tracking_token)
    par Broadcast Real-Time
        API->>WS: Publish TICKET_CREATED (Room Staff & Display)
        API->>MQTT: Publish payload cetak ke topic kiosk/.../print
        MQTT-->>Printer: Cetak struk B-015 + QR Tracker
    end
    API-->>Kiosk: 201 Created (nomor B-015, ETA, QR URL)
    Kiosk-->>Visitor: Tampilkan & cetak struk QR
```

### Alur 2: Pemanggilan & Pelayanan oleh Petugas (Web & IoT)

```mermaid
sequenceDiagram
    actor Staff as Petugas Loket
    participant CounterUI as Staff UI / Tombol IoT
    participant API as Go Backend
    participant DB as PostgreSQL
    participant WS as Gorilla WS Hub
    participant TV as TV Lobby Display
    participant LED as ESP32 Display Meja

    Staff->>CounterUI: Klik "Call Next" (atau tekan tombol Next IoT)
    CounterUI->>API: POST /api/v1/counters/{id}/call-next
    API->>DB: BEGIN TX -> Evaluasi Priority Streak (2:1)
    API->>DB: SELECT ... FROM tickets WHERE status='WAITING' FOR UPDATE SKIP LOCKED LIMIT 1
    API->>DB: UPDATE tickets SET status='CALLED', counter_id=..., recall_count=1
    API->>DB: INSERT ticket_events (TICKET_CALLED)
    DB-->>API: Commit (B-015 -> Loket 2)
    par Sinkronisasi Multi-Channel
        API->>WS: Broadcast TICKET_CALLED ke room display, staff, journey
        WS-->>TV: Update kartu aktif "B-015 -> Loket 2" + Putar Audio TTS
        API->>MQTT: Publish Retained ke .../counter/C2/display
        MQTT-->>LED: Tampilkan "B-015" di layar meja Loket 2
    end
    API-->>CounterUI: 200 OK (detail tiket B-015)

    Note over Staff,LED: Pengunjung tiba di Loket 2
    Staff->>CounterUI: Klik "Start Serving"
    CounterUI->>API: POST /api/v1/tickets/{id}/serve
    API->>DB: UPDATE status='SERVING', serving_started_at=now()
    API->>WS: Broadcast TICKET_SERVING

    Note over Staff,LED: Pelayanan selesai
    Staff->>CounterUI: Klik "Complete"
    CounterUI->>API: POST /api/v1/tickets/{id}/complete
    API->>DB: UPDATE status='COMPLETED', journey='COMPLETED'
    API->>WS: Broadcast TICKET_COMPLETED
    API->>MQTT: Publish display idle "---" (Retained)
```

### Alur 3: Multi-Stage Transfer Antar Poli (Poli Umum -> Farmasi)

```mermaid
sequenceDiagram
    actor Staff as Dokter / Perawat Poli Umum
    actor Visitor as Pengunjung (Buka QR Tracker)
    participant UI as Staff Dashboard
    participant API as Go Backend
    participant DB as PostgreSQL
    participant WS as Gorilla WS Hub
    participant Tracker as Mobile QR Tracker

    Staff->>UI: Klik "Transfer" -> Pilih layanan tujuan "Farmasi"
    UI->>API: POST /api/v1/tickets/{id}/transfer {target_service_id: Farmasi}
    API->>DB: BEGIN TX
    API->>DB: UPDATE tiket B-015 SET status='TRANSFERRED', completed_at=now()
    API->>DB: Atomic sequence layanan Farmasi -> F-024
    API->>DB: INSERT tiket baru F-024 (journey_id sama, transferred_from=B-015)
    API->>DB: INSERT ticket_events (TICKET_TRANSFERRED & TICKET_CREATED)
    DB-->>API: Commit
    API->>WS: Broadcast ke room branch display, staff, & room journey:{token}
    WS-->>Tracker: Event TICKET_TRANSFERRED + F-024
    Tracker-->>Visitor: Layar HP otomatis berubah: "Poli Umum Selesai -> Menuju Farmasi (F-024, sisa 3 antrean)"
```

### Alur 4: Pemulihan Koneksi (Reconnect & Snapshot Resync)

```mermaid
sequenceDiagram
    participant Client as TV Display / Tracker / Staff UI
    participant API as Go Backend
    participant Redis as Redis Cache
    participant WS as Gorilla WS Hub

    Note over Client,WS: Koneksi terputus sementara akibat Wi-Fi drop
    Client->>Client: Deteksi WS onclose -> Tunggu Exponential Backoff + Jitter
    Client->>API: POST /api/v1/ws/ticket (minta short-lived WS ticket 30s)
    API->>Redis: Simpan ws_ticket (TTL 30s)
    API-->>Client: 200 OK {ticket}
    Client->>WS: Connect wss://.../ws?ticket=...
    WS->>Redis: Validasi & hapus single-use ticket (GETDEL)
    WS-->>Client: Kirim event SNAPSHOT_SYNC (state terkini semua loket & antrean)
    Client->>Client: Timpa state lokal dengan snapshot agar 100% sinkron
```

---

## 6. Ringkasan 5 Antarmuka Pengguna

| Antarmuka | Route SvelteKit | Target Pengguna | Fitur Kunci |
| :--- | :--- | :--- | :--- |
| **Kiosk Touch UI** | `/kiosk/[branchCode]` | Pengunjung di lobi | Tombol besar ramah layar sentuh, pilih layanan & kategori prioritas, tampil nomor + QR Code, auto-reset kembali ke beranda setelah 8 detik. |
| **TV Lobby Display** | `/display/[branchCode]` | Ruang tunggu | Layout *fullscreen* kontras tinggi, daftar panggilan aktif per loket, antrean berikutnya, animasi kedip saat dipanggil, pemutar *audio chime* + TTS Bahasa Indonesia (`id-ID`), *running text* informasi cabang. |
| **Staff Counter Workstation** | `/staff/counter` | Petugas loket / poli | Pilih loket & ubah status (`OPEN`, `PAUSED`, `CLOSED`), tombol aksi besar dengan *keyboard shortcut*, daftar antrean `WAITING` & `HOLD`, modal `Transfer` antar layanan, timer durasi pelayanan berjalan. |
| **Mobile QR Tracker** | `/track/[trackingToken]` | Pengunjung via HP | Tanpa login, tampilkan nomor antrean aktif, status saat ini, posisi sisa antrean, estimasi waktu tunggu (ETA), serta *timeline* perjalanan antar poli (*Journey Progress*). |
| **Admin & Analytics Portal** | `/admin` | Branch & Super Admin | Kelola cabang, layanan, loket, akun petugas, daftar perangkat IoT (indikator `ONLINE`/`OFFLINE`), grafik jam tersibuk, SLA waktu tunggu, dan ekspor CSV. |
