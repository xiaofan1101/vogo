-- Rename the three built-in member menus without changing routes or permissions.
-- Custom titles and tenant-specific menus are preserved.
BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';
SET LOCAL app.tenant_id = 'default';

UPDATE shared.admin_menu AS menu
SET title = labels.new_title, updated_at = NOW()
FROM (VALUES
  ('TenantMemberLoginLog', '会员登录日志', '登陆日志'),
  ('MemberAuth', '会员登录配置', '登陆配置'),
  ('PlatformMemberOAuthApps', '会员公共登录应用', '登陆应用')
) AS labels(name, old_title, new_title)
WHERE menu.tenant_id = 'default'
  AND menu.pid = 600
  AND menu.type = 2
  AND menu.deleted_at IS NULL
  AND menu.name = labels.name
  AND menu.title = labels.old_title;

COMMIT;
