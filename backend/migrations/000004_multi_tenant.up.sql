-- Multi-tenant, step 1 (files/多租户改造方案.md §3 and §9).
--
-- Adds tenants and puts every existing row in the default tenant (id 1).
-- tenant_id gets a temporary DEFAULT 1 so that code which does not yet set
-- it keeps working; a later migration drops the defaults once every insert
-- sets tenant_id itself.

BEGIN;

CREATE TABLE tenants (
  id          BIGSERIAL PRIMARY KEY,
  code        VARCHAR(32) NOT NULL UNIQUE,
  name        VARCHAR(64) NOT NULL,
  status      SMALLINT    NOT NULL DEFAULT 1,  -- 1 active / 2 disabled
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at  TIMESTAMPTZ
);

-- Per-tenant WeChat / SMS settings; secrets are encrypted by the application.
CREATE TABLE tenant_integrations (
  tenant_id   BIGINT      NOT NULL REFERENCES tenants(id),
  kind        VARCHAR(16) NOT NULL,            -- wechat_mini / wechat_mp / sms
  app_id      VARCHAR(64),
  secret_enc  BYTEA,
  extra       JSONB       NOT NULL DEFAULT '{}',
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, kind)
);
CREATE UNIQUE INDEX uq_tenant_integrations_app ON tenant_integrations (kind, app_id) WHERE app_id IS NOT NULL;

-- Platform operators: separate from tenant staff (users).
CREATE TABLE platform_admins (
  id            BIGSERIAL PRIMARY KEY,
  username      VARCHAR(64)  NOT NULL UNIQUE,
  password_hash VARCHAR(255) NOT NULL,
  status        SMALLINT     NOT NULL DEFAULT 1,
  created_at    TIMESTAMPTZ  NOT NULL DEFAULT now()
);

INSERT INTO tenants (id, code, name) VALUES (1, 'default', '默认商户');
SELECT setval('tenants_id_seq', (SELECT max(id) FROM tenants));

ALTER TABLE stores ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE users ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE user_store_roles ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE membership_tiers ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE customers ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE wallet_transactions ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE points_transactions ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE pets ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE pet_health_records ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE pet_weight_records ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE service_categories ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE services ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE service_offerings ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE stations ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE appointments ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE appointment_items ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE room_types ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE boarding_rooms ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE boarding_orders ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE boarding_care_logs ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE product_categories ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE products ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE inventory ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE stock_transactions ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE purchase_orders ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE purchase_order_items ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE settlements ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE settlement_items ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE payments ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE notification_logs ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE print_jobs ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE audit_logs ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);
ALTER TABLE system_settings ADD COLUMN tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES tenants(id);

-- Platform default templates have no tenant; a tenant may override one.
ALTER TABLE notification_templates ADD COLUMN tenant_id BIGINT REFERENCES tenants(id);
ALTER TABLE notification_templates DROP CONSTRAINT notification_templates_code_channel_key;
CREATE UNIQUE INDEX uq_notification_templates_default ON notification_templates (code, channel) WHERE tenant_id IS NULL;
CREATE UNIQUE INDEX uq_notification_templates_tenant ON notification_templates (tenant_id, code, channel) WHERE tenant_id IS NOT NULL;

-- Unique within a tenant instead of across the whole installation.
ALTER TABLE stores DROP CONSTRAINT stores_code_key;
ALTER TABLE stores ADD CONSTRAINT uq_stores_tenant_code UNIQUE (tenant_id, code);
ALTER TABLE users DROP CONSTRAINT users_username_key;
ALTER TABLE users ADD CONSTRAINT uq_users_tenant_username UNIQUE (tenant_id, username);
ALTER TABLE users DROP CONSTRAINT users_phone_key;
ALTER TABLE users ADD CONSTRAINT uq_users_tenant_phone UNIQUE (tenant_id, phone);
ALTER TABLE customers DROP CONSTRAINT customers_phone_key;
ALTER TABLE customers ADD CONSTRAINT uq_customers_tenant_phone UNIQUE (tenant_id, phone);
ALTER TABLE customers DROP CONSTRAINT customers_wechat_openid_key;
ALTER TABLE customers ADD CONSTRAINT uq_customers_tenant_wechat_openid UNIQUE (tenant_id, wechat_openid);
ALTER TABLE membership_tiers DROP CONSTRAINT membership_tiers_code_key;
ALTER TABLE membership_tiers ADD CONSTRAINT uq_membership_tiers_tenant_code UNIQUE (tenant_id, code);
ALTER TABLE service_categories DROP CONSTRAINT service_categories_code_key;
ALTER TABLE service_categories ADD CONSTRAINT uq_service_categories_tenant_code UNIQUE (tenant_id, code);
ALTER TABLE products DROP CONSTRAINT products_sku_key;
ALTER TABLE products ADD CONSTRAINT uq_products_tenant_sku UNIQUE (tenant_id, sku);
ALTER TABLE purchase_orders DROP CONSTRAINT purchase_orders_code_key;
ALTER TABLE purchase_orders ADD CONSTRAINT uq_purchase_orders_tenant_code UNIQUE (tenant_id, code);
ALTER TABLE settlements DROP CONSTRAINT settlements_code_key;
ALTER TABLE settlements ADD CONSTRAINT uq_settlements_tenant_code UNIQUE (tenant_id, code);

-- Tenant-level settings (store_id IS NULL) are unique per tenant.
CREATE UNIQUE INDEX uq_system_settings_tenant_key ON system_settings (tenant_id, key) WHERE store_id IS NULL;

CREATE INDEX idx_stores_tenant ON stores (tenant_id);
CREATE INDEX idx_users_tenant ON users (tenant_id);
CREATE INDEX idx_customers_tenant ON customers (tenant_id);
CREATE INDEX idx_pets_tenant ON pets (tenant_id);
CREATE INDEX idx_products_tenant ON products (tenant_id);
CREATE INDEX idx_services_tenant ON services (tenant_id);
CREATE INDEX idx_membership_tiers_tenant ON membership_tiers (tenant_id);
CREATE INDEX idx_service_categories_tenant ON service_categories (tenant_id);

COMMIT;
