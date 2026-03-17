-- 附件/文件管理表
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
CREATE POLICY tenant_isolation_sys_attachment ON shared.sys_attachment USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
COMMENT ON TABLE shared.sys_attachment IS '附件表';

-- 定时任务表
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
CREATE POLICY tenant_isolation_sys_cron ON shared.sys_cron USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
COMMENT ON TABLE shared.sys_cron IS '定时任务表';

-- 通知公告表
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
CREATE POLICY tenant_isolation_admin_notice ON shared.admin_notice USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
COMMENT ON TABLE shared.admin_notice IS '通知公告表';
COMMENT ON COLUMN shared.admin_notice.type IS '类型(1通知 2公告)';
