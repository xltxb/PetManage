BEGIN;
DROP INDEX IF EXISTS idx_notif_due;
ALTER TABLE notification_logs DROP COLUMN IF EXISTS delivered_via;
DROP TABLE IF EXISTS wx_subscriptions;
DROP TABLE IF EXISTS wechat_mp_followers;
DROP INDEX IF EXISTS idx_customers_unionid;
ALTER TABLE customers DROP COLUMN IF EXISTS wechat_unionid;
COMMIT;
