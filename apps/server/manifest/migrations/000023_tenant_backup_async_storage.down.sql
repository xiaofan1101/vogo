DELETE FROM shared.admin_role_menu WHERE id = 10604 AND tenant_id = 'default';
DELETE FROM shared.admin_menu WHERE id = 4064 AND tenant_id = 'default';

ALTER TABLE public.tenant_backup_record
  DROP COLUMN IF EXISTS url,
  DROP COLUMN IF EXISTS object_key,
  DROP COLUMN IF EXISTS driver;
