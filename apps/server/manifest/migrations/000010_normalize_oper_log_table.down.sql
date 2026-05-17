DO $$
BEGIN
  IF EXISTS (
    SELECT 1
      FROM information_schema.columns
     WHERE table_schema = 'shared'
       AND table_name = 'sys_log'
       AND column_name = 'request_body'
  ) THEN
    ALTER TABLE shared.sys_log RENAME COLUMN request_body TO req_body;
  END IF;

  IF EXISTS (
    SELECT 1
      FROM information_schema.columns
     WHERE table_schema = 'shared'
       AND table_name = 'sys_log'
       AND column_name = 'response_body'
  ) THEN
    ALTER TABLE shared.sys_log RENAME COLUMN response_body TO resp_body;
  END IF;

  IF to_regclass('shared.sys_oper_log') IS NULL AND to_regclass('shared.sys_log') IS NOT NULL THEN
    ALTER TABLE shared.sys_log RENAME TO sys_oper_log;
  END IF;
END $$;

DROP POLICY IF EXISTS tenant_isolation_sys_log ON shared.sys_oper_log;
CREATE POLICY tenant_isolation_sys_oper_log ON shared.sys_oper_log
  USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
