# Document 01 — Business Requirements & Flows (QFlow)

This document details the functional requirements, business rules, user roles, ticket *state machine*, and *end-to-end* interaction flows for the **QFlow — Real-Time Queue & Smart Ticketing System**.

---

## 1. Business Overview & Multi-Branch Scope

QFlow is designed to serve **1 institution/organization** (such as a Hospital network or Regional Government agency) that operates **multiple branches or buildings (`Branch`)**. Each branch operates independently with its own opening/closing schedule, services/clinics, counters, staff, and IoT devices, while remaining centrally managed by a Central Admin.

### Operational Entity Hierarchy

1. **Branch:** A physical location unit with a unique `code` (e.g., `RS-JKT`, `RS-BDG`), `timezone` (e.g., `Asia/Jakarta`), as well as operating hours and queue rule configurations.
2. **Service:** A service type within a branch, e.g., *Registration (`A`)*, *General Clinic (`B`)*, *Dental Clinic (`C`)*, *Pharmacy (`F`)*. Each service has a letter `prefix`, an initial average service duration, and ticket issuance operating hours.
3. **Counter:** A physical service point (e.g., *Counter 1*, *Clinic Room 2*). One counter can serve one or more services (*many-to-many* via `counter_services`).
4. **Ticket Journey:** A single visitor session from arrival through completion of all required services (e.g., *Registration -> General Clinic -> Pharmacy*). One *journey* has a single unique `tracking_token` that backs the visitor's **single QR Code**.
5. **Ticket:** An individual queue number for a specific service within a *journey*.

---

## 2. Actors & Access Control Matrix (RBAC)

| Role / Actor | Description | Primary Permissions | Data Scope |
| :--- | :--- | :--- | :--- |
| **`super_admin`** | Central / IT administrator. | CRUD all branches, services, counters, users, and IoT devices; view cross-branch analytics. | All `branch_id`s |
| **`branch_admin`** | Operations head / branch admin. | CRUD services, counters, staff, and IoT devices in their branch; view branch reports & analytics; cancel/requeue problematic tickets. | Restricted to their `branch_id` |
| **`counter_staff`** | Counter officer / clinic nurse / pharmacist. | Open/close/pause counters; call next ticket (`Call Next`), `Recall`, `Serve`, `Hold`, `Resume`, `Skip`, `Requeue`, `Complete`, and `Transfer` to another service. | Restricted to their `branch_id` & assigned counter |
| **`kiosk_device`** | Ticket-printing touchscreen machine (web or hardware). | View active services at the branch and issue new tickets (`WAITING`). | Restricted to 1 `branch_id` via Device Token |
| **`display_device`** | Waiting room TV screen / lobby panel. | Fetch active branch queue *snapshots* and subscribe to *real-time* WebSocket updates. | Restricted to 1 `branch_id` via Device Token |
| **`iot_hardware`** | ESP32 device (desk display, physical buttons, thermal printer). | Publish counter/kiosk button commands and heartbeats via MQTT; receive display/print payloads. | Restricted to `branch_id` & its own MQTT topics (ACL) |
| **`visitor`** | Patient / public visitor (no login required). | View ticket status, *multi-stage journey* progress, queue position, and estimated wait time via QR `tracking_token`. | Only 1 `journey` matching the token |

---

## 3. Ticket Lifecycle & State Machine

Every ticket can only be in **one state** at a time. All state transitions are *atomic* in the database and automatically record an audit trail in the `ticket_events` table.

### State Machine Diagram

