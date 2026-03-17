-- ============================================
-- 菜单种子数据
-- ============================================

-- Dashboard 目录
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (100, 'default', 0, 1, '0/', 'Dashboard', 'Dashboard', '/dashboard', '', 'lucide:layout-dashboard', 1, 1, 1)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, affix_tab, status, sort)
VALUES (101, 'default', 100, 2, '0/100/', 'Analytics', '分析页', '/analytics', '#/views/dashboard/analytics/index.vue', 'lucide:area-chart', 2, true, 1, 1)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (102, 'default', 100, 2, '0/100/', 'Workspace', '工作台', '/workspace', '#/views/dashboard/workspace/index.vue', 'carbon:workspace', 2, 1, 2)
ON CONFLICT DO NOTHING;

-- 系统管理目录
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (200, 'default', 0, 1, '0/', 'System', '系统管理', '/system', '', 'lucide:settings', 1, 1, 10)
ON CONFLICT DO NOTHING;

-- 用户管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (201, 'default', 200, 2, '0/200/', 'UserManagement', '用户管理', '/system/user', '#/views/system/user/index.vue', 'lucide:users', 2, 1, 1)
ON CONFLICT DO NOTHING;

-- 用户管理按钮权限
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2011, 'default', 201, 3, '0/200/201/', 'UserAdd', '新增用户', '', '', '', 3, 'system:user:add', 1, 1),
  (2012, 'default', 201, 3, '0/200/201/', 'UserEdit', '编辑用户', '', '', '', 3, 'system:user:edit', 1, 2),
  (2013, 'default', 201, 3, '0/200/201/', 'UserDelete', '删除用户', '', '', '', 3, 'system:user:delete', 1, 3),
  (2014, 'default', 201, 3, '0/200/201/', 'UserResetPwd', '重置密码', '', '', '', 3, 'system:user:resetPwd', 1, 4)
ON CONFLICT DO NOTHING;

-- 角色管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (202, 'default', 200, 2, '0/200/', 'RoleManagement', '角色管理', '/system/role', '#/views/system/role/index.vue', 'lucide:shield', 2, 1, 2)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2021, 'default', 202, 3, '0/200/202/', 'RoleAdd', '新增角色', '', '', '', 3, 'system:role:add', 1, 1),
  (2022, 'default', 202, 3, '0/200/202/', 'RoleEdit', '编辑角色', '', '', '', 3, 'system:role:edit', 1, 2),
  (2023, 'default', 202, 3, '0/200/202/', 'RoleDelete', '删除角色', '', '', '', 3, 'system:role:delete', 1, 3)
ON CONFLICT DO NOTHING;

-- 菜单管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (203, 'default', 200, 2, '0/200/', 'MenuManagement', '菜单管理', '/system/menu', '#/views/system/menu/index.vue', 'lucide:list-tree', 2, 1, 3)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2031, 'default', 203, 3, '0/200/203/', 'MenuAdd', '新增菜单', '', '', '', 3, 'system:menu:add', 1, 1),
  (2032, 'default', 203, 3, '0/200/203/', 'MenuEdit', '编辑菜单', '', '', '', 3, 'system:menu:edit', 1, 2),
  (2033, 'default', 203, 3, '0/200/203/', 'MenuDelete', '删除菜单', '', '', '', 3, 'system:menu:delete', 1, 3)
ON CONFLICT DO NOTHING;

-- 部门管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (204, 'default', 200, 2, '0/200/', 'DeptManagement', '部门管理', '/system/dept', '#/views/system/dept/index.vue', 'lucide:building-2', 2, 1, 4)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2041, 'default', 204, 3, '0/200/204/', 'DeptAdd', '新增部门', '', '', '', 3, 'system:dept:add', 1, 1),
  (2042, 'default', 204, 3, '0/200/204/', 'DeptEdit', '编辑部门', '', '', '', 3, 'system:dept:edit', 1, 2),
  (2043, 'default', 204, 3, '0/200/204/', 'DeptDelete', '删除部门', '', '', '', 3, 'system:dept:delete', 1, 3)
ON CONFLICT DO NOTHING;

-- 岗位管理
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (205, 'default', 200, 2, '0/200/', 'PostManagement', '岗位管理', '/system/post', '#/views/system/post/index.vue', 'lucide:briefcase', 2, 1, 5)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (2051, 'default', 205, 3, '0/200/205/', 'PostAdd', '新增岗位', '', '', '', 3, 'system:post:add', 1, 1),
  (2052, 'default', 205, 3, '0/200/205/', 'PostEdit', '编辑岗位', '', '', '', 3, 'system:post:edit', 1, 2),
  (2053, 'default', 205, 3, '0/200/205/', 'PostDelete', '删除岗位', '', '', '', 3, 'system:post:delete', 1, 3)
ON CONFLICT DO NOTHING;

-- ============================================
-- 将所有菜单分配给超级管理员角色（role_id=1）
-- ============================================
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10001, 'default', 1, 100, NOW()),
  (10002, 'default', 1, 101, NOW()),
  (10003, 'default', 1, 102, NOW()),
  (10004, 'default', 1, 200, NOW()),
  (10005, 'default', 1, 201, NOW()),
  (10006, 'default', 1, 2011, NOW()),
  (10007, 'default', 1, 2012, NOW()),
  (10008, 'default', 1, 2013, NOW()),
  (10009, 'default', 1, 2014, NOW()),
  (10010, 'default', 1, 202, NOW()),
  (10011, 'default', 1, 2021, NOW()),
  (10012, 'default', 1, 2022, NOW()),
  (10013, 'default', 1, 2023, NOW()),
  (10014, 'default', 1, 203, NOW()),
  (10015, 'default', 1, 2031, NOW()),
  (10016, 'default', 1, 2032, NOW()),
  (10017, 'default', 1, 2033, NOW()),
  (10018, 'default', 1, 204, NOW()),
  (10019, 'default', 1, 2041, NOW()),
  (10020, 'default', 1, 2042, NOW()),
  (10021, 'default', 1, 2043, NOW()),
  (10022, 'default', 1, 205, NOW()),
  (10023, 'default', 1, 2051, NOW()),
  (10024, 'default', 1, 2052, NOW()),
  (10025, 'default', 1, 2053, NOW())
ON CONFLICT DO NOTHING;
