-- Only a mini-program AppID has to belong to exactly one tenant: the server
-- finds a mini-program request's tenant by it. Tenants may share an SMS
-- account or an official account, so those app_ids need not be unique.
BEGIN;
DROP INDEX uq_tenant_integrations_app;
CREATE UNIQUE INDEX uq_tenant_integrations_app ON tenant_integrations (kind, app_id)
  WHERE app_id IS NOT NULL AND kind = 'wechat_mini';
COMMIT;
