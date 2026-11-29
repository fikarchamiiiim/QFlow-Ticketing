-- QFlow Initial Schema (10 Core Tables + Critical Indexes)

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- 1. branches
CREATE TABLE branches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(20) NOT NULL UNIQUE,
    name VARCHAR(120) NOT NULL,
    address TEXT NOT NULL DEFAULT '',
    timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Jakarta',
    max_recall INT NOT NULL DEFAULT 3 CHECK (max_recall >= 1),
    recall_cooldown_seconds INT NOT NULL DEFAULT 10 CHECK (recall_cooldown_seconds >= 0),
    requeue_grace_minutes INT NOT NULL DEFAULT 60 CHECK (requeue_grace_minutes >= 1),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 2. services
CREATE TABLE services (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    code VARCHAR(30) NOT NULL,
    name VARCHAR(120) NOT NULL,
    prefix VARCHAR(5) NOT NULL,
    avg_service_seconds INT NOT NULL DEFAULT 300 CHECK (avg_service_seconds > 0),
    priority_ratio_limit INT NOT NULL DEFAULT 2 CHECK (priority_ratio_limit >= 1),
    open_time TIME NOT NULL DEFAULT '07:00:00',
    close_time TIME NOT NULL DEFAULT '17:00:00',
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_services_branch_code UNIQUE (branch_id, code),
    CONSTRAINT uq_services_branch_prefix UNIQUE (branch_id, prefix),
    CONSTRAINT chk_services_open_close_time CHECK (close_time > open_time)
);

-- 3. users
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id UUID NULL REFERENCES branches(id) ON DELETE SET NULL,
    username VARCHAR(60) NOT NULL UNIQUE,
    full_name VARCHAR(120) NOT NULL,
    password_hash TEXT NOT NULL,
    role VARCHAR(30) NOT NULL CHECK (role IN ('super_admin', 'branch_admin', 'counter_staff')),
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 4. counters
CREATE TABLE counters (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    code VARCHAR(20) NOT NULL,
    name VARCHAR(80) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'CLOSED' CHECK (status IN ('OPEN', 'PAUSED', 'CLOSED')),
    assigned_user_id UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    current_ticket_id UUID NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_counters_branch_code UNIQUE (branch_id, code)
);

-- 5. counter_services
CREATE TABLE counter_services (
    counter_id UUID NOT NULL REFERENCES counters(id) ON DELETE CASCADE,
    service_id UUID NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    priority_weight INT NOT NULL DEFAULT 1 CHECK (priority_weight >= 1),
    PRIMARY KEY (counter_id, service_id)
);

-- 6. ticket_sequences
CREATE TABLE ticket_sequences (
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    service_id UUID NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    queue_date DATE NOT NULL,
    last_number INT NOT NULL DEFAULT 0 CHECK (last_number >= 0),
    priority_streak INT NOT NULL DEFAULT 0 CHECK (priority_streak >= 0),
    PRIMARY KEY (branch_id, service_id, queue_date)
);

-- 7. ticket_journeys
CREATE TABLE ticket_journeys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    tracking_token VARCHAR(32) NOT NULL UNIQUE,
    visitor_label VARCHAR(100) NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'COMPLETED', 'CANCELLED')),
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ NULL
);

-- 8. tickets
CREATE TABLE tickets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    journey_id UUID NOT NULL REFERENCES ticket_journeys(id) ON DELETE CASCADE,
    service_id UUID NOT NULL REFERENCES services(id) ON DELETE RESTRICT,
    counter_id UUID NULL REFERENCES counters(id) ON DELETE SET NULL,
    transferred_from_ticket_id UUID NULL REFERENCES tickets(id) ON DELETE SET NULL,
    queue_date DATE NOT NULL,
    sequence_number INT NOT NULL CHECK (sequence_number >= 1),
    ticket_number VARCHAR(20) NOT NULL,
    priority VARCHAR(20) NOT NULL DEFAULT 'REGULAR' CHECK (priority IN ('EMERGENCY', 'PRIORITY', 'REGULAR')),
    status VARCHAR(20) NOT NULL DEFAULT 'WAITING' CHECK (status IN ('WAITING', 'CALLED', 'SERVING', 'HOLD', 'SKIPPED', 'COMPLETED', 'TRANSFERRED', 'CANCELLED')),
    recall_count INT NOT NULL DEFAULT 0 CHECK (recall_count >= 0),
    hold_reason TEXT NULL,
    last_called_at TIMESTAMPTZ NULL,
    called_at TIMESTAMPTZ NULL,
    serving_started_at TIMESTAMPTZ NULL,
    held_at TIMESTAMPTZ NULL,
    resumed_at TIMESTAMPTZ NULL,
    skipped_at TIMESTAMPTZ NULL,
    requeued_at TIMESTAMPTZ NULL,
    completed_at TIMESTAMPTZ NULL,
    service_duration_seconds INT NULL CHECK (service_duration_seconds IS NULL OR service_duration_seconds >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_tickets_daily_seq UNIQUE (branch_id, service_id, queue_date, sequence_number)
);

ALTER TABLE counters
    ADD CONSTRAINT fk_counters_current_ticket
    FOREIGN KEY (current_ticket_id) REFERENCES tickets(id) ON DELETE SET NULL;

-- Critical Performance Indexes for tickets
CREATE INDEX idx_tickets_call_next
    ON tickets (branch_id, service_id, queue_date, priority, created_at)
    WHERE status = 'WAITING';

CREATE INDEX idx_tickets_journey
    ON tickets (journey_id, created_at);

CREATE INDEX idx_tickets_analytics
    ON tickets (branch_id, queue_date, status, completed_at);

-- 9. ticket_events (Immutable Audit Log)
CREATE TABLE ticket_events (
    id BIGSERIAL PRIMARY KEY,
    ticket_id UUID NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    event_type VARCHAR(40) NOT NULL,
    from_status VARCHAR(20) NULL,
    to_status VARCHAR(20) NOT NULL,
    actor_type VARCHAR(20) NOT NULL CHECK (actor_type IN ('USER', 'KIOSK', 'IOT', 'SYSTEM')),
    actor_id VARCHAR(64) NOT NULL,
    counter_id UUID NULL REFERENCES counters(id) ON DELETE SET NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 10. iot_devices
CREATE TABLE iot_devices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    device_uid VARCHAR(64) NOT NULL UNIQUE,
    device_type VARCHAR(30) NOT NULL CHECK (device_type IN ('COUNTER_DISPLAY', 'COUNTER_BUTTON', 'KIOSK_PRINTER', 'KIOSK_BUTTON', 'KIOSK_DEVICE', 'DISPLAY_DEVICE')),
    counter_id UUID NULL REFERENCES counters(id) ON DELETE SET NULL,
    auth_secret_hash TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'OFFLINE' CHECK (status IN ('ONLINE', 'OFFLINE')),
    firmware_version VARCHAR(32) NULL,
    last_seen_at TIMESTAMPTZ NULL,
    telemetry JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