```mermaid
stateDiagram-v2
    [*] --> WAITING : Ticket created (Kiosk / Transfer / IoT)

    WAITING --> CALLED : Staff Call Next
    WAITING --> CANCELLED : Cancelled before being called

    CALLED --> CALLED : Staff Recall (recall_count < max_recall)
    CALLED --> SERVING : Visitor arrives (Start Serving)
    CALLED --> SKIPPED : No-show after Recall limit
    CALLED --> CANCELLED : Cancelled by Admin

    SERVING --> HOLD : Temporary pause (complete paperwork/tests)
    SERVING --> COMPLETED : Service fully completed
    SERVING --> TRANSFERRED : Transfer to another service/clinic

    HOLD --> SERVING : Staff Resume service
    HOLD --> SKIPPED : Did not return within time limit
    HOLD --> CANCELLED : Cancelled by Admin

    SKIPPED --> WAITING : Staff Requeue (arrived late)

    COMPLETED --> [*]
    TRANSFERRED --> [*]
    CANCELLED --> [*]
```

### Valid State Transition Table

| From State | Action / Trigger | To State | Actor | Business Validation | Side Effects |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `(none)` | `ISSUE_TICKET` | `WAITING` | Kiosk / IoT / Staff | Branch & service active, within operating hours. | Generate daily number `{prefix}-{NNN}`, create `ticket_journey` if new, broadcast `TICKET_CREATED`. |
| `WAITING` | `CALL_NEXT` | `CALLED` | Staff / IoT Button | Counter status `OPEN`, counter not holding a `CALLED`/`SERVING` ticket, waiting queue available for counter's services. | Lock row with `SKIP LOCKED`, set `counter_id`, `called_at`, `recall_count = 1`, broadcast `TICKET_CALLED` (WS + MQTT). |
| `CALLED` | `RECALL` | `CALLED` | Staff / IoT Button | Ticket is at calling counter; `recall_count < branch.max_recall`. | Increment `recall_count`, update `last_called_at`, broadcast `TICKET_RECALLED` (replay TTS audio). |
| `CALLED` | `START_SERVE` | `SERVING` | Staff | Ticket is at calling counter. | Set `serving_started_at`, calculate wait duration, broadcast `TICKET_SERVING`. |
| `CALLED` | `SKIP` | `SKIPPED` | Staff / IoT Button | Ticket is at calling counter; recommended `recall_count >= max_recall` or staff confirmation. | Release counter to idle, set `skipped_at`, broadcast `TICKET_SKIPPED`. |
| `SERVING` | `HOLD` | `HOLD` | Staff | Ticket is `SERVING` at calling counter. | Release counter to idle so it can call another ticket; record `hold_reason` & `held_at`, broadcast `TICKET_HELD`. |
| `HOLD` | `RESUME` | `SERVING` | Staff | Calling counter is idle (not holding another `CALLED`/`SERVING` ticket). | Rebind ticket to calling `counter_id`, set `resumed_at`, broadcast `TICKET_SERVING`. |
| `HOLD` | `SKIP` | `SKIPPED` | Staff / Admin | Ticket is in `HOLD` status. | Mark `SKIPPED`, broadcast `TICKET_SKIPPED`. |
| `SKIPPED` | `REQUEUE` | `WAITING` | Staff / Admin | Same `queue_date` and within branch grace window (`requeue_grace_minutes`). | Return status to `WAITING`, clear `counter_id`, set `requeued_at`, broadcast `TICKET_REQUEUED`. |
| `SERVING` | `COMPLETE` | `COMPLETED` | Staff | Ticket is `SERVING` at calling counter. | Set `completed_at`, compute `service_duration_seconds`, mark `ticket_journey` as `COMPLETED`, broadcast `TICKET_COMPLETED`. |
| `SERVING` | `TRANSFER` | `TRANSFERRED` | Staff | Ticket is `SERVING`, target service active in same branch (`target_service_id != service_id`). | Old ticket -> `TRANSFERRED` (`completed_at` set); create new ticket in `target_service_id` with same `journey_id` and `transferred_from_ticket_id` set; broadcast `TICKET_TRANSFERRED` + `TICKET_CREATED`. |
| `WAITING` / `CALLED` / `HOLD` | `CANCEL` | `CANCELLED` | Branch/Super Admin | Ticket not yet `COMPLETED` / `TRANSFERRED`. | Set `cancelled_at` & reason, release counter if bound, broadcast `TICKET_CANCELLED`. |

---

