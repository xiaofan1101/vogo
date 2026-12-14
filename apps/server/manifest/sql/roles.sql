-- ============================================
-- Vogo 运行账号与授权（交给运维）
-- 说明: public.sql、tenant_partitions.sql、shared.sql 建完表之后，由运维用超级用户执行一次。线上只有这一个运行账号；账号名可以换成运维自己的命名，
--       换名时把本文件里的 vogo_app 和 Server 配置 database.default.user 一起换掉。
-- 账号要求（Server 生产模式启动时逐条检查）：不是超级用户、没有 BYPASSRLS、不能建库建表、不属于任何其他账号、不是业务表的属主。
--       租户隔离靠 PostgreSQL 行级安全（RLS），超级用户、BYPASSRLS 账号和表的属主都可能绕过它，所以运行账号只能读写数据。
-- 以后新建的表: PostgreSQL 的 GRANT ... ON ALL TABLES 只管执行时已有的表。文末给现有业务表的属主设了默认权限，它以后建的表
--       自动授权给运行账号；以后在 Archery 上建表如果换了账号，对那个账号也执行一次文末的两句 ALTER DEFAULT PRIVILEGES FOR ROLE。
-- 租户分区: 分区的授权照抄父表（建分区时分区函数同步）。改了父表的授权（如换了运行账号名）后，由建表账号执行一次
--       CALL public.vogo_sync_tenant_partitions(); 让已有租户的分区跟上。
-- 默认密码 123456 只用于本地开发，生产必须换掉（Server 生产模式启动时拒绝默认密码）。
-- ============================================

BEGIN;

-- 运行账号：只读写业务数据，强制经过 RLS。
DO $vogo_app_role$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'vogo_app') THEN
        CREATE ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT PASSWORD '123456';
    END IF;
END
$vogo_app_role$;
ALTER ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT;

-- 数据库和 schema：能连接、能使用 public 和 shared，不能建任何对象。public schema 只留给数据库属主建表。
DO $vogo_app_database$
BEGIN
    EXECUTE format('REVOKE CREATE ON DATABASE %I FROM vogo_app', current_database());
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO vogo_app', current_database());
END
$vogo_app_database$;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO PUBLIC;
GRANT USAGE, CREATE ON SCHEMA public TO pg_database_owner;
REVOKE CREATE ON SCHEMA public, shared FROM vogo_app;
GRANT USAGE ON SCHEMA public, shared TO vogo_app;

-- 已有的表和序列：增删改查。
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public, shared TO vogo_app;
GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA public, shared TO vogo_app;

-- 租户分区（tenant_partitions.sql）：建租户、恢复租户、清除租户时 Server 调用这两个函数，函数以建表账号的身份
-- 建分区、删分区；运行账号只能调用它们，自己仍不能建表。
GRANT EXECUTE ON FUNCTION public.vogo_create_tenant_partitions(text), public.vogo_drop_tenant_partition(text, text) TO vogo_app;
-- 分区的授权照抄父表：初始化时已建好的分区（只有平台租户 default）建在上面授权之前，按现在父表的授权同步一次。
-- 这一句在一个事务里处理所有租户，已有很多租户的库不要靠重跑本文件同步，改由建表账号执行
-- CALL public.vogo_sync_tenant_partitions();（每个租户提交一次，见 tenant_partitions.sql）。
SELECT public.vogo_create_tenant_partitions(id) FROM public.tenant WHERE deleted_at IS NULL;

-- 以后新建的表和序列：对现有业务表的属主（一般就是执行 public.sql、shared.sql 的建表账号）设默认权限。
DO $vogo_app_default_privileges$
DECLARE
    table_owner text;
BEGIN
    FOR table_owner IN
        SELECT DISTINCT tableowner FROM pg_catalog.pg_tables WHERE schemaname IN ('public', 'shared')
    LOOP
        EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public, shared GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vogo_app', table_owner);
        EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public, shared GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO vogo_app', table_owner);
    END LOOP;
END
$vogo_app_default_privileges$;

COMMIT;
