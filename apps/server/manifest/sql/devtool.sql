-- ============================================
-- Vogo 开发环境的可视化建表（线上不执行）
-- 说明: 后台「可视化建表」只在开发环境可用（代码生成在生产模式禁用），本文件给它准备账号和受控建表函数。
--       开发库和测试库在 roles.sql 之后用超级用户执行；线上不执行，Server 生产模式也不需要这里的账号。
-- 账号: vogo_ddl            可视化建表的登录账号，只能调用受控建表函数；
--       vogo_schema_owner   不能登录，受控建表函数和它建出的表归它所有。建表函数的属主必须是 vogo_schema_owner，
--                           且 vogo_schema_owner 不能有任何成员，所以只有超级用户能把属主改给它。
-- 默认密码 123456 只用于本地开发。
-- ============================================

BEGIN;

DO $vogo_devtool_roles$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'vogo_ddl') THEN
        CREATE ROLE vogo_ddl LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT PASSWORD '123456';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'vogo_schema_owner') THEN
        CREATE ROLE vogo_schema_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT;
    END IF;
END
$vogo_devtool_roles$;
ALTER ROLE vogo_ddl LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT;
ALTER ROLE vogo_schema_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION NOINHERIT;
REVOKE vogo_schema_owner FROM vogo_app, vogo_ddl;
DO $vogo_ddl_database$
BEGIN
    EXECUTE format('REVOKE CREATE ON DATABASE %I FROM vogo_ddl', current_database());
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO vogo_ddl', current_database());
END
$vogo_ddl_database$;

-- vogo_schema_owner 在 public、shared 里建对象（受控建表函数、它建出的表）；vogo_ddl 只能找到 public 里的建表函数，
-- 没有 shared 的任何权限，也碰不到既有业务表。
GRANT USAGE, CREATE ON SCHEMA public, shared TO vogo_schema_owner;
GRANT USAGE ON SCHEMA public TO vogo_ddl;
REVOKE ALL ON SCHEMA shared FROM vogo_ddl;
REVOKE ALL ON ALL TABLES IN SCHEMA shared FROM vogo_ddl;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA shared FROM vogo_ddl;

-- 可视化建表只接受结构化列定义。登录角色 vogo_ddl 没有任何业务 schema CREATE，
-- 新表天然归属 NOLOGIN 的 vogo_schema_owner，不能由 DDL 登录凭据 ALTER/DROP 或绕过 RLS。
-- 建出的表按数据库规范的标准建表模板：tenant_id 默认 'default'，主键 (tenant_id, id) 兼作租户索引，启用并强制 RLS、带租户隔离策略。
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
    field_name text;
    seen_fields text[] := ARRAY[]::text[];
    column_nullable boolean;
    column_primary boolean;
    policy_name text;