## 4. Core Business Rules

### BR-01: Ticket Numbering & Daily Reset
- Queue numbers are formatted as `{service.prefix}-{3_digit_number}` (e.g., `A-001`, `B-014`, `F-102`).
- Numbering is unique per `(branch_id, service_id, queue_date)`.
- `queue_date` is determined using the branch timezone (`branch.timezone`, default `Asia/Jakarta`).
- When the branch's local date rolls over (00:00), numbering automatically restarts from `001` without needing a fragile *cronjob*, because sequences are stored per `queue_date` in the `ticket_sequences` table.

### BR-02: Priority Queue & Anti-Starvation Mechanism
Each ticket has a priority level:
1. **`EMERGENCY` (Level 3):** Emergency / critical patients. Always called first before `PRIORITY` or `REGULAR`.
2. **`PRIORITY` (Level 2):** Elderly (>= 60 years), pregnant women, persons with disabilities, or patients with special needs.
3. **`REGULAR` (Level 1):** General visitors.

**Anti-Starvation Rule (*Weighted Fair Queuing*):**
- To ensure `REGULAR` queues never suffer from *starvation* when `PRIORITY` patients arrive continuously, each service enforces a configurable turn ratio (default **2 `PRIORITY` : 1 `REGULAR`**).
- The system tracks consecutive `PRIORITY` calls (`priority_streak`) per `(branch_id, service_id, queue_date)`:
  - If any `EMERGENCY` ticket is `WAITING`, always call `EMERGENCY` first (ordered by `created_at ASC`).
  - If `priority_streak < 2` and a `PRIORITY` ticket is `WAITING`, call `PRIORITY` and increment `priority_streak + 1`.
  - If `priority_streak >= 2` and a `REGULAR` ticket is `WAITING`, call `REGULAR` and reset `priority_streak = 0`.
  - If the selected category is empty, the system automatically *falls back* to an available category.

### BR-03: Recall Limit, Skip (No-Show) & Requeue
- When a ticket is first called (`Call Next`), `recall_count` is set to `1`.
- Staff can press `Recall` up to `branch.max_recall` times (default `3`).
- A minimum *cooldown* between recalls (e.g., `10 seconds`) prevents audio spam on the TV Display.
- If the visitor still does not appear, staff mark the ticket as `SKIPPED`.
- If the visitor arrives late on the same day and within the branch's grace window (`branch.requeue_grace_minutes`, default `60 minutes`), staff can invoke `Requeue` to return the ticket to `WAITING` (keeping its original number and positioned by `requeued_at`).

### BR-04: Hold & Resume
- Used when a visitor is already at the counter (`SERVING`), but needs to briefly complete an extra requirement (e.g., photocopy ID or take a lab sample).
- `Hold` records a `hold_reason` and frees the counter to serve other visitors without forfeiting the visitor's place.
- When the visitor returns, staff press `Resume` while the counter is idle.

### BR-05: Multi-Stage Transfer (Patient Journey & Single QR)
- Every visitor taking a ticket at a Kiosk automatically receives a `ticket_journeys` entity with a `tracking_token` (a 16–24 character URL-safe random string, not a sequential UUID).
- When stage 1 is complete and the visitor must proceed to another service (e.g., *Registration* -> *General Clinic* -> *Pharmacy*), staff select **Transfer** and choose the target service (and its priority).
- The stage 1 ticket becomes `TRANSFERRED`, and the system automatically issues a new ticket in the target service with the target service's queue number (`B-008`) linked to the same `journey_id`.
- Visitors **only need to scan 1 QR Code** received at the start to view their entire journey history and current queue status in *real-time*.

### BR-06: Estimated Wait Time (ETA)
- The system dynamically calculates wait time per service:
  $$\text{Average Duration (seconds)} = \text{AVG}(\text{service\_duration\_seconds of the last 20 COMPLETED/TRANSFERRED tickets today})$$
  *(If fewer than 3 tickets have completed today, use the default `service.avg_service_seconds`).*
