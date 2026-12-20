-- ============================================================================
-- Vogo 手工测试数据：清理
-- ----------------------------------------------------------------------------
-- 用途: 删除 test-data.sql 装入的测试数据，以及测试期间在测试租户 vogo_test 里产生的全部数据。
--       只删行：表结构、索引、RLS 策略和初始化种子（manifest/sql 里的数据）都不动；pgcrypto 扩展保留。
-- 执行: psql -v ON_ERROR_STOP=1 -d <库名> -f apps/server/manifest/sql/test-data-cleanup.sql
--       用库属主或超级用户执行；也可以在 GoLand 等数据库工具里打开文件整份执行。
--       整份文件只有一条语句（一个 DO 块），自动提交模式下就是一个事务：任何一步失败都整体回滚，
--       控制台也不会停在出错的事务里；成功结束即已提交。不要在手动提交模式下执行，否则还要自己提交。
-- 删除范围（依次执行）:
--   a) 测试租户 vogo_test 不存在时报错退出（没有可清理的测试数据，或已经清理过）；
--   b) public、shared 两个 schema 里所有带 tenant_id 列的表：删 tenant_id = 'vogo_test' 的行；
--      表清单从 information_schema 动态读取，以后新增的租户表自动覆盖；
--   c) 带 id 的表（租户表 public.tenant 除外）：删保留区间（>= 9000000000000000000）的行。
--      c 和 c2 在有 tenant_id 的表上只处理 default、vogo_test，避免超级用户跨租户操作。
--      id 是 bigint 的按数值比较；id 是字符串的（套餐、订单等）只删 19 位数字串且数值在保留区间的行；
--   c2) 没有 id 列、用组合主键的表（auth_session_version、log_forward_cursor、diagnostic_capture_chunk 等）：主键里的
--       bigint 列落在保留区间的行（属于测试账号、测试外发目标等测试对象），一并删除；
--   d) 最后删 public.tenant 里的测试租户行。
--   e) 删测试租户的分区和它的 schema tenant_vogo_test（每个租户一个分区，见 tenant_partitions.sql）。
--   库里没有外键约束（项目禁止外键，初始化 SQL 不建外键），所以删除顺序不影响结果。
-- 行级安全: shared 下的租户表 FORCE ROW LEVEL SECURITY，库属主也受策略约束。这里不关 RLS，而是
--   SET LOCAL row_security = on，并在删每个租户的行之前 set_config('app.tenant_id', <租户>, true) 切到该租户上下文；
--   超级用户本来就绕过 RLS，两种账号结果一致。
-- 不会删除: 测试租户以外的租户（包括测试期间在后台新建的其他租户）的数据；Redis 里的会话和缓存；上传目录里的文件。
-- ============================================================================

DO $vt_cleanup$
DECLARE
    rec record;
    -- 测试租户的分区所在的 schema：tenant_ 加租户号（与 tenancy.TenantSchema 相同）。
    tenant_schema text := 'tenant_vogo_test';
    deleted_rows bigint;
    total_rows bigint := 0;
    ctx text;
