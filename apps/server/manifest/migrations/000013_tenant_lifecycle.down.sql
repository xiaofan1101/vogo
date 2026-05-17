SELECT set_config('app.tenant_id', 'default', true);

DELETE FROM shared.admin_role_menu
 WHERE tenant_id = 'default'
   AND menu_id IN (4025, 4026);

DELETE FROM shared.admin_menu
 WHERE tenant_id = 'default'
   AND id IN (4025, 4026);

DROP TABLE IF EXISTS public.tenant_renewal_record;

ALTER TABLE public.tenant DROP COLUMN IF EXISTS archive_status;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS archived_at;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS purge_after;
