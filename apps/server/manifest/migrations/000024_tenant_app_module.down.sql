DELETE FROM shared.admin_role_menu WHERE id IN (12100, 12101, 12102, 12103, 12104, 12105) AND tenant_id = 'default';
DELETE FROM shared.admin_menu WHERE id IN (210, 2100, 2101, 2102, 2103, 2104) AND tenant_id = 'default';
DROP TABLE IF EXISTS shared.sys_app;
