-- =====================================================================
-- 爪迹 PawPrint 宠物店管理 SaaS — 数据库 Schema (PostgreSQL 15+)
-- 约定: 金额 BIGINT(分); 时间 timestamptz(UTC); 软删除 deleted_at;
--       枚举用 varchar + CHECK; 与开发文档 §6 数据模型一一对应。
--
-- 本文件是 backend/migrations 里全部结构迁移按顺序合并的结果
-- （000001 初始结构，000003–000007 后续变更），反映当前的完整结构。
-- 以迁移文件为准；改结构请新增迁移，再同步本文件。
--
-- 多商户：业务表都带 tenant_id（000004），插入必须写明商户（000005），
-- 并开启行级安全（000006），服务须以非超级用户角色连接
-- （backend/deploy/app_role.sql）。演示数据见 seed.sql（即迁移 000002，
-- 须在 000004 之前导入，旧数据会归入默认商户）。
-- =====================================================================
SET client_encoding = 'UTF8';

-- ---------- 通用触发器: 自动维护 updated_at ----------
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN NEW.updated_at = now(); RETURN NEW; END; $$ LANGUAGE plpgsql;

-- =========================== 组织与权限 ===============================
CREATE TABLE stores (
  id           BIGSERIAL PRIMARY KEY,
  code         VARCHAR(32)  NOT NULL UNIQUE,
  name         VARCHAR(64)  NOT NULL,
  timezone     VARCHAR(40)  NOT NULL DEFAULT 'Asia/Shanghai',
  phone        VARCHAR(20),
  address      VARCHAR(255),
  status       SMALLINT     NOT NULL DEFAULT 1,
  created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
  deleted_at   TIMESTAMPTZ
);

CREATE TABLE users (
  id            BIGSERIAL PRIMARY KEY,
  username      VARCHAR(64)  NOT NULL UNIQUE,
  password_hash VARCHAR(255) NOT NULL,
  display_name  VARCHAR(64)  NOT NULL,
  phone         VARCHAR(20)  UNIQUE,
  avatar_text   VARCHAR(4),
  status        SMALLINT     NOT NULL DEFAULT 1,
  last_store_id BIGINT REFERENCES stores(id),
  created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
  deleted_at    TIMESTAMPTZ
);

