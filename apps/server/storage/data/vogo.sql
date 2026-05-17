-- ============================================
-- Vogo 后台管理系统 - 完整数据库初始化脚本
-- 生成日期: 2026-03-18
-- 合并自 000001 ~ 000007 迁移文件
-- ============================================

-- ============================================
-- Schema 创建
-- ============================================
CREATE SCHEMA IF NOT EXISTS shared;

-- ============================================
-- 1. 租户注册表 (public schema)
-- ============================================
CREATE TABLE IF NOT EXISTS public.tenant (
    id          VARCHAR(32) PRIMARY KEY,
    name        VARCHAR(100) NOT NULL,
    schema_mode VARCHAR(20) DEFAULT 'shared',
    schema_name VARCHAR(64) DEFAULT 'shared',
    db_host     VARCHAR(255),
    status      SMALLINT DEFAULT 1,
    remark      TEXT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

-- 种子数据: 默认租户
INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
VALUES ('default', '默认租户', 'shared', 'shared', 1)
ON CONFLICT (id) DO NOTHING;

-- ============================================
-- 2. 用户表
-- ============================================
CREATE TABLE shared.admin_user (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    username    VARCHAR(64) NOT NULL,
    password    VARCHAR(128) NOT NULL,
    real_name   VARCHAR(64) DEFAULT '',
    avatar      VARCHAR(255) DEFAULT '',
    email       VARCHAR(128) DEFAULT '',
    phone       VARCHAR(20) DEFAULT '',
    gender      SMALLINT DEFAULT 0,
    dept_id     BIGINT DEFAULT 0,
    post_ids    VARCHAR(255) DEFAULT '',
    status      SMALLINT DEFAULT 1,
    must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
    sort        INT DEFAULT 0,
    remark      TEXT,
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX uk_admin_user_username ON shared.admin_user (tenant_id, username) WHERE deleted_at IS NULL;
CREATE INDEX idx_admin_user_tenant_id ON shared.admin_user (tenant_id);
CREATE INDEX idx_admin_user_dept_id ON shared.admin_user (dept_id);
CREATE INDEX idx_admin_user_status ON shared.admin_user (status);

ALTER TABLE shared.admin_user ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_user ON shared.admin_user
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.admin_user IS '用户表';
COMMENT ON COLUMN shared.admin_user.username IS '用户名';
COMMENT ON COLUMN shared.admin_user.password IS '密码';
COMMENT ON COLUMN shared.admin_user.real_name IS '真实姓名';
COMMENT ON COLUMN shared.admin_user.avatar IS '头像';
COMMENT ON COLUMN shared.admin_user.email IS '邮箱';
COMMENT ON COLUMN shared.admin_user.phone IS '手机号';
COMMENT ON COLUMN shared.admin_user.gender IS '性别(0未知 1男 2女)';
COMMENT ON COLUMN shared.admin_user.dept_id IS '部门ID';
COMMENT ON COLUMN shared.admin_user.post_ids IS '岗位ID列表(逗号分隔)';
COMMENT ON COLUMN shared.admin_user.must_change_password IS '是否要求用户下次登录后先修改密码';

-- 种子数据: 测试用户（密码: 123456 的 bcrypt hash）
INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, status)
VALUES
  (1, 'default', 'vben', '$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC', 'Vben', 1),
  (2, 'default', 'admin', '$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC', 'Admin', 1)
ON CONFLICT DO NOTHING;

-- ============================================
-- 3. 角色表
-- ============================================
CREATE TABLE shared.admin_role (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    name        VARCHAR(64) NOT NULL,
    code        VARCHAR(64) NOT NULL,
    data_scope  SMALLINT DEFAULT 1,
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

CREATE UNIQUE INDEX uk_admin_role_code ON shared.admin_role (tenant_id, code) WHERE deleted_at IS NULL;
CREATE INDEX idx_admin_role_tenant_id ON shared.admin_role (tenant_id);
CREATE INDEX idx_admin_role_status ON shared.admin_role (status);

ALTER TABLE shared.admin_role ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_role ON shared.admin_role
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.admin_role IS '角色表';
COMMENT ON COLUMN shared.admin_role.name IS '角色名称';
COMMENT ON COLUMN shared.admin_role.code IS '角色编码';
COMMENT ON COLUMN shared.admin_role.data_scope IS '数据范围(1全部 2本部门 3部门及下级 4仅本人)';

-- 种子数据: 默认角色
INSERT INTO shared.admin_role (id, tenant_id, name, code, data_scope, status, sort)
VALUES
  (1, 'default', '超级管理员', 'super', 1, 1, 1),
  (2, 'default', '管理员', 'admin', 1, 1, 2),
  (3, 'default', '普通用户', 'user', 4, 1, 3)
ON CONFLICT DO NOTHING;

-- ============================================
-- 4. 用户角色关联表
-- ============================================
CREATE TABLE shared.admin_user_role (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    user_id     BIGINT NOT NULL,
    role_id     BIGINT NOT NULL,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE UNIQUE INDEX uk_admin_user_role ON shared.admin_user_role (tenant_id, user_id, role_id);
CREATE INDEX idx_admin_user_role_tenant_id ON shared.admin_user_role (tenant_id);
CREATE INDEX idx_admin_user_role_user_id ON shared.admin_user_role (user_id);
CREATE INDEX idx_admin_user_role_role_id ON shared.admin_user_role (role_id);

ALTER TABLE shared.admin_user_role ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_user_role ON shared.admin_user_role
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.admin_user_role IS '用户角色关联表';

-- 种子数据: 用户角色关联
INSERT INTO shared.admin_user_role (id, tenant_id, user_id, role_id)
VALUES
  (1, 'default', 1, 1),
  (2, 'default', 2, 2)
ON CONFLICT DO NOTHING;

-- ============================================
-- 5. 菜单表
-- ============================================
CREATE TABLE shared.admin_menu (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    pid         BIGINT DEFAULT 0,
    level       SMALLINT DEFAULT 1,
    tree_path   VARCHAR(255) DEFAULT '',
    name        VARCHAR(64) NOT NULL,
    title       VARCHAR(64) NOT NULL,
    path        VARCHAR(255) DEFAULT '',
    component   VARCHAR(255) DEFAULT '',
    icon        VARCHAR(128) DEFAULT '',
    type        SMALLINT DEFAULT 1,
    auth_code   VARCHAR(128) DEFAULT '',
    redirect    VARCHAR(255) DEFAULT '',
    hide_in_menu BOOLEAN DEFAULT FALSE,
    affix_tab   BOOLEAN DEFAULT FALSE,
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

CREATE INDEX idx_admin_menu_tenant_id ON shared.admin_menu (tenant_id);
CREATE INDEX idx_admin_menu_pid ON shared.admin_menu (pid);
CREATE INDEX idx_admin_menu_status ON shared.admin_menu (status);

ALTER TABLE shared.admin_menu ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_menu ON shared.admin_menu
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.admin_menu IS '菜单表';
COMMENT ON COLUMN shared.admin_menu.pid IS '父级ID';
COMMENT ON COLUMN shared.admin_menu.level IS '层级深度';
COMMENT ON COLUMN shared.admin_menu.tree_path IS '关系路径';
COMMENT ON COLUMN shared.admin_menu.name IS '菜单名称(路由名)';
COMMENT ON COLUMN shared.admin_menu.title IS '菜单标题(显示名)';
COMMENT ON COLUMN shared.admin_menu.path IS '路由路径';
COMMENT ON COLUMN shared.admin_menu.component IS '组件路径';
COMMENT ON COLUMN shared.admin_menu.icon IS '图标';
COMMENT ON COLUMN shared.admin_menu.type IS '类型(1目录 2菜单 3按钮)';
COMMENT ON COLUMN shared.admin_menu.auth_code IS '权限码';
COMMENT ON COLUMN shared.admin_menu.redirect IS '重定向地址';
COMMENT ON COLUMN shared.admin_menu.hide_in_menu IS '是否隐藏菜单';
COMMENT ON COLUMN shared.admin_menu.affix_tab IS '是否固定标签页';

-- 种子数据: Dashboard 目录
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (100, 'default', 0, 1, '0/', 'Dashboard', 'Dashboard', '/dashboard', '', 'lucide:layout-dashboard', 1, 1, 1)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, affix_tab, status, sort)
VALUES (101, 'default', 100, 2, '0/100/', 'Analytics', '分析页', '/analytics', '#/views/dashboard/analytics/index.vue', 'lucide:area-chart', 2, true, 1, 1)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (102, 'default', 100, 2, '0/100/', 'Workspace', '工作台', '/workspace', '#/views/dashboard/workspace/index.vue', 'carbon:workspace', 2, 1, 2)
ON CONFLICT DO NOTHING;

-- 种子数据: 系统管理目录
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (200, 'default', 0, 1, '0/', 'System', '系统管理', '/system', '', 'lucide:settings', 1, 1, 10)
ON CONFLICT DO NOTHING;

-- 用户管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (201, 'default', 200, 2, '0/200/', 'UserManagement', '用户管理', '/system/user', '#/views/system/user/index.vue', 'lucide:users', 2, 1, 1)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2011, 'default', 201, 3, '0/200/201/', 'UserAdd', '新增用户', '', '', '', 3, 'system:user:add', 1, 1),
  (2012, 'default', 201, 3, '0/200/201/', 'UserEdit', '编辑用户', '', '', '', 3, 'system:user:edit', 1, 2),
  (2013, 'default', 201, 3, '0/200/201/', 'UserDelete', '删除用户', '', '', '', 3, 'system:user:delete', 1, 3),
  (2014, 'default', 201, 3, '0/200/201/', 'UserResetPwd', '重置密码', '', '', '', 3, 'system:user:resetPwd', 1, 4)
ON CONFLICT DO NOTHING;

-- 角色管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (202, 'default', 200, 2, '0/200/', 'RoleManagement', '角色管理', '/system/role', '#/views/system/role/index.vue', 'lucide:shield', 2, 1, 2)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2021, 'default', 202, 3, '0/200/202/', 'RoleAdd', '新增角色', '', '', '', 3, 'system:role:add', 1, 1),
  (2022, 'default', 202, 3, '0/200/202/', 'RoleEdit', '编辑角色', '', '', '', 3, 'system:role:edit', 1, 2),
  (2023, 'default', 202, 3, '0/200/202/', 'RoleDelete', '删除角色', '', '', '', 3, 'system:role:delete', 1, 3)
ON CONFLICT DO NOTHING;

-- 菜单管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (203, 'default', 200, 2, '0/200/', 'MenuManagement', '菜单管理', '/system/menu', '#/views/system/menu/index.vue', 'lucide:list-tree', 2, 1, 3)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2031, 'default', 203, 3, '0/200/203/', 'MenuAdd', '新增菜单', '', '', '', 3, 'system:menu:add', 1, 1),
  (2032, 'default', 203, 3, '0/200/203/', 'MenuEdit', '编辑菜单', '', '', '', 3, 'system:menu:edit', 1, 2),
  (2033, 'default', 203, 3, '0/200/203/', 'MenuDelete', '删除菜单', '', '', '', 3, 'system:menu:delete', 1, 3)
