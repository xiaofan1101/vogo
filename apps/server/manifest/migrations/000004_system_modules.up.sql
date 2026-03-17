-- 字典类型表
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
CREATE POLICY tenant_isolation_sys_dict_type ON shared.sys_dict_type USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
COMMENT ON TABLE shared.sys_dict_type IS '字典类型表';
COMMENT ON COLUMN shared.sys_dict_type.name IS '字典名称';
COMMENT ON COLUMN shared.sys_dict_type.type IS '字典类型编码';

-- 字典数据表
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
CREATE POLICY tenant_isolation_sys_dict_data ON shared.sys_dict_data USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
COMMENT ON TABLE shared.sys_dict_data IS '字典数据表';

-- 系统配置表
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
CREATE POLICY tenant_isolation_sys_config ON shared.sys_config USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
COMMENT ON TABLE shared.sys_config IS '系统配置表';

-- 操作日志表
CREATE TABLE shared.sys_oper_log (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    title       VARCHAR(128) DEFAULT '',
    method      VARCHAR(16) DEFAULT '',
    url         VARCHAR(512) DEFAULT '',
    ip          VARCHAR(64) DEFAULT '',
    user_agent  VARCHAR(512) DEFAULT '',
    req_body    TEXT DEFAULT '',
    resp_body   TEXT DEFAULT '',
    status      SMALLINT DEFAULT 1,
    duration    INT DEFAULT 0,
    user_id     BIGINT DEFAULT 0,
    username    VARCHAR(64) DEFAULT '',
    created_at  TIMESTAMPTZ DEFAULT NOW()
);
CREATE INDEX idx_sys_oper_log_tenant_id ON shared.sys_oper_log (tenant_id);
CREATE INDEX idx_sys_oper_log_user_id ON shared.sys_oper_log (user_id);
CREATE INDEX idx_sys_oper_log_created_at ON shared.sys_oper_log (created_at);
ALTER TABLE shared.sys_oper_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_oper_log ON shared.sys_oper_log USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
COMMENT ON TABLE shared.sys_oper_log IS '操作日志表';

-- 登录日志表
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
CREATE POLICY tenant_isolation_sys_login_log ON shared.sys_login_log USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
COMMENT ON TABLE shared.sys_login_log IS '登录日志表';