- Active counter count (`active_counters`) = number of `OPEN` counters linked to that `service_id` (minimum `1` to prevent *division by zero*).
- For a ticket at position $P$ in the `WAITING` queue:
  $$\text{ETA (seconds)} = \left\lceil \frac{P}{\text{active\_counters}} \right\rceil \times \text{Average Duration}$$

### BR-07: Operating Hours & Branch Isolation
- Issuing a new ticket at the Kiosk is rejected if the branch's local time is outside `service.open_time` – `service.close_time` or if `service.is_active = false`.
- All API queries, WebSocket rooms, and MQTT topics are isolated by `branch_id` / `branch_code`. Events at the Jakarta Branch never leak to screens or staff at the Bandung Branch.

---

## 5. End-to-End Business Flow Diagrams

### Flow 1: Ticket Issuance (Web Kiosk / IoT Button)

```mermaid
sequenceDiagram
    actor Visitor as Visitor
    participant Kiosk as Kiosk UI / IoT Button
    participant API as Go Backend (Gin + QueueSvc)
    participant DB as PostgreSQL
    participant WS as Gorilla WS Hub
    participant MQTT as Mosquitto Broker
    participant Printer as Thermal Printer / Simulator

    Visitor->>Kiosk: Select Service "General Clinic" + Priority (or press IoT button)
    Kiosk->>API: POST /api/v1/kiosk/{branchCode}/tickets (Idempotency-Key)
    API->>DB: BEGIN TX -> Check service & operating hours
    API->>DB: INSERT/UPDATE ticket_sequences (atomic +1)
    API->>DB: INSERT ticket_journeys + tickets (status=WAITING) + ticket_events
    DB-->>API: Commit (Ticket B-015, tracking_token)
    par Real-Time Broadcast
        API->>WS: Publish TICKET_CREATED (Staff & Display Rooms)
        API->>MQTT: Publish print payload to topic kiosk/.../print
        MQTT-->>Printer: Print receipt B-015 + QR Tracker
    end
    API-->>Kiosk: 201 Created (number B-015, ETA, QR URL)
    Kiosk-->>Visitor: Display & print QR receipt
```

### Flow 2: Calling & Serving by Staff (Web & IoT)

```mermaid
sequenceDiagram
    actor Staff as Counter Staff
    participant CounterUI as Staff UI / IoT Button
    participant API as Go Backend
    participant DB as PostgreSQL
    participant WS as Gorilla WS Hub
    participant TV as TV Lobby Display
    participant LED as ESP32 Desk Display

    Staff->>CounterUI: Click "Call Next" (or press IoT Next button)
    CounterUI->>API: POST /api/v1/counters/{id}/call-next
    API->>DB: BEGIN TX -> Evaluate Priority Streak (2:1)
    API->>DB: SELECT ... FROM tickets WHERE status='WAITING' FOR UPDATE SKIP LOCKED LIMIT 1
    API->>DB: UPDATE tickets SET status='CALLED', counter_id=..., recall_count=1
    API->>DB: INSERT ticket_events (TICKET_CALLED)
    DB-->>API: Commit (B-015 -> Counter 2)
    par Multi-Channel Sync
        API->>WS: Broadcast TICKET_CALLED to display, staff, journey rooms
        WS-->>TV: Update active card "B-015 -> Counter 2" + Play TTS Audio
        API->>MQTT: Publish Retained to .../counter/C2/display
        MQTT-->>LED: Display "B-015" on Counter 2 desk screen
    end
    API-->>CounterUI: 200 OK (ticket B-015 details)

    Note over Staff,LED: Visitor arrives at Counter 2
    Staff->>CounterUI: Click "Start Serving"
    CounterUI->>API: POST /api/v1/tickets/{id}/serve
    API->>DB: UPDATE status='SERVING', serving_started_at=now()
    API->>WS: Broadcast TICKET_SERVING

    Note over Staff,LED: Service completed
    Staff->>CounterUI: Click "Complete"
    CounterUI->>API: POST /api/v1/tickets/{id}/complete
    API->>DB: UPDATE status='COMPLETED', journey='COMPLETED'
    API->>WS: Broadcast TICKET_COMPLETED
    API->>MQTT: Publish idle display "---" (Retained)
```

