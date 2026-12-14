-- ============================================
-- Vogo 租户分区函数
-- 说明: shared 下的租户业务表都是按 tenant_id 列表分区的父表，每个租户一个分区。租户 X 的分区放在它自己的 schema
--       t_<租户号 sha256 的前 16 位> 里，表名、索引名和父表相同；Server 在租户事务里把 search_path 设成
--       「本租户 schema, shared, public, pg_temp」，不写 schema 的表名直接落到本租户的分区上。
--       运行账号没有建表权限，建租户、恢复租户、清除租户时由 Server 调用本文件的函数，函数以属主（执行本文件的
--       建表账号）的身份建分区、删分区。
-- 执行: 建表账号在 public.sql 之后、shared.sql 之前执行（shared.sql 写种子数据前要给平台租户 default 建分区）。
--       函数属主就是执行本文件的账号：它要一直保留本库的 CREATE 权限（每个租户建一个 schema），shared 下的父表
--       也都要归它所有（挂分区、摘分区要求父表属主）。线上不要用超级用户执行：函数以属主身份运行，属主权限越小越安全。
--       运行账号的执行权限在 roles.sql 里授予。
-- 以后经 Archery 新增业务表、索引、行级安全策略或改了父表的授权后，由建表账号执行一次
--       CALL public.vogo_sync_tenant_partitions();
--       给没清除的租户补分区并同步分区的行级安全、策略、授权和索引名。它每处理完一个租户提交一次，不能放在事务块里执行。
-- 函数只能: 给存在且没删除的租户建分区、同步分区；给已删除、已归档备份、清除时间已到的租户删分区和它的空 schema。
--       不能建别的表、不能改数据、不能删平台租户 default。删分区的这些条件记在 public.tenant 和
--       public.tenant_backup_record 里，运行账号对这两张表有读写权限，所以这道检查防的是程序走错流程，拦不住拿到运行账号的人；
--       那样的人本来就能按任意租户号删光数据。
-- ============================================

BEGIN;

-- 同步一个分区：启用并强制行级安全、策略与父表一致、授权与父表一致、索引名与父表一致。
-- Server 直接访问分区（不经父表），父表的行级安全和授权管不到分区，所以分区要有自己的一份。
-- 只给本文件的函数和存储过程调用，不授权给任何账号。
CREATE FUNCTION public.vogo_sync_tenant_partition(p_parent regclass, p_partition regclass)
RETURNS void
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    item record;
    qualified text := p_partition::text;
    partition_schema text := (SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.oid = p_partition);
    partition_name text := (SELECT relname FROM pg_class WHERE oid = p_partition);
    parent_name text := (SELECT relname FROM pg_class WHERE oid = p_parent);
