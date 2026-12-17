-- The database role the PawPrint server connects as.
--
-- Row-level security (migration 000006) does not apply to superusers or to
-- roles with BYPASSRLS, and the account POSTGRES_USER creates in the official
-- Docker image is a superuser. So run migrations as that owner account, and
-- run the server as this ordinary role:
--
--   psql "$OWNER_DSN" -v app_password="'a-strong-password'" -f backend/deploy/app_role.sql
--   DB_DSN=postgres://pawprint_app:a-strong-password@host:5432/pawprint
--
-- Run it again after new migrations add tables (the GRANTs are idempotent).

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'pawprint_app') THEN
    CREATE ROLE pawprint_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
  END IF;
END $$;

ALTER ROLE pawprint_app WITH PASSWORD :app_password;

GRANT USAGE ON SCHEMA public TO pawprint_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO pawprint_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO pawprint_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO pawprint_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO pawprint_app;
