-- 监控大盘菜单及功能权限名称同步；在已设置 app.tenant_id 的租户事务内执行。
-- __SCHEMA__ 由维护流程替换为经过校验的目标 schema；不覆盖自定义名称。
UPDATE __SCHEMA__.admin_menu
SET title = '监控大盘', updated_at = CURRENT_TIMESTAMP
WHERE tenant_id = current_setting('app.tenant_id', true)
  AND name = 'MonitorOverview'
  AND path = '/monitor/overview'
  AND title = '运维大盘'
  AND deleted_at IS NULL;

UPDATE __SCHEMA__.admin_menu
SET title = '查看监控大盘', updated_at = CURRENT_TIMESTAMP
WHERE tenant_id = current_setting('app.tenant_id', true)
  AND name = 'MonitorOverviewView'
  AND auth_code = 'monitor:overview:view'
  AND title = '查看运维大盘'
  AND deleted_at IS NULL;
