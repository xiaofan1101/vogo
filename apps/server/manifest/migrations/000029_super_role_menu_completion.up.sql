-- 补齐默认超级管理员角色的所有菜单和按钮权限。
-- 早期迁移中部分读权限绑定可能缺失，导致 admin 登录后访问新模块报 10003。

SELECT set_config('app.tenant_id', 'default', false);

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
SELECT 900000000000 + m.id, 'default', 1, m.id, NOW()
FROM shared.admin_menu m
WHERE m.tenant_id = 'default'
  AND m.deleted_at IS NULL
  AND EXISTS (
    SELECT 1
    FROM shared.admin_role r
    WHERE r.tenant_id = 'default'
      AND r.id = 1
      AND r.code = 'super'
      AND r.deleted_at IS NULL
  )
ON CONFLICT DO NOTHING;
