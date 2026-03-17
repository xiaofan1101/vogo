-- 创建 shared schema
CREATE SCHEMA IF NOT EXISTS shared;

-- 租户注册表（public schema）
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

-- 插入默认租户
INSERT INTO public.tenant (id, name, schema_mode, schema_name, status)
VALUES ('default', '默认租户', 'shared', 'shared', 1)
ON CONFLICT (id) DO NOTHING;

-- 临时用户表（用于第一期认证测试，第二期会被代码生成器重建）
CREATE TABLE IF NOT EXISTS shared.admin_user (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    username    VARCHAR(64) NOT NULL,
    password    VARCHAR(128) NOT NULL,
    real_name   VARCHAR(64) DEFAULT '',
    avatar      VARCHAR(255) DEFAULT '',
    status      SMALLINT DEFAULT 1,
    remark      TEXT,
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_admin_user_username ON shared.admin_user (tenant_id, username) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_admin_user_tenant_id ON shared.admin_user (tenant_id);

-- 启用 RLS
ALTER TABLE shared.admin_user ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_user ON shared.admin_user
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
