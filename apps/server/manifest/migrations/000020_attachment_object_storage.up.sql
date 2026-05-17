ALTER TABLE shared.sys_attachment ADD COLUMN IF NOT EXISTS updated_by BIGINT;
ALTER TABLE shared.sys_attachment ADD COLUMN IF NOT EXISTS deleted_by BIGINT;
ALTER TABLE shared.sys_attachment ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ;
ALTER TABLE shared.sys_attachment ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_sys_attachment_deleted_at ON shared.sys_attachment (deleted_at);

CREATE TABLE IF NOT EXISTS shared.sys_attachment_delete_queue (
    id            BIGINT PRIMARY KEY,
    tenant_id     VARCHAR(32) NOT NULL DEFAULT 'default',
    attachment_id BIGINT NOT NULL,
    driver        VARCHAR(32) NOT NULL DEFAULT '',
    path          VARCHAR(512) NOT NULL DEFAULT '',
    url           VARCHAR(512) NOT NULL DEFAULT '',
    status        VARCHAR(16) NOT NULL DEFAULT 'pending',
    error         TEXT NOT NULL DEFAULT '',
    retry_count   INT NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ DEFAULT NOW(),
    processed_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_sys_attachment_delete_queue_tenant ON shared.sys_attachment_delete_queue (tenant_id);
CREATE INDEX IF NOT EXISTS idx_sys_attachment_delete_queue_status ON shared.sys_attachment_delete_queue (status);

ALTER TABLE shared.sys_attachment_delete_queue ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_attachment_delete_queue FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation_sys_attachment_delete_queue ON shared.sys_attachment_delete_queue;
CREATE POLICY tenant_isolation_sys_attachment_delete_queue ON shared.sys_attachment_delete_queue USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

COMMENT ON TABLE shared.sys_attachment_delete_queue IS '附件远端对象延迟删除队列表';

SELECT set_config('app.tenant_id', 'default', true);

INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, misfire_policy, concurrent, status, sort, created_at)
VALUES
  (803, 'default', '附件远端对象延迟删除', 'system', 'attachment_delete_queue', '0 */10 * * * *', 0, false, 1, 0, NOW())
ON CONFLICT DO NOTHING;
