CREATE TABLE IF NOT EXISTS public.platform_audit_log (
    id          VARCHAR(32) PRIMARY KEY,
    module      VARCHAR(64) NOT NULL,
    action      VARCHAR(64) NOT NULL,
    target_id   VARCHAR(128) NOT NULL DEFAULT '',
    actor_id    BIGINT,
    actor_name  VARCHAR(64) NOT NULL DEFAULT '',
    trace_id    VARCHAR(128) NOT NULL DEFAULT '',
    before_data JSONB NOT NULL DEFAULT '{}',
    after_data  JSONB NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_platform_audit_module ON public.platform_audit_log (module, action);
CREATE INDEX IF NOT EXISTS idx_platform_audit_target ON public.platform_audit_log (target_id);
CREATE INDEX IF NOT EXISTS idx_platform_audit_trace ON public.platform_audit_log (trace_id);
CREATE INDEX IF NOT EXISTS idx_platform_audit_created ON public.platform_audit_log (created_at);

COMMENT ON TABLE public.platform_audit_log IS '平台控制面审计日志';

SELECT set_config('app.tenant_id', 'default', true);

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (404, 'default', 400, 2, '0/400/', 'PlatformAudit', '平台审计', '/tenant/audit', '#/views/tenant/audit/index.vue', 'lucide:shield-check', 2, 1, 4)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES (4041, 'default', 404, 3, '0/400/404/', 'PlatformAuditList', '查看平台审计', '', '', '', 3, 'platform:audit:list', 1, 1)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10404, 'default', 1, 404, NOW()),
  (10441, 'default', 1, 4041, NOW())
ON CONFLICT DO NOTHING;