BEGIN
    IF NOT (SELECT relrowsecurity FROM pg_class WHERE oid = p_partition) THEN
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', qualified);
    END IF;
    IF NOT (SELECT relforcerowsecurity FROM pg_class WHERE oid = p_partition) THEN
        EXECUTE format('ALTER TABLE %s FORCE ROW LEVEL SECURITY', qualified);
    END IF;

    -- 策略：分区上多出来的、和父表不一样的先删掉，再按父表补齐。
    FOR item IN
        SELECT child.policyname
          FROM pg_policies child
         WHERE child.schemaname = partition_schema AND child.tablename = partition_name
           AND NOT EXISTS (
               SELECT 1 FROM pg_policies parent
                WHERE parent.schemaname = 'shared' AND parent.tablename = parent_name
                  AND parent.policyname = child.policyname
                  AND parent.permissive = child.permissive
                  AND parent.roles = child.roles
                  AND parent.cmd = child.cmd
                  AND parent.qual IS NOT DISTINCT FROM child.qual
                  AND parent.with_check IS NOT DISTINCT FROM child.with_check
           )
    LOOP
        EXECUTE format('DROP POLICY %I ON %s', item.policyname, qualified);
    END LOOP;
    FOR item IN
        SELECT parent.*
          FROM pg_policies parent
         WHERE parent.schemaname = 'shared' AND parent.tablename = parent_name
           AND NOT EXISTS (
               SELECT 1 FROM pg_policy existing
                WHERE existing.polrelid = p_partition AND existing.polname = parent.policyname
           )
    LOOP
        EXECUTE format('CREATE POLICY %I ON %s AS %s FOR %s TO %s%s%s',
            item.policyname, qualified, item.permissive, item.cmd,
            (SELECT string_agg(CASE WHEN role_name = 'public' THEN 'PUBLIC' ELSE quote_ident(role_name) END, ', ')
               FROM unnest(item.roles) AS role_name),
            CASE WHEN item.qual IS NULL THEN '' ELSE ' USING (' || item.qual || ')' END,
            CASE WHEN item.with_check IS NULL THEN '' ELSE ' WITH CHECK (' || item.with_check || ')' END);
    END LOOP;

    -- 授权：分区上的全部表权限（增删改查，以及清空表、外键引用、触发器、维护）与父表一致，父表的属主、分区的属主
    -- 自己不算。清空表不经过行级安全，父表没有给的，分区上也一定没有。
    FOR item IN
        WITH wanted AS (
            SELECT acl.grantee, acl.privilege_type
              FROM pg_class c, aclexplode(COALESCE(c.relacl, acldefault('r', c.relowner))) acl
             WHERE c.oid = p_parent AND acl.grantee <> c.relowner
        ), current_acl AS (
            SELECT acl.grantee, acl.privilege_type
              FROM pg_class c, aclexplode(COALESCE(c.relacl, acldefault('r', c.relowner))) acl
             WHERE c.oid = p_partition AND acl.grantee <> c.relowner
        )
        (SELECT 'GRANT' AS action, grantee, privilege_type FROM wanted
         EXCEPT SELECT 'GRANT', grantee, privilege_type FROM current_acl)
        UNION ALL
        (SELECT 'REVOKE', grantee, privilege_type FROM current_acl
         EXCEPT SELECT 'REVOKE', grantee, privilege_type FROM wanted)
    LOOP
        EXECUTE format('%s %s ON %s %s %s', item.action, item.privilege_type, qualified,
            CASE WHEN item.action = 'GRANT' THEN 'TO' ELSE 'FROM' END,
            CASE WHEN item.grantee = 0 THEN 'PUBLIC' ELSE quote_ident((SELECT rolname FROM pg_roles WHERE oid = item.grantee)) END);
    END LOOP;

    -- 索引名：数据库给分区建的索引名是自动拼的，改成父表索引的名字（每个租户一个 schema，同名不冲突）；
    -- 后端按唯一约束名判断重复（如 uk_admin_post_code）时，分区报出来的名字和父表一样。
    FOR item IN
        SELECT child.relname AS child_name, parent_index.relname AS wanted
          FROM pg_index pi
          JOIN pg_class child ON child.oid = pi.indexrelid
          JOIN pg_inherits link ON link.inhrelid = child.oid
          JOIN pg_class parent_index ON parent_index.oid = link.inhparent
         WHERE pi.indrelid = p_partition AND child.relname <> parent_index.relname
    LOOP
        EXECUTE format('ALTER INDEX %I.%I RENAME TO %I', partition_schema, item.child_name, item.wanted);
    END LOOP;
END;
$$;

-- 给一个租户在 shared 下每张按 tenant_id 列表分区的父表上建好分区，并同步它的 schema 和所有分区。可以重复调用：
-- 已建好的只做同步。返回这次新建的分区数。不检查租户的状态，由调用方检查；只给本文件的函数和存储过程调用。
-- 挂分区（ATTACH）只对父表加 SHARE UPDATE EXCLUSIVE 锁，不挡其他租户读写；CREATE TABLE ... PARTITION OF
-- 要对父表加 ACCESS EXCLUSIVE 锁，会挡住所有租户，所以先建独立表再挂上。
CREATE FUNCTION public.vogo_ensure_tenant_partitions(p_tenant_id text)
RETURNS integer
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    tenant_schema text;
    schema_comment text := 'vogo tenant ' || p_tenant_id;
    parent record;
    item record;
    candidate regclass;
    created integer := 0;
