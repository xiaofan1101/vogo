ALTER TABLE public.tenant_package ADD COLUMN IF NOT EXISTS version INT NOT NULL DEFAULT 1;

COMMENT ON COLUMN public.tenant_package.version IS '套餐版本号，菜单或配额变更时递增';

CREATE TABLE IF NOT EXISTS public.tenant_package_sync_record (
    id             VARCHAR(32) PRIMARY KEY,
    package_id     VARCHAR(32) NOT NULL,
    package_version INT NOT NULL,
    tenant_count   INT NOT NULL DEFAULT 0,
    add_only       BOOLEAN NOT NULL DEFAULT TRUE,
    operator_id    BIGINT,
    status         VARCHAR(16) NOT NULL DEFAULT 'success',
    error          TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tenant_package_sync_package ON public.tenant_package_sync_record (package_id);
CREATE INDEX IF NOT EXISTS idx_tenant_package_sync_created ON public.tenant_package_sync_record (created_at);

COMMENT ON TABLE public.tenant_package_sync_record IS '租户套餐菜单同步记录表';

SELECT set_config('app.tenant_id', 'default', true);

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (4015, 'default', 401, 3, '0/400/401/', 'TenantPackagePreviewSync', '预览套餐同步', '', '', '', 3, 'tenant:package:sync-preview', 1, 5),
  (4016, 'default', 401, 3, '0/400/401/', 'TenantPackageSync', '同步套餐菜单', '', '', '', 3, 'tenant:package:sync', 1, 6)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10415, 'default', 1, 4015, NOW()),
  (10416, 'default', 1, 4016, NOW())
ON CONFLICT DO NOTHING;