ON CONFLICT DO NOTHING;

-- 部门管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (204, 'default', 200, 2, '0/200/', 'DeptManagement', '部门管理', '/system/dept', '#/views/system/dept/index.vue', 'lucide:building-2', 2, 1, 4)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2041, 'default', 204, 3, '0/200/204/', 'DeptAdd', '新增部门', '', '', '', 3, 'system:dept:add', 1, 1),
  (2042, 'default', 204, 3, '0/200/204/', 'DeptEdit', '编辑部门', '', '', '', 3, 'system:dept:edit', 1, 2),
  (2043, 'default', 204, 3, '0/200/204/', 'DeptDelete', '删除部门', '', '', '', 3, 'system:dept:delete', 1, 3)
ON CONFLICT DO NOTHING;

-- 岗位管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (205, 'default', 200, 2, '0/200/', 'PostManagement', '岗位管理', '/system/post', '#/views/system/post/index.vue', 'lucide:briefcase', 2, 1, 5)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2051, 'default', 205, 3, '0/200/205/', 'PostAdd', '新增岗位', '', '', '', 3, 'system:post:add', 1, 1),
  (2052, 'default', 205, 3, '0/200/205/', 'PostEdit', '编辑岗位', '', '', '', 3, 'system:post:edit', 1, 2),
  (2053, 'default', 205, 3, '0/200/205/', 'PostDelete', '删除岗位', '', '', '', 3, 'system:post:delete', 1, 3)