BEGIN
    -- schema 名只是标签（与 Server 的 tenancy.TenantSchema 算法相同），认分区一律按分区实际装的租户号；
    -- 不同租户号的哈希前缀撞上时，schema 注释对不上，直接报错，不会混用别的租户的 schema。
    tenant_schema := 't_' || left(encode(sha256(convert_to(p_tenant_id, 'UTF8')), 'hex'), 16);
    IF to_regnamespace(tenant_schema) IS NULL THEN
        EXECUTE format('CREATE SCHEMA %I', tenant_schema);
        EXECUTE format('COMMENT ON SCHEMA %I IS %L', tenant_schema, schema_comment);
    ELSIF obj_description(to_regnamespace(tenant_schema), 'pg_namespace') IS DISTINCT FROM schema_comment THEN
        RAISE EXCEPTION 'schema % is already used by another tenant', tenant_schema USING ERRCODE = '42P07';
    END IF;
    -- schema 的权限（USAGE、CREATE）与 shared 一致，属主自己不算。
    FOR item IN
        WITH wanted AS (
            SELECT acl.grantee, acl.privilege_type
              FROM pg_namespace n, aclexplode(COALESCE(n.nspacl, acldefault('n', n.nspowner))) acl
             WHERE n.nspname = 'shared' AND acl.grantee <> n.nspowner
        ), current_acl AS (
            SELECT acl.grantee, acl.privilege_type
              FROM pg_namespace n, aclexplode(COALESCE(n.nspacl, acldefault('n', n.nspowner))) acl
             WHERE n.nspname = tenant_schema AND acl.grantee <> n.nspowner
        )
        (SELECT 'GRANT' AS action, grantee, privilege_type FROM wanted
         EXCEPT SELECT 'GRANT', grantee, privilege_type FROM current_acl)
        UNION ALL
        (SELECT 'REVOKE', grantee, privilege_type FROM current_acl
         EXCEPT SELECT 'REVOKE', grantee, privilege_type FROM wanted)
    LOOP
        EXECUTE format('%s %s ON SCHEMA %I %s %s', item.action, item.privilege_type, tenant_schema,
            CASE WHEN item.action = 'GRANT' THEN 'TO' ELSE 'FROM' END,
            CASE WHEN item.grantee = 0 THEN 'PUBLIC' ELSE quote_ident((SELECT rolname FROM pg_roles WHERE oid = item.grantee)) END);
    END LOOP;

    -- 只处理按 tenant_id 一列做列表分区的父表。
    FOR parent IN
        SELECT c.oid, c.relname
          FROM pg_class c
          JOIN pg_namespace n ON n.oid = c.relnamespace
          JOIN pg_partitioned_table pt ON pt.partrelid = c.oid
          JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum = pt.partattrs[0]
         WHERE n.nspname = 'shared' AND c.relkind = 'p' AND NOT c.relispartition
           AND pt.partstrat = 'l' AND pt.partnatts = 1 AND a.attname = 'tenant_id'
         ORDER BY c.relname
    LOOP
        -- 按 schema 和表名找候选，再核对它是不是这张父表上装这个租户号的分区（只核对这一张，不逐个反解所有分区）。
        candidate := to_regclass(format('%I.%I', tenant_schema, parent.relname));
        IF candidate IS NULL THEN
            EXECUTE format(
                'CREATE TABLE %I.%I (LIKE shared.%I INCLUDING DEFAULTS INCLUDING CONSTRAINTS INCLUDING GENERATED INCLUDING STORAGE INCLUDING COMPRESSION INCLUDING COMMENTS)',
                tenant_schema, parent.relname, parent.relname);
            EXECUTE format('ALTER TABLE shared.%I ATTACH PARTITION %I.%I FOR VALUES IN (%L)',
                parent.relname, tenant_schema, parent.relname, p_tenant_id);
            candidate := format('%I.%I', tenant_schema, parent.relname)::regclass;
            created := created + 1;
        ELSIF NOT EXISTS (
            SELECT 1 FROM pg_inherits i JOIN pg_class p ON p.oid = i.inhrelid
             WHERE i.inhrelid = candidate AND i.inhparent = parent.oid
               AND pg_get_expr(p.relpartbound, p.oid) = format('FOR VALUES IN (%L)', p_tenant_id)
        ) THEN
            RAISE EXCEPTION 'table %.% exists but is not the partition of tenant %', tenant_schema, parent.relname, p_tenant_id
                USING ERRCODE = '42P07';
        END IF;
        PERFORM public.vogo_sync_tenant_partition(parent.oid::regclass, candidate);
    END LOOP;
    RETURN created;
END;
$$;

-- 给存在且没删除的租户建好分区、同步分区，返回这次新建的分区数。建租户、恢复租户时 Server 在写入租户数据之前、
-- 同一个事务里调用（同一事务里刚插入的租户行也看得到）。
CREATE FUNCTION public.vogo_create_tenant_partitions(p_tenant_id text)
RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET lock_timeout = '5s'
AS $$
BEGIN
    -- 租户号格式与后端校验一致：小写字母、数字、下划线，1 到 32 个字符。
    IF p_tenant_id IS NULL OR p_tenant_id !~ '^[a-z0-9_]{1,32}$' THEN
        RAISE EXCEPTION 'invalid tenant id' USING ERRCODE = '22023';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM public.tenant WHERE id = p_tenant_id AND deleted_at IS NULL) THEN
        RAISE EXCEPTION 'tenant % does not exist', p_tenant_id USING ERRCODE = '22023';
    END IF;
    RETURN public.vogo_ensure_tenant_partitions(p_tenant_id);
END;
$$;

