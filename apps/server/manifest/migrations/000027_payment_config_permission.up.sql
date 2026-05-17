SELECT set_config('app.tenant_id', 'default', true);

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES (4056, 'default', 405, 3, '0/400/405/', 'TenantCommerceConfig', '支付配置', '', '', '', 3, 'tenant:commerce:config', 1, 6)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES (10506, 'default', 1, 4056, NOW())
ON CONFLICT DO NOTHING;
