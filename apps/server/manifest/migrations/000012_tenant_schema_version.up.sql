CREATE TABLE IF NOT EXISTS public.tenant_schema_version (
    tenant_id   VARCHAR(32) PRIMARY KEY,
    schema_name VARCHAR(64) NOT NULL,
    version     VARCHAR(32) NOT NULL DEFAULT '000000',
    status      VARCHAR(16) NOT NULL DEFAULT 'success',
    error       TEXT NOT NULL DEFAULT '',
    applied_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

COMMENT ON TABLE public.tenant_schema_version IS '独立租户 schema 迁移版本表';
COMMENT ON COLUMN public.tenant_schema_version.tenant_id IS '租户ID';
COMMENT ON COLUMN public.tenant_schema_version.schema_name IS '租户 schema 名称';
COMMENT ON COLUMN public.tenant_schema_version.version IS '已应用的最新租户 schema 迁移版本';
COMMENT ON COLUMN public.tenant_schema_version.status IS '迁移状态: success/failed';
COMMENT ON COLUMN public.tenant_schema_version.error IS '最近一次迁移失败原因';

INSERT INTO public.tenant_schema_version (tenant_id, schema_name, version, status, applied_at, created_at, updated_at)
SELECT id, schema_name, '000001', 'success', NOW(), NOW(), NOW()
  FROM public.tenant
 WHERE schema_mode = 'isolated'
   AND deleted_at IS NULL
ON CONFLICT (tenant_id) DO NOTHING;

ALTER TABLE IF EXISTS shared.admin_user FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.admin_role FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.admin_user_role FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.admin_menu FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.admin_role_menu FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.admin_dept FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.admin_post FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.sys_dict_type FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.sys_dict_data FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.sys_config FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.sys_log FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.sys_login_log FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.sys_attachment FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.sys_cron FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.admin_notice FORCE ROW LEVEL SECURITY;
ALTER TABLE IF EXISTS shared.gen_codes FORCE ROW LEVEL SECURITY;
