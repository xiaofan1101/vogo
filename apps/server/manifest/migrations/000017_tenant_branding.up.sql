ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS system_name VARCHAR(100) NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_domain
    ON public.tenant (LOWER(domain))
 WHERE domain IS NOT NULL
   AND domain <> ''
   AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_tenant_package_id ON public.tenant (package_id);

COMMENT ON COLUMN public.tenant.system_name IS '租户前台显示系统名称';
