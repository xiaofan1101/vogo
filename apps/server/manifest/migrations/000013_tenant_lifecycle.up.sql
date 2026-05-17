ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS archive_status VARCHAR(16) NOT NULL DEFAULT 'active';
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS archived_at TIMESTAMPTZ;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS purge_after TIMESTAMPTZ;

COMMENT ON COLUMN public.tenant.archive_status IS '归档状态: active/pending/archived/purged';
COMMENT ON COLUMN public.tenant.archived_at IS '归档完成时间';
COMMENT ON COLUMN public.tenant.purge_after IS '允许清理租户 schema 的最早时间';

CREATE TABLE IF NOT EXISTS public.tenant_renewal_record (
    id               VARCHAR(32) PRIMARY KEY,
    tenant_id        VARCHAR(32) NOT NULL,
    months           INT NOT NULL,
    old_expire_at    TIMESTAMPTZ,
    new_expire_at    TIMESTAMPTZ NOT NULL,
    operator_id      BIGINT,
    remark           TEXT,
    created_at       TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tenant_renewal_tenant ON public.tenant_renewal_record (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_renewal_created_at ON public.tenant_renewal_record (created_at);

COMMENT ON TABLE public.tenant_renewal_record IS '租户续费记录表';
COMMENT ON COLUMN public.tenant_renewal_record.months IS '续费月数';
COMMENT ON COLUMN public.tenant_renewal_record.old_expire_at IS '续费前到期时间';
COMMENT ON COLUMN public.tenant_renewal_record.new_expire_at IS '续费后到期时间';

SELECT set_config('app.tenant_id', 'default', true);

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (4025, 'default', 402, 3, '0/400/402/', 'TenantRenew', '续费租户', '', '', '', 3, 'tenant:renew', 1, 5),
  (4026, 'default', 402, 3, '0/400/402/', 'TenantRenewRecord', '查看续费记录', '', '', '', 3, 'tenant:renew-record:list', 1, 6)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10425, 'default', 1, 4025, NOW()),
  (10426, 'default', 1, 4026, NOW())
ON CONFLICT DO NOTHING;
