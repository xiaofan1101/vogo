-- 补全系统、监控、开发工具模块菜单和按钮权限

SELECT set_config('app.tenant_id', 'default', false);

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES
  (206, 'default', 200, 2, '0/200/', 'DictManagement', '字典管理', '/system/dict', '#/views/system/dict/index.vue', 'lucide:book-open', 2, 1, 6),
  (207, 'default', 200, 2, '0/200/', 'ConfigManagement', '系统配置', '/system/config', '#/views/system/config/index.vue', 'lucide:sliders-horizontal', 2, 1, 7),
  (208, 'default', 200, 2, '0/200/', 'AttachmentManagement', '文件管理', '/system/attachment', '#/views/system/attachment/index.vue', 'lucide:paperclip', 2, 1, 8),
  (209, 'default', 200, 2, '0/200/', 'CronManagement', '定时任务', '/system/cron', '#/views/system/cron/index.vue', 'lucide:clock', 2, 1, 9),
  (210, 'default', 200, 2, '0/200/', 'NoticeManagement', '通知公告', '/system/notice', '#/views/system/notice/index.vue', 'lucide:bell', 2, 1, 10),
  (300, 'default', 0, 1, '0/', 'Monitor', '系统监控', '/monitor', '', 'lucide:activity', 1, 1, 20),
  (301, 'default', 300, 2, '0/300/', 'OnlineUser', '在线用户', '/monitor/online', '#/views/monitor/online/index.vue', 'lucide:users', 2, 1, 1),
  (302, 'default', 300, 2, '0/300/', 'ServerMonitor', '服务监控', '/monitor/server', '#/views/monitor/server/index.vue', 'lucide:server', 2, 1, 2),
  (303, 'default', 300, 2, '0/300/', 'OperLogManagement', '操作日志', '/monitor/oper-log', '#/views/system/oper-log/index.vue', 'lucide:file-text', 2, 1, 3),
  (304, 'default', 300, 2, '0/300/', 'LoginLogManagement', '登录日志', '/monitor/login-log', '#/views/system/login-log/index.vue', 'lucide:log-in', 2, 1, 4),
  (500, 'default', 0, 1, '0/', 'DevTools', '开发工具', '/dev', '', 'lucide:code', 1, 1, 30),
  (501, 'default', 500, 2, '0/500/', 'CodeGenerator', '代码生成', '/dev/gen', '#/views/dev/gen/index.vue', 'lucide:file-code', 2, 1, 1),
  (502, 'default', 500, 2, '0/500/', 'GenConfig', '生成配置', '/dev/gen/config/:id', '#/views/dev/gen/config.vue', '', 2, 1, 2)
ON CONFLICT DO NOTHING;

