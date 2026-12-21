-- ============================================================================
-- Vogo 手工测试数据：装入
-- ----------------------------------------------------------------------------
-- 用途: 给维护人在后台手工测试各模块准备数据。装入一个专用测试租户 vogo_test，并在平台租户 default 里放一份
--       能区分的平台侧测试数据；测完执行 test-data-cleanup.sql 全部清掉，表结构和初始化种子不动。
-- 执行: psql -v ON_ERROR_STOP=1 -d <库名> -f apps/server/manifest/sql/test-data.sql
--       装入和清理用建表账号或超级用户执行。首次装入要能创建 pgcrypto，清理要能删除测试租户的分区和 schema。
--       也可以在 GoLand 等数据库工具里打开文件整份执行。
--       整份文件只有一条语句（一个 DO 块），自动提交模式下就是一个事务：任何一步失败都整体回滚，数据库保持原样，
--       控制台也不会停在出错的事务里；成功结束即已提交。不要在手动提交模式下执行，否则还要自己提交。
-- 重复执行: 测试租户已存在（或装入范围内的保留区间里已有测试数据）时直接报错退出，不覆盖；先执行清理 SQL 再装入。
-- 密码: 不在文件里写固定密码。装入时用 pgcrypto 随机生成，bcrypt（cost 10，$2a$ 前缀，与 Go 的
--       golang.org/x/crypto/bcrypt 兼容）后入库，明文只在执行成功时用 NOTICE 打印在输出最后，请当场记下。
-- 登录: 后台登录页按访问的域名识别租户，没有租户编号输入框。测试租户绑定域名 vogo-test.localhost，后台地址
--       http://vogo-test.localhost:8888/admin/；用 http://localhost:8888/admin/ 登录的是平台租户 default。
--       执行成功后，输出最后逐行打印测试租户、域名、后台地址、管理员账号和密码，可直接复制。
--
-- 编号约定（清理 SQL 按这个约定删除，新增测试数据必须遵守）:
--   测试数据的数字编号一律落在保留区间 [9000000000000000000, 9223372036854775807]（bigint 上限），运行时雪花编号约 2.1e18，
--   不会撞上。编号写成 9000000000 + 三位表号 TTT + 六位序号 NNNNNN：
--     NNNNNN 000001-499999  测试租户 vogo_test 的行
--     NNNNNN 500000-999999  平台租户 default 的行
--   字符串编号的表（套餐、订单、合同、发票、付款、退款、续费、备份）也用同样的 19 位十进制数字串。
--   表号见下方「表号一览」。
--
-- 行级安全（RLS）: shared 下的租户表都 ENABLE + FORCE ROW LEVEL SECURITY，策略是 tenant_id = current_setting('app.tenant_id')。
--   超级用户天然绕过 RLS；没有 BYPASSRLS 的普通表属主在 FORCE 下也要受策略约束：
--   1) SET LOCAL row_security = on：属主/普通账号按策略过滤（关掉时非超级用户会直接报错，不会悄悄漏数据）；
--   2) 写哪个租户的行之前先 set_config('app.tenant_id', <租户>, true) 切换租户上下文（事务内有效，与 Server 的
--      tenancy.SetTenantScopeTx 相同）。跨租户读写（例如从平台菜单模板复制菜单到测试租户）分两步：先在 default 上下文
--      把要用的数据读进变量，再切到 vogo_test 上下文写入。
--   public 下的表没有 RLS。
--
-- 表号一览（TTT）:
--   001 tenant_package          002 tenant_order            003 tenant_payment          004 tenant_refund
--   005 tenant_contract         006 tenant_invoice          007 tenant_renewal_record   008 tenant_backup_record
--   009 sys_storage_config      010 sys_storage_migration   011 monitor_host_sample     012 platform_member_oauth_app
--   013 platform_member_oauth_app_tenant                    014 platform_member_oauth_grant
--   101 admin_dept              102 admin_menu              103 admin_role              104 admin_role_menu
--   105 admin_role_dept         106 admin_user              107 admin_user_role         108 admin_user_data_scope
--   109 admin_employee          110 admin_employee_department                           111 admin_post
--   121 sys_dict_type           122 sys_dict_data           123 sys_config              124 sys_config_change
--   125 sys_attachment          126 sys_attachment_delete_queue                         127 sys_attachment_chunk_upload
--   128 sys_attachment_chunk_part                           129 sys_export_task         130 sys_gallery_image
--   131 admin_notice            132 admin_notice_recipient  133 notification_message_template
--   134 notification_channel    135 notification_delivery   136 sms_template            137 sms_send_log
--   141 admin_identity_source   142 admin_external_identity 143 admin_identity_org_unit 144 admin_identity_mapping
--   145 admin_identity_role_grant                           146 admin_identity_sync_run 147 admin_identity_sync_item
--   148 admin_identity_ticket
--   201 tenant_member           202 tenant_member_level     203 tenant_member_group     204 tenant_member_menu
--   205 tenant_member_group_menu                            206 tenant_member_points_log
--   207 tenant_member_balance_log                           208 tenant_member_checkin   209 tenant_member_login_log
--   210 tenant_member_notice    211 tenant_member_notice_recipient                      212 tenant_member_oauth_provider
--   213 tenant_member_identity  214 tenant_member_oauth_flow                            215 tenant_member_identity_event
--   216 tenant_member_oauth_revoke_task                     217 tenant_member_qr_session
--   218 tenant_member_phone_identity                        219 tenant_member_sms_challenge
--   220 tenant_member_operation_grant                       231 cms_category            232 cms_article
--   301 agent_runtime_environment                           302 agent_configuration     303 agent_enrollment_ticket
--   304 agent_node              305 agent_certificate_authority                         306 agent_node_certificate
--   307 agent_diagnostic_sample 308 diagnostic_capture
--   311 job_definition          312 job_dependency          313 job_execution           314 job_execution_shard
--   315 job_execution_attempt   316 job_log_chunk           317 job_alert_rule          318 job_alert_event
--   401 monitor_request_bucket  402 monitor_alert_rule      403 monitor_alert_incident  404 monitor_alert_delivery
--   405 sys_log                 406 sys_login_log           407 log_forward_target      408 sys_cron
--   409 sys_cron_log            410 gen_codes
--   501 config_app              502 config_environment      503 config_cluster          504 config_namespace
--   505 config_namespace_link   506 config_item             507 config_release          508 config_instance
--   511 open_api_registration   512 open_api_token          513 open_api_app            514 open_api_developer
--   521 flow_definition         522 flow_version            523 flow_definition_role    524 flow_instance
--   525 flow_task               526 flow_event              527 flow_delegation
--   998 管理员要求下次登录改密的请求编号（password_change_request_id，后台账号和会员各一个）
--   999 删除批次号（delete_batch_id 的取值，不是任何表的主键）
--
-- 命名约定: 测试租户的名称以「租户测试-」开头、编码以 vt_ 开头；平台租户的名称以「平台测试-」开头、编码以 vd_ 开头，
--           在两个租户里看到的同类数据能一眼区分（跨租户隔离测试）。
--
-- 固定编号（各模块引用）:
--   测试租户管理员 admin                  9000000000106000001   内置租户管理员角色         9000000000103000001
--   测试租户默认 Agent 运行环境           9000000000301000001   默认 task 配置             9000000000302000001
--   测试套餐（全部租户功能）              '9000000000001000001'
--   平台管理员（初始化种子 admin）        1                     平台超级管理员角色（种子）  1
--   其余部门、用户、角色、岗位的编号见「组织与权限」一节。
-- ============================================================================

DO $vt_load$
BEGIN
-- 以下各节原样放在这一个 DO 块里依次执行；原来的各个 DO 块成了带 DECLARE 的嵌套块，变量只在各自块里有效。
SET LOCAL row_security = on;
SET LOCAL client_min_messages = notice;

-- ----------------------------------------------------------------------------
-- 0. 重复执行保护：测试租户已存在，或保留区间里已有数据，都直接报错退出
-- ----------------------------------------------------------------------------
DECLARE
    rec record;
    found_rows bigint;
    ctx text;
BEGIN
    IF EXISTS (SELECT 1 FROM public.tenant WHERE id = 'vogo_test') THEN
        RAISE EXCEPTION '测试租户 vogo_test 已存在：请先执行 apps/server/manifest/sql/test-data-cleanup.sql，再重新装入';
    END IF;
    -- 只检查将要写入的租户。超级用户绕过 RLS，显式限定 tenant_id 也让 PostgreSQL 排除无关分区。
    -- public.tenant 的 id 是租户号，已在上面按 vogo_test 精确检查。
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
        LOOP
            IF rec.data_type = 'bigint' THEN
                EXECUTE format('SELECT count(*) FROM %I.%I WHERE %s AND id >= 9000000000000000000', rec.table_schema, rec.table_name, rec.tenant_filter)
                   INTO found_rows;
            ELSE
                EXECUTE format('SELECT count(*) FROM %I.%I WHERE %s AND CASE WHEN id ~ ''^9[0-9]{18}$'' THEN id::numeric >= 9000000000000000000 ELSE false END',
                               rec.table_schema, rec.table_name, rec.tenant_filter)
                   INTO found_rows;
            END IF;
            IF found_rows > 0 THEN
                RAISE EXCEPTION '%.% 里已有 % 行保留区间编号（>= 9000000000000000000）的数据：请先执行清理 SQL',
                    rec.table_schema, rec.table_name, found_rows;
            END IF;
        END LOOP;
    END LOOP;
END;

-- ----------------------------------------------------------------------------
-- 1. 随机密码：pgcrypto 生成随机串并 bcrypt，明文只打印一次
--    pgcrypto 从 PostgreSQL 13 起是受信任扩展，库属主可以创建；扩展建好后保留（清理 SQL 不删扩展）。
--    密码形如 Vt-<16 位随机字母数字>#9，满足大小写、数字、特殊字符和长度要求。
--    vogo_testdata.* 是本事务内的自定义设置，只用来把哈希传给后面的语句，事务结束即失效。
-- ----------------------------------------------------------------------------
CREATE EXTENSION IF NOT EXISTS pgcrypto;

DECLARE
    crypto_schema text;
    admin_password text;
    user_password text;
    admin_hash text;
    user_hash text;
BEGIN
    SELECT n.nspname INTO crypto_schema
      FROM pg_catalog.pg_extension e JOIN pg_catalog.pg_namespace n ON n.oid = e.extnamespace
     WHERE e.extname = 'pgcrypto';
    IF crypto_schema IS NULL THEN
        RAISE EXCEPTION 'pgcrypto 扩展不可用，无法生成随机密码';
    END IF;
    EXECUTE format('SELECT ''Vt-'' || translate(encode(%1$I.gen_random_bytes(12), ''base64''), ''+/='', ''kmq'') || ''#9''', crypto_schema)
       INTO admin_password;
    EXECUTE format('SELECT ''Vt-'' || translate(encode(%1$I.gen_random_bytes(12), ''base64''), ''+/='', ''kmq'') || ''#9''', crypto_schema)
       INTO user_password;
    EXECUTE format('SELECT %1$I.crypt($1, %1$I.gen_salt(''bf'', 10))', crypto_schema) INTO admin_hash USING admin_password;
    EXECUTE format('SELECT %1$I.crypt($1, %1$I.gen_salt(''bf'', 10))', crypto_schema) INTO user_hash USING user_password;
    PERFORM set_config('vogo_testdata.admin_password_hash', admin_hash, true);
    PERFORM set_config('vogo_testdata.user_password_hash', user_hash, true);
    -- 明文密码只放在本事务的会话设置里，等最后的完成提示和装入结果一起打印；事务结束后自动消失。
    PERFORM set_config('vogo_testdata.admin_password', admin_password, true);
    PERFORM set_config('vogo_testdata.user_password', user_password, true);
END;

-- ----------------------------------------------------------------------------
-- 2. 测试套餐与测试租户 vogo_test
--    后台 TenantService.Create 提交开通任务，internal/service/tenant/tenant_provision_worker.go 的 provisionTenant 完成建租户。
--    这里直接写入开通完成后的数据，不创建排队任务。编号用保留区间，创建人是平台管理员 admin（id=1）。
--
--    初始化 SQL 里没有任何套餐（public.tenant_package 是空的），所以先建一个「全部租户功能」的测试套餐给测试租户用：
--    menu_ids 取平台菜单模板里所有允许分给租户的菜单（不属于平台专属子树，见 platformmenu.ProtectedSet），
--    不含回收站权限（回收站权限按对应列表权限自动带上，见下面的 BuildTenantSeedMenuAllowSet 复现）。
-- ----------------------------------------------------------------------------
DECLARE
    -- 平台菜单里「平台专属」的判断（platformmenu.authCodePrefixes / paths），自身或任一上级命中即为平台专属。
    protected_code_re constant text := '^(tenant:|dev:|platform:|server-center:|system:menu:|system:cron:|system:storage-config:)';
    protected_path_re constant text := '^(/tenant|/dev|/system/menu|/system/cron|/system/storage-config|/security/network|/server-center)(/|$)';
    -- 每个租户都有的菜单（platformmenu.tenantBaselineMenus）：订阅和数据导出，自身或任一上级命中即算。
    baseline_code_re constant text := '^(system:subscription:|system:data-export:)';
    baseline_path_re constant text := '^(/system/subscription|/system/data-export)(/|$)';
    -- 回收站资源及决定其是否可用的列表权限（recyclecatalog.DeletedDataResources 的键和 DeletedDataSeedCode）。
    recycle jsonb := '[
      ["system:user","system:user:list"],["system:role","system:role:list"],["system:menu","system:menu:list"],
      ["system:dept","system:dept:list"],["system:post","system:post:list"],["member:group","member:group:list"],
      ["member:menu","member:menu:list"],["system:dict-type","system:dict-type:list"],["system:dict-data","system:dict-data:list"],
      ["system:notice","system:notice:list"],["member:notice","member:notice:list"],["member:level","member:level:list"],
      ["member:tenant-member","member:tenant-member:list"],["cms:article","cms:article:list"],["cms:doc-category","cms:doc:list"],
      ["cms:doc","cms:doc:list"],["sms:template","sms:template:list"],["system:cron","system:cron:list"],
      ["monitor:alert-rule","monitor:alert-rule:list"],["dev:gen","dev:gen:list"],["config-center:app","config-center:app:list"],
      ["config-center:environment","config-center:app:list"],["config-center:cluster","config-center:app:list"],
      ["config-center:namespace","config-center:item:list"],["config-center:link","config-center:item:list"],
      ["config-center:item","config-center:item:list"],["agent-manager:environment","agent-manager:environment:list"],
      ["agent-manager:configuration","agent-manager:configuration:list"],["agent-manager:node","agent-manager:node:list"],
      ["agent-manager:ca","agent-manager:configuration:list"],["agent-manager:certificate","agent-manager:configuration:list"],
      ["agent-manager:enrollment","agent-manager:configuration:list"],["job-center:job","job-center:job:list"],
      ["job-center:dependency","job-center:job:list"],["job-center:alert","job-center:alert:list"],
      ["system:attachment","system:attachment:list"],["tenant","tenant:list"],["tenant:package","tenant:package:list"],
      ["tenant:order","tenant:commerce:list"],["tenant:contract","tenant:commerce:contract"],["tenant:invoice","tenant:commerce:invoice"]
    ]'::jsonb;

    actor constant bigint := 1;                                  -- 平台管理员 admin（初始化种子）
    package_id constant varchar := '9000000000001000001';
    admin_id constant bigint := 9000000000106000001;
    role_id constant bigint := 9000000000103000001;
    env_id constant bigint := 9000000000301000001;
    config_id constant bigint := 9000000000302000001;
    employee_id constant bigint := 9000000000109000001;
    user_role_id constant bigint := 9000000000107000001;
    menu_base constant bigint := 9000000000102000000;            -- 复制出的菜单：menu_base + 序号
    role_menu_base constant bigint := 9000000000104000000;       -- 管理员角色的菜单授权：role_menu_base + 10000 + 序号

    package_menus jsonb;
    plan jsonb;
BEGIN
    -- 2.1 在 default 上下文读平台菜单模板，算出套餐菜单和要复制的菜单
    PERFORM set_config('app.tenant_id', 'default', true);

    -- 临时表都加 ON COMMIT DROP：装入事务结束时自动丢掉，同一连接里清理后再装入也从空表开始，不用 DELETE 清空。
    CREATE TEMP TABLE IF NOT EXISTS vt_recycle_resource (resource text PRIMARY KEY, seed_code text NOT NULL) ON COMMIT DROP;
    INSERT INTO vt_recycle_resource SELECT r->>0, r->>1 FROM jsonb_array_elements(recycle) r;

    CREATE TEMP TABLE IF NOT EXISTS vt_menu_template (
        id bigint PRIMARY KEY, pid bigint, level smallint, tree_path varchar(255), name varchar(64), title varchar(64),
        path varchar(255), component varchar(255), icon varchar(128), type smallint, auth_code varchar(128),
        redirect varchar(255), hide_in_menu boolean, affix_tab boolean, keep_alive boolean, link varchar(512),
        iframe_src varchar(512), status smallint, sort integer, remark text,
        is_protected boolean, is_baseline boolean, is_recycle boolean) ON COMMIT DROP;

    -- getDefaultMenuSeedRows：平台租户未删除的菜单（GoFrame 自动加 deleted_at IS NULL）。
    WITH RECURSIVE tpl AS (
        SELECT m.*, COALESCE(m.auth_code, '') AS code, rtrim(COALESCE(m.path, ''), '/') AS rpath
          FROM shared.admin_menu m
         WHERE m.tenant_id = 'default' AND m.deleted_at IS NULL
    ), walk AS (
        SELECT t.id,
               (t.code ~ protected_code_re OR t.rpath ~ protected_path_re) AS is_protected,
               (t.code ~ baseline_code_re OR t.rpath ~ baseline_path_re) AS is_baseline
          FROM tpl t
         WHERE t.pid = 0 OR NOT EXISTS (SELECT 1 FROM tpl p WHERE p.id = t.pid)
        UNION ALL
        SELECT c.id,
               w.is_protected OR c.code ~ protected_code_re OR c.rpath ~ protected_path_re,
               w.is_baseline OR c.code ~ baseline_code_re OR c.rpath ~ baseline_path_re
          FROM tpl c JOIN walk w ON c.pid = w.id
    )
    INSERT INTO vt_menu_template
    SELECT t.id, t.pid, t.level, t.tree_path, t.name, t.title, t.path, t.component, t.icon, t.type, t.auth_code,
           t.redirect, t.hide_in_menu, t.affix_tab, t.keep_alive, t.link, t.iframe_src, t.status, t.sort, t.remark,
           w.is_protected, w.is_baseline,
           EXISTS (SELECT 1 FROM vt_recycle_resource r
                    WHERE t.code IN (r.resource || ':deleted:list', r.resource || ':deleted:restore', r.resource || ':deleted:purge'))
      FROM tpl t JOIN walk w ON w.id = t.id;

    -- 测试套餐的菜单：模板里所有非平台专属、非回收站权限的菜单。
    SELECT COALESCE(jsonb_agg(id ORDER BY id), '[]'::jsonb) INTO package_menus
      FROM vt_menu_template WHERE NOT is_protected AND NOT is_recycle;

    -- BuildTenantSeedMenuAllowSet：套餐菜单 + 必有菜单，去掉平台专属，再补全上级；
    -- 回收站权限在对应列表权限被选中时带上（IsDeletedDataPermission 为真的行不授权给管理员角色）。
    WITH RECURSIVE granted AS (
        SELECT t.id FROM vt_menu_template t
         WHERE NOT t.is_protected
           AND (t.is_baseline OR t.id IN (SELECT (jsonb_array_elements_text(package_menus))::bigint))
    ), up AS (
        SELECT id FROM granted
        UNION
        SELECT t.pid FROM up JOIN vt_menu_template t ON t.id = up.id
         WHERE t.pid <> 0 AND EXISTS (SELECT 1 FROM vt_menu_template p WHERE p.id = t.pid)
    ), allowed AS (
        SELECT id FROM up
        UNION
        SELECT t.id FROM vt_menu_template t
          JOIN vt_recycle_resource r
            ON t.auth_code IN (r.resource || ':deleted:list', r.resource || ':deleted:restore', r.resource || ':deleted:purge')
         WHERE NOT t.is_protected
           AND EXISTS (SELECT 1 FROM vt_menu_template o WHERE o.auth_code = r.seed_code AND o.id IN (SELECT id FROM up))
    ), numbered AS (
        -- initTenantAccess 按 level、sort、id 依次复制；这里按同样的顺序编号。
        SELECT t.*, menu_base + row_number() OVER (ORDER BY t.level, t.sort, t.id) AS new_id
          FROM vt_menu_template t WHERE t.id IN (SELECT id FROM allowed)
    ), copied AS (
        -- 从顶级菜单往下复制；上级没复制的菜单（及其下级）跳过，与 Go 代码 idMap 里找不到上级时 continue 一致。
        SELECT n.id, n.new_id, 0::bigint AS new_pid, '0/'::text AS new_tree_path FROM numbered n WHERE n.pid = 0
        UNION ALL
        SELECT n.id, n.new_id, c.new_id, c.new_tree_path || c.new_id || '/' FROM numbered n JOIN copied c ON n.pid = c.id
    )
    SELECT jsonb_agg(jsonb_build_object(
               'new_id', n.new_id, 'new_pid', c.new_pid, 'level', n.level, 'tree_path', c.new_tree_path,
               'name', n.name, 'title', n.title, 'path', n.path, 'component', n.component, 'icon', n.icon,
               'type', n.type, 'auth_code', n.auth_code, 'redirect', n.redirect, 'hide_in_menu', n.hide_in_menu,
               'affix_tab', n.affix_tab, 'keep_alive', n.keep_alive, 'link', n.link, 'iframe_src', n.iframe_src,
               'status', n.status, 'sort', n.sort, 'remark', n.remark, 'is_recycle', n.is_recycle)
             ORDER BY n.new_id)
      INTO plan
      FROM numbered n JOIN copied c ON c.id = n.id;

    -- 2.2 套餐和租户在 public，没有 RLS
    INSERT INTO public.tenant_package (id, name, code, max_users, max_storage, menu_ids, status, sort, remark,
                                       created_by, version, monthly_price_cents, allow_custom_brand)
    VALUES (package_id, '测试套餐-全部租户功能', 'vt_full', 0, 0, package_menus, 1, 0,
            '手工测试数据：测试租户 vogo_test 使用，含全部可分给租户的菜单；清理 SQL 会删除', actor, 1, 9900, true);

    INSERT INTO public.tenant (id, name, status, remark, package_id, contact_name, contact_phone, contact_email, domain,
                               expire_at, grace_days, created_by, archive_status)
    VALUES ('vogo_test', '测试租户（vogo_test）', 1, '手工测试数据专用租户，执行 test-data-cleanup.sql 整体删除',
            package_id, '测试联系人', '13800000000', 'vogo_test@example.com', 'vogo-test.localhost',
            date_trunc('second', now()) + interval '1 year', 7, actor, 'active');

    -- 2.2.1 给测试租户建好每张租户业务表的分区（tenancy.EnsureTenantPartitionsTx，见 tenant_partitions.sql），
    --       没有分区的租户号写不进任何租户业务表。
    PERFORM public.vogo_create_tenant_partitions('vogo_test');

    -- 2.3 切到测试租户上下文（tenancy.SetTenantScopeTx），写租户内数据
    PERFORM set_config('app.tenant_id', 'vogo_test', true);

    -- initTenantAgentRuntime：默认运行环境和 task 配置
    INSERT INTO shared.agent_runtime_environment (id, tenant_id, code, name, description, is_default, status, created_by, updated_by)
    VALUES (env_id, 'vogo_test', 'default', 'Default Runtime', 'Default Agent runtime environment', true, 'enabled', actor, actor);
    INSERT INTO shared.agent_configuration (id, tenant_id, runtime_environment_id, agent_type, route_strategy, block_strategy,
                                            max_concurrency, settings, revision, status, created_by, updated_by)
    VALUES (config_id, 'vogo_test', env_id, 'task', 'round_robin', 'serial', 100,
            '{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}'::jsonb, 1, 'enabled', actor, actor);

    -- 租户管理员 admin：真实姓名取联系人；must_change_password 取 security.password.forceChangeOnReset 的默认值 false
    INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, status, must_change_password, created_by)
    VALUES (admin_id, 'vogo_test', 'admin', current_setting('vogo_testdata.admin_password_hash'), '测试联系人', 1, false, actor);

    -- CreateLocalEmployeeTx：管理员没有部门（dept_id=0），人员主部门待确认
    INSERT INTO shared.admin_employee (id, tenant_id, user_id, primary_dept_id, primary_mode, created_by)
    VALUES (employee_id, 'vogo_test', admin_id, 0, 'pending', actor);

    -- initTenantAccess：内置租户管理员角色（字段权限同 tenantAdminFieldPermissions）
    INSERT INTO shared.admin_role (id, tenant_id, name, code, is_builtin, data_scope, field_permissions, status, sort, remark, created_by)
    VALUES (role_id, 'vogo_test', 'role.seed.tenant_admin', 'tenant_admin', true, 1,
            '["system:user.email:editable", "system:user.phone:editable"]'::jsonb, 1, 1, 'role.seed.tenant_admin_remark', actor);
    INSERT INTO shared.admin_user_role (id, tenant_id, user_id, role_id)
    VALUES (user_role_id, 'vogo_test', admin_id, role_id);

    INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code,
                                   redirect, hide_in_menu, affix_tab, keep_alive, link, iframe_src, status, sort, remark, created_by)
    SELECT p.new_id, 'vogo_test', p.new_pid, p.level, p.tree_path, p.name, p.title, p.path, p.component, p.icon, p.type,
           p.auth_code, p.redirect, p.hide_in_menu, p.affix_tab, p.keep_alive, p.link, p.iframe_src, p.status, p.sort,
           p.remark, actor
      FROM jsonb_to_recordset(plan) AS p(new_id bigint, new_pid bigint, level smallint, tree_path varchar, name varchar,
           title varchar, path varchar, component varchar, icon varchar, type smallint, auth_code varchar, redirect varchar,
           hide_in_menu boolean, affix_tab boolean, keep_alive boolean, link varchar, iframe_src varchar, status smallint,
           sort integer, remark text, is_recycle boolean);

    -- 回收站权限不授权给管理员角色（recyclecatalog.IsDeletedDataPermission）
    INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id)
    SELECT role_menu_base + 10000 + row_number() OVER (ORDER BY p.new_id), 'vogo_test', role_id, p.new_id
      FROM jsonb_to_recordset(plan) AS p(new_id bigint, is_recycle boolean)
     WHERE NOT p.is_recycle;

    RAISE NOTICE '测试租户 vogo_test 已建好：套餐菜单 % 个，复制菜单 % 个', jsonb_array_length(package_menus), jsonb_array_length(plan);
END;

-- ----------------------------------------------------------------------------
-- 3. 组织与权限（系统管理：部门、岗位、用户、角色、菜单、数据权限）
--    场景：部门树（三级）、停用部门、已删除部门（进回收站）、名称取满 64 字；不同部门的用户、不同数据范围的角色
--    （全部 / 本部门 / 本部门及下级 / 仅本人 / 仅本人+自定义部门）、角色停用和过期、账号停用/锁定/过期/已删除、
--    下次登录改密、多角色账号、额外数据范围、30 个批量用户和 25 个批量角色/岗位用于翻页；「全部数据」角色另带回收站权限（见 3.3）。
--    软删除按 recyclecatalog 的约定：用户、角色、部门、菜单是批量资源，主记录和随它一起删除的关联（用户角色、
--    角色菜单、角色部门）写同一个 delete_batch_id；岗位不是批量资源，只写 deleted_at、deleted_by。
--    本地账号都有一条人员档案（CreateLocalEmployeeTx）：有部门时主部门即账号部门（manual），没有时待确认（pending）。
--
--    测试租户 vogo_test 的固定编号：
--      部门 101: 000001 总公司 / 000002 研发中心 / 000003 后端组 / 000004 前端组 / 000005 市场部 /
--                000006 财务部（停用）/ 000007 已删除部门 / 000008 名称满 64 字
--      角色 103: 000001 内置租户管理员 / 000002 全部数据 / 000003 本部门 / 000004 本部门及下级 / 000005 仅本人 /
--                000006 自定义部门（仅本人 + 研发中心）/ 000007 停用 / 000008 已过期 / 000009 已删除 / 000010 名称满 64 字 /
--                000101-000125 批量角色
--      用户 106: 000001 admin / 000002 vt_rd_lead / 000003 vt_backend / 000004 vt_frontend / 000005 vt_market /
--                000006 vt_all_scope / 000007 vt_disabled / 000008 vt_locked / 000009 vt_expired / 000010 vt_deleted /
--                000011 名称满 64 字 / 000012 vt_extra_scope / 000013 vt_multi_role / 000014 vt_force_change /
--                000101-000130 vt_user_001..030
--      岗位 111: 000001-000006 普通/停用/已删除/边界，000101-000125 批量岗位
--    平台租户 default 的固定编号（挂在初始化种子「总部」部门 id=1 下）：
--      部门 101: 500001 运营中心 / 500002 运维组 / 500003 客服组 / 500004 停用部门 / 500005 已删除部门
--      角色 103: 500001 本部门及下级 / 500002 仅本人 / 500003 本部门 / 500004 停用 / 500005 已删除
--      用户 106: 500001 vd_ops_lead / 500002 vd_ops / 500003 vd_service / 500004 vd_disabled / 500005 vd_deleted /
--                500101-500130 vd_user_001..030
--      菜单 102: 500001-500008 平台测试菜单（菜单管理只属于平台，测试菜单只放 default；不在任何套餐里，新建租户不会复制）
-- ----------------------------------------------------------------------------

SET LOCAL app.tenant_id = 'vogo_test';

-- 3.1 部门（vogo_test）
INSERT INTO shared.admin_dept (id, tenant_id, pid, level, tree_path, name, leader_user_id, status, sort, remark, created_by,
                               deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000101000001, 'vogo_test', 0, 1, '0/', '租户测试-总公司', 9000000000106000006, 1, 1, '测试部门树的根', 9000000000106000001, NULL, NULL, NULL),
  (9000000000101000002, 'vogo_test', 9000000000101000001, 2, '0/9000000000101000001/', '租户测试-研发中心', 9000000000106000002, 1, 1, '负责人 vt_rd_lead', 9000000000106000001, NULL, NULL, NULL),
  (9000000000101000003, 'vogo_test', 9000000000101000002, 3, '0/9000000000101000001/9000000000101000002/', '租户测试-后端组', 0, 1, 1, NULL, 9000000000106000001, NULL, NULL, NULL),
  (9000000000101000004, 'vogo_test', 9000000000101000002, 3, '0/9000000000101000001/9000000000101000002/', '租户测试-前端组', 0, 1, 2, NULL, 9000000000106000001, NULL, NULL, NULL),
  (9000000000101000005, 'vogo_test', 9000000000101000001, 2, '0/9000000000101000001/', '租户测试-市场部', 0, 1, 2, NULL, 9000000000106000001, NULL, NULL, NULL),
  (9000000000101000006, 'vogo_test', 9000000000101000001, 2, '0/9000000000101000001/', '租户测试-财务部（停用）', 0, 2, 3, '停用部门', 9000000000106000001, NULL, NULL, NULL),
  (9000000000101000007, 'vogo_test', 9000000000101000001, 2, '0/9000000000101000001/', '租户测试-已删除部门', 0, 1, 4, '在回收站里，可恢复', 9000000000106000001,
   9000000000106000001, now() - interval '2 days', 9000000000999000003),
  (9000000000101000008, 'vogo_test', 9000000000101000001, 2, '0/9000000000101000001/', '租户测试-' || repeat('边', 59), 0, 1, 5, NULL, 9000000000106000001, NULL, NULL, NULL);

-- 3.2 岗位（vogo_test）
INSERT INTO shared.admin_post (id, tenant_id, name, code, status, sort, remark, created_by, deleted_by, deleted_at)
VALUES
  (9000000000111000001, 'vogo_test', '租户测试-部门经理', 'vt_post_manager', 1, 1, NULL, 9000000000106000001, NULL, NULL),
  (9000000000111000002, 'vogo_test', '租户测试-工程师', 'vt_post_engineer', 1, 2, NULL, 9000000000106000001, NULL, NULL),
  (9000000000111000003, 'vogo_test', '租户测试-销售', 'vt_post_sales', 1, 3, NULL, 9000000000106000001, NULL, NULL),
  (9000000000111000004, 'vogo_test', '租户测试-停用岗位', 'vt_post_disabled', 2, 4, '停用', 9000000000106000001, NULL, NULL),
  (9000000000111000005, 'vogo_test', '租户测试-已删除岗位', 'vt_post_deleted', 1, 5, '在回收站里', 9000000000106000001, 9000000000106000001, now() - interval '1 day'),
  (9000000000111000006, 'vogo_test', '租户测试-' || repeat('岗', 59), 'vt_' || repeat('p', 61), 1, 6, NULL, 9000000000106000001, NULL, NULL);
INSERT INTO shared.admin_post (id, tenant_id, name, code, status, sort, remark, created_by)
SELECT 9000000000111000100 + g, 'vogo_test', '租户测试-批量岗位' || lpad(g::text, 2, '0'), 'vt_post_bulk_' || lpad(g::text, 2, '0'),
       1, 100 + g, '翻页用', 9000000000106000001
  FROM generate_series(1, 25) g;

-- 3.3 角色（vogo_test）
INSERT INTO shared.admin_role (id, tenant_id, name, code, data_scope, field_permissions, valid_from, valid_until, status, sort, remark,
                               created_by, deleted_by, deleted_at, is_builtin, delete_batch_id)
VALUES
  (9000000000103000002, 'vogo_test', '租户测试-全部数据', 'vt_role_all', 1, '[]', NULL, NULL, 1, 2, '数据范围：全部', 9000000000106000001, NULL, NULL, false, NULL),
  (9000000000103000003, 'vogo_test', '租户测试-本部门', 'vt_role_dept', 2, '[]', NULL, NULL, 1, 3, '数据范围：本部门', 9000000000106000001, NULL, NULL, false, NULL),
  (9000000000103000004, 'vogo_test', '租户测试-本部门及下级', 'vt_role_dept_children', 3, '[]', NULL, NULL, 1, 4, '数据范围：本部门及下级', 9000000000106000001, NULL, NULL, false, NULL),
  (9000000000103000005, 'vogo_test', '租户测试-仅本人', 'vt_role_self', 4, '[]', NULL, NULL, 1, 5, '数据范围：仅本人', 9000000000106000001, NULL, NULL, false, NULL),
  (9000000000103000006, 'vogo_test', '租户测试-自定义部门', 'vt_role_custom', 4, '[]', NULL, NULL, 1, 6, '仅本人 + 角色补充部门「研发中心」（含下级）', 9000000000106000001, NULL, NULL, false, NULL),
  (9000000000103000007, 'vogo_test', '租户测试-停用角色', 'vt_role_disabled', 2, '[]', NULL, NULL, 2, 7, '停用', 9000000000106000001, NULL, NULL, false, NULL),
  (9000000000103000008, 'vogo_test', '租户测试-已过期角色', 'vt_role_expired', 1, '[]', now() - interval '90 days', now() - interval '1 day', 1, 8, '有效期已过', 9000000000106000001, NULL, NULL, false, NULL),
  (9000000000103000009, 'vogo_test', '租户测试-已删除角色', 'vt_role_deleted', 2, '[]', NULL, NULL, 1, 9, '在回收站里，关联一起删除', 9000000000106000001,
   9000000000106000001, now() - interval '1 day', false, 9000000000999000002),
  (9000000000103000010, 'vogo_test', '租户测试-' || repeat('角', 59), 'vt_' || repeat('r', 61), 4, '[]', NULL, NULL, 1, 10, NULL, 9000000000106000001, NULL, NULL, false, NULL);
INSERT INTO shared.admin_role (id, tenant_id, name, code, data_scope, field_permissions, status, sort, remark, created_by)
SELECT 9000000000103000100 + g, 'vogo_test', '租户测试-批量角色' || lpad(g::text, 2, '0'), 'vt_role_bulk_' || lpad(g::text, 2, '0'),
       4, '[]', 1, 100 + g, '翻页用，没有菜单', 9000000000106000001
  FROM generate_series(1, 25) g;

-- 角色菜单：测试角色拿到与租户管理员相同的菜单（不含回收站权限）；已删除角色的菜单授权随角色一起软删除
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, deleted_by, deleted_at, delete_batch_id)
SELECT 9000000000104000000 + r.n * 10000 + row_number() OVER (PARTITION BY r.n ORDER BY rm.menu_id),
       'vogo_test', 9000000000103000000 + r.n, rm.menu_id,
       CASE WHEN r.n = 9 THEN 9000000000106000001 END,
       CASE WHEN r.n = 9 THEN now() - interval '1 day' END,
       CASE WHEN r.n = 9 THEN 9000000000999000002 END
  FROM shared.admin_role_menu rm
 CROSS JOIN (VALUES (2), (3), (4), (5), (6), (7), (8), (9), (10)) AS r(n)
 WHERE rm.tenant_id = 'vogo_test' AND rm.role_id = 9000000000103000001 AND rm.deleted_at IS NULL;

-- 回收站权限：初始化租户时内置管理员角色不授予回收站权限（initTenantAccess 跳过 IsDeletedDataPermission），租户里谁都没有，
-- 租户管理员也授不出去（授予上限）。为了能在测试租户里测回收站，这里模拟平台已给「全部数据」角色授权：
-- vt_all_scope 登录后能看到测试租户各模块的回收站（回收站资源要求全部数据范围，这个角色正好是）。
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id)
SELECT 9000000000104000000 + 2 * 10000 + 5000 + row_number() OVER (ORDER BY m.id), 'vogo_test', 9000000000103000002, m.id
  FROM shared.admin_menu m
  JOIN vt_recycle_resource r
    ON m.auth_code IN (r.resource || ':deleted:list', r.resource || ':deleted:restore', r.resource || ':deleted:purge')
 WHERE m.tenant_id = 'vogo_test' AND m.deleted_at IS NULL;

-- 角色补充部门：自定义部门角色 → 研发中心；已删除角色 → 市场部（随角色软删除）
INSERT INTO shared.admin_role_dept (id, tenant_id, role_id, dept_id, created_by, deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000105000001, 'vogo_test', 9000000000103000006, 9000000000101000002, 9000000000106000001, NULL, NULL, NULL),
  (9000000000105000002, 'vogo_test', 9000000000103000009, 9000000000101000005, 9000000000106000001,
   9000000000106000001, now() - interval '1 day', 9000000000999000002);

-- 3.4 用户（vogo_test）：密码都是装入时打印的「其余测试账号」密码
INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, email, phone, gender, dept_id, post_ids,
                               valid_from, valid_until, status, remark, created_by, deleted_by, deleted_at,
                               must_change_password, locked_until, delete_batch_id, last_login_at)
VALUES
  (9000000000106000002, 'vogo_test', 'vt_rd_lead', current_setting('vogo_testdata.user_password_hash'), '租户测试-研发负责人', 'vt_rd_lead@example.com', '13800000002', 1,
   9000000000101000002, '9000000000111000001', NULL, NULL, 1, '研发中心负责人，角色：本部门及下级', 9000000000106000001, NULL, NULL, false, NULL, NULL, now() - interval '3 hours'),
  (9000000000106000003, 'vogo_test', 'vt_backend', current_setting('vogo_testdata.user_password_hash'), '租户测试-后端工程师', 'vt_backend@example.com', '13800000003', 1,
   9000000000101000003, '9000000000111000002', NULL, NULL, 1, '角色：仅本人', 9000000000106000001, NULL, NULL, false, NULL, NULL, NULL),
  (9000000000106000004, 'vogo_test', 'vt_frontend', current_setting('vogo_testdata.user_password_hash'), '租户测试-前端工程师', 'vt_frontend@example.com', '13800000004', 2,
   9000000000101000004, '9000000000111000002', NULL, NULL, 1, '角色：本部门', 9000000000106000001, NULL, NULL, false, NULL, NULL, NULL),
  (9000000000106000005, 'vogo_test', 'vt_market', current_setting('vogo_testdata.user_password_hash'), '租户测试-市场专员', 'vt_market@example.com', '13800000005', 2,
   9000000000101000005, '9000000000111000003', NULL, NULL, 1, '角色：自定义部门（仅本人 + 研发中心）', 9000000000106000001, NULL, NULL, false, NULL, NULL, NULL),
  (9000000000106000006, 'vogo_test', 'vt_all_scope', current_setting('vogo_testdata.user_password_hash'), '租户测试-总经理', 'vt_all_scope@example.com', '13800000006', 1,
   9000000000101000001, '9000000000111000001,9000000000111000002', NULL, NULL, 1, '总公司负责人，角色：全部数据', 9000000000106000001, NULL, NULL, false, NULL, NULL, NULL),
  (9000000000106000007, 'vogo_test', 'vt_disabled', current_setting('vogo_testdata.user_password_hash'), '租户测试-停用账号', 'vt_disabled@example.com', '13800000007', 0,
   9000000000101000005, '', NULL, NULL, 2, '停用账号，不能登录', 9000000000106000001, NULL, NULL, false, NULL, NULL, NULL),
  (9000000000106000008, 'vogo_test', 'vt_locked', current_setting('vogo_testdata.user_password_hash'), '租户测试-锁定账号', 'vt_locked@example.com', '13800000008', 0,
   9000000000101000003, '', NULL, NULL, 1, '管理员手动锁定 7 天', 9000000000106000001, NULL, NULL, false, now() + interval '7 days', NULL, NULL),
  (9000000000106000009, 'vogo_test', 'vt_expired', current_setting('vogo_testdata.user_password_hash'), '租户测试-过期账号', 'vt_expired@example.com', '13800000009', 0,
   9000000000101000004, '', now() - interval '60 days', now() - interval '1 day', 1, '账号有效期已过', 9000000000106000001, NULL, NULL, false, NULL, NULL, NULL),
  (9000000000106000010, 'vogo_test', 'vt_deleted', current_setting('vogo_testdata.user_password_hash'), '租户测试-已删除账号', 'vt_deleted@example.com', '13800000010', 0,
   9000000000101000003, '', NULL, NULL, 1, '在回收站里，角色关联一起删除', 9000000000106000001,
   9000000000106000001, now() - interval '1 day', false, NULL, 9000000000999000001, NULL),
  (9000000000106000011, 'vogo_test', 'vt_boundary_' || repeat('a', 52), current_setting('vogo_testdata.user_password_hash'), '租户测试-' || repeat('名', 59), '', '', 0,
   0, '', NULL, NULL, 1, NULL, 9000000000106000001, NULL, NULL, false, NULL, NULL, NULL),
  (9000000000106000012, 'vogo_test', 'vt_extra_scope', current_setting('vogo_testdata.user_password_hash'), '租户测试-跨部门协作', 'vt_extra_scope@example.com', '13800000012', 1,
   9000000000101000003, '9000000000111000002', NULL, NULL, 1, '仅本人 + 个人补充部门「市场部」', 9000000000106000001, NULL, NULL, false, NULL, NULL, NULL),
  (9000000000106000013, 'vogo_test', 'vt_multi_role', current_setting('vogo_testdata.user_password_hash'), '租户测试-多角色', 'vt_multi_role@example.com', '13800000013', 2,
   9000000000101000004, '9000000000111000002,9000000000111000003', NULL, NULL, 1, '同时有「本部门」和「仅本人」，取较大范围', 9000000000106000001, NULL, NULL, false, NULL, NULL, NULL);
-- 模拟管理员要求下次登录改密。初始密码策略 must_change_password 保持默认 false，取消要求后可用原密码登录。
INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, dept_id, status, remark, created_by, updated_by,
                               password_change_request_id)
VALUES (9000000000106000014, 'vogo_test', 'vt_force_change', current_setting('vogo_testdata.user_password_hash'),
        '租户测试-下次登录改密', 9000000000101000003, 1, '管理员已要求下次登录改密', 9000000000106000001, 9000000000106000001,
        9000000000998000001);
-- 批量用户：轮流放在研发中心、后端组、前端组、市场部，不分配角色
-- 创建时间分散到最近 30 天，工作台的注册趋势有多个点。
INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, email, phone, gender, dept_id, status, remark, created_by,
                               created_at, updated_at)
SELECT 9000000000106000100 + g, 'vogo_test', 'vt_user_' || lpad(g::text, 3, '0'), current_setting('vogo_testdata.user_password_hash'),
       '租户测试-批量用户' || lpad(g::text, 3, '0'), 'vt_user_' || lpad(g::text, 3, '0') || '@example.com', '1390000' || lpad(g::text, 4, '0'),
       g % 3, 9000000000101000002 + (g % 4), CASE WHEN g % 10 = 0 THEN 2 ELSE 1 END, '翻页用', 9000000000106000001,
       now() - g * interval '1 day', now() - g * interval '1 day'
  FROM generate_series(1, 30) g;

-- 用户角色（已删除用户的角色关联随用户软删除；已删除角色上的关联随角色软删除）
INSERT INTO shared.admin_user_role (id, tenant_id, user_id, role_id, deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000107000002, 'vogo_test', 9000000000106000002, 9000000000103000004, NULL, NULL, NULL),
  (9000000000107000003, 'vogo_test', 9000000000106000003, 9000000000103000005, NULL, NULL, NULL),
  (9000000000107000004, 'vogo_test', 9000000000106000004, 9000000000103000003, NULL, NULL, NULL),
  (9000000000107000005, 'vogo_test', 9000000000106000005, 9000000000103000006, NULL, NULL, NULL),
  (9000000000107000006, 'vogo_test', 9000000000106000006, 9000000000103000002, NULL, NULL, NULL),
  (9000000000107000007, 'vogo_test', 9000000000106000007, 9000000000103000003, NULL, NULL, NULL),
  (9000000000107000008, 'vogo_test', 9000000000106000008, 9000000000103000005, NULL, NULL, NULL),
  (9000000000107000009, 'vogo_test', 9000000000106000009, 9000000000103000003, NULL, NULL, NULL),
  (9000000000107000010, 'vogo_test', 9000000000106000010, 9000000000103000005, 9000000000106000001, now() - interval '1 day', 9000000000999000001),
  (9000000000107000011, 'vogo_test', 9000000000106000011, 9000000000103000005, NULL, NULL, NULL),
  (9000000000107000012, 'vogo_test', 9000000000106000012, 9000000000103000005, NULL, NULL, NULL),
  (9000000000107000013, 'vogo_test', 9000000000106000013, 9000000000103000003, NULL, NULL, NULL),
  (9000000000107000014, 'vogo_test', 9000000000106000013, 9000000000103000005, NULL, NULL, NULL),
  (9000000000107000015, 'vogo_test', 9000000000106000007, 9000000000103000009, 9000000000106000001, now() - interval '1 day', 9000000000999000002),
  (9000000000107000016, 'vogo_test', 9000000000106000014, 9000000000103000005, NULL, NULL, NULL);

-- 个人补充数据范围：vt_extra_scope → 市场部
INSERT INTO shared.admin_user_data_scope (id, tenant_id, user_id, dept_id, created_by)
VALUES (9000000000108000001, 'vogo_test', 9000000000106000012, 9000000000101000005, 9000000000106000001);

-- 人员档案：每个本地账号一条（管理员的那条在第 2 节）
INSERT INTO shared.admin_employee (id, tenant_id, user_id, primary_dept_id, primary_mode, created_by)
SELECT 9000000000109000000 + (u.id - 9000000000106000000), 'vogo_test', u.id, u.dept_id,
       CASE WHEN u.dept_id > 0 THEN 'manual' ELSE 'pending' END, 9000000000106000001
  FROM shared.admin_user u
 WHERE u.tenant_id = 'vogo_test' AND u.id > 9000000000106000001;

-- ----------------------------------------------------------------------------
-- 3.5 平台租户 default 的组织与权限
-- ----------------------------------------------------------------------------
SET LOCAL app.tenant_id = 'default';

INSERT INTO shared.admin_dept (id, tenant_id, pid, level, tree_path, name, leader_user_id, status, sort, remark, created_by,
                               deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000101500001, 'default', 1, 2, '0/1/', '平台测试-运营中心', 9000000000106500001, 1, 10, '挂在种子「总部」下', 1, NULL, NULL, NULL),
  (9000000000101500002, 'default', 9000000000101500001, 3, '0/1/9000000000101500001/', '平台测试-运维组', 0, 1, 1, NULL, 1, NULL, NULL, NULL),
  (9000000000101500003, 'default', 9000000000101500001, 3, '0/1/9000000000101500001/', '平台测试-客服组', 0, 1, 2, NULL, 1, NULL, NULL, NULL),
  (9000000000101500004, 'default', 1, 2, '0/1/', '平台测试-停用部门', 0, 2, 11, '停用', 1, NULL, NULL, NULL),
  (9000000000101500005, 'default', 1, 2, '0/1/', '平台测试-已删除部门', 0, 1, 12, '在回收站里', 1, 1, now() - interval '2 days', 9000000000999500004);

INSERT INTO shared.admin_post (id, tenant_id, name, code, status, sort, remark, created_by, deleted_by, deleted_at)
VALUES
  (9000000000111500001, 'default', '平台测试-运维工程师', 'vd_post_ops', 1, 10, NULL, 1, NULL, NULL),
  (9000000000111500002, 'default', '平台测试-停用岗位', 'vd_post_disabled', 2, 11, '停用', 1, NULL, NULL),
  (9000000000111500003, 'default', '平台测试-已删除岗位', 'vd_post_deleted', 1, 12, '在回收站里', 1, 1, now() - interval '1 day');

INSERT INTO shared.admin_role (id, tenant_id, name, code, data_scope, field_permissions, status, sort, remark, created_by,
                               deleted_by, deleted_at, is_builtin, delete_batch_id)
VALUES
  (9000000000103500001, 'default', '平台测试-本部门及下级', 'vd_role_dept_children', 3, '[]', 1, 10, NULL, 1, NULL, NULL, false, NULL),
  (9000000000103500002, 'default', '平台测试-仅本人', 'vd_role_self', 4, '[]', 1, 11, NULL, 1, NULL, NULL, false, NULL),
  (9000000000103500003, 'default', '平台测试-本部门', 'vd_role_dept', 2, '[]', 1, 12, NULL, 1, NULL, NULL, false, NULL),
  (9000000000103500004, 'default', '平台测试-停用角色', 'vd_role_disabled', 2, '[]', 2, 13, '停用', 1, NULL, NULL, false, NULL),
  (9000000000103500005, 'default', '平台测试-已删除角色', 'vd_role_deleted', 2, '[]', 1, 14, '在回收站里', 1, 1, now() - interval '1 day', false, 9000000000999500003);

-- 平台测试菜单：一个目录下放外链、内嵌、停用、隐藏、按钮、已删除和标题满 64 字的菜单
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code,
                               hide_in_menu, link, iframe_src, status, sort, remark, created_by, deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000102500001, 'default', 0, 1, '0/', 'VdTestDir', '平台测试-菜单目录', '/vd-test', '', 'lucide:flask-conical', 1, '', false, '', '', 1, 99, '手工测试数据', 1, NULL, NULL, NULL),
  (9000000000102500002, 'default', 9000000000102500001, 2, '0/9000000000102500001/', 'VdTestLink', '平台测试-外链菜单', '/vd-test/link', '', 'lucide:external-link', 2, '', false, 'https://example.com/', '', 1, 1, '新窗口打开外链', 1, NULL, NULL, NULL),
  (9000000000102500003, 'default', 9000000000102500001, 2, '0/9000000000102500001/', 'VdTestIframe', '平台测试-内嵌页面', '/vd-test/iframe', '', 'lucide:app-window', 2, '', false, '', 'https://example.com/', 1, 2, '内嵌页面', 1, NULL, NULL, NULL),
  (9000000000102500004, 'default', 9000000000102500001, 2, '0/9000000000102500001/', 'VdTestDisabled', '平台测试-停用菜单', '/vd-test/disabled', '#/views/dashboard/analytics/index.vue', 'lucide:ban', 2, '', false, '', '', 2, 3, '停用', 1, NULL, NULL, NULL),
  (9000000000102500005, 'default', 9000000000102500001, 2, '0/9000000000102500001/', 'VdTestHidden', '平台测试-隐藏菜单', '/vd-test/hidden', '#/views/dashboard/analytics/index.vue', 'lucide:eye-off', 2, '', true, '', '', 1, 4, '不在菜单里显示', 1, NULL, NULL, NULL),
  (9000000000102500006, 'default', 9000000000102500005, 3, '0/9000000000102500001/9000000000102500005/', 'VdTestButton', '平台测试-按钮权限', '', '', '', 3, 'vd-test:button', false, '', '', 1, 1, '按钮', 1, NULL, NULL, NULL),
  (9000000000102500007, 'default', 9000000000102500001, 2, '0/9000000000102500001/', 'VdTestDeleted', '平台测试-已删除菜单', '/vd-test/deleted', '#/views/dashboard/analytics/index.vue', 'lucide:trash', 2, '', false, '', '', 1, 5, '在回收站里', 1, 1, now() - interval '1 day', 9000000000999500001),
  (9000000000102500008, 'default', 9000000000102500001, 2, '0/9000000000102500001/', 'VdTestBoundary' || repeat('X', 50), '平台测试-' || repeat('题', 59), '/vd-test/boundary', '#/views/dashboard/analytics/index.vue', '', 2, '', false, '', '', 1, 6, NULL, 1, NULL, NULL, NULL);

-- 平台超级管理员（种子角色 id=1）拿到测试菜单；已删除菜单的授权随菜单软删除
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, deleted_by, deleted_at, delete_batch_id)
SELECT 9000000000104590000 + (m.id - 9000000000102500000), 'default', 1, m.id,
       CASE WHEN m.deleted_at IS NOT NULL THEN 1 END, m.deleted_at, m.delete_batch_id
  FROM shared.admin_menu m
 WHERE m.tenant_id = 'default' AND m.id BETWEEN 9000000000102500001 AND 9000000000102599999;

-- 平台测试角色的菜单：平台菜单模板里非平台专属、非回收站权限的菜单（与测试套餐相同的集合）
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, deleted_by, deleted_at, delete_batch_id)
SELECT 9000000000104500000 + (r.n - 500000) * 10000 + row_number() OVER (PARTITION BY r.n ORDER BY t.id),
       'default', 9000000000103000000 + r.n, t.id,
       CASE WHEN r.n = 500005 THEN 1 END,
       CASE WHEN r.n = 500005 THEN now() - interval '1 day' END,
       CASE WHEN r.n = 500005 THEN 9000000000999500003 END
  FROM vt_menu_template t
 CROSS JOIN (VALUES (500001), (500002), (500003), (500004), (500005)) AS r(n)
 WHERE NOT t.is_protected AND NOT t.is_recycle;

INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, email, phone, gender, dept_id, post_ids,
                               status, remark, created_by, deleted_by, deleted_at, must_change_password, delete_batch_id)
VALUES
  (9000000000106500001, 'default', 'vd_ops_lead', current_setting('vogo_testdata.user_password_hash'), '平台测试-运营负责人', 'vd_ops_lead@example.com', '13700000001', 1,
   9000000000101500001, '9000000000111500001', 1, '角色：本部门及下级', 1, NULL, NULL, false, NULL),
  (9000000000106500002, 'default', 'vd_ops', current_setting('vogo_testdata.user_password_hash'), '平台测试-运维', 'vd_ops@example.com', '13700000002', 1,
   9000000000101500002, '9000000000111500001', 1, '角色：仅本人', 1, NULL, NULL, false, NULL),
  (9000000000106500003, 'default', 'vd_service', current_setting('vogo_testdata.user_password_hash'), '平台测试-客服', 'vd_service@example.com', '13700000003', 2,
   9000000000101500003, '', 1, '角色：本部门', 1, NULL, NULL, false, NULL),
  (9000000000106500004, 'default', 'vd_disabled', current_setting('vogo_testdata.user_password_hash'), '平台测试-停用账号', '', '', 0,
   9000000000101500002, '', 2, '停用', 1, NULL, NULL, false, NULL),
  (9000000000106500005, 'default', 'vd_deleted', current_setting('vogo_testdata.user_password_hash'), '平台测试-已删除账号', '', '', 0,
   9000000000101500003, '', 1, '在回收站里', 1, 1, now() - interval '1 day', false, 9000000000999500002);
INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, email, phone, gender, dept_id, status, remark, created_by,
                               created_at, updated_at)
SELECT 9000000000106500100 + g, 'default', 'vd_user_' || lpad(g::text, 3, '0'), current_setting('vogo_testdata.user_password_hash'),
       '平台测试-批量用户' || lpad(g::text, 3, '0'), 'vd_user_' || lpad(g::text, 3, '0') || '@example.com', '1370001' || lpad(g::text, 4, '0'),
       g % 3, 9000000000101500001 + (g % 3), 1, '翻页用', 1,
       now() - g * interval '1 day', now() - g * interval '1 day'
  FROM generate_series(1, 30) g;

INSERT INTO shared.admin_user_role (id, tenant_id, user_id, role_id, deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000107500001, 'default', 9000000000106500001, 9000000000103500001, NULL, NULL, NULL),
  (9000000000107500002, 'default', 9000000000106500002, 9000000000103500002, NULL, NULL, NULL),
  (9000000000107500003, 'default', 9000000000106500003, 9000000000103500003, NULL, NULL, NULL),
  (9000000000107500004, 'default', 9000000000106500004, 9000000000103500002, NULL, NULL, NULL),
  (9000000000107500005, 'default', 9000000000106500005, 9000000000103500002, 1, now() - interval '1 day', 9000000000999500002),
  (9000000000107500006, 'default', 9000000000106500003, 9000000000103500005, 1, now() - interval '1 day', 9000000000999500003);

INSERT INTO shared.admin_employee (id, tenant_id, user_id, primary_dept_id, primary_mode, created_by)
SELECT 9000000000109000000 + (u.id - 9000000000106000000), 'default', u.id, u.dept_id,
       CASE WHEN u.dept_id > 0 THEN 'manual' ELSE 'pending' END, 1
  FROM shared.admin_user u
 WHERE u.tenant_id = 'default' AND u.id >= 9000000000106500001;

-- ----------------------------------------------------------------------------
-- 4. 系统管理其余页面与通知中心
--    覆盖页面：系统管理 → 字典管理、系统配置（含变更记录）、文件管理、导出任务、业务队列（附件清理、导出任务两个队列；
--    告警投递队列属于系统监控）、图库；通知中心 → 通知公告（发布管理）、站内信收件箱、通知模板、短信模板、短信发送日志。
--
--    场景清单：
--      字典      vogo_test：普通字典（含默认项、停用项、已删除项）、停用字典、已删除字典（字典项随之删除，delete_parent_id
--                记原字典编号）、名称/编码/标签/值取满列宽、覆盖平台字典（与平台同编码 vd_test_override）、26 项的字典
--                （字典项翻页）、25 个批量字典（字典翻页）。
--                default：可被租户覆盖的平台字典、sys_ 开头的平台专用字典（租户只能查看）、停用字典、已删除字典。
--      系统配置  vogo_test：品牌名称、版权方、客服电话、登录页标语（取满 255 字）四项自定义值，和 30 条变更记录
--                （变更记录翻页；含「恢复默认」）。default：只放 3 条变更记录（最后一条恢复默认，平台当前配置不变）。
--      文件管理  vogo_test：30 个不同上传人（不同部门的测试用户，按上传人做数据范围）、不同类型的文件，文件名取满 255 字，
--                2 个已删除（回收站），2 个导出任务生成的系统文件（不出现在文件管理里），26 张图库图片。
--                default：3 个文件、1 个已删除、1 个导出文件、3 张平台内置图库图片。
--                每个文件都有一条上传时登记的清理队列记录（done，记着存储定位），与真实上传一致，「彻底删除」才能找到对象位置。
--      业务队列  附件清理队列：上面每个文件的 done 记录，另有 2 条（default 1 条）失败的上传补偿记录（attachment_id=0，可重试）。
--                导出任务队列：见导出任务。
--      导出任务  vogo_test：admin 的 26 个任务（成功 2、失败、已取消、已过期，覆盖 user/member/oper_log/login_log 四种类型）、
--                vt_rd_lead 的 3 个任务（只看自己的任务）、1 个已删除任务；default：admin 的 3 个任务。
--      图库      vogo_test：26 张（翻页，每页 20）、1 张停用、名称取满 64 字；default：2 张启用 + 1 张停用的平台内置图片。
--      通知公告  vogo_test：全员公告（已发布，部分已读）、指定用户通知（含已移出收件箱）、停用通知、已删除通知（收件记录随之
--                删除，同一批次号）、标题取满 128 字、系统站内信（source_kind=system）、任务站内信（source_kind=task）、
--                给 admin 的 25 条批量通知（收件箱和发布管理翻页）。default：全员公告、停用通知、已删除通知。
--      通知模板  vogo_test：带变量的启用模板、停用模板、编码/名称/标题取满列宽、25 个批量模板（每页 20）；default：2 个。
--      短信模板  vogo_test：启用、停用、已删除（回收站）、编码/名称取满列宽且服务商模板编号和签名留空、25 个批量模板；
--                default：2 个（另有初始化种子 tenant_expiry_reminder、log_forward_notice，不动）。
--      短信日志  vogo_test：30 条（已发送、发送失败、结果未知三种状态，阿里云/腾讯云两种渠道）；default：3 条。
--
--    固定编号：字典类型 121（vt 000001-000006、000101-000125；default 500001-500004）；字典项 122；配置 123（vt 000001-000004）；
--      变更记录 124；文件 125（vt 000001-000030 普通、000031 边界、000032-000033 已删除、000034-000035 导出文件、
--      000041-000066 图库；default 500001-500003 普通、500004 已删除、500034 导出文件、500041-500043 图库）；
--      清理队列 126（与文件同号，失败补偿 000901-000902、500901）；导出任务 129；图库 130；通知 131；收件记录 132；
--      通知模板 133；短信模板 136；短信日志 137；删除批次号 999 000101-000102、500101。
--
--    没有造的数据及原因：
--      身份源（admin_identity_source 及 admin_external_identity、admin_identity_org_unit、admin_identity_mapping、
--        admin_identity_role_grant、admin_identity_sync_run、admin_identity_sync_item、admin_identity_ticket、
--        admin_employee_department）：身份源的 settings 列是用平台主密钥信封加密的连接配置，详情页和同步任务都要解密，
--        SQL 造不出合法密文；其余表都以身份源为父记录（没有父记录会被孤儿巡检报出），所以整个模块不造，
--        需要在后台手工新建身份源测试。
--      通知渠道（notification_channel）：settings 整体信封加密，造不出。
--      通知投递记录（notification_delivery）：payload 是加密的接收地址和内容快照，造不出；投递记录要在后台配好渠道后
--        发布通知产生。
--      分片上传续传记录（sys_attachment_chunk_upload、sys_attachment_chunk_part）：后台没有列表页，只在重新选中同一个文件
--        续传时使用（要与真实文件的大小、修改时间、第 0 片哈希一致）；记录超过 24 小时未更新会被定时清理连同对象位置一起
--        删除，假记录没有测试价值。
--      会被后台任务领取的状态一律不造：附件清理队列不造 pending/provisioning/processing（定时任务会去删对象），
--        导出任务不造 queued/running（导出 worker 会真的生成文件），短信日志不造 queued/sending（短信补偿任务会改状态）。
--      文件只有数据库记录，存储里没有真实文件：预览、下载会报文件不存在；「彻底删除」可以正常走完（删一个不存在的本地文件）。
-- ----------------------------------------------------------------------------

SET LOCAL app.tenant_id = 'vogo_test';

-- 4.1 字典（vogo_test）
INSERT INTO shared.sys_dict_type (id, tenant_id, name, type, status, remark, is_builtin, created_by, deleted_by, deleted_at)
VALUES
  (9000000000121000001, 'vogo_test', '租户测试-颜色', 'vt_test_color', 1, '普通字典：含默认项、停用项、已删除项', false, 9000000000106000001, NULL, NULL),
  (9000000000121000002, 'vogo_test', '租户测试-停用字典', 'vt_test_disabled', 2, '停用后页面取不到选项', false, 9000000000106000001, NULL, NULL),
  (9000000000121000003, 'vogo_test', '租户测试-已删除字典', 'vt_test_deleted', 1, '在回收站里，字典项随之删除', false, 9000000000106000001,
   9000000000106000001, now() - interval '1 day'),
  (9000000000121000004, 'vogo_test', '租户测试-' || repeat('字', 59), 'vt_' || repeat('d', 61), 1, NULL, false, 9000000000106000001, NULL, NULL),
  (9000000000121000005, 'vogo_test', '租户测试-覆盖平台字典', 'vd_test_override', 1, '与平台字典同编码：本租户以这份为准，不回退平台', false, 9000000000106000001, NULL, NULL),
  (9000000000121000006, 'vogo_test', '租户测试-多字典项', 'vt_test_many_items', 1, '26 个字典项，用于字典项翻页', false, 9000000000106000001, NULL, NULL);
INSERT INTO shared.sys_dict_type (id, tenant_id, name, type, status, remark, is_builtin, created_by)
SELECT 9000000000121000100 + g, 'vogo_test', '租户测试-批量字典' || lpad(g::text, 2, '0'), 'vt_test_bulk_' || lpad(g::text, 2, '0'),
       1, '翻页用', false, 9000000000106000001
  FROM generate_series(1, 25) g;

INSERT INTO shared.sys_dict_data (id, tenant_id, dict_type, label, value, css_class, list_class, is_default, status, sort, remark,
                                  created_by, deleted_by, deleted_at, delete_parent_id)
VALUES
  (9000000000122000001, 'vogo_test', 'vt_test_color', '租户测试-红色', 'red', '', 'red', true, 1, 1, '默认项', 9000000000106000001, NULL, NULL, NULL),
  (9000000000122000002, 'vogo_test', 'vt_test_color', '租户测试-绿色', 'green', '', 'green', false, 1, 2, NULL, 9000000000106000001, NULL, NULL, NULL),
  (9000000000122000003, 'vogo_test', 'vt_test_color', '租户测试-蓝色（停用）', 'blue', '', 'blue', false, 2, 3, '停用项', 9000000000106000001, NULL, NULL, NULL),
  (9000000000122000004, 'vogo_test', 'vt_test_color', '租户测试-紫色（已删除）', 'purple', '', 'purple', false, 1, 4, '在回收站里', 9000000000106000001,
   9000000000106000001, now() - interval '1 day', 9000000000121000001),
  (9000000000122000005, 'vogo_test', 'vt_test_disabled', '租户测试-停用字典的项', '1', '', 'default', false, 1, 1, NULL, 9000000000106000001, NULL, NULL, NULL),
  (9000000000122000006, 'vogo_test', 'vt_test_deleted', '租户测试-随字典删除的项', '1', '', 'default', false, 1, 1, NULL, 9000000000106000001,
   9000000000106000001, now() - interval '1 day', 9000000000121000003),
  (9000000000122000007, 'vogo_test', 'vt_' || repeat('d', 61), '租户测试-' || repeat('标', 123), repeat('v', 128), '', 'default', false, 1, 1, NULL, 9000000000106000001, NULL, NULL, NULL),
  (9000000000122000008, 'vogo_test', 'vd_test_override', '租户测试-租户自己的选项', 'tenant_only', '', 'cyan', true, 1, 1, '覆盖后不带平台的字典项', 9000000000106000001, NULL, NULL, NULL);
INSERT INTO shared.sys_dict_data (id, tenant_id, dict_type, label, value, list_class, is_default, status, sort, remark, created_by)
SELECT 9000000000122000100 + g, 'vogo_test', 'vt_test_many_items', '租户测试-选项' || lpad(g::text, 2, '0'), 'item_' || lpad(g::text, 2, '0'),
       (ARRAY['default', 'blue', 'green', 'orange', 'red'])[1 + g % 5], g = 1, CASE WHEN g % 9 = 0 THEN 2 ELSE 1 END, g, NULL, 9000000000106000001
  FROM generate_series(1, 26) g;

-- 4.2 系统配置（vogo_test 的自定义值；名称、分组、类型与系统配置页保存时写入的一致）
INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, updated_by)
VALUES
  (9000000000123000001, 'vogo_test', 'brand', '系统名称', 'brand.systemName', '租户测试-系统名称', 'string', 1, 1, '', 9000000000106000001, 9000000000106000001),
  (9000000000123000002, 'vogo_test', 'footer', '版权所有方', 'footer.copyrightOwner', '租户测试-版权所有方', 'string', 1, 1, '', 9000000000106000001, 9000000000106000001),
  (9000000000123000003, 'vogo_test', 'footer', '客服电话', 'footer.servicePhone', '400-000-0000', 'string', 1, 3, '', 9000000000106000001, 9000000000106000001),
  (9000000000123000004, 'vogo_test', 'brand', '登录页标语', 'brand.loginSlogan', '租户测试-' || repeat('语', 250), 'string', 1, 7, '', 9000000000106000001, 9000000000106000001),
  (9000000000123000005, 'vogo_test', 'openApi', '开放开发者中心', 'openApi.developerPortal.enabled', 'true', 'boolean', 1, 1, '测试租户开放开发者中心', 9000000000106000001, 9000000000106000001);

-- 变更记录：old_value 为 NULL 表示改之前用的是默认值，new_value 为 NULL 表示恢复默认
INSERT INTO shared.sys_config_change (id, tenant_id, config_key, old_value, new_value, created_by, created_at)
VALUES
  (9000000000124000001, 'vogo_test', 'brand.systemName', NULL, '租户测试-旧系统名称', 9000000000106000001, now() - interval '3 days'),
  (9000000000124000002, 'vogo_test', 'brand.systemName', '租户测试-旧系统名称', '租户测试-系统名称', 9000000000106000001, now() - interval '2 days'),
  (9000000000124000003, 'vogo_test', 'footer.copyrightOwner', NULL, '租户测试-版权所有方', 9000000000106000001, now() - interval '2 days'),
  (9000000000124000004, 'vogo_test', 'footer.icp', NULL, '租户测试-备案号', 9000000000106000002, now() - interval '2 days'),
  (9000000000124000005, 'vogo_test', 'footer.icp', '租户测试-备案号', NULL, 9000000000106000001, now() - interval '1 day');
INSERT INTO shared.sys_config_change (id, tenant_id, config_key, old_value, new_value, created_by, created_at)
SELECT 9000000000124000100 + g, 'vogo_test', 'footer.servicePhone',
       CASE WHEN g = 1 THEN NULL ELSE '400-000-' || lpad((g - 1)::text, 4, '0') END,
       CASE WHEN g = 25 THEN '400-000-0000' ELSE '400-000-' || lpad(g::text, 4, '0') END,
       9000000000106000001, now() - interval '1 hour' * (30 - g)
  FROM generate_series(1, 25) g;

-- 4.3 文件（vogo_test）
--   本地存储（初始化种子 sys_storage_config id=1）。url 为空、path 是存储里的位置；存储里并没有这些文件。
INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, ext, mime_type, driver, storage_config_id, path, status,
                                   created_by, created_at, deleted_by, deleted_at)
SELECT 9000000000125000000 + g, 'vogo_test',
       '租户测试-文件' || lpad(g::text, 2, '0') || '.' || f.ext, '', 1024 * g * g, f.ext, f.mime, 'local', 1,
       '/vogo-testdata/upload/default/vogo_test/20261201/' || (9000000000125000000 + g) || '.' || f.ext, 1,
       (ARRAY[9000000000106000001, 9000000000106000002, 9000000000106000003, 9000000000106000004, 9000000000106000005, 9000000000106000006])[1 + g % 6],
       now() - interval '1 hour' * g, NULL, NULL
  FROM generate_series(1, 30) g
  JOIN (VALUES (0, 'png', 'image/png'), (1, 'jpg', 'image/jpeg'), (2, 'pdf', 'application/pdf'),
               (3, 'docx', 'application/vnd.openxmlformats-officedocument.wordprocessingml.document'),
               (4, 'xlsx', 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'), (5, 'txt', 'text/plain'),
               (6, 'zip', 'application/zip')) AS f(k, ext, mime) ON f.k = g % 7;
INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, ext, mime_type, driver, storage_config_id, path, status,
                                   created_by, created_at, deleted_by, deleted_at)
VALUES
  (9000000000125000031, 'vogo_test', '租户测试-' || repeat('长', 246) || '.txt', '', 0, 'txt', '', 'local', 1,
   '/vogo-testdata/upload/default/vogo_test/20261201/9000000000125000031.txt', 1, 9000000000106000001, now() - interval '2 days', NULL, NULL),
  (9000000000125000032, 'vogo_test', '租户测试-已删除文件.png', '', 2048, 'png', 'image/png', 'local', 1,
   '/vogo-testdata/upload/default/vogo_test/20261201/9000000000125000032.png', 1, 9000000000106000002, now() - interval '3 days',
   9000000000106000001, now() - interval '1 day'),
  (9000000000125000033, 'vogo_test', '租户测试-已删除合同.pdf', '', 4096, 'pdf', 'application/pdf', 'local', 1,
   '/vogo-testdata/upload/default/vogo_test/20261201/9000000000125000033.pdf', 1, 9000000000106000003, now() - interval '3 days',
   9000000000106000003, now() - interval '2 days'),
  -- 导出任务生成的文件：deleted_by 记 0（系统生成，SystemAttachmentDeleterID），不出现在文件管理里，只能从导出任务下载
  (9000000000125000034, 'vogo_test', '用户列表_20261201.csv', '', 8192, 'csv', 'text/csv', 'local', 1,
   '/vogo-testdata/upload/default/vogo_test/20261201/9000000000125000034.csv', 1, 9000000000106000001, now() - interval '1 day', 0, NULL),
  (9000000000125000035, 'vogo_test', '登录日志_20261201.csv', '', 16384, 'csv', 'text/csv', 'local', 1,
   '/vogo-testdata/upload/default/vogo_test/20261201/9000000000125000035.csv', 1, 9000000000106000001, now() - interval '1 day', 0, NULL);
-- 图库图片用的文件
INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, ext, mime_type, driver, storage_config_id, path, status, created_by, created_at)
SELECT 9000000000125000040 + g, 'vogo_test', '租户测试-锁屏背景' || lpad(g::text, 2, '0') || '.jpg', '', 204800 + g, 'jpg', 'image/jpeg', 'local', 1,
       '/vogo-testdata/upload/default/vogo_test/20261201/' || (9000000000125000040 + g) || '.jpg', 1, 9000000000106000001, now() - interval '1 minute' * g
  FROM generate_series(1, 26) g;

-- 上传时登记的清理队列记录（done，记着存储定位快照）；彻底删除文件时按它找到对象
INSERT INTO shared.sys_attachment_delete_queue (id, tenant_id, attachment_id, driver, path, url, status, error, text_params,
                                                retry_count, created_at, queued_at, processed_at, purge_requested)
SELECT 9000000000126000000 + (a.id - 9000000000125000000), 'vogo_test', a.id, 'local', a.path,
       jsonb_build_object('v', 1, 'driver', 'local', 'path', a.path, 'localRoot', '/vogo-testdata/upload/default', 'credentialRef', 'storage:1')::text,
       'done', '', '{}'::jsonb, 0, a.created_at, a.created_at, a.created_at, false
  FROM shared.sys_attachment a
 WHERE a.tenant_id = 'vogo_test' AND a.id BETWEEN 9000000000125000001 AND 9000000000125499999;
-- 失败的上传补偿记录（没有对应文件，attachment_id=0）：业务队列里显示为失败，可以点「重试」（删一个不存在的文件）
INSERT INTO shared.sys_attachment_delete_queue (id, tenant_id, attachment_id, driver, path, url, status, error, text_params,
                                                retry_count, created_at, queued_at, processed_at, purge_requested)
VALUES
  (9000000000126000901, 'vogo_test', 0, 'local', '/vogo-testdata/upload/default/vogo_test/20261130/9000000000126000901.png',
   '{"v": 1, "path": "/vogo-testdata/upload/default/vogo_test/20261130/9000000000126000901.png", "driver": "local", "localRoot": "/vogo-testdata/upload/default", "credentialRef": "storage:1"}',
   'failed', 'attachment.delete_queue_local_failed', '{}'::jsonb, 5, now() - interval '2 days', now() - interval '2 days', now() - interval '1 day', false),
  (9000000000126000902, 'vogo_test', 0, 'local', '/vogo-testdata/upload/default/vogo_test/20261130/9000000000126000902.pdf',
   '{"v": 1, "path": "/vogo-testdata/upload/default/vogo_test/20261130/9000000000126000902.pdf", "driver": "local", "localRoot": "/vogo-testdata/upload/default", "credentialRef": "storage:1"}',
   'failed', 'attachment.delete_queue_storage_rejected', '{"status": "403"}'::jsonb, 5, now() - interval '3 days', now() - interval '3 days', now() - interval '2 days', false);

-- 4.4 导出任务（vogo_test）：query 里是创建时的操作人、会话版本和筛选条件
INSERT INTO shared.sys_export_task (id, tenant_id, export_type, query, status, progress, row_count, file_name, attachment_id, error,
                                    text_params, expires_at, started_at, finished_at, queued_at, created_by, updated_by, created_at,
                                    deleted_by, deleted_at)
VALUES
  (9000000000129000001, 'vogo_test', 'user', '{"actorUserId": 9000000000106000001, "actorSessionVersion": 1, "filters": {}}', 'succeeded', 100, 43,
   '用户列表_20261201.csv', 9000000000125000034, '', '{}', now() + interval '6 days', now() - interval '1 day', now() - interval '1 day',
   now() - interval '1 day', 9000000000106000001, 9000000000106000001, now() - interval '1 day', NULL, NULL),
  (9000000000129000002, 'vogo_test', 'login_log', '{"actorUserId": 9000000000106000001, "actorSessionVersion": 1, "filters": {"status": 1}}', 'succeeded', 100, 120,
   '登录日志_20261201.csv', 9000000000125000035, '', '{}', now() + interval '6 days', now() - interval '1 day', now() - interval '1 day',
   now() - interval '1 day', 9000000000106000001, 9000000000106000001, now() - interval '1 day', NULL, NULL),
  (9000000000129000003, 'vogo_test', 'member', '{"actorUserId": 9000000000106000001, "actorSessionVersion": 1, "filters": {}}', 'cancelled', 0, 0,
   '', 0, '', '{}', NULL, NULL, now() - interval '20 hours', now() - interval '20 hours', 9000000000106000001, 9000000000106000001,
   now() - interval '20 hours', 9000000000106000001, now() - interval '10 hours');
INSERT INTO shared.sys_export_task (id, tenant_id, export_type, query, status, progress, row_count, file_name, attachment_id, error,
                                    text_params, expires_at, started_at, finished_at, queued_at, created_by, updated_by, created_at)
SELECT 9000000000129000010 + g, 'vogo_test', (ARRAY['user', 'member', 'oper_log', 'login_log'])[1 + g % 4],
       jsonb_build_object('actorUserId', u.id, 'actorSessionVersion', 1, 'filters', '{}'::jsonb),
       s.status, 0, 0, '', 0,
       CASE WHEN s.status = 'failed' THEN 'export.failed_retry_later' ELSE '' END, '{}'::jsonb,
       CASE WHEN s.status = 'expired' THEN now() - interval '1 hour' * g END,
       CASE WHEN s.status <> 'cancelled' THEN now() - interval '1 hour' * g END,
       now() - interval '1 hour' * g + interval '1 minute', now() - interval '1 hour' * g,
       u.id, u.id, now() - interval '1 hour' * g
  FROM generate_series(1, 27) g
 CROSS JOIN LATERAL (SELECT CASE WHEN g > 24 THEN 9000000000106000002 ELSE 9000000000106000001 END AS id) u
 CROSS JOIN LATERAL (SELECT (ARRAY['failed', 'cancelled', 'expired'])[1 + g % 3] AS status) s;

-- 4.5 图库（vogo_test）
INSERT INTO shared.sys_gallery_image (id, tenant_id, name, attachment_id, status, sort, created_by, updated_by)
SELECT 9000000000130000000 + g, 'vogo_test',
       CASE WHEN g = 26 THEN '租户测试-' || repeat('图', 59) ELSE '租户测试-锁屏背景' || lpad(g::text, 2, '0') END,
       9000000000125000040 + g, CASE WHEN g = 25 THEN 2 ELSE 1 END, g, 9000000000106000001, 9000000000106000001
  FROM generate_series(1, 26) g;

-- 4.6 通知公告与站内信（vogo_test）。已发布的通知按 SyncNoticeRecipients 给接收人各写一条收件记录。
INSERT INTO shared.admin_notice (id, tenant_id, source_kind, source_key, delivery_settings, title, content, text_params, type, status,
                                 target_type, target_ids, published_at, remark, created_by, deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000131000001, 'vogo_test', 'announcement', '', '{}', '租户测试-全员公告：系统升级通知', '本周六 22:00-24:00 系统升级，期间可能无法访问。', '{}', 2, 1,
   'all', '[]', now() - interval '3 days', NULL, 9000000000106000001, NULL, NULL, NULL),
  (9000000000131000002, 'vogo_test', 'announcement', '', '{}', '租户测试-研发周会通知', '请研发中心同事周一 10:00 参加周会。', '{}', 1, 1,
   'users', '[9000000000106000001, 9000000000106000002, 9000000000106000003]', now() - interval '2 days', NULL, 9000000000106000001, NULL, NULL, NULL),
  (9000000000131000003, 'vogo_test', 'announcement', '', '{}', '租户测试-停用的通知', '停用（未发布），收件箱里看不到。', '{}', 1, 2,
   'all', '[]', NULL, '停用', 9000000000106000001, NULL, NULL, NULL),
  (9000000000131000004, 'vogo_test', 'announcement', '', '{}', '租户测试-已删除的通知', '在回收站里，收件记录一起删除。', '{}', 1, 1,
   'users', '[9000000000106000001, 9000000000106000002]', now() - interval '4 days', NULL, 9000000000106000001,
   9000000000106000001, now() - interval '1 day', 9000000000999000101),
  (9000000000131000005, 'vogo_test', 'announcement', '', '{}', '租户测试-' || repeat('题', 123), repeat('正文内容取得比较长。', 200), '{}', 2, 1,
   'users', '[9000000000106000001]', now() - interval '1 day', NULL, 9000000000106000001, NULL, NULL, NULL),
  -- 系统站内信：标题和正文存翻译编码，按查看人的语言显示
  (9000000000131000006, 'vogo_test', 'system', 'vt-test:password-reset:admin', '{}', 'inbox.password_reset_title', 'inbox.password_reset_content', '{}', 1, 1,
   'users', '[9000000000106000001]', now() - interval '5 hours', NULL, NULL, NULL, NULL, NULL),
  (9000000000131000007, 'vogo_test', 'task', 'vt-test:export-failed:1', '{}', 'export.inbox_failed_title', 'export.inbox_failed_content',
   '{"name": "用户导出", "reason": "导出失败，请稍后重试"}', 1, 1,
   'users', '[9000000000106000001]', now() - interval '4 hours', NULL, NULL, NULL, NULL, NULL);
INSERT INTO shared.admin_notice (id, tenant_id, source_kind, title, content, type, status, target_type, target_ids, published_at, remark, created_by)
SELECT 9000000000131000100 + g, 'vogo_test', 'announcement', '租户测试-批量通知' || lpad(g::text, 2, '0'), '翻页用的通知正文 ' || g, 1 + g % 2, 1,
       'users', '[9000000000106000001]', now() - interval '1 minute' * g, '翻页用', 9000000000106000001
  FROM generate_series(1, 25) g;

-- 收件记录：全员公告给所有启用、未删除的账号（部分已读）
INSERT INTO shared.admin_notice_recipient (id, tenant_id, notice_id, user_id, is_read, read_at, dismissed_at, created_at)
SELECT 9000000000132001000 + row_number() OVER (ORDER BY u.id), 'vogo_test', 9000000000131000001, u.id,
       u.id % 2 = 0, CASE WHEN u.id % 2 = 0 THEN now() - interval '1 day' END, NULL, now() - interval '3 days'
  FROM shared.admin_user u
 WHERE u.tenant_id = 'vogo_test' AND u.status = 1 AND u.deleted_at IS NULL;
INSERT INTO shared.admin_notice_recipient (id, tenant_id, notice_id, user_id, is_read, read_at, dismissed_at, created_at,
                                           deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000132002001, 'vogo_test', 9000000000131000002, 9000000000106000001, false, NULL, NULL, now() - interval '2 days', NULL, NULL, NULL),
  (9000000000132002002, 'vogo_test', 9000000000131000002, 9000000000106000002, true, now() - interval '1 day', NULL, now() - interval '2 days', NULL, NULL, NULL),
  (9000000000132002003, 'vogo_test', 9000000000131000002, 9000000000106000003, true, now() - interval '1 day', now() - interval '20 hours', now() - interval '2 days', NULL, NULL, NULL),
  (9000000000132004001, 'vogo_test', 9000000000131000004, 9000000000106000001, false, NULL, NULL, now() - interval '4 days',
   9000000000106000001, now() - interval '1 day', 9000000000999000101),
  (9000000000132004002, 'vogo_test', 9000000000131000004, 9000000000106000002, true, now() - interval '3 days', NULL, now() - interval '4 days',
   9000000000106000001, now() - interval '1 day', 9000000000999000101),
  (9000000000132005001, 'vogo_test', 9000000000131000005, 9000000000106000001, false, NULL, NULL, now() - interval '1 day', NULL, NULL, NULL),
  (9000000000132006001, 'vogo_test', 9000000000131000006, 9000000000106000001, false, NULL, NULL, now() - interval '5 hours', NULL, NULL, NULL),
  (9000000000132007001, 'vogo_test', 9000000000131000007, 9000000000106000001, true, now() - interval '3 hours', NULL, now() - interval '4 hours', NULL, NULL, NULL);
INSERT INTO shared.admin_notice_recipient (id, tenant_id, notice_id, user_id, is_read, read_at, created_at)
SELECT 9000000000132100000 + g, 'vogo_test', 9000000000131000100 + g, 9000000000106000001, g % 3 = 0,
       CASE WHEN g % 3 = 0 THEN now() END, now() - interval '1 minute' * g
  FROM generate_series(1, 25) g;

-- 4.7 通知模板（vogo_test）：变量写成 ${变量名}；渠道数组总以 inbox 开头
INSERT INTO shared.notification_message_template (id, tenant_id, code, name, title, content, channels, status, remark, created_by, updated_by)
VALUES
  (9000000000133000001, 'vogo_test', 'vt_meeting_notice', '租户测试-会议通知', '会议通知：${topic}', '${name} 您好，请于 ${time} 参加「${topic}」。', '["inbox", "email"]', 1,
   '带变量的模板', 9000000000106000001, 9000000000106000001),
  (9000000000133000002, 'vogo_test', 'vt_disabled_template', '租户测试-停用模板', '停用的模板', '停用后发布通知时不能选。', '["inbox"]', 2,
   '停用', 9000000000106000001, 9000000000106000001),
  (9000000000133000003, 'vogo_test', 'vt_' || repeat('t', 77), '租户测试-' || repeat('模', 95), '租户测试-' || repeat('题', 123), '编码、名称、标题都取满长度。',
   '["inbox", "email", "sms"]', 1, '', 9000000000106000001, 9000000000106000001);
INSERT INTO shared.notification_message_template (id, tenant_id, code, name, title, content, channels, status, remark, created_by, updated_by, updated_at)
SELECT 9000000000133000100 + g, 'vogo_test', 'vt_bulk_template_' || lpad(g::text, 2, '0'), '租户测试-批量模板' || lpad(g::text, 2, '0'),
       '批量模板标题 ' || g, '翻页用的模板正文 ' || g, '["inbox"]', 1, '翻页用', 9000000000106000001, 9000000000106000001,
       now() - interval '1 minute' * g
  FROM generate_series(1, 25) g;

-- 4.8 短信模板和发送日志（vogo_test）：模板变量写成 {{变量}}
INSERT INTO shared.sms_template (id, tenant_id, code, name, content, provider_template_id, signature, status, remark, created_by,
                                 deleted_by, deleted_at)
VALUES
  (9000000000136000001, 'vogo_test', 'vt_verify_code', '租户测试-验证码', '您的验证码是 {{code}}，{{minutes}} 分钟内有效。', 'SMS_000000001', '租户测试', 1,
   '启用的模板', 9000000000106000001, NULL, NULL),
  (9000000000136000002, 'vogo_test', 'vt_order_notice', '租户测试-订单通知（停用）', '您的订单 {{order_no}} 已发货。', 'SMS_000000002', '租户测试', 2,
   '停用', 9000000000106000001, NULL, NULL),
  (9000000000136000003, 'vogo_test', 'vt_deleted_sms', '租户测试-已删除模板', '已删除的模板内容。', 'SMS_000000003', '租户测试', 1,
   '在回收站里', 9000000000106000001, 9000000000106000001, now() - interval '1 day'),
  (9000000000136000004, 'vogo_test', 'vt_' || repeat('s', 61), '租户测试-' || repeat('短', 123), '服务商模板编号和签名留空，' || repeat('内容', 100), '', '', 1,
   '', 9000000000106000001, NULL, NULL);
INSERT INTO shared.sms_template (id, tenant_id, code, name, content, provider_template_id, signature, status, remark, created_by)
SELECT 9000000000136000100 + g, 'vogo_test', 'vt_bulk_sms_' || lpad(g::text, 2, '0'), '租户测试-批量短信模板' || lpad(g::text, 2, '0'),
       '翻页用的短信模板 {{name}}，序号 ' || g, 'SMS_1000000' || lpad(g::text, 2, '0'), '租户测试', 1, '翻页用', 9000000000106000001
  FROM generate_series(1, 25) g;

-- 发送日志只造终态：sent 已发送、failed 发送失败、unknown 结果未知；phone_hash 是占位摘要，按完整手机号查不到，按脱敏号查得到
INSERT INTO shared.sms_send_log (id, tenant_id, request_id, template_id, template_code, phone_masked, phone_hash, template_snapshot,
                                 variables, provider, provider_message_id, status, error, text_params, sent_at, finished_at, created_by, created_at)
SELECT 9000000000137000000 + g, 'vogo_test', 'vt-testdata-sms-' || lpad(g::text, 4, '0'), 9000000000136000001, 'vt_verify_code',
       '138****' || lpad(g::text, 4, '0'), encode(sha256(('vt-testdata-phone-' || g)::bytea), 'hex'),
       '您的验证码是 ' || lpad((g * 7919 % 1000000)::text, 6, '0') || '，5 分钟内有效。',
       jsonb_build_object('code', lpad((g * 7919 % 1000000)::text, 6, '0'), 'minutes', '5'),
       CASE WHEN g % 2 = 0 THEN 'aliyun' ELSE 'tencent' END,
       CASE WHEN st.status = 'sent' THEN 'vt-msg-' || g ELSE '' END,
       st.status,
       CASE st.status WHEN 'failed' THEN 'sms.provider_send_failed' WHEN 'unknown' THEN 'sms.send_result_unknown' ELSE '' END,
       CASE WHEN st.status = 'failed'
            THEN jsonb_build_object('provider', CASE WHEN g % 2 = 0 THEN '阿里云' ELSE '腾讯云' END, 'code', 'isv.BUSINESS_LIMIT_CONTROL')
            ELSE '{}'::jsonb END,
       CASE WHEN st.status = 'sent' THEN now() - interval '1 minute' * g END,
       now() - interval '1 minute' * g, 9000000000106000001, now() - interval '1 minute' * g - interval '2 seconds'
  FROM generate_series(1, 30) g
 CROSS JOIN LATERAL (SELECT CASE WHEN g % 5 = 0 THEN 'failed' WHEN g % 7 = 0 THEN 'unknown' ELSE 'sent' END AS status) st;

-- ----------------------------------------------------------------------------
-- 4.9 平台租户 default 的同类数据
-- ----------------------------------------------------------------------------
SET LOCAL app.tenant_id = 'default';

INSERT INTO shared.sys_dict_type (id, tenant_id, name, type, status, remark, is_builtin, created_by, deleted_by, deleted_at)
VALUES
  (9000000000121500001, 'default', '平台测试-可被租户覆盖的字典', 'vd_test_override', 1, '非 sys_ 编码：租户可以建同编码字典覆盖', false, 1, NULL, NULL),
  (9000000000121500002, 'default', '平台测试-平台专用字典', 'sys_vd_test_platform', 1, 'sys_ 编码：所有租户统一使用，租户只能查看', false, 1, NULL, NULL),
  (9000000000121500003, 'default', '平台测试-停用字典', 'vd_test_disabled', 2, '停用', false, 1, NULL, NULL),
  (9000000000121500004, 'default', '平台测试-已删除字典', 'vd_test_deleted', 1, '在回收站里', false, 1, 1, now() - interval '1 day');
INSERT INTO shared.sys_dict_data (id, tenant_id, dict_type, label, value, list_class, is_default, status, sort, remark, created_by,
                                  deleted_by, deleted_at, delete_parent_id)
VALUES
  (9000000000122500001, 'default', 'vd_test_override', '平台测试-平台选项一', 'platform_1', 'blue', true, 1, 1, NULL, 1, NULL, NULL, NULL),
  (9000000000122500002, 'default', 'vd_test_override', '平台测试-平台选项二', 'platform_2', 'green', false, 1, 2, NULL, 1, NULL, NULL, NULL),
  (9000000000122500003, 'default', 'sys_vd_test_platform', '平台测试-高', 'high', 'red', false, 1, 1, NULL, 1, NULL, NULL, NULL),
  (9000000000122500004, 'default', 'sys_vd_test_platform', '平台测试-低', 'low', 'default', true, 1, 2, NULL, 1, NULL, NULL, NULL),
  (9000000000122500005, 'default', 'vd_test_disabled', '平台测试-停用字典的项', '1', 'default', false, 1, 1, NULL, 1, NULL, NULL, NULL),
  (9000000000122500006, 'default', 'vd_test_deleted', '平台测试-随字典删除的项', '1', 'default', false, 1, 1, NULL, 1, 1, now() - interval '1 day', 9000000000121500004);

-- 平台只放变更记录，最后一条恢复默认，平台当前配置不变
INSERT INTO shared.sys_config_change (id, tenant_id, config_key, old_value, new_value, created_by, created_at)
VALUES
  (9000000000124500001, 'default', 'footer.icp', NULL, '平台测试-备案号', 1, now() - interval '3 days'),
  (9000000000124500002, 'default', 'footer.icp', '平台测试-备案号', '平台测试-新备案号', 9000000000106500001, now() - interval '2 days'),
  (9000000000124500003, 'default', 'footer.icp', '平台测试-新备案号', NULL, 1, now() - interval '1 day');

INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, ext, mime_type, driver, storage_config_id, path, status,
                                   created_by, created_at, deleted_by, deleted_at)
VALUES
  (9000000000125500001, 'default', '平台测试-运维手册.pdf', '', 102400, 'pdf', 'application/pdf', 'local', 1,
   '/vogo-testdata/upload/default/default/20261201/9000000000125500001.pdf', 1, 1, now() - interval '2 days', NULL, NULL),
  (9000000000125500002, 'default', '平台测试-巡检记录.xlsx', '', 20480, 'xlsx', 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', 'local', 1,
   '/vogo-testdata/upload/default/default/20261201/9000000000125500002.xlsx', 1, 9000000000106500001, now() - interval '2 days', NULL, NULL),
  (9000000000125500003, 'default', '平台测试-客服话术.docx', '', 30720, 'docx', 'application/vnd.openxmlformats-officedocument.wordprocessingml.document', 'local', 1,
   '/vogo-testdata/upload/default/default/20261201/9000000000125500003.docx', 1, 9000000000106500003, now() - interval '2 days', NULL, NULL),
  (9000000000125500004, 'default', '平台测试-已删除文件.png', '', 2048, 'png', 'image/png', 'local', 1,
   '/vogo-testdata/upload/default/default/20261201/9000000000125500004.png', 1, 1, now() - interval '3 days', 1, now() - interval '1 day'),
  (9000000000125500034, 'default', '操作日志_20261201.csv', '', 4096, 'csv', 'text/csv', 'local', 1,
   '/vogo-testdata/upload/default/default/20261201/9000000000125500034.csv', 1, 1, now() - interval '1 day', 0, NULL),
  (9000000000125500041, 'default', '平台测试-内置背景一.jpg', '', 307200, 'jpg', 'image/jpeg', 'local', 1,
   '/vogo-testdata/upload/default/default/20261201/9000000000125500041.jpg', 1, 1, now() - interval '5 days', NULL, NULL),
  (9000000000125500042, 'default', '平台测试-内置背景二.jpg', '', 307201, 'jpg', 'image/jpeg', 'local', 1,
   '/vogo-testdata/upload/default/default/20261201/9000000000125500042.jpg', 1, 1, now() - interval '5 days', NULL, NULL),
  (9000000000125500043, 'default', '平台测试-停用背景.jpg', '', 307202, 'jpg', 'image/jpeg', 'local', 1,
   '/vogo-testdata/upload/default/default/20261201/9000000000125500043.jpg', 1, 1, now() - interval '5 days', NULL, NULL);
INSERT INTO shared.sys_attachment_delete_queue (id, tenant_id, attachment_id, driver, path, url, status, error, text_params,
                                                retry_count, created_at, queued_at, processed_at, purge_requested)
SELECT 9000000000126000000 + (a.id - 9000000000125000000), 'default', a.id, 'local', a.path,
       jsonb_build_object('v', 1, 'driver', 'local', 'path', a.path, 'localRoot', '/vogo-testdata/upload/default', 'credentialRef', 'storage:1')::text,
       'done', '', '{}'::jsonb, 0, a.created_at, a.created_at, a.created_at, false
  FROM shared.sys_attachment a
 WHERE a.tenant_id = 'default' AND a.id BETWEEN 9000000000125500000 AND 9000000000125999999;
INSERT INTO shared.sys_attachment_delete_queue (id, tenant_id, attachment_id, driver, path, url, status, error, text_params,
                                                retry_count, created_at, queued_at, processed_at, purge_requested)
VALUES
  (9000000000126500901, 'default', 0, 'local', '/vogo-testdata/upload/default/default/20261130/9000000000126500901.zip',
   '{"v": 1, "path": "/vogo-testdata/upload/default/default/20261130/9000000000126500901.zip", "driver": "local", "localRoot": "/vogo-testdata/upload/default", "credentialRef": "storage:1"}',
   'failed', 'attachment.delete_queue_failed', '{}'::jsonb, 5, now() - interval '2 days', now() - interval '2 days', now() - interval '1 day', false);

INSERT INTO shared.sys_export_task (id, tenant_id, export_type, query, status, progress, row_count, file_name, attachment_id, error,
                                    text_params, expires_at, started_at, finished_at, queued_at, created_by, updated_by, created_at)
VALUES
  (9000000000129500001, 'default', 'oper_log', '{"actorUserId": 1, "actorSessionVersion": 1, "filters": {}}', 'succeeded', 100, 56,
   '操作日志_20261201.csv', 9000000000125500034, '', '{}', now() + interval '6 days', now() - interval '1 day', now() - interval '1 day',
   now() - interval '1 day', 1, 1, now() - interval '1 day'),
  (9000000000129500002, 'default', 'user', '{"actorUserId": 1, "actorSessionVersion": 1, "filters": {}}', 'failed', 0, 0,
   '', 0, 'export.failed_retry_later', '{}', NULL, now() - interval '20 hours', now() - interval '20 hours', now() - interval '20 hours', 1, 1, now() - interval '20 hours'),
  (9000000000129500003, 'default', 'login_log', '{"actorUserId": 1, "actorSessionVersion": 1, "filters": {}}', 'expired', 0, 10,
   '', 0, '', '{}', now() - interval '1 day', now() - interval '9 days', now() - interval '9 days', now() - interval '9 days', 1, 1, now() - interval '9 days');

-- 平台租户的图库图片是平台内置图片，所有租户只读可用
INSERT INTO shared.sys_gallery_image (id, tenant_id, name, attachment_id, status, sort, created_by, updated_by)
VALUES
  (9000000000130500001, 'default', '平台测试-内置背景一', 9000000000125500041, 1, 101, 1, 1),
  (9000000000130500002, 'default', '平台测试-内置背景二', 9000000000125500042, 1, 102, 1, 1),
  (9000000000130500003, 'default', '平台测试-停用背景', 9000000000125500043, 2, 103, 1, 1);

INSERT INTO shared.admin_notice (id, tenant_id, source_kind, source_key, delivery_settings, title, content, text_params, type, status,
                                 target_type, target_ids, published_at, remark, created_by, deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000131500001, 'default', 'announcement', '', '{}', '平台测试-平台全员公告', '平台运维窗口：每月第一个周日凌晨。', '{}', 2, 1,
   'all', '[]', now() - interval '2 days', NULL, 1, NULL, NULL, NULL),
  (9000000000131500002, 'default', 'announcement', '', '{}', '平台测试-停用的通知', '停用（未发布）。', '{}', 1, 2,
   'all', '[]', NULL, '停用', 1, NULL, NULL, NULL),
  (9000000000131500003, 'default', 'announcement', '', '{}', '平台测试-已删除的通知', '在回收站里。', '{}', 1, 1,
   'users', '[1]', now() - interval '3 days', NULL, 1, 1, now() - interval '1 day', 9000000000999500101);
INSERT INTO shared.admin_notice_recipient (id, tenant_id, notice_id, user_id, is_read, read_at, created_at)
SELECT 9000000000132501000 + row_number() OVER (ORDER BY u.id), 'default', 9000000000131500001, u.id,
       false, NULL, now() - interval '2 days'
  FROM shared.admin_user u
 WHERE u.tenant_id = 'default' AND u.status = 1 AND u.deleted_at IS NULL;
INSERT INTO shared.admin_notice_recipient (id, tenant_id, notice_id, user_id, is_read, created_at, deleted_by, deleted_at, delete_batch_id)
VALUES (9000000000132503001, 'default', 9000000000131500003, 1, false, now() - interval '3 days', 1, now() - interval '1 day', 9000000000999500101);

INSERT INTO shared.notification_message_template (id, tenant_id, code, name, title, content, channels, status, remark, created_by, updated_by)
VALUES
  (9000000000133500001, 'default', 'vd_maintenance_notice', '平台测试-维护通知', '平台维护：${window}', '各位好，平台将于 ${window} 维护。', '["inbox", "email"]', 1, '', 1, 1),
  (9000000000133500002, 'default', 'vd_disabled_template', '平台测试-停用模板', '停用的模板', '停用。', '["inbox"]', 2, '停用', 1, 1);

INSERT INTO shared.sms_template (id, tenant_id, code, name, content, provider_template_id, signature, status, remark, created_by)
VALUES
  (9000000000136500001, 'default', 'vd_ops_alert', '平台测试-运维告警', '平台告警：{{summary}}', 'SMS_900000001', '平台测试', 1, '', 1),
  (9000000000136500002, 'default', 'vd_disabled_sms', '平台测试-停用模板', '停用的短信模板。', 'SMS_900000002', '平台测试', 2, '停用', 1);
INSERT INTO shared.sms_send_log (id, tenant_id, request_id, template_id, template_code, phone_masked, phone_hash, template_snapshot,
                                 variables, provider, provider_message_id, status, error, text_params, sent_at, finished_at, created_by, created_at)
VALUES
  (9000000000137500001, 'default', 'vd-testdata-sms-0001', 9000000000136500001, 'vd_ops_alert', '137****0001', encode(sha256('vd-testdata-phone-1'::bytea), 'hex'),
   '平台告警：数据库连接数过高', '{"summary": "数据库连接数过高"}', 'aliyun', 'vd-msg-1', 'sent', '', '{}', now() - interval '1 hour', now() - interval '1 hour', 1, now() - interval '1 hour'),
  (9000000000137500002, 'default', 'vd-testdata-sms-0002', 9000000000136500001, 'vd_ops_alert', '137****0002', encode(sha256('vd-testdata-phone-2'::bytea), 'hex'),
   '平台告警：磁盘使用率超过 90%', '{"summary": "磁盘使用率超过 90%"}', 'tencent', '', 'failed', 'sms.provider_send_failed',
   '{"provider": "腾讯云", "code": "LimitExceeded"}', NULL, now() - interval '2 hours', 1, now() - interval '2 hours'),
  (9000000000137500003, 'default', 'vd-testdata-sms-0003', 9000000000136500001, 'vd_ops_alert', '137****0003', encode(sha256('vd-testdata-phone-3'::bytea), 'hex'),
   '平台告警：Redis 不可用', '{"summary": "Redis 不可用"}', 'aliyun', '', 'unknown', 'sms.send_result_unknown', '{}', NULL, now() - interval '3 hours', 1, now() - interval '3 hours');

-- ----------------------------------------------------------------------------
-- 5. 会员管理、会员认证、内容管理
--    页面：会员管理（会员列表、会员等级、积分流水、登录日志、会员分组、资金流水、签到记录、会员通知、会员菜单）、
--          登录配置（短信登录、认证健康检查里的失败撤销）、内容管理（文章、文档及文档分类、官网设置）。
--
--    场景清单：
--      会员等级  正常三档（普通/白银/黄金）、停用、已删除（回收站）、名称满 100 字 + 编码满 64 字、25 个批量等级（翻页）
--      会员分组  正常两个、停用、已删除（回收站，删除前已无会员和菜单授权）、名称满 100 字 + 编码满 64 字、25 个批量分组
--      会员菜单  两级菜单、外链（https）、停用、已删除（回收站，分组授权随菜单同批次删除）、名称满 100 字、
--                没有分组授权的公开菜单；分组授权：VIP 分组 3 个菜单、新用户分组 1 个
--      会员      VIP、新会员、停用、后台删除（回收站）、本人注销（deleted_by 为空，可由本人登录恢复）、
--                已清除个人数据（anonymized_at，账号名改成 deleted_用户ID，密码清空、不能本地登录）、名称满 100 字且可选项全空、
--                只能短信登录（local_login_enabled=false，没有密码）、前台注册（created_by 为空，带协议版本）、
--                邮箱已验证、下次登录改密；30 个批量会员（翻页）。创建人分别是研发中心、后端组、前端组、市场部的测试账号和 admin，
--                用来验证会员列表及积分/资金/签到/登录日志按「会员创建人」的数据范围过滤（applyMemberRowScope）
--      积分流水  管理员调整（加、减，带 request_id）、签到奖励、清除个人数据清零（data_cleared），批量会员各一条签到奖励
--      资金流水  充值（credit）、消费（debit），批量会员各一条充值；流水的前后余额与会员余额一致
--      签到记录  VIP 会员最近三天、批量会员各一天（与积分流水对应）
--      登录日志  密码登录成功（带归属地、设备标识）、短信登录成功、第三方登录成功、密码错误、账号不存在（member_id 为空）、
--                待二次验证、二次验证码错误；30 条批量会员登录记录
--      会员通知  已发布给全部会员（部分已读）、未发布草稿（按分组）、已发布给指定会员、系统安全提醒（source_kind=system，
--                标题正文存翻译编码）、已删除（回收站，收件记录同批次删除）、标题满 200 字、25 条批量通知（收件箱翻页）
--      会员认证  短信登录配置（已保存但未启用，sys_config 键 member.smsLogin）、一条失败的上游撤销任务
--                （认证健康检查页显示，点重试后因密文为空直接回到失败，不会对外请求）
--      文档分类  两级分类、停用分类、已删除分类（回收站，分类下没有未删除的文档）、名称满 100 字 + 别名满 120 字
--      文档      已发布（含两级分类下）、草稿、已下线、已删除（回收站）、停用分类下的已发布文档
--      文章      已发布、草稿、已下线、已删除（回收站）、标题/别名/摘要/SEO 取满列宽、可选项全空、带外链封面；
--                30 篇批量文章，创建人轮流是不同部门的测试账号（文章按创建人做数据范围）
--      官网设置  测试租户自己的模板（gradient）、首页 SEO、首页大图（hero）启用、行动号召（cta）停用；
--                平台租户的官网设置已有初始化种子，不再改动
--      平台租户 default 各放一份能区分的数据：1 个等级、1 个分组、2 个会员菜单、3 个会员（正常/停用/已删除）、
--      积分/资金/签到/登录日志各几条、1 条已发布通知、1 个文档分类、2 篇文章、1 篇文档、短信登录配置
--
--    固定编号（测试租户 vogo_test / 平台租户 default）：
--      201 会员        000001 vt_member_vip / 000002 vt_member_new / 000003 vt_member_disabled / 000004 vt_member_deleted /
--                      000005 vt_member_self_deleted / 000006 已清除个人数据 / 000007 名称满 100 字 / 000008 vt_member_sms_only /
--                      000009 vt_member_portal / 000010 vt_member_market / 000011 vt_member_frontend / 000012 vt_member_force_change /
--                      000101-000130 vt_member_001..030；default 500001 vd_member_vip / 500002 vd_member_disabled / 500003 vd_member_deleted
--      202 会员等级    000001 普通 / 000002 白银 / 000003 黄金 / 000004 停用 / 000005 已删除 / 000006 边界 / 000101-000125 批量；
--                      default 500001 平台测试-钻石会员（另有初始化种子 610001 普通会员）
--      203 会员分组    000001 VIP / 000002 新用户 / 000003 停用 / 000004 已删除 / 000005 边界 / 000101-000125 批量；default 500001
--      204 会员菜单    000001 会员中心 / 000002 我的订单 / 000003 帮助中心外链 / 000004 停用 / 000005 已删除 / 000006 边界 / 000007 公开菜单；
--                      default 500001-500002
--      231 文档分类    000001 快速开始 / 000002 安装部署 / 000003 常见问题 / 000004 停用 / 000005 已删除 / 000006 边界；default 500001
--      232 文章和文档  000001-000006 文章 / 000011-000015 文档 / 000101-000130 批量文章；default 500001-500003
--      123 系统配置    001001-001005（官网设置、短信登录）；default 501001（短信登录）
--      999 删除批次    000201 已删除会员菜单 / 000202 已删除会员通知
--
--    没有造的表和原因：
--      tenant_member_oauth_provider（第三方登录配置）：credentials_cipher 是绑定租户和记录的信封密文，配置页编辑、登录时都要解密，
--        SQL 造不出合法密文；请在后台「会员管理 → 登录配置」里手工添加。
--      tenant_member_identity（第三方身份绑定）：依附第三方登录配置（last_provider_id），且 credential_cipher 是密文；没有配置就不造。
--      tenant_member_phone_identity、tenant_member_sms_challenge：phone_cipher 是信封密文。短信登录要在后台启用并实际收发验证码测试。
--      tenant_member_oauth_flow：private_cipher 是密文，而且是几分钟有效的授权中间状态，没有后台页面。
--      tenant_member_qr_session、tenant_member_operation_grant：几分钟有效的一次性登录/改凭据凭证，没有后台页面，过期即被清理。
--      tenant_member_identity_event：会员认证审计，只供内部去重和水位判断，后台没有列表页面。
--      public.platform_member_oauth_app、platform_member_oauth_app_tenant、platform_member_oauth_grant（平台托管应用）：
--        平台应用列表逐条解密 credentials_cipher，一条造不出的密文会让整个列表报错；授权和共享授权都依附应用。
--      会员二次验证（mfa_secret 是信封密文）、会员头像（avatar_attachment_id 要指向真实的已上传附件，文件造不出）。
-- ----------------------------------------------------------------------------

SET LOCAL app.tenant_id = 'vogo_test';

-- 5.1 会员等级（vogo_test）
INSERT INTO shared.tenant_member_level (id, tenant_id, name, code, points_min, discount, status, remark, created_by, deleted_by, deleted_at)
VALUES
  (9000000000202000001, 'vogo_test', '租户测试-普通会员', 'vt_level_normal', 0, 1.00, 1, '注册即是', 9000000000106000001, NULL, NULL),
  (9000000000202000002, 'vogo_test', '租户测试-白银会员', 'vt_level_silver', 1000, 0.95, 1, '', 9000000000106000001, NULL, NULL),
  (9000000000202000003, 'vogo_test', '租户测试-黄金会员', 'vt_level_gold', 5000, 0.90, 1, '', 9000000000106000001, NULL, NULL),
  (9000000000202000004, 'vogo_test', '租户测试-停用等级', 'vt_level_disabled', 10000, 0.85, 2, '停用', 9000000000106000001, NULL, NULL),
  (9000000000202000005, 'vogo_test', '租户测试-已删除等级', 'vt_level_deleted', 20000, 0.80, 1, '在回收站里', 9000000000106000001,
   9000000000106000001, now() - interval '1 day'),
  (9000000000202000006, 'vogo_test', '租户测试-' || repeat('级', 95), 'vt_' || repeat('l', 61), 0, 0.00, 1, '', 9000000000106000001, NULL, NULL);
INSERT INTO shared.tenant_member_level (id, tenant_id, name, code, points_min, discount, status, remark, created_by)
SELECT 9000000000202000100 + g, 'vogo_test', '租户测试-批量等级' || lpad(g::text, 2, '0'), 'vt_level_bulk_' || lpad(g::text, 2, '0'),
       100000 + g * 1000, 0.99, 1, '翻页用', 9000000000106000001
  FROM generate_series(1, 25) g;

-- 5.2 会员分组（vogo_test）：已删除分组删除前已没有会员和菜单授权（GroupDelete 的前置条件）
INSERT INTO shared.tenant_member_group (id, tenant_id, name, code, status, sort, remark, created_by, deleted_by, deleted_at)
VALUES
  (9000000000203000001, 'vogo_test', '租户测试-VIP分组', 'vt_group_vip', 1, 1, '可见会员中心、订单和帮助菜单', 9000000000106000001, NULL, NULL),
  (9000000000203000002, 'vogo_test', '租户测试-新用户分组', 'vt_group_new', 1, 2, '', 9000000000106000001, NULL, NULL),
  (9000000000203000003, 'vogo_test', '租户测试-停用分组', 'vt_group_disabled', 2, 3, '停用', 9000000000106000001, NULL, NULL),
  (9000000000203000004, 'vogo_test', '租户测试-已删除分组', 'vt_group_deleted', 1, 4, '在回收站里', 9000000000106000001,
   9000000000106000001, now() - interval '1 day'),
  (9000000000203000005, 'vogo_test', '租户测试-' || repeat('组', 95), 'vt_' || repeat('g', 61), 1, 5, '', 9000000000106000001, NULL, NULL);
INSERT INTO shared.tenant_member_group (id, tenant_id, name, code, status, sort, remark, created_by)
SELECT 9000000000203000100 + g, 'vogo_test', '租户测试-批量分组' || lpad(g::text, 2, '0'), 'vt_group_bulk_' || lpad(g::text, 2, '0'),
       1, 100 + g, '翻页用', 9000000000106000001
  FROM generate_series(1, 25) g;

-- 5.3 会员菜单（vogo_test）：站内路径以 / 开头；外链只允许 https
INSERT INTO shared.tenant_member_menu (id, tenant_id, pid, name, path, icon, menu_type, external, status, sort, remark, created_by,
                                       deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000204000001, 'vogo_test', 0, '租户测试-会员中心', '/member/center', 'lucide:user', 'menu', false, 1, 1, '', 9000000000106000001, NULL, NULL, NULL),
  (9000000000204000002, 'vogo_test', 9000000000204000001, '租户测试-我的订单', '/member/orders', 'lucide:receipt', 'menu', false, 1, 1, '二级菜单', 9000000000106000001, NULL, NULL, NULL),
  (9000000000204000003, 'vogo_test', 0, '租户测试-帮助中心', 'https://example.com/help', 'lucide:life-buoy', 'link', true, 1, 2, '外链', 9000000000106000001, NULL, NULL, NULL),
  (9000000000204000004, 'vogo_test', 0, '租户测试-停用菜单', '/member/disabled', '', 'menu', false, 2, 3, '停用', 9000000000106000001, NULL, NULL, NULL),
  (9000000000204000005, 'vogo_test', 0, '租户测试-已删除菜单', '/member/deleted', '', 'menu', false, 1, 4, '在回收站里，分组授权一起删除', 9000000000106000001,
   9000000000106000001, now() - interval '1 day', 9000000000999000201),
  (9000000000204000006, 'vogo_test', 0, '租户测试-' || repeat('菜', 95), '/member/boundary', '', 'menu', false, 1, 5, '', 9000000000106000001, NULL, NULL, NULL),
  (9000000000204000007, 'vogo_test', 0, '租户测试-公开菜单', '/member/public', 'lucide:globe', 'menu', false, 1, 6, '没有分组授权，所有会员可见', 9000000000106000001, NULL, NULL, NULL);

INSERT INTO shared.tenant_member_group_menu (id, tenant_id, group_id, menu_id, deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000205000001, 'vogo_test', 9000000000203000001, 9000000000204000001, NULL, NULL, NULL),
  (9000000000205000002, 'vogo_test', 9000000000203000001, 9000000000204000002, NULL, NULL, NULL),
  (9000000000205000003, 'vogo_test', 9000000000203000001, 9000000000204000003, NULL, NULL, NULL),
  (9000000000205000004, 'vogo_test', 9000000000203000002, 9000000000204000001, NULL, NULL, NULL),
  (9000000000205000005, 'vogo_test', 9000000000203000001, 9000000000204000005, 9000000000106000001, now() - interval '1 day', 9000000000999000201);

-- 5.4 会员（vogo_test）：user_id 是 10 位小写字母加数字（同时含字母和数字），账号名、手机号在租户内唯一（含已删除的会员）。
--     余额单位是分；积分和余额与下面的流水一致。
INSERT INTO shared.tenant_member (id, tenant_id, user_id, username, phone, email, password, nickname, real_name, gender, birthday,
                                  level_id, group_id, points, balance, status, register_at, register_ip, last_login_at, remark,
                                  created_by, deleted_by, deleted_at, local_login_enabled, terms_version, privacy_version,
                                  legal_accepted_at, email_verified_at, anonymized_at)
VALUES
  (9000000000201000001, 'vogo_test', 'vt00000001', 'vt_member_vip', '13600000001', 'vt_member_vip@example.com', current_setting('vogo_testdata.user_password_hash'),
   '租户测试-VIP会员', '张三', 1, '1990-05-20', 9000000000202000003, 9000000000203000001, 6200, 158800, 1,
   now() - interval '200 days', '203.0.113.11', now() - interval '2 hours', '邮箱已验证；研发负责人创建',
   9000000000106000002, NULL, NULL, true, '', '', NULL, now() - interval '100 days', NULL),
  (9000000000201000002, 'vogo_test', 'vt00000002', 'vt_member_new', '13600000002', 'vt_member_new@example.com', current_setting('vogo_testdata.user_password_hash'),
   '租户测试-新会员', '李四', 2, '1998-11-02', 9000000000202000001, 9000000000203000002, 20, 0, 1,
   now() - interval '3 days', '203.0.113.12', NULL, '后端组创建',
   9000000000106000003, NULL, NULL, true, '', '', NULL, NULL, NULL),
  (9000000000201000003, 'vogo_test', 'vt00000003', 'vt_member_disabled', '13600000003', 'vt_member_disabled@example.com', current_setting('vogo_testdata.user_password_hash'),
   '租户测试-停用会员', '王五', 1, NULL, 9000000000202000001, NULL, 0, 0, 2,
   now() - interval '60 days', '203.0.113.13', now() - interval '30 days', '停用，不能登录；市场部创建',
   9000000000106000005, NULL, NULL, true, '', '', NULL, NULL, NULL),
  (9000000000201000004, 'vogo_test', 'vt00000004', 'vt_member_deleted', '13600000004', 'vt_member_deleted@example.com', current_setting('vogo_testdata.user_password_hash'),
   '租户测试-后台删除', '赵六', 0, NULL, 9000000000202000001, NULL, 0, 0, 1,
   now() - interval '90 days', '203.0.113.14', NULL, '管理员删除，在回收站里，只能后台恢复',
   9000000000106000001, 9000000000106000001, now() - interval '2 days', true, '', '', NULL, NULL, NULL),
  (9000000000201000005, 'vogo_test', 'vt00000005', 'vt_member_self_deleted', '13600000005', '', current_setting('vogo_testdata.user_password_hash'),
   '租户测试-本人注销', '', 0, NULL, NULL, NULL, 0, 0, 1,
   now() - interval '120 days', '203.0.113.15', now() - interval '10 days', '本人注销（删除人为空），本人用原登录方式可恢复',
   NULL, NULL, now() - interval '5 days', true, '1970-01-01T00:00:00Z', '1970-01-01T00:00:00Z', now() - interval '120 days', NULL, NULL),
  (9000000000201000006, 'vogo_test', 'vt00000006', 'deleted_vt00000006', '', '', NULL,
   '', '', 0, NULL, NULL, NULL, 0, 0, 1,
   now() - interval '800 days', '', NULL, '',
   9000000000106000001, 9000000000106000001, now() - interval '400 days', false, '', '', NULL, NULL, now() - interval '30 days'),
  (9000000000201000007, 'vogo_test', 'vt00000007', 'vt_boundary_' || repeat('m', 88), '', '', current_setting('vogo_testdata.user_password_hash'),
   '租户测试-' || repeat('昵', 95), '租户测试-' || repeat('姓', 95), 0, NULL, NULL, NULL, 0, 0, 1,
   now() - interval '1 day', '', NULL, '',
   9000000000106000001, NULL, NULL, true, '', '', NULL, NULL, NULL),
  (9000000000201000008, 'vogo_test', 'vt00000008', 'vt_member_sms_only', '13600000008', '', NULL,
   '租户测试-只能短信登录', '', 0, NULL, 9000000000202000001, NULL, 0, 0, 1,
   now() - interval '15 days', '203.0.113.18', NULL, '没有本地密码（短信或第三方注册的会员）',
   NULL, NULL, NULL, false, '1970-01-01T00:00:00Z', '1970-01-01T00:00:00Z', now() - interval '15 days', NULL, NULL),
  (9000000000201000009, 'vogo_test', 'vt00000009', 'vt_member_portal', '13600000009', 'vt_member_portal@example.com', current_setting('vogo_testdata.user_password_hash'),
   '租户测试-前台注册', '', 0, NULL, 9000000000202000001, NULL, 0, 0, 1,
   now() - interval '7 days', '198.51.100.9', now() - interval '1 day', '',
   NULL, NULL, NULL, true, '1970-01-01T00:00:00Z', '1970-01-01T00:00:00Z', now() - interval '7 days', NULL, NULL),
  (9000000000201000010, 'vogo_test', 'vt00000010', 'vt_member_market', '13600000010', 'vt_member_market@example.com', current_setting('vogo_testdata.user_password_hash'),
   '租户测试-市场部会员', '孙七', 2, '1985-01-01', 9000000000202000002, 9000000000203000002, 0, 0, 1,
   now() - interval '40 days', '203.0.113.20', NULL, '市场部创建',
   9000000000106000005, NULL, NULL, true, '', '', NULL, NULL, NULL),
  (9000000000201000011, 'vogo_test', 'vt00000011', 'vt_member_frontend', '13600000011', 'vt_member_frontend@example.com', current_setting('vogo_testdata.user_password_hash'),
   '租户测试-前端组会员', '周八', 1, NULL, 9000000000202000001, NULL, 0, 0, 1,
   now() - interval '20 days', '203.0.113.21', NULL, '前端组创建',
   9000000000106000004, NULL, NULL, true, '', '', NULL, NULL, NULL);
-- 本地密码会员，单独设置可取消的改密要求，保留会员巡检账号的正常登录流程。
INSERT INTO shared.tenant_member (id, tenant_id, user_id, username, password, nickname, level_id, status, register_at, remark,
                                  created_by, updated_by, password_change_request_id)
VALUES (9000000000201000012, 'vogo_test', 'vt00000012', 'vt_member_force_change', current_setting('vogo_testdata.user_password_hash'),
        '租户测试-下次登录改密', 9000000000202000001, 1, now() - interval '10 days', '管理员已要求下次登录改密',
        9000000000106000001, 9000000000106000001, 9000000000998000002);
-- 批量会员：创建人轮流是研发中心、后端组、前端组、市场部的测试账号；各有 1 积分（签到）和 10.00 元余额（充值）
INSERT INTO shared.tenant_member (id, tenant_id, user_id, username, phone, email, password, nickname, gender, level_id, group_id,
                                  points, balance, status, register_at, register_ip, remark, created_by)
SELECT 9000000000201000100 + g, 'vogo_test', 'vt' || lpad((100 + g)::text, 8, '0'), 'vt_member_' || lpad(g::text, 3, '0'),
       '1361000' || lpad(g::text, 4, '0'), 'vt_member_' || lpad(g::text, 3, '0') || '@example.com',
       current_setting('vogo_testdata.user_password_hash'), '租户测试-批量会员' || lpad(g::text, 3, '0'), g % 3,
       CASE WHEN g % 2 = 0 THEN 9000000000202000001 ELSE 9000000000202000002 END,
       CASE g % 3 WHEN 0 THEN 9000000000203000001 WHEN 1 THEN 9000000000203000002 END,
       1, 1000, 1, now() - (g || ' days')::interval, '203.0.113.' || (100 + g), '翻页用',
       9000000000106000002 + (g % 4)
  FROM generate_series(1, 30) g;

-- 5.5 积分流水（vogo_test）：管理员调整必须带 request_id（16-64 位字母数字、下划线、短横线）
INSERT INTO shared.tenant_member_points_log (id, tenant_id, member_id, change_type, points, balance, reason, created_by, request_id, created_at)
VALUES
  (9000000000206000001, 'vogo_test', 9000000000201000001, 'adjust', 6197, 6197, '租户测试-历史积分迁移', 9000000000106000002, 'vt-points-adjust-0001', now() - interval '10 days'),
  (9000000000206000002, 'vogo_test', 9000000000201000001, 'checkin', 1, 6198, 'member.points_reason_checkin', NULL, NULL, now() - interval '3 days'),
  (9000000000206000003, 'vogo_test', 9000000000201000001, 'checkin', 1, 6199, 'member.points_reason_checkin', NULL, NULL, now() - interval '2 days'),
  (9000000000206000004, 'vogo_test', 9000000000201000001, 'checkin', 1, 6200, 'member.points_reason_checkin', NULL, NULL, now() - interval '1 day'),
  (9000000000206000005, 'vogo_test', 9000000000201000002, 'adjust', 30, 30, '租户测试-新人礼', 9000000000106000003, 'vt-points-adjust-0002', now() - interval '3 days'),
  (9000000000206000006, 'vogo_test', 9000000000201000002, 'adjust', -10, 20, '租户测试-兑换扣减', 9000000000106000003, 'vt-points-adjust-0003', now() - interval '2 days'),
  (9000000000206000007, 'vogo_test', 9000000000201000006, 'adjust', 500, 500, '租户测试-活动奖励', 9000000000106000001, 'vt-points-adjust-0004', now() - interval '500 days'),
  (9000000000206000008, 'vogo_test', 9000000000201000006, 'data_cleared', -500, 0, 'member.points_reason_data_cleared', NULL, NULL, now() - interval '30 days');
INSERT INTO shared.tenant_member_points_log (id, tenant_id, member_id, change_type, points, balance, reason, created_at)
SELECT 9000000000206000100 + g, 'vogo_test', 9000000000201000100 + g, 'checkin', 1, 1, 'member.points_reason_checkin',
       date_trunc('day', now()) - (g || ' days')::interval + interval '9 hours'
  FROM generate_series(1, 30) g;

-- 5.6 资金流水（vogo_test）：biz_no 在租户内唯一
INSERT INTO shared.tenant_member_balance_log (id, tenant_id, member_id, change_type, amount, before_balance, after_balance, biz_no, reason, created_by, created_at)
VALUES
  (9000000000207000001, 'vogo_test', 9000000000201000001, 'credit', 200000, 0, 200000, 'vt-recharge-0001', '租户测试-线下充值', 9000000000106000002, now() - interval '30 days'),
  (9000000000207000002, 'vogo_test', 9000000000201000001, 'debit', -41200, 200000, 158800, 'vt-order-0001', '租户测试-订单消费', 9000000000106000002, now() - interval '5 days');
INSERT INTO shared.tenant_member_balance_log (id, tenant_id, member_id, change_type, amount, before_balance, after_balance, biz_no, reason, created_by, created_at)
SELECT 9000000000207000100 + g, 'vogo_test', 9000000000201000100 + g, 'credit', 1000, 0, 1000, 'vt-recharge-bulk-' || lpad(g::text, 3, '0'),
       '租户测试-批量充值', 9000000000106000002 + (g % 4), now() - (g || ' days')::interval
  FROM generate_series(1, 30) g;

-- 5.7 签到记录（vogo_test）：与积分流水里的签到奖励一一对应
INSERT INTO shared.tenant_member_checkin (id, tenant_id, member_id, checkin_date, reward_points, created_at)
VALUES
  (9000000000208000001, 'vogo_test', 9000000000201000001, current_date - 3, 1, now() - interval '3 days'),
  (9000000000208000002, 'vogo_test', 9000000000201000001, current_date - 2, 1, now() - interval '2 days'),
  (9000000000208000003, 'vogo_test', 9000000000201000001, current_date - 1, 1, now() - interval '1 day');
INSERT INTO shared.tenant_member_checkin (id, tenant_id, member_id, checkin_date, reward_points, created_at)
SELECT 9000000000208000100 + g, 'vogo_test', 9000000000201000100 + g, current_date - g, 1,
       date_trunc('day', now()) - (g || ' days')::interval + interval '9 hours'
  FROM generate_series(1, 30) g;

-- 5.8 登录日志（vogo_test）：说明存翻译编码；设备标识只在登录成功时写
INSERT INTO shared.tenant_member_login_log (id, tenant_id, member_id, username, ip, user_agent, success, message, created_at, location, device_hash)
VALUES
  (9000000000209000001, 'vogo_test', 9000000000201000001, 'vt_member_vip', '203.0.113.11', 'Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/537.36 Chrome/120.0 Safari/537.36',
   true, 'member.login_succeeded', now() - interval '2 hours', '中国 广东 深圳', encode(sha256(convert_to('vt-device-vip', 'UTF8')), 'hex')),
  (9000000000209000002, 'vogo_test', 9000000000201000001, 'vt_member_vip', '203.0.113.11', 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile/15E148',
   true, 'member.login_succeeded_sms', now() - interval '1 day', '中国 广东 深圳', encode(sha256(convert_to('vt-device-vip-phone', 'UTF8')), 'hex')),
  (9000000000209000003, 'vogo_test', 9000000000201000009, 'vt_member_portal', '198.51.100.9', 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Firefox/121.0',
   true, 'member.login_succeeded_social', now() - interval '1 day', '美国', encode(sha256(convert_to('vt-device-portal', 'UTF8')), 'hex')),
  (9000000000209000004, 'vogo_test', 9000000000201000002, 'vt_member_new', '203.0.113.12', 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0',
   false, 'member.login_failed', now() - interval '6 hours', '中国 北京', ''),
  (9000000000209000005, 'vogo_test', NULL, 'vt_nobody', '192.0.2.200', 'curl/8.4.0',
   false, 'member.not_found', now() - interval '5 hours', '', ''),
  (9000000000209000006, 'vogo_test', 9000000000201000001, 'vt_member_vip', '10.0.0.8', 'Mozilla/5.0 (Macintosh) Safari/605.1.15',
   false, 'member.login_mfa_pending', now() - interval '4 hours', '内网', ''),
  (9000000000209000007, 'vogo_test', 9000000000201000001, 'vt_member_vip', '10.0.0.8', 'Mozilla/5.0 (Macintosh) Safari/605.1.15',
   false, 'member.login_mfa_code_wrong', now() - interval '4 hours' + interval '1 minute', '内网', ''),
  (9000000000209000008, 'vogo_test', 9000000000201000003, 'vt_member_disabled', '203.0.113.13', 'Mozilla/5.0 (Linux; Android 14) Chrome/120.0 Mobile',
   true, 'member.login_succeeded', now() - interval '30 days', '中国 上海', encode(sha256(convert_to('vt-device-disabled', 'UTF8')), 'hex'));
INSERT INTO shared.tenant_member_login_log (id, tenant_id, member_id, username, ip, user_agent, success, message, created_at, location, device_hash)
SELECT 9000000000209000100 + g, 'vogo_test', 9000000000201000100 + g, 'vt_member_' || lpad(g::text, 3, '0'), '203.0.113.' || (100 + g),
       'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0', g % 5 <> 0,
       CASE WHEN g % 5 = 0 THEN 'member.login_failed' ELSE 'member.login_succeeded' END,
       now() - (g || ' hours')::interval, '中国 浙江 杭州',
       CASE WHEN g % 5 = 0 THEN '' ELSE encode(sha256(convert_to('vt-device-bulk-' || g, 'UTF8')), 'hex') END
  FROM generate_series(1, 30) g;

-- 5.9 会员通知（vogo_test）：status 1 已发布、2 未发布；收件记录只在发布时按目标生成（启用且未删除的会员）
INSERT INTO shared.tenant_member_notice (id, tenant_id, title, content, text_params, source_kind, target_type, target_ids, status, published_at, remark, created_by, deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000210000001, 'vogo_test', '租户测试-全员通知：会员日活动', '本周六会员日，全场积分翻倍。', '{}', 'announcement', 'all', '[]', 1, now() - interval '2 days', '', 9000000000106000001, NULL, NULL, NULL),
  (9000000000210000002, 'vogo_test', '租户测试-草稿：VIP 专享福利', '仅 VIP 分组可见，尚未发布。', '{}', 'announcement', 'groups', '[9000000000203000001]', 2, NULL, '未发布，没有收件记录', 9000000000106000002, NULL, NULL, NULL),
  (9000000000210000003, 'vogo_test', '租户测试-指定会员：订单发货提醒', '您的订单已发货。', '{}', 'announcement', 'members', '[9000000000201000001]', 1, now() - interval '1 day', '', 9000000000106000002, NULL, NULL, NULL),
  (9000000000210000004, 'vogo_test', 'inbox.login_alert_title', 'inbox.login_alert_content',
   '{"reason": {"key": "inbox.login_alert_new_device"}, "time": "2026-12-11 09:30", "ip": "203.0.113.11", "location": "中国 广东 深圳", "browser": "Chrome", "os": "macOS"}',
   'system', 'members', '[9000000000201000001]', 1, now() - interval '1 day', '', NULL, NULL, NULL, NULL),
  (9000000000210000005, 'vogo_test', '租户测试-已删除通知', '在回收站里，收件记录一起删除。', '{}', 'announcement', 'members', '[9000000000201000002]', 1, now() - interval '5 days', '', 9000000000106000001, 9000000000106000001, now() - interval '1 day', 9000000000999000202),
  (9000000000210000006, 'vogo_test', '租户测试-' || repeat('题', 195), '标题取满 200 字。', '{}', 'announcement', 'members', '[9000000000201000002]', 1, now() - interval '12 hours', '', 9000000000106000001, NULL, NULL, NULL);
INSERT INTO shared.tenant_member_notice (id, tenant_id, title, content, source_kind, target_type, target_ids, status, published_at, remark, created_by)
SELECT 9000000000210000100 + g, 'vogo_test', '租户测试-批量通知' || lpad(g::text, 2, '0'), '翻页用的通知正文 ' || g, 'announcement', 'members',
       '[9000000000201000002]', 1, now() - (g || ' hours')::interval, '翻页用', 9000000000106000003
  FROM generate_series(1, 25) g;

-- 收件记录：全员通知发给发布时启用且未删除的会员，前 10 个已读
INSERT INTO shared.tenant_member_notice_recipient (id, tenant_id, notice_id, member_id, is_read, read_at, created_at, updated_at)
SELECT 9000000000211001000 + row_number() OVER (ORDER BY m.id), 'vogo_test', 9000000000210000001, m.id,
       row_number() OVER (ORDER BY m.id) <= 10,
       CASE WHEN row_number() OVER (ORDER BY m.id) <= 10 THEN now() - interval '1 day' END,
       now() - interval '2 days', now() - interval '2 days'
  FROM shared.tenant_member m
 WHERE m.tenant_id = 'vogo_test' AND m.status = 1 AND m.deleted_at IS NULL;
INSERT INTO shared.tenant_member_notice_recipient (id, tenant_id, notice_id, member_id, is_read, read_at, deleted_by, deleted_at, delete_batch_id, created_at, updated_at)
VALUES
  (9000000000211002001, 'vogo_test', 9000000000210000003, 9000000000201000001, true, now() - interval '20 hours', NULL, NULL, NULL, now() - interval '1 day', now() - interval '20 hours'),
  (9000000000211003001, 'vogo_test', 9000000000210000004, 9000000000201000001, false, NULL, NULL, NULL, NULL, now() - interval '1 day', now() - interval '1 day'),
  (9000000000211004001, 'vogo_test', 9000000000210000005, 9000000000201000002, false, NULL, 9000000000106000001, now() - interval '1 day', 9000000000999000202, now() - interval '5 days', now() - interval '1 day'),
  (9000000000211004002, 'vogo_test', 9000000000210000006, 9000000000201000002, false, NULL, NULL, NULL, NULL, now() - interval '12 hours', now() - interval '12 hours');
INSERT INTO shared.tenant_member_notice_recipient (id, tenant_id, notice_id, member_id, is_read, read_at, created_at, updated_at)
SELECT 9000000000211005000 + g, 'vogo_test', 9000000000210000100 + g, 9000000000201000002, g % 3 = 0,
       CASE WHEN g % 3 = 0 THEN now() - (g || ' hours')::interval + interval '10 minutes' END,
       now() - (g || ' hours')::interval, now() - (g || ' hours')::interval
  FROM generate_series(1, 25) g;

-- 5.10 会员认证（vogo_test）
-- 短信登录配置：已保存、未启用（启用前要在短信模板里选模板并配置短信渠道）。键 member.smsLogin 不在系统配置页显示。
INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, updated_by)
VALUES
  (9000000000123001001, 'vogo_test', 'member', '会员短信登录', 'member.smsLogin',
   '{"enabled":false,"allowRegistration":false,"templateId":0,"configVersion":1,"securityVersion":1,"allowedPrefixes":["+86"],"hourLimit":5,"dayLimit":10,"tenantDayLimit":1000,"codeExpireMinutes":5,"maxAttempts":5,"resendIntervalSeconds":60}',
   'json', 1, 0, '登录配置页保存，系统配置页不显示', 9000000000106000001, 9000000000106000001);
-- 失败的上游撤销任务：认证健康检查页「撤销失败」里显示。credential_cipher 留空，点重试后后台任务解不开密文，
-- 直接改回失败（credential_unavailable），不会向第三方发请求。provider_id 指向一个不存在的配置编号（撤销任务不校验）。
INSERT INTO shared.tenant_member_oauth_revoke_task (id, tenant_id, identity_id, grant_id, provider_id, generation, idempotency_key, status,
                                                    credential_cipher, attempts, next_attempt_at, last_error_code, created_at, updated_at)
VALUES
  (9000000000216000001, 'vogo_test', 0, 0, 9000000000212000001, 1, 'vt-revoke-0001', 'failed', '', 3, now() - interval '1 day',
   'credential_unavailable', now() - interval '3 days', now() - interval '1 day');

-- 5.11 文档分类（vogo_test）：只有文档用分类（type=doc），别名在租户内唯一
INSERT INTO shared.cms_category (id, tenant_id, pid, name, slug, type, status, sort, remark, created_by, deleted_by, deleted_at, path_status)
VALUES
  (9000000000231000001, 'vogo_test', 0, '租户测试-快速开始', 'vt-getting-started', 'doc', 1, 1, '', 9000000000106000001, NULL, NULL, 1),
  (9000000000231000002, 'vogo_test', 9000000000231000001, '租户测试-安装部署', 'vt-install', 'doc', 1, 1, '二级分类', 9000000000106000002, NULL, NULL, 1),
  (9000000000231000003, 'vogo_test', 0, '租户测试-常见问题', 'vt-faq', 'doc', 1, 2, '', 9000000000106000003, NULL, NULL, 1),
  (9000000000231000004, 'vogo_test', 0, '租户测试-停用分类', 'vt-disabled-category', 'doc', 2, 3, '停用，官网不显示', 9000000000106000001, NULL, NULL, 2),
  (9000000000231000005, 'vogo_test', 0, '租户测试-已删除分类', 'vt-deleted-category', 'doc', 1, 4, '在回收站里', 9000000000106000001,
   9000000000106000001, now() - interval '1 day', 1),
  (9000000000231000006, 'vogo_test', 0, '租户测试-' || repeat('类', 95), 'vt-' || repeat('c', 117), 'doc', 1, 5, '', 9000000000106000001, NULL, NULL, 1);

-- 5.12 文章和文档（vogo_test）：status 0 草稿、1 已发布、2 已下线；文章不用分类（category_id=0）
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, cover, type, status, sort, seo_title, seo_keywords,
                                seo_description, remark, published_at, created_by, deleted_by, deleted_at)
VALUES
  (9000000000232000001, 'vogo_test', 0, '租户测试-已发布文章', 'vt-published-article', '一篇已经发布的文章。', E'# 已发布文章\n\n这是测试租户的正文。',
   'https://example.com/cover.png', 'article', 1, 1, '租户测试-已发布文章', '测试,文章', '已发布文章的 SEO 描述', '', now() - interval '3 days', 9000000000106000002, NULL, NULL),
  (9000000000232000002, 'vogo_test', 0, '租户测试-草稿文章', 'vt-draft-article', '还没发布。', '草稿正文', '', 'article', 0, 2, '', '', '', '', NULL, 9000000000106000003, NULL, NULL),
  (9000000000232000003, 'vogo_test', 0, '租户测试-已下线文章', 'vt-offline-article', '发布过又下线。', '下线正文', '', 'article', 2, 3, '', '', '', '已下线', now() - interval '20 days', 9000000000106000004, NULL, NULL),
  (9000000000232000004, 'vogo_test', 0, '租户测试-已删除文章', 'vt-deleted-article', '', '在回收站里', '', 'article', 1, 4, '', '', '', '', now() - interval '10 days', 9000000000106000001,
   9000000000106000001, now() - interval '1 day'),
  (9000000000232000005, 'vogo_test', 0, '租户测试-' || repeat('文', 195), 'vt-' || repeat('a', 217), repeat('摘', 500), '标题、别名、摘要、SEO 取满列宽。', '',
   'article', 1, 5, repeat('S', 200), repeat('k', 255), repeat('描', 500), '', now() - interval '2 days', 9000000000106000001, NULL, NULL),
  (9000000000232000006, 'vogo_test', 0, '租户测试-可选项全空', 'vt-empty-optional', '', '', '', 'article', 0, 6, '', '', '', '', NULL, 9000000000106000005, NULL, NULL),
  (9000000000232000011, 'vogo_test', 9000000000231000001, '租户测试-五分钟上手', 'vt-quick-start', '快速开始。', E'# 五分钟上手\n\n1. 登录后台\n2. 创建第一个会员',
   '', 'doc', 1, 1, '', '', '', '', now() - interval '5 days', 9000000000106000001, NULL, NULL),
  (9000000000232000012, 'vogo_test', 9000000000231000002, '租户测试-Docker 部署', 'vt-docker-install', '二级分类下的文档。', E'## Docker 部署\n\n```bash\ndocker compose up -d\n```',
   '', 'doc', 1, 1, '', '', '', '', now() - interval '4 days', 9000000000106000002, NULL, NULL),
  (9000000000232000013, 'vogo_test', 9000000000231000003, '租户测试-草稿文档', 'vt-draft-doc', '', '还没发布', '', 'doc', 0, 1, '', '', '', '', NULL, 9000000000106000003, NULL, NULL),
  (9000000000232000014, 'vogo_test', 9000000000231000003, '租户测试-已下线文档', 'vt-offline-doc', '', '下线文档', '', 'doc', 2, 2, '', '', '', '', now() - interval '30 days', 9000000000106000003, NULL, NULL),
  (9000000000232000015, 'vogo_test', 9000000000231000001, '租户测试-已删除文档', 'vt-deleted-doc', '', '在回收站里', '', 'doc', 1, 3, '', '', '', '', now() - interval '9 days', 9000000000106000001,
   9000000000106000001, now() - interval '1 day'),
  (9000000000232000016, 'vogo_test', 9000000000231000004, '租户测试-停用分类下的文档', 'vt-doc-in-disabled-category', '', '分类停用，官网不显示', '', 'doc', 1, 1, '', '', '', '',
   now() - interval '8 days', 9000000000106000001, NULL, NULL);
-- 批量文章：创建人轮流是研发中心、后端组、前端组、市场部的测试账号（文章列表按创建人做数据范围）
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at, created_by)
SELECT 9000000000232000100 + g, 'vogo_test', 0, '租户测试-批量文章' || lpad(g::text, 3, '0'), 'vt-bulk-article-' || lpad(g::text, 3, '0'),
       '翻页用', '批量文章正文 ' || g, 'article', 1, 100 + g, now() - (g || ' hours')::interval, 9000000000106000002 + (g % 4)
  FROM generate_series(1, 30) g;

-- 5.13 官网设置（vogo_test）：模板、首页 SEO、两个板块（结构同 content.NormalizeSiteSection 清洗后的结果）
INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, updated_by)
VALUES
  (9000000000123001002, 'vogo_test', 'basic', '官网模板', 'site.template', 'gradient', 'string', 1, 2, '官网使用的模板：clean / gradient / midnight',
   9000000000106000001, 9000000000106000001),
  (9000000000123001003, 'vogo_test', 'site', '官网首页 SEO', 'site.seo',
   '{"seoTitle":"租户测试-官网","seoKeywords":"测试,租户","seoDescription":"测试租户 vogo_test 的官网首页。"}', 'json', 1, 0, '官网设置保存，系统配置页不显示',
   9000000000106000001, 9000000000106000001),
  (9000000000123001004, 'vogo_test', 'site', '官网首页板块 hero', 'site.section.hero',
   '{"title":"租户测试-官网首页","subtitle":"这是测试租户自己的官网大图。","content":"","image":"","linkUrl":"","extra":{"badge":"测试","primaryAction":{"text":"注册会员","url":"/member"},"highlights":["数据仅供测试","执行清理 SQL 后消失"]},"status":1}',
   'json', 1, 0, '官网设置保存，系统配置页不显示', 9000000000106000001, 9000000000106000001),
  (9000000000123001005, 'vogo_test', 'site', '官网首页板块 cta', 'site.section.cta',
   '{"title":"租户测试-停用的行动号召","subtitle":"板块已停用，官网不显示。","content":"","image":"","linkUrl":"","extra":{"primaryAction":{"text":"开始使用","url":"/member"}},"status":2}',
   'json', 1, 0, '官网设置保存，系统配置页不显示', 9000000000106000001, 9000000000106000001);

-- ----------------------------------------------------------------------------
-- 5.14 平台租户 default：会员、内容各放一份能区分的数据
-- ----------------------------------------------------------------------------
SET LOCAL app.tenant_id = 'default';

INSERT INTO shared.tenant_member_level (id, tenant_id, name, code, points_min, discount, status, remark, created_by)
VALUES (9000000000202500001, 'default', '平台测试-钻石会员', 'vd_level_diamond', 50000, 0.80, 1, '', 1);
INSERT INTO shared.tenant_member_group (id, tenant_id, name, code, status, sort, remark, created_by)
VALUES (9000000000203500001, 'default', '平台测试-合作伙伴', 'vd_group_partner', 1, 10, '', 1);
INSERT INTO shared.tenant_member_menu (id, tenant_id, pid, name, path, icon, menu_type, external, status, sort, remark, created_by)
VALUES
  (9000000000204500001, 'default', 0, '平台测试-伙伴专区', '/member/partner', 'lucide:handshake', 'menu', false, 1, 10, '', 1),
  (9000000000204500002, 'default', 0, '平台测试-公开菜单', '/member/platform-public', '', 'menu', false, 1, 11, '没有分组授权', 1);
INSERT INTO shared.tenant_member_group_menu (id, tenant_id, group_id, menu_id)
VALUES (9000000000205500001, 'default', 9000000000203500001, 9000000000204500001);

INSERT INTO shared.tenant_member (id, tenant_id, user_id, username, phone, email, password, nickname, gender, level_id, group_id,
                                  points, balance, status, register_at, register_ip, remark, created_by, deleted_by, deleted_at)
VALUES
  (9000000000201500001, 'default', 'vd00500001', 'vd_member_vip', '19900500001', 'vd_member_vip@example.com', current_setting('vogo_testdata.user_password_hash'),
   '平台测试-钻石会员', 1, 9000000000202500001, 9000000000203500001, 1, 50000, 1, now() - interval '50 days', '203.0.113.51', '', 1, NULL, NULL),
  (9000000000201500002, 'default', 'vd00500002', 'vd_member_disabled', '19900500002', '', current_setting('vogo_testdata.user_password_hash'),
   '平台测试-停用会员', 0, 610001, NULL, 0, 0, 2, now() - interval '40 days', '203.0.113.52', '停用', 1, NULL, NULL),
  (9000000000201500003, 'default', 'vd00500003', 'vd_member_deleted', '19900500003', '', current_setting('vogo_testdata.user_password_hash'),
   '平台测试-已删除会员', 0, 610001, NULL, 0, 0, 1, now() - interval '30 days', '203.0.113.53', '在回收站里', 1, 1, now() - interval '1 day');

INSERT INTO shared.tenant_member_points_log (id, tenant_id, member_id, change_type, points, balance, reason, created_by, request_id, created_at)
VALUES (9000000000206500001, 'default', 9000000000201500001, 'checkin', 1, 1, 'member.points_reason_checkin', NULL, NULL, now() - interval '1 day');
INSERT INTO shared.tenant_member_checkin (id, tenant_id, member_id, checkin_date, reward_points, created_at)
VALUES (9000000000208500001, 'default', 9000000000201500001, current_date - 1, 1, now() - interval '1 day');
INSERT INTO shared.tenant_member_balance_log (id, tenant_id, member_id, change_type, amount, before_balance, after_balance, biz_no, reason, created_by, created_at)
VALUES (9000000000207500001, 'default', 9000000000201500001, 'credit', 50000, 0, 50000, 'vd-recharge-0001', '平台测试-充值', 1, now() - interval '10 days');
INSERT INTO shared.tenant_member_login_log (id, tenant_id, member_id, username, ip, user_agent, success, message, created_at, location, device_hash)
VALUES
  (9000000000209500001, 'default', 9000000000201500001, 'vd_member_vip', '203.0.113.51', 'Mozilla/5.0 Chrome/120.0', true, 'member.login_succeeded',
   now() - interval '3 hours', '中国 四川 成都', encode(sha256(convert_to('vd-device-vip', 'UTF8')), 'hex')),
  (9000000000209500002, 'default', 9000000000201500002, 'vd_member_disabled', '203.0.113.52', 'Mozilla/5.0 Chrome/120.0', false, 'member.login_failed',
   now() - interval '2 hours', '中国 四川 成都', '');

INSERT INTO shared.tenant_member_notice (id, tenant_id, title, content, source_kind, target_type, target_ids, status, published_at, remark, created_by)
VALUES (9000000000210500001, 'default', '平台测试-全员通知', '平台租户会员能看到这条通知。', 'announcement', 'all', '[]', 1, now() - interval '1 day', '', 1);
INSERT INTO shared.tenant_member_notice_recipient (id, tenant_id, notice_id, member_id, is_read, read_at, created_at, updated_at)
VALUES (9000000000211500001, 'default', 9000000000210500001, 9000000000201500001, false, NULL, now() - interval '1 day', now() - interval '1 day');

INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, updated_by)
VALUES
  (9000000000123501001, 'default', 'member', '会员短信登录', 'member.smsLogin',
   '{"enabled":false,"allowRegistration":false,"templateId":0,"configVersion":1,"securityVersion":1,"allowedPrefixes":["+86"],"hourLimit":5,"dayLimit":10,"tenantDayLimit":1000,"codeExpireMinutes":5,"maxAttempts":5,"resendIntervalSeconds":60}',
   'json', 1, 0, '登录配置页保存，系统配置页不显示', 1, 1)
-- 平台已经在登录配置页保存过短信登录配置时跳过这条，保留真实配置（清理只删保留区间的编号，不会动它）。
ON CONFLICT (tenant_id, key) WHERE deleted_at IS NULL DO NOTHING;

INSERT INTO shared.cms_category (id, tenant_id, pid, name, slug, type, status, sort, remark, created_by)
VALUES (9000000000231500001, 'default', 0, '平台测试-平台公告', 'vd-platform-notes', 'doc', 1, 10, '', 1);
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at, created_by)
VALUES
  (9000000000232500001, 'default', 0, '平台测试-已发布文章', 'vd-published-article', '平台租户的文章。', '平台正文', 'article', 1, 10, now() - interval '2 days', 1),
  (9000000000232500002, 'default', 0, '平台测试-草稿文章', 'vd-draft-article', '', '平台草稿', 'article', 0, 11, NULL, 1),
  (9000000000232500003, 'default', 9000000000231500001, '平台测试-平台文档', 'vd-platform-doc', '', E'# 平台文档\n\n平台租户的文档。', 'doc', 1, 10, now() - interval '2 days', 1);

-- ----------------------------------------------------------------------------
-- 6. Agent中心与任务中心（含性能诊断记录）
--    页面：Agent中心 / 运行环境、节点管理、Agent 配置、运行诊断；任务中心 / 概览、任务管理、执行记录、告警规则；
--          监控 / 性能剖析（Server 实例的采集记录，只在 default）；回收站里的任务、依赖、运行环境、Agent 配置、节点、告警规则。
--
--    场景清单
--      运行环境 301：测试租户另建预发（启用）、停用、已删除（随环境删除的 Agent 配置写同一个删除批次）、编码和名称取满列宽、
--                    描述留空；default 另建预发和已删除。核心第 2 节建的默认环境和 task 配置不在这里。
--      Agent 配置 302：预发、停用环境各一份 task 配置；已删除环境的配置随环境软删除。没有绑定证书颁发机构（见下方「没覆盖」）。
--      接入票据 303：已使用（对应离线节点）、已撤销（对应已删除节点）、已过期、撤销未用、已签发但已过期；token_hash 是
--                    sha256('vogo-test-ticket-<n>') 的十六进制，不是任何真实票据的摘要。
--      节点 304：离线（报了 python/go 两个 example_echo）、排空中（管理员要求排空）、离线的旧版本节点（报的 python
--                example_echo 说明和摘要是旧的，注册时间更早，用来测「同名脚本取最近注册的那份说明」）、待审核、停用、吊销、
--                已删除（进回收站）、预发环境节点（只报 go）、名称/机器标识/实例标识取满 128 字且主机名、IP、版本留空。
--                参与「编辑任务时可选脚本」清单的是 online、offline、draining 状态的节点（jobcenter/script_catalog.go
--                catalogNodeStatuses），所以默认环境里能选到 python/example_echo 和 go/example_echo。
--      节点定位 public.agent_identity_locator：测试租户每个未删除节点一行，状态与 enrollment.go / admin_node.go 一致：
--                离线、排空 → active；待审核、停用 → disabled；吊销 → revoked；已删除节点没有定位行。
--                default 的测试节点不建定位行（清理 SQL 删不到，见 6.10）。
--      运行诊断 307：离线节点 30 条（翻页）、排空节点 6 条（其中带「指标不可用」标记），default 5 条。
--      性能诊断记录 308：Agent 目标的失败、超时未领取（pending 过期）、采集中断（collecting 过期，带 1 片已收到的分片）；
--                Server 目标（只在 default）的失败、超时未领取、采集中断（带分片）；default 另有一条 Agent 目标的失败。
--      任务 311：HTTP（接口触发开启，固定编号给 API 管理片段用）、Python、Go 三种类型；启用/停用；cron、固定间隔、固定延迟、
--                不调度四种调度；分片广播、故障转移路由；阻塞策略覆盖/丢弃；按标签选择 Agent；预发环境；脚本未上报
--                （编辑时选不到）；未归属部门（只有全部数据范围可见）；已删除（进回收站，依赖随它软删除）；编码 64 字、
--                名称 128 字、描述留空的边界任务；30 个批量任务（翻页），部门和创建人分布在研发中心、后端组、前端组、市场部，
--                用不同数据范围的测试账号登录可以看到不同的任务。
--      任务依赖 312：成功后触发、失败后触发、完成后触发（停用的依赖）、随已删除任务软删除的依赖。
--      执行记录 313/314/315/316：成功、失败（含重试 2 次、分片部分失败）、超时、取消、跳过（丢弃策略）五种终态；
--                触发方式手动、接口、cron、固定间隔、父任务、重试；单分片和 3 分片；每次尝试都有 Agent 版本、Python 任务
--                记脚本摘要；特殊执行带 stdout/stderr 日志。测试租户 47 条（翻页），default 5 条。
--      告警规则 317：全局规则（job_id=0）、指定任务、停用、已删除（进回收站）、名称 128 字且冷却取最小值 60 秒；default 一条。
--
--    调度与派发的处理（避免装入后被后台进程领走）：
--      - 调度器只领取 status='enabled' 且 schedule_type<>'none' 且 next_trigger_at<=NOW() 的任务（scheduler.go buildLockDueJobsSQL）。
--        启用的任务要么不调度（none），要么 next_trigger_at 远在将来：cron 任务用「每年 2 月 29 日 03:00」，next_trigger_at 取
--        下一个闰年的这个时刻；固定延迟任务间隔一年。停用任务 next_trigger_at 为空（与 JobCreate、JobUpdate 一致）。
--      - 执行、分片、尝试只造终态（succeeded/failed/timed_out/cancelled/skipped），不造 queued/dispatching/running/cancelling：
--        这些状态会被派发、租约回收和超时处理改动。
--      - 告警规则的接收人为空数组：接收人是逐项信封密文（PurposeAlertRuleReceiver），SQL 造不出；没有接收人的规则不会产生告警事件。
--
--    固定编号（其他片段引用）：
--      vogo_test 接口触发 HTTP 任务 vt_job_http_api   9000000000311000001（启用、api_trigger_enabled=true，默认运行环境）
--      default   接口触发 HTTP 任务 vd_job_http_api   9000000000311500001（启用、api_trigger_enabled=true，种子运行环境 1500001）
--      vogo_test 预发运行环境 9000000000301000010；离线节点 9000000000304000001（报 python、go 两个 example_echo）
--      删除批次：vogo_test 9000000000999000301（任务）、9000000000999000302（运行环境）；
--                default 9000000000999500301（任务）、9000000000999500302（运行环境）
--
--    没覆盖的内容及原因：
--      - 证书颁发机构 305、节点证书 306：CA 私钥 private_key_ciphertext 是平台主密钥信封密文，证书要真实签发，SQL 造不出；
--        假 CA 还可能被 Agent 网关当成可信根加载。因此 Agent 配置都没有绑定 CA，「待审核」节点在后台无法批准（批准要求有效的
--        节点证书），节点也无法真正接入；要测接入、审批、证书，请在后台导入 CA 后生成接入票据并运行 Agent。
--      - 告警事件 318：接收人 receiver 是信封密文，事件列表逐行解密，一行造的数据就会让整个列表报错，所以不造。
--      - 执行的触发参数 trigger_params 是信封密文（PurposeTriggerParams），SQL 只能写空对象 {}：执行列表、日志、分片结果、
--        重试都能用，但「执行详情」接口会解密触发参数而报错（malformed envelope），这批执行记录的详情都打不开。要看执行详情，
--        先在平台配好加密主密钥（否则触发时加密就会失败），再在后台手动触发测试任务（没有在线 Agent 时会排队后超时，
--        详情可以打开；这类运行时产生的执行在测试租户里，随测试租户一起清理）。
--      - 任务的加密参数 secret_params 一律 {}，handler_params 里也不写 secretParams/secretHeaders：加密参数要在后台手工建任务测试。
--      - 性能诊断「已完成」的采集：结果是 pprof 打包文件，SQL 造不出能分析的内容；只造失败和超时。采集记录保留 7 天，
--        装入 7 天后会被定时清理自动删掉（清理 SQL 照常执行）。
-- ----------------------------------------------------------------------------

SET LOCAL app.tenant_id = 'vogo_test';

-- 6.1 运行环境与 Agent 配置（vogo_test）
INSERT INTO shared.agent_runtime_environment (id, tenant_id, code, name, description, is_default, status, created_by, updated_by,
                                              deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000301000010, 'vogo_test', 'vt_env_staging', '租户测试-预发环境', '预发环境，放一个只报 Go 脚本的离线节点', false, 'enabled',
   9000000000106000001, 9000000000106000001, NULL, NULL, NULL),
  (9000000000301000011, 'vogo_test', 'vt_env_disabled', '租户测试-停用环境', '停用的运行环境', false, 'disabled',
   9000000000106000001, 9000000000106000001, NULL, NULL, NULL),
  (9000000000301000012, 'vogo_test', 'vt_env_deleted', '租户测试-已删除环境', '在回收站里，Agent 配置随它一起删除', false, 'enabled',
   9000000000106000001, 9000000000106000001, 9000000000106000001, now() - interval '1 day', 9000000000999000302),
  (9000000000301000013, 'vogo_test', 'vt_' || repeat('e', 61), '租户测试-' || repeat('境', 123), '', false, 'enabled',
   9000000000106000001, 9000000000106000001, NULL, NULL, NULL);

INSERT INTO shared.agent_configuration (id, tenant_id, runtime_environment_id, agent_type, route_strategy, block_strategy, max_concurrency,
                                        settings, revision, status, created_by, updated_by, deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000302000010, 'vogo_test', 9000000000301000010, 'task', 'round_robin', 'serial', 100,
   '{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}', 2, 'enabled', 9000000000106000001, 9000000000106000001, NULL, NULL, NULL),
  (9000000000302000011, 'vogo_test', 9000000000301000011, 'task', 'random', 'discard_later', 10,
   '{"diagnosticIntervalSeconds": 60, "diagnosticRetentionDays": 7}', 1, 'disabled', 9000000000106000001, 9000000000106000001, NULL, NULL, NULL),
  (9000000000302000012, 'vogo_test', 9000000000301000012, 'task', 'round_robin', 'serial', 100,
   '{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}', 1, 'enabled', 9000000000106000001, 9000000000106000001,
   9000000000106000001, now() - interval '1 day', 9000000000999000302);

-- 6.2 节点（vogo_test）。凭证列是不可用的占位值：token_id 不是十六进制（ParseCredentialID 只接受 24 位十六进制），
--     secret_hash 是全 0，任何真实令牌都对不上；没有证书，certificate_fingerprint 为空。
INSERT INTO shared.agent_node (id, tenant_id, runtime_environment_id, machine_id, agent_type, agent_id, name, token_id, secret_hash,
                               hostname, ip, version, os, arch, labels, capabilities, scripts, total_slots, available_slots,
                               config_revision, status, drain_requested, registered_at, last_seen_at, credential_expires_at,
                               certificate_fingerprint, deleted_by, deleted_at)
VALUES
  (9000000000304000001, 'vogo_test', 9000000000301000001, 'vt-machine-01', 'task', 'vt-agent-offline-01', '租户测试-离线节点',
   'vt-placeholder-token-001', repeat('0', 64), 'vt-host-01', '10.10.0.11', '1.0.0-test', 'linux', 'amd64',
   '{"zone": "cn-east", "gpu": "false"}', '["go", "http", "python"]',
   '[{"type": "python", "name": "example_echo", "description": "示例：把收到的参数原样打印出来，用来测试整条执行流程；参数 fail 为 true 时按失败退出", "timeoutSeconds": 60,
      "params": [{"name": "message", "type": "string", "required": true, "maxLength": 200, "description": "要打印的文字"},
                 {"name": "repeat", "type": "integer", "min": 1, "max": 10, "description": "重复打印的次数，默认 1"},
                 {"name": "password", "type": "string", "maxLength": 200, "description": "演示加密参数：输出里会被遮成 ******"},
                 {"name": "fail", "type": "boolean", "description": "为 true 时按失败退出"}],
      "digest": "fc631ffba0b99e85a926f539439d616fd2cdcc572ae5df9a91b7a8e1eeab4ac7"},
     {"type": "go", "name": "example_echo", "description": "示例：把收到的参数原样打印出来，用来测试整条执行流程；参数 fail 为 true 时按失败退出", "timeoutSeconds": 60,
      "params": [{"name": "message", "type": "string", "required": true, "maxLength": 200, "description": "要打印的文字"},
                 {"name": "repeat", "type": "integer", "min": 1, "max": 10, "description": "重复打印的次数，默认 1"},
                 {"name": "password", "type": "string", "maxLength": 200, "description": "演示加密参数：输出里会被遮成 ******"},
                 {"name": "fail", "type": "boolean", "description": "为 true 时按失败退出"}]}]',
   4, 0, 2, 'offline', false, now() - interval '2 days', now() - interval '1 hour', now() + interval '300 days', '', NULL, NULL),
  (9000000000304000002, 'vogo_test', 9000000000301000001, 'vt-machine-02', 'task', 'vt-agent-draining-02', '租户测试-排空中节点',
   'vt-placeholder-token-002', repeat('0', 64), 'vt-host-02', '10.10.0.12', '1.0.0-test', 'linux', 'arm64',
   '{"zone": "cn-north"}', '["go", "http", "python"]',
   '[{"type": "python", "name": "example_echo", "description": "示例：把收到的参数原样打印出来，用来测试整条执行流程；参数 fail 为 true 时按失败退出", "timeoutSeconds": 60,
      "params": [{"name": "message", "type": "string", "required": true, "maxLength": 200, "description": "要打印的文字"},
                 {"name": "repeat", "type": "integer", "min": 1, "max": 10, "description": "重复打印的次数，默认 1"},
                 {"name": "password", "type": "string", "maxLength": 200, "description": "演示加密参数：输出里会被遮成 ******"},
                 {"name": "fail", "type": "boolean", "description": "为 true 时按失败退出"}],
      "digest": "fc631ffba0b99e85a926f539439d616fd2cdcc572ae5df9a91b7a8e1eeab4ac7"},
     {"type": "go", "name": "example_echo", "description": "示例：把收到的参数原样打印出来，用来测试整条执行流程；参数 fail 为 true 时按失败退出", "timeoutSeconds": 60,
      "params": [{"name": "message", "type": "string", "required": true, "maxLength": 200, "description": "要打印的文字"},
                 {"name": "repeat", "type": "integer", "min": 1, "max": 10, "description": "重复打印的次数，默认 1"},
                 {"name": "password", "type": "string", "maxLength": 200, "description": "演示加密参数：输出里会被遮成 ******"},
                 {"name": "fail", "type": "boolean", "description": "为 true 时按失败退出"}]}]',
   2, 0, 2, 'draining', true, now() - interval '1 day', now() - interval '30 minutes', now() + interval '300 days', '', NULL, NULL),
  -- 旧版本节点：注册更早，报的 python/example_echo 说明和摘要是旧的；可选脚本清单按注册时间取最新的那份说明（离线节点 01）。
  (9000000000304000003, 'vogo_test', 9000000000301000001, 'vt-machine-03', 'task', 'vt-agent-old-03', '租户测试-旧版本节点',
   'vt-placeholder-token-003', repeat('0', 64), 'vt-host-03', '10.10.0.13', '0.9.0-test', 'linux', 'amd64',
   '{}', '["http", "python"]',
   '[{"type": "python", "name": "example_echo", "description": "示例（旧版本）：把收到的参数原样打印出来", "timeoutSeconds": 30,
      "params": [{"name": "message", "type": "string", "required": true, "maxLength": 100, "description": "要打印的文字"}],
      "digest": "c87574d680f6a55172f2ee451208055f3160874f4d97901d6b636512256aa761"}]',
   1, 0, 1, 'offline', false, now() - interval '10 days', now() - interval '9 days', now() + interval '200 days', '', NULL, NULL),
  -- 待审核：没有带票据接入，从没注册过（registered_at、last_seen_at 为空，没报脚本）。
  (9000000000304000004, 'vogo_test', 9000000000301000001, 'vt-machine-04', 'task', 'vt-agent-pending-04', '租户测试-待审核节点',
   'vt-placeholder-token-004', repeat('0', 64), '', '10.10.0.14', '', '', '', '{}', '[]', '[]',
   1, 0, 0, 'pending', false, NULL, NULL, now() + interval '30 days', '', NULL, NULL),
  (9000000000304000005, 'vogo_test', 9000000000301000001, 'vt-machine-05', 'task', 'vt-agent-disabled-05', '租户测试-停用节点',
   'vt-placeholder-token-005', repeat('0', 64), 'vt-host-05', '10.10.0.15', '1.0.0-test', 'linux', 'amd64',
   '{"zone": "cn-east"}', '["go", "http"]',
   '[{"type": "go", "name": "example_echo", "description": "示例：把收到的参数原样打印出来，用来测试整条执行流程；参数 fail 为 true 时按失败退出", "timeoutSeconds": 60,
      "params": [{"name": "message", "type": "string", "required": true, "maxLength": 200, "description": "要打印的文字"},
                 {"name": "repeat", "type": "integer", "min": 1, "max": 10, "description": "重复打印的次数，默认 1"},
                 {"name": "password", "type": "string", "maxLength": 200, "description": "演示加密参数：输出里会被遮成 ******"},
                 {"name": "fail", "type": "boolean", "description": "为 true 时按失败退出"}]}]',
   2, 0, 2, 'disabled', false, now() - interval '5 days', now() - interval '4 days', now() + interval '300 days', '', NULL, NULL),
  (9000000000304000006, 'vogo_test', 9000000000301000001, 'vt-machine-06', 'task', 'vt-agent-revoked-06', '租户测试-吊销节点',
   'vt-placeholder-token-006', repeat('0', 64), 'vt-host-06', '10.10.0.16', '1.0.0-test', 'windows', 'amd64',
   '{}', '["http"]', '[]', 1, 0, 1, 'revoked', false, now() - interval '20 days', now() - interval '15 days', now() - interval '1 day', '', NULL, NULL),
  -- 已删除：进回收站；节点删除时定位行删除、用过的票据作废（见 303 的 000002）。
  (9000000000304000007, 'vogo_test', 9000000000301000001, 'vt-machine-07', 'task', 'vt-agent-deleted-07', '租户测试-已删除节点',
   'vt-placeholder-token-007', repeat('0', 64), 'vt-host-07', '10.10.0.17', '1.0.0-test', 'linux', 'amd64',
   '{}', '["http"]', '[]', 1, 0, 1, 'offline', false, now() - interval '8 days', now() - interval '7 days', now() + interval '300 days', '',
   9000000000106000001, now() - interval '1 day'),
  (9000000000304000008, 'vogo_test', 9000000000301000010, 'vt-machine-08', 'task', 'vt-agent-staging-08', '租户测试-预发节点',
   'vt-placeholder-token-008', repeat('0', 64), 'vt-host-08', '10.20.0.18', '1.0.0-test', 'linux', 'amd64',
   '{"zone": "staging"}', '["go"]',
   '[{"type": "go", "name": "example_echo", "description": "示例：把收到的参数原样打印出来，用来测试整条执行流程；参数 fail 为 true 时按失败退出", "timeoutSeconds": 60,
      "params": [{"name": "message", "type": "string", "required": true, "maxLength": 200, "description": "要打印的文字"},
                 {"name": "repeat", "type": "integer", "min": 1, "max": 10, "description": "重复打印的次数，默认 1"},
                 {"name": "password", "type": "string", "maxLength": 200, "description": "演示加密参数：输出里会被遮成 ******"},
                 {"name": "fail", "type": "boolean", "description": "为 true 时按失败退出"}]}]',
   1, 0, 2, 'offline', false, now() - interval '3 days', now() - interval '2 hours', now() + interval '300 days', '', NULL, NULL),
  -- 边界：名称、机器标识、实例标识取满 128 字，主机名、IP、版本、系统、架构留空，没报脚本。
  (9000000000304000009, 'vogo_test', 9000000000301000001, 'vt-machine-' || repeat('m', 117), 'task', 'vt-agent-' || repeat('a', 119),
   '租户测试-' || repeat('节', 123), 'vt-placeholder-token-009', repeat('0', 64), '', '', '', '', '', '{}', '[]', '[]',
   1, 0, 0, 'offline', false, now() - interval '6 days', now() - interval '6 days', now() + interval '300 days', '', NULL, NULL);

-- 6.3 接入票据（vogo_test，默认环境的 task 配置）
INSERT INTO shared.agent_enrollment_ticket (id, tenant_id, runtime_environment_id, configuration_id, token_hash, expires_at, status,
                                            used_at, used_machine_id, used_agent_id, created_by, updated_by)
VALUES
  (9000000000303000001, 'vogo_test', 9000000000301000001, 9000000000302000001, encode(sha256(convert_to('vogo-test-ticket-1', 'UTF8')), 'hex'),
   now() - interval '2 days' + interval '1 hour', 'consumed', now() - interval '2 days', 'vt-machine-01', 'vt-agent-offline-01', 9000000000106000001, 9000000000106000001),
  (9000000000303000002, 'vogo_test', 9000000000301000001, 9000000000302000001, encode(sha256(convert_to('vogo-test-ticket-2', 'UTF8')), 'hex'),
   now() - interval '8 days' + interval '1 hour', 'revoked', now() - interval '8 days', 'vt-machine-07', 'vt-agent-deleted-07', 9000000000106000001, 9000000000106000001),
  (9000000000303000003, 'vogo_test', 9000000000301000001, 9000000000302000001, encode(sha256(convert_to('vogo-test-ticket-3', 'UTF8')), 'hex'),
   now() - interval '3 days', 'expired', NULL, '', '', 9000000000106000001, 9000000000106000001),
  (9000000000303000004, 'vogo_test', 9000000000301000001, 9000000000302000001, encode(sha256(convert_to('vogo-test-ticket-4', 'UTF8')), 'hex'),
   now() + interval '1 day', 'revoked', NULL, '', '', 9000000000106000001, 9000000000106000001),
  (9000000000303000005, 'vogo_test', 9000000000301000001, 9000000000302000001, encode(sha256(convert_to('vogo-test-ticket-5', 'UTF8')), 'hex'),
   now() - interval '1 hour', 'issued', NULL, '', '', 9000000000106000001, 9000000000106000001);

-- 6.4 节点定位（public，没有 RLS）：未删除节点各一行
INSERT INTO public.agent_identity_locator (token_id, tenant_id, runtime_environment_id, node_id, agent_type, status)
SELECT n.token_id, n.tenant_id, n.runtime_environment_id, n.id, n.agent_type,
       CASE n.status WHEN 'pending' THEN 'disabled' WHEN 'disabled' THEN 'disabled' WHEN 'revoked' THEN 'revoked' ELSE 'active' END
  FROM shared.agent_node n
 WHERE n.tenant_id = 'vogo_test' AND n.id >= 9000000000304000001 AND n.deleted_at IS NULL;

-- 6.5 运行诊断样本（vogo_test）：离线节点 30 条，排空节点 6 条（其中 2 条标记 openFds、websocketRttMs 不可用）
INSERT INTO shared.agent_diagnostic_sample (id, tenant_id, runtime_environment_id, node_id, agent_type, collected_at, cpu_percent,
                                            memory_bytes, heap_bytes, disk_free_bytes, goroutines, gc_pause_ns, open_fds, running_tasks,
                                            queue_depth, spool_bytes, outbox_items, dead_letter_items, reconnect_count, websocket_rtt_ms,
                                            handler_metrics)
SELECT 9000000000307000000 + g, 'vogo_test', 9000000000301000001, 9000000000304000001, 'task',
       now() - interval '1 hour' - g * interval '10 minutes', round((3 + (g % 7) * 4.5)::numeric, 3), 60000000 + g * 1048576,
       20000000 + g * 524288, 50000000000 - g * 1000000, 20 + g % 9, 1000000 * g, 30 + g % 5, g % 3, g % 4, g * 2048, g % 2, 0, g / 10, 15 + g % 20,
       jsonb_build_object('availableSlots', 4 - g % 3, 'draining', false, 'effectiveConcurrency', 4, 'packagedSlots', 4,
                          'spoolItems', g % 3, 'completionPendingBytes', 0,
                          'handlers', jsonb_build_object('python', jsonb_build_object('runs', g, 'succeeded', g - g / 4, 'failed', g / 4,
                                                                                      'totalDurationMs', g * 1500, 'maxDurationMs', 3200),
                                                         'http', jsonb_build_object('runs', g * 2, 'succeeded', g * 2, 'failed', 0,
                                                                                    'totalDurationMs', g * 400, 'maxDurationMs', 900)),
                          '__vogoUnavailableMetrics', '[]'::jsonb)
  FROM generate_series(1, 30) g;
INSERT INTO shared.agent_diagnostic_sample (id, tenant_id, runtime_environment_id, node_id, agent_type, collected_at, cpu_percent,
                                            memory_bytes, heap_bytes, disk_free_bytes, goroutines, gc_pause_ns, open_fds, running_tasks,
                                            queue_depth, spool_bytes, outbox_items, dead_letter_items, reconnect_count, websocket_rtt_ms,
                                            handler_metrics)
SELECT 9000000000307000100 + g, 'vogo_test', 9000000000301000001, 9000000000304000002, 'task',
       now() - interval '30 minutes' - g * interval '15 minutes', round((1.5 + g)::numeric, 3), 45000000 + g * 1048576,
       15000000, 30000000000, 18, 500000 * g, CASE WHEN g <= 2 THEN 0 ELSE 25 END, 0, 0, 0, 0, CASE WHEN g = 1 THEN 1 ELSE 0 END, 2,
       CASE WHEN g <= 2 THEN 0 ELSE 40 END,
       jsonb_build_object('availableSlots', 0, 'draining', true, 'effectiveConcurrency', 2, 'packagedSlots', 2,
                          'spoolItems', 0, 'completionPendingBytes', CASE WHEN g = 1 THEN 4096 ELSE 0 END,
                          'handlers', '{}'::jsonb,
                          '__vogoUnavailableMetrics', CASE WHEN g <= 2 THEN '["openFds", "websocketRttMs"]'::jsonb ELSE '[]'::jsonb END)
  FROM generate_series(1, 6) g;

-- 6.6 性能诊断记录（vogo_test，Agent 目标；target_id 是节点记录编号）。都已过期限或失败，不占「同时进行」名额。
INSERT INTO shared.diagnostic_capture (id, tenant_id, target_type, target_id, target_name, profile_types, seconds, status, error_key,
                                       error_params, error_text, size, sha256, received_bytes, next_seq, deadline, started_at, finished_at,
                                       created_by, created_at, updated_at)
VALUES
  (9000000000308000001, 'vogo_test', 'agent', '9000000000304000001', '租户测试-离线节点', '["cpu", "heap"]', 30, 'failed',
   'diagnostics.error_agent_failed', '{}', 'pprof: cpu profiling already in use', 0, '', 0, 0,
   now() - interval '1 day' + interval '274 seconds', now() - interval '1 day' + interval '5 seconds', now() - interval '1 day' + interval '40 seconds',
   9000000000106000001, now() - interval '1 day', now() - interval '1 day' + interval '40 seconds'),
  (9000000000308000002, 'vogo_test', 'agent', '9000000000304000002', '租户测试-排空中节点', '["goroutine"]', 0, 'pending',
   '', '{}', '', 0, '', 0, 0, now() - interval '20 hours' + interval '240 seconds', NULL, NULL,
   9000000000106000001, now() - interval '20 hours', now() - interval '20 hours'),
  (9000000000308000003, 'vogo_test', 'agent', '9000000000304000001', '租户测试-离线节点', '["cpu", "mutex", "block"]', 60, 'collecting',
   '', '{}', '', 0, '', 1024, 1, now() - interval '10 hours' + interval '300 seconds', now() - interval '10 hours' + interval '3 seconds', NULL,
   9000000000106000001, now() - interval '10 hours', now() - interval '10 hours' + interval '70 seconds'),
  (9000000000308000004, 'vogo_test', 'agent', '9000000000304000001', '租户测试-离线节点', '["heap"]', 0, 'failed',
   'diagnostics.error_too_large', '{}', '', 0, '', 0, 0, now() - interval '5 hours' + interval '240 seconds',
   now() - interval '5 hours' + interval '2 seconds', now() - interval '5 hours' + interval '20 seconds',
   9000000000106000001, now() - interval '5 hours', now() - interval '5 hours' + interval '20 seconds');
-- 采集中断的记录已收到 1 片（1024 字节的占位内容）
INSERT INTO shared.diagnostic_capture_chunk (tenant_id, capture_id, seq, data)
VALUES ('vogo_test', 9000000000308000003, 0, convert_to(repeat('v', 1024), 'UTF8'));

-- 6.7 任务（vogo_test）
INSERT INTO shared.job_definition (id, tenant_id, runtime_environment_id, dept_id, code, name, description, schedule_type, cron_expression,
                                   timezone, interval_seconds, next_trigger_at, misfire_policy, handler_type, handler_params, secret_params,
                                   agent_selector, route_strategy, block_strategy, timeout_seconds, retry_count, retry_interval_seconds,
                                   shard_count, max_concurrency, api_trigger_enabled, status, version, created_by, updated_by,
                                   deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000311000001, 'vogo_test', 9000000000301000001, 9000000000101000002, 'vt_job_http_api', '租户测试-HTTP 接口触发任务',
   '开放接口触发用（API 管理的测试数据引用它）；不调度', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'http',
   '{"url": "https://example.com/vogo-test/api", "method": "POST", "headers": {"Content-Type": "application/json"}, "body": "{\"source\":\"vogo_test\"}"}',
   '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, true, 'enabled', 1, 9000000000106000002, 9000000000106000002, NULL, NULL, NULL),
  (9000000000311000002, 'vogo_test', 9000000000301000001, 9000000000101000003, 'vt_job_python_echo', '租户测试-Python 示例脚本',
   '运行内置脚本 python/example_echo；失败重试 1 次', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'python',
   '{"script": "example_echo", "params": {"message": "租户测试-Python 示例", "repeat": 2}}',
   '{}', '{}', 'inherit', 'inherit', 120, 1, 30, 1, 1, false, 'enabled', 3, 9000000000106000003, 9000000000106000003, NULL, NULL, NULL),
  (9000000000311000003, 'vogo_test', 9000000000301000001, 9000000000101000004, 'vt_job_go_echo_cron', '租户测试-Go 示例（每年 2 月 29 日）',
   '启用的 cron 任务；只在闰年 2 月 29 日 03:00 触发，装入后不会马上被调度', 'cron', '0 0 3 29 2 *', 'Asia/Shanghai', 0,
   (SELECT min(ts) FROM (SELECT CASE WHEN (y % 4 = 0 AND y % 100 <> 0) OR y % 400 = 0 THEN make_timestamptz(y, 2, 29, 3, 0, 0, 'Asia/Shanghai') END AS ts
                           FROM generate_series(extract(year FROM now())::int, extract(year FROM now())::int + 8) y) leap WHERE ts > now()),
   'fire_once', 'go', '{"script": "example_echo", "params": {"message": "租户测试-Go 示例"}}',
   '{}', '{}', 'round_robin', 'serial', 60, 0, 0, 1, 1, false, 'enabled', 2, 9000000000106000004, 9000000000106000004, NULL, NULL, NULL),
  (9000000000311000004, 'vogo_test', 9000000000301000001, 9000000000101000005, 'vt_job_http_cron_disabled', '租户测试-停用的定时 HTTP 任务',
   '每 30 分钟一次；停用中，没有下次触发时间', 'cron', '0 */30 * * * *', 'Asia/Shanghai', 0, NULL, 'ignore', 'http',
   '{"url": "https://example.com/vogo-test/report", "method": "GET", "headers": {}, "body": ""}',
   '{}', '{}', 'inherit', 'inherit', 30, 0, 0, 1, 1, false, 'disabled', 1, 9000000000106000005, 9000000000106000005, NULL, NULL, NULL),
  (9000000000311000005, 'vogo_test', 9000000000301000001, 9000000000101000002, 'vt_job_python_interval_disabled', '租户测试-停用的固定间隔任务',
   '每 10 分钟一次，错过补跑；停用中', 'fixed_interval', '', 'Asia/Shanghai', 600, NULL, 'catch_up', 'python',
   '{"script": "example_echo", "params": {"message": "固定间隔", "fail": false}}',
   '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, false, 'disabled', 2, 9000000000106000002, 9000000000106000002, NULL, NULL, NULL),
  (9000000000311000006, 'vogo_test', 9000000000301000001, 9000000000101000003, 'vt_job_go_delay_yearly', '租户测试-Go 固定延迟（一年一次）',
   '启用的固定延迟任务；间隔一年，装入后不会马上被调度', 'fixed_delay', '', 'Asia/Shanghai', 31536000, now() + interval '365 days', 'ignore', 'go',
   '{"script": "example_echo", "params": {"message": "固定延迟", "repeat": 1}}',
   '{}', '{}', 'inherit', 'inherit', 0, 0, 0, 1, 1, false, 'enabled', 1, 9000000000106000003, 9000000000106000003, NULL, NULL, NULL),
  (9000000000311000007, 'vogo_test', 9000000000301000001, 9000000000101000002, 'vt_job_http_sharding', '租户测试-分片广播 HTTP 任务',
   '3 个分片、失败重试 2 次、阻塞策略覆盖之前的执行', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'http',
   '{"url": "https://example.com/vogo-test/shard", "method": "PUT", "headers": {"X-Test": "vogo"}, "body": "shard"}',
   '{}', '{}', 'sharding_broadcast', 'cover_early', 300, 2, 10, 3, 3, false, 'enabled', 4, 9000000000106000002, 9000000000106000002, NULL, NULL, NULL),
  (9000000000311000008, 'vogo_test', 9000000000301000001, 9000000000101000002, 'vt_job_child_on_success', '租户测试-子任务（父任务成功后）',
   '依赖「HTTP 接口触发任务」成功', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'http',
   '{"url": "https://example.com/vogo-test/after-success", "method": "POST", "headers": {}, "body": ""}',
   '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, false, 'enabled', 1, 9000000000106000002, 9000000000106000002, NULL, NULL, NULL),
  (9000000000311000009, 'vogo_test', 9000000000301000001, 9000000000101000003, 'vt_job_child_on_failure', '租户测试-子任务（父任务失败后）',
   '依赖「Python 示例脚本」失败', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'go',
   '{"script": "example_echo", "params": {"message": "父任务失败后执行", "fail": false}}',
   '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, false, 'enabled', 1, 9000000000106000003, 9000000000106000003, NULL, NULL, NULL),
  (9000000000311000010, 'vogo_test', 9000000000301000001, 9000000000101000004, 'vt_job_deleted', '租户测试-已删除任务',
   '在回收站里；依赖随它一起删除', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'http',
   '{"url": "https://example.com/vogo-test/deleted", "method": "GET", "headers": {}, "body": ""}',
   '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, false, 'disabled', 2, 9000000000106000004, 9000000000106000004,
   9000000000106000004, now() - interval '1 day', 9000000000999000301),
  (9000000000311000011, 'vogo_test', 9000000000301000001, 0, 'vt_job_no_dept', '租户测试-未归属部门（只有全部数据范围可见）',
   '部门为空，阻塞策略丢弃后来的执行', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'http',
   '{"url": "https://example.com/vogo-test/no-dept", "method": "GET", "headers": {}, "body": ""}',
   '{}', '{}', 'inherit', 'discard_later', 60, 0, 0, 1, 1, false, 'enabled', 1, 9000000000106000001, 9000000000106000001, NULL, NULL, NULL),
  (9000000000311000012, 'vogo_test', 9000000000301000001, 9000000000101000005, 'vt_' || repeat('b', 61), '租户测试-' || repeat('长', 123),
   '', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'http',
   '{"url": "https://example.com/", "method": "GET", "headers": {}, "body": ""}',
   '{}', '{}', 'inherit', 'inherit', 0, 0, 0, 1, 1, false, 'disabled', 1, 9000000000106000005, 9000000000106000005, NULL, NULL, NULL),
  (9000000000311000013, 'vogo_test', 9000000000301000001, 9000000000101000002, 'vt_job_python_selector', '租户测试-按标签选择 Agent',
   '只分给标签 zone=cn-east 的节点', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'python',
   '{"script": "example_echo", "params": {"message": "按标签选择"}}',
   '{}', '{"zone": "cn-east"}', 'first', 'inherit', 60, 0, 0, 1, 1, false, 'enabled', 1, 9000000000106000002, 9000000000106000002, NULL, NULL, NULL),
  (9000000000311000014, 'vogo_test', 9000000000301000010, 9000000000101000005, 'vt_job_go_staging', '租户测试-预发环境 Go 任务',
   '在预发运行环境执行', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'go',
   '{"script": "example_echo", "params": {"message": "预发环境"}}',
   '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, false, 'enabled', 1, 9000000000106000005, 9000000000106000005, NULL, NULL, NULL),
  (9000000000311000015, 'vogo_test', 9000000000301000001, 9000000000101000004, 'vt_job_python_unreported', '租户测试-脚本未上报（编辑时选不到）',
   '运行环境里没有 Agent 报过 python/not_reported_script；停用', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'python',
   '{"script": "not_reported_script", "params": {}}',
   '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, false, 'disabled', 1, 9000000000106000004, 9000000000106000004, NULL, NULL, NULL),
  (9000000000311000016, 'vogo_test', 9000000000301000001, 9000000000101000001, 'vt_job_http_failover', '租户测试-故障转移路由',
   '总公司的任务，路由故障转移、阻塞串行', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'http',
   '{"url": "https://example.com/vogo-test/failover", "method": "DELETE", "headers": {}, "body": ""}',
   '{}', '{}', 'failover', 'serial', 30, 1, 5, 1, 1, false, 'enabled', 1, 9000000000106000006, 9000000000106000006, NULL, NULL, NULL);
-- 批量任务：部门轮流放在研发中心、后端组、前端组、市场部，创建人是对应部门的测试账号；每 3 个里 1 个停用
INSERT INTO shared.job_definition (id, tenant_id, runtime_environment_id, dept_id, code, name, description, schedule_type, cron_expression,
                                   timezone, interval_seconds, next_trigger_at, misfire_policy, handler_type, handler_params, secret_params,
                                   agent_selector, route_strategy, block_strategy, timeout_seconds, retry_count, retry_interval_seconds,
                                   shard_count, max_concurrency, api_trigger_enabled, status, version, created_by, updated_by)
SELECT 9000000000311000100 + g, 'vogo_test', 9000000000301000001, 9000000000101000002 + (g % 4),
       'vt_job_bulk_' || lpad(g::text, 3, '0'), '租户测试-批量任务' || lpad(g::text, 3, '0'), '翻页和数据权限用',
       CASE WHEN g % 3 = 0 THEN 'cron' ELSE 'none' END, CASE WHEN g % 3 = 0 THEN '0 0 2 * * *' ELSE '' END,
       'Asia/Shanghai', 0, NULL, 'ignore', 'http',
       jsonb_build_object('url', 'https://example.com/vogo-test/bulk/' || lpad(g::text, 3, '0'), 'method', 'GET', 'headers', '{}'::jsonb, 'body', ''),
       '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, false, CASE WHEN g % 3 = 0 THEN 'disabled' ELSE 'enabled' END, 1,
       9000000000106000002 + (g % 4), 9000000000106000002 + (g % 4)
  FROM generate_series(1, 30) g;

-- 6.8 任务依赖（vogo_test）
INSERT INTO shared.job_dependency (id, tenant_id, parent_job_id, child_job_id, condition, sort, status, created_by, updated_by,
                                   deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000312000001, 'vogo_test', 9000000000311000001, 9000000000311000008, 'success', 0, 'enabled', 9000000000106000002, 9000000000106000002, NULL, NULL, NULL),
  (9000000000312000002, 'vogo_test', 9000000000311000002, 9000000000311000009, 'failure', 0, 'enabled', 9000000000106000003, 9000000000106000003, NULL, NULL, NULL),
  (9000000000312000003, 'vogo_test', 9000000000311000007, 9000000000311000008, 'completed', 1, 'disabled', 9000000000106000002, 9000000000106000002, NULL, NULL, NULL),
  (9000000000312000004, 'vogo_test', 9000000000311000001, 9000000000311000010, 'success', 0, 'enabled', 9000000000106000004, 9000000000106000004,
   9000000000106000004, now() - interval '1 day', 9000000000999000301);

-- 6.9 告警规则（vogo_test）：接收人为空数组（接收人是信封密文，见开头说明），编辑时要重新填写接收人
INSERT INTO shared.job_alert_rule (id, tenant_id, job_id, name, event_types, channel, receivers, cooldown_seconds, status,
                                   created_by, updated_by, deleted_by, deleted_at)
VALUES
  (9000000000317000001, 'vogo_test', 0, '租户测试-全局失败告警', '["failed", "timed_out"]', 'inbox', '[]', 300, 'enabled',
   9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000317000002, 'vogo_test', 9000000000311000002, '租户测试-Python 任务超时告警', '["timed_out"]', 'email', '[]', 600, 'disabled',
   9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000317000003, 'vogo_test', 9000000000311000001, '租户测试-已删除告警规则', '["failed"]', 'webhook', '[]', 300, 'disabled',
   9000000000106000001, 9000000000106000001, 9000000000106000001, now() - interval '1 day'),
  (9000000000317000004, 'vogo_test', 9000000000311000007, '租户测试-' || repeat('警', 123), '["failed"]', 'inbox', '[]', 60, 'enabled',
   9000000000106000001, 9000000000106000001, NULL, NULL);

-- ----------------------------------------------------------------------------
-- 6.10 平台租户 default：运行环境、节点、票据、诊断、任务、依赖、告警规则
-- ----------------------------------------------------------------------------
SET LOCAL app.tenant_id = 'default';

INSERT INTO shared.agent_runtime_environment (id, tenant_id, code, name, description, is_default, status, created_by, updated_by,
                                              deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000301500010, 'default', 'vd_env_staging', '平台测试-预发环境', '平台侧预发环境', false, 'enabled', 1, 1, NULL, NULL, NULL),
  (9000000000301500011, 'default', 'vd_env_deleted', '平台测试-已删除环境', '在回收站里', false, 'enabled', 1, 1, 1, now() - interval '1 day', 9000000000999500302);
INSERT INTO shared.agent_configuration (id, tenant_id, runtime_environment_id, agent_type, route_strategy, block_strategy, max_concurrency,
                                        settings, revision, status, created_by, updated_by, deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000302500010, 'default', 9000000000301500010, 'task', 'round_robin', 'serial', 50,
   '{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}', 1, 'enabled', 1, 1, NULL, NULL, NULL),
  (9000000000302500011, 'default', 9000000000301500011, 'task', 'round_robin', 'serial', 100,
   '{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}', 1, 'enabled', 1, 1, 1, now() - interval '1 day', 9000000000999500302);

INSERT INTO shared.agent_node (id, tenant_id, runtime_environment_id, machine_id, agent_type, agent_id, name, token_id, secret_hash,
                               hostname, ip, version, os, arch, labels, capabilities, scripts, total_slots, available_slots,
                               config_revision, status, drain_requested, registered_at, last_seen_at, credential_expires_at,
                               certificate_fingerprint)
VALUES
  (9000000000304500001, 'default', 1500001, 'vd-machine-01', 'task', 'vd-agent-offline-01', '平台测试-离线节点',
   'vd-placeholder-token-001', repeat('0', 64), 'vd-host-01', '10.0.0.21', '1.0.0-test', 'linux', 'amd64',
   '{"zone": "platform"}', '["go", "http", "python"]',
   '[{"type": "python", "name": "example_echo", "description": "示例：把收到的参数原样打印出来，用来测试整条执行流程；参数 fail 为 true 时按失败退出", "timeoutSeconds": 60,
      "params": [{"name": "message", "type": "string", "required": true, "maxLength": 200, "description": "要打印的文字"},
                 {"name": "repeat", "type": "integer", "min": 1, "max": 10, "description": "重复打印的次数，默认 1"},
                 {"name": "password", "type": "string", "maxLength": 200, "description": "演示加密参数：输出里会被遮成 ******"},
                 {"name": "fail", "type": "boolean", "description": "为 true 时按失败退出"}],
      "digest": "fc631ffba0b99e85a926f539439d616fd2cdcc572ae5df9a91b7a8e1eeab4ac7"},
     {"type": "go", "name": "example_echo", "description": "示例：把收到的参数原样打印出来，用来测试整条执行流程；参数 fail 为 true 时按失败退出", "timeoutSeconds": 60,
      "params": [{"name": "message", "type": "string", "required": true, "maxLength": 200, "description": "要打印的文字"},
                 {"name": "repeat", "type": "integer", "min": 1, "max": 10, "description": "重复打印的次数，默认 1"},
                 {"name": "password", "type": "string", "maxLength": 200, "description": "演示加密参数：输出里会被遮成 ******"},
                 {"name": "fail", "type": "boolean", "description": "为 true 时按失败退出"}]}]',
   2, 0, 1, 'offline', false, now() - interval '3 days', now() - interval '2 hours', now() + interval '300 days', ''),
  (9000000000304500002, 'default', 1500001, 'vd-machine-02', 'task', 'vd-agent-disabled-02', '平台测试-停用节点',
   'vd-placeholder-token-002', repeat('0', 64), 'vd-host-02', '10.0.0.22', '1.0.0-test', 'linux', 'amd64',
   '{}', '["http"]', '[]', 1, 0, 1, 'disabled', false, now() - interval '6 days', now() - interval '5 days', now() + interval '300 days', '');

-- default 的节点不建定位行（public.agent_identity_locator）：定位行主键是字符串 token_id、tenant_id 是 default，
-- 清理 SQL 的 b、c、c2 三步都删不到它。节点列表、启停、排空、删除都不依赖定位行（找不到时更新 0 行），只影响 Agent 接入，
-- 而测试节点本来就不能接入。

INSERT INTO shared.agent_enrollment_ticket (id, tenant_id, runtime_environment_id, configuration_id, token_hash, expires_at, status,
                                            used_at, used_machine_id, used_agent_id, created_by, updated_by)
VALUES
  (9000000000303500001, 'default', 1500001, 1500101, encode(sha256(convert_to('vogo-test-ticket-500001', 'UTF8')), 'hex'),
   now() - interval '3 days' + interval '1 hour', 'consumed', now() - interval '3 days', 'vd-machine-01', 'vd-agent-offline-01', 1, 1),
  (9000000000303500002, 'default', 1500001, 1500101, encode(sha256(convert_to('vogo-test-ticket-500002', 'UTF8')), 'hex'),
   now() - interval '2 days', 'expired', NULL, '', '', 1, 1);

INSERT INTO shared.agent_diagnostic_sample (id, tenant_id, runtime_environment_id, node_id, agent_type, collected_at, cpu_percent,
                                            memory_bytes, heap_bytes, disk_free_bytes, goroutines, gc_pause_ns, open_fds, running_tasks,
                                            queue_depth, spool_bytes, outbox_items, dead_letter_items, reconnect_count, websocket_rtt_ms,
                                            handler_metrics)
SELECT 9000000000307500000 + g, 'default', 1500001, 9000000000304500001, 'task',
       now() - interval '2 hours' - g * interval '10 minutes', round((2 + g)::numeric, 3), 50000000, 18000000, 40000000000, 16, 200000 * g,
       22, 0, 0, 0, 0, 0, 0, 12,
       jsonb_build_object('availableSlots', 2, 'draining', false, 'effectiveConcurrency', 2, 'packagedSlots', 2, 'spoolItems', 0,
                          'completionPendingBytes', 0, 'handlers', '{}'::jsonb, '__vogoUnavailableMetrics', '[]'::jsonb)
  FROM generate_series(1, 5) g;

-- 性能诊断记录：Server 目标只属于平台（target_id 是 Server 的雪花节点号，这里用一个不在运行的节点号 1023）；另有一条 Agent 目标
INSERT INTO shared.diagnostic_capture (id, tenant_id, target_type, target_id, target_name, profile_types, seconds, status, error_key,
                                       error_params, error_text, size, sha256, received_bytes, next_seq, deadline, started_at, finished_at,
                                       created_by, created_at, updated_at)
VALUES
  (9000000000308500001, 'default', 'server', '1023', '平台测试-Server 实例', '["cpu", "heap", "goroutine"]', 30, 'failed',
   'diagnostics.error_collect_failed', '{}', '', 0, '', 0, 0, now() - interval '1 day' + interval '274 seconds',
   now() - interval '1 day' + interval '1 second', now() - interval '1 day' + interval '35 seconds', 1, now() - interval '1 day', now() - interval '1 day' + interval '35 seconds'),
  (9000000000308500002, 'default', 'server', '1023', '平台测试-Server 实例', '["heap"]', 0, 'pending',
   '', '{}', '', 0, '', 0, 0, now() - interval '12 hours' + interval '240 seconds', NULL, NULL, 1, now() - interval '12 hours', now() - interval '12 hours'),
  (9000000000308500003, 'default', 'agent', '9000000000304500001', '平台测试-离线节点', '["goroutine"]', 0, 'failed',
   'diagnostics.error_agent_rejected', '{}', 'profiling disabled by local config', 0, '', 0, 0, now() - interval '8 hours' + interval '240 seconds',
   now() - interval '8 hours' + interval '1 second', now() - interval '8 hours' + interval '2 seconds', 1, now() - interval '8 hours', now() - interval '8 hours' + interval '2 seconds'),
  (9000000000308500004, 'default', 'server', '1023', '平台测试-Server 实例', '["block"]', 10, 'collecting',
   '', '{}', '', 0, '', 2048, 1, now() - interval '4 hours' + interval '250 seconds', now() - interval '4 hours' + interval '2 seconds', NULL,
   1, now() - interval '4 hours', now() - interval '4 hours' + interval '20 seconds');
-- 主键 (tenant_id, capture_id, seq) 里的 capture_id 在保留区间，清理 SQL 的 c2 步会删掉这一行
INSERT INTO shared.diagnostic_capture_chunk (tenant_id, capture_id, seq, data)
VALUES ('default', 9000000000308500004, 0, convert_to(repeat('d', 2048), 'UTF8'));

INSERT INTO shared.job_definition (id, tenant_id, runtime_environment_id, dept_id, code, name, description, schedule_type, cron_expression,
                                   timezone, interval_seconds, next_trigger_at, misfire_policy, handler_type, handler_params, secret_params,
                                   agent_selector, route_strategy, block_strategy, timeout_seconds, retry_count, retry_interval_seconds,
                                   shard_count, max_concurrency, api_trigger_enabled, status, version, created_by, updated_by,
                                   deleted_by, deleted_at, delete_batch_id)
VALUES
  (9000000000311500001, 'default', 1500001, 9000000000101500001, 'vd_job_http_api', '平台测试-HTTP 接口触发任务',
   '开放接口触发用（API 管理的测试数据引用它）；不调度', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'http',
   '{"url": "https://example.com/vogo-platform/api", "method": "POST", "headers": {"Content-Type": "application/json"}, "body": "{\"source\":\"default\"}"}',
   '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, true, 'enabled', 1, 9000000000106500001, 9000000000106500001, NULL, NULL, NULL),
  (9000000000311500002, 'default', 1500001, 9000000000101500002, 'vd_job_python_echo', '平台测试-Python 示例脚本',
   '运行内置脚本 python/example_echo', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'python',
   '{"script": "example_echo", "params": {"message": "平台测试-Python 示例"}}',
   '{}', '{}', 'inherit', 'inherit', 120, 0, 0, 1, 1, false, 'enabled', 1, 9000000000106500002, 9000000000106500002, NULL, NULL, NULL),
  (9000000000311500003, 'default', 1500001, 9000000000101500003, 'vd_job_go_cron_disabled', '平台测试-停用的 Go 定时任务',
   '每天 04:00；停用中', 'cron', '0 0 4 * * *', 'Asia/Shanghai', 0, NULL, 'ignore', 'go',
   '{"script": "example_echo", "params": {"message": "平台测试-Go 示例"}}',
   '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, false, 'disabled', 2, 9000000000106500003, 9000000000106500003, NULL, NULL, NULL),
  (9000000000311500004, 'default', 1500001, 9000000000101500001, 'vd_job_deleted', '平台测试-已删除任务',
   '在回收站里', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'http',
   '{"url": "https://example.com/vogo-platform/deleted", "method": "GET", "headers": {}, "body": ""}',
   '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, false, 'disabled', 1, 9000000000106500001, 9000000000106500001,
   1, now() - interval '1 day', 9000000000999500301),
  (9000000000311500005, 'default', 9000000000301500010, 9000000000101500001, 'vd_job_staging', '平台测试-预发环境 HTTP 任务',
   '在平台预发运行环境执行（这个环境没有节点）', 'none', '', 'Asia/Shanghai', 0, NULL, 'ignore', 'http',
   '{"url": "https://example.com/vogo-platform/staging", "method": "GET", "headers": {}, "body": ""}',
   '{}', '{}', 'inherit', 'inherit', 60, 0, 0, 1, 1, false, 'enabled', 1, 9000000000106500001, 9000000000106500001, NULL, NULL, NULL);

INSERT INTO shared.job_dependency (id, tenant_id, parent_job_id, child_job_id, condition, sort, status, created_by, updated_by)
VALUES (9000000000312500001, 'default', 9000000000311500001, 9000000000311500005, 'completed', 0, 'enabled', 9000000000106500001, 9000000000106500001);

INSERT INTO shared.job_alert_rule (id, tenant_id, job_id, name, event_types, channel, receivers, cooldown_seconds, status, created_by, updated_by)
VALUES (9000000000317500001, 'default', 0, '平台测试-全局失败告警', '["failed", "timed_out"]', 'inbox', '[]', 300, 'enabled', 1, 1);

-- ----------------------------------------------------------------------------
-- 6.11 执行记录、分片、尝试、日志（两个租户）
--      先在临时表里写执行计划（每行一次执行：任务、终态、触发方式、多少小时前、分片数、哪个分片失败及尝试次数、分给哪个节点），
--      再按计划生成执行、分片、尝试和日志，保证四张表互相一致：
--        分片状态：执行成功则全部成功；执行失败则 fail_shard 那片失败、其余成功；超时、取消、跳过只有一片，状态同执行。
--        尝试：失败分片有 fail_attempts 次尝试，前面的都是失败且可重试（retry_of 指向上一次），最后一次是分片的终态；其余分片 1 次。
--        执行汇总 result 按 execution_result.go 的规则从分片结果生成（单分片直接是分片摘要，多分片是 shards 数组）。
--      编号：执行 313 的序号即计划序号；分片 314 = 序号×10+分片号；尝试 315 = 序号×100+分片号×10+尝试号；
--            日志 316 = 尝试序号×10+行号（default 的序号都从 500000 起，换算时先减 500000 再加回）。
-- ----------------------------------------------------------------------------
CREATE TEMP TABLE IF NOT EXISTS vt_job_exec_plan (
    tenant_id varchar(32), n bigint, job_n bigint, status text, trigger_type text, requested_by bigint, parent_n bigint,
    hours_ago numeric, total_shards int, fail_shard int, fail_attempts int, agent_n bigint, err text, with_logs boolean) ON COMMIT DROP;

INSERT INTO vt_job_exec_plan VALUES
  ('vogo_test',  1,   1, 'succeeded', 'api',            NULL,                 NULL, 1.5,  1, -1, 1, 1, '', true),
  ('vogo_test',  2,   1, 'succeeded', 'manual',         9000000000106000002,  NULL, 2,    1, -1, 1, 2, '', true),
  ('vogo_test',  3,   2, 'failed',    'manual',         9000000000106000003,  NULL, 3,    1,  0, 2, 1, 'example_echo failed on request', true),
  ('vogo_test',  4,   2, 'succeeded', 'manual',         9000000000106000003,  NULL, 4,    1, -1, 1, 1, '', true),
  ('vogo_test',  5,   3, 'succeeded', 'cron',           NULL,                 NULL, 26,   1, -1, 1, 2, '', true),
  ('vogo_test',  6,   3, 'timed_out', 'manual',         9000000000106000004,  NULL, 5,    1, -1, 1, 1, 'job.reason_execution_timeout', true),
  ('vogo_test',  7,   7, 'succeeded', 'manual',         9000000000106000002,  NULL, 6,    3, -1, 1, 1, '', true),
  ('vogo_test',  8,   7, 'failed',    'manual',         9000000000106000002,  NULL, 7,    3,  2, 3, 2, 'HTTP 503 Service Unavailable', true),
  ('vogo_test',  9,   8, 'succeeded', 'parent',         NULL,                 1,    1.4,  1, -1, 1, 1, '', true),
  ('vogo_test', 10,   9, 'cancelled', 'parent',         NULL,                 3,    2.9,  1, -1, 1, 2, '租户测试-手动取消：参数需要调整', true),
  ('vogo_test', 11,  11, 'skipped',   'manual',         9000000000106000001,  NULL, 8,    1, -1, 1, 0, 'job.reason_discard_later', false),
  ('vogo_test', 12,   2, 'succeeded', 'retry',          9000000000106000003,  3,    2.5,  1, -1, 1, 1, '', true),
  ('vogo_test', 13,  10, 'succeeded', 'manual',         9000000000106000004,  NULL, 30,   1, -1, 1, 1, '', true),
  ('vogo_test', 14,  13, 'succeeded', 'manual',         9000000000106000002,  NULL, 9,    1, -1, 1, 1, '', true),
  ('vogo_test', 15,  14, 'failed',    'manual',         9000000000106000005,  NULL, 10,   1,  0, 1, 8, 'dial tcp 10.20.0.99:443: connection refused', true),
  ('vogo_test', 16,  16, 'cancelled', 'manual',         9000000000106000006,  NULL, 11,   1, -1, 1, 1, '租户测试-手动取消', true),
  ('vogo_test', 17,   5, 'succeeded', 'fixed_interval', NULL,                 NULL, 50,   1, -1, 1, 1, '', true),
  ('default', 500001, 500001, 'succeeded', 'api',       NULL,                 NULL, 1,    1, -1, 1, 500001, '', true),
  ('default', 500002, 500002, 'failed',    'manual',    9000000000106500002,  NULL, 2,    1,  0, 1, 500001, 'example_echo failed on request', true),
  ('default', 500003, 500002, 'succeeded', 'manual',    9000000000106500002,  NULL, 3,    1, -1, 1, 500001, '', true),
  ('default', 500004, 500003, 'timed_out', 'cron',      NULL,                 NULL, 20,   1, -1, 1, 500001, 'job.reason_execution_timeout', true),
  ('default', 500005, 500004, 'cancelled', 'manual',    9000000000106500001,  NULL, 30,   1, -1, 1, 500001, '平台测试-手动取消', false);
-- 测试租户的 30 条批量执行：每个批量任务一条，终态轮流成功、失败、超时、取消，分布在最近 4 天
INSERT INTO vt_job_exec_plan
SELECT 'vogo_test', 100 + g, 100 + g, (ARRAY['succeeded', 'failed', 'timed_out', 'cancelled'])[g % 4 + 1], 'manual',
       9000000000106000002 + (g % 4), NULL, 12 + g * 3, 1, CASE WHEN g % 4 = 1 THEN 0 ELSE -1 END, 1, 1 + g % 2,
       (ARRAY['', 'HTTP 500 Internal Server Error', 'job.reason_execution_timeout', '租户测试-批量取消'])[g % 4 + 1], false
  FROM generate_series(1, 30) g;

-- 按计划生成四张表。这里用一个匿名块依次切换到两个租户上下文（set_config 第三个参数 true 只在本事务有效，
-- 与 SET LOCAL app.tenant_id 相同），每个租户只写自己的行，满足 FORCE ROW LEVEL SECURITY。
DECLARE
    tenant_ctx text;
BEGIN
    FOREACH tenant_ctx IN ARRAY ARRAY['vogo_test', 'default'] LOOP
        PERFORM set_config('app.tenant_id', tenant_ctx, true);

        -- 关联分片的子查询直接指定 tenant_ctx，让 PostgreSQL 在规划时排除其他租户的分区。
        -- 分片
        INSERT INTO shared.job_execution_shard (id, tenant_id, execution_id, shard_index, shard_total, shard_param, preferred_agent_id,
                                                assigned_agent_id, status, current_attempt, result, error_message, started_at, finished_at,
                                                created_at, updated_at)
        SELECT 9000000000314000000 + x.base + (p.n - x.base) * 10 + s.idx, p.tenant_id, 9000000000313000000 + p.n, s.idx, p.total_shards,
               jsonb_build_object('index', s.idx, 'total', p.total_shards), NULL,
               CASE WHEN p.agent_n > 0 THEN 9000000000304000000 + CASE WHEN p.total_shards > 1 AND s.idx % 2 = 1 AND p.tenant_id = 'vogo_test'
                                                                       THEN 2 ELSE p.agent_n END END,
               st.shard_status, st.attempts,
               CASE WHEN st.shard_status = 'skipped' THEN '{}'::jsonb
                    ELSE jsonb_build_object('output', st.output, 'exitCode', st.exit_code) END,
               CASE WHEN st.shard_status = 'succeeded' THEN '' ELSE p.err END,
               CASE WHEN st.shard_status = 'skipped' THEN NULL ELSE t.started END,
               t.finished + (st.attempts - 1) * interval '15 seconds', t.created, t.finished + (st.attempts - 1) * interval '15 seconds'
          FROM vt_job_exec_plan p
         CROSS JOIN LATERAL (SELECT CASE WHEN p.tenant_id = 'default' THEN 500000 ELSE 0 END AS base) x
         CROSS JOIN LATERAL generate_series(0, p.total_shards - 1) s(idx)
         CROSS JOIN LATERAL (
               SELECT now() - p.hours_ago * interval '1 hour' AS created,
                      now() - p.hours_ago * interval '1 hour' + interval '2 seconds' AS started,
                      now() - p.hours_ago * interval '1 hour' + CASE WHEN p.status = 'skipped' THEN interval '0 seconds'
                                                                    WHEN p.status = 'timed_out' THEN interval '122 seconds'
                                                                    ELSE interval '8 seconds' + (p.n % 7) * interval '1 second' END AS finished) t
         CROSS JOIN LATERAL (
               SELECT CASE WHEN p.status = 'failed' AND s.idx <> p.fail_shard THEN 'succeeded' ELSE p.status END AS shard_status,
                      CASE WHEN s.idx = p.fail_shard THEN p.fail_attempts ELSE 1 END AS attempts) st0
         CROSS JOIN LATERAL (
               SELECT st0.shard_status, st0.attempts,
                      CASE st0.shard_status WHEN 'succeeded' THEN format('example_echo shard %s/%s%s租户测试输出', s.idx, p.total_shards, E'\n')
                                            ELSE '' END AS output,
                      CASE st0.shard_status WHEN 'succeeded' THEN 0 WHEN 'failed' THEN 1 END AS exit_code) st
         WHERE p.tenant_id = tenant_ctx;

        -- 尝试：失败分片前几次是可重试的失败，最后一次是分片终态
        INSERT INTO shared.job_execution_attempt (id, tenant_id, execution_id, shard_id, attempt_no, agent_id, retry_of, status, available_at,
                                                  lease_token, lease_expires_at, dispatched_at, acknowledged_at, started_at, last_heartbeat_at,
                                                  finished_at, exit_code, retryable, result, error_message, agent_version, script_digest,
                                                  created_at, updated_at)
        SELECT 9000000000315000000 + x.base + (p.n - x.base) * 100 + sh.shard_index * 10 + a.no, sh.tenant_id, sh.execution_id, sh.id, a.no,
               sh.assigned_agent_id,
               CASE WHEN a.no > 1 THEN 9000000000315000000 + x.base + (p.n - x.base) * 100 + sh.shard_index * 10 + a.no - 1 END,
               a.status,
               sh.created_at + (a.no - 1) * interval '15 seconds',
               CASE WHEN a.status = 'skipped' THEN 0 ELSE (p.n - x.base) * 100 + sh.shard_index * 10 + a.no END,
               NULL,
               CASE WHEN a.status = 'skipped' THEN NULL ELSE sh.created_at + (a.no - 1) * interval '15 seconds' + interval '1 second' END,
               CASE WHEN a.status = 'skipped' THEN NULL ELSE sh.created_at + (a.no - 1) * interval '15 seconds' + interval '1500 milliseconds' END,
               CASE WHEN a.status = 'skipped' THEN NULL ELSE sh.created_at + (a.no - 1) * interval '15 seconds' + interval '2 seconds' END,
               CASE WHEN a.status = 'skipped' THEN NULL ELSE sh.finished_at - (sh.current_attempt - a.no) * interval '15 seconds' - interval '1 second' END,
               sh.finished_at - (sh.current_attempt - a.no) * interval '15 seconds',
               CASE a.status WHEN 'succeeded' THEN 0 WHEN 'failed' THEN 1 END,
               a.status <> 'skipped',
               CASE WHEN a.status = 'skipped' THEN '{}'::jsonb
                    ELSE jsonb_build_object('output', CASE WHEN a.status = 'succeeded' THEN sh.result ->> 'output' ELSE '' END,
                                            'exitCode', CASE a.status WHEN 'succeeded' THEN 0 WHEN 'failed' THEN 1 END) END,
               CASE WHEN a.status = 'succeeded' THEN '' ELSE p.err END,
               CASE WHEN a.status = 'skipped' THEN '' ELSE '1.0.0-test' END,
               CASE WHEN j.handler_type = 'python' AND a.status <> 'skipped'
                    THEN 'fc631ffba0b99e85a926f539439d616fd2cdcc572ae5df9a91b7a8e1eeab4ac7' ELSE '' END,
               sh.created_at, sh.updated_at
          FROM vt_job_exec_plan p
         CROSS JOIN LATERAL (SELECT CASE WHEN p.tenant_id = 'default' THEN 500000 ELSE 0 END AS base) x
          JOIN shared.job_execution_shard sh ON sh.tenant_id = p.tenant_id AND sh.execution_id = 9000000000313000000 + p.n
          JOIN shared.job_definition j ON j.tenant_id = p.tenant_id AND j.id = 9000000000311000000 + p.job_n
         CROSS JOIN LATERAL (
               SELECT g AS no, CASE WHEN g < sh.current_attempt THEN 'failed' ELSE sh.status END AS status
                 FROM generate_series(1, sh.current_attempt) g) a
         WHERE p.tenant_id = tenant_ctx;

        -- 日志：with_logs 的执行，每次非跳过的尝试写 stdout 两行，失败、超时、取消再写一行 stderr
        INSERT INTO shared.job_log_chunk (id, tenant_id, execution_id, shard_id, attempt_id, seq, stream, level, content, logged_at, created_at)
        SELECT 9000000000316000000 + x.base + (att.id - 9000000000315000000 - x.base) * 10 + l.seq, att.tenant_id, att.execution_id, att.shard_id, att.id,
               l.seq, l.stream, l.level, l.content, att.started_at + l.seq * interval '1 second', att.started_at + l.seq * interval '1 second'
          FROM vt_job_exec_plan p
         CROSS JOIN LATERAL (SELECT CASE WHEN p.tenant_id = 'default' THEN 500000 ELSE 0 END AS base) x
          JOIN shared.job_execution_attempt att ON att.tenant_id = p.tenant_id AND att.execution_id = 9000000000313000000 + p.n
          JOIN shared.job_definition j ON j.tenant_id = p.tenant_id AND j.id = 9000000000311000000 + p.job_n
         CROSS JOIN LATERAL (
               VALUES (1, 'stdout', 'info', CASE WHEN j.handler_type = 'http'
                                                 THEN format('%s %s', j.handler_params ->> 'method', j.handler_params ->> 'url')
                                                 ELSE format('%s/%s 第 %s 次尝试开始', j.handler_type, j.handler_params ->> 'script', att.attempt_no) END),
                      (2, 'stdout', 'info', COALESCE(j.handler_params #>> '{params,message}', '收到响应')),
                      (3, 'stderr', CASE WHEN att.status = 'failed' THEN 'error' ELSE 'warn' END,
                       CASE att.status WHEN 'failed' THEN p.err WHEN 'timed_out' THEN '执行超过超时时间，已结束' ELSE '收到取消请求，已停止' END)
               ) AS l(seq, stream, level, content)
         WHERE p.tenant_id = tenant_ctx AND p.with_logs AND att.status <> 'skipped' AND (l.seq < 3 OR att.status <> 'succeeded');

        -- 尝试的已写日志字节数（内容字节 + 每块 256 字节开销，见 agent_log.go）
        UPDATE shared.job_execution_attempt att
           SET log_bytes = lb.bytes
          FROM (SELECT attempt_id, sum(octet_length(content) + 256) AS bytes FROM shared.job_log_chunk
                 WHERE tenant_id = tenant_ctx AND id >= 9000000000316000000 GROUP BY attempt_id) lb
         WHERE att.tenant_id = tenant_ctx AND att.id = lb.attempt_id;

        -- 执行：快照按 definitionSnapshot 从任务复制（不含描述，路由继承时取运行环境配置的路由），触发参数只能是 {}
        INSERT INTO shared.job_execution (id, tenant_id, job_id, runtime_environment_id, parent_execution_id, job_code, job_name, trigger_type,
                                          trigger_key, status, definition_snapshot, trigger_params, result, error_message, progress,
                                          total_shards, success_shards, failed_shards, scheduled_at, triggered_at, started_at, finished_at,
                                          timeout_at, requested_by, script_dependents_allowed, cancel_requested_at, trace_id, created_at, updated_at)
        SELECT 9000000000313000000 + p.n, p.tenant_id, j.id, j.runtime_environment_id,
               CASE WHEN p.parent_n IS NOT NULL THEN 9000000000313000000 + p.parent_n END,
               j.code, j.name, p.trigger_type,
               p.trigger_type || ':' || j.id || ':' || CASE WHEN p.tenant_id = 'default' THEN 'vd' ELSE 'vt' END || '-testdata-' || p.n,
               p.status,
               jsonb_build_object('id', j.id, 'runtimeEnvironmentId', j.runtime_environment_id, 'deptId', j.dept_id, 'createdBy', j.created_by,
                                  'code', j.code, 'name', j.name, 'scheduleType', j.schedule_type, 'cronExpression', j.cron_expression,
                                  'timezone', j.timezone, 'intervalSeconds', j.interval_seconds, 'misfirePolicy', j.misfire_policy,
                                  'handlerType', j.handler_type, 'handlerParams', j.handler_params, 'agentSelector', j.agent_selector,
                                  'routeStrategy', CASE WHEN j.route_strategy = 'inherit' THEN COALESCE(c.route_strategy, 'round_robin') ELSE j.route_strategy END,
                                  'blockStrategy', j.block_strategy, 'timeoutSeconds', j.timeout_seconds, 'retryCount', j.retry_count,
                                  'retryIntervalSeconds', j.retry_interval_seconds, 'shardCount', j.shard_count,
                                  'maxConcurrency', j.max_concurrency, 'version', j.version),
               '{}'::jsonb,
               CASE WHEN p.total_shards = 1 THEN
                        (SELECT CASE WHEN sh.status = 'skipped' THEN '{}'::jsonb ELSE jsonb_strip_nulls(sh.result) END
                           FROM shared.job_execution_shard sh WHERE sh.tenant_id = tenant_ctx AND sh.execution_id = 9000000000313000000 + p.n)
                    ELSE jsonb_build_object('shards',
                        (SELECT jsonb_agg(jsonb_strip_nulls(sh.result) || jsonb_build_object('index', sh.shard_index, 'status', sh.status) ORDER BY sh.shard_index)
                           FROM shared.job_execution_shard sh WHERE sh.tenant_id = tenant_ctx AND sh.execution_id = 9000000000313000000 + p.n))
               END,
               p.err, 100, p.total_shards,
               (SELECT count(*) FROM shared.job_execution_shard sh WHERE sh.tenant_id = tenant_ctx AND sh.execution_id = 9000000000313000000 + p.n AND sh.status = 'succeeded'),
               (SELECT count(*) FROM shared.job_execution_shard sh WHERE sh.tenant_id = tenant_ctx AND sh.execution_id = 9000000000313000000 + p.n AND sh.status IN ('failed', 'timed_out')),
               CASE WHEN p.trigger_type IN ('cron', 'fixed_interval', 'fixed_delay') THEN date_trunc('minute', now() - p.hours_ago * interval '1 hour') END,
               now() - p.hours_ago * interval '1 hour',
               CASE WHEN p.status = 'skipped' THEN NULL ELSE now() - p.hours_ago * interval '1 hour' + interval '2 seconds' END,
               (SELECT max(sh.finished_at) FROM shared.job_execution_shard sh WHERE sh.tenant_id = tenant_ctx AND sh.execution_id = 9000000000313000000 + p.n),
               CASE WHEN j.timeout_seconds > 0 AND p.status <> 'skipped'
                    THEN now() - p.hours_ago * interval '1 hour' + interval '2 seconds' + j.timeout_seconds * interval '1 second' END,
               p.requested_by, false,
               CASE WHEN p.status = 'cancelled' THEN now() - p.hours_ago * interval '1 hour' + interval '4 seconds' END,
               CASE WHEN p.trigger_type IN ('manual', 'api', 'retry') THEN 'vogo-testdata-trace-' || p.n ELSE '' END,
               now() - p.hours_ago * interval '1 hour',
               (SELECT max(sh.finished_at) FROM shared.job_execution_shard sh WHERE sh.tenant_id = tenant_ctx AND sh.execution_id = 9000000000313000000 + p.n)
          FROM vt_job_exec_plan p
          JOIN shared.job_definition j ON j.tenant_id = p.tenant_id AND j.id = 9000000000311000000 + p.job_n
          LEFT JOIN shared.agent_configuration c
            ON c.tenant_id = j.tenant_id AND c.runtime_environment_id = j.runtime_environment_id AND c.agent_type = 'task' AND c.deleted_at IS NULL
         WHERE p.tenant_id = tenant_ctx;

        -- 任务的最近触发时间取它最后一次执行的触发时间
        UPDATE shared.job_definition j
           SET last_triggered_at = e.last_at
          FROM (SELECT job_id, max(triggered_at) AS last_at FROM shared.job_execution
                 WHERE tenant_id = tenant_ctx AND id >= 9000000000313000000 GROUP BY job_id) e
         WHERE j.tenant_id = tenant_ctx AND j.id = e.job_id;
    END LOOP;
END;

-- ----------------------------------------------------------------------------
-- 7. 系统监控、操作/登录日志、日志外发、定时任务、存储配置、代码生成
--
--    覆盖的页面和场景:
--      系统监控 → 服务监控 / 监控概览   public.monitor_host_sample：两台测试实例最近 24 小时的趋势（每 2 分钟 / 每 10 分钟一点），
--                                     3 小时前有一个「采集不完整」的样本、一段 Redis 不可用；最新样本正常，概览不显示为故障。
--                                     样本在 public，没有租户列，所有租户的监控页都能看到（与真实采样相同）。
--      系统监控 → 请求分析            shared.monitor_request_bucket：两个租户各一份最近 24 小时的一分钟聚合桶（vogo_test 每 5 分钟、
--                                     default 每 10 分钟一个），含 2xx/4xx/5xx 和慢请求，直方图 10 档与代码一致。
--      系统监控 → 告警事件            shared.monitor_alert_incident：告警中 / 已确认 / 已恢复，vogo_test 30 条可翻页；
--                                     shared.monitor_alert_delivery：站内信已发送、邮件已发送、Webhook 失败（已重试 5 次）、已取消。
--      安全中心 → 操作日志            shared.sys_log：成功 / 失败 / 结果待确认，带变更前后，覆盖不同操作账号的数据范围；
--                                     vogo_test 43 条、default 32 条。
--      安全中心 → 登录日志            shared.sys_login_log：登录成功、密码错误、账号停用、账号锁定、不存在的账号；vogo_test 36 条、default 14 条。
--      系统管理 → 日志外发            shared.log_forward_target：http / elasticsearch / kafka / splunk，全部停用；有最近失败原因的、
--                                     名称满 64 字的；平台目标覆盖「只发平台 / 全部租户 / 只发指定租户 / 排除指定租户」四种范围。
--      系统管理 → 定时任务（平台）    shared.sys_cron + sys_cron_log：启用、停用、处理函数未注册、已删除（回收站）、名称满 128 字、
--                                     25 个批量任务翻页；执行日志有成功、失败、已取消、结果未知（可人工核对）、已核对、重试，共 40 条。
--      系统管理 → 存储配置（平台）    public.sys_storage_config：本地目录启用 / 停用、MinIO 未设密钥、名称满 64 字；
--                                     public.sys_storage_migration：已完成、因目标停用而停止、管理员停止。
--      开发工具 → 代码生成（平台）    shared.gen_codes：指向真实表的配置、指向不存在表的配置、已删除（回收站）、名称取满列宽、
--                                     25 个批量配置翻页。
--
--    固定编号:
--      monitor_host_sample 011: 500001-500720 实例 vd-test-host-01，500801-500944 实例 vd-test-host-02
--      monitor_request_bucket 401: vogo_test 000001 起，default 500001 起
--      monitor_alert_incident 403: vogo_test 000001-000030，default 500001-500003；monitor_alert_delivery 404 同样分段
--      sys_log 405 / sys_login_log 406: vogo_test 000001 起，default 500001 起
--      log_forward_target 407: vogo_test 000001-000004，default 500001-500004
--      sys_cron 408: 500001 启用（年度数据完整性巡检）/ 500002 启用（月度数据完整性巡检）/ 500003 停用 / 500004 处理函数未注册（停用）/
--                    500005 已删除 / 500006 名称满 128 字 / 500101-500125 批量（停用）
--      sys_cron_log 409: 500001 起；gen_codes 410: 500001-500005、500101-500125
--      sys_storage_config 009: 500001-500004；sys_storage_migration 010: 500001-500003
--
--    不会产生后台副作用的做法:
--      * 定时任务：调度器只领取 status=1 且 next_trigger_at 已到期的任务。两个启用的测试任务用年度 / 月度表达式，
--        next_trigger_at 设为下一次自然触发时间（下一年 1 月 1 日 03:00、下月 1 日 04:30），处理函数都是只读的
--        orphan_integrity_scan（只报告孤儿关系，不删数据）；其余测试任务全部停用，也都用这个处理函数
--        （误点「执行一次」或重试也无害），处理函数未注册的任务停用，调度器不碰它。
--        执行日志只造终态 1/2/4/5，不造 0（运行中）和 3（排队中），执行队列不会领取。
--      * 告警：不造告警规则（见下方「没覆盖」），评估任务没有可评估的测试规则，不会产生新事件或投递；
--        投递记录只造 sent、cancelled 和重试次数已满 5 次的 failed，投递任务只领取 queued 和未满 5 次的 failed。
--      * 日志外发：目标全部 enabled=false，外发器只读启用的目标，不会往外发日志，也不会写 log_forward_cursor；
--        地址都在 TEST-NET（203.0.113.0/24），误点「测试」也连不到任何真实服务。
--      * 登录日志：失败记录都在 2 小时以前、来自 203.0.113.x，不计入任何账号当前的失败锁定和验证码阈值（默认 30 分钟窗口、按账号+IP）；
--        成功记录的设备标识为空、IP 是内网地址，测试人员真实登录时不会被判成「新设备 / 异地登录」而发提醒。
--
--    没覆盖的内容及原因:
--      * 告警规则 monitor_alert_rule：接收人列 receivers 存的是用平台主密钥信封加密的 JSON（prepareMonitorAlertRule 对空接收人也加密），
--        SQL 造不出；放一条非信封的值会让「告警规则」列表整页解密失败。告警事件因此挂在规则编号 0 上（规则名显示为空，
--        孤儿巡检对 0 不报），要测规则的新增、编辑、静默、回收站，请在后台手工新建。
--      * 告警投递的接收地址 receiver_ciphertext 是信封密文，测试投递只造终态行、密文留空（详情页只显示脱敏地址，不解密）。
--      * 日志外发的密钥 secret_ciphertext 是信封密文：测试目标都不带密钥（页面显示「未设置密钥」）；需要认证的外发请手工建。
--      * log_forward_cursor：没有 id 列，只有启用的目标发送时才会产生，测试数据不造。
--      * 存储配置的 SecretKey（secret_cipher）是信封密文：只造本地目录和不填密钥的 MinIO / S3 配置；OSS、COS、US3 必须填密钥，不造。
--      * 在线用户来自 Redis 会话、服务监控的实时数值来自进程本身，没有对应的表，不造数据。
--      * 性能剖析 diagnostic_capture 见 Agent 管理一节。
-- ----------------------------------------------------------------------------

-- ============================================================================
-- 7.1 服务监控：主机采样（public，没有租户列）
-- ============================================================================
INSERT INTO public.monitor_host_sample (id, instance_id, sampled_at, available, cpu_percent, memory_total, memory_used, memory_percent,
                                        disk_total, disk_used, disk_percent, network_received_bytes, network_sent_bytes,
                                        process_cpu_percent, process_memory_bytes, goroutine_num, database_available, redis_available,
                                        message, text_params)
SELECT 9000000000011500000 + s.i,
       'vd-test-host-01',
       s.at,
       NOT s.broken,
       CASE WHEN s.broken THEN 0 ELSE round((25 + 15 * sin(s.i / 30.0) + (s.i % 7))::numeric, 3) END,
       17179869184,
       CASE WHEN s.broken THEN 0 ELSE (17179869184 * (0.55 + 0.1 * sin(s.i / 90.0)))::bigint END,
       CASE WHEN s.broken THEN 0 ELSE round((55 + 10 * sin(s.i / 90.0))::numeric, 3) END,
       CASE WHEN s.broken THEN 0 ELSE 536870912000 END,
       CASE WHEN s.broken THEN 0 ELSE 268435456000 + s.i::bigint * 10485760 END,
       CASE WHEN s.broken THEN 0 ELSE round(((268435456000 + s.i::bigint * 10485760) * 100.0 / 536870912000)::numeric, 3) END,
       1073741824 + s.i::bigint * 3145728,
       536870912 + s.i::bigint * 1048576,
       round((3 + 2 * sin(s.i / 15.0) + (s.i % 3))::numeric, 3),
       157286400 + (s.i % 50)::bigint * 1048576,
       120 + (s.i % 40),
       true,
       NOT (s.i BETWEEN 600 AND 615),
       CASE WHEN s.broken THEN 'monitor.sample_issues' ELSE '' END,
       CASE WHEN s.broken THEN '{"issues": [{"key": "monitor.cpu_unavailable"}, {"key": "monitor.disk_unavailable"}]}'::jsonb ELSE '{}'::jsonb END
  FROM (SELECT g AS i, date_trunc('minute', now()) - (720 - g) * interval '2 minutes' AS at, g IN (630, 631) AS broken
          FROM generate_series(1, 720) g) s;
INSERT INTO public.monitor_host_sample (id, instance_id, sampled_at, available, cpu_percent, memory_total, memory_used, memory_percent,
                                        disk_total, disk_used, disk_percent, network_received_bytes, network_sent_bytes,
                                        process_cpu_percent, process_memory_bytes, goroutine_num, database_available, redis_available,
                                        message, text_params)
SELECT 9000000000011500800 + g,
       'vd-test-host-02',
       date_trunc('minute', now()) - (144 - g) * interval '10 minutes',
       true,
       round((60 + 20 * sin(g / 8.0))::numeric, 3),
       8589934592, (8589934592 * (0.7 + 0.15 * sin(g / 12.0)))::bigint, round((70 + 15 * sin(g / 12.0))::numeric, 3),
       107374182400, 96636764160, 90.000,
       2147483648 + g::bigint * 8388608, 1073741824 + g::bigint * 4194304,
       round((12 + 6 * sin(g / 5.0))::numeric, 3), 314572800, 300 + (g % 60),
       true, true, '', '{}'::jsonb
  FROM generate_series(1, 144) g;

-- ============================================================================
-- 7.2 请求分析：一分钟聚合桶（两个租户各一份）
--     直方图上限依次为 10、25、50、100、250、500、1000、2500、5000ms 和更长（telemetryDurationUpperBounds），
--     慢请求是 >= 1000ms（后三档），错误是 5xx，与 monitor_telemetry.go 的聚合方式一致。
--     运行中的 Server 也把平台租户的真实请求按分钟写进这张表，唯一键是（租户、分钟、方法、路由、状态类）。平台侧测试桶
--     用 /admin/vd-test/ 开头的路由，Server 不会注册这样的接口，所以既不会和已有的真实桶撞键，装入后也不会被真实请求累加进去。
--     测试租户是这次新建的，没有真实桶，用真实路由。
-- ============================================================================
SET LOCAL app.tenant_id = 'vogo_test';

WITH points AS (
    SELECT g AS i, date_trunc('minute', now()) - (288 - g) * interval '5 minutes' AS at FROM generate_series(1, 288) g
), routes(k, method, route, status_class, every) AS (
    VALUES (1, 'GET', '/admin/user/list', '2xx', 1),
           (2, 'POST', '/admin/user/update', '2xx', 2),
           (3, 'GET', '/admin/job-center/jobs', '5xx', 6),
           (4, 'GET', '/unmatched', '4xx', 4)
), hist AS (
    SELECT p.at, r.method, r.route, r.status_class, p.i, r.k,
           ARRAY[
             CASE WHEN r.k = 1 THEN 10 + (p.i * 7) % 25 ELSE 2 + (p.i + r.k) % 5 END,
             CASE WHEN r.k = 1 THEN 8 + (p.i * 5) % 20 ELSE 1 + p.i % 4 END,
             4 + (p.i * 3) % 10,
             2 + p.i % 6,
             p.i % 5,
             p.i % 3,
             CASE WHEN p.i % 4 = 0 THEN 1 ELSE 0 END,
             CASE WHEN p.i % 12 = 0 OR r.k = 3 THEN 1 ELSE 0 END,
             CASE WHEN p.i % 48 = 0 THEN 1 ELSE 0 END,
             CASE WHEN p.i % 96 = 0 AND r.k = 3 THEN 1 ELSE 0 END
           ]::bigint[] AS h
      FROM points p JOIN routes r ON p.i % r.every = 0
)
INSERT INTO shared.monitor_request_bucket (id, tenant_id, bucket_at, method, route, status_class, request_count, error_count, slow_count,
                                           duration_sum_ms, duration_max_ms, duration_buckets)
SELECT 9000000000401000000 + row_number() OVER (ORDER BY at, k), 'vogo_test', at, method, route, status_class,
       (SELECT sum(x) FROM unnest(h) x),
       CASE WHEN status_class = '5xx' THEN (SELECT sum(x) FROM unnest(h) x) ELSE 0 END,
       h[8] + h[9] + h[10],
       h[1] * 5 + h[2] * 18 + h[3] * 38 + h[4] * 75 + h[5] * 175 + h[6] * 375 + h[7] * 750 + h[8] * 1750 + h[9] * 3750 + h[10] * 6200,
       CASE WHEN h[10] > 0 THEN 6200 WHEN h[9] > 0 THEN 5000 WHEN h[8] > 0 THEN 2500 WHEN h[7] > 0 THEN 1000
            WHEN h[6] > 0 THEN 500 WHEN h[5] > 0 THEN 250 ELSE 100 END,
       to_jsonb(h)
  FROM hist;

SET LOCAL app.tenant_id = 'default';

WITH points AS (
    SELECT g AS i, date_trunc('minute', now()) - (144 - g) * interval '10 minutes' AS at FROM generate_series(1, 144) g
), routes(k, method, route, status_class, every) AS (
    VALUES (1, 'GET', '/admin/vd-test/tenant/list', '2xx', 1),
           (2, 'GET', '/admin/vd-test/monitor/overview', '2xx', 3),
           (3, 'POST', '/admin/vd-test/tenant/update', '5xx', 12)
), hist AS (
    SELECT p.at, r.method, r.route, r.status_class, p.i, r.k,
           ARRAY[
             6 + (p.i * 3) % 12, 4 + p.i % 9, 2 + p.i % 5, 1 + p.i % 3, p.i % 2, 0,
             CASE WHEN p.i % 6 = 0 THEN 1 ELSE 0 END,
             CASE WHEN p.i % 24 = 0 OR r.k = 3 THEN 1 ELSE 0 END,
             0, 0
           ]::bigint[] AS h
      FROM points p JOIN routes r ON p.i % r.every = 0
)
INSERT INTO shared.monitor_request_bucket (id, tenant_id, bucket_at, method, route, status_class, request_count, error_count, slow_count,
                                           duration_sum_ms, duration_max_ms, duration_buckets)
SELECT 9000000000401500000 + row_number() OVER (ORDER BY at, k), 'default', at, method, route, status_class,
       (SELECT sum(x) FROM unnest(h) x),
       CASE WHEN status_class = '5xx' THEN (SELECT sum(x) FROM unnest(h) x) ELSE 0 END,
       h[8] + h[9] + h[10],
       h[1] * 5 + h[2] * 18 + h[3] * 38 + h[4] * 75 + h[5] * 175 + h[6] * 375 + h[7] * 750 + h[8] * 1750,
       CASE WHEN h[8] > 0 THEN 2500 WHEN h[7] > 0 THEN 1000 ELSE 250 END,
       to_jsonb(h)
  FROM hist;

-- ============================================================================
-- 7.3 告警事件与投递记录（规则编号 0，原因见开头「没覆盖」）
--     摘要存编码 monitor.alert_summary 和参数（metric、comparator、threshold、value），读出时按查看人的语言渲染。
-- ============================================================================
SET LOCAL app.tenant_id = 'vogo_test';

INSERT INTO shared.monitor_alert_incident (id, tenant_id, rule_id, dedupe_key, metric, status, current_value, threshold_value,
                                           started_at, last_seen_at, acknowledged_by, acknowledged_at, resolved_by, resolved_at,
                                           occurrence_count, summary, text_params, detail, created_at, updated_at)
VALUES
  (9000000000403000001, 'vogo_test', 0, 'vt_test:request.error_rate', 'request.error_rate', 'firing', 12.5000, 5.0000,
   now() - interval '30 minutes', now() - interval '1 minute', NULL, NULL, NULL, NULL, 3, 'monitor.alert_summary',
   '{"metric": "request.error_rate", "comparator": ">=", "threshold": "5.0000", "value": "12.5000"}', '{}',
   now() - interval '30 minutes', now() - interval '1 minute'),
  (9000000000403000002, 'vogo_test', 0, 'vt_test:request.p95_ms', 'request.p95_ms', 'acknowledged', 2500.0000, 1000.0000,
   now() - interval '2 hours', now() - interval '10 minutes', 9000000000106000001, now() - interval '90 minutes', NULL, NULL, 8,
   'monitor.alert_summary_repeat', '{"metric": "request.p95_ms", "value": "2500.0000"}', '{}',
   now() - interval '2 hours', now() - interval '10 minutes'),
  (9000000000403000003, 'vogo_test', 0, 'vt_test:cron.failed_count', 'cron.failed_count', 'resolved', 0.0000, 1.0000,
   now() - interval '1 day', now() - interval '20 hours', 9000000000106000001, now() - interval '23 hours',
   9000000000106000001, now() - interval '20 hours', 2, 'monitor.alert_summary',
   '{"metric": "cron.failed_count", "comparator": ">=", "threshold": "1.0000", "value": "3.0000"}', '{}',
   now() - interval '1 day', now() - interval '20 hours');
-- 历史事件（已恢复），用于翻页
INSERT INTO shared.monitor_alert_incident (id, tenant_id, rule_id, dedupe_key, metric, status, current_value, threshold_value,
                                           started_at, last_seen_at, resolved_by, resolved_at, occurrence_count, summary, text_params,
                                           created_at, updated_at)
SELECT 9000000000403000003 + g, 'vogo_test', 0, 'vt_test:history:' || g,
       (ARRAY['request.error_rate', 'request.p95_ms', 'host.memory_percent', 'queue.backlog_seconds'])[1 + g % 4],
       'resolved', (10 + g)::numeric, 5.0000,
       now() - (g + 1) * interval '6 hours', now() - (g + 1) * interval '6 hours' + interval '15 minutes',
       9000000000106000001, now() - (g + 1) * interval '6 hours' + interval '20 minutes', 1 + g % 3, 'monitor.alert_summary',
       jsonb_build_object('metric', (ARRAY['request.error_rate', 'request.p95_ms', 'host.memory_percent', 'queue.backlog_seconds'])[1 + g % 4],
                          'comparator', '>=', 'threshold', '5.0000', 'value', to_char(10 + g, 'FM990.0000')),
       now() - (g + 1) * interval '6 hours', now() - (g + 1) * interval '6 hours' + interval '20 minutes'
  FROM generate_series(1, 27) g;

INSERT INTO shared.monitor_alert_delivery (id, tenant_id, incident_id, channel, receiver_ciphertext, receiver_masked, status, retry_count,
                                           scheduled_at, sent_at, error, text_params, created_at, updated_at)
VALUES
  (9000000000404000001, 'vogo_test', 9000000000403000001, 'inbox', '', 'ID ***0001', 'sent', 0,
   now() - interval '30 minutes', now() - interval '29 minutes', '', '{}', now() - interval '30 minutes', now() - interval '29 minutes'),
  (9000000000404000002, 'vogo_test', 9000000000403000001, 'email', '', '***@example.com', 'sent', 0,
   now() - interval '30 minutes', now() - interval '28 minutes', '', '{}', now() - interval '30 minutes', now() - interval '28 minutes'),
  (9000000000404000003, 'vogo_test', 9000000000403000001, 'webhook', '', 'https://hooks.example.com/***', 'failed', 5,
   now() - interval '25 minutes', NULL, 'monitor.delivery_failed', '{}', now() - interval '30 minutes', now() - interval '5 minutes'),
  (9000000000404000004, 'vogo_test', 9000000000403000003, 'inbox', '', 'ID ***0002', 'cancelled', 0,
   now() - interval '1 day', NULL, 'monitor.delivery_cancelled_rule_disabled', '{}', now() - interval '1 day', now() - interval '1 day');

SET LOCAL app.tenant_id = 'default';

INSERT INTO shared.monitor_alert_incident (id, tenant_id, rule_id, dedupe_key, metric, status, current_value, threshold_value,
                                           started_at, last_seen_at, acknowledged_by, acknowledged_at, resolved_by, resolved_at,
                                           occurrence_count, summary, text_params, detail, created_at, updated_at)
VALUES
  (9000000000403500001, 'default', 0, 'vd_test:host.disk_percent', 'host.disk_percent', 'firing', 90.0000, 85.0000,
   now() - interval '40 minutes', now() - interval '2 minutes', NULL, NULL, NULL, NULL, 4, 'monitor.alert_summary',
   '{"metric": "host.disk_percent", "comparator": ">=", "threshold": "85.0000", "value": "90.0000"}', '{}',
   now() - interval '40 minutes', now() - interval '2 minutes'),
  (9000000000403500002, 'default', 0, 'vd_test:redis.available', 'redis.available', 'acknowledged', 0.0000, 1.0000,
   now() - interval '3 hours', now() - interval '150 minutes', 1, now() - interval '160 minutes', NULL, NULL, 2, 'monitor.alert_summary',
   '{"metric": "redis.available", "comparator": "<", "threshold": "1.0000", "value": "0.0000"}', '{}',
   now() - interval '3 hours', now() - interval '150 minutes'),
  (9000000000403500003, 'default', 0, 'vd_test:host.cpu_percent', 'host.cpu_percent', 'resolved', 40.0000, 80.0000,
   now() - interval '2 days', now() - interval '47 hours', 1, now() - interval '47 hours', 1, now() - interval '46 hours', 1, 'monitor.alert_summary',
   '{"metric": "host.cpu_percent", "comparator": ">=", "threshold": "80.0000", "value": "93.2000"}', '{}',
   now() - interval '2 days', now() - interval '46 hours');

INSERT INTO shared.monitor_alert_delivery (id, tenant_id, incident_id, channel, receiver_ciphertext, receiver_masked, status, retry_count,
                                           scheduled_at, sent_at, error, text_params, created_at, updated_at)
VALUES
  (9000000000404500001, 'default', 9000000000403500001, 'inbox', '', 'ID ***0001', 'sent', 0,
   now() - interval '40 minutes', now() - interval '39 minutes', '', '{}', now() - interval '40 minutes', now() - interval '39 minutes'),
  (9000000000404500002, 'default', 9000000000403500001, 'email', '', '***@example.com', 'failed', 5,
   now() - interval '35 minutes', NULL, 'common.text', '{"text": "dial tcp 203.0.113.25:25: i/o timeout"}',
   now() - interval '40 minutes', now() - interval '10 minutes');

-- ============================================================================
-- 7.4 操作日志
--     标题存编码 operlog.title，模块取 /admin/ 后第一段，操作取最后一段或业务上报的动作（角色授权用 permissions）。
--     有翻译时存 {"key": 编码}，故意保留 vt-unknown-module 测试原文显示。状态：1 成功、2 失败、3 结果待确认（finished_at 为空）。
--     操作日志按同租户操作账号 ID 关联当前所属部门。仅本人按账号 ID 判断，无法关联账号的记录仅全部数据范围可见。
-- ============================================================================
SET LOCAL app.tenant_id = 'vogo_test';

INSERT INTO shared.sys_log (id, tenant_id, title, text_params, method, url, ip, user_agent, request_body, response_body, change_detail,
                            target_type, target_ids, trace_id, finished_at, status, duration, user_id, username, created_at)
VALUES
  (9000000000405000001, 'vogo_test', 'operlog.title', '{"module": {"key": "operlog.modules.role"}, "action": {"key": "operlog.actions.permissions"}}',
   'POST', '/api/v1/admin/role/permissions/update', '10.0.0.11', 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36',
   '{"id":"9000000000103000003","name":"租户测试-本部门","code":"vt_role_dept","dataScope":2}', '{"code":0,"message":"ok","data":null}',
   '[{"type": "role", "id": "9000000000103000003", "action": "permissions", "before": {"name": "本部门", "dataScope": 3}, "after": {"name": "租户测试-本部门", "dataScope": 2}}]',
   'role', '["9000000000103000003"]', 'vt0000000000000000000000000000001', now() - interval '2 hours' + interval '120 milliseconds', 1, 120,
   9000000000106000001, 'admin', now() - interval '2 hours'),
  (9000000000405000002, 'vogo_test', 'operlog.title', '{"module": {"key": "operlog.modules.user"}, "action": {"key": "operlog.actions.delete"}}',
   'POST', '/api/v1/admin/user/delete', '10.0.0.12', 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36 Edg/131.0',
   '{"ids":["9000000000106000006"]}', '{"code":51,"message":"没有权限操作该账号","data":null}', '[]',
   '', '[]', 'vt0000000000000000000000000000002', now() - interval '90 minutes' + interval '35 milliseconds', 2, 35,
   9000000000106000002, 'vt_rd_lead', now() - interval '90 minutes'),
  (9000000000405000003, 'vogo_test', 'operlog.title', '{"module": {"key": "operlog.modules.job-center"}, "action": {"key": "operlog.actions.trigger"}}',
   'POST', '/api/v1/admin/job-center/jobs/trigger', '10.0.0.13', 'Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0',
   '{"id":"9000000000311000001"}', '', '[]',
   '', '[]', 'vt0000000000000000000000000000003', NULL, 3, 0,
   9000000000106000003, 'vt_backend', now() - interval '50 minutes'),
  (9000000000405000004, 'vogo_test', 'operlog.title', '{"module": "vt-unknown-module", "action": "custom-action"}',
   'POST', '/api/v1/admin/vt-unknown-module/custom-action', '10.0.0.14', 'curl/8.7.1',
   '{}', '{"code":0,"message":"ok","data":null}', '[]',
   '', '[]', 'vt0000000000000000000000000000004', now() - interval '40 minutes', 1, 8,
   9000000000106000004, 'vt_frontend', now() - interval '40 minutes'),
  (9000000000405000005, 'vogo_test', 'operlog.title', '{"module": {"key": "operlog.modules.config"}, "action": {"key": "operlog.actions.settings"}}',
   'POST', '/api/v1/admin/config/settings', '10.0.0.15', repeat('U', 512),
   jsonb_build_object('values', jsonb_build_object('brand.loginSlogan', '租户测试-' || repeat('语', 250)))::text, '{"code":0,"message":"ok","data":null}', '[]',
   '', '[]', 'vt0000000000000000000000000000005', now() - interval '30 minutes', 1, 4999,
   9000000000106000005, 'vt_market', now() - interval '30 minutes');
-- 批量操作日志：8 个账号轮流，最近 5 天，每 7 条有 1 条失败
INSERT INTO shared.sys_log (id, tenant_id, title, text_params, method, url, ip, user_agent, request_body, response_body, change_detail,
                            target_type, target_ids, trace_id, finished_at, status, duration, user_id, username, created_at)
SELECT 9000000000405000100 + g, 'vogo_test', 'operlog.title',
       jsonb_build_object('module', jsonb_build_object('key', 'operlog.modules.' || split_part(r.route, '/', 1)),
                          'action', jsonb_build_object('key', 'operlog.actions.' || split_part(r.route, '/', -1))),
       r.method, '/api/v1/admin/' || r.route,
       '10.0.1.' || (g % 200), 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15',
       CASE WHEN r.method = 'GET' THEN '' ELSE '{}' END,
       CASE WHEN r.method = 'GET' THEN '' WHEN g % 7 = 0 THEN '{"code":50,"message":"参数错误","data":null}' ELSE '{"code":0,"message":"ok","data":null}' END, '[]',
       '', '[]', 'vt' || lpad(g::text, 31, '0'),
       now() - g * interval '3 hours' + (20 + g * 3) * interval '1 millisecond',
       CASE WHEN g % 7 = 0 THEN 2 ELSE 1 END, 20 + g * 3,
       u.id, u.username, now() - g * interval '3 hours'
  FROM generate_series(1, 38) g
  JOIN (VALUES (0, 'GET', 'user/list'), (1, 'POST', 'role/permissions/create'),
               (2, 'POST', 'job-center/jobs/status'), (3, 'POST', 'dict-type/export')) AS r(k, method, route)
    ON r.k = g % 4
  JOIN (VALUES (0, 9000000000106000001, 'admin'), (1, 9000000000106000002, 'vt_rd_lead'), (2, 9000000000106000003, 'vt_backend'),
               (3, 9000000000106000004, 'vt_frontend'), (4, 9000000000106000005, 'vt_market'), (5, 9000000000106000006, 'vt_all_scope'),
               (6, 9000000000106000012, 'vt_extra_scope'), (7, 9000000000106000013, 'vt_multi_role')) AS u(k, id, username)
    ON u.k = g % 8;

SET LOCAL app.tenant_id = 'default';

INSERT INTO shared.sys_log (id, tenant_id, title, text_params, method, url, ip, user_agent, request_body, response_body, change_detail,
                            target_type, target_ids, trace_id, finished_at, status, duration, user_id, username, created_at)
VALUES
  (9000000000405500001, 'default', 'operlog.title', '{"module": {"key": "operlog.modules.platform"}, "action": {"key": "operlog.actions.create"}}',
   'POST', '/api/v1/admin/platform/tenant/create', '10.0.2.1', 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36',
   '{"name":"测试租户（vogo_test）","contactName":"测试联系人","packageId":"9000000000001000001","status":1}', '{"code":0,"message":"ok","data":{"id":"vogo_test","provisioning":true}}',
   '[{"type": "tenant", "id": "vogo_test", "action": "create", "after": {"name": "测试租户（vogo_test）", "packageId": "9000000000001000001"}}]',
   'tenant', '["vogo_test"]', 'vd0000000000000000000000000000001', now() - interval '3 hours', 1, 210, 1, 'admin', now() - interval '3 hours'),
  (9000000000405500002, 'default', 'operlog.title', '{"module": {"key": "operlog.modules.cron"}, "action": {"key": "operlog.actions.run"}}',
   'POST', '/api/v1/admin/cron/run', '10.0.2.2', 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36',
   '{"id":"9000000000408500001"}', '{"code":51,"message":"任务已有待处理执行，请稍后查看执行日志","data":null}', '[]',
   '', '[]', 'vd0000000000000000000000000000002', now() - interval '2 hours', 2, 15, 9000000000106500001, 'vd_ops_lead', now() - interval '2 hours');
INSERT INTO shared.sys_log (id, tenant_id, title, text_params, method, url, ip, user_agent, request_body, response_body, change_detail,
                            target_type, target_ids, trace_id, finished_at, status, duration, user_id, username, created_at)
SELECT 9000000000405500100 + g, 'default', 'operlog.title',
       jsonb_build_object('module', jsonb_build_object('key', 'operlog.modules.' || split_part(r.route, '/', 1)),
                          'action', jsonb_build_object('key', 'operlog.actions.' || split_part(r.route, '/', -1))),
       r.method, '/api/v1/admin/' || r.route,
       '10.0.3.' || g, 'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36',
       CASE WHEN r.method = 'GET' THEN '' ELSE '{}' END,
       CASE WHEN r.method = 'GET' THEN '' ELSE '{"code":0,"message":"ok","data":null}' END, '[]', '', '[]', 'vd' || lpad(g::text, 31, '0'),
       now() - g * interval '4 hours', 1, 10 + g, u.id, u.username, now() - g * interval '4 hours'
  FROM generate_series(1, 30) g
  JOIN (VALUES (0, 'GET', 'monitor/overview'), (1, 'POST', 'user/update'), (2, 'POST', 'log-forward/update')) AS r(k, method, route)
    ON r.k = g % 3
  JOIN (VALUES (0, 1::bigint, 'admin'), (1, 9000000000106500001, 'vd_ops_lead'), (2, 9000000000106500002, 'vd_ops'), (3, 9000000000106500003, 'vd_service')) AS u(k, id, username)
    ON u.k = g % 4;

-- ============================================================================
-- 7.5 登录日志
--     说明存翻译编码（auth.*），归属地「内网」存编码 iplocation.internal。成功记录的设备标识为空、IP 是内网；
--     失败记录在 2 小时以前、来自 203.0.113.x，不影响测试账号现在登录（失败锁定和验证码按 30 分钟窗口、账号+IP 统计）。
-- ============================================================================
SET LOCAL app.tenant_id = 'vogo_test';

INSERT INTO shared.sys_login_log (id, tenant_id, user_id, username, ip, location, browser, os, status, msg, login_time, device_hash)
VALUES
  (9000000000406000001, 'vogo_test', 9000000000106000002, 'vt_rd_lead', '203.0.113.20', '', 'Chrome', 'Windows', 2, 'auth.credentials_invalid', now() - interval '3 days', ''),
  (9000000000406000002, 'vogo_test', 9000000000106000002, 'vt_rd_lead', '203.0.113.20', '', 'Chrome', 'Windows', 2, 'auth.credentials_invalid', now() - interval '3 days' + interval '1 minute', ''),
  (9000000000406000003, 'vogo_test', 9000000000106000007, 'vt_disabled', '203.0.113.21', '', 'Firefox', 'Linux', 2, 'auth.account_disabled', now() - interval '2 days', ''),
  (9000000000406000004, 'vogo_test', 9000000000106000008, 'vt_locked', '203.0.113.22', '', 'Safari', 'macOS', 2, 'auth.account_locked', now() - interval '1 day', ''),
  (9000000000406000005, 'vogo_test', 0, 'no_such_user', '203.0.113.23', '', 'Chrome', 'Android', 2, 'auth.credentials_invalid', now() - interval '5 hours', ''),
  (9000000000406000006, 'vogo_test', 0, 'vt_' || repeat('x', 61), '203.0.113.24', '', '', '', 2, 'auth.login_failed', now() - interval '4 hours', '');
-- 成功登录：8 个账号轮流，最近 7 天
INSERT INTO shared.sys_login_log (id, tenant_id, user_id, username, ip, location, browser, os, status, msg, login_time, device_hash)
SELECT 9000000000406000100 + g, 'vogo_test', u.id, u.username, '192.168.10.' || (10 + g % 8), 'iplocation.internal',
       (ARRAY['Chrome', 'Edge', 'Firefox', 'Safari'])[1 + g % 4], (ARRAY['macOS', 'Windows', 'Linux', 'iOS'])[1 + g % 4],
       1, 'auth.login_succeeded', now() - g * interval '5 hours', ''
  FROM generate_series(1, 30) g
  JOIN (VALUES (0, 9000000000106000001, 'admin'), (1, 9000000000106000002, 'vt_rd_lead'), (2, 9000000000106000003, 'vt_backend'),
               (3, 9000000000106000004, 'vt_frontend'), (4, 9000000000106000005, 'vt_market'), (5, 9000000000106000006, 'vt_all_scope'),
               (6, 9000000000106000012, 'vt_extra_scope'), (7, 9000000000106000013, 'vt_multi_role')) AS u(k, id, username)
    ON u.k = g % 8;

SET LOCAL app.tenant_id = 'default';

INSERT INTO shared.sys_login_log (id, tenant_id, user_id, username, ip, location, browser, os, status, msg, login_time, device_hash)
VALUES
  (9000000000406500001, 'default', 9000000000106500004, 'vd_disabled', '203.0.113.30', '', 'Chrome', 'Windows', 2, 'auth.account_disabled', now() - interval '1 day', ''),
  (9000000000406500002, 'default', 0, 'vd_no_such_user', '203.0.113.31', '', 'Chrome', 'Windows', 2, 'auth.credentials_invalid', now() - interval '6 hours', '');
INSERT INTO shared.sys_login_log (id, tenant_id, user_id, username, ip, location, browser, os, status, msg, login_time, device_hash)
SELECT 9000000000406500100 + g, 'default', u.id, u.username, '192.168.20.' || (10 + g % 4), 'iplocation.internal',
       (ARRAY['Chrome', 'Edge', 'Firefox'])[1 + g % 3], (ARRAY['macOS', 'Windows', 'Linux'])[1 + g % 3],
       1, 'auth.login_succeeded', now() - g * interval '7 hours', ''
  FROM generate_series(1, 12) g
  JOIN (VALUES (0, 9000000000106500001, 'vd_ops_lead'), (1, 9000000000106500002, 'vd_ops'), (2, 9000000000106500003, 'vd_service')) AS u(k, id, username)
    ON u.k = g % 3;

-- ============================================================================
-- 7.6 日志外发目标（全部停用，不带密钥）
--     settings 是 logforward.Settings 的 JSON（url、index、authMode、brokers、topic、sourceType 等，不含密钥）；
--     最近失败原因存编码（safelog.PublicMessage：原始报错存 common.text + {"text": 原文}）。
--     租户目标的范围固定为 own；平台目标可以选 platform / all / include / exclude，运行日志 runtime 只有平台目标能选。
-- ============================================================================
SET LOCAL app.tenant_id = 'vogo_test';

INSERT INTO shared.log_forward_target (id, tenant_id, name, kind, enabled, log_types, tenant_scope, scope_tenant_ids, include_bodies,
                                       settings, secret_ciphertext, revision, effective_from, last_success_at, last_error, last_error_params,
                                       last_error_at, created_by, updated_by)
VALUES
  (9000000000407000001, 'vogo_test', '租户测试-HTTP 外发（停用）', 'http', false, '["operation", "admin_login"]', 'own', '[]', false,
   '{"url": "http://203.0.113.10:8080/vogo-test-logs"}', '', 1, now() - interval '3 days', NULL, '', '{}', NULL,
   9000000000106000001, 9000000000106000001),
  (9000000000407000002, 'vogo_test', '租户测试-Elasticsearch（最近失败）', 'elasticsearch', false, '["operation", "admin_login", "member_login", "cron", "sms", "job"]', 'own', '[]', true,
   '{"url": "http://203.0.113.11:9200", "index": "vogo-test-{yyyy.MM.dd}", "authMode": "none"}', '', 3, now() - interval '2 days',
   now() - interval '1 day', 'common.text', '{"text": "dial tcp 203.0.113.11:9200: connect: connection refused"}', now() - interval '20 hours',
   9000000000106000001, 9000000000106000001),
  (9000000000407000003, 'vogo_test', '租户测试-Kafka（停用）', 'kafka', false, '["job"]', 'own', '[]', true,
   '{"brokers": ["203.0.113.12:9092"], "topic": "vogo-test-logs"}', '', 1, now() - interval '1 day', NULL, '', '{}', NULL,
   9000000000106000001, 9000000000106000001),
  (9000000000407000004, 'vogo_test', '租户测试-' || repeat('外', 59), 'splunk', false, '["admin_login"]', 'own', '[]', false,
   '{"url": "https://203.0.113.13:8088/services/collector", "index": "main", "sourceType": "vogo"}', '', 1, now(), NULL, '', '{}', NULL,
   9000000000106000001, 9000000000106000001);

SET LOCAL app.tenant_id = 'default';

INSERT INTO shared.log_forward_target (id, tenant_id, name, kind, enabled, log_types, tenant_scope, scope_tenant_ids, include_bodies,
                                       settings, secret_ciphertext, revision, effective_from, last_success_at, last_error, last_error_params,
                                       last_error_at, created_by, updated_by)
VALUES
  (9000000000407500001, 'default', '平台测试-只发平台租户', 'http', false, '["operation", "admin_login", "runtime"]', 'platform', '[]', true,
   '{"url": "http://203.0.113.40:8080/platform-logs"}', '', 2, now() - interval '5 days', now() - interval '4 days', '', '{}', NULL, 1, 1),
  (9000000000407500002, 'default', '平台测试-全部租户', 'elasticsearch', false, '["operation", "admin_login", "member_login", "cron", "sms", "job", "runtime"]', 'all', '[]', false,
   '{"url": "https://203.0.113.41:9200", "index": "vogo-all-{yyyy.MM.dd}", "authMode": "none"}', '', 1, now() - interval '4 days', NULL,
   'common.text', '{"text": "context deadline exceeded"}', now() - interval '3 days', 1, 1),
  (9000000000407500003, 'default', '平台测试-只发测试租户', 'kafka', false, '["operation", "job"]', 'include', '["vogo_test"]', true,
   '{"brokers": ["203.0.113.42:9092", "203.0.113.43:9092"], "topic": "vogo-tenant-logs"}', '', 1, now() - interval '2 days', NULL, '', '{}', NULL, 1, 1),
  (9000000000407500004, 'default', '平台测试-排除测试租户', 'http', false, '["admin_login", "member_login"]', 'exclude', '["vogo_test"]', false,
   '{"url": "http://203.0.113.44:8080/other-tenants"}', '', 1, now() - interval '1 day', NULL, '', '{}', NULL, 1, 1);

-- ============================================================================
-- 7.7 定时任务（平台专属，只放 default；做法见开头「不会产生后台副作用的做法」）
-- ============================================================================
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, misfire_policy, concurrent, status, remark,
                             created_by, updated_by, deleted_by, deleted_at, definition_version, next_trigger_at)
VALUES
  (9000000000408500001, 'default', '平台测试-年度数据完整性巡检', 'vd_test', 'orphan_integrity_scan', '0 0 3 1 1 *', 1, false, 1,
   '启用；每年 1 月 1 日 03:00 执行一次只读巡检，可手动「执行一次」', 1, 1, NULL, NULL, 2,
   date_trunc('year', now()) + interval '1 year' + interval '3 hours'),
  (9000000000408500002, 'default', '平台测试-月度数据完整性巡检', 'vd_test', 'orphan_integrity_scan', '0 30 4 1 * *', 0, true, 1,
   '启用；每月 1 日 04:30 多跑一次只读巡检，允许并发', 1, 1, NULL, NULL, 1,
   date_trunc('month', now()) + interval '1 month' + interval '4 hours 30 minutes'),
  (9000000000408500003, 'default', '平台测试-停用的任务', 'vd_test', 'orphan_integrity_scan', '0 */5 * * * *', 1, false, 2,
   '停用；调度器不会触发', 1, 1, NULL, NULL, 3, NULL),
  (9000000000408500004, 'default', '平台测试-处理函数未注册', 'vd_test', 'vd_test_missing_handler', '0 0 * * * *', 1, false, 2,
   '停用；处理函数不存在，编辑保存和执行都会提示「未注册的任务函数」', 1, 1, NULL, NULL, 1, NULL),
  (9000000000408500005, 'default', '平台测试-已删除的任务', 'vd_test', 'orphan_integrity_scan', '0 0 4 * * *', 1, false, 2,
   '在回收站里，恢复后保持停用', 1, 1, 1, now() - interval '1 day', 1, NULL),
  (9000000000408500006, 'default', '平台测试-' || repeat('任', 123), repeat('g', 64), 'orphan_integrity_scan', '0 15 10 ? * MON-FRI', 1, false, 2,
   NULL, 1, NULL, NULL, NULL, 1, NULL);
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, misfire_policy, concurrent, status, remark,
                             created_by, definition_version)
SELECT 9000000000408500100 + g, 'default', '平台测试-批量任务' || lpad(g::text, 2, '0'), 'vd_test_bulk', 'orphan_integrity_scan',
       '0 ' || (g % 60) || ' * * * *', g % 2, false, 2, '停用；翻页用', 1, 1
  FROM generate_series(1, 25) g;

-- 执行日志：只有终态。scheduled 的请求标识是 scheduled:任务:版本:计划时刻纳秒，manual 是 manual:前端生成的标识，retry 是 retry:原日志编号。
-- 失败原因存编码和参数（safelog.PublicMessage），读出时按查看人的语言渲染。
INSERT INTO shared.sys_cron_log (id, tenant_id, task_name, invoke_target, status, error, text_params, duration, started_at, finished_at,
                                 retry_of, task_id, definition_version, trigger_kind, request_id, scheduled_at, created_at,
                                 lease_owner, lease_until, timeout_at, cancel_requested, confirmed_by, confirmed_at, confirm_remark)
VALUES
  (9000000000409500001, 'default', '平台测试-年度数据完整性巡检', 'orphan_integrity_scan', 2, 'maintenance.orphans_found',
   '{"count": 1, "items": "vogo_test:job_execution.job_id->job_definition=1"}', 1830,
   now() - interval '3 days', now() - interval '3 days' + interval '1830 milliseconds', 0, 9000000000408500001, 2, 'manual',
   'manual:vd-test-run-0000000001', NULL, now() - interval '3 days', '', NULL, NULL, false, 0, NULL, ''),
  (9000000000409500002, 'default', '平台测试-年度数据完整性巡检', 'orphan_integrity_scan', 1, '', '{}', 1250,
   now() - interval '2 days', now() - interval '2 days' + interval '1250 milliseconds', 9000000000409500001, 9000000000408500001, 2, 'retry',
   'retry:9000000000409500001', NULL, now() - interval '2 days', '', NULL, NULL, false, 0, NULL, ''),
  (9000000000409500003, 'default', '平台测试-月度数据完整性巡检', 'orphan_integrity_scan', 5, 'cron.run_interrupted', '{}', 30000,
   now() - interval '30 hours', now() - interval '30 hours' + interval '30 seconds', 0, 9000000000408500002, 1, 'manual',
   'manual:vd-test-run-0000000003', NULL, now() - interval '30 hours', '', NULL, NULL, false, 0, NULL, ''),
  (9000000000409500004, 'default', '平台测试-月度数据完整性巡检', 'orphan_integrity_scan', 1, 'cron.result_unconfirmed', '{}', 29000,
   now() - interval '40 hours', now() - interval '40 hours' + interval '29 seconds', 0, 9000000000408500002, 1, 'manual',
   'manual:vd-test-run-0000000004', NULL, now() - interval '40 hours', '', NULL, NULL, false, 1, now() - interval '39 hours',
   '平台测试：已在服务器日志核对，本次巡检已完成'),
  (9000000000409500005, 'default', '平台测试-停用的任务', 'orphan_integrity_scan', 4, 'cron.run_cancelled_task_changed', '{}', 0,
   NULL, now() - interval '20 hours', 0, 9000000000408500003, 2,
   'scheduled', 'scheduled:9000000000408500003:2:' || (extract(epoch FROM date_trunc('minute', now() - interval '20 hours')) * 1000000000)::bigint,
   date_trunc('minute', now() - interval '20 hours'), now() - interval '20 hours', '', NULL, NULL, true, 0, NULL, ''),
  (9000000000409500006, 'default', '平台测试-处理函数未注册', 'vd_test_missing_handler', 2, 'cron.handler_not_registered',
   '{"target": "vd_test_missing_handler"}', 1,
   now() - interval '10 hours', now() - interval '10 hours' + interval '1 millisecond', 0, 9000000000408500004, 1, 'manual',
   'manual:vd-test-run-0000000006', NULL, now() - interval '10 hours', '', NULL, NULL, false, 0, NULL, ''),
  (9000000000409500007, 'default', '平台测试-停用的任务', 'orphan_integrity_scan', 2, 'common.text',
   ('{"text": "巡检超时：' || repeat('长', 100) || '"}')::jsonb, 30000,
   now() - interval '8 hours', now() - interval '8 hours' + interval '30 seconds', 0, 9000000000408500003, 3, 'manual',
   'manual:vd-test-run-0000000007', NULL, now() - interval '8 hours', '', NULL, NULL, false, 0, NULL, '');
-- 批量成功日志：月度数据完整性巡检的定时触发，翻页用
INSERT INTO shared.sys_cron_log (id, tenant_id, task_name, invoke_target, status, error, text_params, duration, started_at, finished_at,
                                 retry_of, task_id, definition_version, trigger_kind, request_id, scheduled_at, created_at)
SELECT 9000000000409500100 + g, 'default', '平台测试-月度数据完整性巡检', 'orphan_integrity_scan', 1, '', '{}', 300 + g * 7,
       t.at + interval '1 second', t.at + interval '1 second' + (300 + g * 7) * interval '1 millisecond', 0, 9000000000408500002, 1, 'scheduled',
       'scheduled:9000000000408500002:1:' || (extract(epoch FROM t.at) * 1000000000)::bigint, t.at, t.at
  FROM generate_series(1, 33) g
 CROSS JOIN LATERAL (SELECT date_trunc('hour', now()) - g * interval '6 hours' AS at) t;

-- ============================================================================
-- 7.8 代码生成配置（平台专属，只放 default）
--     options 按 parseGenOptions 的要求带齐 tree、autoOps、menu、presetStep；master_columns 留空数组，
--     在页面点「同步字段」按表结构推断。指向真实表的两条同步后才可预览，指向不存在表的同步会报错。
--     模块名用 vdtest：真要「生成代码」时文件写到 api/admin/vdtest 等新目录，不会覆盖现有模块（生成出的文件和菜单不随清理撤销）。
-- ============================================================================
INSERT INTO shared.gen_codes (id, tenant_id, gen_type, gen_template, var_name, options, db_name, table_name, table_comment, module_name,
                              business_name, schema_name, master_columns, gen_status, menu_id, remark, created_by, updated_by, deleted_by, deleted_at)
VALUES
  (9000000000410500001, 'default', 10, 0, 'SmsTemplate',
   '{"tree": {"titleColumn": "", "pidColumn":""}, "autoOps": [], "menu": {"pid": "0", "icon": "lucide:message-square", "name": "平台测试-短信模板示例"}, "presetStep": {"formGridCols": 2}}',
   'default', 'sms_template', '平台测试-短信模板生成示例', 'vdtest', 'smsTemplate', 'shared', '[]', 0, 0, '指向真实表，先同步字段再预览', 1, 1, NULL, NULL),
  (9000000000410500002, 'default', 10, 0, 'CmsCategory',
   '{"tree": {"titleColumn": "name", "pidColumn":""}, "autoOps": [], "menu": {"pid": "0", "icon": "", "name": ""}, "presetStep": {"formGridCols": 3}}',
   'default', 'cms_category', '平台测试-内容分类生成示例', 'vdtest', 'cmsCategory', 'shared', '[]', 0, 0, NULL, 1, NULL, NULL, NULL),
  (9000000000410500003, 'default', 10, 0, 'VdTestMissingTable',
   '{"tree": {"titleColumn": "", "pidColumn":""}, "autoOps": [], "menu": {"pid": "0", "icon": "", "name": ""}, "presetStep": {"formGridCols": 2}}',
   'default', 'vd_test_missing_table', '平台测试-表不存在', 'vdtest', 'missingTable', 'shared', '[]', 0, 0, '表不存在，同步字段会报错', 1, NULL, NULL, NULL),
  (9000000000410500004, 'default', 10, 0, 'VdTestDeletedTable',
   '{"tree": {"titleColumn": "", "pidColumn":""}, "autoOps": [], "menu": {"pid": "0", "icon": "", "name": ""}, "presetStep": {"formGridCols": 2}}',
   'default', 'vd_test_deleted_table', '平台测试-已删除的配置', 'vdtest', 'deletedTable', 'shared', '[]', 0, 0, '在回收站里', 1, NULL, 1, now() - interval '1 day'),
  (9000000000410500005, 'default', 10, 0, 'VdTestBoundary',
   '{"tree": {"titleColumn": "", "pidColumn":""}, "autoOps": [], "menu": {"pid": "0", "icon": "", "name": ""}, "presetStep": {"formGridCols": 4}}',
   'default', 'vd_' || repeat('b', 43), '平台测试-' || repeat('注', 250), 'vd' || repeat('m', 30), repeat('n', 64), 'shared', '[]', 0, 0, NULL, 1, NULL, NULL, NULL)
-- 一张表只能有一条代码生成配置。平台已经给 sms_template 或 cms_category 建过配置时跳过对应的测试配置，保留真实配置。
ON CONFLICT (tenant_id, table_name) WHERE deleted_at IS NULL DO NOTHING;
INSERT INTO shared.gen_codes (id, tenant_id, gen_type, gen_template, var_name, options, db_name, table_name, table_comment, module_name,
                              business_name, schema_name, master_columns, gen_status, menu_id, remark, created_by)
SELECT 9000000000410500100 + g, 'default', 10, 0, 'VdTestTable' || lpad(g::text, 2, '0'),
       '{"tree": {"titleColumn": "", "pidColumn":""}, "autoOps": [], "menu": {"pid": "0", "icon": "", "name": ""}, "presetStep": {"formGridCols": 2}}',
       'default', 'vd_test_table_' || lpad(g::text, 2, '0'), '平台测试-批量配置' || lpad(g::text, 2, '0'), 'vdtest', 'table' || lpad(g::text, 2, '0'),
       'shared', '[]', 0, 0, '翻页用，表不存在', 1
  FROM generate_series(1, 25) g;

-- ============================================================================
-- 7.9 存储配置与存储迁移（public，平台）
--     secret_cipher 留空：本地目录本来就没有密钥；MinIO / S3 不填密钥时用环境变量或云上角色凭据（页面显示「未设置密钥」）。
--     都不是默认配置（默认是初始化种子 id=1），in_use 为 false，可以删除。
--     注意：不要把真实附件迁移到这些测试配置上，否则清理后附件指向的存储配置不存在。
-- ============================================================================
INSERT INTO public.sys_storage_config (id, name, driver, local_path, endpoint, bucket, region, public_base_url, access_key, secret_cipher,
                                       is_default, status, in_use, remark, created_by, updated_by)
VALUES
  (9000000000009500001, '平台测试-本地目录（启用）', 'local', 'vogo_test', '', '', '', '', '', '', false, 1, false,
   '文件在数据目录的 upload/vogo_test/ 下', 1, 1),
  (9000000000009500002, '平台测试-本地目录（停用）', 'local', 'vogo_test_disabled', '', '', '', '', '', '', false, 2, false, '停用', 1, 1),
  (9000000000009500003, '平台测试-MinIO（停用，未设密钥）', 'minio', '', 'http://127.0.0.1:9000', 'vogo-test', 'us-east-1', '', '', '', false, 2, false,
   '未填 AccessKey 和 SecretKey，使用环境变量凭据', 1, 1),
  (9000000000009500004, '平台测试-' || repeat('存', 59), 's3', '', 'https://s3.example.com', repeat('b', 63), 'ap-east-1',
   'https://cdn.example.com', '', '', false, 2, false, repeat('备', 255), 1, NULL);

INSERT INTO public.sys_storage_migration (id, source_config_id, target_config_id, status, total_count, migrated_count, failed_count,
                                          cursor_tenant_id, cursor_attachment_id, last_error, text_params, consecutive_failures,
                                          created_by, created_at, updated_at, finished_at)
VALUES
  (9000000000010500001, 1, 9000000000009500001, 'done', 12, 12, 0, 'vogo_test', 0, '', '{}', 0, 1,
   now() - interval '3 days', now() - interval '3 days' + interval '2 minutes', now() - interval '3 days' + interval '2 minutes'),
  (9000000000010500002, 1, 9000000000009500002, 'stopped', 30, 7, 1, 'vogo_test', 0,
   'storage.migration_target_disabled_stopped', '{}', 0, 1,
   now() - interval '2 days', now() - interval '2 days' + interval '5 minutes', now() - interval '2 days' + interval '5 minutes'),
  (9000000000010500003, 9000000000009500001, 1, 'stopped', 5, 2, 0, 'default', 0, 'storage.migration_stopped_by_admin', '{}', 0, 1,
   now() - interval '1 day', now() - interval '1 day' + interval '1 minute', now() - interval '1 day' + interval '1 minute');

-- ----------------------------------------------------------------------------
-- 8. 配置中心与 API 管理
--    页面：配置中心（配置管理 /config-center/config、发布记录 /config-center/releases、客户端实例 /config-center/instances）；
--          API 管理（接口注册 /api-management/apis、API Token /api-management/tokens）。
--
--    配置中心场景（测试租户 vogo_test）：
--      应用 501：000001 vt_order_service（主测试应用，结构完整）/ 000002 vt_user_service（关联共享命名空间）/
--               000003 停用应用 / 000004 已删除应用（应用、环境、集群、命名空间都在回收站）/ 000005 编码 64 字、名称 128 字、
--               负责人和描述留空 / 000101-000125 批量应用（翻页）。
--      每个应用按 AppCreate 的写法有 DEV、TEST、PROD 三个环境（PROD 发布需要审批），每个环境一个 default 集群和一个
--      application 命名空间。主测试应用另有：停用环境 UAT、已删除环境 STAGING、名称 64 字的环境；PROD 的上海集群
--      （数据中心 sh-dc1）、TEST 的停用集群、DEV 的已删除集群和编码 64 字的集群；DEV 的公开命名空间 vt.shared、
--      json 格式、yaml 格式（只有草稿、未发布）、停用和已删除的命名空间。
--      配置项：DEV application 32 个有效项（翻页），值类型 string/number/boolean/json/text 各有，空值、停用项、
--      已删除项（回收站）、键名 256 字 + 备注 500 字的边界项。
--      发布记录（状态 published/pending/rejected/stopped，类型 normal/gray/rollback 都有）：
--        DEV application：v1 全量 → v2 全量（当前）→ v3 灰度（生效中，按 IP 和标签），之后草稿又改了两处（显示「有未发布修改」）；
--        TEST application：v1 → v2 → v3 灰度（已停止）→ v4 回滚到 v1（当前，草稿已同步成 v1 的内容）；
--        PROD application（需要审批）：v1 审批通过 → v2 被驳回 → v3 待审批（申请人 vt_rd_lead，admin 可以审批）；
--        vt.shared、vt.json-config、vt_user_service 的 DEV、25 个批量应用的 DEV 各一个已发布版本（发布记录翻页）。
--        快照、校验和、release_key 按代码算：快照是 Go json.Marshal 的结果（键按字节序，字段 value/valueType/secret/remark，
--        remark 为空不输出），checksum 是这段文本的 SHA-256，release_key 是「发布编号-校验和前 12 位」；
--        命名空间的 current_release_id、current_gray_release_id、draft_version 与发布记录一致。
--      共享命名空间关联 505：vt_user_service DEV 关联 vt_order_service 的 vt.shared（启用）、一个停用别名、一个已删除别名。
--      客户端实例 508：30 个（灰度命中、全量、3 天没心跳的旧实例、PROD、TEST 回滚后的实例和 25 个批量实例），
--        key_id 是测试 Token 的 Key ID。
--    平台租户 default：vd_platform_service（三个环境，DEV 一个已发布版本和一个实例）、停用应用 vd_disabled_service。
--
--    API 管理场景：
--      接口注册 511（每个租户每个接口编码一条，接口编码只有代码目录里的 4 个）：
--        vogo_test：读取配置（Token 模式，启用）/ 读取配置文件（公开模式，启用，限定 vt_order_service DEV application）/
--                   订阅配置变更（Token 模式，停用，中英文名称取满 100/150 字）/ 触发任务（公开模式，停用，绑定任务中心的 vt_job_http_api）；
--        default：读取配置（Token 模式，启用）。
--      开发者 514：vogo_test 1 个（VIP 会员，已同意开发者协议）。
--      应用 513：vogo_test 31 个（自有：配置读取、任务触发〔每分钟 600 次、每天 1 万次〕、停用、名称 100 字 + 说明和备注 500 字 +
--        命名空间 *；开发者：待审批、已启用〔IP 白名单 203.0.113.0/24、必填〕；25 个批量用于翻页）；default 2 个。
--      API Token 512：vogo_test 8 个（启用、停用、已过期、30 天后过期、所属应用已停用、名称 100 字 + 备注 500 字、可选项全空、
--        开发者签发）；default 2 个（启用、停用）。
--      publicKey、Key ID 按代码格式（pub_<32 位十六进制>_<24 位十六进制>、32 位十六进制），secret_hash 是一段占位文字的
--      SHA-256：没人知道对应的 Token 明文，签名也对不上，这些凭据都不能真的调用开放接口。
--      定位记录 public.open_api_access_locator：vogo_test 的注册和 Token 各一条（与代码新建时一致，孤儿巡检不报）；
--        default 的注册和 Token 不建定位记录——定位表主键是字符串 key_id、没有保留区间编号，清理 SQL 删不掉 default 的行。
--        影响：default 的测试 Token 在后台「轮换」会提示记录已变化（轮换要求原定位记录恰好一条），删除、停用、编辑不受影响。
--
--    没覆盖：加密配置项（is_secret=true 的值要用平台主密钥信封加密，SQL 造不出）；配置项导入导出、长轮询通知
--            （运行时行为，在后台操作即可）；open_api_registration 每个接口编码只能注册一条，接口注册页不需要翻页。
--    引用：任务编号 9000000000311000001（vogo_test vt_job_http_api）、9000000000311500001（default vd_job_http_api）
--          由任务中心一节提供；开放接口对任务和配置应用的引用是可撤销授权引用，孤儿巡检不检查。
--    快照文本由下面的会话临时函数 pg_temp.vt_cfg_snapshot_text 生成，会话结束自动消失。
-- ----------------------------------------------------------------------------

CREATE OR REPLACE FUNCTION pg_temp.vt_cfg_snapshot_text(items jsonb) RETURNS text LANGUAGE sql IMMUTABLE AS $vt_cfg_fn$
    -- items 是 [[键, 值, 值类型, 是否加密, 备注], ...]；输出与 configcenter.checksumConfigCenterSnapshot 里 json.Marshal 的结果逐字节相同
    -- （测试数据的值里不含 <、>、&，Go 会把这三个字符转义而 PostgreSQL 不会）。
    SELECT COALESCE('{' || string_agg(
               to_json(i ->> 0)::text || ':{"value":' || to_json(i ->> 1)::text || ',"valueType":' || to_json(i ->> 2)::text
               || ',"secret":' || CASE WHEN (i ->> 3)::boolean THEN 'true' ELSE 'false' END
               || CASE WHEN COALESCE(i ->> 4, '') <> '' THEN ',"remark":' || to_json(i ->> 4)::text ELSE '' END || '}',
               ',' ORDER BY (i ->> 0) COLLATE "C") || '}', '{}')
      FROM jsonb_array_elements(items) AS i
$vt_cfg_fn$;

SET LOCAL app.tenant_id = 'vogo_test';

-- 8.1 应用（vogo_test）
INSERT INTO shared.config_app (id, tenant_id, app_id, name, owner, description, status, created_by, updated_by, deleted_by, created_at, deleted_at)
VALUES
  (9000000000501000001, 'vogo_test', 'vt_order_service', '租户测试-订单服务', '租户测试-研发负责人', '主测试应用：多环境、多集群、灰度、回滚、审批都在这里', 1,
   9000000000106000001, 9000000000106000001, NULL, now() - interval '30 days', NULL),
  (9000000000501000002, 'vogo_test', 'vt_user_service', '租户测试-用户服务', '租户测试-前端工程师', '关联订单服务的共享命名空间 vt.shared', 1,
   9000000000106000001, 9000000000106000001, NULL, now() - interval '29 days', NULL),
  (9000000000501000003, 'vogo_test', 'vt_legacy_service', '租户测试-停用应用', '', '已停用的应用', 2,
   9000000000106000001, 9000000000106000001, NULL, now() - interval '28 days', NULL),
  (9000000000501000004, 'vogo_test', 'vt_deleted_service', '租户测试-已删除应用', '', '在回收站里；环境、集群、命名空间先删除', 1,
   9000000000106000001, 9000000000106000001, 9000000000106000001, now() - interval '27 days', now() - interval '3 days'),
  (9000000000501000005, 'vogo_test', 'vt_' || repeat('b', 61), '租户测试-' || repeat('界', 123), '', '', 1,
   9000000000106000001, 9000000000106000001, NULL, now() - interval '26 days', NULL);
INSERT INTO shared.config_app (id, tenant_id, app_id, name, owner, description, status, created_by, updated_by, created_at)
SELECT 9000000000501000000 + g, 'vogo_test', 'vt_bulk_app_' || lpad((g - 100)::text, 2, '0'), '租户测试-批量应用' || lpad((g - 100)::text, 2, '0'),
       '', '翻页用', CASE WHEN g % 5 = 0 THEN 2 ELSE 1 END, 9000000000106000001, 9000000000106000001, now() - interval '20 days' + (g - 100) * interval '1 hour'
  FROM generate_series(101, 125) g;

-- 8.2 每个应用的三个默认环境、default 集群、application 命名空间（AppCreate 的写法）。
--     编号：环境 = 应用序号*10 + (1 DEV/2 TEST/3 PROD)，集群 = 环境序号*10 + 1，命名空间 = 集群序号*10 + 1。
--     已删除应用（000004）的这些行也一起在回收站，删除时间早于应用（删除应用前要先删掉下级）。
INSERT INTO shared.config_environment (id, tenant_id, app_id, code, name, require_approval, status, sort, created_by, updated_by, deleted_by, deleted_at)
SELECT 9000000000502000000 + a.n * 10 + e.k, 'vogo_test', 9000000000501000000 + a.n, e.code, e.name, e.k = 3, 1, e.k,
       9000000000106000001, 9000000000106000001,
       CASE WHEN a.n = 4 THEN 9000000000106000001 END, CASE WHEN a.n = 4 THEN now() - interval '3 days' - interval '10 minutes' END
  FROM (SELECT n FROM unnest(ARRAY[1, 2, 3, 4, 5]) n UNION ALL SELECT generate_series(101, 125)) a(n)
 CROSS JOIN (VALUES (1, 'DEV', '开发环境'), (2, 'TEST', '测试环境'), (3, 'PROD', '生产环境')) AS e(k, code, name);
INSERT INTO shared.config_cluster (id, tenant_id, environment_id, code, name, data_center, status, sort, created_by, updated_by, deleted_by, deleted_at)
SELECT 9000000000503000000 + (e.id - 9000000000502000000) * 10 + 1, 'vogo_test', e.id, 'default', '默认集群', '', 1, 1,
       9000000000106000001, 9000000000106000001, e.deleted_by, e.deleted_at - interval '10 minutes'
  FROM shared.config_environment e
 WHERE e.tenant_id = 'vogo_test' AND e.id BETWEEN 9000000000502000000 AND 9000000000502499999;
INSERT INTO shared.config_namespace (id, tenant_id, app_id, cluster_id, name, format, is_public, draft_version, status, remark,
                                     created_by, updated_by, deleted_by, deleted_at)
SELECT 9000000000504000000 + (c.id - 9000000000503000000) * 10 + 1, 'vogo_test', e.app_id, c.id, 'application', 'properties', false, 0, 1, '',
       9000000000106000001, 9000000000106000001, c.deleted_by, c.deleted_at - interval '10 minutes'
  FROM shared.config_cluster c JOIN shared.config_environment e ON e.tenant_id = c.tenant_id AND e.id = c.environment_id
 WHERE c.tenant_id = 'vogo_test' AND c.id BETWEEN 9000000000503000000 AND 9000000000503499999;

-- 主测试应用 vt_order_service 的额外环境、集群、命名空间
INSERT INTO shared.config_environment (id, tenant_id, app_id, code, name, require_approval, status, sort, created_by, updated_by, deleted_by, deleted_at)
VALUES
  (9000000000502000014, 'vogo_test', 9000000000501000001, 'UAT', '租户测试-验收环境（停用）', false, 2, 4, 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000502000015, 'vogo_test', 9000000000501000001, 'STAGING', '租户测试-预发环境（已删除）', true, 1, 5, 9000000000106000001, 9000000000106000001,
   9000000000106000001, now() - interval '2 days'),
  (9000000000502000016, 'vogo_test', 9000000000501000001, 'B' || repeat('X', 31), '租户测试-' || repeat('环', 59), false, 1, 6, 9000000000106000001, 9000000000106000001, NULL, NULL);
INSERT INTO shared.config_cluster (id, tenant_id, environment_id, code, name, data_center, status, sort, created_by, updated_by, deleted_by, deleted_at)
VALUES
  (9000000000503000141, 'vogo_test', 9000000000502000014, 'default', '默认集群', '', 1, 1, 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000503000151, 'vogo_test', 9000000000502000015, 'default', '默认集群', '', 1, 1, 9000000000106000001, 9000000000106000001,
   9000000000106000001, now() - interval '2 days' - interval '10 minutes'),
  (9000000000503000161, 'vogo_test', 9000000000502000016, 'default', '默认集群', '', 1, 1, 9000000000106000001, 9000000000106000001, NULL, NULL),
  -- DEV：已删除集群、编码 64 字和名称 128 字的集群
  (9000000000503000114, 'vogo_test', 9000000000502000011, 'old-cluster', '租户测试-已删除集群', '', 1, 3, 9000000000106000001, 9000000000106000001,
   9000000000106000001, now() - interval '1 day'),
  (9000000000503000115, 'vogo_test', 9000000000502000011, 'c' || repeat('9', 63), '租户测试-' || repeat('群', 123), '', 1, 4, 9000000000106000001, 9000000000106000001, NULL, NULL),
  -- TEST：停用集群；PROD：上海集群（数据中心 sh-dc1）
  (9000000000503000123, 'vogo_test', 9000000000502000012, 'gray-cluster', '租户测试-停用集群', '', 2, 2, 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000503000132, 'vogo_test', 9000000000502000013, 'shanghai', '租户测试-上海集群', 'sh-dc1', 1, 2, 9000000000106000001, 9000000000106000001, NULL, NULL);
INSERT INTO shared.config_namespace (id, tenant_id, app_id, cluster_id, name, format, is_public, draft_version, status, remark,
                                     created_by, updated_by, deleted_by, deleted_at)
VALUES
  (9000000000504001411, 'vogo_test', 9000000000501000001, 9000000000503000141, 'application', 'properties', false, 0, 1, '', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000504001511, 'vogo_test', 9000000000501000001, 9000000000503000151, 'application', 'properties', false, 0, 1, '', 9000000000106000001, 9000000000106000001,
   9000000000106000001, now() - interval '2 days' - interval '20 minutes'),
  (9000000000504001611, 'vogo_test', 9000000000501000001, 9000000000503000161, 'application', 'properties', false, 0, 1, '', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000504001141, 'vogo_test', 9000000000501000001, 9000000000503000114, 'application', 'properties', false, 0, 1, '', 9000000000106000001, 9000000000106000001,
   9000000000106000001, now() - interval '1 day' - interval '10 minutes'),
  (9000000000504001151, 'vogo_test', 9000000000501000001, 9000000000503000115, 'application', 'properties', false, 0, 1, '', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000504001231, 'vogo_test', 9000000000501000001, 9000000000503000123, 'application', 'properties', false, 0, 1, '', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000504001321, 'vogo_test', 9000000000501000001, 9000000000503000132, 'application', 'properties', false, 0, 1, '上海集群，尚未发布', 9000000000106000001, 9000000000106000001, NULL, NULL),
  -- DEV default 集群下的其他命名空间：公开（可被其他应用关联）、json、yaml、停用、已删除、名称 128 字
  (9000000000504001112, 'vogo_test', 9000000000501000001, 9000000000503000111, 'vt.shared', 'properties', true, 0, 1, '公开命名空间，vt_user_service 关联了它', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000504001113, 'vogo_test', 9000000000501000001, 9000000000503000111, 'vt.json-config', 'json', false, 0, 1, 'json 格式，只有一个 content 项', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000504001114, 'vogo_test', 9000000000501000001, 9000000000503000111, 'vt.yaml-config', 'yaml', false, 0, 1, 'yaml 格式，只有草稿，未发布', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000504001115, 'vogo_test', 9000000000501000001, 9000000000503000111, 'vt.disabled', 'properties', false, 0, 2, '停用的命名空间', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000504001116, 'vogo_test', 9000000000501000001, 9000000000503000111, 'vt.deleted', 'properties', false, 0, 1, '在回收站里', 9000000000106000001, 9000000000106000001,
   9000000000106000001, now() - interval '1 day'),
  (9000000000504001117, 'vogo_test', 9000000000501000001, 9000000000503000111, 'n' || repeat('s', 127), 'text', false, 0, 1, '', 9000000000106000001, 9000000000106000001, NULL, NULL);

-- 8.3 配置项（草稿）
-- 主测试应用 DEV application（命名空间 9000000000504001111）：32 个有效项 + 停用项 + 已删除项
INSERT INTO shared.config_item (id, tenant_id, namespace_id, key, value, value_type, is_secret, status, remark, created_by, updated_by, deleted_by, deleted_at)
VALUES
  (9000000000506000001, 'vogo_test', 9000000000504001111, 'app.name', '订单服务', 'string', false, 1, '应用名称', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000506000002, 'vogo_test', 9000000000504001111, 'server.port', '8080', 'number', false, 1, '', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000506000003, 'vogo_test', 9000000000504001111, 'feature.enabled', 'true', 'boolean', false, 1, '', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000506000004, 'vogo_test', 9000000000504001111, 'db.pool', '{"max":10,"idle":2}', 'json', false, 1, '', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000506000005, 'vogo_test', 9000000000504001111, 'vt.text', E'第一行\n第二行', 'text', false, 1, '多行文本', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000506000006, 'vogo_test', 9000000000504001111, 'vt.empty', '', 'string', false, 1, '', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000506000007, 'vogo_test', 9000000000504001111, 'vt.item.disabled', 'off', 'string', false, 2, '停用的配置项，不进发布快照', 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000506000008, 'vogo_test', 9000000000504001111, 'vt.item.deleted', 'gone', 'string', false, 1, '在回收站里', 9000000000106000001, 9000000000106000001,
   9000000000106000001, now() - interval '1 day'),
  (9000000000506000009, 'vogo_test', 9000000000504001111, 'vt.' || repeat('k', 253), 'boundary', 'string', false, 1, repeat('备', 500), 9000000000106000001, 9000000000106000001, NULL, NULL);
INSERT INTO shared.config_item (id, tenant_id, namespace_id, key, value, value_type, is_secret, status, remark, created_by, updated_by)
SELECT 9000000000506000009 + g, 'vogo_test', 9000000000504001111, 'vt.item.' || lpad(g::text, 2, '0'), 'value-' || lpad(g::text, 2, '0'),
       'string', false, 1, '', 9000000000106000001, 9000000000106000001
  FROM generate_series(1, 25) g;
-- 其他命名空间的配置项
INSERT INTO shared.config_item (id, tenant_id, namespace_id, key, value, value_type, is_secret, status, remark, created_by, updated_by)
VALUES
  -- TEST application：回滚到 v1 后草稿已同步成 v1 的内容（按键名排序）
  (9000000000506000101, 'vogo_test', 9000000000504001211, 'app.name', '订单服务', 'string', false, 1, '应用名称', 9000000000106000001, 9000000000106000001),
  (9000000000506000102, 'vogo_test', 9000000000504001211, 'log.level', 'debug', 'string', false, 1, '', 9000000000106000001, 9000000000106000001),
  (9000000000506000103, 'vogo_test', 9000000000504001211, 'server.port', '8080', 'number', false, 1, '', 9000000000106000001, 9000000000106000001),
  -- PROD application：v3 待审批的内容就是当前草稿
  (9000000000506000121, 'vogo_test', 9000000000504001311, 'app.name', '订单服务', 'string', false, 1, '应用名称', 9000000000106000001, 9000000000106000001),
  (9000000000506000122, 'vogo_test', 9000000000504001311, 'feature.enabled', 'false', 'boolean', false, 1, '', 9000000000106000001, 9000000000106000001),
  (9000000000506000123, 'vogo_test', 9000000000504001311, 'server.port', '80', 'number', false, 1, '', 9000000000106000001, 9000000000106000001),
  (9000000000506000124, 'vogo_test', 9000000000504001311, 'pay.timeout', '30', 'number', false, 1, '新加的支付超时（秒）', 9000000000106000001, 9000000000106000001),
  -- 公开命名空间 vt.shared
  (9000000000506000141, 'vogo_test', 9000000000504001112, 'shared.timeout', '30', 'number', false, 1, '', 9000000000106000001, 9000000000106000001),
  (9000000000506000142, 'vogo_test', 9000000000504001112, 'shared.retry', '3', 'number', false, 1, '', 9000000000106000001, 9000000000106000001),
  -- json / yaml 命名空间只有 content 一项；名称 128 字的 text 命名空间也只有 content
  (9000000000506000151, 'vogo_test', 9000000000504001113, 'content', '{"name":"vt","enabled":true}', 'json', false, 1, '', 9000000000106000001, 9000000000106000001),
  (9000000000506000152, 'vogo_test', 9000000000504001114, 'content', E'name: vt\nport: 8080', 'text', false, 1, '', 9000000000106000001, 9000000000106000001),
  (9000000000506000153, 'vogo_test', 9000000000504001117, 'content', '纯文本内容', 'text', false, 1, '', 9000000000106000001, 9000000000106000001),
  -- vt_user_service DEV application
  (9000000000506000161, 'vogo_test', 9000000000504002111, 'app.name', '用户服务', 'string', false, 1, '', 9000000000106000001, 9000000000106000001),
  (9000000000506000162, 'vogo_test', 9000000000504002111, 'cache.ttl', '600', 'number', false, 1, '', 9000000000106000001, 9000000000106000001);
-- 批量应用 DEV application 各一项
INSERT INTO shared.config_item (id, tenant_id, namespace_id, key, value, value_type, is_secret, status, remark, created_by, updated_by)
SELECT 9000000000506001000 + g, 'vogo_test', 9000000000504000000 + ((g * 10 + 1) * 10 + 1) * 10 + 1, 'app.name', 'bulk-app-' || g, 'string', false, 1, '',
       9000000000106000001, 9000000000106000001
  FROM generate_series(101, 125) g;

-- 8.4 发布记录。快照文本先算好，snapshot 存它、checksum 是它的 SHA-256。
CREATE TEMP TABLE IF NOT EXISTS vt_cfg_release_plan (
    id bigint PRIMARY KEY, tenant_id varchar(32), namespace_id bigint, version bigint, source_draft_version bigint,
    title varchar(128), comment text, release_type varchar(16), status varchar(16), base_release_id bigint,
    requested_by bigint, reviewed_by bigint, review_comment text, requested_at timestamptz, reviewed_at timestamptz,
    published_at timestamptz, gray_rule jsonb, snapshot_text text) ON COMMIT DROP;

-- 命名空间当前有效配置项（启用、未删除）组成的快照条目
CREATE TEMP TABLE IF NOT EXISTS vt_cfg_ns_items (namespace_id bigint PRIMARY KEY, items jsonb) ON COMMIT DROP;
INSERT INTO vt_cfg_ns_items
SELECT namespace_id, jsonb_agg(jsonb_build_array(key, value, value_type, is_secret, remark) ORDER BY key)
  FROM shared.config_item
 WHERE tenant_id = 'vogo_test' AND status = 1 AND deleted_at IS NULL
 GROUP BY namespace_id;

INSERT INTO vt_cfg_release_plan
VALUES
  -- DEV application：v1 旧版本（只有两项，端口 8000）
  (9000000000507000001, 'vogo_test', 9000000000504001111, 1, 2, '租户测试-首次发布', '上线前的初始配置', 'normal', 'published', 0,
   9000000000106000001, NULL, '', now() - interval '20 days', NULL, now() - interval '20 days', '{"ips": [], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text('[["app.name","订单服务","string",false,"应用名称"],["server.port","8000","number",false,""]]')),
  -- DEV application：v2 当前全量版本：当时还没有 vt.empty，端口是 8081（草稿后来改成 8080 并新增 vt.empty）
  (9000000000507000002, 'vogo_test', 9000000000504001111, 2, 30, '租户测试-补全配置项', '补齐全部配置项', 'normal', 'published', 9000000000507000001,
   9000000000106000001, NULL, '', now() - interval '10 days', NULL, now() - interval '10 days', '{"ips": [], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text((
     SELECT jsonb_agg(CASE WHEN i ->> 0 = 'server.port' THEN jsonb_build_array('server.port', '8081', 'number', false, '') ELSE i END)
       FROM vt_cfg_ns_items n CROSS JOIN jsonb_array_elements(n.items) i
      WHERE n.namespace_id = 9000000000504001111 AND i ->> 0 <> 'vt.empty'))),
  -- DEV application：v3 灰度（生效中）：命中 IP 10.0.0.8 或标签 zone=gray 的实例拿到 feature.enabled=false
  (9000000000507000003, 'vogo_test', 9000000000504001111, 3, 31, '租户测试-灰度关闭新功能', '先对灰度实例关闭 feature.enabled', 'gray', 'published', 9000000000507000002,
   9000000000106000001, NULL, '', now() - interval '2 days', NULL, now() - interval '2 days', '{"ips": ["10.0.0.8"], "labels": {"zone": ["gray"]}}',
   pg_temp.vt_cfg_snapshot_text((
     SELECT jsonb_agg(CASE WHEN i ->> 0 = 'server.port' THEN jsonb_build_array('server.port', '8081', 'number', false, '')
                           WHEN i ->> 0 = 'feature.enabled' THEN jsonb_build_array('feature.enabled', 'false', 'boolean', false, '')
                           ELSE i END)
       FROM vt_cfg_ns_items n CROSS JOIN jsonb_array_elements(n.items) i
      WHERE n.namespace_id = 9000000000504001111 AND i ->> 0 <> 'vt.empty'))),
  -- TEST application：v1 → v2 → v3 灰度（已停止）→ v4 回滚到 v1
  (9000000000507000011, 'vogo_test', 9000000000504001211, 1, 3, '租户测试-测试环境首发', '', 'normal', 'published', 0,
   9000000000106000001, NULL, '', now() - interval '15 days', NULL, now() - interval '15 days', '{"ips": [], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text('[["app.name","订单服务","string",false,"应用名称"],["log.level","debug","string",false,""],["server.port","8080","number",false,""]]')),
  (9000000000507000012, 'vogo_test', 9000000000504001211, 2, 5, '租户测试-调高日志级别', '', 'normal', 'published', 9000000000507000011,
   9000000000106000001, NULL, '', now() - interval '12 days', NULL, now() - interval '12 days', '{"ips": [], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text('[["app.name","订单服务","string",false,"应用名称"],["log.level","warn","string",false,""],["server.port","8080","number",false,""]]')),
  (9000000000507000013, 'vogo_test', 9000000000504001211, 3, 6, '租户测试-灰度 trace 日志', '已停止的灰度', 'gray', 'stopped', 9000000000507000012,
   9000000000106000001, NULL, '', now() - interval '11 days', NULL, now() - interval '11 days', '{"ips": ["10.0.1.5"], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text('[["app.name","订单服务","string",false,"应用名称"],["log.level","trace","string",false,""],["server.port","8080","number",false,""]]')),
  (9000000000507000014, 'vogo_test', 9000000000504001211, 4, 7, '回滚到版本 1', 'warn 级别日志太少，回到 debug', 'rollback', 'published', 9000000000507000012,
   9000000000106000001, NULL, '', now() - interval '9 days', NULL, now() - interval '9 days', '{"ips": [], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text((SELECT items FROM vt_cfg_ns_items WHERE namespace_id = 9000000000504001211))),
  -- PROD application（发布需要审批）：v1 审批通过、v2 驳回、v3 待审批（vt_rd_lead 申请，admin 可审批）
  (9000000000507000021, 'vogo_test', 9000000000504001311, 1, 3, '租户测试-生产首发', '', 'normal', 'published', 0,
   9000000000106000002, 9000000000106000001, '同意上线', now() - interval '8 days', now() - interval '8 days' + interval '1 hour', now() - interval '8 days' + interval '1 hour',
   '{"ips": [], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text('[["app.name","订单服务","string",false,"应用名称"],["feature.enabled","false","boolean",false,""],["server.port","80","number",false,""]]')),
  (9000000000507000022, 'vogo_test', 9000000000504001311, 2, 4, '租户测试-修改生产端口', '改成 8080', 'normal', 'rejected', 9000000000507000021,
   9000000000106000002, 9000000000106000001, '生产端口不能改，驳回', now() - interval '5 days', now() - interval '5 days' + interval '2 hours', NULL,
   '{"ips": [], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text('[["app.name","订单服务","string",false,"应用名称"],["feature.enabled","false","boolean",false,""],["server.port","8080","number",false,""]]')),
  (9000000000507000023, 'vogo_test', 9000000000504001311, 3, 5, '租户测试-新增支付超时', '等待另一位管理员审批', 'normal', 'pending', 9000000000507000021,
   9000000000106000002, NULL, '', now() - interval '3 hours', NULL, NULL, '{"ips": [], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text((SELECT items FROM vt_cfg_ns_items WHERE namespace_id = 9000000000504001311))),
  -- 其他命名空间各一个已发布版本
  (9000000000507000031, 'vogo_test', 9000000000504001112, 1, 2, '租户测试-共享配置', '', 'normal', 'published', 0,
   9000000000106000001, NULL, '', now() - interval '7 days', NULL, now() - interval '7 days', '{"ips": [], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text((SELECT items FROM vt_cfg_ns_items WHERE namespace_id = 9000000000504001112))),
  (9000000000507000032, 'vogo_test', 9000000000504001113, 1, 1, '租户测试-json 配置', '', 'normal', 'published', 0,
   9000000000106000001, NULL, '', now() - interval '6 days', NULL, now() - interval '6 days', '{"ips": [], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text((SELECT items FROM vt_cfg_ns_items WHERE namespace_id = 9000000000504001113))),
  (9000000000507000041, 'vogo_test', 9000000000504002111, 1, 2, '租户测试-用户服务首发', '', 'normal', 'published', 0,
   9000000000106000001, NULL, '', now() - interval '6 days', NULL, now() - interval '6 days', '{"ips": [], "labels": {}}',
   pg_temp.vt_cfg_snapshot_text((SELECT items FROM vt_cfg_ns_items WHERE namespace_id = 9000000000504002111)));
-- 批量应用 DEV application 各一个已发布版本（发布记录翻页）
INSERT INTO vt_cfg_release_plan
SELECT 9000000000507001000 + g, 'vogo_test', n.namespace_id, 1, 1, '租户测试-批量发布' || lpad((g - 100)::text, 2, '0'), '', 'normal', 'published', 0,
       9000000000106000001, NULL, '', now() - interval '4 days' + (g - 100) * interval '1 hour', NULL, now() - interval '4 days' + (g - 100) * interval '1 hour',
       '{"ips": [], "labels": {}}', pg_temp.vt_cfg_snapshot_text(n.items)
  FROM generate_series(101, 125) g
  JOIN vt_cfg_ns_items n ON n.namespace_id = 9000000000504000000 + ((g * 10 + 1) * 10 + 1) * 10 + 1;

INSERT INTO shared.config_release (id, tenant_id, namespace_id, release_key, version, source_draft_version, title, comment, release_type,
                                   snapshot, checksum, gray_rule, status, base_release_id, requested_by, reviewed_by, review_comment,
                                   requested_at, reviewed_at, published_at, created_at, updated_at)
SELECT p.id, p.tenant_id, p.namespace_id, p.id || '-' || left(p.checksum, 12), p.version, p.source_draft_version, p.title, p.comment, p.release_type,
       p.snapshot_text::jsonb, p.checksum, p.gray_rule, p.status, p.base_release_id, p.requested_by, p.reviewed_by, p.review_comment,
       p.requested_at, p.reviewed_at, p.published_at, p.requested_at, COALESCE(p.reviewed_at, p.requested_at)
  FROM (SELECT r.*, encode(sha256(convert_to(r.snapshot_text, 'UTF8')), 'hex') AS checksum FROM vt_cfg_release_plan r WHERE r.tenant_id = 'vogo_test') p;

-- 命名空间的草稿版本、当前版本、当前灰度和发布通知编号与发布记录对齐
UPDATE shared.config_namespace n
   SET draft_version = v.draft_version, current_release_id = v.current_release_id, current_gray_release_id = v.current_gray_release_id,
       notification_id = v.notification_id
  FROM (VALUES
          -- DEV application：v2 之后草稿又改了两次（端口、新增 vt.empty），显示有未发布修改；灰度 v3 生效中
          (9000000000504001111, 32, 9000000000507000002, 9000000000507000003, 9000000000507900001),
          (9000000000504001211, 7, 9000000000507000014, NULL::bigint, 9000000000507900002),
          (9000000000504001311, 5, 9000000000507000021, NULL::bigint, 9000000000507900003),
          (9000000000504001112, 2, 9000000000507000031, NULL::bigint, 9000000000507900004),
          (9000000000504001113, 1, 9000000000507000032, NULL::bigint, 9000000000507900005),
          (9000000000504001114, 1, NULL::bigint, NULL::bigint, 0),
          (9000000000504001117, 1, NULL::bigint, NULL::bigint, 0),
          (9000000000504002111, 2, 9000000000507000041, NULL::bigint, 9000000000507900006)
       ) AS v(namespace_id, draft_version, current_release_id, current_gray_release_id, notification_id)
 WHERE n.tenant_id = 'vogo_test' AND n.id = v.namespace_id;
UPDATE shared.config_namespace n
   SET draft_version = 1, current_release_id = r.id, notification_id = 9000000000507910000 + (r.id - 9000000000507001000)
  FROM shared.config_release r
 WHERE n.tenant_id = 'vogo_test' AND r.tenant_id = 'vogo_test' AND r.namespace_id = n.id
   AND r.id BETWEEN 9000000000507001101 AND 9000000000507001125;

-- 8.5 共享命名空间关联：vt_user_service DEV default 集群关联 vt_order_service 的 vt.shared
INSERT INTO shared.config_namespace_link (id, tenant_id, target_cluster_id, source_namespace_id, namespace_name, status, created_by, updated_by, deleted_by, deleted_at)
VALUES
  (9000000000505000001, 'vogo_test', 9000000000503000211, 9000000000504001112, 'vt.shared', 1, 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000505000002, 'vogo_test', 9000000000503000211, 9000000000504001112, 'vt.shared-alias', 2, 9000000000106000001, 9000000000106000001, NULL, NULL),
  (9000000000505000003, 'vogo_test', 9000000000503000211, 9000000000504001112, 'vt.shared-old', 1, 9000000000106000001, 9000000000106000001,
   9000000000106000001, now() - interval '1 day');

-- 8.6 客户端实例：key_id 是测试 Token 9000000000512000001 的 Key ID（md5('vt_api_token_1')）
INSERT INTO shared.config_instance (id, tenant_id, app_id, environment_id, cluster_name, data_center, namespace_name, key_id, client_ip,
                                    labels, release_key, last_seen_at, created_at, updated_at)
SELECT 9000000000508000000 + v.n, 'vogo_test', v.app_id, v.environment_id, v.cluster_name, v.data_center, v.namespace_name, md5('vt_api_token_1'),
       v.client_ip, v.labels::jsonb, COALESCE((SELECT r.release_key FROM shared.config_release r WHERE r.tenant_id = 'vogo_test' AND r.id = v.release_id), ''),
       now() - v.seen_ago, now() - interval '5 days', now() - v.seen_ago
  FROM (VALUES
          (1, 9000000000501000001, 9000000000502000011, 'default', '', 'application', '10.0.0.8', '{"zone": "gray", "host": "vt-order-01"}', 9000000000507000003, interval '1 minute'),
          (2, 9000000000501000001, 9000000000502000011, 'default', '', 'application', '10.0.0.9', '{"zone": "blue", "host": "vt-order-02"}', 9000000000507000002, interval '2 minutes'),
          (3, 9000000000501000001, 9000000000502000011, 'default', '', 'application', '10.0.0.20', '{}', 9000000000507000001, interval '3 days'),
          (4, 9000000000501000001, 9000000000502000011, 'default', '', 'vt.shared', '10.0.0.9', '{"zone": "blue"}', 9000000000507000031, interval '2 minutes'),
          (5, 9000000000501000001, 9000000000502000013, 'default', '', 'application', '10.1.0.5', '{"idc": "bj"}', 9000000000507000021, interval '30 seconds'),
          (6, 9000000000501000001, 9000000000502000012, 'default', '', 'application', '10.0.1.5', '{}', 9000000000507000014, interval '4 minutes')
       ) AS v(n, app_id, environment_id, cluster_name, data_center, namespace_name, client_ip, labels, release_id, seen_ago);
INSERT INTO shared.config_instance (id, tenant_id, app_id, environment_id, cluster_name, data_center, namespace_name, key_id, client_ip,
                                    labels, release_key, last_seen_at, created_at, updated_at)
SELECT 9000000000508000010 + g, 'vogo_test', 9000000000501000001, 9000000000502000011, 'default', '', 'application', md5('vt_api_token_1'),
       '10.0.2.' || g, jsonb_build_object('host', 'vt-bulk-' || lpad(g::text, 2, '0')),
       (SELECT r.release_key FROM shared.config_release r WHERE r.tenant_id = 'vogo_test' AND r.id = 9000000000507000002),
       now() - g * interval '7 minutes', now() - interval '2 days', now() - g * interval '7 minutes'
  FROM generate_series(1, 25) g;

-- 8.7 接口注册（vogo_test）
INSERT INTO shared.open_api_registration (id, tenant_id, code, name, name_en, status, auth_mode, public_key, config_app_id, config_environment_id,
                                          namespace_scopes, job_id, remark, created_by, updated_by, developer_visible)
VALUES
  (9000000000511000001, 'vogo_test', 'openapi:config:read', '租户测试-读取配置', 'VT read config', 1, 'token',
   'pub_' || md5('vt_api_public_1') || '_' || left(md5('vt_api_public_tag_1'), 24), 0, 0, '[]', 0, 'Token 模式，启用，开发者可申请', 9000000000106000001, 9000000000106000001, true),
  (9000000000511000002, 'vogo_test', 'openapi:config:raw', '租户测试-读取配置文件（公开）', 'VT raw config (public)', 1, 'public',
   'pub_' || md5('vt_api_public_2') || '_' || left(md5('vt_api_public_tag_2'), 24), 9000000000501000001, 9000000000502000011, '["application"]', 0,
   '公开模式，限定 vt_order_service DEV 的 application（publicKey 是占位值，签名对不上，不能真的调用）', 9000000000106000001, 9000000000106000001, false),
  (9000000000511000003, 'vogo_test', 'openapi:config:subscribe', '租户测试-' || repeat('订', 95), repeat('S', 150), 2, 'token',
   'pub_' || md5('vt_api_public_3') || '_' || left(md5('vt_api_public_tag_3'), 24), 0, 0, '[]', 0, '', 9000000000106000001, 9000000000106000001, false),
  (9000000000511000004, 'vogo_test', 'openapi:job:trigger', '租户测试-触发任务（公开，停用）', 'VT trigger job (public, disabled)', 2, 'public',
   'pub_' || md5('vt_api_public_4') || '_' || left(md5('vt_api_public_tag_4'), 24), 0, 0, '[]', 9000000000311000001,
   '绑定任务中心的 vt_job_http_api', 9000000000106000001, 9000000000106000001, false);

-- 8.8 开发者、应用和 API Token（vogo_test）：Key ID 是 md5('vt_api_token_<序号>')，secret_hash 是占位文字的 SHA-256
INSERT INTO shared.open_api_developer (id, tenant_id, member_id, display_name, contact_name, website, agreement_version, agreement_accepted_at,
                                       status, remark)
VALUES
  (9000000000514000001, 'vogo_test', 9000000000201000001, '租户测试-合作方科技', '张三', 'https://partner.example.com', '2026-12-04T00:00:00Z',
   now() - interval '20 days', 1, 'VIP 会员成为开发者');
INSERT INTO shared.open_api_app (id, tenant_id, name, description, owner_type, developer_id, status, api_codes, config_app_id,
                                 config_environment_id, namespace_scopes, job_id, ip_allowlist, ip_allowlist_required, rate_limit_per_minute,
                                 daily_quota, pending_api_codes, pending_reason, pending_at, review_remark, contact_email, remark,
                                 created_by, updated_by, created_at)
VALUES
  (9000000000513000001, 'vogo_test', '租户测试-配置读取应用', '订单服务读取 DEV 配置', 'tenant', 0, 'active',
   '["openapi:config:read", "openapi:config:raw", "openapi:config:subscribe"]', 9000000000501000001, 9000000000502000011,
   '["application", "vt.shared"]', 0, '[]', false, 6000, 0, '[]', '', NULL, '', 'ops@example.com', '自有应用，启用',
   9000000000106000001, 9000000000106000001, now() - interval '15 days'),
  (9000000000513000002, 'vogo_test', '租户测试-任务触发应用', '触发 vt_job_http_api', 'tenant', 0, 'active',
   '["openapi:job:trigger"]', 0, 0, '[]', 9000000000311000001, '[]', false, 600, 10000, '[]', '', NULL, '', '', '每分钟 600 次，每天 1 万次',
   9000000000106000001, 9000000000106000001, now() - interval '14 days'),
  (9000000000513000003, 'vogo_test', '租户测试-停用应用', '', 'tenant', 0, 'disabled',
   '["openapi:config:read"]', 9000000000501000001, 9000000000502000012, '["application"]', 0, '[]', false, 6000, 0, '[]', '', NULL, '', '',
   '停用后调用直接拒绝', 9000000000106000001, 9000000000106000001, now() - interval '13 days'),
  (9000000000513000004, 'vogo_test', '租户测试-开发者待审批应用', '合作方读取订单服务配置', 'developer', 9000000000514000001, 'pending',
   '[]', 0, 0, '[]', 0, '[]', false, 6000, 0, '["openapi:config:read"]', '需要读取订单服务的配置', now() - interval '1 day', '', '', '',
   0, 0, now() - interval '1 day'),
  (9000000000513000005, 'vogo_test', '租户测试-开发者已启用应用', '合作方读取 DEV 配置', 'developer', 9000000000514000001, 'active',
   '["openapi:config:read"]', 9000000000501000001, 9000000000502000011, '["application"]', 0, '["203.0.113.0/24"]', true, 6000, 0,
   '[]', '', NULL, '同意，限定合作方出口', '', '', 0, 9000000000106000001, now() - interval '10 days'),
  (9000000000513000006, 'vogo_test', '租户测试-' || repeat('应', 95), repeat('说', 500), 'tenant', 0, 'active',
   '["openapi:config:read"]', 9000000000501000001, 9000000000502000012, '["*"]', 0, '[]', false, 1, 1, '[]', '', NULL, '', '',
   repeat('注', 500), 9000000000106000001, 9000000000106000001, now() - interval '9 days');
INSERT INTO shared.open_api_app (id, tenant_id, name, owner_type, status, api_codes, created_by, updated_by, created_at)
SELECT 9000000000513000000 + g, 'vogo_test', '租户测试-批量应用' || lpad((g - 100)::text, 2, '0'), 'tenant',
       CASE WHEN g % 4 = 0 THEN 'disabled' ELSE 'active' END, '[]', 9000000000106000001, 9000000000106000001,
       now() - interval '8 days' + (g - 100) * interval '1 hour'
  FROM generate_series(101, 125) g;
INSERT INTO shared.open_api_token (id, tenant_id, app_id, name, token_key, secret_hash, status, expires_at, last_used_at, remark,
                                   created_by, created_by_member, updated_by, created_at)
SELECT 9000000000512000000 + v.n, 'vogo_test', v.app_id, v.name, md5('vt_api_token_' || v.n),
       encode(sha256(convert_to('vogo-testdata-placeholder-token-vogo_test-' || v.n, 'UTF8')), 'hex'),
       v.status, v.expires_at, v.last_used_at, v.remark, v.created_by, v.created_by_member, v.created_by,
       now() - interval '15 days' + v.n * interval '1 hour'
  FROM (VALUES
          (1, 9000000000513000001, '租户测试-配置读取 Token', 1, NULL::timestamptz, now() - interval '10 minutes', '供配置客户端读取 vt_order_service DEV',
           9000000000106000001, 0::bigint),
          (2, 9000000000513000002, '租户测试-任务触发 Token', 1, now() + interval '30 days', NULL::timestamptz, '30 天后过期',
           9000000000106000001, 0::bigint),
          (3, 9000000000513000003, '租户测试-停用 Token', 2, NULL::timestamptz, now() - interval '9 days', '停用后调用直接拒绝',
           9000000000106000001, 0::bigint),
          (4, 9000000000513000001, '租户测试-已过期 Token', 1, now() - interval '1 day', now() - interval '2 days', '过期时间已过',
           9000000000106000001, 0::bigint),
          (5, 9000000000513000003, '租户测试-应用已停用', 1, NULL::timestamptz, NULL::timestamptz, '所属应用已停用，调用会被拒绝',
           9000000000106000001, 0::bigint),
          (6, 9000000000513000006, '租户测试-' || repeat('令', 95), 1, NULL::timestamptz, NULL::timestamptz, repeat('注', 500),
           9000000000106000001, 0::bigint),
          (7, 9000000000513000002, '租户测试-可选项留空', 1, NULL::timestamptz, NULL::timestamptz, '', 9000000000106000001, 0::bigint),
          (8, 9000000000513000005, '租户测试-开发者 Token', 1, now() + interval '365 days', now() - interval '1 hour', '开发者在门户签发',
           0::bigint, 9000000000201000001)
       ) AS v(n, app_id, name, status, expires_at, last_used_at, remark, created_by, created_by_member);

-- 8.9 开放接口定位记录（public，没有 RLS）：与代码一样，每条注册记一条 public、每个 Token 记一条 token
INSERT INTO public.open_api_access_locator (key_id, kind, tenant_id, record_id, created_at)
SELECT public_key, 'public', tenant_id, id, created_at FROM shared.open_api_registration
 WHERE tenant_id = 'vogo_test' AND id BETWEEN 9000000000511000001 AND 9000000000511499999;
INSERT INTO public.open_api_access_locator (key_id, kind, tenant_id, record_id, created_at)
SELECT token_key, 'token', tenant_id, id, created_at FROM shared.open_api_token
 WHERE tenant_id = 'vogo_test' AND id BETWEEN 9000000000512000001 AND 9000000000512499999;

-- ----------------------------------------------------------------------------
-- 8.10 平台租户 default：一个完整应用、一个停用应用、一个已发布版本、一个实例；接口注册和 Token（不建定位记录，原因见本节开头）
-- ----------------------------------------------------------------------------
SET LOCAL app.tenant_id = 'default';

INSERT INTO shared.config_app (id, tenant_id, app_id, name, owner, description, status, created_by, updated_by, created_at)
VALUES
  (9000000000501500001, 'default', 'vd_platform_service', '平台测试-平台服务', '平台测试-运维', '平台租户的测试应用（与测试租户的应用互不可见）', 1, 1, 1, now() - interval '10 days'),
  (9000000000501500002, 'default', 'vd_disabled_service', '平台测试-停用应用', '', '', 2, 1, 1, now() - interval '9 days');
-- 编号：环境 = 500000 + (应用序号-500000)*10 + k，集群 = 500000 + (环境序号-500000)*10 + 1，命名空间 = 500000 + (集群序号-500000)*10 + 1
INSERT INTO shared.config_environment (id, tenant_id, app_id, code, name, require_approval, status, sort, created_by, updated_by)
SELECT 9000000000502500000 + a.n * 10 + e.k, 'default', 9000000000501500000 + a.n, e.code, e.name, e.k = 3, 1, e.k, 1, 1
  FROM (VALUES (1), (2)) a(n)
 CROSS JOIN (VALUES (1, 'DEV', '开发环境'), (2, 'TEST', '测试环境'), (3, 'PROD', '生产环境')) AS e(k, code, name);
INSERT INTO shared.config_cluster (id, tenant_id, environment_id, code, name, data_center, status, sort, created_by, updated_by)
SELECT 9000000000503500000 + (e.id - 9000000000502500000) * 10 + 1, 'default', e.id, 'default', '默认集群', '', 1, 1, 1, 1
  FROM shared.config_environment e
 WHERE e.tenant_id = 'default' AND e.id BETWEEN 9000000000502500000 AND 9000000000502999999;
INSERT INTO shared.config_namespace (id, tenant_id, app_id, cluster_id, name, format, is_public, draft_version, status, remark, created_by, updated_by)
SELECT 9000000000504500000 + (c.id - 9000000000503500000) * 10 + 1, 'default', e.app_id, c.id, 'application', 'properties', false, 0, 1, '', 1, 1
  FROM shared.config_cluster c JOIN shared.config_environment e ON e.tenant_id = c.tenant_id AND e.id = c.environment_id
 WHERE c.tenant_id = 'default' AND c.id BETWEEN 9000000000503500000 AND 9000000000503999999;

-- vd_platform_service DEV application 的命名空间编号：环境 500011 → 集群 500111 → 命名空间 501111
INSERT INTO shared.config_item (id, tenant_id, namespace_id, key, value, value_type, is_secret, status, remark, created_by, updated_by)
VALUES
  (9000000000506500001, 'default', 9000000000504501111, 'app.name', '平台服务', 'string', false, 1, '', 1, 1),
  (9000000000506500002, 'default', 9000000000504501111, 'server.port', '9000', 'number', false, 1, '', 1, 1);

INSERT INTO shared.config_release (id, tenant_id, namespace_id, release_key, version, source_draft_version, title, comment, release_type,
                                   snapshot, checksum, gray_rule, status, base_release_id, requested_by, review_comment,
                                   requested_at, published_at, created_at, updated_at)
SELECT 9000000000507500001, 'default', 9000000000504501111, '9000000000507500001-' || left(s.checksum, 12), 1, 2, '平台测试-首次发布', '', 'normal',
       s.txt::jsonb, s.checksum, '{"ips": [], "labels": {}}', 'published', 0, 1, '',
       now() - interval '5 days', now() - interval '5 days', now() - interval '5 days', now() - interval '5 days'
  FROM (SELECT t.txt, encode(sha256(convert_to(t.txt, 'UTF8')), 'hex') AS checksum
          FROM (SELECT pg_temp.vt_cfg_snapshot_text(jsonb_agg(jsonb_build_array(key, value, value_type, is_secret, remark))) AS txt
                  FROM shared.config_item WHERE tenant_id = 'default' AND namespace_id = 9000000000504501111 AND status = 1 AND deleted_at IS NULL) t) s;
UPDATE shared.config_namespace
   SET draft_version = 2, current_release_id = 9000000000507500001, notification_id = 9000000000507950001
 WHERE tenant_id = 'default' AND id = 9000000000504501111;

INSERT INTO shared.config_instance (id, tenant_id, app_id, environment_id, cluster_name, data_center, namespace_name, key_id, client_ip,
                                    labels, release_key, last_seen_at, created_at, updated_at)
SELECT 9000000000508500001, 'default', 9000000000501500001, 9000000000502500011, 'default', '', 'application', md5('vd_api_token_500001'),
       '10.9.0.1', '{"host": "vd-platform-01"}', r.release_key, now() - interval '1 minute', now() - interval '1 day', now() - interval '1 minute'
  FROM shared.config_release r WHERE r.tenant_id = 'default' AND r.id = 9000000000507500001;

INSERT INTO shared.open_api_registration (id, tenant_id, code, name, name_en, status, auth_mode, public_key, config_app_id, config_environment_id,
                                          namespace_scopes, job_id, remark, created_by, updated_by)
VALUES
  (9000000000511500001, 'default', 'openapi:config:read', '平台测试-读取配置', 'VD read config', 1, 'token',
   'pub_' || md5('vd_api_public_500001') || '_' || left(md5('vd_api_public_tag_500001'), 24), 0, 0, '[]', 0, '平台租户的注册（没有定位记录）', 1, 1);
INSERT INTO shared.open_api_app (id, tenant_id, name, owner_type, status, api_codes, config_app_id, config_environment_id, namespace_scopes,
                                 job_id, remark, created_by, updated_by)
VALUES
  (9000000000513500001, 'default', '平台测试-配置读取应用', 'tenant', 'active', '["openapi:config:read"]', 9000000000501500001,
   9000000000502500011, '["application"]', 0, '平台租户的自有应用', 1, 1),
  (9000000000513500002, 'default', '平台测试-任务触发应用', 'tenant', 'active', '["openapi:job:trigger"]', 0, 0, '[]',
   9000000000311500001, '绑定任务 vd_job_http_api', 1, 1);
INSERT INTO shared.open_api_token (id, tenant_id, app_id, name, token_key, secret_hash, status, expires_at, remark, created_by, updated_by)
VALUES
  (9000000000512500001, 'default', 9000000000513500001, '平台测试-配置读取 Token', md5('vd_api_token_500001'),
   encode(sha256(convert_to('vogo-testdata-placeholder-token-default-500001', 'UTF8')), 'hex'), 1, NULL,
   '平台租户的 Token（没有定位记录，轮换会报记录已变化）', 1, 1),
  (9000000000512500002, 'default', 9000000000513500002, '平台测试-停用 Token', md5('vd_api_token_500002'),
   encode(sha256(convert_to('vogo-testdata-placeholder-token-default-500002', 'UTF8')), 'hex'), 2, NULL,
   '停用的 Token', 1, 1);

-- ----------------------------------------------------------------------------
-- 9. 租户管理（套餐、商务、续费、备份与数据导出）和流程中心
--
-- 9.1 租户管理（平台功能，数据在 public 表，没有 RLS）
--   页面：租户管理 → 租户列表/详情（续费记录）、套餐管理、订阅订单（付款、退款、发票、合同）、备份恢复；
--         测试租户里的「系统管理 → 我的订阅」「数据导出」。
--   套餐 tenant_package（表号 001）：核心测试套餐 '9000000000001000001' 在第 2 节；这里补 26 个：
--     启用（基础版，菜单为工作台和系统管理子树）、停用、已删除（回收站 tenant:package，只写 deleted_by/deleted_at）、
--     名称满 100 字/编码满 50 字/备注留空、免费（单价 0）、专业版（允许自定义品牌、版本号 3）、20 个批量套餐（翻页）。
--     菜单只取平台菜单模板里非平台专属、非回收站权限的菜单（vt_menu_template 临时表，第 2 节建），不含 VdTest* 测试菜单。
--   订单 tenant_order（002，全部属于 vogo_test；表约束禁止平台租户下单）：
--     待支付（平台建单）、待支付续费申请（每个租户只能有一笔，uk_tenant_order_pending_renewal）、已支付（线下/支付宝）、
--     已关闭（平台单/续费单）、已删除（回收站 tenant:order）、标题满 200 字且金额 0、美元待支付单、20 个批量已关闭订单（翻页）。
--   付款 tenant_payment（003）：三笔已支付订单各一笔成功流水；线下收款按 orderPaymentRawPayload 写确认人和备注。
--   退款 tenant_refund（004）：success（线下）、closed、abnormal、pending、processing（后四个用支付宝）。
--     退款查询任务（commerce_refund_reconcile.go）只轮询 provider='wechat_pay' 的 pending/processing/abnormal 退款，
--     支付宝的不会被领取，不会发出对外请求；默认各官方渠道都未启用，后台点「重试」只会提示渠道未启用。
--   发票 tenant_invoice（006）：已申请、已开具（有发票号、开具时间、文件地址）、已驳回、已作废、已删除（回收站）、抬头满 200 字。
--   合同 tenant_contract（005）：草稿、审核中、已通过、已驳回、已签署、已归档、已删除（回收站）、名称满 200 字。
--     有效发票 + 占用金额的退款都不超过订单金额（与开票、退款的校验一致）。
--   续费记录 tenant_renewal_record（007）：订单支付续费、手工续费，共 25 条（租户详情里翻页）。
--   备份 tenant_backup_record（008）：人工备份成功/失败、删除前归档（示例）、数据导出成功（未过期）/失败/已过期，
--     加 20 条历史人工备份（翻页）。不造 queued、running：会被备份和导出 worker 领取执行。
--     所有「成功」的记录都没有真实文件：下载、恢复会报文件不存在。路径写成开发模式数据目录下的相对路径
--     vogo/backups/vogo_test/...，路径在备份目录内，过期清理不会报「路径不在备份目录」。数据导出的成功、失败记录
--     到期时间在 7 天后，期间不会被每小时的过期清理处理。
--   未覆盖：支付配置（407 页面）存在平台 sys_config 的 payment 分组，每个字段都是信封密文（envelope），SQL 造不出，
--     在后台手工配置；tenant_order 里平台租户的数据（表约束禁止）；其他租户（public.tenant 只放测试租户这一行）。
--
-- 9.2 流程中心（两边都放，shared 表，RLS 按 app.tenant_id）
--   页面：流程中心 → 我的待办、发起申请、流程实例、流程定义、流程健康检查。
--   vogo_test：
--     定义 flow_definition（521）：请假审批（已发布 v1，三节点：负责人审批、天数>3 时总经理审批、抄送市场部）、
--       报销审批（已发布两个版本 v1/v2，先抄送再按角色审批）、未发布草稿、已停用流程、名称/编码/分类/说明取满列宽且未发布、
--       审批人失效（指定的审批人 vt_disabled 已停用，健康检查报审批人失效）、24 个批量草稿（翻页，共 30 个）。
--     版本 flow_version（522）、发起权限 flow_definition_role（523，引用测试角色，多数测试用户能发起请假）。
--     实例 flow_instance（524）：运行中（待 vt_rd_lead 审批）、运行中且已超时（due_at 已过）、运行中且委托给 vt_multi_role、
--       运行中报销（抄送未读 + 角色审批待办）、已退回、已阻塞（审批人失效）、已通过（含抄送已读）、已拒绝、已撤回，
--       加 20 个已结束的批量实例（翻页，共 29 个）。终态都有 ended_at（表约束），结束时间在 180 天内，不会被历史清理删掉。
--     任务 flow_task（525）：pending / approved / rejected / returned / read / cancelled 都有，审批人分布在不同测试用户。
--     事件 flow_event（526）：start、approve、reject、return、cancel、read、blocked（系统意见存编码 + text_params）。
--     委托 flow_delegation（527）：有效（vt_rd_lead → vt_multi_role，新的请假待办会转给 vt_multi_role）、已停用、已过期、尚未生效。
--     超时的待办会被流程巡检（每分钟）催办：只在本租户写站内信（admin_notice），不发站外消息，随测试租户一起清理。
--   default：采购审批（已发布）、未发布草稿；运行中实例（待 vd_ops_lead 审批，到期时间 30 天后，避免平台租户里
--     产生清理不到的催办站内信）、已通过实例；一条已停用的委托。
--   未覆盖：流程运行参数（flow.* 系统配置）用默认值；转交（transfer）、重新提交（resubmit）、重试（retry）、终止（terminate）
--     这几种操作记录只能在后台操作产生，这里不造。
--
-- 删除批次号：本节没有用到（回收站资源 tenant:package/order/contract/invoice 都不是批量资源）。
-- ----------------------------------------------------------------------------

-- public 下的表没有 RLS；这里先按约定设一次租户上下文，流程中心部分再切换。
SET LOCAL app.tenant_id = 'default';

-- ============================================================================
-- 9.1 套餐（public.tenant_package）
-- ============================================================================
INSERT INTO public.tenant_package (id, name, code, max_users, max_storage, menu_ids, status, sort, remark, created_by,
                                   deleted_by, deleted_at, version, monthly_price_cents, allow_custom_brand)
SELECT p.id, p.name, p.code, p.max_users, p.max_storage, p.menu_ids, p.status, p.sort, p.remark, 1,
       p.deleted_by, p.deleted_at, p.version, p.price, p.brand
  FROM (VALUES
    ('9000000000001000002', '平台测试-基础版', 'vd_pkg_basic', 20, 1024::bigint,
     (SELECT COALESCE(jsonb_agg(t.id ORDER BY t.id), '[]'::jsonb) FROM vt_menu_template t
       WHERE NOT t.is_protected AND NOT t.is_recycle
         AND (t.id IN (100, 200) OR t.tree_path LIKE '0/100/%' OR t.tree_path LIKE '0/200/%')),
     1, 1, '只含工作台和系统管理', NULL::bigint, NULL::timestamptz, 1, 2900::bigint, false),
    ('9000000000001000003', '平台测试-已停用套餐', 'vd_pkg_disabled', 10, 512::bigint, '[]'::jsonb, 2, 2, '停用的套餐不能分给新租户', NULL, NULL, 1, 1900, false),
    ('9000000000001000004', '平台测试-已删除套餐', 'vd_pkg_deleted', 10, 512::bigint, '[]'::jsonb, 1, 3, '在回收站里，可恢复（恢复后为停用）', 1::bigint, now() - interval '3 days', 2, 990, false),
    ('9000000000001000005', '平台测试-' || repeat('套', 95), 'vd_' || repeat('b', 47), 0, 0::bigint, '[]'::jsonb, 1, 4, NULL, NULL, NULL, 1, 0, false),
    ('9000000000001000006', '平台测试-免费版', 'vd_pkg_free', 5, 100::bigint, '[]'::jsonb, 1, 5, '单价 0，线下定价', NULL, NULL, 1, 0, false),
    ('9000000000001000007', '平台测试-专业版', 'vd_pkg_pro', 200, 102400::bigint,
     (SELECT COALESCE(jsonb_agg(t.id ORDER BY t.id), '[]'::jsonb) FROM vt_menu_template t WHERE NOT t.is_protected AND NOT t.is_recycle),
     1, 6, '允许自定义品牌，改过两次菜单', NULL, NULL, 3, 19900, true)
  ) AS p(id, name, code, max_users, max_storage, menu_ids, status, sort, remark, deleted_by, deleted_at, version, price, brand);
INSERT INTO public.tenant_package (id, name, code, max_users, max_storage, menu_ids, status, sort, remark, created_by,
                                   version, monthly_price_cents, allow_custom_brand, created_at, updated_at)
SELECT (9000000000001000100 + g)::text, '平台测试-批量套餐' || lpad(g::text, 2, '0'), 'vd_pkg_bulk_' || lpad(g::text, 2, '0'),
       g * 10, g * 1024, '[]'::jsonb, CASE WHEN g % 5 = 0 THEN 2 ELSE 1 END, 100 + g, '翻页用', 1,
       1, g * 100, g % 2 = 0, now() - g * interval '1 day', now() - g * interval '1 day'
  FROM generate_series(1, 20) g;

-- ============================================================================
-- 9.1 订单（public.tenant_order）：编号 002；订单号按 buildCommerceOrderNo 的格式 ORD<UTC 时间><租户>...
-- ============================================================================
INSERT INTO public.tenant_order (id, order_no, tenant_id, package_id, subject, amount_cents, currency, months, status,
                                 pay_method, paid_at, remark, created_by, deleted_by, deleted_at, order_type, created_at, updated_at)
VALUES
  ('9000000000002000001', 'ORD20261201080000VOGOTEST900001', 'vogo_test', '9000000000001000001', '租户测试-待支付订单（平台建单）',
   29700, 'CNY', 3, 1, '', NULL, '等待线下付款', 1, NULL, NULL, 'platform', now() - interval '2 days', now() - interval '2 days'),
  ('9000000000002000002', 'ORD20261205080000VOGOTEST900002', 'vogo_test', '9000000000001000001', '租户测试-待支付续费申请',
   9900, 'CNY', 1, 1, 'offline', NULL, '', 9000000000106000001, NULL, NULL, 'renewal', now() - interval '1 day', now() - interval '1 day'),
  ('9000000000002000003', 'ORD20261101080000VOGOTEST900003', 'vogo_test', '9000000000001000001', '租户测试-已支付订单（线下收款）',
   29700, 'CNY', 3, 2, 'offline', now() - interval '40 days', '', 1, NULL, NULL, 'platform', now() - interval '41 days', now() - interval '40 days'),
  ('9000000000002000004', 'ORD20261015080000VOGOTEST900004', 'vogo_test', '9000000000001000001', '租户测试-已支付续费（支付宝）',
   29700, 'CNY', 3, 2, 'alipay', now() - interval '58 days', '', 9000000000106000001, NULL, NULL, 'renewal', now() - interval '58 days', now() - interval '58 days'),
  ('9000000000002000005', 'ORD20261001080000VOGOTEST900005', 'vogo_test', '9000000000001000007', '租户测试-已支付订单（支付宝，有退款中）',
   59700, 'CNY', 3, 2, 'alipay', now() - interval '70 days', '', 1, NULL, NULL, 'platform', now() - interval '71 days', now() - interval '70 days'),
  ('9000000000002000006', 'ORD20260901080000VOGOTEST900006', 'vogo_test', '9000000000001000001', '租户测试-已关闭续费申请',
   9900, 'CNY', 1, 3, 'offline', NULL, '', 9000000000106000001, NULL, NULL, 'renewal', now() - interval '100 days', now() - interval '99 days'),
  ('9000000000002000007', 'ORD20260801080000VOGOTEST900007', 'vogo_test', '9000000000001000002', '租户测试-已关闭订单（平台建单）',
   8700, 'CNY', 3, 3, '', NULL, '客户放弃', 1, NULL, NULL, 'platform', now() - interval '130 days', now() - interval '129 days'),
  ('9000000000002000008', 'ORD20260701080000VOGOTEST900008', 'vogo_test', '9000000000001000004', '租户测试-已删除订单',
   990, 'CNY', 1, 3, '', NULL, '在回收站里', 1, 1, now() - interval '5 days', 'platform', now() - interval '160 days', now() - interval '5 days'),
  ('9000000000002000009', 'ORD20261210080000VOGOTEST900009', 'vogo_test', '9000000000001000006', '租户测试-' || repeat('标', 195),
   0, 'CNY', 12, 3, '', NULL, '', 1, NULL, NULL, 'platform', now() - interval '3 days', now() - interval '3 days'),
  ('9000000000002000010', 'ORD20261211080000VOGOTEST900010', 'vogo_test', '9000000000001000002', '租户测试-美元待支付订单',
   1200, 'USD', 6, 1, '', NULL, '', 1, NULL, NULL, 'platform', now() - interval '12 hours', now() - interval '12 hours');
INSERT INTO public.tenant_order (id, order_no, tenant_id, package_id, subject, amount_cents, currency, months, status, pay_method,
                                 remark, created_by, order_type, created_at, updated_at)
SELECT (9000000000002000100 + g)::text, 'ORD' || to_char(now() - g * interval '7 days', 'YYYYMMDD') || '000000VOGOTEST9001' || lpad(g::text, 2, '0'),
       'vogo_test', CASE WHEN g % 2 = 0 THEN '9000000000001000002' ELSE '9000000000001000001' END,
       '租户测试-批量已关闭订单' || lpad(g::text, 2, '0'), 9900 * (1 + g % 3), 'CNY', 1 + g % 3, 3, '', '翻页用', 1,
       CASE WHEN g % 3 = 0 THEN 'renewal' ELSE 'platform' END, now() - g * interval '7 days', now() - g * interval '7 days'
  FROM generate_series(1, 20) g;

-- 付款流水（003）：callback_id = 渠道:交易号（NormalizePaymentCallbackKey）
INSERT INTO public.tenant_payment (id, tenant_id, order_id, provider, provider_trade_no, callback_id, amount_cents, status, raw_payload, paid_at, created_at)
VALUES
  ('9000000000003000001', 'vogo_test', '9000000000002000003', 'offline', 'VT-VOUCHER-0001', 'offline:VT-VOUCHER-0001', 29700, 'success',
   jsonb_build_object('provider', 'offline', 'providerTradeNo', 'VT-VOUCHER-0001', 'remark', '银行转账已到账',
                      'confirmedBy', '1', 'confirmedByName', 'admin',
                      'confirmedAt', to_char((now() - interval '40 days') AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')),
   now() - interval '40 days', now() - interval '40 days'),
  ('9000000000003000002', 'vogo_test', '9000000000002000004', 'alipay', '2026101522001400000000000001', 'alipay:2026101522001400000000000001', 29700, 'success',
   '{"provider": "alipay", "providerTradeNo": "2026101522001400000000000001"}'::jsonb, now() - interval '58 days', now() - interval '58 days'),
  ('9000000000003000003', 'vogo_test', '9000000000002000005', 'alipay', '2026100122001400000000000002', 'alipay:2026100122001400000000000002', 59700, 'success',
   '{"provider": "alipay", "providerTradeNo": "2026100122001400000000000002"}'::jsonb, now() - interval '70 days', now() - interval '70 days');

-- 退款（004）：编号即退款请求号（16-32 位字母数字），渠道和交易号是原付款的快照
INSERT INTO public.tenant_refund (id, tenant_id, order_id, amount_cents, status, reason, refunded_at, created_by, created_at,
                                  provider, provider_trade_no, provider_refund_no, next_query_at, last_query_at, last_error_code, updated_at)
VALUES
  ('9000000000004000001', 'vogo_test', '9000000000002000003', 1000, 'success', '租户测试-部分退款（线下）', now() - interval '35 days', 1, now() - interval '35 days',
   'offline', 'VT-VOUCHER-0001', '', now() - interval '35 days', NULL, '', now() - interval '35 days'),
  ('9000000000004000002', 'vogo_test', '9000000000002000004', 2000, 'closed', '租户测试-渠道关闭的退款', NULL, 1, now() - interval '50 days',
   'alipay', '2026101522001400000000000001', 'VT-REFUND-0002', now() - interval '49 days', now() - interval '49 days', '', now() - interval '49 days'),
  ('9000000000004000003', 'vogo_test', '9000000000002000004', 5000, 'abnormal', '租户测试-结果异常待核对', NULL, 1, now() - interval '20 days',
   'alipay', '2026101522001400000000000001', '', now() - interval '19 days', now() - interval '19 days', 'provider_query_failed', now() - interval '19 days'),
  ('9000000000004000004', 'vogo_test', '9000000000002000005', 1000, 'pending', '租户测试-退款申请中', NULL, 1, now() - interval '2 hours',
   'alipay', '2026100122001400000000000002', '', now() + interval '1 day', NULL, '', now() - interval '2 hours'),
  ('9000000000004000005', 'vogo_test', '9000000000002000005', 2000, 'processing', '租户测试-渠道处理中', NULL, 1, now() - interval '1 day',
   'alipay', '2026100122001400000000000002', 'VT-REFUND-0005', now() + interval '1 day', now() - interval '23 hours', '', now() - interval '23 hours');

-- 发票（006）：已开具要有发票号和开具时间（表约束）；作废的保留原发票号
INSERT INTO public.tenant_invoice (id, tenant_id, order_id, title, tax_no, amount_cents, status, remark, created_by, deleted_by,
                                   created_at, updated_at, deleted_at, invoice_no, issued_at, attachment_id, file_url)
VALUES
  ('9000000000006000001', 'vogo_test', '9000000000002000003', '租户测试-有限公司', '91110000MA00VT0001', 20000, 'issued', '已开具电子发票', 1, NULL,
   now() - interval '38 days', now() - interval '37 days', NULL, 'VT00000001', now() - interval '37 days', 0, 'https://example.com/invoices/vt00000001.pdf'),
  ('9000000000006000002', 'vogo_test', '9000000000002000004', '租户测试-有限公司', '91110000MA00VT0001', 10000, 'applied', '', 9000000000106000001, NULL,
   now() - interval '10 days', now() - interval '10 days', NULL, '', NULL, 0, ''),
  ('9000000000006000003', 'vogo_test', '9000000000002000003', '租户测试-抬头写错', '', 8700, 'rejected', '抬头与合同不一致', 1, NULL,
   now() - interval '39 days', now() - interval '39 days', NULL, '', NULL, 0, ''),
  ('9000000000006000004', 'vogo_test', '9000000000002000003', '租户测试-已作废发票', '91110000MA00VT0001', 5000, 'voided', '开错金额后作废', 1, NULL,
   now() - interval '39 days', now() - interval '38 days', NULL, 'VT00000000', now() - interval '39 days', 0, ''),
  ('9000000000006000005', 'vogo_test', '9000000000002000003', '租户测试-已删除发票', '', 1000, 'rejected', '在回收站里', 1, 1,
   now() - interval '36 days', now() - interval '4 days', now() - interval '4 days', '', NULL, 0, ''),
  ('9000000000006000006', 'vogo_test', '9000000000002000004', '租户测试-' || repeat('抬', 195), repeat('9', 64), 3000, 'applied', '', 9000000000106000001, NULL,
   now() - interval '9 days', now() - interval '9 days', NULL, '', NULL, 0, '');

-- 合同（005）：审核中及之后的状态要有附件（地址或附件编号），审核结果写审核人和时间
INSERT INTO public.tenant_contract (id, tenant_id, order_id, name, attachment_id, attachment_url, status, remark, created_by, updated_by,
                                    deleted_by, created_at, updated_at, deleted_at, reviewed_by, reviewed_at, archived_at)
VALUES
  ('9000000000005000001', 'vogo_test', '9000000000002000001', '租户测试-草稿合同', 0, '', 'draft', '', 1, NULL, NULL,
   now() - interval '2 days', now() - interval '2 days', NULL, NULL, NULL, NULL),
  ('9000000000005000002', 'vogo_test', '9000000000002000003', '租户测试-审核中合同', 0, 'https://example.com/contracts/vt-0002.pdf', 'reviewing', '', 1, 1, NULL,
   now() - interval '40 days', now() - interval '39 days', NULL, NULL, NULL, NULL),
  ('9000000000005000003', 'vogo_test', '9000000000002000004', '租户测试-已通过合同', 0, 'https://example.com/contracts/vt-0003.pdf', 'approved', '条款无误', 1, 1, NULL,
   now() - interval '57 days', now() - interval '56 days', NULL, 1, now() - interval '56 days', NULL),
  ('9000000000005000004', 'vogo_test', '9000000000002000005', '租户测试-已驳回合同', 0, 'https://example.com/contracts/vt-0004.pdf', 'rejected', '缺少盖章页', 1, 1, NULL,
   now() - interval '69 days', now() - interval '68 days', NULL, 1, now() - interval '68 days', NULL),
  ('9000000000005000005', 'vogo_test', '9000000000002000003', '租户测试-已签署合同', 0, 'https://example.com/contracts/vt-0005.pdf', 'signed', '双方已签署', 1, 1, NULL,
   now() - interval '40 days', now() - interval '38 days', NULL, 1, now() - interval '39 days', NULL),
  ('9000000000005000006', 'vogo_test', '9000000000002000004', '租户测试-已归档合同', 0, 'https://example.com/contracts/vt-0006.pdf', 'archived', '已归档', 1, 1, NULL,
   now() - interval '58 days', now() - interval '30 days', NULL, 1, now() - interval '57 days', now() - interval '30 days'),
  ('9000000000005000007', 'vogo_test', '9000000000002000007', '租户测试-已删除合同', 0, '', 'draft', '在回收站里', 1, 1, 1,
   now() - interval '130 days', now() - interval '6 days', now() - interval '6 days', NULL, NULL, NULL),
  ('9000000000005000008', 'vogo_test', '9000000000002000010', '租户测试-' || repeat('合', 195), 0, '', 'draft', '', 1, NULL, NULL,
   now() - interval '12 hours', now() - interval '12 hours', NULL, NULL, NULL, NULL);

-- 续费记录（007）：两条对应已支付订单，一条手工续费，22 条历史记录（翻页）
INSERT INTO public.tenant_renewal_record (id, tenant_id, source, order_no, old_expire_at, new_expire_at, operator_id, remark, created_at)
VALUES
  ('9000000000007000001', 'vogo_test', 'order', 'ORD20261101080000VOGOTEST900003', now() + interval '9 months', now() + interval '12 months', 1, '', now() - interval '40 days'),
  ('9000000000007000002', 'vogo_test', 'order', 'ORD20261015080000VOGOTEST900004', now() + interval '6 months', now() + interval '9 months', 1, '', now() - interval '58 days'),
  ('9000000000007000003', 'vogo_test', 'platform', '', NULL, now() + interval '6 months', 1, '租户测试-平台手工续费（原到期时间为空）', now() - interval '90 days');
INSERT INTO public.tenant_renewal_record (id, tenant_id, source, order_no, old_expire_at, new_expire_at, operator_id, remark, created_at)
SELECT (9000000000007000100 + g)::text, 'vogo_test', 'platform', '', now() - (g + 1) * interval '1 month', now() - g * interval '1 month', 1,
       '租户测试-历史续费' || lpad(g::text, 2, '0'), now() - (100 + g * 30) * interval '1 day'
  FROM generate_series(1, 22) g;

-- 备份与数据导出（008）：没有 queued、running；本地存储（driver=local，storage_config_id 为空），文件都不存在
INSERT INTO public.tenant_backup_record (id, tenant_id, type, status, path, size, error, remark, language, created_by, updated_by,
                                         created_at, updated_at, driver, object_key, attempts, lease_token, lease_until,
                                         next_attempt_at, started_at, finished_at, expires_at, storage_config_id)
VALUES
  ('9000000000008000001', 'vogo_test', 'manual', 'success', 'vogo/backups/vogo_test/vogo_test-20261201080000-9000000000008000001.json',
   1048576, '', '租户测试-人工备份（文件不存在，下载和恢复会失败）', 'zh-CN', 1, NULL, now() - interval '11 days', now() - interval '11 days', 'local',
   'vogo/backups/vogo_test/vogo_test-20261201080000-9000000000008000001.json', 1, '', NULL, now() - interval '11 days',
   now() - interval '11 days', now() - interval '11 days' + interval '30 seconds', NULL, NULL),
  ('9000000000008000002', 'vogo_test', 'manual', 'failed', 'vogo/backups/vogo_test/vogo_test-20261202080000-9000000000008000002.json',
   0, 'backup.record_failed', '租户测试-失败的人工备份', 'zh-CN', 1, NULL, now() - interval '10 days', now() - interval '10 days', 'local',
   '', 3, '', NULL, now() - interval '10 days', now() - interval '10 days', now() - interval '10 days' + interval '2 minutes', NULL, NULL),
  ('9000000000008000003', 'vogo_test', 'archive', 'success', 'vogo/backups/vogo_test/vogo_test-20261203080000-9000000000008000003.json',
   524288, '', '租户测试-删除前归档（示例，测试租户并没有被删除）', 'zh-CN', 1, NULL, now() - interval '9 days', now() - interval '9 days', 'local',
   'vogo/backups/vogo_test/vogo_test-20261203080000-9000000000008000003.json', 1, '', NULL, now() - interval '9 days',
   now() - interval '9 days', now() - interval '9 days' + interval '20 seconds', NULL, NULL),
  ('9000000000008000004', 'vogo_test', 'data_export', 'success', 'vogo/backups/vogo_test/9000000000008000004.zip',
   2097152, '', '', 'zh-CN', 9000000000106000001, NULL, now() - interval '1 day', now() - interval '1 day', 'local',
   'vogo/backups/vogo_test/9000000000008000004.zip', 1, '', NULL, now() - interval '1 day',
   now() - interval '1 day', now() - interval '1 day' + interval '1 minute', now() + interval '7 days', NULL),
  ('9000000000008000005', 'vogo_test', 'data_export', 'failed', 'vogo/backups/vogo_test/9000000000008000005.zip',
   0, 'backup.data_export_failed', '', 'en-US', 9000000000106000006, NULL, now() - interval '2 days', now() - interval '2 days', 'local',
   '', 3, '', NULL, now() - interval '2 days', now() - interval '2 days', now() - interval '2 days' + interval '5 minutes', now() + interval '7 days', NULL),
  ('9000000000008000006', 'vogo_test', 'data_export', 'expired', 'vogo/backups/vogo_test/9000000000008000006.zip',
   1572864, '', '', 'zh-CN', 9000000000106000001, NULL, now() - interval '20 days', now() - interval '6 days', 'local',
   'vogo/backups/vogo_test/9000000000008000006.zip', 1, '', NULL, now() - interval '20 days',
   now() - interval '20 days', now() - interval '20 days' + interval '1 minute', now() - interval '6 days', NULL);
INSERT INTO public.tenant_backup_record (id, tenant_id, type, status, path, size, error, remark, language, created_by, created_at, updated_at,
                                         driver, object_key, attempts, next_attempt_at, started_at, finished_at)
SELECT (9000000000008000100 + g)::text, 'vogo_test', 'manual', CASE WHEN g % 7 = 0 THEN 'failed' ELSE 'success' END,
       'vogo/backups/vogo_test/vogo_test-' || to_char(now() - g * interval '1 day', 'YYYYMMDD') || '020000-' || (9000000000008000100 + g) || '.json',
       CASE WHEN g % 7 = 0 THEN 0 ELSE 1000000 + g * 1000 END, CASE WHEN g % 7 = 0 THEN 'backup.record_failed' ELSE '' END,
       '租户测试-历史备份' || lpad(g::text, 2, '0'), 'zh-CN', 1, now() - (12 + g) * interval '1 day', now() - (12 + g) * interval '1 day',
       'local', '', 1, now() - (12 + g) * interval '1 day', now() - (12 + g) * interval '1 day', now() - (12 + g) * interval '1 day' + interval '30 seconds'
  FROM generate_series(1, 20) g;

-- ============================================================================
-- 9.2 流程中心（vogo_test）
-- ============================================================================
SET LOCAL app.tenant_id = 'vogo_test';

-- 流程配置：fields + steps，结构见 internal/model/flowcenter.Config；发布时按 validateConfig 校验。
-- 请假审批：负责人 vt_rd_lead 审批 → 天数大于 3 时总经理 vt_all_scope 审批 → 抄送 vt_market
INSERT INTO shared.flow_definition (id, tenant_id, code, name, category, description, enabled, draft, revision, published_version_id,
                                    created_by, updated_by, created_at, updated_at)
VALUES
  (9000000000521000001, 'vogo_test', 'vt_leave', '租户测试-请假审批', '人事', '三个节点：负责人审批、天数大于 3 天时总经理审批、抄送市场部', true,
   '{"fields":[{"key":"leaveType","label":"请假类型","type":"select","required":true,"options":["年假","病假","事假"]},
               {"key":"days","label":"请假天数","type":"integer","required":true},
               {"key":"startAt","label":"开始时间","type":"datetime","required":false},
               {"key":"reason","label":"请假原因","type":"textarea","required":true}],
     "steps":[{"key":"leader","name":"负责人审批","kind":"approval","mode":"any","assigneeType":"users","userIds":["9000000000106000002"],"roleIds":[],"dueHours":24},
              {"key":"general","name":"总经理审批","kind":"approval","mode":"any","assigneeType":"users","userIds":["9000000000106000006"],"roleIds":[],"dueHours":48,
               "condition":{"field":"days","operator":"gt","value":"3"}},
              {"key":"notify","name":"抄送市场部","kind":"cc","mode":"any","assigneeType":"users","userIds":["9000000000106000005"],"roleIds":[],"dueHours":0}]}'::jsonb,
   2, 9000000000522000001, 9000000000106000001, 9000000000106000001, now() - interval '60 days', now() - interval '59 days'),
  (9000000000521000002, 'vogo_test', 'vt_expense', '租户测试-报销审批', '财务', '先抄送市场部，再由「本部门及下级」角色的成员全部同意；发布过两个版本', true,
   '{"fields":[{"key":"amount","label":"报销金额（元）","type":"integer","required":true},
               {"key":"purpose","label":"用途","type":"text","required":true},
               {"key":"urgent","label":"是否加急","type":"boolean","required":false}],
     "steps":[{"key":"cc_market","name":"抄送市场部","kind":"cc","mode":"any","assigneeType":"users","userIds":["9000000000106000005"],"roleIds":[],"dueHours":0},
              {"key":"approve","name":"部门审批","kind":"approval","mode":"all","assigneeType":"roles","userIds":[],"roleIds":["9000000000103000004"],"dueHours":0}]}'::jsonb,
   4, 9000000000522000003, 9000000000106000001, 9000000000106000001, now() - interval '50 days', now() - interval '30 days'),
  (9000000000521000003, 'vogo_test', 'vt_draft_only', '租户测试-未发布草稿', '行政', '只保存了草稿，没有发布', false,
   '{"fields":[{"key":"item","label":"物品","type":"text","required":true}],
     "steps":[{"key":"leader","name":"负责人审批","kind":"approval","mode":"any","assigneeType":"users","userIds":["9000000000106000002"],"roleIds":[],"dueHours":0}]}'::jsonb,
   1, 0, 9000000000106000001, 9000000000106000001, now() - interval '20 days', now() - interval '20 days'),
  (9000000000521000004, 'vogo_test', 'vt_disabled_flow', '租户测试-已停用流程', '行政', '发布后停用，不能再发起', false,
   '{"fields":[{"key":"room","label":"会议室","type":"select","required":true,"options":["一号会议室","二号会议室"]}],
     "steps":[{"key":"admin","name":"行政审批","kind":"approval","mode":"any","assigneeType":"initiator","userIds":[],"roleIds":[],"dueHours":0}]}'::jsonb,
   3, 9000000000522000004, 9000000000106000001, 9000000000106000001, now() - interval '45 days', now() - interval '15 days'),
  (9000000000521000005, 'vogo_test', 'vt_' || repeat('z', 77), '租户测试-' || repeat('流', 123), repeat('类', 80), repeat('说', 1000), true,
   '{"fields":[],"steps":[]}'::jsonb,
   1, 0, 9000000000106000001, 9000000000106000001, now() - interval '10 days', now() - interval '10 days'),
  (9000000000521000006, 'vogo_test', 'vt_invalid_assignee', '租户测试-审批人失效', '人事', '指定的审批人 vt_disabled 已停用，健康检查会报审批人失效', true,
   '{"fields":[{"key":"note","label":"说明","type":"text","required":false}],
     "steps":[{"key":"leader","name":"停用账号审批","kind":"approval","mode":"any","assigneeType":"users","userIds":["9000000000106000007"],"roleIds":[],"dueHours":0}]}'::jsonb,
   2, 9000000000522000005, 9000000000106000001, 9000000000106000001, now() - interval '30 days', now() - interval '29 days');
INSERT INTO shared.flow_definition (id, tenant_id, code, name, category, description, enabled, draft, revision, published_version_id,
                                    created_by, updated_by, created_at, updated_at)
SELECT 9000000000521000100 + g, 'vogo_test', 'vt_bulk_' || lpad(g::text, 2, '0'), '租户测试-批量流程' || lpad(g::text, 2, '0'), '批量', '翻页用，未发布',
       false, '{"fields":[],"steps":[{"key":"self","name":"本人确认","kind":"approval","mode":"any","assigneeType":"initiator","userIds":[],"roleIds":[],"dueHours":0}]}'::jsonb,
       1, 0, 9000000000106000001, 9000000000106000001, now() - (60 + g) * interval '1 day', now() - (60 + g) * interval '1 day'
  FROM generate_series(1, 24) g;

-- 版本：发布时把草稿原样存成版本配置（Publish）；报销审批 v1 没有抄送节点
INSERT INTO shared.flow_version (id, tenant_id, definition_id, version, name, category, config, created_by, created_at)
SELECT 9000000000522000001, 'vogo_test', 9000000000521000001, 1, name, category, draft, 9000000000106000001, now() - interval '59 days'
  FROM shared.flow_definition WHERE tenant_id = 'vogo_test' AND id = 9000000000521000001;
INSERT INTO shared.flow_version (id, tenant_id, definition_id, version, name, category, config, created_by, created_at)
VALUES (9000000000522000002, 'vogo_test', 9000000000521000002, 1, '租户测试-报销审批', '财务',
        '{"fields":[{"key":"amount","label":"报销金额（元）","type":"integer","required":true},{"key":"purpose","label":"用途","type":"text","required":true}],
          "steps":[{"key":"approve","name":"部门审批","kind":"approval","mode":"any","assigneeType":"roles","userIds":[],"roleIds":["9000000000103000004"],"dueHours":0}]}'::jsonb,
        9000000000106000001, now() - interval '49 days');
INSERT INTO shared.flow_version (id, tenant_id, definition_id, version, name, category, config, created_by, created_at)
SELECT v.id, 'vogo_test', d.id, v.version, d.name, d.category, d.draft, 9000000000106000001, v.created_at
  FROM shared.flow_definition d
  JOIN (VALUES (9000000000522000003, 9000000000521000002, 2, now() - interval '30 days'),
               (9000000000522000004, 9000000000521000004, 1, now() - interval '44 days'),
               (9000000000522000005, 9000000000521000006, 1, now() - interval '29 days')) AS v(id, definition_id, version, created_at)
    ON v.definition_id = d.id
 WHERE d.tenant_id = 'vogo_test';

-- 发起权限：请假审批开放给测试角色（全部数据/本部门/本部门及下级/仅本人/自定义部门），报销审批只开放给仅本人和自定义部门
INSERT INTO shared.flow_definition_role (id, tenant_id, definition_id, role_id)
VALUES
  (9000000000523000001, 'vogo_test', 9000000000521000001, 9000000000103000002),
  (9000000000523000002, 'vogo_test', 9000000000521000001, 9000000000103000003),
  (9000000000523000003, 'vogo_test', 9000000000521000001, 9000000000103000004),
  (9000000000523000004, 'vogo_test', 9000000000521000001, 9000000000103000005),
  (9000000000523000005, 'vogo_test', 9000000000521000001, 9000000000103000006),
  (9000000000523000006, 'vogo_test', 9000000000521000002, 9000000000103000005),
  (9000000000523000007, 'vogo_test', 9000000000521000002, 9000000000103000006),
  (9000000000523000008, 'vogo_test', 9000000000521000004, 9000000000103000005),
  (9000000000523000009, 'vogo_test', 9000000000521000006, 9000000000103000006);

-- 实例：发起人、部门取发起时的账号；配置快照取所用版本的配置；请求键与 start 事件相同
INSERT INTO shared.flow_instance (id, tenant_id, definition_id, version_id, version, flow_name, number, title, initiator_id, initiator_name,
                                  dept_id, business_key, request_key, request_hash, priority, status, step_index, round, revision,
                                  form_data, config_snapshot, created_at, updated_at, ended_at)
SELECT i.id, 'vogo_test', i.definition_id, i.version_id, v.version, v.name,
       'FLOW' || to_char(now() - i.age, 'YYYYMMDD') || '-' || i.id, i.title, u.id, COALESCE(NULLIF(u.real_name, ''), u.username),
       u.dept_id, i.business_key, 'vt-start-' || lpad((i.id - 9000000000524000000)::text, 4, '0'),
       encode(sha256(convert_to('vt-start-' || i.id, 'UTF8')), 'hex'), i.priority, i.status, i.step_index, i.round, i.revision,
       i.form_data, v.config, now() - i.age, now() - i.age + i.duration,
       CASE WHEN i.status IN ('approved', 'rejected', 'cancelled') THEN now() - i.age + i.duration END
  FROM (VALUES
    (9000000000524000001, 9000000000521000001, 9000000000522000001, '租户测试-年假 2 天（待负责人审批）', 9000000000106000003, '', 'normal', 'running', 0, 1, 1,
     '{"leaveType":"年假","days":2,"reason":"家中有事"}'::jsonb, interval '3 hours', interval '0'),
    (9000000000524000002, 9000000000521000001, 9000000000522000001, '租户测试-病假 1 天（审批已超时）', 9000000000106000004, '', 'urgent', 'running', 0, 1, 1,
     '{"leaveType":"病假","days":1,"startAt":"2026-12-01T09:00:00+08:00","reason":"感冒发烧"}'::jsonb, interval '3 days', interval '0'),
    (9000000000524000003, 9000000000521000001, 9000000000522000001, '租户测试-事假 1 天（待办委托给 vt_multi_role）', 9000000000106000012, 'vt-biz-0003', 'normal', 'running', 0, 1, 1,
     '{"leaveType":"事假","days":1,"reason":"办理证件"}'::jsonb, interval '1 hour', interval '0'),
    (9000000000524000004, 9000000000521000002, 9000000000522000003, '租户测试-差旅报销 3200 元（待部门审批）', 9000000000106000003, '', 'critical', 'running', 1, 1, 1,
     '{"amount":3200,"purpose":"出差北京","urgent":true}'::jsonb, interval '5 hours', interval '0'),
    (9000000000524000005, 9000000000521000001, 9000000000522000001, '租户测试-年假 3 天（已退回）', 9000000000106000003, '', 'normal', 'returned', 0, 1, 2,
     '{"leaveType":"年假","days":3,"reason":"旅游"}'::jsonb, interval '2 days', interval '4 hours'),
    (9000000000524000006, 9000000000521000006, 9000000000522000005, '租户测试-审批人失效（已阻塞）', 9000000000106000005, '', 'normal', 'blocked', 0, 1, 1,
     '{"note":"测试阻塞"}'::jsonb, interval '1 day', interval '0'),
    (9000000000524000007, 9000000000521000001, 9000000000522000001, '租户测试-年假 5 天（已通过）', 9000000000106000003, '', 'normal', 'approved', 3, 1, 3,
     '{"leaveType":"年假","days":5,"reason":"春节回家"}'::jsonb, interval '10 days', interval '2 days'),
    (9000000000524000008, 9000000000521000001, 9000000000522000001, '租户测试-事假 2 天（已拒绝）', 9000000000106000004, '', 'normal', 'rejected', 0, 1, 2,
     '{"leaveType":"事假","days":2,"reason":"私事"}'::jsonb, interval '8 days', interval '6 hours'),
    (9000000000524000009, 9000000000521000001, 9000000000522000001, '租户测试-病假 1 天（已撤回）', 9000000000106000003, '', 'normal', 'cancelled', 0, 1, 2,
     '{"leaveType":"病假","days":1,"reason":"已康复"}'::jsonb, interval '6 days', interval '1 hour')
  ) AS i(id, definition_id, version_id, title, initiator_id, business_key, priority, status, step_index, round, revision, form_data, age, duration)
  JOIN shared.flow_version v ON v.tenant_id = 'vogo_test' AND v.id = i.version_id
  JOIN shared.admin_user u ON u.tenant_id = 'vogo_test' AND u.id = i.initiator_id;
-- 20 个已结束的批量实例（翻页）：发起人轮流取后端、前端、市场、跨部门协作四个账号
INSERT INTO shared.flow_instance (id, tenant_id, definition_id, version_id, version, flow_name, number, title, initiator_id, initiator_name,
                                  dept_id, business_key, request_key, request_hash, priority, status, step_index, round, revision,
                                  form_data, config_snapshot, created_at, updated_at, ended_at)
SELECT 9000000000524000100 + g, 'vogo_test', v.definition_id, v.id, v.version, v.name,
       'FLOW' || to_char(now() - (12 + g) * interval '1 day', 'YYYYMMDD') || '-' || (9000000000524000100 + g),
       '租户测试-批量请假' || lpad(g::text, 2, '0'), u.id, COALESCE(NULLIF(u.real_name, ''), u.username), u.dept_id, '',
       'vt-start-' || lpad((100 + g)::text, 4, '0'), encode(sha256(convert_to('vt-start-bulk-' || g, 'UTF8')), 'hex'), 'normal',
       CASE WHEN g % 2 = 0 THEN 'approved' ELSE 'cancelled' END, CASE WHEN g % 2 = 0 THEN 3 ELSE 0 END, 1, 2,
       '{"leaveType":"年假","days":1,"reason":"批量数据"}'::jsonb, v.config,
       now() - (12 + g) * interval '1 day', now() - (11 + g) * interval '1 day', now() - (11 + g) * interval '1 day'
  FROM generate_series(1, 20) g
  JOIN shared.flow_version v ON v.tenant_id = 'vogo_test' AND v.id = 9000000000522000001
  JOIN shared.admin_user u ON u.tenant_id = 'vogo_test'
   AND u.id = (ARRAY[9000000000106000003, 9000000000106000004, 9000000000106000005, 9000000000106000012])[1 + g % 4];

-- 任务：审批任务有截止时间（due_at），抄送没有；委托生成的任务 assignee 与 original_user 不同
INSERT INTO shared.flow_task (id, tenant_id, instance_id, step_index, step_name, round, assignee_id, assignee_name, original_user_id,
                              kind, status, due_at, reminded_at, created_at, completed_at)
SELECT t.id, 'vogo_test', t.instance_id, t.step_index, t.step_name, 1, a.id, COALESCE(NULLIF(a.real_name, ''), a.username), t.original_user_id,
       t.kind, t.status, t.due_at, NULL, t.created_at, t.completed_at
  FROM (VALUES
    -- 运行中：待 vt_rd_lead 审批
    (9000000000525000001, 9000000000524000001, 0, '负责人审批', 9000000000106000002, 9000000000106000002, 'approval', 'pending',
     now() + interval '21 hours', now() - interval '3 hours', NULL::timestamptz),
    -- 运行中且已超时：截止时间已过，流程巡检会给 vt_rd_lead 写催办站内信
    (9000000000525000002, 9000000000524000002, 0, '负责人审批', 9000000000106000002, 9000000000106000002, 'approval', 'pending',
     now() - interval '2 days', now() - interval '3 days', NULL),
    -- 委托：原处理人 vt_rd_lead，委托给 vt_multi_role
    (9000000000525000003, 9000000000524000003, 0, '负责人审批', 9000000000106000013, 9000000000106000002, 'approval', 'pending',
     now() + interval '23 hours', now() - interval '1 hour', NULL),
    -- 报销：抄送未读 + 「本部门及下级」角色成员 vt_rd_lead 待审批
    (9000000000525000004, 9000000000524000004, 0, '抄送市场部', 9000000000106000005, 9000000000106000005, 'cc', 'pending',
     NULL, now() - interval '5 hours', NULL),
    (9000000000525000005, 9000000000524000004, 1, '部门审批', 9000000000106000002, 9000000000106000002, 'approval', 'pending',
     now() + interval '19 hours', now() - interval '5 hours', NULL),
    -- 已退回
    (9000000000525000006, 9000000000524000005, 0, '负责人审批', 9000000000106000002, 9000000000106000002, 'approval', 'returned',
     now() - interval '1 day', now() - interval '2 days', now() - interval '2 days' + interval '4 hours'),
    -- 已通过：两级审批 + 抄送已读
    (9000000000525000007, 9000000000524000007, 0, '负责人审批', 9000000000106000002, 9000000000106000002, 'approval', 'approved',
     now() - interval '9 days', now() - interval '10 days', now() - interval '9 days' - interval '12 hours'),
    (9000000000525000008, 9000000000524000007, 1, '总经理审批', 9000000000106000006, 9000000000106000006, 'approval', 'approved',
     now() - interval '7 days', now() - interval '9 days' - interval '12 hours', now() - interval '8 days'),
    (9000000000525000009, 9000000000524000007, 2, '抄送市场部', 9000000000106000005, 9000000000106000005, 'cc', 'read',
     NULL, now() - interval '8 days', now() - interval '7 days'),
    -- 已拒绝
    (9000000000525000010, 9000000000524000008, 0, '负责人审批', 9000000000106000002, 9000000000106000002, 'approval', 'rejected',
     now() - interval '7 days', now() - interval '8 days', now() - interval '8 days' + interval '6 hours'),
    -- 已撤回：未处理的审批任务取消
    (9000000000525000011, 9000000000524000009, 0, '负责人审批', 9000000000106000002, 9000000000106000002, 'approval', 'cancelled',
     now() - interval '5 days', now() - interval '6 days', now() - interval '6 days' + interval '1 hour')
  ) AS t(id, instance_id, step_index, step_name, assignee_id, original_user_id, kind, status, due_at, created_at, completed_at)
  JOIN shared.admin_user a ON a.tenant_id = 'vogo_test' AND a.id = t.assignee_id;

-- 事件：start 事件的请求键与实例相同；阻塞原因是系统意见，存编码 flow.blocked_no_assignee 和参数
INSERT INTO shared.flow_event (id, tenant_id, instance_id, task_id, actor_id, actor_name, action, comment, text_params, request_key, request_hash, created_at)
SELECT 9000000000526000000 + (i.id - 9000000000524000000) * 10, 'vogo_test', i.id, 0, i.initiator_id, i.initiator_name, 'start', '', '{}'::jsonb,
       i.request_key, i.request_hash, i.created_at
  FROM shared.flow_instance i
 WHERE i.tenant_id = 'vogo_test' AND i.id BETWEEN 9000000000524000001 AND 9000000000524999999;
INSERT INTO shared.flow_event (id, tenant_id, instance_id, task_id, actor_id, actor_name, action, comment, text_params, request_key, request_hash, created_at)
VALUES
  (9000000000526000051, 'vogo_test', 9000000000524000005, 9000000000525000006, 9000000000106000002, '租户测试-研发负责人', 'return', '天数和日期对不上，请改后重新提交',
   '{}'::jsonb, 'vt-evt-0051', encode(sha256(convert_to('vt-evt-0051', 'UTF8')), 'hex'), now() - interval '2 days' + interval '4 hours'),
  (9000000000526000061, 'vogo_test', 9000000000524000006, 0, 9000000000106000005, '租户测试-市场专员', 'blocked', 'flow.blocked_no_assignee',
   '{"step": "停用账号审批"}'::jsonb, 'sys:blocked:1:0', '', now() - interval '1 day'),
  (9000000000526000071, 'vogo_test', 9000000000524000007, 9000000000525000007, 9000000000106000002, '租户测试-研发负责人', 'approve', '同意',
   '{}'::jsonb, 'vt-evt-0071', encode(sha256(convert_to('vt-evt-0071', 'UTF8')), 'hex'), now() - interval '9 days' - interval '12 hours'),
  (9000000000526000072, 'vogo_test', 9000000000524000007, 9000000000525000008, 9000000000106000006, '租户测试-总经理', 'approve', '',
   '{}'::jsonb, 'vt-evt-0072', encode(sha256(convert_to('vt-evt-0072', 'UTF8')), 'hex'), now() - interval '8 days'),
  (9000000000526000073, 'vogo_test', 9000000000524000007, 9000000000525000009, 9000000000106000005, '租户测试-市场专员', 'read', '',
   '{}'::jsonb, 'vt-evt-0073', encode(sha256(convert_to('vt-evt-0073', 'UTF8')), 'hex'), now() - interval '7 days'),
  (9000000000526000081, 'vogo_test', 9000000000524000008, 9000000000525000010, 9000000000106000002, '租户测试-研发负责人', 'reject', '项目上线期间不批事假',
   '{}'::jsonb, 'vt-evt-0081', encode(sha256(convert_to('vt-evt-0081', 'UTF8')), 'hex'), now() - interval '8 days' + interval '6 hours'),
  (9000000000526000091, 'vogo_test', 9000000000524000009, 0, 9000000000106000003, '租户测试-后端工程师', 'cancel', '',
   '{}'::jsonb, 'vt-evt-0091', encode(sha256(convert_to('vt-evt-0091', 'UTF8')), 'hex'), now() - interval '6 days' + interval '1 hour');

-- 委托：每个用户最多一条（唯一约束）；只有「已启用且在有效期内」的委托会改派新待办
INSERT INTO shared.flow_delegation (id, tenant_id, user_id, delegate_id, starts_at, ends_at, enabled, revision, updated_at)
VALUES
  (9000000000527000001, 'vogo_test', 9000000000106000002, 9000000000106000013, now() - interval '1 day', now() + interval '30 days', true, 1, now() - interval '1 day'),
  (9000000000527000002, 'vogo_test', 9000000000106000003, 9000000000106000004, now() - interval '5 days', now() + interval '10 days', false, 2, now() - interval '2 days'),
  (9000000000527000003, 'vogo_test', 9000000000106000004, 9000000000106000003, now() - interval '20 days', now() - interval '10 days', true, 1, now() - interval '20 days'),
  (9000000000527000004, 'vogo_test', 9000000000106000012, 9000000000106000002, now() + interval '7 days', now() + interval '14 days', true, 1, now());

-- ============================================================================
-- 9.2 流程中心（default，平台租户自己的流程；名称以「平台测试-」开头）
-- ============================================================================
SET LOCAL app.tenant_id = 'default';

INSERT INTO shared.flow_definition (id, tenant_id, code, name, category, description, enabled, draft, revision, published_version_id,
                                    created_by, updated_by, created_at, updated_at)
VALUES
  (9000000000521500001, 'default', 'vd_purchase', '平台测试-采购审批', '采购', '运营负责人审批后抄送客服', true,
   '{"fields":[{"key":"item","label":"采购物品","type":"text","required":true},{"key":"amount","label":"金额（元）","type":"integer","required":true}],
     "steps":[{"key":"leader","name":"运营负责人审批","kind":"approval","mode":"any","assigneeType":"users","userIds":["9000000000106500001"],"roleIds":[],"dueHours":72},
              {"key":"notify","name":"抄送客服","kind":"cc","mode":"any","assigneeType":"users","userIds":["9000000000106500003"],"roleIds":[],"dueHours":0}]}'::jsonb,
   2, 9000000000522500001, 1, 1, now() - interval '30 days', now() - interval '29 days'),
  (9000000000521500002, 'default', 'vd_draft', '平台测试-草稿流程', '采购', '未发布', false,
   '{"fields":[],"steps":[]}'::jsonb, 1, 0, 1, 1, now() - interval '5 days', now() - interval '5 days');
INSERT INTO shared.flow_version (id, tenant_id, definition_id, version, name, category, config, created_by, created_at)
SELECT 9000000000522500001, 'default', id, 1, name, category, draft, 1, now() - interval '29 days'
  FROM shared.flow_definition WHERE tenant_id = 'default' AND id = 9000000000521500001;
INSERT INTO shared.flow_definition_role (id, tenant_id, definition_id, role_id)
VALUES
  (9000000000523500001, 'default', 9000000000521500001, 9000000000103500001),
  (9000000000523500002, 'default', 9000000000521500001, 9000000000103500002),
  (9000000000523500003, 'default', 9000000000521500001, 9000000000103500003);

INSERT INTO shared.flow_instance (id, tenant_id, definition_id, version_id, version, flow_name, number, title, initiator_id, initiator_name,
                                  dept_id, business_key, request_key, request_hash, priority, status, step_index, round, revision,
                                  form_data, config_snapshot, created_at, updated_at, ended_at)
SELECT i.id, 'default', v.definition_id, v.id, v.version, v.name, 'FLOW' || to_char(now() - i.age, 'YYYYMMDD') || '-' || i.id, i.title,
       u.id, COALESCE(NULLIF(u.real_name, ''), u.username), u.dept_id, '', i.request_key,
       encode(sha256(convert_to(i.request_key, 'UTF8')), 'hex'), 'normal', i.status, i.step_index, 1, i.revision,
       i.form_data, v.config, now() - i.age, now() - i.age + i.duration,
       CASE WHEN i.status = 'approved' THEN now() - i.age + i.duration END
  FROM (VALUES
    (9000000000524500001, '平台测试-采购显示器（待审批）', 9000000000106500002, 'vd-start-0001', 'running', 0, 1,
     '{"item":"显示器","amount":1999}'::jsonb, interval '2 hours', interval '0'),
    (9000000000524500002, '平台测试-采购键盘（已通过）', 9000000000106500003, 'vd-start-0002', 'approved', 2, 2,
     '{"item":"键盘","amount":399}'::jsonb, interval '5 days', interval '1 day')
  ) AS i(id, title, initiator_id, request_key, status, step_index, revision, form_data, age, duration)
  JOIN shared.flow_version v ON v.tenant_id = 'default' AND v.id = 9000000000522500001
  JOIN shared.admin_user u ON u.tenant_id = 'default' AND u.id = i.initiator_id;

-- 平台租户的待办截止时间放在 30 天后：超时催办会在平台租户写站内信（雪花编号，清理 SQL 删不到）
INSERT INTO shared.flow_task (id, tenant_id, instance_id, step_index, step_name, round, assignee_id, assignee_name, original_user_id,
                              kind, status, due_at, created_at, completed_at)
VALUES
  (9000000000525500001, 'default', 9000000000524500001, 0, '运营负责人审批', 1, 9000000000106500001, '平台测试-运营负责人', 9000000000106500001,
   'approval', 'pending', now() + interval '30 days', now() - interval '2 hours', NULL),
  (9000000000525500002, 'default', 9000000000524500002, 0, '运营负责人审批', 1, 9000000000106500001, '平台测试-运营负责人', 9000000000106500001,
   'approval', 'approved', now() - interval '2 days', now() - interval '5 days', now() - interval '4 days' - interval '2 hours'),
  (9000000000525500003, 'default', 9000000000524500002, 1, '抄送客服', 1, 9000000000106500003, '平台测试-客服', 9000000000106500003,
   'cc', 'read', NULL, now() - interval '4 days' - interval '2 hours', now() - interval '4 days');

INSERT INTO shared.flow_event (id, tenant_id, instance_id, task_id, actor_id, actor_name, action, comment, text_params, request_key, request_hash, created_at)
SELECT 9000000000526500000 + (i.id - 9000000000524500000) * 10, 'default', i.id, 0, i.initiator_id, i.initiator_name, 'start', '', '{}'::jsonb,
       i.request_key, i.request_hash, i.created_at
  FROM shared.flow_instance i
 WHERE i.tenant_id = 'default' AND i.id BETWEEN 9000000000524500001 AND 9000000000524999999;
INSERT INTO shared.flow_event (id, tenant_id, instance_id, task_id, actor_id, actor_name, action, comment, text_params, request_key, request_hash, created_at)
VALUES
  (9000000000526500021, 'default', 9000000000524500002, 9000000000525500002, 9000000000106500001, '平台测试-运营负责人', 'approve', '同意采购',
   '{}'::jsonb, 'vd-evt-0021', encode(sha256(convert_to('vd-evt-0021', 'UTF8')), 'hex'), now() - interval '4 days' - interval '2 hours'),
  (9000000000526500022, 'default', 9000000000524500002, 9000000000525500003, 9000000000106500003, '平台测试-客服', 'read', '',
   '{}'::jsonb, 'vd-evt-0022', encode(sha256(convert_to('vd-evt-0022', 'UTF8')), 'hex'), now() - interval '4 days');

INSERT INTO shared.flow_delegation (id, tenant_id, user_id, delegate_id, starts_at, ends_at, enabled, revision, updated_at)
VALUES (9000000000527500001, 'default', 9000000000106500002, 9000000000106500003, now() - interval '1 day', now() + interval '10 days', false, 1, now() - interval '1 day');

-- ----------------------------------------------------------------------------
-- 最后：按表打印装入的测试数据行数，然后提交。统计口径与清理 SQL 的删除范围一致：
--   只统计测试租户 vogo_test 和平台 default 的保留编号，避免为统计行数锁住其他租户的分区。
--   无 tenant_id 的表按保留编号统计，public.tenant 只计入本次创建的测试租户。
-- ----------------------------------------------------------------------------
DECLARE
    rec record;
    tenant_rows bigint;
    platform_rows bigint;
    total_rows bigint := 0;
    reserved_cond text;
BEGIN
    FOR rec IN
        SELECT t.table_schema, t.table_name,
               EXISTS (SELECT 1 FROM information_schema.columns c
                        WHERE c.table_schema = t.table_schema AND c.table_name = t.table_name AND c.column_name = 'tenant_id') AS has_tenant,
               (SELECT c.data_type FROM information_schema.columns c
                 WHERE c.table_schema = t.table_schema AND c.table_name = t.table_name AND c.column_name = 'id') AS id_type,
               (SELECT string_agg(format('%I >= 9000000000000000000', k.column_name), ' OR ')
                  FROM information_schema.table_constraints tc
                  JOIN information_schema.key_column_usage k
                    ON k.constraint_schema = tc.constraint_schema AND k.constraint_name = tc.constraint_name
                   AND k.table_schema = tc.table_schema AND k.table_name = tc.table_name
                  JOIN information_schema.columns c
                    ON c.table_schema = k.table_schema AND c.table_name = k.table_name AND c.column_name = k.column_name
                 WHERE tc.constraint_type = 'PRIMARY KEY' AND tc.table_schema = t.table_schema AND tc.table_name = t.table_name
                   AND c.data_type = 'bigint' AND k.column_name <> 'tenant_id') AS key_cond
          FROM information_schema.tables t
         WHERE t.table_schema IN ('public', 'shared') AND t.table_type = 'BASE TABLE'
         ORDER BY t.table_schema, t.table_name
    LOOP
        tenant_rows := 0;
        platform_rows := 0;
        IF rec.has_tenant THEN
            PERFORM set_config('app.tenant_id', 'vogo_test', true);
            EXECUTE format('SELECT count(*) FROM %I.%I WHERE tenant_id = ''vogo_test''', rec.table_schema, rec.table_name) INTO tenant_rows;
        END IF;
        reserved_cond := CASE
            WHEN rec.id_type = 'bigint' THEN 'id >= 9000000000000000000'
            WHEN rec.id_type = 'character varying'
                THEN 'CASE WHEN id ~ ''^9[0-9]{18}$'' THEN id::numeric >= 9000000000000000000 ELSE false END'
            WHEN rec.id_type IS NULL AND rec.key_cond IS NOT NULL THEN '(' || rec.key_cond || ')'
        END;
        IF reserved_cond IS NOT NULL AND (rec.table_schema, rec.table_name) <> ('public', 'tenant') THEN
            PERFORM set_config('app.tenant_id', 'default', true);
            EXECUTE format('SELECT count(*) FROM %I.%I WHERE %s%s', rec.table_schema, rec.table_name, reserved_cond,
                           CASE WHEN rec.has_tenant THEN ' AND tenant_id = ''default''' ELSE '' END) INTO platform_rows;
        END IF;
        IF rec.table_schema = 'public' AND rec.table_name = 'tenant' THEN
            tenant_rows := 1;
        END IF;
        IF tenant_rows + platform_rows > 0 THEN
            RAISE NOTICE '%.%: vogo_test % 行，平台侧 % 行', rec.table_schema, rec.table_name, tenant_rows, platform_rows;
            total_rows := total_rows + tenant_rows + platform_rows;
        END IF;
    END LOOP;
    RAISE NOTICE '测试数据装入完成，共 % 行。', total_rows;
    RAISE NOTICE '测试租户：vogo_test';
    RAISE NOTICE '测试租户域名：vogo-test.localhost';
    RAISE NOTICE '测试租户后台地址：http://vogo-test.localhost:8888/admin/';
    RAISE NOTICE '测试租户管理员账号：admin';
    RAISE NOTICE '测试租户管理员密码：%', current_setting('vogo_testdata.admin_password');
    RAISE NOTICE '平台租户后台地址：http://localhost:8888/admin/';
    RAISE NOTICE '其余测试账号密码（vt_ 开头的属于测试租户，vd_ 开头的属于平台租户，后台账号和会员共用）：%',
        current_setting('vogo_testdata.user_password');
END;
END
$vt_load$;