ON CONFLICT DO NOTHING;

-- ============================================
-- 6. 角色菜单关联表
-- ============================================
CREATE TABLE shared.admin_role_menu (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    role_id     BIGINT NOT NULL,
    menu_id     BIGINT NOT NULL,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE UNIQUE INDEX uk_admin_role_menu ON shared.admin_role_menu (tenant_id, role_id, menu_id);
CREATE INDEX idx_admin_role_menu_tenant_id ON shared.admin_role_menu (tenant_id);
CREATE INDEX idx_admin_role_menu_role_id ON shared.admin_role_menu (role_id);

ALTER TABLE shared.admin_role_menu ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_role_menu ON shared.admin_role_menu
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.admin_role_menu IS '角色菜单关联表';

-- 种子数据: 超级管理员角色菜单分配
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10001, 'default', 1, 100, NOW()),
  (10002, 'default', 1, 101, NOW()),
  (10003, 'default', 1, 102, NOW()),
  (10004, 'default', 1, 200, NOW()),
  (10005, 'default', 1, 201, NOW()),
  (10006, 'default', 1, 2011, NOW()),
  (10007, 'default', 1, 2012, NOW()),
  (10008, 'default', 1, 2013, NOW()),
  (10009, 'default', 1, 2014, NOW()),
  (10010, 'default', 1, 202, NOW()),
  (10011, 'default', 1, 2021, NOW()),
  (10012, 'default', 1, 2022, NOW()),
  (10013, 'default', 1, 2023, NOW()),
  (10014, 'default', 1, 203, NOW()),
  (10015, 'default', 1, 2031, NOW()),
  (10016, 'default', 1, 2032, NOW()),
  (10017, 'default', 1, 2033, NOW()),
  (10018, 'default', 1, 204, NOW()),
  (10019, 'default', 1, 2041, NOW()),
  (10020, 'default', 1, 2042, NOW()),
  (10021, 'default', 1, 2043, NOW()),
  (10022, 'default', 1, 205, NOW()),
  (10023, 'default', 1, 2051, NOW()),
  (10024, 'default', 1, 2052, NOW()),
  (10025, 'default', 1, 2053, NOW())
