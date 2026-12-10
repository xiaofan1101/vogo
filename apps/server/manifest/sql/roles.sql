-- ============================================
-- Vogo 数据库账号与权限初始化
-- 说明: 运维用超级用户对准备好的空数据库执行一次，必须在 public.sql、shared.sql 之前；之后由数据库属主账号执行 public.sql、shared.sql。
-- 内容: 三个数据库账号及其属性、数据库和 public schema 的权限、受控可视化建表函数。这些语句只有超级用户能执行：
--       建账号和改 SUPERUSER、BYPASSRLS 等属性要超级用户；建表函数的属主必须是 vogo_schema_owner，而 vogo_schema_owner
--       不能有任何成员（Server 启动时检查），只有超级用户能把属主改给它。
-- 账号:  vogo_app            Server 运行账号，只能读写业务表，强制经过 RLS，不能建表；
--        vogo_ddl            可视化建表账号，只能调用受控建表函数；
--        vogo_schema_owner   不能登录，受控建表函数和它建出的表归它所有。
-- 默认密码 123456 只用于本地开发，生产部署必须改掉（Server 生产模式启动时拒绝默认密码）。
-- ============================================

BEGIN;

-- public schema 只给数据库属主建表（PG 15 起 public schema 本就归数据库属主），其他账号只能使用。
CREATE SCHEMA IF NOT EXISTS public;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO PUBLIC;
GRANT USAGE, CREATE ON SCHEMA public TO pg_database_owner;

-- Server 运行账号与初始化/迁移管理账号分离。默认密码仅用于本地开发，生产部署必须覆盖。
DO $vogo_app_role$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'vogo_app') THEN
        CREATE ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT PASSWORD '123456';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'vogo_ddl') THEN
        CREATE ROLE vogo_ddl LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT PASSWORD '123456';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'vogo_schema_owner') THEN
        CREATE ROLE vogo_schema_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT;
    END IF;
END
$vogo_app_role$;
ALTER ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT;
ALTER ROLE vogo_ddl LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT;
ALTER ROLE vogo_schema_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT;
REVOKE vogo_schema_owner FROM vogo_app, vogo_ddl;
DO $vogo_app_database$
BEGIN
    EXECUTE format('REVOKE CREATE ON DATABASE %I FROM vogo_app', current_database());
    EXECUTE format('REVOKE CREATE ON DATABASE %I FROM vogo_ddl', current_database());
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO vogo_app', current_database());
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO vogo_ddl', current_database());
END
$vogo_app_database$;
GRANT USAGE, CREATE ON SCHEMA public TO vogo_schema_owner;
GRANT USAGE ON SCHEMA public TO vogo_app;
GRANT USAGE ON SCHEMA public TO vogo_ddl;

-- 可视化建表只接受结构化列定义。登录角色 vogo_ddl 没有任何业务 schema CREATE，
-- 新表天然归属 NOLOGIN 的 vogo_schema_owner，不能由 DDL 登录凭据 ALTER/DROP 或绕过 RLS。
-- 建出的表按数据库规范的标准建表模板：tenant_id 默认 'default'，有 idx_<表>_tenant 索引，启用并强制 RLS、带租户隔离策略。
CREATE OR REPLACE FUNCTION public.vogo_create_visual_table(
    target_table text,
    column_specs jsonb,
    table_description text
)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $vogo_create_visual_table$
DECLARE
    -- 租户业务表只在共享 schema 中按 tenant_id + RLS 隔离。
    target_schema constant text := 'shared';
    column_spec jsonb;
    column_name text;
    column_type text;
    column_comment text;
    default_value text;
    default_literal text;
    column_definition text;
    column_definitions text[] := ARRAY[]::text[];
    seen_names text[] := ARRAY[]::text[];
    numeric_parts text[];
    precision_value integer;
    scale_value integer;
    primary_count integer := 0;
    tenant_column_count integer := 0;
    column_nullable boolean;
    column_primary boolean;
    policy_name text;
    sequence_info record;
