-- Customers read their notifications in the mini-program's 消息 page:
-- read_at marks when, and the index serves "my messages, newest first".
BEGIN;
ALTER TABLE notification_logs ADD COLUMN read_at TIMESTAMPTZ;
CREATE INDEX idx_notif_customer ON notification_logs (tenant_id, customer_id, created_at DESC)
  WHERE customer_id IS NOT NULL;
COMMIT;
