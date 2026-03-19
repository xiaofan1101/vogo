-- 000008_tenant_management.down.sql

-- 删除定时任务
DELETE FROM shared.sys_cron WHERE id IN (801, 802);

-- 删除菜单角色关联
DELETE FROM shared.admin_role_menu WHERE menu_id IN (400, 401, 4011, 4012, 4013, 402, 4021, 4022, 4023, 4024, 403);

-- 删除菜单
DELETE FROM shared.admin_menu WHERE id IN (400, 401, 4011, 4012, 4013, 402, 4021, 4022, 4023, 4024, 403);

-- 删除配额覆盖表
DROP TABLE IF EXISTS public.tenant_quota;

-- 删除套餐表
DROP TABLE IF EXISTS public.tenant_package;

-- 回滚 tenant 表扩展字段
ALTER TABLE public.tenant DROP COLUMN IF EXISTS package_id;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS contact_name;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS contact_phone;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS contact_email;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS domain;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS logo;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS theme;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS expire_at;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS grace_days;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS sort;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS created_by;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS updated_by;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS deleted_by;
ALTER TABLE public.tenant DROP COLUMN IF EXISTS deleted_at;
