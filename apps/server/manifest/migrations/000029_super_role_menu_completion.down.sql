SELECT set_config('app.tenant_id', 'default', false);

DELETE FROM shared.admin_role_menu rm
USING shared.admin_menu m
WHERE rm.tenant_id = 'default'
  AND rm.role_id = 1
  AND rm.menu_id = m.id
  AND rm.id = 900000000000 + m.id;
