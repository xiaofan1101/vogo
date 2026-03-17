-- 创建普通用户 vogo
CREATE USER vogo WITH PASSWORD '123456';

-- 修改数据库 owner 为 vogo
ALTER DATABASE vogo OWNER TO vogo;

-- 授予 public schema 的权限 (PG 15+ 需要显式授予)
GRANT ALL ON SCHEMA public TO vogo;
