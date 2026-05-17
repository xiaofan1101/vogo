CREATE TABLE IF NOT EXISTS public.cron_distributed_lock (
    lock_key   VARCHAR(200) PRIMARY KEY,
    owner      VARCHAR(64) NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

COMMENT ON TABLE public.cron_distributed_lock IS '定时任务跨实例锁';

CREATE TABLE IF NOT EXISTS shared.sys_cron_log (
    id            BIGINT PRIMARY KEY,
    tenant_id     VARCHAR(32) NOT NULL DEFAULT 'default',
    task_name     VARCHAR(128) NOT NULL,
    invoke_target VARCHAR(255) NOT NULL,
    status        SMALLINT NOT NULL DEFAULT 1,
    error         TEXT NOT NULL DEFAULT '',
    duration      INT NOT NULL DEFAULT 0,
    started_at    TIMESTAMPTZ NOT NULL,
    finished_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_sys_cron_log_tenant ON shared.sys_cron_log (tenant_id);
CREATE INDEX IF NOT EXISTS idx_sys_cron_log_started ON shared.sys_cron_log (started_at);

ALTER TABLE shared.sys_cron_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_cron_log ON shared.sys_cron_log
    USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
ALTER TABLE shared.sys_cron_log FORCE ROW LEVEL SECURITY;

COMMENT ON TABLE shared.sys_cron_log IS '定时任务执行日志';
