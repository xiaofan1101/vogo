SELECT set_config('app.tenant_id', 'default', true);

DELETE FROM shared.admin_role_menu
 WHERE tenant_id = 'default'
   AND menu_id IN (4015, 4016);

DELETE FROM shared.admin_menu
 WHERE tenant_id = 'default'
   AND id IN (4015, 4016);

DROP TABLE IF EXISTS public.tenant_package_sync_record;

ALTER TABLE public.tenant_package DROP COLUMN IF EXISTS version;