-- 删一个租户在一张父表上的分区，删完最后一张时把它的空 schema 一起删掉（清除租户的最后一步）。
-- 一次只删一张表：删分区要对父表加 ACCESS EXCLUSIVE 锁，锁持有到事务结束，所以每张表一个短事务；等锁期间后面要用这张
-- 父表的语句都排在它后面，所以拿不到锁 0.5 秒就放弃（Server 下一批再删）。只删已删除、已归档备份、清除时间已到的租户，
-- 条件与 Server 的清除任务一致；平台租户 default 永远不删。返回 true 表示删了，false 表示这张表上本来就没有这个租户的分区。
CREATE FUNCTION public.vogo_drop_tenant_partition(p_tenant_id text, p_table text)
RETURNS boolean
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
SET lock_timeout = '500ms'
AS $$
DECLARE
    tenant_schema text;
    candidate regclass;
BEGIN
    IF p_tenant_id IS NULL OR p_tenant_id !~ '^[a-z0-9_]{1,32}$' OR p_tenant_id = 'default' THEN
        RAISE EXCEPTION 'invalid tenant id' USING ERRCODE = '22023';
    END IF;
    IF p_table IS NULL OR p_table !~ '^[a-z][a-z0-9_]{0,62}$' THEN
        RAISE EXCEPTION 'invalid table name' USING ERRCODE = '22023';
    END IF;
    -- 锁住租户行再检查，检查完到删表之间租户状态不会被改掉。
    PERFORM 1 FROM public.tenant t
     WHERE t.id = p_tenant_id
       AND t.deleted_at IS NOT NULL
       AND t.archive_status = 'purging'
       AND t.purge_after <= now()
       AND EXISTS (
           SELECT 1 FROM public.tenant_backup_record b
            WHERE b.tenant_id = t.id AND b.type = 'archive' AND b.status = 'success'
       )
       FOR SHARE OF t;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'tenant % is not ready for purge', p_tenant_id USING ERRCODE = '55000';
    END IF;
    -- 按 schema 和表名找候选，核对它所在的 schema 是这个租户的（注释对得上）、它是这张父表上装这个租户号的分区，不只按名字删。
    tenant_schema := 't_' || left(encode(sha256(convert_to(p_tenant_id, 'UTF8')), 'hex'), 16);
    IF obj_description(to_regnamespace(tenant_schema), 'pg_namespace') IS DISTINCT FROM 'vogo tenant ' || p_tenant_id THEN
        RETURN false;
    END IF;
    candidate := to_regclass(format('%I.%I', tenant_schema, p_table));
    IF candidate IS NULL OR NOT EXISTS (
        SELECT 1 FROM pg_inherits i
          JOIN pg_class parent ON parent.oid = i.inhparent
          JOIN pg_class p ON p.oid = i.inhrelid
         WHERE i.inhrelid = candidate
           AND parent.relnamespace = 'shared'::regnamespace AND parent.relname = p_table
           AND pg_get_expr(p.relpartbound, p.oid) = format('FOR VALUES IN (%L)', p_tenant_id)
    ) THEN
        RETURN false;
    END IF;
    EXECUTE format('DROP TABLE %I.%I', tenant_schema, p_table);
    -- 删完最后一张表把空 schema 删掉；schema 里还有表以外的东西时留着它，不连带回滚刚删的表。
    IF NOT EXISTS (SELECT 1 FROM pg_class WHERE relnamespace = to_regnamespace(tenant_schema)) THEN
        BEGIN
            EXECUTE format('DROP SCHEMA %I RESTRICT', tenant_schema);
        EXCEPTION WHEN dependent_objects_still_exist THEN
            NULL;
        END;
    END IF;
    RETURN true;
END;
$$;

-- 给没清除的租户（在用的、已删除但还没开始清除的）补分区、同步分区，每处理完一个租户提交一次（一次处理全部租户会把
-- 锁表撑满并挡住读写）。由建表账号在新增业务表、索引、策略或改了父表授权后执行：CALL public.vogo_sync_tenant_partitions();
-- 存储过程不能带 SET 子句：带了就不能执行 COMMIT。它引用的对象都写明了 schema。
CREATE PROCEDURE public.vogo_sync_tenant_partitions()
LANGUAGE plpgsql
AS $$
DECLARE
    tenant_id text;
BEGIN
    FOR tenant_id IN
        SELECT id FROM public.tenant WHERE archive_status IN ('active', 'archived') ORDER BY id
    LOOP
        PERFORM public.vogo_ensure_tenant_partitions(tenant_id);
        COMMIT;
    END LOOP;
END;
$$;

-- 函数建好时 PostgreSQL 默认允许所有账号执行，先全部收回；运行账号的执行权限在 roles.sql 里授予。
REVOKE ALL ON FUNCTION public.vogo_sync_tenant_partition(regclass, regclass) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.vogo_ensure_tenant_partitions(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.vogo_create_tenant_partitions(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.vogo_drop_tenant_partition(text, text) FROM PUBLIC;
REVOKE ALL ON PROCEDURE public.vogo_sync_tenant_partitions() FROM PUBLIC;

COMMIT;
