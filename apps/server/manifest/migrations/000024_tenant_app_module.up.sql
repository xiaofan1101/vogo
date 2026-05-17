CREATE TABLE IF NOT EXISTS shared.sys_app (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    name        VARCHAR(100) NOT NULL,
    code        VARCHAR(64) NOT NULL,
    type        VARCHAR(32) NOT NULL DEFAULT 'web',
    status      SMALLINT NOT NULL DEFAULT 1,
    remark      TEXT NOT NULL DEFAULT '',
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_app_tenant_code ON shared.sys_app (tenant_id, code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sys_app_tenant_id ON shared.sys_app (tenant_id);
ALTER TABLE shared.sys_app ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation_sys_app ON shared.sys_app;
CREATE POLICY tenant_isolation_sys_app ON shared.sys_app USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
COMMENT ON TABLE shared.sys_app IS '租户应用表';

SELECT set_config('app.tenant_id', 'default', true);

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES
  (210, 'default', 200, 2, '0/200/', 'AppManagement', '应用管理', '/system/app', '#/views/system/app/index.vue', 'lucide:app-window', 2, 1, 8)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2100, 'default', 210, 3, '0/200/210/', 'AppList', '查看应用', '', '', '', 3, 'system:app:list', 1, 0),
  (2101, 'default', 210, 3, '0/200/210/', 'AppAdd', '新增应用', '', '', '', 3, 'system:app:add', 1, 1),
  (2102, 'default', 210, 3, '0/200/210/', 'AppEdit', '编辑应用', '', '', '', 3, 'system:app:edit', 1, 2),
  (2103, 'default', 210, 3, '0/200/210/', 'AppDelete', '删除应用', '', '', '', 3, 'system:app:delete', 1, 3),
  (2104, 'default', 210, 3, '0/200/210/', 'AppStatus', '启停应用', '', '', '', 3, 'system:app:status', 1, 4)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (12100, 'default', 1, 210, NOW()),
  (12101, 'default', 1, 2100, NOW()),
  (12102, 'default', 1, 2101, NOW()),
  (12103, 'default', 1, 2102, NOW()),
  (12104, 'default', 1, 2103, NOW()),
  (12105, 'default', 1, 2104, NOW())
ON CONFLICT DO NOTHING;
