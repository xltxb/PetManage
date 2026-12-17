-- Multi-tenant, step 3: every insert now names its tenant, so the temporary
-- DEFAULT 1 from 000004 goes. An insert that forgets tenant_id now fails
-- instead of silently landing in the default tenant.

BEGIN;

ALTER TABLE stores ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE users ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE user_store_roles ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE membership_tiers ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE customers ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE wallet_transactions ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE points_transactions ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE pets ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE pet_health_records ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE pet_weight_records ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE service_categories ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE services ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE service_offerings ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE stations ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE appointments ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE appointment_items ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE room_types ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE boarding_rooms ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE boarding_orders ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE boarding_care_logs ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE product_categories ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE products ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE inventory ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE stock_transactions ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE purchase_orders ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE purchase_order_items ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE settlements ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE settlement_items ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE payments ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE notification_logs ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE print_jobs ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE audit_logs ALTER COLUMN tenant_id DROP DEFAULT;
ALTER TABLE system_settings ALTER COLUMN tenant_id DROP DEFAULT;

COMMIT;