### Flow 3: Multi-Stage Transfer Between Clinics (General Clinic -> Pharmacy)

```mermaid
sequenceDiagram
    actor Staff as General Clinic Doctor / Nurse
    actor Visitor as Visitor (QR Tracker Open)
    participant UI as Staff Dashboard
    participant API as Go Backend
    participant DB as PostgreSQL
    participant WS as Gorilla WS Hub
    participant Tracker as Mobile QR Tracker

    Staff->>UI: Click "Transfer" -> Select target service "Pharmacy"
    UI->>API: POST /api/v1/tickets/{id}/transfer {target_service_id: Pharmacy}
    API->>DB: BEGIN TX
    API->>DB: UPDATE ticket B-015 SET status='TRANSFERRED', completed_at=now()
    API->>DB: Atomic sequence for Pharmacy -> F-024
    API->>DB: INSERT new ticket F-024 (same journey_id, transferred_from=B-015)
    API->>DB: INSERT ticket_events (TICKET_TRANSFERRED & TICKET_CREATED)
    DB-->>API: Commit
    API->>WS: Broadcast to branch display, staff, & journey:{token} rooms
    WS-->>Tracker: Event TICKET_TRANSFERRED + F-024
    Tracker-->>Visitor: Phone screen updates automatically: "General Clinic Done -> Proceed to Pharmacy (F-024, 3 ahead)"
```

### Flow 4: Connection Recovery (Reconnect & Snapshot Resync)

```mermaid
sequenceDiagram
    participant Client as TV Display / Tracker / Staff UI
    participant API as Go Backend
    participant Redis as Redis Cache
    participant WS as Gorilla WS Hub

    Note over Client,WS: Temporary disconnect due to Wi-Fi drop
    Client->>Client: Detect WS onclose -> Wait Exponential Backoff + Jitter
    Client->>API: POST /api/v1/ws/ticket (request short-lived 30s WS ticket)
    API->>Redis: Store ws_ticket (TTL 30s)
    API-->>Client: 200 OK {ticket}
    Client->>WS: Connect wss://.../ws?ticket=...
    WS->>Redis: Validate & delete single-use ticket (GETDEL)
    WS-->>Client: Send SNAPSHOT_SYNC event (current state of all counters & queues)
    Client->>Client: Overwrite local state with snapshot for 100% sync
```

---

## 6. Summary of the 5 User Interfaces

| Interface | SvelteKit Route | Target Users | Key Features |
| :--- | :--- | :--- | :--- |
| **Kiosk Touch UI** | `/kiosk/[branchCode]` | Lobby visitors | Large touch-friendly buttons, select service & priority category, display ticket number + QR Code, auto-reset to home after 8 seconds. |
| **TV Lobby Display** | `/display/[branchCode]` | Waiting room | High-contrast *fullscreen* layout, active calls per counter, upcoming queue, blink animation on call, *audio chime* + Indonesian TTS (`id-ID`) player, branch info *running text*. |
| **Staff Counter Workstation** | `/staff/counter` | Counter / clinic staff | Select counter & toggle status (`OPEN`, `PAUSED`, `CLOSED`), large action buttons with *keyboard shortcuts*, `WAITING` & `HOLD` lists, cross-service `Transfer` modal, live service duration timer. |
| **Mobile QR Tracker** | `/track/[trackingToken]` | Visitors via phone | No login required, displays active queue number, current status, remaining queue position, estimated wait time (ETA), and multi-clinic *Journey Progress* timeline. |
| **Admin & Analytics Portal** | `/admin` | Branch & Super Admins | Manage branches, services, counters, staff accounts, IoT device list (`ONLINE`/`OFFLINE` indicator), peak-hour charts, wait-time SLA, and CSV export. |
