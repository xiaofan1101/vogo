DROP POLICY IF EXISTS tenant_isolation_admin_user ON shared.admin_user;
DROP TABLE IF EXISTS shared.admin_user;
DROP TABLE IF EXISTS public.tenant;
DROP SCHEMA IF EXISTS shared;
