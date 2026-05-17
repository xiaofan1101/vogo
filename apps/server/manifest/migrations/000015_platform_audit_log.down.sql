SELECT set_config('app.tenant_id', 'default', true);

DELETE FROM shared.admin_role_menu
 WHERE tenant_id = 'default'
   AND menu_id = 4041;

DELETE FROM shared.admin_menu
 WHERE tenant_id = 'default'
   AND id IN (404, 4041);

DROP TABLE IF EXISTS public.platform_audit_log;
