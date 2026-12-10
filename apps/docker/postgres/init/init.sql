-- Server 运行账号：强制经过 RLS，不拥有数据库。
CREATE ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT PASSWORD '123456';

-- 可视化建表使用独立受限连接；不能创建 schema，也没有现有业务表 DML。
CREATE ROLE vogo_ddl LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT PASSWORD '123456';

-- SECURITY DEFINER 的无登录 owner，仅用于受控可视化建表并拥有新建的表。
CREATE ROLE vogo_schema_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT;

REVOKE vogo_schema_owner FROM vogo_app, vogo_ddl;

GRANT CONNECT ON DATABASE vogo TO vogo_app;
GRANT CONNECT ON DATABASE vogo TO vogo_ddl;

-- PG 15+ 需要显式授予 schema 权限；其余账号、schema 和函数权限由 manifest/sql/roles.sql 授予，表和序列权限由 public.sql、shared.sql 授予。
GRANT USAGE ON SCHEMA public TO vogo_app;
