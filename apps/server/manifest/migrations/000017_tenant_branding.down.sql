DROP INDEX IF EXISTS public.uk_tenant_domain;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS system_name;