UPDATE shared.admin_menu
SET hide_in_menu = TRUE
WHERE tenant_id = 'default'
  AND id = 502;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2061, 'default', 206, 3, '0/200/206/', 'DictTypeAdd', '新增字典类型', '', '', '', 3, 'system:dict-type:add', 1, 1),
  (2062, 'default', 206, 3, '0/200/206/', 'DictTypeEdit', '编辑字典类型', '', '', '', 3, 'system:dict-type:edit', 1, 2),
  (2063, 'default', 206, 3, '0/200/206/', 'DictTypeDelete', '删除字典类型', '', '', '', 3, 'system:dict-type:delete', 1, 3),
  (2064, 'default', 206, 3, '0/200/206/', 'DictTypeStatus', '启停字典类型', '', '', '', 3, 'system:dict-type:status', 1, 4),
  (2065, 'default', 206, 3, '0/200/206/', 'DictDataAdd', '新增字典数据', '', '', '', 3, 'system:dict-data:add', 1, 5),
  (2066, 'default', 206, 3, '0/200/206/', 'DictDataEdit', '编辑字典数据', '', '', '', 3, 'system:dict-data:edit', 1, 6),
  (2067, 'default', 206, 3, '0/200/206/', 'DictDataDelete', '删除字典数据', '', '', '', 3, 'system:dict-data:delete', 1, 7),
  (2068, 'default', 206, 3, '0/200/206/', 'DictDataStatus', '启停字典数据', '', '', '', 3, 'system:dict-data:status', 1, 8),
  (2071, 'default', 207, 3, '0/200/207/', 'ConfigAdd', '新增系统配置', '', '', '', 3, 'system:config:add', 1, 1),
  (2072, 'default', 207, 3, '0/200/207/', 'ConfigEdit', '编辑系统配置', '', '', '', 3, 'system:config:edit', 1, 2),
  (2073, 'default', 207, 3, '0/200/207/', 'ConfigDelete', '删除系统配置', '', '', '', 3, 'system:config:delete', 1, 3),
  (2081, 'default', 208, 3, '0/200/208/', 'AttachmentUpload', '上传文件', '', '', '', 3, 'system:attachment:upload', 1, 1),
  (2082, 'default', 208, 3, '0/200/208/', 'AttachmentDelete', '删除文件', '', '', '', 3, 'system:attachment:delete', 1, 2),
  (2091, 'default', 209, 3, '0/200/209/', 'CronAdd', '新增定时任务', '', '', '', 3, 'system:cron:add', 1, 1),
  (2092, 'default', 209, 3, '0/200/209/', 'CronEdit', '编辑定时任务', '', '', '', 3, 'system:cron:edit', 1, 2),
  (2093, 'default', 209, 3, '0/200/209/', 'CronDelete', '删除定时任务', '', '', '', 3, 'system:cron:delete', 1, 3),
  (2094, 'default', 209, 3, '0/200/209/', 'CronStatus', '启停定时任务', '', '', '', 3, 'system:cron:status', 1, 4),
  (2101, 'default', 210, 3, '0/200/210/', 'NoticeAdd', '新增通知公告', '', '', '', 3, 'system:notice:add', 1, 1),
  (2102, 'default', 210, 3, '0/200/210/', 'NoticeEdit', '编辑通知公告', '', '', '', 3, 'system:notice:edit', 1, 2),
  (2103, 'default', 210, 3, '0/200/210/', 'NoticeDelete', '删除通知公告', '', '', '', 3, 'system:notice:delete', 1, 3),
  (2104, 'default', 210, 3, '0/200/210/', 'NoticeStatus', '启停通知公告', '', '', '', 3, 'system:notice:status', 1, 4),
  (3011, 'default', 301, 3, '0/300/301/', 'OnlineKick', '踢出在线用户', '', '', '', 3, 'monitor:online:kick', 1, 1),
  (3031, 'default', 303, 3, '0/300/303/', 'OperLogDelete', '删除操作日志', '', '', '', 3, 'monitor:oper-log:delete', 1, 1),
  (3032, 'default', 303, 3, '0/300/303/', 'OperLogClean', '清空操作日志', '', '', '', 3, 'monitor:oper-log:clean', 1, 2),
  (3041, 'default', 304, 3, '0/300/304/', 'LoginLogDelete', '删除登录日志', '', '', '', 3, 'monitor:login-log:delete', 1, 1),
  (3042, 'default', 304, 3, '0/300/304/', 'LoginLogClean', '清空登录日志', '', '', '', 3, 'monitor:login-log:clean', 1, 2),
  (5011, 'default', 501, 3, '0/500/501/', 'GenEdit', '保存生成配置', '', '', '', 3, 'dev:gen:edit', 1, 1),
  (5012, 'default', 501, 3, '0/500/501/', 'GenDelete', '删除生成配置', '', '', '', 3, 'dev:gen:delete', 1, 2),
  (5013, 'default', 501, 3, '0/500/501/', 'GenSync', '同步表字段', '', '', '', 3, 'dev:gen:sync', 1, 3),
  (5014, 'default', 501, 3, '0/500/501/', 'GenExecute', '执行代码生成', '', '', '', 3, 'dev:gen:execute', 1, 4)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
SELECT 11000 + ROW_NUMBER() OVER (ORDER BY menu_id), 'default', 1, menu_id, NOW()
FROM (
  VALUES
    (206), (2061), (2062), (2063), (2064), (2065), (2066), (2067), (2068),
    (207), (2071), (2072), (2073),
    (208), (2081), (2082),
    (209), (2091), (2092), (2093), (2094),
    (210), (2101), (2102), (2103), (2104),
    (300), (301), (3011), (302), (303), (3031), (3032), (304), (3041), (3042),
    (500), (501), (5011), (5012), (5013), (5014), (502)
) AS t(menu_id)
ON CONFLICT DO NOTHING;
