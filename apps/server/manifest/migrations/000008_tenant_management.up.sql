-- 000008_tenant_management.up.sql

-- ============================================
-- 1. 扩展 public.tenant 表
-- ============================================
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS package_id VARCHAR(32);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS contact_name VARCHAR(50);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS contact_phone VARCHAR(20);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS contact_email VARCHAR(100);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS domain VARCHAR(200);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS logo VARCHAR(500);
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS theme JSONB DEFAULT '{}';
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS expire_at TIMESTAMPTZ;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS grace_days INT DEFAULT 7;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS sort INT DEFAULT 0;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS created_by BIGINT;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS updated_by BIGINT;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS deleted_by BIGINT;
ALTER TABLE public.tenant ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

COMMENT ON COLUMN public.tenant.package_id IS '关联套餐ID';
COMMENT ON COLUMN public.tenant.contact_name IS '联系人姓名';
COMMENT ON COLUMN public.tenant.contact_phone IS '联系人电话';
COMMENT ON COLUMN public.tenant.contact_email IS '联系人邮箱';
COMMENT ON COLUMN public.tenant.domain IS '独立域名';
COMMENT ON COLUMN public.tenant.logo IS '租户Logo URL';
COMMENT ON COLUMN public.tenant.theme IS '主题定制JSON';
COMMENT ON COLUMN public.tenant.expire_at IS '到期时间';
COMMENT ON COLUMN public.tenant.grace_days IS '宽限天数';
COMMENT ON COLUMN public.tenant.sort IS '排序';
COMMENT ON COLUMN public.tenant.status IS '状态: 1启用 2停用 3已过期 4宽限期';

-- ============================================
-- 2. 创建套餐表
-- ============================================
CREATE TABLE IF NOT EXISTS public.tenant_package (
    id          VARCHAR(32) PRIMARY KEY,
    name        VARCHAR(100) NOT NULL,
    code        VARCHAR(50) NOT NULL,
    max_users   INT DEFAULT 0,
    max_storage BIGINT DEFAULT 0,
    max_apps    INT DEFAULT 0,
    menu_ids    JSONB DEFAULT '[]',
    status      SMALLINT DEFAULT 1,
    sort        INT DEFAULT 0,
    remark      TEXT,
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_package_code ON public.tenant_package (code) WHERE deleted_at IS NULL;

COMMENT ON TABLE public.tenant_package IS '租户套餐表';
COMMENT ON COLUMN public.tenant_package.max_users IS '最大用户数，0=不限';
COMMENT ON COLUMN public.tenant_package.max_storage IS '最大存储空间(MB)，0=不限';
COMMENT ON COLUMN public.tenant_package.max_apps IS '最大应用数，0=不限';
COMMENT ON COLUMN public.tenant_package.menu_ids IS '可用菜单ID列表';

-- ============================================
-- 3. 创建配额覆盖表
-- ============================================
CREATE TABLE IF NOT EXISTS public.tenant_quota (
    id          VARCHAR(32) PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL,
    quota_key   VARCHAR(50) NOT NULL,
    quota_value BIGINT NOT NULL DEFAULT 0,
    status      SMALLINT DEFAULT 1,
    sort        INT DEFAULT 0,
    remark      TEXT,
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_quota ON public.tenant_quota (tenant_id, quota_key) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_tenant_quota_tenant ON public.tenant_quota (tenant_id);

COMMENT ON TABLE public.tenant_quota IS '租户配额覆盖表';
COMMENT ON COLUMN public.tenant_quota.quota_key IS '配额项: max_users/max_storage/max_apps';
COMMENT ON COLUMN public.tenant_quota.quota_value IS '覆盖值，0=不限制';

-- ============================================
-- 4. 租户管理菜单种子数据
-- ============================================

-- 设置 RLS 上下文（shared schema 表启用了 RLS）
SET LOCAL app.tenant_id = 'default';

-- 租户管理目录
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (400, 'default', 0, 1, '0/', 'Tenant', '租户管理', '/tenant', '', 'lucide:building-2', 1, 1, 5)
ON CONFLICT DO NOTHING;

-- 套餐管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (401, 'default', 400, 2, '0/400/', 'TenantPackage', '套餐管理', '/tenant/package', '#/views/tenant/package/index.vue', 'lucide:package', 2, 1, 1)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (4011, 'default', 401, 3, '0/400/401/', 'TenantPackageEdit', '编辑套餐', '', '', '', 3, 'tenant:package:edit', 1, 1),
  (4012, 'default', 401, 3, '0/400/401/', 'TenantPackageDelete', '删除套餐', '', '', '', 3, 'tenant:package:delete', 1, 2),
  (4013, 'default', 401, 3, '0/400/401/', 'TenantPackageStatus', '启停套餐', '', '', '', 3, 'tenant:package:status', 1, 3)
ON CONFLICT DO NOTHING;

-- 租户列表
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (402, 'default', 400, 2, '0/400/', 'TenantList', '租户列表', '/tenant/list', '#/views/tenant/list/index.vue', 'lucide:list', 2, 1, 2)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (4021, 'default', 402, 3, '0/400/402/', 'TenantEdit', '编辑租户', '', '', '', 3, 'tenant:edit', 1, 1),
  (4022, 'default', 402, 3, '0/400/402/', 'TenantDelete', '删除租户', '', '', '', 3, 'tenant:delete', 1, 2),
  (4023, 'default', 402, 3, '0/400/402/', 'TenantStatus', '启停租户', '', '', '', 3, 'tenant:status', 1, 3),
  (4024, 'default', 402, 3, '0/400/402/', 'TenantQuota', '配额管理', '', '', '', 3, 'tenant:quota', 1, 4)
ON CONFLICT DO NOTHING;

-- 租户详情页（隐藏菜单）
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, hide_in_menu, status, sort)
VALUES (403, 'default', 400, 2, '0/400/', 'TenantDetail', '租户详情', '/tenant/detail/:id', '#/views/tenant/detail/index.vue', '', 2, true, 1, 3)
ON CONFLICT DO NOTHING;

-- 分配给超级管理员角色（role_id=1）
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10100, 'default', 1, 400, NOW()),
  (10101, 'default', 1, 401, NOW()),
  (10102, 'default', 1, 4011, NOW()),
  (10103, 'default', 1, 4012, NOW()),
  (10104, 'default', 1, 4013, NOW()),
  (10105, 'default', 1, 402, NOW()),
  (10106, 'default', 1, 4021, NOW()),
  (10107, 'default', 1, 4022, NOW()),
  (10108, 'default', 1, 4023, NOW()),
  (10109, 'default', 1, 4024, NOW()),
  (10110, 'default', 1, 403, NOW())
ON CONFLICT DO NOTHING;

-- ============================================
-- 5. 注册到期检查定时任务
-- ============================================
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, misfire_policy, concurrent, status, sort, created_at)
VALUES
  (801, 'default', '租户到期检查', 'tenant', 'tenant_expire_check', '0 0 0 * * *', 0, false, 1, 0, NOW()),
  (802, 'default', '租户到期通知', 'tenant', 'tenant_expire_notify', '0 0 9 * * *', 0, false, 1, 0, NOW())
ON CONFLICT DO NOTHING;
