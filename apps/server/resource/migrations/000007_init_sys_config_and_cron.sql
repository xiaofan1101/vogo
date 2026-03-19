-- 操作日志模块配置
INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, created_at)
VALUES (
  10001, 'default', 'system', '日志记录模块', 'sys.log.module',
  'user,role,menu,dept,post,dict-type,dict-data,config,cron,notice,attachment,online',
  'text', 1, 100, '配置哪些模块需要记录操作日志，逗号分隔', 1, NOW()
) ON CONFLICT DO NOTHING;

-- 内置定时任务
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, status, sort, created_by, created_at)
VALUES
  (10001, 'default', '清理过期日志', 'system', 'cleanExpiredLogs', '0 2 * * *', 2, 1, 1, NOW()),
  (10002, 'default', '刷新配置缓存', 'system', 'refreshConfigCache', '0 */5 * * *', 2, 2, 1, NOW())
ON CONFLICT DO NOTHING;
