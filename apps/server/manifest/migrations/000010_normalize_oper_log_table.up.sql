-- 统一操作日志表名，服务层使用 sys_log。

DO $$
BEGIN
  IF to_regclass('shared.sys_log') IS NULL AND to_regclass('shared.sys_oper_log') IS NOT NULL THEN
    ALTER TABLE shared.sys_oper_log RENAME TO sys_log;
  END IF;

  IF EXISTS (
    SELECT 1
      FROM information_schema.columns
     WHERE table_schema = 'shared'
       AND table_name = 'sys_log'
       AND column_name = 'req_body'
  ) THEN
    ALTER TABLE shared.sys_log RENAME COLUMN req_body TO request_body;
  END IF;

  IF EXISTS (
    SELECT 1
      FROM information_schema.columns
     WHERE table_schema = 'shared'
       AND table_name = 'sys_log'
       AND column_name = 'resp_body'
  ) THEN
    ALTER TABLE shared.sys_log RENAME COLUMN resp_body TO response_body;
  END IF;
END $$;

DROP POLICY IF EXISTS tenant_isolation_sys_oper_log ON shared.sys_log;
DROP POLICY IF EXISTS tenant_isolation_sys_log ON shared.sys_log;

ALTER TABLE shared.sys_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_log ON shared.sys_log
  USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);

CREATE INDEX IF NOT EXISTS idx_sys_log_tenant_id ON shared.sys_log (tenant_id);
CREATE INDEX IF NOT EXISTS idx_sys_log_user_id ON shared.sys_log (user_id);
CREATE INDEX IF NOT EXISTS idx_sys_log_created_at ON shared.sys_log (created_at);

COMMENT ON TABLE shared.sys_log IS '操作日志表';
