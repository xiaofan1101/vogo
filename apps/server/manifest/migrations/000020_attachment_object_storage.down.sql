SELECT set_config('app.tenant_id', 'default', true);
DELETE FROM shared.sys_cron WHERE id = 803;

DROP TABLE IF EXISTS shared.sys_attachment_delete_queue;

ALTER TABLE shared.sys_attachment DROP COLUMN IF EXISTS deleted_at;
ALTER TABLE shared.sys_attachment DROP COLUMN IF EXISTS updated_at;
ALTER TABLE shared.sys_attachment DROP COLUMN IF EXISTS deleted_by;
ALTER TABLE shared.sys_attachment DROP COLUMN IF EXISTS updated_by;
