-- ============================================
-- 第二期：核心管理模块
-- ============================================

-- 1. 重建用户表（替换第一期的临时表）
DROP POLICY IF EXISTS tenant_isolation_admin_user ON shared.admin_user;
DROP TABLE IF EXISTS shared.admin_user;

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

-- 2. 角色表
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

-- 3. 用户角色关联表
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

-- 4. 菜单表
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

-- 5. 角色菜单关联表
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

-- 6. 部门表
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

-- 7. 岗位表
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

-- ============================================
-- 种子数据
-- ============================================

-- 重新插入测试用户（密码: 123456 的 bcrypt hash）
INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, status)
VALUES
  (1, 'default', 'admin', '$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC', 'Admin', 1),
  (2, 'default', 'operator', '$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC', 'Operator', 1)
ON CONFLICT DO NOTHING;

-- 默认角色
INSERT INTO shared.admin_role (id, tenant_id, name, code, data_scope, status, sort)
VALUES
  (1, 'default', '超级管理员', 'super', 1, 1, 1),
  (2, 'default', '管理员', 'admin', 1, 1, 2),
  (3, 'default', '普通用户', 'user', 4, 1, 3)
ON CONFLICT DO NOTHING;

-- 用户角色关联
INSERT INTO shared.admin_user_role (id, tenant_id, user_id, role_id)
VALUES
  (1, 'default', 1, 1),
  (2, 'default', 2, 2)
ON CONFLICT DO NOTHING;

-- 默认部门
INSERT INTO shared.admin_dept (id, tenant_id, pid, level, tree_path, name, status, sort)
VALUES
  (1, 'default', 0, 1, '0/', '总部', 1, 1),
  (2, 'default', 1, 2, '0/1/', '技术部', 1, 1),
  (3, 'default', 1, 2, '0/1/', '市场部', 1, 2)
ON CONFLICT DO NOTHING;

-- 默认岗位
INSERT INTO shared.admin_post (id, tenant_id, name, code, status, sort)
VALUES
  (1, 'default', '总经理', 'ceo', 1, 1),
  (2, 'default', '技术总监', 'cto', 1, 2),
  (3, 'default', '开发工程师', 'dev', 1, 3)
ON CONFLICT DO NOTHING;
