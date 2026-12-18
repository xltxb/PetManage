-- WeChat notifications: official-account template messages, with
-- mini-program subscribe messages as the fallback.
--
-- An official account knows its followers by an openid of its own, not the
-- mini-program's. The two meet through the UnionID WeChat gives when both
-- are bound to the merchant's WeChat Open Platform account: the
-- mini-program login records it on the customer, the official account's
-- follow events and follower sync record it on the follower.
BEGIN;

ALTER TABLE customers ADD COLUMN wechat_unionid VARCHAR(64);
CREATE INDEX idx_customers_unionid ON customers (tenant_id, wechat_unionid)
  WHERE wechat_unionid IS NOT NULL AND wechat_unionid <> '';

-- Followers of the tenant's official account.
CREATE TABLE wechat_mp_followers (
  tenant_id   BIGINT      NOT NULL REFERENCES tenants(id),
  openid      VARCHAR(64) NOT NULL,
  unionid     VARCHAR(64),
  subscribed  BOOLEAN     NOT NULL DEFAULT true,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, openid)
);
CREATE INDEX idx_mp_followers_unionid ON wechat_mp_followers (tenant_id, unionid) WHERE unionid IS NOT NULL;

-- Mini-program subscribe-message grants: each "allow" lets one message of
-- that kind be sent; sending uses one up.
CREATE TABLE wx_subscriptions (
  tenant_id     BIGINT      NOT NULL REFERENCES tenants(id),
  customer_id   BIGINT      NOT NULL REFERENCES customers(id),
  template_code VARCHAR(32) NOT NULL,
  remaining     INT         NOT NULL DEFAULT 0 CHECK (remaining >= 0),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, customer_id, template_code)
);

-- How a wechat_mp notification reached the customer: 'mp' (official
-- account template message) or 'wxa' (mini-program subscribe message).
ALTER TABLE notification_logs ADD COLUMN delivered_via VARCHAR(8);
CREATE INDEX idx_notif_due ON notification_logs (scheduled_at, id) WHERE status = 'pending';

ALTER TABLE wechat_mp_followers ENABLE ROW LEVEL SECURITY;
ALTER TABLE wechat_mp_followers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON wechat_mp_followers
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

ALTER TABLE wx_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE wx_subscriptions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON wx_subscriptions
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on')
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint OR current_setting('app.rls_bypass', true) = 'on');

COMMIT;