ON CONFLICT DO NOTHING;

-- ============================================
-- 7. 部门表
-- ============================================
CREATE TABLE shared.admin_dept (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    pid         BIGINT DEFAULT 0,
    level       SMALLINT DEFAULT 1,
    tree_path   VARCHAR(255) DEFAULT '',
    name        VARCHAR(64) NOT NULL,
    leader      VARCHAR(64) DEFAULT '',
    phone       VARCHAR(20) DEFAULT '',
    email       VARCHAR(128) DEFAULT '',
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

CREATE INDEX idx_admin_dept_tenant_id ON shared.admin_dept (tenant_id);
CREATE INDEX idx_admin_dept_pid ON shared.admin_dept (pid);
CREATE INDEX idx_admin_dept_status ON shared.admin_dept (status);

ALTER TABLE shared.admin_dept ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_dept ON shared.admin_dept
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.admin_dept IS '部门表';
COMMENT ON COLUMN shared.admin_dept.pid IS '父级ID';
COMMENT ON COLUMN shared.admin_dept.level IS '层级深度';
COMMENT ON COLUMN shared.admin_dept.tree_path IS '关系路径';
COMMENT ON COLUMN shared.admin_dept.name IS '部门名称';
COMMENT ON COLUMN shared.admin_dept.leader IS '负责人';
COMMENT ON COLUMN shared.admin_dept.phone IS '联系电话';
COMMENT ON COLUMN shared.admin_dept.email IS '邮箱';

-- 种子数据: 默认部门
INSERT INTO shared.admin_dept (id, tenant_id, pid, level, tree_path, name, status, sort)
VALUES
  (1, 'default', 0, 1, '0/', '总部', 1, 1),
  (2, 'default', 1, 2, '0/1/', '技术部', 1, 1),
  (3, 'default', 1, 2, '0/1/', '市场部', 1, 2)
ON CONFLICT DO NOTHING;

-- ============================================
-- 8. 岗位表
-- ============================================
CREATE TABLE shared.admin_post (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    name        VARCHAR(64) NOT NULL,
    code        VARCHAR(64) NOT NULL,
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

CREATE UNIQUE INDEX uk_admin_post_code ON shared.admin_post (tenant_id, code) WHERE deleted_at IS NULL;
CREATE INDEX idx_admin_post_tenant_id ON shared.admin_post (tenant_id);
CREATE INDEX idx_admin_post_status ON shared.admin_post (status);

ALTER TABLE shared.admin_post ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_post ON shared.admin_post
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.admin_post IS '岗位表';
COMMENT ON COLUMN shared.admin_post.name IS '岗位名称';
COMMENT ON COLUMN shared.admin_post.code IS '岗位编码';

-- 种子数据: 默认岗位
INSERT INTO shared.admin_post (id, tenant_id, name, code, status, sort)
VALUES
  (1, 'default', '总经理', 'ceo', 1, 1),
  (2, 'default', '技术总监', 'cto', 1, 2),
  (3, 'default', '开发工程师', 'dev', 1, 3)
ON CONFLICT DO NOTHING;

-- ============================================
-- 9. 字典类型表
-- ============================================
CREATE TABLE shared.sys_dict_type (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    name        VARCHAR(64) NOT NULL,
    type        VARCHAR(64) NOT NULL,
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

CREATE UNIQUE INDEX uk_sys_dict_type ON shared.sys_dict_type (tenant_id, type) WHERE deleted_at IS NULL;
CREATE INDEX idx_sys_dict_type_tenant_id ON shared.sys_dict_type (tenant_id);

ALTER TABLE shared.sys_dict_type ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_dict_type ON shared.sys_dict_type
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.sys_dict_type IS '字典类型表';
COMMENT ON COLUMN shared.sys_dict_type.name IS '字典名称';
COMMENT ON COLUMN shared.sys_dict_type.type IS '字典类型编码';

-- ============================================
-- 10. 字典数据表
-- ============================================
CREATE TABLE shared.sys_dict_data (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    dict_type   VARCHAR(64) NOT NULL,
    label       VARCHAR(128) NOT NULL,
    value       VARCHAR(128) NOT NULL,
    css_class   VARCHAR(128) DEFAULT '',
    list_class  VARCHAR(128) DEFAULT '',
    is_default  BOOLEAN DEFAULT FALSE,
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

CREATE INDEX idx_sys_dict_data_tenant_id ON shared.sys_dict_data (tenant_id);
CREATE INDEX idx_sys_dict_data_dict_type ON shared.sys_dict_data (dict_type);

ALTER TABLE shared.sys_dict_data ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_dict_data ON shared.sys_dict_data
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.sys_dict_data IS '字典数据表';

-- ============================================
-- 11. 系统配置表
-- ============================================
CREATE TABLE shared.sys_config (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    group_name  VARCHAR(64) NOT NULL DEFAULT 'default',
    name        VARCHAR(128) NOT NULL,
    key         VARCHAR(128) NOT NULL,
    value       TEXT DEFAULT '',
    type        VARCHAR(32) DEFAULT 'string',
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

CREATE UNIQUE INDEX uk_sys_config_key ON shared.sys_config (tenant_id, key) WHERE deleted_at IS NULL;
CREATE INDEX idx_sys_config_tenant_id ON shared.sys_config (tenant_id);
CREATE INDEX idx_sys_config_group ON shared.sys_config (group_name);

ALTER TABLE shared.sys_config ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_config ON shared.sys_config
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.sys_config IS '系统配置表';

-- ============================================
-- 12. 操作日志表
-- ============================================
CREATE TABLE shared.sys_log (
    id             BIGINT PRIMARY KEY,
    tenant_id      VARCHAR(32) NOT NULL DEFAULT 'default',
    title          VARCHAR(128) DEFAULT '',
    method         VARCHAR(16) DEFAULT '',
    url            VARCHAR(512) DEFAULT '',
    ip             VARCHAR(64) DEFAULT '',
    user_agent     VARCHAR(512) DEFAULT '',
    request_body   TEXT DEFAULT '',
    response_body  TEXT DEFAULT '',
    status         SMALLINT DEFAULT 1,
    duration       INT DEFAULT 0,
    user_id        BIGINT DEFAULT 0,
    username       VARCHAR(64) DEFAULT '',
    created_at     TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_sys_log_tenant_id ON shared.sys_log (tenant_id);
CREATE INDEX idx_sys_log_user_id ON shared.sys_log (user_id);
CREATE INDEX idx_sys_log_created_at ON shared.sys_log (created_at);

ALTER TABLE shared.sys_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_log ON shared.sys_log
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.sys_log IS '操作日志表';

-- ============================================
-- 13. 登录日志表
-- ============================================
CREATE TABLE shared.sys_login_log (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    username    VARCHAR(64) DEFAULT '',
    ip          VARCHAR(64) DEFAULT '',
    location    VARCHAR(128) DEFAULT '',
    browser     VARCHAR(128) DEFAULT '',
    os          VARCHAR(128) DEFAULT '',
    status      SMALLINT DEFAULT 1,
    msg         VARCHAR(255) DEFAULT '',
    login_time  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_sys_login_log_tenant_id ON shared.sys_login_log (tenant_id);
CREATE INDEX idx_sys_login_log_username ON shared.sys_login_log (username);
CREATE INDEX idx_sys_login_log_login_time ON shared.sys_login_log (login_time);

ALTER TABLE shared.sys_login_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_login_log ON shared.sys_login_log
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.sys_login_log IS '登录日志表';

-- ============================================
-- 14. 附件/文件管理表
-- ============================================
CREATE TABLE shared.sys_attachment (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    name        VARCHAR(255) NOT NULL,
    url         VARCHAR(512) NOT NULL,
    size        BIGINT DEFAULT 0,
    ext         VARCHAR(32) DEFAULT '',
    mime_type   VARCHAR(128) DEFAULT '',
    driver      VARCHAR(32) DEFAULT 'local',
    path        VARCHAR(512) DEFAULT '',
    status      SMALLINT DEFAULT 1,
    created_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_sys_attachment_tenant_id ON shared.sys_attachment (tenant_id);
CREATE INDEX idx_sys_attachment_created_at ON shared.sys_attachment (created_at);

ALTER TABLE shared.sys_attachment ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_attachment ON shared.sys_attachment
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.sys_attachment IS '附件表';

-- ============================================
-- 15. 定时任务表
-- ============================================
CREATE TABLE shared.sys_cron (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    name        VARCHAR(128) NOT NULL,
    group_name  VARCHAR(64) DEFAULT 'default',
    invoke_target VARCHAR(512) NOT NULL,
    cron_expression VARCHAR(64) NOT NULL,
    misfire_policy SMALLINT DEFAULT 1,
    concurrent  BOOLEAN DEFAULT FALSE,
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

CREATE INDEX idx_sys_cron_tenant_id ON shared.sys_cron (tenant_id);

ALTER TABLE shared.sys_cron ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_cron ON shared.sys_cron
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.sys_cron IS '定时任务表';

-- ============================================
-- 16. 通知公告表
-- ============================================
CREATE TABLE shared.admin_notice (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    title       VARCHAR(128) NOT NULL,
    content     TEXT DEFAULT '',
    type        SMALLINT DEFAULT 1,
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

CREATE INDEX idx_admin_notice_tenant_id ON shared.admin_notice (tenant_id);
CREATE INDEX idx_admin_notice_status ON shared.admin_notice (status);

ALTER TABLE shared.admin_notice ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_notice ON shared.admin_notice
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.admin_notice IS '通知公告表';
COMMENT ON COLUMN shared.admin_notice.type IS '类型(1通知 2公告)';

-- ============================================
-- 17. 代码生成配置表 (V2)
-- ============================================
CREATE TABLE shared.gen_codes (
    id              BIGINT PRIMARY KEY,
    tenant_id       VARCHAR(32) NOT NULL DEFAULT 'default',
    gen_type        INT NOT NULL DEFAULT 10,
    gen_template    INT DEFAULT 0,
    var_name        VARCHAR(255) NOT NULL,
    options         JSONB DEFAULT '{}',
    db_name         VARCHAR(128) DEFAULT 'default',
    table_name      VARCHAR(255) NOT NULL,
    table_comment   VARCHAR(255) DEFAULT '',
    module_name     VARCHAR(64) NOT NULL,
    business_name   VARCHAR(64) NOT NULL,
    schema_name     VARCHAR(64) DEFAULT 'shared',
    master_columns  JSONB DEFAULT '[]',
    gen_status      SMALLINT DEFAULT 0,
    remark          TEXT,
    created_by      BIGINT,
    updated_by      BIGINT,
    deleted_by      BIGINT,
    created_at      TIMESTAMPTZ DEFAULT NOW(),
    updated_at      TIMESTAMPTZ DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);

CREATE UNIQUE INDEX uk_gen_codes_table ON shared.gen_codes (tenant_id, table_name) WHERE deleted_at IS NULL;
CREATE INDEX idx_gen_codes_tenant ON shared.gen_codes (tenant_id);

ALTER TABLE shared.gen_codes ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_gen_codes ON shared.gen_codes
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.gen_codes IS '代码生成配置表';
COMMENT ON COLUMN shared.gen_codes.gen_type IS '生成类型: 10=增删改查列表 11=关系树列表';
COMMENT ON COLUMN shared.gen_codes.gen_template IS '生成模板: 0=default';
COMMENT ON COLUMN shared.gen_codes.var_name IS '实体命名(PascalCase)';
COMMENT ON COLUMN shared.gen_codes.options IS '配置选项JSON';
COMMENT ON COLUMN shared.gen_codes.db_name IS '数据库配置名称';
COMMENT ON COLUMN shared.gen_codes.table_name IS '数据库表名';
COMMENT ON COLUMN shared.gen_codes.table_comment IS '表注释';
COMMENT ON COLUMN shared.gen_codes.module_name IS '模块名称';
COMMENT ON COLUMN shared.gen_codes.business_name IS '业务名称';
COMMENT ON COLUMN shared.gen_codes.schema_name IS 'Schema名称';
COMMENT ON COLUMN shared.gen_codes.master_columns IS '主表字段配置JSON数组';
COMMENT ON COLUMN shared.gen_codes.gen_status IS '生成状态: 0=未生成 1=已生成';

-- ============================================
-- 初始化数据
-- ============================================

-- 操作日志模块配置
INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, created_at)
VALUES (
  10001, 'default', 'system', '日志记录模块', 'sys.log.module',
  'user,role,menu,dept,post,dict-type,dict-data,config,cron,notice,attachment,online',
  'text', 1, 100, '配置哪些模块需要记录操作日志，逗号分隔', 1, NOW()
) ON CONFLICT DO NOTHING;

-- 内置定时任务
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, status, sort, created_by, created_at)
VALUES
  (10001, 'default', '清理过期日志', 'system', 'cleanExpiredLogs', '0 2 * * *', 2, 1, 1, NOW()),
  (10002, 'default', '刷新配置缓存', 'system', 'refreshConfigCache', '0 */5 * * *', 2, 2, 1, NOW())
ON CONFLICT DO NOTHING;
