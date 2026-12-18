BEGIN;
DROP INDEX IF EXISTS idx_notif_customer;
ALTER TABLE notification_logs DROP COLUMN IF EXISTS read_at;
COMMIT;
