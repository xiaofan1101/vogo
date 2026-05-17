SELECT set_config('app.tenant_id', 'default', true);

DELETE FROM shared.admin_role_menu WHERE id = 10506 AND tenant_id = 'default';
DELETE FROM shared.admin_menu WHERE id = 4056 AND tenant_id = 'default';
