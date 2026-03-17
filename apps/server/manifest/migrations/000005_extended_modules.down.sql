DROP POLICY IF EXISTS tenant_isolation_admin_notice ON shared.admin_notice;
DROP TABLE IF EXISTS shared.admin_notice;

DROP POLICY IF EXISTS tenant_isolation_sys_cron ON shared.sys_cron;
DROP TABLE IF EXISTS shared.sys_cron;

DROP POLICY IF EXISTS tenant_isolation_sys_attachment ON shared.sys_attachment;
DROP TABLE IF EXISTS shared.sys_attachment;
