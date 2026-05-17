-- 补全后台读接口权限码，保证 GET 管理接口也走后端权限矩阵。

SELECT set_config('app.tenant_id', 'default', false);

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (1011, 'default', 101, 3, '0/100/101/', 'DashboardStatsView', '查看分析统计', '', '', '', 3, 'dashboard:stats:view', 1, 1),
  (2010, 'default', 201, 3, '0/200/201/', 'UserList', '查看用户', '', '', '', 3, 'system:user:list', 1, 0),
  (2020, 'default', 202, 3, '0/200/202/', 'RoleList', '查看角色', '', '', '', 3, 'system:role:list', 1, 0),
  (2030, 'default', 203, 3, '0/200/203/', 'MenuList', '查看菜单', '', '', '', 3, 'system:menu:list', 1, 0),
  (2040, 'default', 204, 3, '0/200/204/', 'DeptList', '查看部门', '', '', '', 3, 'system:dept:list', 1, 0),
  (2050, 'default', 205, 3, '0/200/205/', 'PostList', '查看岗位', '', '', '', 3, 'system:post:list', 1, 0),
  (2060, 'default', 206, 3, '0/200/206/', 'DictTypeList', '查看字典类型', '', '', '', 3, 'system:dict-type:list', 1, 0),
  (2069, 'default', 206, 3, '0/200/206/', 'DictDataList', '查看字典数据', '', '', '', 3, 'system:dict-data:list', 1, 9),
  (2070, 'default', 207, 3, '0/200/207/', 'ConfigList', '查看系统配置', '', '', '', 3, 'system:config:list', 1, 0),
  (2080, 'default', 208, 3, '0/200/208/', 'AttachmentList', '查看文件', '', '', '', 3, 'system:attachment:list', 1, 0),
  (2090, 'default', 209, 3, '0/200/209/', 'CronList', '查看定时任务', '', '', '', 3, 'system:cron:list', 1, 0),
  (2100, 'default', 210, 3, '0/200/210/', 'NoticeList', '查看通知公告', '', '', '', 3, 'system:notice:list', 1, 0),
  (3010, 'default', 301, 3, '0/300/301/', 'OnlineList', '查看在线用户', '', '', '', 3, 'monitor:online:list', 1, 0),
  (3021, 'default', 302, 3, '0/300/302/', 'ServerView', '查看服务监控', '', '', '', 3, 'monitor:server:view', 1, 1),
  (3030, 'default', 303, 3, '0/300/303/', 'OperLogList', '查看操作日志', '', '', '', 3, 'monitor:oper-log:list', 1, 0),
  (3040, 'default', 304, 3, '0/300/304/', 'LoginLogList', '查看登录日志', '', '', '', 3, 'monitor:login-log:list', 1, 0),
  (4010, 'default', 401, 3, '0/400/401/', 'TenantPackageList', '查看套餐', '', '', '', 3, 'tenant:package:list', 1, 0),
  (4014, 'default', 401, 3, '0/400/401/', 'TenantPackageDetail', '查看套餐详情', '', '', '', 3, 'tenant:package:detail', 1, 4),
  (4020, 'default', 402, 3, '0/400/402/', 'TenantListView', '查看租户', '', '', '', 3, 'tenant:list', 1, 0),
  (4025, 'default', 402, 3, '0/400/402/', 'TenantDetailView', '查看租户详情', '', '', '', 3, 'tenant:detail', 1, 5),
  (4026, 'default', 402, 3, '0/400/402/', 'TenantStatsView', '查看租户统计', '', '', '', 3, 'tenant:stats', 1, 6),
  (5010, 'default', 501, 3, '0/500/501/', 'GenList', '查看生成配置', '', '', '', 3, 'dev:gen:list', 1, 0),
  (5015, 'default', 501, 3, '0/500/501/', 'GenDetail', '查看生成详情', '', '', '', 3, 'dev:gen:detail', 1, 5),
  (5016, 'default', 501, 3, '0/500/501/', 'GenPreview', '预览生成代码', '', '', '', 3, 'dev:gen:preview', 1, 6)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
SELECT 12000 + ROW_NUMBER() OVER (ORDER BY menu_id), 'default', 1, menu_id, NOW()
FROM (
  VALUES
    (1011),
    (2010), (2020), (2030), (2040), (2050), (2060), (2069), (2070), (2080), (2090), (2100),
    (3010), (3021), (3030), (3040),
    (4010), (4014), (4020), (4025), (4026),
    (5010), (5015), (5016)
) AS t(menu_id)
ON CONFLICT DO NOTHING;
