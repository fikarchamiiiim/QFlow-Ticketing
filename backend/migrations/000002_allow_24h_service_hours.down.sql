ALTER TABLE services ADD CONSTRAINT chk_services_open_close_time CHECK (close_time > open_time);