BEGIN
    SET LOCAL row_security = on;
    SET LOCAL client_min_messages = notice;

    -- a) 测试租户必须存在
    IF NOT EXISTS (SELECT 1 FROM public.tenant WHERE id = 'vogo_test') THEN
        RAISE EXCEPTION '测试租户 vogo_test 不存在：没有要清理的测试数据（可能已经清理过）';
    END IF;

    -- b) 所有带 tenant_id 列的表：删测试租户的行
    PERFORM set_config('app.tenant_id', 'vogo_test', true);
    FOR rec IN
        SELECT c.table_schema, c.table_name
          FROM information_schema.columns c
          JOIN information_schema.tables t
            ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
         WHERE c.table_schema IN ('public', 'shared') AND c.column_name = 'tenant_id'
         ORDER BY c.table_schema, c.table_name
    LOOP
        EXECUTE format('DELETE FROM %I.%I WHERE tenant_id = %L', rec.table_schema, rec.table_name, 'vogo_test');
        GET DIAGNOSTICS deleted_rows = ROW_COUNT;
        IF deleted_rows > 0 THEN
            RAISE NOTICE 'b) %.%：删除测试租户的 % 行', rec.table_schema, rec.table_name, deleted_rows;
            total_rows := total_rows + deleted_rows;
        END IF;
    END LOOP;

    -- c) 显式指定租户，避免绕过 RLS 的角色扫描、锁住其他租户的分区。租户本身只在 d) 精确删除。
    FOREACH ctx IN ARRAY ARRAY['default', 'vogo_test'] LOOP
        PERFORM set_config('app.tenant_id', ctx, true);
        FOR rec IN
            SELECT c.table_schema, c.table_name, c.data_type,
                   CASE WHEN EXISTS (
                       SELECT 1 FROM information_schema.columns x
                        WHERE x.table_schema = c.table_schema AND x.table_name = c.table_name AND x.column_name = 'tenant_id'
                   ) THEN format('tenant_id = %L', ctx) ELSE 'TRUE' END AS tenant_filter
              FROM information_schema.columns c
              JOIN information_schema.tables t
                ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
             WHERE c.table_schema IN ('public', 'shared') AND c.column_name = 'id'
               AND (c.table_schema, c.table_name) <> ('public', 'tenant')
               AND c.data_type IN ('bigint', 'character varying')
             ORDER BY c.table_schema, c.table_name
        LOOP
            IF rec.data_type = 'bigint' THEN
                EXECUTE format('DELETE FROM %I.%I WHERE %s AND id >= 9000000000000000000', rec.table_schema, rec.table_name, rec.tenant_filter);
            ELSE
                EXECUTE format('DELETE FROM %I.%I WHERE %s AND CASE WHEN id ~ ''^9[0-9]{18}$'' THEN id::numeric >= 9000000000000000000 ELSE false END',
                               rec.table_schema, rec.table_name, rec.tenant_filter);
            END IF;
            GET DIAGNOSTICS deleted_rows = ROW_COUNT;
            IF deleted_rows > 0 THEN
                RAISE NOTICE 'c) %.%：删除保留区间编号的 % 行（% 上下文）', rec.table_schema, rec.table_name, deleted_rows, ctx;
                total_rows := total_rows + deleted_rows;
            END IF;
        END LOOP;
    END LOOP;

    -- c2) 没有 id 列、以组合主键标识的表（会话版本、日志外发进度、诊断分片等）：主键里的 bigint 列（tenant_id 以外）
    --     落在保留区间，说明这一行属于某个测试对象（测试账号、测试外发目标、测试诊断记录），一并删除。
    --     只看主键列，不看 last_id 这类普通列，避免误删真实数据。
    FOREACH ctx IN ARRAY ARRAY['default', 'vogo_test'] LOOP
        PERFORM set_config('app.tenant_id', ctx, true);
        FOR rec IN
            SELECT k.table_schema, k.table_name,
                   CASE WHEN EXISTS (
                       SELECT 1 FROM information_schema.columns x
                        WHERE x.table_schema = k.table_schema AND x.table_name = k.table_name AND x.column_name = 'tenant_id'
                   ) THEN format('tenant_id = %L', ctx) ELSE 'TRUE' END AS tenant_filter,
                   string_agg(format('%I >= 9000000000000000000', k.column_name), ' OR ') AS cond
              FROM information_schema.table_constraints tc
              JOIN information_schema.key_column_usage k
                ON k.constraint_schema = tc.constraint_schema AND k.constraint_name = tc.constraint_name
               AND k.table_schema = tc.table_schema AND k.table_name = tc.table_name
              JOIN information_schema.columns c
                ON c.table_schema = k.table_schema AND c.table_name = k.table_name AND c.column_name = k.column_name
             WHERE tc.constraint_type = 'PRIMARY KEY' AND tc.table_schema IN ('public', 'shared')
               AND c.data_type = 'bigint' AND k.column_name <> 'tenant_id'
               AND NOT EXISTS (SELECT 1 FROM information_schema.columns x
                                WHERE x.table_schema = k.table_schema AND x.table_name = k.table_name AND x.column_name = 'id')
             GROUP BY k.table_schema, k.table_name
             ORDER BY k.table_schema, k.table_name
        LOOP
            EXECUTE format('DELETE FROM %I.%I WHERE %s AND (%s)', rec.table_schema, rec.table_name, rec.tenant_filter, rec.cond);
            GET DIAGNOSTICS deleted_rows = ROW_COUNT;
            IF deleted_rows > 0 THEN
                RAISE NOTICE 'c2) %.%：删除主键引用测试对象的 % 行（% 上下文）', rec.table_schema, rec.table_name, deleted_rows, ctx;
                total_rows := total_rows + deleted_rows;
            END IF;
        END LOOP;
    END LOOP;

    -- d) 测试租户本身
    DELETE FROM public.tenant WHERE id = 'vogo_test';
    total_rows := total_rows + 1;

    -- e) 测试租户的分区和它的 schema（每个租户一个，见 tenant_partitions.sql）；分区里的行已在 b) 删完。
    FOR rec IN
        SELECT c.relname FROM pg_catalog.pg_class c
         WHERE c.relnamespace = to_regnamespace(tenant_schema) AND c.relkind = 'r'
         ORDER BY c.relname
    LOOP
        EXECUTE format('DROP TABLE %I.%I', tenant_schema, rec.relname);
    END LOOP;
    EXECUTE format('DROP SCHEMA IF EXISTS %I', tenant_schema);

    RAISE NOTICE '测试数据清理完成，共删除 % 行', total_rows;
END
$vt_cleanup$;
