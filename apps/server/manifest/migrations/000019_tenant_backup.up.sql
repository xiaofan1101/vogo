CREATE TABLE IF NOT EXISTS public.tenant_backup_record (
    id          VARCHAR(32) PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL,
    type        VARCHAR(16) NOT NULL DEFAULT 'manual',
    status      VARCHAR(16) NOT NULL DEFAULT 'running',
    path        VARCHAR(1024) NOT NULL DEFAULT '',
    size        BIGINT NOT NULL DEFAULT 0,
    error       TEXT NOT NULL DEFAULT '',
    remark      TEXT NOT NULL DEFAULT '',
    created_by  BIGINT,
    updated_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tenant_backup_tenant ON public.tenant_backup_record (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_backup_status ON public.tenant_backup_record (status);
CREATE INDEX IF NOT EXISTS idx_tenant_backup_created ON public.tenant_backup_record (created_at);

COMMENT ON TABLE public.tenant_backup_record IS '租户备份记录表';
COMMENT ON COLUMN public.tenant_backup_record.status IS '状态: running/success/failed/restored';

SELECT set_config('app.tenant_id', 'default', true);

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (406, 'default', 400, 2, '0/400/', 'TenantBackup', '备份恢复', '/tenant/backup', '#/views/tenant/backup/index.vue', 'lucide:archive-restore', 2, 1, 6)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (4061, 'default', 406, 3, '0/400/406/', 'TenantBackupList', '查看备份', '', '', '', 3, 'tenant:backup:list', 1, 1),
  (4062, 'default', 406, 3, '0/400/406/', 'TenantBackupExport', '导出备份', '', '', '', 3, 'tenant:backup:export', 1, 2),
  (4063, 'default', 406, 3, '0/400/406/', 'TenantBackupRestore', '恢复备份', '', '', '', 3, 'tenant:backup:restore', 1, 3)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10600, 'default', 1, 406, NOW()),
  (10601, 'default', 1, 4061, NOW()),
  (10602, 'default', 1, 4062, NOW()),
  (10603, 'default', 1, 4063, NOW())
ON CONFLICT DO NOTHING;
