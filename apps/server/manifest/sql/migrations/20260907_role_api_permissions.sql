-- One reviewed tenant schema per invocation. The migration runner substitutes
-- __SCHEMA__ with a validated, quoted identifier. No grants or bindings change.
ALTER TABLE __SCHEMA__.admin_role ADD COLUMN IF NOT EXISTS api_permissions jsonb NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE __SCHEMA__.config_access_key ADD COLUMN IF NOT EXISTS api_role_id bigint NOT NULL DEFAULT 0;
ALTER TABLE __SCHEMA__.job_definition ADD COLUMN IF NOT EXISTS api_role_id bigint NOT NULL DEFAULT 0;
COMMENT ON COLUMN __SCHEMA__.admin_role.api_permissions IS '显式开放 API 许可；不含后台菜单权限，不支持通配';
COMMENT ON COLUMN __SCHEMA__.config_access_key.api_role_id IS '同租户权限引用；角色失效或失联拒绝调用；0 仅用于迁移前旧凭证兼容';
COMMENT ON COLUMN __SCHEMA__.job_definition.api_role_id IS '同租户 API 权限角色引用；失效或失联拒绝调用；0 仅用于迁移前旧凭证兼容';
DO $constraints$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = '__SCHEMA__.admin_role'::regclass AND conname = 'chk_admin_role_api_permissions') THEN
    ALTER TABLE __SCHEMA__.admin_role ADD CONSTRAINT chk_admin_role_api_permissions CHECK (jsonb_typeof(api_permissions) = 'array');
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = '__SCHEMA__.config_access_key'::regclass AND conname = 'config_access_key_api_role_id_check') THEN
    ALTER TABLE __SCHEMA__.config_access_key ADD CONSTRAINT config_access_key_api_role_id_check CHECK (api_role_id >= 0);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = '__SCHEMA__.job_definition'::regclass AND conname = 'job_definition_api_role_id_check') THEN
    ALTER TABLE __SCHEMA__.job_definition ADD CONSTRAINT job_definition_api_role_id_check CHECK (api_role_id >= 0);
  END IF;
END
$constraints$;
