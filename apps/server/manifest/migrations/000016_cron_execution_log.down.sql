DROP TABLE IF EXISTS public.cron_distributed_lock;

DROP POLICY IF EXISTS tenant_isolation_sys_cron_log ON shared.sys_cron_log;
DROP TABLE IF EXISTS shared.sys_cron_log;
