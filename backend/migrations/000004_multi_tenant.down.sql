-- Undo 000004. Refuses to run once a second tenant exists, since the
-- old installation-wide unique constraints could no longer hold.

BEGIN;

DO $$
BEGIN
  IF (SELECT count(*) FROM tenants) > 1 THEN
    RAISE EXCEPTION 'more than one tenant exists; refusing to drop multi-tenancy';
  END IF;
END $$;

DROP INDEX IF EXISTS idx_stores_tenant;
DROP INDEX IF EXISTS idx_users_tenant;
DROP INDEX IF EXISTS idx_customers_tenant;
DROP INDEX IF EXISTS idx_pets_tenant;
DROP INDEX IF EXISTS idx_products_tenant;
DROP INDEX IF EXISTS idx_services_tenant;
DROP INDEX IF EXISTS idx_membership_tiers_tenant;
DROP INDEX IF EXISTS idx_service_categories_tenant;
DROP INDEX IF EXISTS uq_system_settings_tenant_key;
ALTER TABLE stores DROP CONSTRAINT uq_stores_tenant_code;
ALTER TABLE stores ADD CONSTRAINT stores_code_key UNIQUE (code);
ALTER TABLE users DROP CONSTRAINT uq_users_tenant_username;
ALTER TABLE users ADD CONSTRAINT users_username_key UNIQUE (username);
ALTER TABLE users DROP CONSTRAINT uq_users_tenant_phone;
ALTER TABLE users ADD CONSTRAINT users_phone_key UNIQUE (phone);
ALTER TABLE customers DROP CONSTRAINT uq_customers_tenant_phone;
ALTER TABLE customers ADD CONSTRAINT customers_phone_key UNIQUE (phone);
ALTER TABLE customers DROP CONSTRAINT uq_customers_tenant_wechat_openid;
ALTER TABLE customers ADD CONSTRAINT customers_wechat_openid_key UNIQUE (wechat_openid);
ALTER TABLE membership_tiers DROP CONSTRAINT uq_membership_tiers_tenant_code;
ALTER TABLE membership_tiers ADD CONSTRAINT membership_tiers_code_key UNIQUE (code);
ALTER TABLE service_categories DROP CONSTRAINT uq_service_categories_tenant_code;
ALTER TABLE service_categories ADD CONSTRAINT service_categories_code_key UNIQUE (code);
ALTER TABLE products DROP CONSTRAINT uq_products_tenant_sku;
ALTER TABLE products ADD CONSTRAINT products_sku_key UNIQUE (sku);
ALTER TABLE purchase_orders DROP CONSTRAINT uq_purchase_orders_tenant_code;
ALTER TABLE purchase_orders ADD CONSTRAINT purchase_orders_code_key UNIQUE (code);
ALTER TABLE settlements DROP CONSTRAINT uq_settlements_tenant_code;
ALTER TABLE settlements ADD CONSTRAINT settlements_code_key UNIQUE (code);
DELETE FROM notification_templates WHERE tenant_id IS NOT NULL;
DROP INDEX IF EXISTS uq_notification_templates_tenant;
DROP INDEX IF EXISTS uq_notification_templates_default;
ALTER TABLE notification_templates ADD CONSTRAINT notification_templates_code_channel_key UNIQUE (code, channel);
ALTER TABLE notification_templates DROP COLUMN tenant_id;
ALTER TABLE system_settings DROP COLUMN tenant_id;
ALTER TABLE audit_logs DROP COLUMN tenant_id;
ALTER TABLE print_jobs DROP COLUMN tenant_id;
ALTER TABLE notification_logs DROP COLUMN tenant_id;
ALTER TABLE payments DROP COLUMN tenant_id;
ALTER TABLE settlement_items DROP COLUMN tenant_id;
ALTER TABLE settlements DROP COLUMN tenant_id;
ALTER TABLE purchase_order_items DROP COLUMN tenant_id;
ALTER TABLE purchase_orders DROP COLUMN tenant_id;
ALTER TABLE stock_transactions DROP COLUMN tenant_id;
ALTER TABLE inventory DROP COLUMN tenant_id;
ALTER TABLE products DROP COLUMN tenant_id;
ALTER TABLE product_categories DROP COLUMN tenant_id;
ALTER TABLE boarding_care_logs DROP COLUMN tenant_id;
ALTER TABLE boarding_orders DROP COLUMN tenant_id;
ALTER TABLE boarding_rooms DROP COLUMN tenant_id;
ALTER TABLE room_types DROP COLUMN tenant_id;
ALTER TABLE appointment_items DROP COLUMN tenant_id;
ALTER TABLE appointments DROP COLUMN tenant_id;
ALTER TABLE stations DROP COLUMN tenant_id;
ALTER TABLE service_offerings DROP COLUMN tenant_id;
ALTER TABLE services DROP COLUMN tenant_id;
ALTER TABLE service_categories DROP COLUMN tenant_id;
ALTER TABLE pet_weight_records DROP COLUMN tenant_id;
ALTER TABLE pet_health_records DROP COLUMN tenant_id;
ALTER TABLE pets DROP COLUMN tenant_id;
ALTER TABLE points_transactions DROP COLUMN tenant_id;
ALTER TABLE wallet_transactions DROP COLUMN tenant_id;
ALTER TABLE customers DROP COLUMN tenant_id;
ALTER TABLE membership_tiers DROP COLUMN tenant_id;
ALTER TABLE user_store_roles DROP COLUMN tenant_id;
ALTER TABLE users DROP COLUMN tenant_id;
ALTER TABLE stores DROP COLUMN tenant_id;

DROP TABLE platform_admins;
DROP TABLE tenant_integrations;
DROP TABLE tenants;

COMMIT;
