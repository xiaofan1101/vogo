-- 导出任务菜单名称同步；在已设置 app.tenant_id 的租户事务内执行。
-- __SCHEMA__ 由维护流程替换为经过校验的目标 schema；不覆盖自定义菜单名称。
UPDATE __SCHEMA__.admin_menu
SET title = '导出任务', updated_at = CURRENT_TIMESTAMP
WHERE tenant_id = current_setting('app.tenant_id', true)
  AND name = 'ExportTaskManagement'
  AND path = '/system/export-task'
  AND title = '导出中心'
  AND deleted_at IS NULL;
