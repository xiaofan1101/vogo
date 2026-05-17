ALTER TABLE {{schema}}.sys_attachment ADD COLUMN IF NOT EXISTS updated_by BIGINT;
ALTER TABLE {{schema}}.sys_attachment ADD COLUMN IF NOT EXISTS deleted_by BIGINT;
ALTER TABLE {{schema}}.sys_attachment ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ;
ALTER TABLE {{schema}}.sys_attachment ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_{{schema}}_sys_attachment_deleted_at ON {{schema}}.sys_attachment (deleted_at);

CREATE TABLE IF NOT EXISTS {{schema}}.sys_attachment_delete_queue (
    LIKE shared.sys_attachment_delete_queue INCLUDING ALL
);

ALTER TABLE {{schema}}.sys_attachment_delete_queue ENABLE ROW LEVEL SECURITY;
ALTER TABLE {{schema}}.sys_attachment_delete_queue FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation_sys_attachment_delete_queue ON {{schema}}.sys_attachment_delete_queue;
CREATE POLICY tenant_isolation_sys_attachment_delete_queue ON {{schema}}.sys_attachment_delete_queue USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
