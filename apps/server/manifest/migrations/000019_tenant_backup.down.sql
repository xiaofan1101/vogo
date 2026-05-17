SELECT set_config('app.tenant_id', 'default', true);

DELETE FROM shared.admin_role_menu WHERE menu_id IN (406, 4061, 4062, 4063);
DELETE FROM shared.admin_menu WHERE id IN (406, 4061, 4062, 4063);

DROP TABLE IF EXISTS public.tenant_backup_record;
