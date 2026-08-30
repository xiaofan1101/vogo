-- Server 运行账号：强制经过 RLS，不拥有数据库。
CREATE ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD '123456';

-- isolated 租户需要创建 tenant_xxx schema；对象初始化仍由 postgres 管理账号执行。
GRANT CONNECT, CREATE ON DATABASE vogo TO vogo_app;

-- PG 15+ 需要显式授予 schema 权限；具体表和序列权限由 manifest/sql 初始化脚本授予。
GRANT USAGE ON SCHEMA public TO vogo_app;
