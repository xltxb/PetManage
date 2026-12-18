-- Fails if two tenants now share an SMS or official-account app_id.
BEGIN;
DROP INDEX uq_tenant_integrations_app;
CREATE UNIQUE INDEX uq_tenant_integrations_app ON tenant_integrations (kind, app_id) WHERE app_id IS NOT NULL;
COMMIT;