CREATE TABLE roles (
  id        BIGSERIAL PRIMARY KEY,
  code      VARCHAR(32) NOT NULL UNIQUE,   -- super_admin/store_manager/front_desk/staff/finance
  name      VARCHAR(32) NOT NULL,
  is_system BOOLEAN NOT NULL DEFAULT true,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE permissions (
  id     BIGSERIAL PRIMARY KEY,
  code   VARCHAR(64) NOT NULL UNIQUE,      -- e.g. appointment:create
  module VARCHAR(32) NOT NULL,
  name   VARCHAR(64) NOT NULL
);

CREATE TABLE role_permissions (
  role_id       BIGINT NOT NULL REFERENCES roles(id),
  permission_id BIGINT NOT NULL REFERENCES permissions(id),
  PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE user_store_roles (
  id       BIGSERIAL PRIMARY KEY,
  user_id  BIGINT NOT NULL REFERENCES users(id),
  store_id BIGINT NOT NULL REFERENCES stores(id),
  role_id  BIGINT NOT NULL REFERENCES roles(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (user_id, store_id)
);

-- =========================== 会员与宠物 ===============================
CREATE TABLE membership_tiers (
  id              BIGSERIAL PRIMARY KEY,
  code            VARCHAR(16) NOT NULL UNIQUE,  -- normal/silver/gold/diamond
  name            VARCHAR(32) NOT NULL,
  min_total_spend BIGINT  NOT NULL DEFAULT 0,   -- 达标累计消费(分)
  discount_rate   SMALLINT NOT NULL DEFAULT 100,-- 95 = 95折
  points_rate     NUMERIC(4,2) NOT NULL DEFAULT 1.0,
  sort            SMALLINT NOT NULL DEFAULT 0
);

CREATE TABLE customers (
  id                BIGSERIAL PRIMARY KEY,
  name              VARCHAR(64) NOT NULL,
  phone             VARCHAR(20) NOT NULL UNIQUE,
  gender            SMALLINT NOT NULL DEFAULT 0,
  tier_id           BIGINT REFERENCES membership_tiers(id),
  wallet_balance    BIGINT NOT NULL DEFAULT 0,
  points_balance    BIGINT NOT NULL DEFAULT 0,
  total_spend       BIGINT NOT NULL DEFAULT 0,
  source            SMALLINT NOT NULL DEFAULT 1, -- 1到店/2小程序
  wechat_openid     VARCHAR(64) UNIQUE,
  register_store_id BIGINT REFERENCES stores(id),
  last_visit_at     TIMESTAMPTZ,
  note              TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);

CREATE TABLE wallet_transactions (
  id            BIGSERIAL PRIMARY KEY,
  customer_id   BIGINT NOT NULL REFERENCES customers(id),
  store_id      BIGINT NOT NULL REFERENCES stores(id),
  type          VARCHAR(16) NOT NULL CHECK (type IN ('recharge','consume','refund','adjust')),
  amount        BIGINT NOT NULL,           -- 有符号
  balance_after BIGINT NOT NULL,
  ref_type      VARCHAR(32),
  ref_id        BIGINT,
  operator_id   BIGINT REFERENCES users(id),
  remark        VARCHAR(255),
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_wallet_tx_customer ON wallet_transactions(customer_id, created_at DESC);

CREATE TABLE points_transactions (
  id            BIGSERIAL PRIMARY KEY,
  customer_id   BIGINT NOT NULL REFERENCES customers(id),
  store_id      BIGINT NOT NULL REFERENCES stores(id),
  type          VARCHAR(16) NOT NULL CHECK (type IN ('earn','redeem','adjust','expire')),
  amount        BIGINT NOT NULL,
  balance_after BIGINT NOT NULL,
  ref_type      VARCHAR(32),
  ref_id        BIGINT,
  operator_id   BIGINT REFERENCES users(id),
  remark        VARCHAR(255),
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_points_tx_customer ON points_transactions(customer_id, created_at DESC);

CREATE TABLE pets (
  id          BIGSERIAL PRIMARY KEY,
  customer_id BIGINT NOT NULL REFERENCES customers(id),
  name        VARCHAR(64) NOT NULL,
  species     SMALLINT NOT NULL DEFAULT 1,  -- 1犬/2猫/9其他
  breed       VARCHAR(64),
  gender      SMALLINT NOT NULL DEFAULT 0,
  neutered    BOOLEAN NOT NULL DEFAULT false,
  birthday    DATE,
  weight_g    INT,
  color       VARCHAR(32),
  chip_no     VARCHAR(40),
  blood_type  VARCHAR(16),
  avatar_text VARCHAR(4),
  status      SMALLINT NOT NULL DEFAULT 1,  -- 1正常/2离世/0停用
  note        TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);
CREATE INDEX idx_pets_customer ON pets(customer_id);
CREATE INDEX idx_pets_chip ON pets(chip_no);

CREATE TABLE pet_health_records (
  id           BIGSERIAL PRIMARY KEY,
  pet_id       BIGINT NOT NULL REFERENCES pets(id),
  type         VARCHAR(16) NOT NULL CHECK (type IN ('vaccine','deworm','exam','allergy','other')),
  title        VARCHAR(128) NOT NULL,
  performed_at DATE,
  next_due_at  DATE,
  operator_id  BIGINT REFERENCES users(id),
  detail       TEXT,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_health_due ON pet_health_records(next_due_at) WHERE next_due_at IS NOT NULL;

CREATE TABLE pet_weight_records (
  id          BIGSERIAL PRIMARY KEY,
  pet_id      BIGINT NOT NULL REFERENCES pets(id),
  weight_g    INT NOT NULL,
  recorded_at DATE NOT NULL DEFAULT CURRENT_DATE
);

-- =========================== 服务与预约 ===============================
CREATE TABLE service_categories (
  id    BIGSERIAL PRIMARY KEY,
  code  VARCHAR(16) NOT NULL UNIQUE, -- beauty/wash/medical/boarding/retail
  name  VARCHAR(32) NOT NULL,
  color VARCHAR(16),
  sort  SMALLINT NOT NULL DEFAULT 0
);

CREATE TABLE services (
  id                   BIGSERIAL PRIMARY KEY,
  category_id          BIGINT NOT NULL REFERENCES service_categories(id),
  name                 VARCHAR(64) NOT NULL,
  default_duration_min INT NOT NULL DEFAULT 60,
  default_price        BIGINT NOT NULL DEFAULT 0,
  requires_station     BOOLEAN NOT NULL DEFAULT true,
  status               SMALLINT NOT NULL DEFAULT 1,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);

CREATE TABLE service_offerings (
  id              BIGSERIAL PRIMARY KEY,
  store_id        BIGINT NOT NULL REFERENCES stores(id),
  service_id      BIGINT NOT NULL REFERENCES services(id),
  price           BIGINT NOT NULL,
  duration_min    INT NOT NULL,
  bookable_online BOOLEAN NOT NULL DEFAULT false,
  status          SMALLINT NOT NULL DEFAULT 1,
  UNIQUE (store_id, service_id)
);

CREATE TABLE stations (
  id            BIGSERIAL PRIMARY KEY,
  store_id      BIGINT NOT NULL REFERENCES stores(id),
  name          VARCHAR(64) NOT NULL,
  type          VARCHAR(16) NOT NULL DEFAULT 'general',
  staff_user_id BIGINT REFERENCES users(id),
  color         VARCHAR(16),
  status        SMALLINT NOT NULL DEFAULT 1,
  deleted_at    TIMESTAMPTZ
);
CREATE INDEX idx_stations_store ON stations(store_id);

CREATE TABLE appointments (
  id              BIGSERIAL PRIMARY KEY,
  store_id        BIGINT NOT NULL REFERENCES stores(id),
  customer_id     BIGINT REFERENCES customers(id),
  pet_id          BIGINT REFERENCES pets(id),
  source          SMALLINT NOT NULL DEFAULT 1,
  status          VARCHAR(16) NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending','arrived','in_progress','completed','cancelled','no_show')),
  scheduled_start TIMESTAMPTZ NOT NULL,
  scheduled_end   TIMESTAMPTZ NOT NULL,
  station_id      BIGINT REFERENCES stations(id),
  staff_user_id   BIGINT REFERENCES users(id),
  contact_name    VARCHAR(64),
  contact_phone   VARCHAR(20),
  total_amount    BIGINT NOT NULL DEFAULT 0,
  remark          VARCHAR(255),
  cancelled_reason VARCHAR(255),
  created_by      BIGINT REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);
CREATE INDEX idx_appt_store_time ON appointments(store_id, scheduled_start);
CREATE INDEX idx_appt_station_time ON appointments(station_id, scheduled_start, scheduled_end);

CREATE TABLE appointment_items (
  id                  BIGSERIAL PRIMARY KEY,
  appointment_id      BIGINT NOT NULL REFERENCES appointments(id),
  service_offering_id BIGINT NOT NULL REFERENCES service_offerings(id),
  service_name        VARCHAR(64) NOT NULL,
  price               BIGINT NOT NULL,
  duration_min        INT NOT NULL,
  station_id          BIGINT REFERENCES stations(id)
);

-- =========================== 寄养业务 =================================
CREATE TABLE room_types (
  id              BIGSERIAL PRIMARY KEY,
  store_id        BIGINT NOT NULL REFERENCES stores(id),
  code            VARCHAR(16) NOT NULL, -- small/medium/large/cat/suite
  name            VARCHAR(32) NOT NULL,
  price_per_night BIGINT NOT NULL,
  capacity        INT NOT NULL DEFAULT 0,
  sort            SMALLINT NOT NULL DEFAULT 0,
  UNIQUE (store_id, code)
);

CREATE TABLE boarding_rooms (
  id           BIGSERIAL PRIMARY KEY,
  store_id     BIGINT NOT NULL REFERENCES stores(id),
  room_type_id BIGINT NOT NULL REFERENCES room_types(id),
  code         VARCHAR(16) NOT NULL,  -- S01...
  status       VARCHAR(16) NOT NULL DEFAULT 'free'
               CHECK (status IN ('free','occupied','cleaning','maintenance')),
  sort         SMALLINT NOT NULL DEFAULT 0,
  UNIQUE (store_id, code)
);

CREATE TABLE boarding_orders (
  id                  BIGSERIAL PRIMARY KEY,
  store_id            BIGINT NOT NULL REFERENCES stores(id),
  customer_id         BIGINT NOT NULL REFERENCES customers(id),
  pet_id              BIGINT NOT NULL REFERENCES pets(id),
  room_id             BIGINT REFERENCES boarding_rooms(id),
  room_type_snapshot  VARCHAR(32) NOT NULL,
  price_per_night     BIGINT NOT NULL,
  status              VARCHAR(16) NOT NULL DEFAULT 'booked'
                      CHECK (status IN ('booked','checked_in','checked_out','cancelled')),
  source              SMALLINT NOT NULL DEFAULT 1,
  planned_check_in    TIMESTAMPTZ NOT NULL,
  planned_check_out   TIMESTAMPTZ NOT NULL,
  actual_check_in     TIMESTAMPTZ,
  actual_check_out    TIMESTAMPTZ,
  nights              INT,
  total_amount        BIGINT,
  settlement_id       BIGINT,
  remark              TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);
CREATE INDEX idx_boarding_store_status ON boarding_orders(store_id, status);

CREATE TABLE boarding_care_logs (
  id                BIGSERIAL PRIMARY KEY,
  boarding_order_id BIGINT NOT NULL REFERENCES boarding_orders(id),
  store_id          BIGINT NOT NULL REFERENCES stores(id),
  task              VARCHAR(16) NOT NULL CHECK (task IN ('feeding','walking','medication','photo')),
  status            VARCHAR(8) NOT NULL DEFAULT 'pending' CHECK (status IN ('done','pending')),
  done_at           TIMESTAMPTZ,
  operator_id       BIGINT REFERENCES users(id),
  note              VARCHAR(255),
  photo_url         VARCHAR(255),
  log_date          DATE NOT NULL DEFAULT CURRENT_DATE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_care_order_date ON boarding_care_logs(boarding_order_id, log_date);

-- =========================== 商品与库存 ===============================
CREATE TABLE product_categories (
  id       BIGSERIAL PRIMARY KEY,
  store_id BIGINT REFERENCES stores(id),
  name     VARCHAR(32) NOT NULL,
  sort     SMALLINT NOT NULL DEFAULT 0
);

CREATE TABLE products (
  id          BIGSERIAL PRIMARY KEY,
  name        VARCHAR(64) NOT NULL,
  category_id BIGINT REFERENCES product_categories(id),
  sku         VARCHAR(64) UNIQUE,
  unit        VARCHAR(8),
  spec        VARCHAR(64),
  price       BIGINT NOT NULL DEFAULT 0,
  cost        BIGINT,
  status      SMALLINT NOT NULL DEFAULT 1,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  deleted_at TIMESTAMPTZ
);

CREATE TABLE inventory (
  id           BIGSERIAL PRIMARY KEY,
  store_id     BIGINT NOT NULL REFERENCES stores(id),
  product_id   BIGINT NOT NULL REFERENCES products(id),
  quantity     INT NOT NULL DEFAULT 0,
  safety_stock INT NOT NULL DEFAULT 0,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (store_id, product_id)
);

CREATE TABLE stock_transactions (
  id            BIGSERIAL PRIMARY KEY,
  store_id      BIGINT NOT NULL REFERENCES stores(id),
  product_id    BIGINT NOT NULL REFERENCES products(id),
  type          VARCHAR(16) NOT NULL
                CHECK (type IN ('purchase_in','sale_out','service_out','adjust','transfer')),
  quantity      INT NOT NULL,         -- 有符号
  balance_after INT NOT NULL,
  ref_type      VARCHAR(32),
  ref_id        BIGINT,
  operator_id   BIGINT REFERENCES users(id),
  remark        VARCHAR(255),
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_stock_tx ON stock_transactions(store_id, product_id, created_at DESC);

CREATE TABLE purchase_orders (
  id          BIGSERIAL PRIMARY KEY,
  store_id    BIGINT NOT NULL REFERENCES stores(id),
  code        VARCHAR(32) NOT NULL UNIQUE,
  status      VARCHAR(16) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','received')),
  total_cost  BIGINT NOT NULL DEFAULT 0,
  operator_id BIGINT REFERENCES users(id),
  received_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE purchase_order_items (
  id                BIGSERIAL PRIMARY KEY,
  purchase_order_id BIGINT NOT NULL REFERENCES purchase_orders(id),
  product_id        BIGINT NOT NULL REFERENCES products(id),
  quantity          INT NOT NULL,
  cost              BIGINT NOT NULL
);

-- =========================== 结算与财务 ===============================
CREATE TABLE settlements (
  id              BIGSERIAL PRIMARY KEY,
  store_id        BIGINT NOT NULL REFERENCES stores(id),
  code            VARCHAR(32) NOT NULL UNIQUE,
  customer_id     BIGINT REFERENCES customers(id),
  biz_type        VARCHAR(16) NOT NULL
                  CHECK (biz_type IN ('service','boarding','retail','recharge','mixed')),
  status          VARCHAR(16) NOT NULL DEFAULT 'unpaid'
                  CHECK (status IN ('unpaid','paid','refunded','void')),
  total_amount    BIGINT NOT NULL DEFAULT 0,
  discount_amount BIGINT NOT NULL DEFAULT 0,
  paid_amount     BIGINT NOT NULL DEFAULT 0,
  operator_id     BIGINT REFERENCES users(id),
  paid_at         TIMESTAMPTZ,
  remark          VARCHAR(255),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_settle_store_time ON settlements(store_id, created_at DESC);
CREATE INDEX idx_settle_paid ON settlements(store_id, paid_at) WHERE status='paid';

CREATE TABLE settlement_items (
  id           BIGSERIAL PRIMARY KEY,
  settlement_id BIGINT NOT NULL REFERENCES settlements(id),
  source_type  VARCHAR(16) NOT NULL CHECK (source_type IN ('appointment','boarding_order','product','recharge')),
  source_id    BIGINT,
  name         VARCHAR(128) NOT NULL,
  unit_price   BIGINT NOT NULL,
  quantity     INT NOT NULL DEFAULT 1,
  amount       BIGINT NOT NULL
);

CREATE TABLE payments (
  id            BIGSERIAL PRIMARY KEY,
  settlement_id BIGINT NOT NULL REFERENCES settlements(id),
  method        VARCHAR(16) NOT NULL CHECK (method IN ('wechat','alipay','pos','cash','wallet')),
  amount        BIGINT NOT NULL,
  status        VARCHAR(16) NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending','success','failed','refunded')),
  trade_no      VARCHAR(64),
  paid_at       TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- =========================== 通知/打印/审计/设置 ======================
CREATE TABLE notification_templates (
  id      BIGSERIAL PRIMARY KEY,
  code    VARCHAR(32) NOT NULL,
  channel VARCHAR(16) NOT NULL CHECK (channel IN ('inapp','sms','wechat_mp')),
  title   VARCHAR(128),
  content TEXT NOT NULL,
  status  SMALLINT NOT NULL DEFAULT 1,
  UNIQUE (code, channel)
);

CREATE TABLE notification_logs (
  id            BIGSERIAL PRIMARY KEY,
  store_id      BIGINT REFERENCES stores(id),
  customer_id   BIGINT REFERENCES customers(id),
  template_code VARCHAR(32) NOT NULL,
  channel       VARCHAR(16) NOT NULL,
  payload       JSONB,
  status        VARCHAR(16) NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending','sent','failed','skipped')),
  error         VARCHAR(255),
  retry_count   SMALLINT NOT NULL DEFAULT 0,
  scheduled_at  TIMESTAMPTZ,
  sent_at       TIMESTAMPTZ,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_notif_pending ON notification_logs(status, scheduled_at) WHERE status='pending';

CREATE TABLE print_jobs (
  id          BIGSERIAL PRIMARY KEY,
  store_id    BIGINT NOT NULL REFERENCES stores(id),
  type        VARCHAR(16) NOT NULL CHECK (type IN ('receipt','label')),
  ref_type    VARCHAR(32),
  ref_id      BIGINT,
  content     JSONB NOT NULL,
  status      VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','printed','failed')),
  printer_name VARCHAR(64),
  operator_id BIGINT REFERENCES users(id),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE audit_logs (
  id          BIGSERIAL PRIMARY KEY,
  store_id    BIGINT REFERENCES stores(id),
  user_id     BIGINT REFERENCES users(id),
  action      VARCHAR(64) NOT NULL,
  target_type VARCHAR(32),
  target_id   BIGINT,
  detail      JSONB,
  ip          VARCHAR(45),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_store_time ON audit_logs(store_id, created_at DESC);

CREATE TABLE system_settings (
  id         BIGSERIAL PRIMARY KEY,
  store_id   BIGINT REFERENCES stores(id),  -- NULL = 全局
  key        VARCHAR(64) NOT NULL,
  value      JSONB NOT NULL,
  updated_by BIGINT REFERENCES users(id),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (store_id, key)
);

-- ---------- updated_at 触发器挂载（核心表） ----------
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['stores','users','customers','pets','services','appointments',
    'boarding_orders','products','settlements'] LOOP
    EXECUTE format('CREATE TRIGGER trg_%s_updated BEFORE UPDATE ON %I FOR EACH ROW EXECUTE FUNCTION set_updated_at();', t, t);
  END LOOP;
END $$;

-- =====================================================================
-- 迁移 000003 登录失败锁定
-- =====================================================================
ALTER TABLE users ADD COLUMN IF NOT EXISTS failed_login_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS locked_until TIMESTAMPTZ;

-- =====================================================================
-- 迁移 000004 多商户：商户表、tenant_id、商户内唯一
-- =====================================================================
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

-- =====================================================================
-- 迁移 000005 tenant_id 不再有默认值
-- =====================================================================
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

-- =====================================================================
-- 迁移 000006 行级安全
-- =====================================================================
-- Multi-tenant, step 5: row-level security (files/多租户改造方案.md §7).
--
-- Business tables only show and accept rows of the tenant set on the
-- connection (app.tenant_id), or every row while app.rls_bypass = 'on' (for
-- cross-tenant background jobs). With neither set, nothing is visible: a
-- query that forgets its tenant returns no rows instead of another tenant's.
-- The application sets both per request (internal/pkg/dbscope).
--
-- FORCE makes the policies apply to the tables' owner too. They never apply
-- to a superuser or a role with BYPASSRLS: the application must connect as an
-- ordinary role (see backend/deploy/app_role.sql).
--
-- Not covered, because they are read before the tenant is known (login,
-- mini-program AppID) and are filtered in code: tenants, users,
-- user_store_roles, stores, tenant_integrations, platform_admins, and the
-- shared roles / permissions.

BEGIN;

ALTER TABLE membership_tiers ENABLE ROW LEVEL SECURITY;
ALTER TABLE membership_tiers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON membership_tiers
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE customers ENABLE ROW LEVEL SECURITY;
ALTER TABLE customers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON customers
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE wallet_transactions ENABLE ROW LEVEL SECURITY;
ALTER TABLE wallet_transactions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON wallet_transactions
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE points_transactions ENABLE ROW LEVEL SECURITY;
ALTER TABLE points_transactions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON points_transactions
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE pets ENABLE ROW LEVEL SECURITY;
ALTER TABLE pets FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pets
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE pet_health_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE pet_health_records FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pet_health_records
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE pet_weight_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE pet_weight_records FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pet_weight_records
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE service_categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_categories FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON service_categories
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE services ENABLE ROW LEVEL SECURITY;
ALTER TABLE services FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON services
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE service_offerings ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_offerings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON service_offerings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE stations ENABLE ROW LEVEL SECURITY;
ALTER TABLE stations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON stations
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE appointments ENABLE ROW LEVEL SECURITY;
ALTER TABLE appointments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON appointments
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE appointment_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE appointment_items FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON appointment_items
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE room_types ENABLE ROW LEVEL SECURITY;
ALTER TABLE room_types FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON room_types
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE boarding_rooms ENABLE ROW LEVEL SECURITY;
ALTER TABLE boarding_rooms FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON boarding_rooms
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE boarding_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE boarding_orders FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON boarding_orders
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE boarding_care_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE boarding_care_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON boarding_care_logs
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE product_categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE product_categories FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON product_categories
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE products ENABLE ROW LEVEL SECURITY;
ALTER TABLE products FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON products
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE inventory ENABLE ROW LEVEL SECURITY;
ALTER TABLE inventory FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON inventory
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE stock_transactions ENABLE ROW LEVEL SECURITY;
ALTER TABLE stock_transactions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON stock_transactions
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE purchase_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE purchase_orders FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON purchase_orders
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE purchase_order_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE purchase_order_items FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON purchase_order_items
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE settlements ENABLE ROW LEVEL SECURITY;
ALTER TABLE settlements FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON settlements
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE settlement_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE settlement_items FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON settlement_items
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON payments
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE notification_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON notification_logs
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE print_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE print_jobs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON print_jobs
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit_logs
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE system_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE system_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON system_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

-- Platform default templates (tenant_id NULL) are readable by every tenant;
-- a tenant writes only its own overrides.
ALTER TABLE notification_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_templates FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON notification_templates
  USING (tenant_id IS NULL OR tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

COMMIT;

-- =====================================================================
-- 迁移 000007 只有小程序 AppID 要求全局唯一
-- =====================================================================
-- Only a mini-program AppID has to belong to exactly one tenant: the server
-- finds a mini-program request's tenant by it. Tenants may share an SMS
-- account or an official account, so those app_ids need not be unique.
BEGIN;
DROP INDEX uq_tenant_integrations_app;
CREATE UNIQUE INDEX uq_tenant_integrations_app ON tenant_integrations (kind, app_id)
  WHERE app_id IS NOT NULL AND kind = 'wechat_mini';
COMMIT;