BEGIN
    IF target_table IS NULL
       OR octet_length(target_table) > 46
       OR target_table !~ '^[A-Za-z_][A-Za-z0-9_]*$' THEN
        RAISE EXCEPTION 'invalid visual table name' USING ERRCODE = '22023';
    END IF;
    IF table_description IS NOT NULL AND octet_length(table_description) > 4096 THEN
        RAISE EXCEPTION 'visual table comment is too long' USING ERRCODE = '22023';
    END IF;
    IF COALESCE(jsonb_typeof(column_specs), '') <> 'array'
       OR octet_length(column_specs::text) > 524288
       OR jsonb_array_length(column_specs) = 0
       OR jsonb_array_length(column_specs) > 128 THEN
        RAISE EXCEPTION 'visual table columns must be a non-empty array of at most 128 items' USING ERRCODE = '22023';
    END IF;
    IF to_regclass(format('%I.%I', target_schema, target_table)) IS NOT NULL THEN
        RAISE EXCEPTION 'visual table already exists' USING ERRCODE = '42P07';
    END IF;
    -- 请求事务的 search_path 是“shared, public”：与 public、pg_catalog 中任何关系同名的表会遮蔽平台表。
    IF EXISTS (
        SELECT 1 FROM pg_catalog.pg_class c
        JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname IN ('public', 'pg_catalog') AND c.relname = target_table
    ) THEN
        RAISE EXCEPTION 'visual table name conflicts with a platform relation' USING ERRCODE = '42P07';
    END IF;

    FOR column_spec IN SELECT value FROM jsonb_array_elements(column_specs)
    LOOP
        IF jsonb_typeof(column_spec) <> 'object'
           OR COALESCE(jsonb_typeof(column_spec -> 'isPrimary'), '') <> 'boolean'
           OR COALESCE(jsonb_typeof(column_spec -> 'nullable'), '') <> 'boolean' THEN
            RAISE EXCEPTION 'invalid visual table column object' USING ERRCODE = '22023';
        END IF;

        column_name := btrim(column_spec ->> 'name');
        column_type := lower(btrim(column_spec ->> 'sqlType'));
        column_comment := COALESCE(column_spec ->> 'comment', '');
        default_value := btrim(COALESCE(column_spec ->> 'defaultValue', ''));
        column_primary := (column_spec ->> 'isPrimary')::boolean;
        column_nullable := (column_spec ->> 'nullable')::boolean;

        IF column_name IS NULL
           OR octet_length(column_name) > 63
           OR column_name !~ '^[A-Za-z_][A-Za-z0-9_]*$' THEN
            RAISE EXCEPTION 'invalid visual table column name' USING ERRCODE = '22023';
        END IF;
        IF column_name = ANY(seen_names) THEN
            RAISE EXCEPTION 'duplicate visual table column name' USING ERRCODE = '42701';
        END IF;
        seen_names := array_append(seen_names, column_name);
        IF octet_length(column_comment) > 1024 OR octet_length(default_value) > 1024 THEN
            RAISE EXCEPTION 'visual table column comment or default is too long' USING ERRCODE = '22023';
        END IF;

        IF column_type IN ('bigint', 'bigserial', 'integer', 'serial', 'smallint', 'boolean', 'text', 'jsonb', 'date', 'timestamp', 'timestamptz') THEN
            NULL;
        ELSIF column_type ~ '^varchar\([1-9][0-9]{0,3}\)$' THEN
            NULL;
        ELSIF column_type ~ '^numeric\([1-9][0-9]?(,[0-9]+)?\)$' THEN
            numeric_parts := regexp_match(column_type, '^numeric\(([1-9][0-9]?)(?:,([0-9]+))?\)$');
            precision_value := numeric_parts[1]::integer;
            scale_value := COALESCE(numeric_parts[2], '0')::integer;
            IF precision_value > 38 OR scale_value > precision_value THEN
                RAISE EXCEPTION 'invalid numeric precision or scale' USING ERRCODE = '22023';
            END IF;
        ELSE
            RAISE EXCEPTION 'unsupported visual table column type' USING ERRCODE = '22023';
        END IF;

        IF column_primary THEN
            primary_count := primary_count + 1;
        END IF;
        IF column_name = 'tenant_id' THEN
            tenant_column_count := tenant_column_count + 1;
            IF column_type <> 'varchar(32)' OR column_nullable OR column_primary THEN
                RAISE EXCEPTION 'tenant_id must be varchar(32) NOT NULL and not primary key' USING ERRCODE = '22023';
            END IF;
        END IF;

        IF column_type = 'serial' THEN
            column_definition := format('%I integer GENERATED BY DEFAULT AS IDENTITY', column_name);
        ELSIF column_type = 'bigserial' THEN
            column_definition := format('%I bigint GENERATED BY DEFAULT AS IDENTITY', column_name);
        ELSE
            column_definition := format('%I %s', column_name, column_type);
        END IF;
        IF column_primary THEN
            column_definition := column_definition || ' PRIMARY KEY';
        ELSIF NOT column_nullable THEN
            column_definition := column_definition || ' NOT NULL';
        END IF;
        IF column_name = 'tenant_id' THEN
            column_definition := column_definition || ' DEFAULT ''default''::character varying';
        ELSIF default_value <> '' THEN
            IF lower(default_value) IN ('null', 'true', 'false', 'now()') THEN
                column_definition := column_definition || ' DEFAULT ' || lower(default_value);
            ELSIF lower(default_value) = 'current_timestamp' THEN
                column_definition := column_definition || ' DEFAULT CURRENT_TIMESTAMP';
            ELSIF default_value ~ '^-?[0-9]+(\.[0-9]+)?$' THEN
                column_definition := column_definition || ' DEFAULT ' || default_value;
            ELSIF left(default_value, 1) = '''' AND right(default_value, 1) = '''' AND length(default_value) >= 2 THEN
                default_literal := substring(default_value FROM 2 FOR length(default_value) - 2);
                IF default_literal ~ E'[;\n\r\\\\]' THEN
                    RAISE EXCEPTION 'invalid visual table string default' USING ERRCODE = '22023';
                END IF;
                column_definition := column_definition || format(' DEFAULT %L', default_literal);
            ELSE
                RAISE EXCEPTION 'unsupported visual table default' USING ERRCODE = '22023';
            END IF;
        END IF;
        column_definitions := array_append(column_definitions, column_definition);
    END LOOP;

    IF primary_count > 1 THEN
        RAISE EXCEPTION 'visual table supports at most one primary key column' USING ERRCODE = '22023';
    END IF;
    IF tenant_column_count <> 1 THEN
        RAISE EXCEPTION 'visual tenant table requires exactly one tenant_id column' USING ERRCODE = '22023';
    END IF;

    EXECUTE format(
        'CREATE TABLE %I.%I (%s)',
        target_schema,
        target_table,
        array_to_string(column_definitions, ', ')
    );
    IF COALESCE(table_description, '') <> '' THEN
        EXECUTE format('COMMENT ON TABLE %I.%I IS %L', target_schema, target_table, table_description);
    END IF;
    FOR column_spec IN SELECT value FROM jsonb_array_elements(column_specs)
    LOOP
        column_name := btrim(column_spec ->> 'name');
        column_comment := COALESCE(column_spec ->> 'comment', '');
        IF column_comment <> '' THEN
            EXECUTE format('COMMENT ON COLUMN %I.%I.%I IS %L', target_schema, target_table, column_name, column_comment);
        END IF;
    END LOOP;

    policy_name := 'tenant_isolation_' || target_table;
    EXECUTE format('ALTER TABLE %I.%I ENABLE ROW LEVEL SECURITY', target_schema, target_table);
    EXECUTE format('ALTER TABLE %I.%I FORCE ROW LEVEL SECURITY', target_schema, target_table);
    EXECUTE format(
        'CREATE POLICY %I ON %I.%I USING ((tenant_id)::text = current_setting(''app.tenant_id''::text, true)) WITH CHECK ((tenant_id)::text = current_setting(''app.tenant_id''::text, true))',
        policy_name,
        target_schema,
        target_table
    );
    EXECUTE format('CREATE INDEX %I ON %I.%I USING btree (tenant_id)', 'idx_' || target_table || '_tenant', target_schema, target_table);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.%I TO vogo_app', target_schema, target_table);

    FOR sequence_info IN
        SELECT sequence_namespace.nspname AS schema_name, sequence_relation.relname AS sequence_name
          FROM pg_catalog.pg_class table_relation
          JOIN pg_catalog.pg_namespace table_namespace ON table_namespace.oid = table_relation.relnamespace
          JOIN pg_catalog.pg_depend dependency
            ON dependency.refobjid = table_relation.oid
           AND dependency.deptype IN ('a', 'i')
          JOIN pg_catalog.pg_class sequence_relation
            ON sequence_relation.oid = dependency.objid
           AND sequence_relation.relkind = 'S'
          JOIN pg_catalog.pg_namespace sequence_namespace ON sequence_namespace.oid = sequence_relation.relnamespace
         WHERE table_namespace.nspname = target_schema
           AND table_relation.relname = target_table
    LOOP
        EXECUTE format('GRANT USAGE, SELECT, UPDATE ON SEQUENCE %I.%I TO vogo_app', sequence_info.schema_name, sequence_info.sequence_name);
    END LOOP;
END
$vogo_create_visual_table$;
ALTER FUNCTION public.vogo_create_visual_table(text, jsonb, text) OWNER TO vogo_schema_owner;
REVOKE ALL ON FUNCTION public.vogo_create_visual_table(text, jsonb, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.vogo_create_visual_table(text, jsonb, text) FROM vogo_app;
GRANT EXECUTE ON FUNCTION public.vogo_create_visual_table(text, jsonb, text) TO vogo_ddl;

COMMIT;
