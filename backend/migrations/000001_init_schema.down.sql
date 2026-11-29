-- Rollback QFlow Initial Schema

ALTER TABLE counters DROP CONSTRAINT IF EXISTS fk_counters_current_ticket;

DROP TABLE IF EXISTS iot_devices;
DROP TABLE IF EXISTS ticket_events;
DROP INDEX IF EXISTS idx_tickets_analytics;
DROP INDEX IF EXISTS idx_tickets_journey;
DROP INDEX IF EXISTS idx_tickets_call_next;
DROP TABLE IF EXISTS tickets;
DROP TABLE IF EXISTS ticket_journeys;
DROP TABLE IF EXISTS ticket_sequences;
DROP TABLE IF EXISTS counter_services;
DROP TABLE IF EXISTS counters;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS services;
DROP TABLE IF EXISTS branches;
