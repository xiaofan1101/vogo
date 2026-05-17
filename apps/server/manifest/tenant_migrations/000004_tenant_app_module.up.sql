CREATE TABLE IF NOT EXISTS sys_app (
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_sys_app_tenant_code ON sys_app (tenant_id, code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_sys_app_tenant_id ON sys_app (tenant_id);
