DROP POLICY IF EXISTS tenant_isolation_admin_post ON shared.admin_post;
DROP TABLE IF EXISTS shared.admin_post;

DROP POLICY IF EXISTS tenant_isolation_admin_dept ON shared.admin_dept;
DROP TABLE IF EXISTS shared.admin_dept;

DROP POLICY IF EXISTS tenant_isolation_admin_role_menu ON shared.admin_role_menu;
DROP TABLE IF EXISTS shared.admin_role_menu;

DROP POLICY IF EXISTS tenant_isolation_admin_menu ON shared.admin_menu;
DROP TABLE IF EXISTS shared.admin_menu;

DROP POLICY IF EXISTS tenant_isolation_admin_user_role ON shared.admin_user_role;
DROP TABLE IF EXISTS shared.admin_user_role;

DROP POLICY IF EXISTS tenant_isolation_admin_role ON shared.admin_role;
DROP TABLE IF EXISTS shared.admin_role;

-- 不删除 admin_user，由 000001 管理
