ALTER TABLE public.tenant_backup_record
  ADD COLUMN IF NOT EXISTS driver VARCHAR(16) NOT NULL DEFAULT 'local',
  ADD COLUMN IF NOT EXISTS object_key VARCHAR(1024) NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS url VARCHAR(1024) NOT NULL DEFAULT '';

COMMENT ON COLUMN public.tenant_backup_record.status IS '状态: queued/running/success/failed/restored';
COMMENT ON COLUMN public.tenant_backup_record.driver IS '备份文件存储驱动: local/s3/minio/oss';
COMMENT ON COLUMN public.tenant_backup_record.object_key IS '对象存储 Key，本地存储时为本地路径';
COMMENT ON COLUMN public.tenant_backup_record.url IS '对象存储公开访问地址，可为空';

SELECT set_config('app.tenant_id', 'default', true);

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (4064, 'default', 406, 3, '0/400/406/', 'TenantBackupDownload', '下载备份', '', '', '', 3, 'tenant:backup:download', 1, 4)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10604, 'default', 1, 4064, NOW())
ON CONFLICT DO NOTHING;