BEGIN
    IF target_table IS NULL
       OR octet_length(target_table) > 46
       OR target_table COLLATE "C" !~ '^[a-z][a-z0-9_]*$' THEN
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
           OR COALESCE(jsonb_typeof(column_spec -> 'nullable'), '') <> 'boolean'
           OR (column_spec ? 'isMultiValue' AND jsonb_typeof(column_spec -> 'isMultiValue') <> 'boolean') THEN
            RAISE EXCEPTION 'invalid visual table column object' USING ERRCODE = '22023';
        END IF;

        column_name := btrim(column_spec ->> 'name');
        column_type := lower(btrim(column_spec ->> 'sqlType'));
        column_comment := COALESCE(column_spec ->> 'comment', '');
        default_value := btrim(COALESCE(column_spec ->> 'defaultValue', ''));
        column_primary := (column_spec ->> 'isPrimary')::boolean;
        column_nullable := (column_spec ->> 'nullable')::boolean;
        IF (column_spec ->> 'isMultiValue')::boolean AND column_type <> 'jsonb' THEN
            RAISE EXCEPTION 'multi-value columns must be jsonb' USING ERRCODE = '22023';
        END IF;

        IF column_name IS NULL
           OR octet_length(column_name) > 63
           OR column_name COLLATE "C" !~ '^[a-z][a-z0-9_]*$' THEN
            RAISE EXCEPTION 'invalid visual table column name' USING ERRCODE = '22023';
        END IF;
        -- 与生成器 SnakeToPascal 一致，title2、title_2 之类的不同列不能合并成同一字段。
        SELECT string_agg(upper(left(part, 1) COLLATE "C") || substr(part, 2), '' ORDER BY pos)
          INTO field_name
          FROM unnest(string_to_array(column_name, '_')) WITH ORDINALITY AS parts(part, pos);
        IF field_name = ANY(seen_fields) OR field_name IN (
            'Meta', 'Page', 'PageSize', 'SortBy', 'SortDirection', 'Filters', 'CreatedFrom', 'CreatedTo', 'SelectedIds'
        ) THEN
            RAISE EXCEPTION 'duplicate generated field name' USING ERRCODE = '42701';
        END IF;
        seen_fields := array_append(seen_fields, field_name);
        seen_names := array_append(seen_names, column_name);
        IF octet_length(column_comment) > 1024 OR octet_length(default_value) > 1024 THEN
            RAISE EXCEPTION 'visual table column comment or default is too long' USING ERRCODE = '22023';
        END IF;

        IF column_type IN ('bigint', 'integer', 'smallint', 'boolean', 'varchar', 'character varying', 'text', 'jsonb',
                           'date', 'timestamp', 'timestamptz', 'timestamp with time zone', 'timestamp without time zone') THEN
            NULL;
        ELSIF column_type ~ '^varchar\([1-9][0-9]{0,3}\)$' THEN
            NULL;
        ELSIF column_type ~ '^numeric\([1-9][0-9]{0,3}(,[0-9]{1,4})?\)$' THEN
            numeric_parts := regexp_match(column_type, '^numeric\(([1-9][0-9]{0,3})(?:,([0-9]{1,4}))?\)$');
            precision_value := numeric_parts[1]::integer;
            scale_value := COALESCE(numeric_parts[2], '0')::integer;
            IF precision_value > 1000 OR scale_value > precision_value THEN
                RAISE EXCEPTION 'invalid numeric precision or scale' USING ERRCODE = '22023';
            END IF;
        ELSE
            RAISE EXCEPTION 'unsupported visual table column type' USING ERRCODE = '22023';
        END IF;

        -- 只有 id 带业务主键标记。复合主键的顺序由函数固定，禁止调用方提供序列或租户默认值。
        IF column_primary <> (column_name = 'id')
           OR (column_name = 'id' AND (column_type <> 'bigint' OR column_nullable OR default_value <> ''))
           OR (column_name = 'deleted_at' AND (NOT column_nullable OR lower(default_value) NOT IN ('', 'null')))
           OR (column_name = 'tenant_id' AND (column_type <> 'varchar(32)' OR column_nullable OR default_value <> ''))
           OR (column_name = 'sort' AND column_type NOT IN ('integer', 'smallint'))
           OR (column_name IN ('created_by', 'updated_by', 'deleted_by') AND column_type <> 'bigint')
           OR (column_name IN ('created_at', 'updated_at', 'deleted_at') AND column_type NOT IN ('timestamptz', 'timestamp with time zone')) THEN
            RAISE EXCEPTION 'invalid visual table standard column or primary key' USING ERRCODE = '22023';
        END IF;

        column_definition := format('%I %s', column_name, column_type);
        IF NOT column_nullable THEN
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

    IF NOT (seen_names @> ARRAY['id', 'tenant_id', 'created_by', 'updated_by', 'deleted_by', 'created_at', 'updated_at', 'deleted_at']) THEN
        RAISE EXCEPTION 'missing visual table standard columns' USING ERRCODE = '22023';
    END IF;
    column_definitions := array_append(column_definitions, 'PRIMARY KEY (tenant_id, id)');

    -- 租户业务表都按 tenant_id 列表分区（每个租户一个分区，见 tenant_partitions.sql）。
    EXECUTE format(
        'CREATE TABLE %I.%I (%s) PARTITION BY LIST (tenant_id)',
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
        -- 永久删除时也会检查已软删除的子记录，不能加 deleted_at IS NULL 部分条件。
        IF (column_spec ->> 'isMultiValue')::boolean THEN
            EXECUTE format('CREATE INDEX ON %I.%I USING gin (tenant_id, %I)', target_schema, target_table, column_name);
        END IF;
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
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.%I TO vogo_app', target_schema, target_table);

    -- 给所有没删除的租户建好这张表的分区。分区函数以建表账号的身份执行；开发环境的建表账号是超级用户，
    -- 能把分区挂到归 vogo_schema_owner 所有的父表上。
    PERFORM public.vogo_create_tenant_partitions(tenant.id) FROM public.tenant tenant WHERE tenant.deleted_at IS NULL;
END
$vogo_create_visual_table$;
ALTER FUNCTION public.vogo_create_visual_table(text, jsonb, text) OWNER TO vogo_schema_owner;
REVOKE ALL ON FUNCTION public.vogo_create_visual_table(text, jsonb, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.vogo_create_visual_table(text, jsonb, text) FROM vogo_app;
GRANT EXECUTE ON FUNCTION public.vogo_create_visual_table(text, jsonb, text) TO vogo_ddl;
-- 受控建表函数建完表后给每个租户建分区：要能读租户列表、调用分区函数。
GRANT SELECT (id, deleted_at) ON public.tenant TO vogo_schema_owner;
GRANT EXECUTE ON FUNCTION public.vogo_create_tenant_partitions(text) TO vogo_schema_owner;

COMMIT;
