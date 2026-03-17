-- 代码生成配置表
CREATE TABLE shared.gen_codes (
    id              BIGINT PRIMARY KEY,
    tenant_id       VARCHAR(32) NOT NULL DEFAULT 'default',
    table_name      VARCHAR(128) NOT NULL,
    table_comment   VARCHAR(255) DEFAULT '',
    module_name     VARCHAR(64) NOT NULL,
    business_name   VARCHAR(64) NOT NULL,
    schema_name     VARCHAR(64) DEFAULT 'shared',
    gen_type        SMALLINT DEFAULT 1,
    gen_template    VARCHAR(64) DEFAULT 'crud',
    options         TEXT DEFAULT '{}',
    master_columns  TEXT DEFAULT '[]',
    status          SMALLINT DEFAULT 1,
    remark          TEXT,
    created_by      BIGINT,
    updated_by      BIGINT,
    deleted_by      BIGINT,
    created_at      TIMESTAMPTZ DEFAULT NOW(),
    updated_at      TIMESTAMPTZ DEFAULT NOW(),
    deleted_at      TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_gen_codes_table ON shared.gen_codes (tenant_id, table_name) WHERE deleted_at IS NULL;
CREATE INDEX idx_gen_codes_tenant_id ON shared.gen_codes (tenant_id);
ALTER TABLE shared.gen_codes ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_gen_codes ON shared.gen_codes USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
COMMENT ON TABLE shared.gen_codes IS '代码生成配置表';
COMMENT ON COLUMN shared.gen_codes.table_name IS '表名';
COMMENT ON COLUMN shared.gen_codes.table_comment IS '表注释';
COMMENT ON COLUMN shared.gen_codes.module_name IS '模块名';
COMMENT ON COLUMN shared.gen_codes.business_name IS '业务名称(中文)';
COMMENT ON COLUMN shared.gen_codes.gen_type IS '生成类型(1单表 2树表)';
COMMENT ON COLUMN shared.gen_codes.gen_template IS '生成模板';
COMMENT ON COLUMN shared.gen_codes.master_columns IS '字段配置JSON';
