-- {{.Comment}}表
CREATE TABLE IF NOT EXISTS {{.Schema}}.{{.Table}} (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',{{range .BizColumns}}
    {{.Name}}   {{.Type}}{{if not .IsNullable}} NOT NULL{{end}},{{end}}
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

CREATE INDEX IF NOT EXISTS idx_{{.Table}}_tenant_id ON {{.Schema}}.{{.Table}} (tenant_id);
CREATE INDEX IF NOT EXISTS idx_{{.Table}}_status ON {{.Schema}}.{{.Table}} (status);
CREATE INDEX IF NOT EXISTS idx_{{.Table}}_created_at ON {{.Schema}}.{{.Table}} (created_at);

ALTER TABLE {{.Schema}}.{{.Table}} ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_{{.Table}} ON {{.Schema}}.{{.Table}}
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE {{.Schema}}.{{.Table}} IS '{{.Comment}}';
