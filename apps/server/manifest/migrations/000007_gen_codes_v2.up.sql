-- 代码生成配置表 v2（重建，对齐 HotGo 数据模型）
DROP TABLE IF EXISTS shared.gen_codes;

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
CREATE POLICY tenant_isolation_gen_codes ON shared.gen_codes USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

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
