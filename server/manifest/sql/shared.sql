-- ============================================
-- Vogo 后台管理系统 - shared schema 当前态初始化脚本
-- 生成日期: 2026-05-18
-- 说明: 当前态初始化快照，不包含历史迁移过程；执行前由操作者自行准备空数据库。
-- 执行顺序: 在 public.sql、tenant_partitions.sql 之后由同一个建表账号执行，只建表、索引、RLS 和写种子数据，不涉及任何数据库账号；之后由运维执行 roles.sql。
-- 分区: 租户业务表都按 tenant_id 列表分区（PARTITION BY LIST），每个租户一个分区，由 tenant_partitions.sql 的函数建在租户自己的 schema 里。
-- 种子数据要和开头的 set_config 在同一个连接里执行：租户表强制启用 RLS，连表的属主写入也要求当前租户是 default。
-- ============================================

BEGIN;

CREATE SCHEMA IF NOT EXISTS shared;

SELECT set_config('app.tenant_id', 'default', false);

-- shared.admin_dept
CREATE TABLE shared.admin_dept (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    identity_source_id bigint NOT NULL DEFAULT 0,
    pid bigint DEFAULT 0,
    level smallint DEFAULT 1,
    tree_path text DEFAULT ''::text,
    name character varying(64) NOT NULL,
    leader_user_id bigint DEFAULT 0 NOT NULL,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0 NOT NULL,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_dept_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.admin_menu
CREATE TABLE shared.admin_menu (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    pid bigint DEFAULT 0,
    level smallint DEFAULT 1,
    tree_path character varying(255) DEFAULT ''::character varying,
    name character varying(64) NOT NULL,
    title character varying(64) NOT NULL,
    path character varying(255) DEFAULT ''::character varying,
    component character varying(255) DEFAULT ''::character varying,
    icon character varying(128) DEFAULT ''::character varying,
    type smallint DEFAULT 1,
    auth_code character varying(128) DEFAULT ''::character varying,
    redirect character varying(255) DEFAULT ''::character varying,
    hide_in_menu boolean DEFAULT false,
    affix_tab boolean DEFAULT false,
    keep_alive boolean DEFAULT false NOT NULL,
    link character varying(512) DEFAULT ''::character varying NOT NULL,
    iframe_src character varying(512) DEFAULT ''::character varying NOT NULL,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0 NOT NULL,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_menu_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.admin_notice
CREATE TABLE shared.admin_notice (
    source_kind character varying(16) DEFAULT 'announcement' NOT NULL CHECK (source_kind IN ('announcement','system','task')),
    source_key character varying(128) DEFAULT '' NOT NULL,
    delivery_settings jsonb DEFAULT '{}' NOT NULL CHECK (jsonb_typeof(delivery_settings)='object'),
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    title character varying(128) NOT NULL,
    content text DEFAULT ''::text,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL CHECK (jsonb_typeof(text_params)='object'),
    type smallint DEFAULT 1,
    status smallint DEFAULT 1,
    target_type character varying(16) DEFAULT 'all'::character varying NOT NULL,
    target_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    published_at timestamp with time zone,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT admin_notice_pkey PRIMARY KEY (tenant_id, id),
    delete_batch_id bigint
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.admin_notice.delete_batch_id IS '所属主记录删除批次；独立删除为空';
COMMENT ON COLUMN shared.admin_notice.text_params IS '系统站内信（source_kind 为 system、task）标题和正文共用的参数：这两类的 title、content 存翻译编码，读出时按查看人的语言渲染；公告是用户填写的内容，不用这一列';
-- shared.admin_notice_recipient
CREATE TABLE shared.admin_notice_recipient (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    notice_id bigint NOT NULL,
    user_id bigint NOT NULL,
    is_read boolean DEFAULT false NOT NULL,
    read_at timestamp with time zone,
    dismissed_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT admin_notice_recipient_pkey PRIMARY KEY (tenant_id, id),
    deleted_by bigint,
    delete_batch_id bigint
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.admin_notice_recipient.delete_batch_id IS '所属主记录删除批次；独立删除为空';
COMMENT ON COLUMN shared.admin_notice_recipient.deleted_by IS '删除人';
-- shared.admin_post
CREATE TABLE shared.admin_post (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(64) NOT NULL,
    code character varying(64) NOT NULL,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0 NOT NULL,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT admin_post_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.admin_role
CREATE TABLE shared.admin_role (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(64) NOT NULL,
    code character varying(64) NOT NULL,
    data_scope smallint DEFAULT 3,
    field_permissions jsonb DEFAULT '[]'::jsonb NOT NULL,
    valid_from timestamp with time zone,
    valid_until timestamp with time zone,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0 NOT NULL,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    is_builtin boolean DEFAULT false NOT NULL,
    delete_batch_id bigint,
    CONSTRAINT admin_role_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_admin_role_validity CHECK (valid_from IS NULL OR valid_until IS NULL OR valid_until >= valid_from),
    CONSTRAINT chk_admin_role_builtin_scope CHECK (
      (is_builtin = FALSE AND code NOT IN ('superadmin', 'admin', 'tenant_admin')) OR
      (is_builtin = TRUE AND tenant_id = 'default' AND code IN ('superadmin', 'admin')) OR
      (is_builtin = TRUE AND tenant_id <> 'default' AND code = 'tenant_admin')
    ),
    CONSTRAINT chk_admin_role_superadmin CHECK (
      code <> 'superadmin' OR
      (tenant_id = 'default' AND is_builtin = TRUE AND COALESCE(data_scope, 0) = 1 AND COALESCE(status, 0) = 1 AND valid_from IS NULL AND valid_until IS NULL)
    )
) PARTITION BY LIST (tenant_id);
-- shared.admin_role_menu
CREATE TABLE shared.admin_role_menu (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    role_id bigint NOT NULL,
    menu_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_by bigint,
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_role_menu_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.admin_role_dept
CREATE TABLE shared.admin_role_dept (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    role_id bigint NOT NULL,
    dept_id bigint NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_by bigint,
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_role_dept_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.admin_user
CREATE TABLE shared.admin_user (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    username character varying(64) NOT NULL,
    password character varying(128),
    local_login_enabled boolean NOT NULL DEFAULT true,
    identity_source_id bigint NOT NULL DEFAULT 0,
    real_name character varying(64) DEFAULT ''::character varying,
    avatar_attachment_id bigint,
    email character varying(128) DEFAULT ''::character varying,
    phone character varying(20) DEFAULT ''::character varying,
    notification_preferences jsonb DEFAULT '{"accountSecurity": true, "systemMessage": true, "todoTask": true}'::jsonb NOT NULL,
    gender smallint DEFAULT 0,
    dept_id bigint DEFAULT 0,
    post_ids character varying(255) DEFAULT ''::character varying,
    valid_from timestamp with time zone,
    valid_until timestamp with time zone,
    status smallint DEFAULT 1,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    must_change_password boolean DEFAULT false NOT NULL,
    locked_until timestamp with time zone,
    last_login_at timestamp with time zone,
    delete_batch_id bigint,
    login_failure_reset_at timestamp with time zone,
    lock_screen_preferences jsonb,
    preferences jsonb,
    mfa_secret text,
    mfa_enabled_at timestamp with time zone,
    mfa_last_used_step bigint DEFAULT 0 NOT NULL,
    mfa_recovery_codes jsonb DEFAULT '[]'::jsonb NOT NULL,
    password_changed_at timestamp with time zone DEFAULT now() NOT NULL,
    password_history jsonb DEFAULT '[]'::jsonb NOT NULL,
    inbox_cleared_at timestamp with time zone,
    restore_renamed_from character varying(64),
    restore_renamed_at timestamp with time zone,
    password_change_request_id bigint DEFAULT 0 NOT NULL,
    mfa_required boolean NOT NULL DEFAULT false,
    email_verified_at timestamp with time zone,
    phone_verified_at timestamp with time zone,
    CONSTRAINT admin_user_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_admin_user_local_credential CHECK (NOT local_login_enabled OR (password IS NOT NULL AND length(password)>0)),
    CONSTRAINT chk_admin_user_validity CHECK (valid_from IS NULL OR valid_until IS NULL OR valid_until >= valid_from),
    CONSTRAINT chk_admin_user_mfa_enabled CHECK (mfa_enabled_at IS NULL OR mfa_secret IS NOT NULL),
    CONSTRAINT chk_admin_user_mfa_last_used_step CHECK (mfa_last_used_step >= 0),
    CONSTRAINT chk_admin_user_mfa_recovery_codes CHECK (jsonb_typeof(mfa_recovery_codes) = 'array'),
    CONSTRAINT chk_admin_user_password_history CHECK (jsonb_typeof(password_history) = 'array'),
    CONSTRAINT chk_admin_user_avatar CHECK (avatar_attachment_id IS NULL OR avatar_attachment_id > 0),
    CONSTRAINT chk_admin_user_restore_renamed CHECK ((restore_renamed_from IS NULL) = (restore_renamed_at IS NULL))
) PARTITION BY LIST (tenant_id);
-- shared.auth_session_version
CREATE TABLE shared.auth_session_version (
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    principal_type character varying(16) NOT NULL,
    principal_id bigint NOT NULL,
    version bigint DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT auth_session_version_pkey PRIMARY KEY (tenant_id, principal_type, principal_id),
    CONSTRAINT chk_auth_session_version_principal_type CHECK (principal_type IN ('admin', 'member')),
    CONSTRAINT chk_auth_session_version_positive CHECK (version > 0)
) PARTITION BY LIST (tenant_id);
-- shared.admin_user_role
CREATE TABLE shared.admin_user_role (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    user_id bigint NOT NULL,
    role_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_by bigint,
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_user_role_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.admin_user_data_scope
CREATE TABLE shared.admin_user_data_scope (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    user_id bigint NOT NULL,
    dept_id bigint NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_by bigint,
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_user_data_scope_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.cms_article
CREATE TABLE shared.cms_article (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    category_id bigint DEFAULT 0 NOT NULL,
    title character varying(200) NOT NULL,
    slug character varying(220) NOT NULL,
    summary character varying(500) DEFAULT ''::character varying NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    cover character varying(512) DEFAULT ''::character varying NOT NULL,
    type character varying(32) DEFAULT 'article'::character varying NOT NULL,
    status smallint DEFAULT 0 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    seo_title character varying(200) DEFAULT ''::character varying NOT NULL,
    seo_keywords character varying(255) DEFAULT ''::character varying NOT NULL,
    seo_description character varying(500) DEFAULT ''::character varying NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    published_at timestamp with time zone,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT cms_article_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_cms_article_category CHECK (category_id >= 0),
    CONSTRAINT chk_cms_article_status CHECK (status IN (0, 1, 2))
) PARTITION BY LIST (tenant_id);
-- shared.cms_category
CREATE TABLE shared.cms_category (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    pid bigint DEFAULT 0 NOT NULL,
    name character varying(100) NOT NULL,
    slug character varying(120) NOT NULL,
    type character varying(32) DEFAULT 'article'::character varying NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    path_status smallint DEFAULT 1 NOT NULL,
    CONSTRAINT cms_category_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_cms_category_parent CHECK (pid >= 0),
    CONSTRAINT chk_cms_category_status CHECK (status IN (1, 2)),
    CONSTRAINT chk_cms_category_path_status CHECK (path_status IN (1, 2) AND (status = 1 OR path_status = 2))
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.cms_category.path_status IS '有效状态：自己和分类链上全部上级都启用时为 1，否则为 2；门户文档中心只认这一列，分类新建、改状态、改上级、从回收站恢复时由 service 整枝重算';
-- shared.gen_codes
CREATE TABLE shared.gen_codes (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    gen_type integer DEFAULT 10 NOT NULL,
    gen_template integer DEFAULT 0,
    var_name character varying(255) NOT NULL,
    options jsonb DEFAULT '{"tree":{"titleColumn":"","pidColumn":""},"autoOps":[],"menu":{"pid":"0","icon":"","name":""},"presetStep":{"formGridCols":2}}'::jsonb NOT NULL,
    db_name character varying(128) DEFAULT 'default'::character varying,
    table_name character varying(255) NOT NULL,
    table_comment character varying(255) DEFAULT ''::character varying,
    module_name character varying(64) NOT NULL,
    business_name character varying(64) NOT NULL,
    schema_name character varying(64) DEFAULT 'shared'::character varying,
    master_columns jsonb DEFAULT '[]'::jsonb NOT NULL,
    gen_status smallint DEFAULT 0,
    menu_id bigint DEFAULT 0 NOT NULL,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT gen_codes_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_gen_codes_options CHECK (
        jsonb_typeof(options) = 'object'
        AND options ?& ARRAY['tree', 'autoOps', 'menu', 'presetStep']
        AND jsonb_typeof(options->'tree') = 'object'
        AND (options->'tree') ?& ARRAY['titleColumn', 'pidColumn']
        AND jsonb_typeof(options->'tree'->'titleColumn') = 'string'
        AND jsonb_typeof(options->'tree'->'pidColumn') = 'string'
        AND (NOT options ? 'visualFields' OR jsonb_typeof(options->'visualFields') = 'array')
        AND jsonb_typeof(options->'autoOps') = 'array'
        AND jsonb_typeof(options->'menu') = 'object'
        AND (options->'menu') ?& ARRAY['pid', 'icon', 'name']
        AND jsonb_typeof(options->'presetStep') = 'object'
        AND (options->'presetStep') ? 'formGridCols'
    ),
    CONSTRAINT chk_gen_codes_master_columns CHECK (jsonb_typeof(master_columns) = 'array')
) PARTITION BY LIST (tenant_id);
-- shared.sys_attachment
CREATE TABLE shared.sys_attachment (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(255) NOT NULL,
    url character varying(512) NOT NULL,
    size bigint DEFAULT 0,
    ext character varying(32) DEFAULT ''::character varying,
    mime_type character varying(128) DEFAULT ''::character varying,
    driver character varying(32) DEFAULT 'local'::character varying,
    storage_config_id bigint DEFAULT 0 NOT NULL,
    path character varying(512) DEFAULT ''::character varying,
    status smallint DEFAULT 1,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by bigint,
    deleted_by bigint,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    CONSTRAINT sys_attachment_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);

-- shared.sys_attachment_usage
CREATE TABLE shared.sys_attachment_usage (
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    storage_config_id bigint NOT NULL,
    file_count bigint DEFAULT 0 NOT NULL,
    live_count bigint DEFAULT 0 NOT NULL,
    total_size bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sys_attachment_usage_pkey PRIMARY KEY (tenant_id, storage_config_id),
    CONSTRAINT chk_sys_attachment_usage_counts CHECK (file_count >= 0 AND live_count >= 0 AND total_size >= 0)
) PARTITION BY LIST (tenant_id);
ALTER TABLE shared.sys_attachment_usage ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_attachment_usage ON shared.sys_attachment_usage USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.sys_attachment_usage FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.sys_attachment_usage IS '附件用量：按存储配置记本租户 sys_attachment 的行数、未删除数和总大小。上传、删除、恢复、永久删除、存储迁移在改附件的同一事务里增减；「统计汇总刷新」任务每小时按附件表重算核对，租户恢复后也重算';
COMMENT ON COLUMN shared.sys_attachment_usage.storage_config_id IS '存储配置 ID（sys_attachment.storage_config_id，0 表示旧数据没有记录配置）；弱关系，配置删除后用量照样保留，按配置统计时显示为未知配置';
COMMENT ON COLUMN shared.sys_attachment_usage.file_count IS '附件行数，含回收站里的（还占着存储）';
COMMENT ON COLUMN shared.sys_attachment_usage.live_count IS '未删除的附件数（deleted_at 为空，含系统生成的导出文件）';
COMMENT ON COLUMN shared.sys_attachment_usage.total_size IS '附件大小合计（字节），含回收站里的，与存储配额一致';
-- shared.sys_attachment_delete_queue
CREATE TABLE shared.sys_attachment_delete_queue (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    attachment_id bigint NOT NULL,
    driver character varying(32) DEFAULT ''::character varying NOT NULL,
    path character varying(512) DEFAULT ''::character varying NOT NULL,
    url text DEFAULT ''::text NOT NULL,
    status character varying(16) DEFAULT 'pending'::character varying NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    retry_count integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    queued_at timestamp with time zone DEFAULT now() NOT NULL,
    processed_at timestamp with time zone,
    purge_requested boolean DEFAULT false NOT NULL,
    CONSTRAINT sys_attachment_delete_queue_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_sys_attachment_delete_queue_locator CHECK (btrim(url) <> '')
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.sys_attachment_delete_queue.queued_at IS '开始等待处理的时间；人工重试或重新申请清理时更新，用于计算积压时长';
COMMENT ON COLUMN shared.sys_attachment_delete_queue.purge_requested IS '已请求永久删除；对象清理成功后才移除元数据，与恢复互斥';
-- shared.sys_attachment_chunk_upload
CREATE TABLE shared.sys_attachment_chunk_upload (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    created_by bigint NOT NULL,
    file_name character varying(255) NOT NULL,
    file_size bigint NOT NULL,
    last_modified bigint DEFAULT 0 NOT NULL,
    head_sha256 character varying(64) NOT NULL,
    chunk_size integer NOT NULL,
    chunk_count integer NOT NULL,
    mime_type character varying(128) DEFAULT ''::character varying NOT NULL,
    storage_config_id bigint NOT NULL,
    attachment_id bigint NOT NULL,
    locator text NOT NULL,
    remote_upload_id text DEFAULT ''::text NOT NULL,
    queue_id bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'uploading'::character varying NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    active_at timestamp with time zone DEFAULT now() NOT NULL,
    heartbeat_at timestamp with time zone,
    merge_token bigint DEFAULT 0 NOT NULL,
    oper_log_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone,
    CONSTRAINT sys_attachment_chunk_upload_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_sys_attachment_chunk_upload_status CHECK (status IN ('uploading', 'merging', 'done', 'failed')),
    CONSTRAINT chk_sys_attachment_chunk_upload_size CHECK (file_size > 0 AND chunk_size > 0 AND chunk_count BETWEEN 1 AND 10000),
    CONSTRAINT chk_sys_attachment_chunk_upload_head CHECK (char_length(head_sha256) = 64),
    CONSTRAINT chk_sys_attachment_chunk_upload_locator CHECK (btrim(locator) <> ''),
    CONSTRAINT chk_sys_attachment_chunk_upload_text_params CHECK (jsonb_typeof(text_params) = 'object')
) PARTITION BY LIST (tenant_id);
-- shared.sys_attachment_chunk_part
CREATE TABLE shared.sys_attachment_chunk_part (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    upload_id bigint NOT NULL,
    chunk_index integer NOT NULL,
    size bigint NOT NULL,
    etag character varying(256) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone,
    CONSTRAINT sys_attachment_chunk_part_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_sys_attachment_chunk_part_chunk CHECK (chunk_index >= 0 AND size > 0)
) PARTITION BY LIST (tenant_id);
-- shared.sys_export_task
CREATE TABLE shared.sys_export_task (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    export_type character varying(64) NOT NULL,
    query jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(16) DEFAULT 'queued'::character varying NOT NULL,
    progress integer DEFAULT 0 NOT NULL,
    row_count integer DEFAULT 0 NOT NULL,
    file_name character varying(255) DEFAULT ''::character varying NOT NULL,
    attachment_id bigint DEFAULT 0 NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    expires_at timestamp with time zone,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    queued_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT sys_export_task_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_sys_export_task_status CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled', 'expired')),
    CONSTRAINT chk_sys_export_task_progress CHECK (progress BETWEEN 0 AND 100),
    CONSTRAINT chk_sys_export_task_row_count CHECK (row_count >= 0),
    CONSTRAINT chk_sys_export_task_attachment CHECK (attachment_id >= 0),
    CONSTRAINT chk_sys_export_task_query CHECK (jsonb_typeof(query) = 'object')
) PARTITION BY LIST (tenant_id);
-- shared.sys_config
CREATE TABLE shared.sys_config (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    group_name character varying(64) DEFAULT 'default'::character varying NOT NULL,
    name character varying(128) NOT NULL,
    key character varying(128) NOT NULL,
    value text DEFAULT ''::text,
    type character varying(32) DEFAULT 'string'::character varying,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_config_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.sys_config_change
CREATE TABLE shared.sys_config_change (
    id bigint NOT NULL,
    tenant_id character varying(32) NOT NULL,
    config_key character varying(128) NOT NULL,
    old_value text,
    new_value text,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sys_config_change_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.sys_cron
CREATE TABLE shared.sys_cron (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(128) NOT NULL,
    group_name character varying(64) DEFAULT 'default'::character varying,
    invoke_target character varying(512) NOT NULL,
    cron_expression character varying(64) NOT NULL,
    misfire_policy smallint DEFAULT 1 NOT NULL,
    concurrent boolean DEFAULT false,
    status smallint DEFAULT 1 NOT NULL,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    definition_version bigint DEFAULT 1 NOT NULL,
    next_trigger_at timestamp with time zone,
    CONSTRAINT sys_cron_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_sys_cron_version CHECK (definition_version > 0),
    CONSTRAINT chk_sys_cron_misfire CHECK (misfire_policy IN (0, 1)),
    CONSTRAINT chk_sys_cron_status CHECK (status IN (1, 2))
) PARTITION BY LIST (tenant_id);
-- shared.sys_cron_log
CREATE TABLE shared.sys_cron_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    task_name character varying(128) NOT NULL,
    invoke_target character varying(255) NOT NULL,
    status smallint DEFAULT 3 NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    duration integer DEFAULT 0 NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    retry_of bigint DEFAULT 0 NOT NULL,
    task_id bigint NOT NULL,
    definition_version bigint NOT NULL,
    trigger_kind character varying(16) NOT NULL,
    request_id character varying(160) NOT NULL,
    scheduled_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    lease_owner character varying(64) DEFAULT '' NOT NULL,
    lease_until timestamp with time zone,
    timeout_at timestamp with time zone,
    cancel_requested boolean DEFAULT false NOT NULL,
    confirmed_by bigint DEFAULT 0 NOT NULL,
    confirmed_at timestamp with time zone,
    confirm_remark character varying(255) DEFAULT ''::character varying NOT NULL,
    server_node_id smallint,
    CONSTRAINT sys_cron_log_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT uk_sys_cron_log_request UNIQUE (tenant_id, request_id),
    CONSTRAINT chk_sys_cron_log_version CHECK (definition_version > 0),
    CONSTRAINT chk_sys_cron_log_trigger CHECK (trigger_kind IN ('scheduled', 'manual', 'retry')),
    CONSTRAINT chk_sys_cron_log_status CHECK (status IN (0, 1, 2, 3, 4, 5))
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.sys_cron_log.confirmed_by IS '人工确认结果未知执行的用户；0 表示未人工确认';
COMMENT ON COLUMN shared.sys_cron_log.confirm_remark IS '人工确认结果时填写的核对说明';
-- shared.sys_dict_data
CREATE TABLE shared.sys_dict_data (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    dict_type character varying(64) NOT NULL,
    label character varying(128) NOT NULL,
    value character varying(128) NOT NULL,
    css_class character varying(128) DEFAULT ''::character varying,
    list_class character varying(128) DEFAULT ''::character varying,
    is_default boolean DEFAULT false,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0 NOT NULL,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    delete_parent_id bigint,
    CONSTRAINT sys_dict_data_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.sys_dict_data.delete_parent_id IS '软删除时的原父记录 ID，防止同名父记录重建后关联错位';
CREATE INDEX idx_sys_dict_data_deleted_parent ON shared.sys_dict_data (tenant_id,delete_parent_id) WHERE deleted_at IS NOT NULL;
-- shared.sys_dict_type
CREATE TABLE shared.sys_dict_type (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(64) NOT NULL,
    type character varying(64) NOT NULL,
    status smallint DEFAULT 1,
    remark text,
    is_builtin boolean DEFAULT false NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_dict_type_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.log_forward_target
CREATE TABLE shared.log_forward_target (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(64) NOT NULL,
    kind character varying(16) NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    log_types jsonb DEFAULT '[]'::jsonb NOT NULL,
    tenant_scope character varying(16) DEFAULT 'own'::character varying NOT NULL,
    scope_tenant_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    include_bodies boolean DEFAULT true NOT NULL,
    settings jsonb DEFAULT '{}'::jsonb NOT NULL,
    secret_ciphertext text DEFAULT ''::text NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    effective_from timestamp with time zone DEFAULT now() NOT NULL,
    last_success_at timestamp with time zone,
    last_error text DEFAULT ''::text NOT NULL,
    last_error_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    last_error_at timestamp with time zone,
    created_by bigint,
    updated_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT log_forward_target_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_log_forward_target_kind CHECK (kind IN ('kafka', 'elasticsearch', 'splunk', 'http')),
    CONSTRAINT chk_log_forward_target_scope CHECK (tenant_scope IN ('own', 'platform', 'all', 'include', 'exclude')),
    CONSTRAINT chk_log_forward_target_json CHECK (jsonb_typeof(log_types) = 'array' AND jsonb_typeof(scope_tenant_ids) = 'array' AND jsonb_typeof(settings) = 'object' AND jsonb_typeof(last_error_params) = 'object')
) PARTITION BY LIST (tenant_id);
-- shared.log_forward_cursor
CREATE TABLE shared.log_forward_cursor (
    target_id bigint NOT NULL,
    tenant_id character varying(32) NOT NULL,
    log_type character varying(32) NOT NULL,
    last_time timestamp with time zone NOT NULL,
    last_id bigint DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT log_forward_cursor_pkey PRIMARY KEY (tenant_id, target_id, log_type),
    CONSTRAINT chk_log_forward_cursor_type CHECK (log_type IN ('operation', 'admin_login', 'member_login', 'cron', 'sms', 'job'))
) PARTITION BY LIST (tenant_id);
-- shared.sys_log
CREATE TABLE shared.sys_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    title character varying(128) DEFAULT ''::character varying,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    method character varying(16) DEFAULT ''::character varying,
    url character varying(512) DEFAULT ''::character varying,
    ip character varying(64) DEFAULT ''::character varying,
    user_agent character varying(512) DEFAULT ''::character varying,
    request_body text DEFAULT ''::text,
    response_body text DEFAULT ''::text,
    change_detail jsonb DEFAULT '[]'::jsonb NOT NULL,
    target_type character varying(64) DEFAULT ''::character varying NOT NULL,
    target_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    trace_id character varying(128) DEFAULT ''::character varying NOT NULL,
    finished_at timestamp with time zone,
    status smallint DEFAULT 1,
    duration integer DEFAULT 0,
    user_id bigint DEFAULT 0,
    username character varying(64) DEFAULT ''::character varying,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sys_log_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.sys_login_log
CREATE TABLE shared.sys_login_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    user_id bigint DEFAULT 0 NOT NULL,
    username character varying(64) DEFAULT ''::character varying,
    ip character varying(64) DEFAULT ''::character varying,
    location character varying(128) DEFAULT ''::character varying,
    browser character varying(128) DEFAULT ''::character varying,
    os character varying(128) DEFAULT ''::character varying,
    status smallint DEFAULT 1,
    msg character varying(255) DEFAULT ''::character varying,
    login_time timestamp with time zone DEFAULT now() NOT NULL,
    device_hash character varying(64) DEFAULT ''::character varying NOT NULL,
    alert_reason character varying(12) NOT NULL DEFAULT '' CHECK (alert_reason IN ('', 'device', 'location', 'both')),
    CONSTRAINT sys_login_log_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);

-- shared.sys_login_daily
CREATE TABLE shared.sys_login_daily (
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    stat_date date NOT NULL,
    login_count bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sys_login_daily_pkey PRIMARY KEY (tenant_id, stat_date),
    CONSTRAINT chk_sys_login_daily_count CHECK (login_count >= 0)
) PARTITION BY LIST (tenant_id);
ALTER TABLE shared.sys_login_daily ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_login_daily ON shared.sys_login_daily USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.sys_login_daily FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.sys_login_daily IS '后台登录日志按天计数：由「统计汇总刷新」任务把已结束超过 1 小时的一天（数据库时区）的登录日志数一遍，工作台的 30 天活跃趋势读它，没汇总的日子仍数登录日志；只留最近 31 天';
COMMENT ON COLUMN shared.sys_login_daily.stat_date IS '统计日期（数据库时区的一天，和工作台的日界线一致）；没有登录的日子也有一行（0），用来认出这一天已经汇总';
COMMENT ON COLUMN shared.sys_login_daily.login_count IS '这一天的登录日志条数（成功和失败都算）';

-- shared.monitor_request_bucket
CREATE TABLE shared.monitor_request_bucket (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    bucket_at timestamp with time zone NOT NULL,
    method character varying(12) NOT NULL,
    route character varying(255) NOT NULL,
    status_class character varying(8) NOT NULL,
    request_count bigint DEFAULT 0 NOT NULL,
    error_count bigint DEFAULT 0 NOT NULL,
    slow_count bigint DEFAULT 0 NOT NULL,
    duration_sum_ms bigint DEFAULT 0 NOT NULL,
    duration_max_ms bigint DEFAULT 0 NOT NULL,
    duration_buckets jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT monitor_request_bucket_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_monitor_request_bucket_status_class CHECK (status_class IN ('2xx', '3xx', '4xx', '5xx')),
    CONSTRAINT chk_monitor_request_bucket_counts CHECK (request_count >= 0 AND error_count >= 0 AND slow_count >= 0 AND duration_sum_ms >= 0 AND duration_max_ms >= 0),
    CONSTRAINT chk_monitor_request_bucket_histogram CHECK (jsonb_typeof(duration_buckets) = 'array')
) PARTITION BY LIST (tenant_id);

-- shared.monitor_request_daily
CREATE TABLE shared.monitor_request_daily (
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    stat_date date NOT NULL,
    method character varying(12) NOT NULL,
    route character varying(255) NOT NULL,
    status_class character varying(8) NOT NULL,
    request_count bigint DEFAULT 0 NOT NULL,
    error_count bigint DEFAULT 0 NOT NULL,
    slow_count bigint DEFAULT 0 NOT NULL,
    duration_sum_ms bigint DEFAULT 0 NOT NULL,
    duration_max_ms bigint DEFAULT 0 NOT NULL,
    duration_buckets jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT monitor_request_daily_pkey PRIMARY KEY (tenant_id, stat_date, method, route, status_class),
    CONSTRAINT chk_monitor_request_daily_status_class CHECK (status_class IN ('', '2xx', '3xx', '4xx', '5xx')),
    CONSTRAINT chk_monitor_request_daily_total CHECK ((method = '' AND route = '' AND status_class = '') OR (method <> '' AND route <> '' AND status_class <> '')),
    CONSTRAINT chk_monitor_request_daily_counts CHECK (request_count >= 0 AND error_count >= 0 AND slow_count >= 0 AND duration_sum_ms >= 0 AND duration_max_ms >= 0),
    CONSTRAINT chk_monitor_request_daily_histogram CHECK (jsonb_typeof(duration_buckets) = 'array')
) PARTITION BY LIST (tenant_id);
ALTER TABLE shared.monitor_request_daily ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_monitor_request_daily ON shared.monitor_request_daily USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.monitor_request_daily FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.monitor_request_daily IS '租户请求遥测按天汇总：由「统计汇总刷新」任务把已结束超过 1 小时的一天（UTC）的一分钟聚合桶汇总成一份，30 天档的请求分析读它，没汇总的时段仍读一分钟聚合桶；保留期同一分钟聚合桶（monitor.telemetryRetentionDays）';
COMMENT ON COLUMN shared.monitor_request_daily.stat_date IS '统计日期（UTC 的一天）';
COMMENT ON COLUMN shared.monitor_request_daily.method IS 'HTTP 方法；这一天的合计行为空';
COMMENT ON COLUMN shared.monitor_request_daily.route IS '标准化路由；这一天的合计行为空。每个汇总过的日子都有一行合计（没有请求时各项为 0），用来认出这一天已经汇总';
COMMENT ON COLUMN shared.monitor_request_daily.status_class IS '状态类别 2xx、3xx、4xx、5xx；这一天的合计行为空';
COMMENT ON COLUMN shared.monitor_request_daily.duration_buckets IS '耗时分布，各档的请求数，档位同一分钟聚合桶';
-- shared.monitor_alert_rule
CREATE TABLE shared.monitor_alert_rule (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(128) NOT NULL,
    metric character varying(64) NOT NULL,
    comparator character varying(8) DEFAULT '>='::character varying NOT NULL,
    threshold numeric(20,4) NOT NULL,
    window_minutes integer DEFAULT 5 NOT NULL,
    consecutive_hits integer DEFAULT 1 NOT NULL,
    cooldown_seconds integer DEFAULT 1800 NOT NULL,
    channels jsonb DEFAULT '["inbox"]'::jsonb NOT NULL,
    receivers jsonb DEFAULT '[]'::jsonb NOT NULL,
    bot_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    bot_user_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    silenced_until timestamp with time zone,
	current_hits integer DEFAULT 0 NOT NULL,
	last_evaluated_at timestamp with time zone,
	last_notified_at timestamp with time zone,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    observed_since timestamp with time zone,
    CONSTRAINT monitor_alert_rule_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_monitor_alert_rule_metric CHECK (metric IN ('request.error_rate', 'request.p95_ms', 'host.cpu_percent', 'host.memory_percent', 'host.disk_percent', 'database.available', 'redis.available', 'telemetry.dropped', 'cron.failed_count', 'queue.backlog_seconds', 'agent.offline_seconds', 'job.queue_wait_seconds')),
    CONSTRAINT chk_monitor_alert_rule_comparator CHECK (comparator IN ('>', '>=', '<', '<=', '=', '!=')),
    CONSTRAINT chk_monitor_alert_rule_limits CHECK (window_minutes > 0 AND consecutive_hits > 0 AND cooldown_seconds >= 60 AND current_hits >= 0),
    CONSTRAINT chk_monitor_alert_rule_status CHECK (status IN (1, 2)),
    CONSTRAINT chk_monitor_alert_rule_json CHECK (jsonb_typeof(channels) = 'array' AND jsonb_typeof(receivers) IN ('array', 'object')),
    CONSTRAINT chk_monitor_alert_rule_bots CHECK (jsonb_typeof(bot_ids) = 'array' AND jsonb_typeof(bot_user_ids) = 'array')
) PARTITION BY LIST (tenant_id);
-- shared.monitor_alert_incident
CREATE TABLE shared.monitor_alert_incident (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    rule_id bigint NOT NULL,
    dedupe_key character varying(255) NOT NULL,
    metric character varying(64) NOT NULL,
    status character varying(24) DEFAULT 'firing'::character varying NOT NULL,
    current_value numeric(20,4) DEFAULT 0 NOT NULL,
    threshold_value numeric(20,4) DEFAULT 0 NOT NULL,
    started_at timestamp with time zone NOT NULL,
    last_seen_at timestamp with time zone NOT NULL,
    acknowledged_by bigint,
    acknowledged_at timestamp with time zone,
    resolved_by bigint,
    resolved_at timestamp with time zone,
    occurrence_count integer DEFAULT 1 NOT NULL,
    summary character varying(255) DEFAULT ''::character varying NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    detail jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT monitor_alert_incident_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_monitor_alert_incident_status CHECK (status IN ('firing', 'acknowledged', 'resolved')),
    CONSTRAINT chk_monitor_alert_incident_occurrence CHECK (occurrence_count > 0),
    CONSTRAINT chk_monitor_alert_incident_detail CHECK (jsonb_typeof(detail) = 'object')
) PARTITION BY LIST (tenant_id);
-- shared.monitor_alert_delivery
CREATE TABLE shared.monitor_alert_delivery (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    incident_id bigint NOT NULL,
    channel character varying(16) NOT NULL,
    receiver_ciphertext text DEFAULT ''::text NOT NULL,
    receiver_masked character varying(255) DEFAULT ''::character varying NOT NULL,
    status character varying(16) DEFAULT 'queued'::character varying NOT NULL,
    retry_count integer DEFAULT 0 NOT NULL,
    retryable boolean DEFAULT true NOT NULL,
    scheduled_at timestamp with time zone DEFAULT now() NOT NULL,
    sent_at timestamp with time zone,
    error text DEFAULT ''::text NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    kind character varying(16) DEFAULT 'firing'::character varying NOT NULL,
    CONSTRAINT monitor_alert_delivery_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_monitor_alert_delivery_channel CHECK (channel IN ('inbox', 'email', 'webhook', 'bot')),
    CONSTRAINT chk_monitor_alert_delivery_status CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'cancelled')),
    CONSTRAINT chk_monitor_alert_delivery_kind CHECK (kind IN ('firing', 'resolved')),
    CONSTRAINT chk_monitor_alert_delivery_retry CHECK (retry_count >= 0)
) PARTITION BY LIST (tenant_id);
-- shared.tenant_member
CREATE TABLE shared.tenant_member (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    user_id character varying(10) NOT NULL,
    username character varying(100) NOT NULL,
    phone character varying(32) DEFAULT ''::character varying NOT NULL,
    email character varying(160) DEFAULT ''::character varying NOT NULL,
    password character varying(255),
    nickname character varying(100) DEFAULT ''::character varying NOT NULL,
    real_name character varying(100) DEFAULT ''::character varying NOT NULL,
    gender smallint DEFAULT 0 NOT NULL,
    birthday date,
    level_id bigint,
    group_id bigint,
    points bigint DEFAULT 0 NOT NULL,
    balance bigint DEFAULT 0 NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    register_at timestamp with time zone DEFAULT now(),
    register_ip character varying(64) DEFAULT ''::character varying NOT NULL,
    last_login_at timestamp with time zone,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    avatar_attachment_id bigint,
    local_login_enabled boolean NOT NULL DEFAULT true,
    terms_version character varying(32) DEFAULT ''::character varying NOT NULL,
    privacy_version character varying(32) DEFAULT ''::character varying NOT NULL,
    legal_accepted_at timestamp with time zone,
    email_verified_at timestamp with time zone,
    anonymized_at timestamp with time zone,
    login_failure_reset_at timestamp with time zone,
    password_history jsonb DEFAULT '[]'::jsonb NOT NULL,
    mfa_secret text,
    mfa_enabled_at timestamp with time zone,
    mfa_last_used_step bigint DEFAULT 0 NOT NULL,
    mfa_recovery_codes jsonb DEFAULT '[]'::jsonb NOT NULL,
    mfa_required boolean NOT NULL DEFAULT false,
    locked_until timestamp with time zone,
    valid_from timestamp with time zone,
    valid_until timestamp with time zone,
    must_change_password boolean NOT NULL DEFAULT false,
    password_change_request_id bigint DEFAULT 0 NOT NULL,
    password_changed_at timestamp with time zone NOT NULL DEFAULT now(),
    released_at timestamp with time zone,
    CONSTRAINT tenant_member_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_tenant_member_user_id_format CHECK (user_id ~ '^[a-z0-9]{10}$' AND user_id ~ '[a-z]' AND user_id ~ '[0-9]'),
    CONSTRAINT chk_tenant_member_balance_nonnegative CHECK (balance >= 0),
    CONSTRAINT chk_tenant_member_points_nonnegative CHECK (points >= 0),
    CONSTRAINT chk_tenant_member_gender CHECK (gender IN (0, 1, 2)),
    CONSTRAINT chk_tenant_member_status CHECK (status IN (1, 2)),
    CONSTRAINT chk_tenant_member_avatar CHECK (avatar_attachment_id IS NULL OR avatar_attachment_id >= 0),
    CONSTRAINT chk_tenant_member_local_credential CHECK(NOT local_login_enabled OR (password IS NOT NULL AND length(password)>0)),
    CONSTRAINT chk_tenant_member_email_verified CHECK (email_verified_at IS NULL OR email <> ''),
    CONSTRAINT chk_tenant_member_anonymized CHECK (anonymized_at IS NULL OR deleted_at IS NOT NULL),
    CONSTRAINT chk_tenant_member_released CHECK (released_at IS NULL OR deleted_at IS NOT NULL),
    CONSTRAINT chk_tenant_member_password_history CHECK (jsonb_typeof(password_history) = 'array'),
    CONSTRAINT chk_tenant_member_mfa_enabled CHECK (mfa_enabled_at IS NULL OR mfa_secret IS NOT NULL),
    CONSTRAINT chk_tenant_member_mfa_last_used_step CHECK (mfa_last_used_step >= 0),
    CONSTRAINT chk_tenant_member_mfa_recovery_codes CHECK (jsonb_typeof(mfa_recovery_codes) = 'array')
) PARTITION BY LIST (tenant_id);
-- shared.tenant_member_level
CREATE TABLE shared.tenant_member_level (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(100) NOT NULL,
    code character varying(64) NOT NULL,
    points_min bigint DEFAULT 0 NOT NULL,
    discount numeric(5,2) DEFAULT 1.00 NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT tenant_member_level_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_tenant_member_level_values CHECK (points_min >= 0 AND discount >= 0 AND discount <= 1),
    CONSTRAINT chk_tenant_member_level_status CHECK (status IN (1, 2))
) PARTITION BY LIST (tenant_id);
-- shared.tenant_member_login_log
CREATE TABLE shared.tenant_member_login_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    member_id bigint,
    username character varying(100) DEFAULT ''::character varying NOT NULL,
    ip character varying(64) DEFAULT ''::character varying NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    success boolean DEFAULT false NOT NULL,
    message character varying(255) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    location character varying(128) DEFAULT ''::character varying NOT NULL,
    device_hash character varying(64) DEFAULT ''::character varying NOT NULL,
    alert_reason character varying(12) NOT NULL DEFAULT '' CHECK (alert_reason IN ('', 'device', 'location', 'both')),
    CONSTRAINT tenant_member_login_log_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.tenant_member_points_log
CREATE TABLE shared.tenant_member_points_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    member_id bigint NOT NULL,
    change_type character varying(32) DEFAULT 'adjust'::character varying NOT NULL,
    points bigint NOT NULL,
    balance bigint NOT NULL,
    reason character varying(255) DEFAULT ''::character varying NOT NULL,
    created_by bigint,
    request_id character varying(64),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tenant_member_points_log_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_tenant_member_points_log_balance CHECK (balance >= 0),
    CONSTRAINT chk_member_points_request CHECK ((change_type <> 'adjust' OR request_id IS NOT NULL) AND (request_id IS NULL OR request_id ~ '^[A-Za-z0-9_-]{16,64}$'))
) PARTITION BY LIST (tenant_id);
-- shared.tenant_member_group
CREATE TABLE shared.tenant_member_group (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(100) NOT NULL,
    code character varying(64) NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT tenant_member_group_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_tenant_member_group_status CHECK (status IN (1, 2))
) PARTITION BY LIST (tenant_id);
-- shared.tenant_member_menu
CREATE TABLE shared.tenant_member_menu (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    pid bigint DEFAULT 0 NOT NULL,
    name character varying(100) NOT NULL,
    path character varying(512) DEFAULT ''::character varying NOT NULL,
    icon character varying(128) DEFAULT ''::character varying NOT NULL,
    menu_type character varying(16) DEFAULT 'menu'::character varying NOT NULL,
    external boolean DEFAULT false NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT tenant_member_menu_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_tenant_member_menu_type CHECK (menu_type IN ('menu', 'link')),
    CONSTRAINT chk_tenant_member_menu_status CHECK (status IN (1, 2))
) PARTITION BY LIST (tenant_id);
-- shared.tenant_member_group_menu
CREATE TABLE shared.tenant_member_group_menu (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    group_id bigint NOT NULL,
    menu_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_by bigint,
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT tenant_member_group_menu_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
-- shared.tenant_member_balance_log
CREATE TABLE shared.tenant_member_balance_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    member_id bigint NOT NULL,
    change_type character varying(32) DEFAULT 'adjust'::character varying NOT NULL,
    amount bigint NOT NULL,
    before_balance bigint NOT NULL,
    after_balance bigint NOT NULL,
    biz_no character varying(128) NOT NULL,
    reason character varying(255) DEFAULT ''::character varying NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tenant_member_balance_log_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_tenant_member_balance_values CHECK (before_balance >= 0 AND after_balance >= 0)
) PARTITION BY LIST (tenant_id);
-- shared.tenant_member_checkin
CREATE TABLE shared.tenant_member_checkin (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    member_id bigint NOT NULL,
    checkin_date date NOT NULL,
    reward_points bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tenant_member_checkin_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_tenant_member_checkin_reward CHECK (reward_points >= 0)
) PARTITION BY LIST (tenant_id);
-- shared.tenant_member_notice
CREATE TABLE shared.tenant_member_notice (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    title character varying(200) NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    source_kind character varying(16) DEFAULT 'announcement'::character varying NOT NULL CHECK (source_kind IN ('announcement','system')),
    target_type character varying(16) DEFAULT 'all'::character varying NOT NULL,
    target_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    status smallint DEFAULT 0 NOT NULL,
    published_at timestamp with time zone,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT tenant_member_notice_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_tenant_member_notice_target CHECK (target_type IN ('all', 'groups', 'members')),
    CONSTRAINT chk_tenant_member_notice_status CHECK (status IN (0, 1, 2)),
    CONSTRAINT chk_tenant_member_notice_targets CHECK (jsonb_typeof(target_ids) = 'array'),
    delete_batch_id bigint
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.tenant_member_notice.delete_batch_id IS '所属主记录删除批次；独立删除为空';
-- shared.tenant_member_notice_recipient
CREATE TABLE shared.tenant_member_notice_recipient (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    notice_id bigint NOT NULL,
    member_id bigint NOT NULL,
    is_read boolean DEFAULT false NOT NULL,
    read_at timestamp with time zone,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT tenant_member_notice_recipient_pkey PRIMARY KEY (tenant_id, id),
    delete_batch_id bigint
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.tenant_member_notice_recipient.delete_batch_id IS '所属主记录删除批次；独立删除为空';
-- shared.sms_template
CREATE TABLE shared.sms_template (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    code character varying(64) NOT NULL,
    name character varying(128) NOT NULL,
    content text NOT NULL,
    provider_template_id character varying(128) DEFAULT ''::character varying NOT NULL,
    signature character varying(64) DEFAULT ''::character varying NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT sms_template_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_sms_template_status CHECK (status IN (1, 2))
) PARTITION BY LIST (tenant_id);
-- shared.sms_send_log
CREATE TABLE shared.sms_send_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    request_id character varying(64) NOT NULL,
    template_id bigint,
    template_code character varying(64) NOT NULL,
    phone_masked character varying(64) NOT NULL,
    phone_hash character varying(64) NOT NULL,
    template_snapshot text DEFAULT ''::text NOT NULL,
    variables jsonb DEFAULT '{}'::jsonb NOT NULL,
    provider character varying(32) DEFAULT ''::character varying NOT NULL,
    provider_message_id character varying(128) DEFAULT ''::character varying NOT NULL,
    status character varying(16) DEFAULT 'queued'::character varying NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    sent_at timestamp with time zone,
    finished_at timestamp with time zone,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sms_send_log_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_sms_send_log_request_id CHECK (request_id ~ '^([A-Za-z0-9_-]{16,64}|sys:[a-z]+(:[0-9]+)+)$'),
    CONSTRAINT chk_sms_send_log_status CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'unknown')),
    CONSTRAINT chk_sms_send_log_variables CHECK (jsonb_typeof(variables) = 'object')
) PARTITION BY LIST (tenant_id);
-- shared.agent_runtime_environment
CREATE TABLE shared.agent_runtime_environment (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    code character varying(64) NOT NULL,
    name character varying(128) NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    status character varying(16) DEFAULT 'enabled'::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT agent_runtime_environment_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_agent_runtime_environment_status CHECK (status IN ('disabled', 'enabled')),
    delete_batch_id bigint
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.agent_runtime_environment.delete_batch_id IS '所属主记录删除批次；独立删除为空';
-- shared.agent_configuration
CREATE TABLE shared.agent_configuration (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    runtime_environment_id bigint NOT NULL,
    agent_type character varying(32) NOT NULL,
    route_strategy character varying(32) DEFAULT 'round_robin'::character varying NOT NULL,
    block_strategy character varying(32) DEFAULT 'serial'::character varying NOT NULL,
    max_concurrency integer DEFAULT 100 NOT NULL,
    settings jsonb DEFAULT '{}'::jsonb NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    status character varying(16) DEFAULT 'enabled'::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT agent_configuration_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_agent_configuration_type CHECK (agent_type ~ '^[a-z][a-z0-9_-]{0,31}$'),
    CONSTRAINT chk_agent_configuration_route CHECK (route_strategy IN ('first', 'last', 'round_robin', 'random', 'consistent_hash', 'lfu', 'lru', 'failover', 'busyover', 'sharding_broadcast')),
    CONSTRAINT chk_agent_configuration_block CHECK (block_strategy IN ('serial', 'discard_later', 'cover_early')),
    CONSTRAINT chk_agent_configuration_limits CHECK (max_concurrency > 0 AND revision > 0),
    CONSTRAINT chk_agent_configuration_json CHECK (jsonb_typeof(settings) = 'object'),
    CONSTRAINT chk_agent_configuration_status CHECK (status IN ('disabled', 'enabled')),
    delete_batch_id bigint
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.agent_configuration.delete_batch_id IS '所属主记录删除批次；独立删除为空';
-- shared.agent_enrollment_ticket
CREATE TABLE shared.agent_enrollment_ticket (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    runtime_environment_id bigint NOT NULL,
    configuration_id bigint NOT NULL,
    token_hash character varying(64) NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    status character varying(16) DEFAULT 'issued'::character varying NOT NULL,
    used_at timestamp with time zone,
    used_machine_id character varying(128) DEFAULT ''::character varying NOT NULL,
    used_agent_id character varying(128) DEFAULT ''::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT agent_enrollment_ticket_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_agent_enrollment_ticket_hash CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    -- 用过的票据在节点删除时作废（revoked），保留使用记录便于追溯。
    CONSTRAINT chk_agent_enrollment_ticket_usage CHECK (
        (status IN ('consumed', 'revoked') AND used_at IS NOT NULL
            AND used_machine_id ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$'
            AND used_agent_id ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$')
        OR (status <> 'consumed' AND used_machine_id = '' AND used_agent_id = '')
    ),
    CONSTRAINT chk_agent_enrollment_ticket_status CHECK (status IN ('issued', 'consumed', 'revoked', 'expired'))
) PARTITION BY LIST (tenant_id);
-- shared.agent_node
CREATE TABLE shared.agent_node (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    runtime_environment_id bigint NOT NULL,
    machine_id character varying(128) NOT NULL,
    agent_type character varying(32) NOT NULL,
    agent_id character varying(128) NOT NULL,
    name character varying(128) DEFAULT ''::character varying NOT NULL,
    token_id character varying(64) NOT NULL,
    secret_hash character varying(64) NOT NULL,
    hostname character varying(255) DEFAULT ''::character varying NOT NULL,
    ip character varying(64) DEFAULT ''::character varying NOT NULL,
    version character varying(32) DEFAULT ''::character varying NOT NULL,
    os character varying(32) DEFAULT ''::character varying NOT NULL,
    arch character varying(32) DEFAULT ''::character varying NOT NULL,
    labels jsonb DEFAULT '{}'::jsonb NOT NULL,
    capabilities jsonb DEFAULT '[]'::jsonb NOT NULL,
    scripts jsonb DEFAULT '[]'::jsonb NOT NULL,
    total_slots integer DEFAULT 1 NOT NULL,
    available_slots integer DEFAULT 0 NOT NULL,
    config_revision bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'pending'::character varying NOT NULL,
    drain_requested boolean DEFAULT false NOT NULL,
    registered_at timestamp with time zone,
    last_seen_at timestamp with time zone,
    credential_expires_at timestamp with time zone,
    certificate_fingerprint character varying(128) DEFAULT ''::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    host_disks jsonb DEFAULT '[]'::jsonb NOT NULL,
    host_disks_at timestamp with time zone,
    CONSTRAINT agent_node_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_agent_node_machine_id CHECK (machine_id ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$'),
    CONSTRAINT chk_agent_node_type CHECK (agent_type ~ '^[a-z][a-z0-9_-]{0,31}$'),
    CONSTRAINT chk_agent_node_agent_id CHECK (agent_id ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$'),
    CONSTRAINT chk_agent_node_slots CHECK (total_slots > 0 AND available_slots >= 0 AND available_slots <= total_slots),
    CONSTRAINT chk_agent_node_labels CHECK (jsonb_typeof(labels) = 'object'),
    CONSTRAINT chk_agent_node_capabilities CHECK (jsonb_typeof(capabilities) = 'array'),
    CONSTRAINT chk_agent_node_scripts CHECK (jsonb_typeof(scripts) = 'array'),
    CONSTRAINT chk_agent_node_host_disks CHECK (jsonb_typeof(host_disks) = 'array'),
    CONSTRAINT chk_agent_node_status CHECK (status IN ('pending', 'online', 'offline', 'draining', 'disabled', 'revoked'))
) PARTITION BY LIST (tenant_id);
-- shared.agent_certificate_authority
CREATE TABLE shared.agent_certificate_authority (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    runtime_environment_id bigint NOT NULL,
    name character varying(128) NOT NULL,
    certificate_pem text NOT NULL,
    private_key_ciphertext jsonb NOT NULL,
    fingerprint character varying(128) NOT NULL,
    serial_number character varying(128) DEFAULT ''::character varying NOT NULL,
    not_before timestamp with time zone NOT NULL,
    not_after timestamp with time zone NOT NULL,
    status character varying(16) DEFAULT 'enabled'::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT agent_certificate_authority_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_agent_certificate_authority_ciphertext CHECK (jsonb_typeof(private_key_ciphertext) = 'object'),
    CONSTRAINT chk_agent_certificate_authority_validity CHECK (not_after > not_before),
    CONSTRAINT chk_agent_certificate_authority_status CHECK (status IN ('disabled', 'enabled', 'revoked'))
) PARTITION BY LIST (tenant_id);
-- shared.agent_node_certificate
CREATE TABLE shared.agent_node_certificate (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    runtime_environment_id bigint NOT NULL,
    node_id bigint NOT NULL,
    certificate_authority_id bigint NOT NULL,
    certificate_pem text NOT NULL,
    fingerprint character varying(128) NOT NULL,
    serial_number character varying(128) NOT NULL,
    not_before timestamp with time zone NOT NULL,
    not_after timestamp with time zone NOT NULL,
    status character varying(16) DEFAULT 'enabled'::character varying NOT NULL,
    revoked_at timestamp with time zone,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT agent_node_certificate_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_agent_node_certificate_validity CHECK (not_after > not_before),
    CONSTRAINT chk_agent_node_certificate_status CHECK (status IN ('disabled', 'enabled', 'revoked'))
) PARTITION BY LIST (tenant_id);
-- shared.agent_diagnostic_sample
CREATE TABLE shared.agent_diagnostic_sample (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    runtime_environment_id bigint NOT NULL,
    node_id bigint NOT NULL,
    agent_type character varying(32) NOT NULL,
    collected_at timestamp with time zone NOT NULL,
    cpu_percent numeric(7,3) DEFAULT 0 NOT NULL,
    memory_bytes bigint DEFAULT 0 NOT NULL,
    heap_bytes bigint DEFAULT 0 NOT NULL,
    disk_free_bytes bigint DEFAULT 0 NOT NULL,
    goroutines integer DEFAULT 0 NOT NULL,
    gc_pause_ns bigint DEFAULT 0 NOT NULL,
    open_fds integer DEFAULT 0 NOT NULL,
    running_tasks integer DEFAULT 0 NOT NULL,
    queue_depth integer DEFAULT 0 NOT NULL,
    spool_bytes bigint DEFAULT 0 NOT NULL,
    outbox_items integer DEFAULT 0 NOT NULL,
    dead_letter_items integer DEFAULT 0 NOT NULL,
    reconnect_count bigint DEFAULT 0 NOT NULL,
    websocket_rtt_ms bigint DEFAULT 0 NOT NULL,
    handler_metrics jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    host_cpu_percent numeric(7,3) DEFAULT 0 NOT NULL,
    host_memory_total bigint DEFAULT 0 NOT NULL,
    host_memory_used bigint DEFAULT 0 NOT NULL,
    host_disk_percent numeric(7,3) DEFAULT 0 NOT NULL,
    CONSTRAINT agent_diagnostic_sample_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_agent_diagnostic_sample_values CHECK (cpu_percent >= 0 AND memory_bytes >= 0 AND heap_bytes >= 0 AND disk_free_bytes >= 0 AND goroutines >= 0 AND gc_pause_ns >= 0 AND open_fds >= 0 AND running_tasks >= 0 AND queue_depth >= 0 AND spool_bytes >= 0 AND outbox_items >= 0 AND dead_letter_items >= 0 AND reconnect_count >= 0 AND websocket_rtt_ms >= 0),
    CONSTRAINT chk_agent_diagnostic_sample_json CHECK (jsonb_typeof(handler_metrics) = 'object')
) PARTITION BY LIST (tenant_id);
-- shared.diagnostic_capture
CREATE TABLE shared.diagnostic_capture (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    target_type character varying(16) NOT NULL,
    target_id character varying(32) NOT NULL,
    target_name character varying(255) DEFAULT ''::character varying NOT NULL,
    profile_types jsonb DEFAULT '[]'::jsonb NOT NULL,
    seconds integer DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'pending'::character varying NOT NULL,
    error_key character varying(128) DEFAULT ''::character varying NOT NULL,
    error_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    error_text text DEFAULT ''::text NOT NULL,
    size bigint DEFAULT 0 NOT NULL,
    sha256 character varying(64) DEFAULT ''::character varying NOT NULL,
    received_bytes bigint DEFAULT 0 NOT NULL,
    next_seq integer DEFAULT 0 NOT NULL,
    deadline timestamp with time zone NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT diagnostic_capture_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_diagnostic_capture_target_type CHECK (target_type IN ('server', 'agent')),
    CONSTRAINT chk_diagnostic_capture_status CHECK (status IN ('pending', 'collecting', 'done', 'failed')),
    CONSTRAINT chk_diagnostic_capture_json CHECK (jsonb_typeof(profile_types) = 'array' AND jsonb_typeof(error_params) = 'object'),
    CONSTRAINT chk_diagnostic_capture_values CHECK (seconds >= 0 AND size >= 0 AND size <= 33554432 AND received_bytes >= 0 AND received_bytes <= 33554432 AND next_seq >= 0)
) PARTITION BY LIST (tenant_id);
-- shared.diagnostic_capture_chunk
CREATE TABLE shared.diagnostic_capture_chunk (
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    capture_id bigint NOT NULL,
    seq integer NOT NULL,
    data bytea NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT diagnostic_capture_chunk_pkey PRIMARY KEY (tenant_id, capture_id, seq),
    CONSTRAINT chk_diagnostic_capture_chunk_seq CHECK (seq >= 0),
    CONSTRAINT chk_diagnostic_capture_chunk_size CHECK (octet_length(data) > 0 AND octet_length(data) <= 262144)
) PARTITION BY LIST (tenant_id);
-- shared.job_definition
CREATE TABLE shared.job_definition (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    runtime_environment_id bigint NOT NULL,
    dept_id bigint DEFAULT 0 NOT NULL,
    code character varying(64) NOT NULL,
    name character varying(128) NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    schedule_type character varying(32) DEFAULT 'none'::character varying NOT NULL,
    cron_expression character varying(128) DEFAULT ''::character varying NOT NULL,
    timezone character varying(64) DEFAULT 'Asia/Shanghai'::character varying NOT NULL,
    interval_seconds integer DEFAULT 0 NOT NULL,
    next_trigger_at timestamp with time zone,
    misfire_policy character varying(16) DEFAULT 'ignore'::character varying NOT NULL,
    handler_type character varying(32) NOT NULL,
    handler_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    secret_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    agent_selector jsonb DEFAULT '{}'::jsonb NOT NULL,
    route_strategy character varying(32) DEFAULT 'inherit'::character varying NOT NULL,
    block_strategy character varying(32) DEFAULT 'inherit'::character varying NOT NULL,
    timeout_seconds integer DEFAULT 0 NOT NULL,
    retry_count integer DEFAULT 0 NOT NULL,
    retry_interval_seconds integer DEFAULT 0 NOT NULL,
    shard_count integer DEFAULT 1 NOT NULL,
    max_concurrency integer DEFAULT 1 NOT NULL,
    api_trigger_enabled boolean DEFAULT false NOT NULL,
    status character varying(16) DEFAULT 'disabled'::character varying NOT NULL,
    version bigint DEFAULT 1 NOT NULL,
    last_triggered_at timestamp with time zone,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT job_definition_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_job_definition_schedule CHECK (schedule_type IN ('cron', 'fixed_interval', 'fixed_delay', 'none')),
    CONSTRAINT chk_job_definition_schedule_value CHECK ((schedule_type = 'cron' AND cron_expression <> '') OR (schedule_type IN ('fixed_interval', 'fixed_delay') AND interval_seconds >= 10) OR schedule_type = 'none'),
    CONSTRAINT chk_job_definition_misfire CHECK (misfire_policy IN ('ignore', 'fire_once', 'catch_up')),
    CONSTRAINT chk_job_definition_handler CHECK (handler_type IN ('http', 'python', 'go')),
    CONSTRAINT chk_job_definition_route CHECK (route_strategy IN ('inherit', 'first', 'last', 'round_robin', 'random', 'consistent_hash', 'lfu', 'lru', 'failover', 'busyover', 'sharding_broadcast')),
    CONSTRAINT chk_job_definition_block CHECK (block_strategy IN ('inherit', 'serial', 'discard_later', 'cover_early')),
    CONSTRAINT chk_job_definition_limits CHECK (timeout_seconds >= 0 AND retry_count >= 0 AND retry_interval_seconds >= 0 AND shard_count BETWEEN 1 AND 1000 AND max_concurrency > 0),
    CONSTRAINT chk_job_definition_json CHECK (jsonb_typeof(handler_params) = 'object' AND jsonb_typeof(secret_params) = 'object' AND jsonb_typeof(agent_selector) = 'object'),
    CONSTRAINT chk_job_definition_status CHECK (status IN ('disabled', 'enabled')),
    delete_batch_id bigint,
    schedule_issue character varying(24) NOT NULL DEFAULT '',
    schedule_issue_at timestamp with time zone,
    CONSTRAINT chk_job_definition_schedule_issue CHECK (
        (schedule_issue = '' AND schedule_issue_at IS NULL) OR
        (schedule_issue IN ('deferred', 'misfire', 'quota', 'unavailable', 'error') AND schedule_issue_at IS NOT NULL)
    )
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.job_definition.schedule_issue IS '尚未解决的自动调度问题：延期、错过计划、配额不足、不可用或调度失败';
COMMENT ON COLUMN shared.job_definition.schedule_issue_at IS '未触发的计划时间，成功调度或重设计划时清空';
COMMENT ON COLUMN shared.job_definition.delete_batch_id IS '所属主记录删除批次；独立删除为空';
COMMENT ON COLUMN shared.job_definition.handler_params IS '不加密的任务配置：Python、Go 任务是脚本名称、参数和加密参数名（secretParams），HTTP 任务是地址、方法、请求头、请求体和加密请求头名（secretHeaders）';
COMMENT ON COLUMN shared.job_definition.secret_params IS '填写人勾选加密的参数值（名称到值），用平台主密钥信封加密，绑定租户和任务编号；执行快照不存';
-- shared.job_dependency
CREATE TABLE shared.job_dependency (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    parent_job_id bigint NOT NULL,
    child_job_id bigint NOT NULL,
    condition character varying(16) DEFAULT 'success'::character varying NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'enabled'::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT job_dependency_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_job_dependency_cycle CHECK (parent_job_id <> child_job_id),
    CONSTRAINT chk_job_dependency_condition CHECK (condition IN ('success', 'failure', 'completed')),
    CONSTRAINT chk_job_dependency_status CHECK (status IN ('disabled', 'enabled')),
    delete_batch_id bigint
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.job_dependency.delete_batch_id IS '所属主记录删除批次；独立删除为空';
-- shared.job_execution
CREATE TABLE shared.job_execution (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    job_id bigint NOT NULL,
    runtime_environment_id bigint NOT NULL,
    parent_execution_id bigint,
    job_code character varying(64) NOT NULL,
    job_name character varying(128) NOT NULL,
    trigger_type character varying(16) NOT NULL,
    trigger_key character varying(128) NOT NULL,
    status character varying(16) DEFAULT 'queued'::character varying NOT NULL,
    definition_snapshot jsonb DEFAULT '{}'::jsonb NOT NULL,
    trigger_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    result jsonb DEFAULT '{}'::jsonb NOT NULL,
    error_message text DEFAULT ''::text NOT NULL,
    progress integer DEFAULT 0 NOT NULL,
    total_shards integer DEFAULT 1 NOT NULL,
    success_shards integer DEFAULT 0 NOT NULL,
    failed_shards integer DEFAULT 0 NOT NULL,
    scheduled_at timestamp with time zone,
    triggered_at timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    timeout_at timestamp with time zone,
    requested_by bigint,
    script_dependents_allowed boolean DEFAULT false NOT NULL,
    cancel_requested_at timestamp with time zone,
    trace_id character varying(128) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT job_execution_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_job_execution_trigger CHECK (trigger_type IN ('cron', 'fixed_interval', 'fixed_delay', 'manual', 'api', 'parent', 'retry')),
    CONSTRAINT chk_job_execution_status CHECK (status IN ('queued', 'dispatching', 'running', 'succeeded', 'failed', 'timed_out', 'cancelling', 'cancelled', 'skipped')),
    CONSTRAINT chk_job_execution_progress CHECK (progress BETWEEN 0 AND 100),
    CONSTRAINT chk_job_execution_shards CHECK (total_shards > 0 AND success_shards >= 0 AND failed_shards >= 0),
    CONSTRAINT chk_job_execution_json CHECK (jsonb_typeof(definition_snapshot) = 'object' AND jsonb_typeof(trigger_params) = 'object' AND jsonb_typeof(result) = 'object')
) PARTITION BY LIST (tenant_id);
-- shared.job_execution_shard
CREATE TABLE shared.job_execution_shard (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    execution_id bigint NOT NULL,
    shard_index integer DEFAULT 0 NOT NULL,
    shard_total integer DEFAULT 1 NOT NULL,
    shard_param jsonb DEFAULT '{}'::jsonb NOT NULL,
    preferred_agent_id bigint,
    assigned_agent_id bigint,
    status character varying(16) DEFAULT 'queued'::character varying NOT NULL,
    current_attempt integer DEFAULT 0 NOT NULL,
    result jsonb DEFAULT '{}'::jsonb NOT NULL,
    error_message text DEFAULT ''::text NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT job_execution_shard_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_job_execution_shard_index CHECK (shard_index >= 0 AND shard_index < shard_total),
    CONSTRAINT chk_job_execution_shard_status CHECK (status IN ('queued', 'dispatching', 'running', 'succeeded', 'failed', 'timed_out', 'cancelling', 'cancelled', 'skipped'))
) PARTITION BY LIST (tenant_id);
-- shared.job_execution_attempt
CREATE TABLE shared.job_execution_attempt (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    execution_id bigint NOT NULL,
    shard_id bigint NOT NULL,
    attempt_no integer NOT NULL,
    agent_id bigint,
    retry_of bigint,
    status character varying(16) DEFAULT 'queued'::character varying NOT NULL,
    available_at timestamp with time zone DEFAULT now() NOT NULL,
    lease_token bigint DEFAULT 0 NOT NULL,
    lease_expires_at timestamp with time zone,
    dispatched_at timestamp with time zone,
    acknowledged_at timestamp with time zone,
    started_at timestamp with time zone,
    last_heartbeat_at timestamp with time zone,
    finished_at timestamp with time zone,
    exit_code integer,
    retryable boolean DEFAULT true NOT NULL,
    result jsonb DEFAULT '{}'::jsonb NOT NULL,
    error_message text DEFAULT ''::text NOT NULL,
    agent_version character varying(32) DEFAULT ''::character varying NOT NULL,
    script_digest character varying(64) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT job_execution_attempt_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_job_execution_attempt_no CHECK (attempt_no > 0),
    CONSTRAINT chk_job_execution_attempt_lease CHECK (lease_token >= 0),
    CONSTRAINT chk_job_execution_attempt_status CHECK (status IN ('queued', 'dispatching', 'running', 'succeeded', 'failed', 'timed_out', 'cancelling', 'cancelled', 'skipped')),
    log_bytes bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_job_execution_attempt_log_bytes CHECK (log_bytes >= 0)
) PARTITION BY LIST (tenant_id);
-- shared.job_log_chunk
CREATE TABLE shared.job_log_chunk (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    execution_id bigint NOT NULL,
    shard_id bigint,
    attempt_id bigint NOT NULL,
    seq bigint NOT NULL,
    stream character varying(16) DEFAULT 'stdout'::character varying NOT NULL,
    level character varying(16) DEFAULT 'info'::character varying NOT NULL,
    content text NOT NULL,
    logged_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT job_log_chunk_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_job_log_chunk_seq CHECK (seq >= 0),
    CONSTRAINT chk_job_log_chunk_stream CHECK (stream IN ('stdout', 'stderr', 'system')),
    CONSTRAINT chk_job_log_chunk_level CHECK (level IN ('debug', 'info', 'warn', 'error'))
) PARTITION BY LIST (tenant_id);
-- shared.job_alert_rule
CREATE TABLE shared.job_alert_rule (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    job_id bigint DEFAULT 0 NOT NULL,
    name character varying(128) NOT NULL,
    event_types jsonb DEFAULT '[]'::jsonb NOT NULL,
    channel character varying(16) NOT NULL,
    receivers jsonb DEFAULT '[]'::jsonb NOT NULL,
    bot_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    bot_user_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    cooldown_seconds integer DEFAULT 300 NOT NULL,
    status character varying(16) DEFAULT 'enabled'::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT job_alert_rule_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_job_alert_rule_status CHECK (status IN ('disabled', 'enabled')),
    CONSTRAINT chk_job_alert_rule_channel CHECK (channel IN ('inbox', 'email', 'webhook', 'bot')),
    CONSTRAINT chk_job_alert_rule_cooldown CHECK (cooldown_seconds >= 60),
    CONSTRAINT chk_job_alert_rule_json CHECK (jsonb_typeof(event_types) = 'array' AND jsonb_typeof(receivers) = 'array'),
    CONSTRAINT chk_job_alert_rule_bots CHECK (jsonb_typeof(bot_ids) = 'array' AND jsonb_typeof(bot_user_ids) = 'array')
) PARTITION BY LIST (tenant_id);
-- shared.job_alert_event
CREATE TABLE shared.job_alert_event (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    rule_id bigint NOT NULL,
    job_id bigint NOT NULL,
    execution_id bigint NOT NULL,
    event_type character varying(32) NOT NULL,
    channel character varying(32) NOT NULL,
    receiver text NOT NULL,
    dedupe_key character varying(192) NOT NULL,
    status character varying(16) DEFAULT 'queued'::character varying NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    retry_count integer DEFAULT 0 NOT NULL,
    retryable boolean DEFAULT true NOT NULL,
    scheduled_at timestamp with time zone DEFAULT now() NOT NULL,
    sent_at timestamp with time zone,
    error_message text DEFAULT ''::text NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT job_alert_event_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_job_alert_event_status CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'cancelled')),
    CONSTRAINT chk_job_alert_event_retry CHECK (retry_count >= 0),
    CONSTRAINT chk_job_alert_event_json CHECK (jsonb_typeof(payload) = 'object')
) PARTITION BY LIST (tenant_id);
-- shared.agent_runtime_environment indexes
CREATE UNIQUE INDEX uk_agent_runtime_environment_code ON shared.agent_runtime_environment USING btree (tenant_id, code) INCLUDE (id) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_agent_runtime_environment_default ON shared.agent_runtime_environment USING btree (tenant_id) WHERE (is_default = true AND deleted_at IS NULL);
CREATE INDEX idx_agent_runtime_environment_status ON shared.agent_runtime_environment USING btree (tenant_id, status) WHERE (deleted_at IS NULL);
-- shared.agent_configuration indexes
CREATE UNIQUE INDEX uk_agent_configuration_scope ON shared.agent_configuration USING btree (tenant_id, runtime_environment_id, agent_type) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_configuration_status ON shared.agent_configuration USING btree (tenant_id, status) WHERE (deleted_at IS NULL);
-- shared.agent_enrollment_ticket indexes
CREATE UNIQUE INDEX uk_agent_enrollment_ticket_token_hash ON shared.agent_enrollment_ticket USING btree (tenant_id, token_hash) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_enrollment_ticket_configuration ON shared.agent_enrollment_ticket USING btree (tenant_id, configuration_id, status, expires_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_enrollment_ticket_expiry ON shared.agent_enrollment_ticket USING btree (tenant_id, status, expires_at) WHERE (status = 'issued' AND deleted_at IS NULL);
-- shared.agent_node indexes
CREATE UNIQUE INDEX uk_agent_node_identity ON shared.agent_node USING btree (tenant_id, runtime_environment_id, agent_type, agent_id) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_agent_node_token_id ON shared.agent_node USING btree (tenant_id, token_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_node_environment_status ON shared.agent_node USING btree (tenant_id, runtime_environment_id, agent_type, status) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_node_machine ON shared.agent_node USING btree (tenant_id, runtime_environment_id, machine_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_node_last_seen ON shared.agent_node USING btree (tenant_id, last_seen_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_node_created ON shared.agent_node USING btree (tenant_id, created_at DESC, id DESC) INCLUDE (status) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_node_agent_id ON shared.agent_node USING btree (tenant_id, agent_id, id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_node_hostname ON shared.agent_node USING btree (tenant_id, hostname, id) WHERE (deleted_at IS NULL);
-- 诊断采样列表排除已删除节点（Service.DiagnosticList 的反连接），只收已删除的节点，很小。
CREATE INDEX idx_agent_node_deleted ON shared.agent_node USING btree (tenant_id, id) WHERE (deleted_at IS NOT NULL);
-- shared.agent_certificate_authority indexes
CREATE UNIQUE INDEX uk_agent_certificate_authority_name ON shared.agent_certificate_authority USING btree (tenant_id, runtime_environment_id, name) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_agent_certificate_authority_fingerprint ON shared.agent_certificate_authority USING btree (tenant_id, fingerprint) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_certificate_authority_status ON shared.agent_certificate_authority USING btree (tenant_id, runtime_environment_id, status) WHERE (deleted_at IS NULL);
-- shared.agent_node_certificate indexes
CREATE UNIQUE INDEX uk_agent_node_certificate_fingerprint ON shared.agent_node_certificate USING btree (tenant_id, fingerprint) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_node_certificate_node ON shared.agent_node_certificate USING btree (tenant_id, node_id, status) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_node_certificate_expiry ON shared.agent_node_certificate USING btree (tenant_id, not_after) WHERE (status = 'enabled' AND deleted_at IS NULL);
-- shared.agent_diagnostic_sample indexes
CREATE INDEX idx_agent_diagnostic_sample_node_time ON shared.agent_diagnostic_sample USING btree (tenant_id, node_id, collected_at DESC);
CREATE INDEX idx_agent_diagnostic_sample_environment_time ON shared.agent_diagnostic_sample USING btree (tenant_id, runtime_environment_id, collected_at DESC);
-- 诊断列表先按时间取一页编号，INCLUDE 的两列用来判断所属环境、节点是否已删除，不回表。
CREATE INDEX idx_agent_diagnostic_sample_time ON shared.agent_diagnostic_sample USING btree (tenant_id, collected_at DESC, id DESC) INCLUDE (runtime_environment_id, node_id);
-- shared.diagnostic_capture indexes
CREATE INDEX idx_diagnostic_capture_tenant_created ON shared.diagnostic_capture USING btree (tenant_id, created_at DESC);
-- shared.job_definition indexes
CREATE UNIQUE INDEX uk_job_definition_code ON shared.job_definition USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_definition_due ON shared.job_definition USING btree (tenant_id, status, next_trigger_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_definition_environment ON shared.job_definition USING btree (tenant_id, runtime_environment_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_definition_dept ON shared.job_definition USING btree (tenant_id, dept_id) WHERE (deleted_at IS NULL);
-- shared.job_dependency indexes
CREATE UNIQUE INDEX uk_job_dependency_edge ON shared.job_dependency USING btree (tenant_id, parent_job_id, child_job_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_dependency_child ON shared.job_dependency USING btree (tenant_id, child_job_id, status) WHERE (deleted_at IS NULL);
-- shared.job_execution indexes
CREATE UNIQUE INDEX uk_job_execution_trigger ON shared.job_execution USING btree (tenant_id, trigger_key);
CREATE INDEX idx_job_execution_job_created ON shared.job_execution USING btree (tenant_id, job_id, created_at DESC);
CREATE INDEX idx_job_execution_job_succeeded ON shared.job_execution USING btree (tenant_id, job_id, finished_at DESC) WHERE (status = 'succeeded');
CREATE INDEX idx_job_execution_status_created ON shared.job_execution USING btree (tenant_id, status, created_at DESC);
CREATE INDEX idx_job_execution_terminal_finished ON shared.job_execution USING btree (tenant_id, finished_at) WHERE (status IN ('succeeded', 'failed', 'timed_out', 'cancelled', 'skipped'));
CREATE INDEX idx_job_execution_parent ON shared.job_execution USING btree (tenant_id, parent_execution_id) WHERE (parent_execution_id IS NOT NULL);
CREATE INDEX idx_job_execution_created ON shared.job_execution USING btree (tenant_id, created_at DESC, id DESC);
-- shared.job_execution_shard indexes
CREATE UNIQUE INDEX uk_job_execution_shard ON shared.job_execution_shard USING btree (tenant_id, execution_id, shard_index);
CREATE INDEX idx_job_execution_shard_status ON shared.job_execution_shard USING btree (tenant_id, status, updated_at);
CREATE INDEX idx_job_execution_shard_agent ON shared.job_execution_shard USING btree (tenant_id, assigned_agent_id, status);
-- 轮询派发取每个节点最近一个首选分片（MAX(id)），每个节点只读一条索引。
CREATE INDEX idx_job_execution_shard_preferred ON shared.job_execution_shard USING btree (tenant_id, preferred_agent_id, id);
-- shared.job_execution_attempt indexes
CREATE UNIQUE INDEX uk_job_execution_attempt ON shared.job_execution_attempt USING btree (tenant_id, shard_id, attempt_no);
CREATE INDEX idx_job_execution_attempt_available ON shared.job_execution_attempt USING btree (tenant_id, status, available_at);
CREATE INDEX idx_job_execution_attempt_lease ON shared.job_execution_attempt USING btree (tenant_id, lease_expires_at) WHERE (status = 'running');
CREATE INDEX idx_job_execution_attempt_agent ON shared.job_execution_attempt USING btree (tenant_id, agent_id, status);
CREATE INDEX idx_job_execution_attempt_execution ON shared.job_execution_attempt USING btree (tenant_id, execution_id, shard_id, attempt_no);
-- shared.job_log_chunk indexes
CREATE UNIQUE INDEX uk_job_log_chunk_seq ON shared.job_log_chunk USING btree (tenant_id, attempt_id, seq);
CREATE INDEX idx_job_log_chunk_execution ON shared.job_log_chunk USING btree (tenant_id, execution_id, id);
CREATE INDEX idx_job_log_chunk_created ON shared.job_log_chunk USING btree (tenant_id, created_at);
-- shared.job_alert_rule indexes
CREATE INDEX idx_job_alert_rule_job ON shared.job_alert_rule USING btree (tenant_id, job_id, status) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_alert_rule_status ON shared.job_alert_rule USING btree (tenant_id, status) WHERE (deleted_at IS NULL);
-- shared.job_alert_event indexes
CREATE UNIQUE INDEX uk_job_alert_event_dedupe_v2 ON shared.job_alert_event USING btree (tenant_id, dedupe_key, channel);
CREATE INDEX idx_job_alert_event_dispatch ON shared.job_alert_event USING btree (tenant_id, status, scheduled_at);
CREATE INDEX idx_job_alert_event_execution ON shared.job_alert_event USING btree (tenant_id, execution_id, created_at DESC);
CREATE INDEX idx_job_alert_event_rule ON shared.job_alert_event USING btree (tenant_id, rule_id, created_at DESC);
CREATE INDEX idx_job_alert_event_job ON shared.job_alert_event USING btree (tenant_id, job_id, created_at DESC);
CREATE INDEX idx_job_alert_event_created ON shared.job_alert_event USING btree (tenant_id, created_at DESC, id DESC);
-- 派发告警按计划时间领取待发的和可重试的。
CREATE INDEX idx_job_alert_event_claim ON shared.job_alert_event USING btree (tenant_id, scheduled_at, id) WHERE (status IN ('queued', 'failed'));
-- shared.monitor_request_bucket indexes
CREATE UNIQUE INDEX uk_monitor_request_bucket ON shared.monitor_request_bucket USING btree (tenant_id, bucket_at, method, route, status_class);
CREATE INDEX idx_monitor_request_bucket_range ON shared.monitor_request_bucket USING btree (tenant_id, bucket_at DESC);
CREATE INDEX idx_monitor_request_bucket_route ON shared.monitor_request_bucket USING btree (tenant_id, route, bucket_at DESC);
-- shared.monitor_alert_rule indexes
CREATE INDEX idx_monitor_alert_rule_status ON shared.monitor_alert_rule USING btree (tenant_id, status, id) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_monitor_alert_rule_name ON shared.monitor_alert_rule USING btree (tenant_id, name) WHERE (deleted_at IS NULL);
-- shared.monitor_alert_incident indexes
CREATE UNIQUE INDEX uk_monitor_alert_incident_open ON shared.monitor_alert_incident USING btree (tenant_id, rule_id, dedupe_key) WHERE (status <> 'resolved');
CREATE INDEX idx_monitor_alert_incident_status ON shared.monitor_alert_incident USING btree (tenant_id, status, created_at, id);
CREATE INDEX idx_monitor_alert_incident_created ON shared.monitor_alert_incident USING btree (tenant_id, created_at, id);
CREATE INDEX idx_monitor_alert_incident_rule ON shared.monitor_alert_incident USING btree (tenant_id, rule_id, created_at, id);
-- 告警事件列表按指标筛选（可再按状态），计数和翻页（sMonitor.AlertIncidentList）。
CREATE INDEX idx_monitor_alert_incident_metric ON shared.monitor_alert_incident USING btree (tenant_id, metric, status, created_at, id);
-- shared.monitor_alert_delivery indexes
CREATE INDEX idx_monitor_alert_delivery_dispatch ON shared.monitor_alert_delivery USING btree (tenant_id, status, scheduled_at);
CREATE INDEX idx_monitor_alert_delivery_incident ON shared.monitor_alert_delivery USING btree (tenant_id, incident_id, created_at DESC);
CREATE INDEX idx_monitor_alert_delivery_retention ON shared.monitor_alert_delivery USING btree (tenant_id, updated_at, id) WHERE (status IN ('sent', 'cancelled') OR (status = 'failed' AND (retry_count >= 5 OR NOT retryable)));
-- shared.admin_dept indexes
CREATE INDEX idx_admin_dept_pid ON shared.admin_dept USING btree (tenant_id, pid);
-- shared.admin_menu indexes
CREATE INDEX idx_admin_menu_pid ON shared.admin_menu USING btree (tenant_id, pid);
CREATE UNIQUE INDEX uk_admin_menu_name ON shared.admin_menu USING btree (tenant_id, name) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_admin_menu_button_auth_code ON shared.admin_menu USING btree (tenant_id, auth_code) WHERE (type = 3 AND deleted_at IS NULL);
-- shared.admin_notice indexes
-- shared.admin_notice_recipient indexes
CREATE INDEX idx_admin_notice_recipient_user ON shared.admin_notice_recipient USING btree (tenant_id, user_id, is_read);
CREATE INDEX idx_admin_notice_recipient_notice ON shared.admin_notice_recipient USING btree (tenant_id, notice_id);
CREATE UNIQUE INDEX uk_admin_notice_recipient ON shared.admin_notice_recipient USING btree (tenant_id, notice_id, user_id) WHERE (deleted_at IS NULL);
-- shared.admin_post indexes
CREATE UNIQUE INDEX uk_admin_post_code ON shared.admin_post USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
-- shared.admin_role indexes
CREATE INDEX idx_admin_role_valid_from ON shared.admin_role USING btree (tenant_id, valid_from);
CREATE INDEX idx_admin_role_valid_until ON shared.admin_role USING btree (tenant_id, valid_until);
CREATE UNIQUE INDEX uk_admin_role_code ON shared.admin_role USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
-- shared.admin_role_menu indexes
CREATE INDEX idx_admin_role_menu_menu_id ON shared.admin_role_menu USING btree (tenant_id, menu_id);
CREATE INDEX idx_admin_role_menu_role_id ON shared.admin_role_menu USING btree (tenant_id, role_id);
CREATE UNIQUE INDEX uk_admin_role_menu ON shared.admin_role_menu USING btree (tenant_id, role_id, menu_id) WHERE (deleted_at IS NULL);
-- shared.admin_role_dept indexes
CREATE INDEX idx_admin_role_dept_dept_id ON shared.admin_role_dept USING btree (tenant_id, dept_id);
CREATE INDEX idx_admin_role_dept_role_id ON shared.admin_role_dept USING btree (tenant_id, role_id);
CREATE UNIQUE INDEX uk_admin_role_dept ON shared.admin_role_dept USING btree (tenant_id, role_id, dept_id) WHERE (deleted_at IS NULL);
-- shared.admin_user indexes
CREATE INDEX idx_admin_user_dept_id ON shared.admin_user USING btree (tenant_id, dept_id);
CREATE INDEX idx_admin_user_created ON shared.admin_user USING btree (tenant_id, created_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_admin_user_valid_from ON shared.admin_user USING btree (tenant_id, valid_from, id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_admin_user_valid_until ON shared.admin_user USING btree (tenant_id, valid_until, id) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_admin_user_username ON shared.admin_user USING btree (tenant_id, username) INCLUDE (id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_admin_user_restore_renamed ON shared.admin_user USING btree (tenant_id, id) WHERE (restore_renamed_from IS NOT NULL AND deleted_at IS NULL);
CREATE INDEX idx_admin_user_username_trgm ON shared.admin_user USING gin (username gin_trgm_ops, phone gin_trgm_ops);
CREATE INDEX idx_admin_user_real_name_trgm ON shared.admin_user USING gin (real_name gin_trgm_ops);
-- shared.admin_user_role indexes
CREATE INDEX idx_admin_user_role_role_id ON shared.admin_user_role USING btree (tenant_id, role_id);
CREATE INDEX idx_admin_user_role_user_id ON shared.admin_user_role USING btree (tenant_id, user_id);
CREATE UNIQUE INDEX uk_admin_user_role ON shared.admin_user_role USING btree (tenant_id, user_id, role_id) WHERE (deleted_at IS NULL);
-- shared.admin_user_data_scope indexes
CREATE INDEX idx_admin_user_data_scope_dept_id ON shared.admin_user_data_scope USING btree (tenant_id, dept_id);
CREATE INDEX idx_admin_user_data_scope_user_id ON shared.admin_user_data_scope USING btree (tenant_id, user_id);
CREATE UNIQUE INDEX uk_admin_user_data_scope ON shared.admin_user_data_scope USING btree (tenant_id, user_id, dept_id) WHERE (deleted_at IS NULL);
-- shared.cms_article indexes
CREATE INDEX idx_cms_article_category ON shared.cms_article USING btree (tenant_id, category_id, created_at DESC) WHERE (deleted_at IS NULL);
-- 门户文档：目录按分类数已发布文档（GROUP BY category_id），点开分类按排序号、发布时间取一页并数封顶总数，三条共用。
CREATE INDEX idx_cms_article_public_doc ON shared.cms_article USING btree (tenant_id, category_id, sort, published_at DESC NULLS LAST, id DESC) WHERE ((deleted_at IS NULL) AND (status = 1) AND ((type)::text = 'doc'::text));
CREATE UNIQUE INDEX uk_cms_article_slug ON shared.cms_article USING btree (tenant_id, type, slug) WHERE (deleted_at IS NULL);
-- 回收站列已删除的文章、文档；type 放最后，数总数只读索引。
CREATE INDEX idx_cms_article_deleted_at ON shared.cms_article USING btree (tenant_id, deleted_at DESC, id DESC, type) WHERE (deleted_at IS NOT NULL);
CREATE INDEX idx_cms_article_list ON shared.cms_article USING btree (tenant_id, type, sort, published_at DESC NULLS LAST, id DESC) WHERE (deleted_at IS NULL);
-- 门户最新内容、站点地图按更新时间取已发布、有路径的内容（portalContentLatestTx、portalSitemapRowsTx），带上类型、路径、分类只扫索引。
CREATE INDEX idx_cms_article_portal ON shared.cms_article USING btree (tenant_id, updated_at DESC NULLS LAST, id DESC) INCLUDE (type, slug, category_id) WHERE ((deleted_at IS NULL) AND (status = 1) AND ((slug)::text <> ''::text));
-- 文章、文档按标题、摘要、正文搜索（OR），三列都要有 trigram 索引才能合并位图，缺一列就要全扫。
CREATE INDEX idx_cms_article_title_trgm ON shared.cms_article USING gin (title gin_trgm_ops, slug gin_trgm_ops);
CREATE INDEX idx_cms_article_summary_trgm ON shared.cms_article USING gin (summary gin_trgm_ops);
CREATE INDEX idx_cms_article_content_trgm ON shared.cms_article USING gin (content gin_trgm_ops) WHERE (type = 'doc' AND deleted_at IS NULL);
-- shared.cms_category indexes
CREATE UNIQUE INDEX uk_cms_category_slug ON shared.cms_category USING btree (tenant_id, slug) WHERE (deleted_at IS NULL);
CREATE INDEX idx_cms_category_sort ON shared.cms_category USING btree (tenant_id, type, sort, id) WHERE (deleted_at IS NULL);
-- 门户文档目录按层取分类（pid = 上级，按排序号）、判断一页分类有没有子分类，后台删分类前数子分类也用它。
CREATE INDEX idx_cms_category_parent ON shared.cms_category USING btree (tenant_id, type, pid, sort, id) WHERE (deleted_at IS NULL);
-- shared.gen_codes indexes
CREATE UNIQUE INDEX uk_gen_codes_table ON shared.gen_codes USING btree (tenant_id, table_name) WHERE (deleted_at IS NULL);
-- shared.sys_attachment indexes
CREATE INDEX idx_sys_attachment_created_at ON shared.sys_attachment USING btree (tenant_id, created_at DESC, id DESC) INCLUDE (deleted_at, deleted_by);
CREATE INDEX idx_sys_attachment_storage ON shared.sys_attachment USING btree (tenant_id, storage_config_id, id);
CREATE INDEX idx_sys_attachment_deleted_at ON shared.sys_attachment USING btree (tenant_id, deleted_at) WHERE (deleted_at IS NOT NULL);
-- 模糊搜索（ILIKE '%关键字%'）用的 trigram 索引：普通索引用不上前后都带 % 的搜索，没有它只能把这个租户的行全扫一遍。
CREATE INDEX idx_sys_attachment_name_trgm ON shared.sys_attachment USING gin (name gin_trgm_ops, ext gin_trgm_ops, driver gin_trgm_ops);
CREATE INDEX idx_sys_attachment_creator ON shared.sys_attachment USING btree (tenant_id, created_by, created_at DESC, id DESC) WHERE (deleted_at IS NULL);
CREATE INDEX idx_sys_attachment_ext ON shared.sys_attachment USING btree (tenant_id, ext, created_at DESC, id DESC) WHERE (deleted_at IS NULL);
-- shared.sys_attachment_delete_queue indexes
CREATE INDEX idx_sys_attachment_delete_queue_claim ON shared.sys_attachment_delete_queue USING btree (tenant_id, status, processed_at, created_at);
CREATE INDEX idx_sys_attachment_delete_queue_attachment ON shared.sys_attachment_delete_queue USING btree (tenant_id, attachment_id, id);
CREATE INDEX idx_sys_attachment_delete_queue_retention ON shared.sys_attachment_delete_queue USING btree (tenant_id, processed_at, id) WHERE (status IN ('done', 'cancelled') AND processed_at IS NOT NULL);
-- 领取待删文件：积压多时不用每领一条都把全部待领记录排序。
CREATE INDEX idx_sys_attachment_delete_queue_waiting ON shared.sys_attachment_delete_queue USING btree (tenant_id, created_at) WHERE (status IN ('provisioning', 'pending', 'processing'));
-- shared.sys_attachment_chunk_upload indexes
CREATE UNIQUE INDEX uk_sys_attachment_chunk_upload_active_file ON shared.sys_attachment_chunk_upload USING btree (tenant_id, created_by, file_name, file_size, last_modified, head_sha256) WHERE (status IN ('uploading', 'merging'));
CREATE INDEX idx_sys_attachment_chunk_upload_active_at ON shared.sys_attachment_chunk_upload USING btree (tenant_id, active_at);
-- shared.sys_attachment_chunk_part indexes
CREATE UNIQUE INDEX uk_sys_attachment_chunk_part_chunk ON shared.sys_attachment_chunk_part USING btree (tenant_id, upload_id, chunk_index);
-- shared.sys_export_task indexes
CREATE INDEX idx_sys_export_task_status ON shared.sys_export_task USING btree (tenant_id, status, created_at DESC) WHERE (deleted_at IS NULL);
CREATE INDEX idx_sys_export_task_expires ON shared.sys_export_task USING btree (tenant_id, status, expires_at, id) WHERE (deleted_at IS NULL AND (status = 'succeeded' OR (status = 'expired' AND attachment_id > 0)));
CREATE INDEX idx_sys_export_task_attachment ON shared.sys_export_task USING btree (tenant_id, attachment_id) WHERE (attachment_id > 0);
CREATE INDEX idx_sys_export_task_created ON shared.sys_export_task USING btree (tenant_id, created_at DESC, id DESC) WHERE (deleted_at IS NULL);
CREATE INDEX idx_sys_export_task_creator ON shared.sys_export_task USING btree (tenant_id, created_by, created_at DESC, id DESC) WHERE (deleted_at IS NULL);
-- shared.sys_config indexes
CREATE UNIQUE INDEX uk_sys_config_key ON shared.sys_config USING btree (tenant_id, key) WHERE (deleted_at IS NULL);
CREATE INDEX idx_sys_config_change_tenant_time ON shared.sys_config_change USING btree (tenant_id, created_at DESC, id DESC);
-- shared.sys_cron indexes
CREATE INDEX idx_sys_cron_due ON shared.sys_cron (tenant_id, next_trigger_at, id) WHERE status = 1 AND deleted_at IS NULL;
-- shared.sys_cron_log indexes
CREATE INDEX idx_sys_cron_log_queue ON shared.sys_cron_log (tenant_id, status, created_at, id) WHERE status IN (0, 3);
CREATE INDEX idx_sys_cron_log_task_status ON shared.sys_cron_log (tenant_id, task_id, status);
CREATE INDEX idx_sys_cron_log_lease ON shared.sys_cron_log (tenant_id, lease_until, id) WHERE status = 0;
CREATE INDEX idx_sys_cron_log_tenant_created ON shared.sys_cron_log USING btree (tenant_id, created_at DESC, id DESC);
CREATE INDEX idx_sys_cron_log_finished ON shared.sys_cron_log USING btree (tenant_id, finished_at, id) WHERE (finished_at IS NOT NULL);
-- shared.sys_dict_data indexes
CREATE UNIQUE INDEX uk_sys_dict_data_value ON shared.sys_dict_data USING btree (tenant_id, dict_type, value) WHERE (deleted_at IS NULL);
-- shared.sys_dict_type indexes
CREATE UNIQUE INDEX uk_sys_dict_type ON shared.sys_dict_type USING btree (tenant_id, type) WHERE (deleted_at IS NULL);
-- shared.log_forward_target indexes
CREATE UNIQUE INDEX uk_log_forward_target_name ON shared.log_forward_target USING btree (tenant_id, name);
-- shared.log_forward_cursor indexes
-- shared.sys_log indexes
-- 大表列表按时间倒序翻到第几页都要快：跳过前面的行只读索引。INCLUDE 带上列表常用的筛选列和数据范围列，筛选时也不用回表。
-- 其他大表列表的「时间、编号」索引同理（见 docs/vogo/development/database.md 的大表列表）。
CREATE INDEX idx_sys_log_tenant_created ON shared.sys_log USING btree (tenant_id, created_at DESC, id DESC) INCLUDE (status, user_id, username);
CREATE INDEX idx_sys_log_tenant_user_created ON shared.sys_log USING btree (tenant_id, user_id, created_at DESC);
CREATE INDEX idx_sys_log_target_ids ON shared.sys_log USING gin (target_ids);
CREATE INDEX idx_sys_log_finished ON shared.sys_log USING btree (tenant_id, finished_at, id) WHERE (finished_at IS NOT NULL);
-- 模糊搜索（ILIKE '%关键字%'）用的 trigram 索引：普通索引用不上前后都带 % 的搜索，没有它只能把这个租户的行全扫一遍。
-- 操作日志按用户名搜，常同时按模块筛（text_params 里的模块编码）：模块放进同一个 GIN 索引（btree_gin），只按用户名搜也照样用它。
-- 1000 万条的租户「模块 + 用户名」翻到第 1 万条从约 0.3 秒降到 60 毫秒，导出前数到 5 万条从约 0.3 秒降到 80 毫秒。
CREATE INDEX idx_sys_log_username_trgm ON shared.sys_log USING gin (username gin_trgm_ops, ((text_params -> 'module') ->> 'key'));
-- 监控页数慢请求（duration >= 后台配置的阈值），阈值可调所以不做成部分索引。
CREATE INDEX idx_sys_log_duration ON shared.sys_log USING btree (tenant_id, duration);
-- shared.sys_login_log indexes
CREATE INDEX idx_sys_login_log_tenant_login_time ON shared.sys_login_log USING btree (tenant_id, login_time DESC, id DESC) INCLUDE (status, user_id, username, ip);
CREATE INDEX idx_sys_login_log_alerts ON shared.sys_login_log (tenant_id, login_time DESC, id DESC) WHERE alert_reason <> '';
CREATE INDEX idx_sys_login_log_failure_window ON shared.sys_login_log USING btree (tenant_id, username, login_time DESC) WHERE (status = 2);
CREATE INDEX idx_sys_login_log_failure_ip_window ON shared.sys_login_log USING btree (tenant_id, ip, login_time DESC) WHERE (status = 2);
CREATE INDEX idx_sys_login_log_tenant_user_time ON shared.sys_login_log USING btree (tenant_id, user_id, login_time DESC);
-- 模糊搜索（ILIKE '%关键字%'）用的 trigram 索引：普通索引用不上前后都带 % 的搜索，没有它只能把这个租户的行全扫一遍。
CREATE INDEX idx_sys_login_log_username_trgm ON shared.sys_login_log USING gin (username gin_trgm_ops);
CREATE INDEX idx_sys_login_log_ip_trgm ON shared.sys_login_log USING gin (ip gin_trgm_ops);

-- shared.tenant_member indexes
CREATE INDEX idx_tenant_member_group ON shared.tenant_member USING btree (tenant_id, group_id, created_at DESC, id DESC) WHERE (group_id IS NOT NULL);
-- 按等级筛选翻页；不带 deleted_at 条件：删等级时要改回收站里的会员，永久删除前的引用检查也查已删除的会员。分组同理。
CREATE INDEX idx_tenant_member_level ON shared.tenant_member USING btree (tenant_id, level_id, created_at DESC, id DESC) WHERE (level_id IS NOT NULL);
CREATE UNIQUE INDEX uk_tenant_member_phone ON shared.tenant_member USING btree (tenant_id, phone) WHERE (((phone)::text <> ''::text) AND (released_at IS NULL));
CREATE UNIQUE INDEX uk_tenant_member_user_id ON shared.tenant_member USING btree (tenant_id, user_id);
CREATE UNIQUE INDEX uk_tenant_member_username ON shared.tenant_member USING btree (tenant_id, lower((username)::text)) WHERE (released_at IS NULL);
-- 会员列表和 CSV 按用户名、ID 翻页时跳过已删除账号。全表唯一索引仍负责阻止重名。
CREATE INDEX idx_tenant_member_username_active ON shared.tenant_member USING btree (tenant_id, lower(username), id) WHERE deleted_at IS NULL;
-- 模糊搜索（ILIKE '%关键字%'）用的 trigram 索引：会员关键字搜索按编号、账号、昵称、姓名、手机号、邮箱一起查（OR），每一列都要有，否则只能全扫；普通索引用不上前后都带 % 的搜索，没有它只能把这个租户的行全扫一遍。
CREATE INDEX idx_tenant_member_user_id_trgm ON shared.tenant_member USING gin (user_id gin_trgm_ops);
CREATE INDEX idx_tenant_member_username_trgm ON shared.tenant_member USING gin (username gin_trgm_ops);
CREATE INDEX idx_tenant_member_nickname_trgm ON shared.tenant_member USING gin (nickname gin_trgm_ops);
CREATE INDEX idx_tenant_member_real_name_trgm ON shared.tenant_member USING gin (real_name gin_trgm_ops);
CREATE INDEX idx_tenant_member_phone_trgm ON shared.tenant_member USING gin (phone gin_trgm_ops);
CREATE INDEX idx_tenant_member_email_trgm ON shared.tenant_member USING gin (email gin_trgm_ops);
-- 六个字段都可见时用同一个倒排索引。字段之间以 chr(31) 分隔。按创建时间倒序的深页可以同时按 UTC 周缩小候选范围。
CREATE INDEX idx_tenant_member_keyword_week ON shared.tenant_member USING gin ((user_id || chr(31) || username || chr(31) || nickname || chr(31) || real_name || chr(31) || phone || chr(31) || email) gin_trgm_ops, (date_trunc('week', created_at AT TIME ZONE 'UTC'))) WHERE deleted_at IS NULL;
-- 数据范围按会员创建人过滤（会员列表和积分、资金、签到、登录日志的范围子查询），后两列让「仅本人」直接按时间倒序取页。
CREATE INDEX idx_tenant_member_created_by ON shared.tenant_member USING btree (tenant_id, created_by, created_at DESC, id DESC) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_member_created_at ON shared.tenant_member USING btree (tenant_id, created_at DESC, id DESC) WHERE (deleted_at IS NULL);
-- 删附件前查会员头像引用。
CREATE INDEX idx_tenant_member_avatar ON shared.tenant_member USING btree (tenant_id, avatar_attachment_id) WHERE (avatar_attachment_id IS NOT NULL);
-- 门户登录、找回密码按原样的账号查（导入的账号保留大小写），用不上 uk_tenant_member_username 的 lower(username)。
CREATE INDEX idx_tenant_member_username ON shared.tenant_member USING btree (tenant_id, username);
-- 回收站按删除时间列会员；清除过期删除会员时末列 anonymized_at 让已清除过的在索引里跳过、不回表。
CREATE INDEX idx_tenant_member_deleted_at ON shared.tenant_member USING btree (tenant_id, deleted_at DESC, id DESC, anonymized_at) WHERE (deleted_at IS NOT NULL);
-- 清除删除满保留年数的会员（cleanupExpiredDeletedMembers：deleted_at < 截止时间 AND anonymized_at IS NULL，按 deleted_at、id 取一批）：
-- 只收还没清除的，已清除的会员越积越多也不用逐个跳过。
CREATE INDEX idx_tenant_member_anonymize_pending ON shared.tenant_member USING btree (tenant_id, deleted_at, id) WHERE ((deleted_at IS NOT NULL) AND (anonymized_at IS NULL));
-- 每天释放删除满 30 天的会员（releaseDeletedMembersBatch：deleted_at <= 截止时间 AND released_at IS NULL，按 deleted_at、id 取一批）：
-- 只收还没释放的，已释放的会员越积越多也不用逐个跳过。
CREATE INDEX idx_tenant_member_release_pending ON shared.tenant_member USING btree (tenant_id, deleted_at, id) WHERE ((deleted_at IS NOT NULL) AND (released_at IS NULL));
-- 监控总览数活跃会员（last_login_at >= 范围起点）。
CREATE INDEX idx_tenant_member_last_login ON shared.tenant_member USING btree (tenant_id, last_login_at) WHERE (deleted_at IS NULL);
-- 按手机号找会员时去掉空格、横线等再比，表达式要和代码里的写法一字不差才用得上。
CREATE INDEX idx_tenant_member_phone_normalized ON shared.tenant_member USING btree (tenant_id, regexp_replace((phone)::text, '[^+0-9]'::text, ''::text, 'g'::text));
-- 回收站列已删除的会员、会员流水列表排除已删除会员（NOT EXISTS），只收已删除的会员。
CREATE INDEX idx_tenant_member_deleted_id ON shared.tenant_member USING btree (tenant_id, id) WHERE (deleted_at IS NOT NULL);
-- shared.tenant_member_level indexes
CREATE UNIQUE INDEX uk_tenant_member_level_code ON shared.tenant_member_level USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
-- shared.tenant_member_login_log indexes
CREATE INDEX idx_tenant_member_login_log_retention ON shared.tenant_member_login_log USING btree (tenant_id, created_at, id) INCLUDE (success, member_id, username, ip);
CREATE INDEX idx_tenant_member_login_log_alerts ON shared.tenant_member_login_log (tenant_id, created_at DESC, id DESC) WHERE alert_reason <> '';
CREATE INDEX idx_tenant_member_login_log_failure_window ON shared.tenant_member_login_log USING btree (tenant_id, username, created_at DESC) WHERE (NOT success);
CREATE INDEX idx_tenant_member_login_log_failure_ip_window ON shared.tenant_member_login_log USING btree (tenant_id, ip, created_at DESC) WHERE (NOT success);
-- 按会员查登录日志（数据范围、按会员筛选、清除删除会员的个人数据）要包含失败的登录。
CREATE INDEX idx_tenant_member_login_log_member ON shared.tenant_member_login_log USING btree (tenant_id, member_id, created_at DESC);
-- 模糊搜索（ILIKE '%关键字%'）用的 trigram 索引：普通索引用不上前后都带 % 的搜索，没有它只能把这个租户的行全扫一遍。
CREATE INDEX idx_tenant_member_login_log_username_trgm ON shared.tenant_member_login_log USING gin (username gin_trgm_ops);
CREATE INDEX idx_tenant_member_login_log_ip_trgm ON shared.tenant_member_login_log USING gin (ip gin_trgm_ops);
-- shared.tenant_member_points_log indexes
CREATE INDEX idx_tenant_member_points_log_member ON shared.tenant_member_points_log USING btree (tenant_id, member_id, created_at DESC);
CREATE UNIQUE INDEX uk_member_points_request ON shared.tenant_member_points_log (tenant_id, request_id) WHERE request_id IS NOT NULL;
CREATE INDEX idx_tenant_member_points_log_created ON shared.tenant_member_points_log USING btree (tenant_id, created_at, id) INCLUDE (member_id, change_type);
-- shared.tenant_member_group indexes
CREATE UNIQUE INDEX uk_tenant_member_group_code ON shared.tenant_member_group USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_member_group_status ON shared.tenant_member_group USING btree (tenant_id, status, id) WHERE (deleted_at IS NULL);
-- shared.tenant_member_menu indexes
CREATE INDEX idx_tenant_member_menu_tree ON shared.tenant_member_menu USING btree (tenant_id, pid, sort) WHERE (deleted_at IS NULL);
-- shared.tenant_member_group_menu indexes
CREATE UNIQUE INDEX uk_tenant_member_group_menu ON shared.tenant_member_group_menu USING btree (tenant_id, group_id, menu_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_member_group_menu_menu ON shared.tenant_member_group_menu USING btree (tenant_id, menu_id);
-- shared.tenant_member_balance_log indexes
CREATE UNIQUE INDEX uk_tenant_member_balance_biz_no ON shared.tenant_member_balance_log USING btree (tenant_id, biz_no);
CREATE INDEX idx_tenant_member_balance_log_member ON shared.tenant_member_balance_log USING btree (tenant_id, member_id, created_at DESC);
CREATE INDEX idx_tenant_member_balance_log_created ON shared.tenant_member_balance_log USING btree (tenant_id, created_at, id) INCLUDE (member_id, change_type);
-- shared.tenant_member_checkin indexes
CREATE UNIQUE INDEX uk_tenant_member_checkin_day ON shared.tenant_member_checkin USING btree (tenant_id, member_id, checkin_date);
-- 签到列表按日期倒序翻页；带上 member_id，排除已删除会员时只扫索引。
CREATE INDEX idx_tenant_member_checkin_date ON shared.tenant_member_checkin USING btree (tenant_id, checkin_date DESC, id DESC) INCLUDE (member_id);
-- shared.tenant_member_notice indexes
CREATE INDEX idx_tenant_member_notice_status ON shared.tenant_member_notice USING btree (tenant_id, status, published_at DESC) WHERE (deleted_at IS NULL);
-- 标题或参数命中均可先从同一索引取候选，再对参数值逐项复核。
CREATE INDEX idx_tenant_member_notice_search_trgm ON shared.tenant_member_notice USING gin (title gin_trgm_ops, (text_params::text) gin_trgm_ops) WHERE (deleted_at IS NULL);
-- shared.tenant_member_notice_recipient indexes
CREATE INDEX idx_member_notice_recipient_page ON shared.tenant_member_notice_recipient (tenant_id, notice_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX uk_tenant_member_notice_recipient ON shared.tenant_member_notice_recipient USING btree (tenant_id, notice_id, member_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_member_notice_recipient_inbox ON shared.tenant_member_notice_recipient USING btree (tenant_id, member_id, is_read, created_at DESC) WHERE (deleted_at IS NULL);
-- shared.sms_template indexes
CREATE UNIQUE INDEX uk_sms_template_code ON shared.sms_template USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
CREATE INDEX idx_sms_template_status ON shared.sms_template USING btree (tenant_id, status) WHERE (deleted_at IS NULL);
-- shared.sms_send_log indexes
CREATE UNIQUE INDEX uk_sms_send_log_request ON shared.sms_send_log USING btree (tenant_id, request_id);
CREATE INDEX idx_sms_send_log_created ON shared.sms_send_log USING btree (tenant_id, created_at DESC, id DESC);
CREATE INDEX idx_sms_send_log_finished ON shared.sms_send_log USING btree (tenant_id, finished_at, id) WHERE (finished_at IS NOT NULL);
CREATE INDEX idx_sms_send_log_status ON shared.sms_send_log USING btree (tenant_id, status, created_at DESC);
CREATE INDEX idx_sms_send_log_phone ON shared.sms_send_log USING btree (tenant_id, phone_hash, created_at DESC);
CREATE INDEX idx_sms_send_log_phone_masked ON shared.sms_send_log USING btree (tenant_id, phone_masked, created_at DESC);
CREATE INDEX idx_sms_send_log_template ON shared.sms_send_log USING btree (tenant_id, template_code, created_at DESC);
ALTER TABLE shared.monitor_request_bucket ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_monitor_request_bucket ON shared.monitor_request_bucket USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.monitor_request_bucket FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.monitor_alert_rule ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_monitor_alert_rule ON shared.monitor_alert_rule USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.monitor_alert_rule FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.monitor_alert_incident ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_monitor_alert_incident ON shared.monitor_alert_incident USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.monitor_alert_incident FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.monitor_alert_delivery ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_monitor_alert_delivery ON shared.monitor_alert_delivery USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.monitor_alert_delivery FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_export_task ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_export_task ON shared.sys_export_task USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_export_task FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_group ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_group ON shared.tenant_member_group USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.tenant_member_group FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_menu ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_menu ON shared.tenant_member_menu USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.tenant_member_menu FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_group_menu ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_group_menu ON shared.tenant_member_group_menu USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.tenant_member_group_menu FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_balance_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_balance_log ON shared.tenant_member_balance_log USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.tenant_member_balance_log FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_checkin ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_checkin ON shared.tenant_member_checkin USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.tenant_member_checkin FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_notice ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_notice ON shared.tenant_member_notice USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.tenant_member_notice FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_notice_recipient ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_notice_recipient ON shared.tenant_member_notice_recipient USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.tenant_member_notice_recipient FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sms_template ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sms_template ON shared.sms_template USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sms_template FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sms_send_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sms_send_log ON shared.sms_send_log USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sms_send_log FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_dept ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_dept ON shared.admin_dept USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_dept FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_menu ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_menu ON shared.admin_menu USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_menu FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_notice ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_notice ON shared.admin_notice USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_notice FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_notice_recipient ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_notice_recipient ON shared.admin_notice_recipient USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_notice_recipient FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_post ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_post ON shared.admin_post USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_post FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_role ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_role ON shared.admin_role USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_role FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_role_menu ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_role_menu ON shared.admin_role_menu USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_role_menu FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_role_dept ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_role_dept ON shared.admin_role_dept USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_role_dept FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_user ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_user ON shared.admin_user USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_user FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.auth_session_version ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_auth_session_version ON shared.auth_session_version USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.auth_session_version FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_user_role ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_user_role ON shared.admin_user_role USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_user_role FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_user_data_scope ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_user_data_scope ON shared.admin_user_data_scope USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_user_data_scope FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.cms_article ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_cms_article ON shared.cms_article USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.cms_article FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.cms_category ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_cms_category ON shared.cms_category USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.cms_category FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.gen_codes ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_gen_codes ON shared.gen_codes USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.gen_codes FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_attachment ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_attachment ON shared.sys_attachment USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_attachment FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_attachment_delete_queue ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_attachment_delete_queue ON shared.sys_attachment_delete_queue USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_attachment_delete_queue FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_attachment_chunk_upload ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_attachment_chunk_upload ON shared.sys_attachment_chunk_upload USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_attachment_chunk_upload FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_attachment_chunk_part ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_attachment_chunk_part ON shared.sys_attachment_chunk_part USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_attachment_chunk_part FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_config ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_config ON shared.sys_config USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_config FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_config_change ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_config_change ON shared.sys_config_change USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_config_change FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_cron ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_cron ON shared.sys_cron USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_cron FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_cron_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_cron_log ON shared.sys_cron_log USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_cron_log FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_dict_data ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_dict_data ON shared.sys_dict_data USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_dict_data FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_dict_type ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_dict_type ON shared.sys_dict_type USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_dict_type FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.log_forward_target ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_log_forward_target ON shared.log_forward_target USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.log_forward_target FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.log_forward_cursor ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_log_forward_cursor ON shared.log_forward_cursor USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.log_forward_cursor FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_log ON shared.sys_log USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_log FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_login_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_login_log ON shared.sys_login_log USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_login_log FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member ON shared.tenant_member USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.tenant_member FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_level ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_level ON shared.tenant_member_level USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.tenant_member_level FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_login_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_login_log ON shared.tenant_member_login_log USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.tenant_member_login_log FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_points_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_points_log ON shared.tenant_member_points_log USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.tenant_member_points_log FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.agent_runtime_environment ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_agent_runtime_environment ON shared.agent_runtime_environment USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.agent_runtime_environment FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.agent_configuration ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_agent_configuration ON shared.agent_configuration USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.agent_configuration FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.agent_enrollment_ticket ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_agent_enrollment_ticket ON shared.agent_enrollment_ticket USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.agent_enrollment_ticket FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.agent_node ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_agent_node ON shared.agent_node USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.agent_node FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.agent_certificate_authority ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_agent_certificate_authority ON shared.agent_certificate_authority USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.agent_certificate_authority FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.agent_node_certificate ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_agent_node_certificate ON shared.agent_node_certificate USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.agent_node_certificate FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.agent_diagnostic_sample ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_agent_diagnostic_sample ON shared.agent_diagnostic_sample USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.agent_diagnostic_sample FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.diagnostic_capture ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_diagnostic_capture ON shared.diagnostic_capture USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.diagnostic_capture FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.diagnostic_capture_chunk ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_diagnostic_capture_chunk ON shared.diagnostic_capture_chunk USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.diagnostic_capture_chunk FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.job_definition ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_job_definition ON shared.job_definition USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.job_definition FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.job_dependency ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_job_dependency ON shared.job_dependency USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.job_dependency FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.job_execution ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_job_execution ON shared.job_execution USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.job_execution FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.job_execution_shard ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_job_execution_shard ON shared.job_execution_shard USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.job_execution_shard FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.job_execution_attempt ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_job_execution_attempt ON shared.job_execution_attempt USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.job_execution_attempt FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.job_log_chunk ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_job_log_chunk ON shared.job_log_chunk USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.job_log_chunk FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.job_alert_rule ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_job_alert_rule ON shared.job_alert_rule USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.job_alert_rule FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.job_alert_event ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_job_alert_event ON shared.job_alert_event USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.job_alert_event FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.agent_runtime_environment IS '租户隔离的 Agent 运行环境';
COMMENT ON TABLE shared.agent_configuration IS '运行环境下按 Agent 类型生效的服务端配置';
COMMENT ON TABLE shared.agent_enrollment_ticket IS '短期一次性 Agent 接入票据，仅保存摘要并在首次身份绑定时消费';
COMMENT ON TABLE shared.agent_node IS '通用 Agent 节点、运行状态与凭证哈希';
COMMENT ON COLUMN shared.agent_node.machine_id IS '宿主机器稳定标识，同一机器上的不同 Agent 实例共享';
COMMENT ON COLUMN shared.agent_node.agent_id IS '具体 Agent 实例标识，同一机器可运行多个不同类型或同类型实例';
COMMENT ON COLUMN shared.agent_node.secret_hash IS '完整 Bearer token 的 SHA-256 哈希，不保存明文凭证';
COMMENT ON COLUMN shared.agent_node.scripts IS 'Agent 注册时报的内置脚本说明（类型、名称、参数清单、内容摘要），只能按名称启动这些脚本';
COMMENT ON COLUMN shared.agent_node.drain_requested IS '管理员要求排空；Agent 停机时自己报的排空只记在 status，重启后不保留';
COMMENT ON COLUMN shared.agent_node.host_disks IS '所在机器最近一次上报的磁盘分区：[{mountPoint, device, fsType, total, used, usedPercent, own}]，own 是程序目录所在的分区，不留历史';
COMMENT ON COLUMN shared.agent_node.host_disks_at IS 'host_disks 的采集时间，从未采到时为空';
COMMENT ON COLUMN shared.agent_diagnostic_sample.host_cpu_percent IS '所在机器的 CPU 使用率；cpu_percent 是 Agent 进程自己的';
COMMENT ON COLUMN shared.agent_diagnostic_sample.host_memory_total IS '所在机器的内存总量（字节）';
COMMENT ON COLUMN shared.agent_diagnostic_sample.host_memory_used IS '所在机器的已用内存（字节）';
COMMENT ON COLUMN shared.agent_diagnostic_sample.host_disk_percent IS '程序目录所在磁盘分区的使用率';
COMMENT ON TABLE shared.agent_certificate_authority IS '运行环境 mTLS CA；私钥只保存用平台加密主密钥信封加密的密文';
COMMENT ON TABLE shared.agent_node_certificate IS '由环境 CA 签发的 Agent 节点证书';
COMMENT ON TABLE shared.agent_diagnostic_sample IS 'Agent 性能与运行诊断时序样本';
COMMENT ON TABLE shared.diagnostic_capture IS '性能诊断的一次剖析采集（Server 实例或 Agent），结果文件分片存在 diagnostic_capture_chunk，保留 7 天';
COMMENT ON COLUMN shared.diagnostic_capture.id IS '采集编号（雪花编号）';
COMMENT ON COLUMN shared.diagnostic_capture.tenant_id IS '所属租户；Server 实例的采集属于平台租户';
COMMENT ON COLUMN shared.diagnostic_capture.target_type IS '采集对象：server 是 Server 实例，agent 是本租户的 Agent';
COMMENT ON COLUMN shared.diagnostic_capture.target_id IS 'Server 实例的雪花节点号，或 Agent 节点记录编号';
COMMENT ON COLUMN shared.diagnostic_capture.target_name IS '发起时的对象名称，对象删除后仍可显示';
COMMENT ON COLUMN shared.diagnostic_capture.profile_types IS '所选剖析类型数组：cpu、heap、goroutine、mutex、block';
COMMENT ON COLUMN shared.diagnostic_capture.seconds IS 'CPU、锁竞争、阻塞共用的采集时长（秒）；只选快照类型时为 0';
COMMENT ON COLUMN shared.diagnostic_capture.status IS '状态：pending 等待领取，collecting 采集中，done 已完成，failed 失败；过了期限未完成的按超时显示';
COMMENT ON COLUMN shared.diagnostic_capture.error_key IS '失败原因编码，读出时按查看人的语言翻译';
COMMENT ON COLUMN shared.diagnostic_capture.error_params IS '失败原因编码的参数';
COMMENT ON COLUMN shared.diagnostic_capture.error_text IS '采集端或 Agent 报回的失败原文';
COMMENT ON COLUMN shared.diagnostic_capture.size IS '打包后 zip 的字节数，最大 32 MiB';
COMMENT ON COLUMN shared.diagnostic_capture.sha256 IS '打包后 zip 的 SHA-256 摘要';
COMMENT ON COLUMN shared.diagnostic_capture.received_bytes IS 'Agent 回传中已收到的字节数';
COMMENT ON COLUMN shared.diagnostic_capture.next_seq IS 'Agent 回传中下一片的序号';
COMMENT ON COLUMN shared.diagnostic_capture.deadline IS '完成期限：等待领取、采集时长和回传余量之和';
COMMENT ON COLUMN shared.diagnostic_capture.started_at IS '对象领取并开始采集的时间';
COMMENT ON COLUMN shared.diagnostic_capture.finished_at IS '完成或失败的时间';
COMMENT ON COLUMN shared.diagnostic_capture.created_by IS '发起人';
COMMENT ON TABLE shared.diagnostic_capture_chunk IS '性能诊断采集结果 zip 的分片，按序号拼接即完整文件，随采集记录一起删除';
COMMENT ON COLUMN shared.diagnostic_capture_chunk.tenant_id IS '所属租户，与采集记录一致';
COMMENT ON COLUMN shared.diagnostic_capture_chunk.capture_id IS '所属采集记录编号';
COMMENT ON COLUMN shared.diagnostic_capture_chunk.seq IS '分片序号，从 0 开始连续';
COMMENT ON COLUMN shared.diagnostic_capture_chunk.data IS '分片内容，每片最大 256 KiB';
COMMENT ON TABLE shared.job_definition IS '任务定义；调度类型与触发来源分离';
COMMENT ON TABLE shared.job_dependency IS '任务父子依赖边';
COMMENT ON TABLE shared.job_execution IS '任务执行实例';
COMMENT ON TABLE shared.job_execution_shard IS '任务执行分片';
COMMENT ON TABLE shared.job_execution_attempt IS '分片执行尝试与租约';
COMMENT ON COLUMN shared.job_execution_attempt.lease_token IS '数据库单调递增 fencing token；Agent 协议以 opaque string 传输';
COMMENT ON COLUMN shared.job_execution_attempt.agent_version IS '分配这次尝试时 Agent 的版本';
COMMENT ON COLUMN shared.job_execution_attempt.script_digest IS '分配这次尝试时 Agent 报的 Python 脚本内容摘要（SHA-256），Go 脚本和 HTTP 任务为空';
COMMENT ON COLUMN shared.job_execution_attempt.log_bytes IS '已写入日志的累计计费字节（内容字节加每块固定开销），达到上限后不再写入';
COMMENT ON TABLE shared.job_log_chunk IS '可增量拉取的执行日志块';
COMMENT ON TABLE shared.job_alert_rule IS '任务失败等事件的告警规则';
COMMENT ON COLUMN shared.job_alert_rule.bot_ids IS '渠道为机器人时选的告警机器人（alert_bot）编号，都发';
COMMENT ON COLUMN shared.job_alert_rule.bot_user_ids IS '渠道为机器人时另外私信的后台账号编号，发送时账号已停用的不发';
COMMENT ON COLUMN shared.job_alert_rule.job_id IS '关联任务 ID；0 表示全局规则，匹配本租户所有任务';
COMMENT ON TABLE shared.job_alert_event IS '告警发送事件与幂等记录';
COMMENT ON COLUMN shared.job_alert_event.retryable IS '失败后还会不会自动重试：再发也一样会失败的（如接收方要求跳转）为 false，人工重试时恢复为 true';
COMMENT ON COLUMN shared.job_alert_event.text_params IS 'error_message 的参数：系统写的原因和失败原因存翻译编码，读出时按查看人的语言渲染';
COMMENT ON TABLE shared.admin_dept IS '部门表';
COMMENT ON COLUMN shared.admin_dept.pid IS '父级ID';
COMMENT ON COLUMN shared.admin_dept.level IS '层级深度';
COMMENT ON COLUMN shared.admin_dept.tree_path IS '关系路径';
COMMENT ON COLUMN shared.admin_dept.name IS '部门名称';
COMMENT ON COLUMN shared.admin_dept.leader_user_id IS '负责人用户ID';
COMMENT ON TABLE shared.admin_menu IS '菜单表';
COMMENT ON COLUMN shared.admin_menu.pid IS '父级ID';
COMMENT ON COLUMN shared.admin_menu.level IS '层级深度';
COMMENT ON COLUMN shared.admin_menu.tree_path IS '关系路径';
COMMENT ON COLUMN shared.admin_menu.name IS '菜单名称(路由名)';
COMMENT ON COLUMN shared.admin_menu.title IS '菜单标题(显示名)';
COMMENT ON COLUMN shared.admin_menu.path IS '路由路径';
COMMENT ON COLUMN shared.admin_menu.component IS '组件路径';
COMMENT ON COLUMN shared.admin_menu.icon IS '图标';
COMMENT ON COLUMN shared.admin_menu.type IS '类型(1目录 2菜单 3按钮)';
COMMENT ON COLUMN shared.admin_menu.auth_code IS '权限码';
COMMENT ON COLUMN shared.admin_menu.redirect IS '重定向地址';
COMMENT ON COLUMN shared.admin_menu.hide_in_menu IS '是否隐藏菜单';
COMMENT ON COLUMN shared.admin_menu.affix_tab IS '是否固定标签页';
COMMENT ON COLUMN shared.admin_menu.keep_alive IS '是否缓存页面';
COMMENT ON COLUMN shared.admin_menu.link IS '外链地址(新窗口打开)';
COMMENT ON COLUMN shared.admin_menu.iframe_src IS '内嵌页面地址';
COMMENT ON TABLE shared.admin_notice IS '通知公告表';
COMMENT ON COLUMN shared.admin_notice.type IS '类型(1通知 2公告)';
COMMENT ON COLUMN shared.admin_notice.target_type IS '接收范围(all全部 users指定用户 depts指定部门含下级 roles指定角色)';
COMMENT ON COLUMN shared.admin_notice.target_ids IS '指定的接收用户、部门或角色ID数组，弱引用；发布时展开成账号，已停用或删除的不产生接收人';
COMMENT ON TABLE shared.admin_notice_recipient IS '用户通知收件箱';
COMMENT ON TABLE shared.admin_post IS '岗位表';
COMMENT ON COLUMN shared.admin_post.name IS '岗位名称';
COMMENT ON COLUMN shared.admin_post.code IS '岗位编码';
COMMENT ON TABLE shared.admin_role IS '角色表';
COMMENT ON COLUMN shared.admin_role.name IS '角色名称';
COMMENT ON COLUMN shared.admin_role.code IS '角色编码';
COMMENT ON COLUMN shared.admin_role.is_builtin IS '是否系统内置角色';
COMMENT ON COLUMN shared.admin_role.data_scope IS '数据范围(1全部 2本部门 3部门及下级 4仅本人)';
COMMENT ON COLUMN shared.admin_role.field_permissions IS '字段权限码数组';
COMMENT ON COLUMN shared.admin_role.valid_from IS '角色生效时间';
COMMENT ON COLUMN shared.admin_role.valid_until IS '角色失效时间';
COMMENT ON TABLE shared.admin_role_menu IS '角色菜单关联表';
COMMENT ON TABLE shared.admin_role_dept IS '角色可见部门数据权限表';
COMMENT ON TABLE shared.admin_user IS '用户表';
COMMENT ON COLUMN shared.admin_user.username IS '用户名';
COMMENT ON COLUMN shared.admin_user.password IS '密码';
COMMENT ON COLUMN shared.admin_user.real_name IS '真实姓名';
COMMENT ON COLUMN shared.admin_user.avatar_attachment_id IS '头像附件ID；NULL 表示没有设置头像，接口按附件签名下发访问地址';
COMMENT ON COLUMN shared.admin_user.email IS '邮箱';
COMMENT ON COLUMN shared.admin_user.phone IS '手机号';
COMMENT ON COLUMN shared.admin_user.notification_preferences IS '站外通知开关：accountSecurity 账户安全、systemMessage 系统消息、todoTask 待办任务；只管邮件、短信和机器人私信，站内信始终保留';
COMMENT ON COLUMN shared.admin_user.restore_renamed_from IS '恢复租户备份时账号名和别的管理员撞上、被自动改名前的账号名；NULL 表示没有待处理的自动改名。管理员改了这个账号的账号名或在用户列表点「已处理」时清空';
COMMENT ON COLUMN shared.admin_user.restore_renamed_at IS '恢复租户备份时自动改名的时间，和 restore_renamed_from 同时有值、同时清空';
COMMENT ON COLUMN shared.admin_user.inbox_cleared_at IS '最近一次清空收件箱的时间：收件箱只显示消息时间（COALESCE(published_at, created_at)）晚于它的消息，清空不逐条改收件记录；只往后挪，NULL 表示没清空过；清空不计为修改账号';
COMMENT ON COLUMN shared.admin_user.lock_screen_preferences IS '个人锁屏背景设置，NULL 表示沿用租户设置';
COMMENT ON COLUMN shared.admin_user.preferences IS '个人偏好设置（外观、布局、语言等），只记与默认值不同的项；NULL 表示全部使用默认值';
COMMENT ON COLUMN shared.admin_user.gender IS '性别(0未知 1男 2女)';
COMMENT ON COLUMN shared.admin_user.dept_id IS '账号所属部门，数据权限依据，0 表示未分配；本地账号与人员主部门一致';
COMMENT ON COLUMN shared.admin_user.post_ids IS '岗位ID列表(逗号分隔)';
COMMENT ON COLUMN shared.admin_user.valid_from IS '账号生效时间';
COMMENT ON COLUMN shared.admin_user.valid_until IS '账号失效时间';
COMMENT ON COLUMN shared.admin_user.locked_until IS '管理员手动锁定截止时间；为空或早于当前时间表示未锁定，不作为失败计数重置点';
COMMENT ON COLUMN shared.admin_user.login_failure_reset_at IS '登录失败计数重置点，由解除锁定、找回密码和平台重置租户管理员密码写入；之前各 IP 的登录失败不再计入，为空表示从未解除';
COMMENT ON COLUMN shared.admin_user.last_login_at IS '最近一次登录成功的时间；登录不计为修改账号';
COMMENT ON COLUMN shared.admin_user.password_change_request_id IS '管理员发起的下次登录改密要求编号，0 表示无要求';
COMMENT ON COLUMN shared.admin_user.must_change_password IS '是否要求用户下次登录后先修改密码';
COMMENT ON COLUMN shared.admin_user.mfa_secret IS '二次验证（TOTP）密钥密文，用平台加密主密钥信封加密并绑定租户和账号；NULL 表示没有密钥';
COMMENT ON COLUMN shared.admin_user.mfa_required IS '此账号需要绑定二次验证，独立于租户策略';
COMMENT ON COLUMN shared.admin_user.email_verified_at IS '本人验证当前邮箱的时间';
COMMENT ON COLUMN shared.admin_user.phone_verified_at IS '本人验证当前手机的时间';
COMMENT ON COLUMN shared.admin_user.mfa_enabled_at IS '二次验证开启时间；NULL 表示未开启（有密钥时为待确认的绑定）';
COMMENT ON COLUMN shared.admin_user.mfa_last_used_step IS '最近一次被接受的 TOTP 时间步，同一时间步及更早的动态码不能再用（防重放）';
COMMENT ON COLUMN shared.admin_user.mfa_recovery_codes IS '尚未使用的二次验证恢复码的带密钥哈希（JSON 数组），用过即删除，不保存明文';
COMMENT ON COLUMN shared.admin_user.password_changed_at IS '本地密码最近一次设置的时间（建号、改密、重置、找回时写入），密码有效天数从这里起算';
COMMENT ON COLUMN shared.admin_user.password_history IS '之前用过的密码的 bcrypt 哈希（JSON 数组，新的在前），只保留历史密码检查需要的个数';
COMMENT ON TABLE shared.auth_session_version IS '后台用户与会员的数据库权威会话版本；安全状态变更时在同一事务内递增';
COMMENT ON COLUMN shared.auth_session_version.principal_type IS '主体类型：admin 后台用户，member 前台会员';
COMMENT ON COLUMN shared.auth_session_version.version IS '单调递增会话版本，JWT 必须与数据库当前值一致';
COMMENT ON TABLE shared.admin_user_role IS '用户角色关联表';
COMMENT ON TABLE shared.admin_user_data_scope IS '用户可见部门数据权限表';
COMMENT ON TABLE shared.cms_article IS 'CMS 文章表';
COMMENT ON TABLE shared.cms_category IS 'CMS 文档分类表';
COMMENT ON TABLE shared.gen_codes IS '代码生成配置表';
COMMENT ON COLUMN shared.gen_codes.gen_type IS '生成类型: 10=增删改查列表 11=关系树列表';
COMMENT ON COLUMN shared.gen_codes.gen_template IS '生成模板: 0=default';
COMMENT ON COLUMN shared.gen_codes.var_name IS '实体命名(PascalCase)';
COMMENT ON COLUMN shared.gen_codes.options IS '配置选项JSON';
COMMENT ON COLUMN shared.gen_codes.db_name IS '数据库配置名称';
COMMENT ON COLUMN shared.gen_codes.table_name IS '数据库表名';
COMMENT ON COLUMN shared.gen_codes.table_comment IS '表注释';
COMMENT ON COLUMN shared.gen_codes.module_name IS '模块名称';
COMMENT ON COLUMN shared.gen_codes.business_name IS '业务名称';
COMMENT ON COLUMN shared.gen_codes.schema_name IS 'Schema名称';
COMMENT ON COLUMN shared.gen_codes.master_columns IS '主表字段配置JSON数组';
COMMENT ON COLUMN shared.gen_codes.gen_status IS '生成状态: 0=未生成 1=已生成';
COMMENT ON COLUMN shared.gen_codes.menu_id IS '本配置生成并登记的页面菜单 ID，0 表示尚未生成；再次生成只更新这个菜单及其按钮';
COMMENT ON TABLE shared.sys_attachment IS '附件表';
COMMENT ON COLUMN shared.sys_attachment.storage_config_id IS '上传时使用的平台存储配置 sys_storage_config.id';
COMMENT ON TABLE shared.sys_attachment_delete_queue IS '附件对象上传补偿与延迟删除队列表';
COMMENT ON COLUMN shared.sys_attachment_delete_queue.text_params IS 'error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染';
COMMENT ON TABLE shared.sys_attachment_chunk_upload IS '大文件分片上传的续传记录：合并成附件前已收到哪些分片、分片存在哪；合并完成或放弃 24 小时后删除';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.created_by IS '开始上传的后台用户；只有本人能继续、合并或取消（弱关系，用户删除后记录照常过期清理）';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.last_modified IS '浏览器报告的文件修改时间（毫秒），与文件名、大小、第 0 片哈希一起判断重新选中的是不是同一个文件';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.head_sha256 IS '第 0 片的 SHA-256（十六进制）；收到第 0 片时核对';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.storage_config_id IS '分片和合并后文件所在的平台存储配置 sys_storage_config.id；开始上传时标为已使用，不能删除或改位置';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.attachment_id IS '合并成功后登记的附件 ID，开始上传时预先生成并用于对象路径；合并完成前附件不存在（弱关系）';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.locator IS '合并后文件的对象定位（与附件删除队列相同的格式）';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.remote_upload_id IS '对象存储分片上传的 UploadId；本地存储为空，收到第 0 片时创建';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.queue_id IS '合并时登记的附件上传补偿记录 sys_attachment_delete_queue.id，0 表示还没开始合并（弱关系）';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.status IS 'uploading 上传中，merging 合并中，done 已登记为附件，failed 合并失败';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.text_params IS 'error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.active_at IS '最后一次开始上传或收到分片的时间；超过 24 小时未更新的记录由清理任务删除';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.heartbeat_at IS '合并中的心跳；超过 2 分钟未更新视为合并中断，下次查询状态时重新合并';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.merge_token IS '负责本次合并的服务器领到的编号；心跳、登记附件和记录失败都以它为条件，合并被接手后原来的合并不能再改记录';
COMMENT ON COLUMN shared.sys_attachment_chunk_upload.oper_log_id IS '开始上传那次请求的操作日志 sys_log.id：一次上传只记这一条，分片、合并、查询进度不另记；上传完成、合并失败、取消或过期时写入结果（弱关系）';
COMMENT ON TABLE shared.sys_attachment_chunk_part IS '续传记录已收到的分片；随续传记录在同一事务中删除';
COMMENT ON COLUMN shared.sys_attachment_chunk_part.upload_id IS '所属续传记录 sys_attachment_chunk_upload.id（强关系）';
COMMENT ON COLUMN shared.sys_attachment_chunk_part.chunk_index IS '分片序号，从 0 开始；对象存储的分片编号为序号加 1';
COMMENT ON COLUMN shared.sys_attachment_chunk_part.etag IS '对象存储返回的分片 ETag，合并时按序提交；本地存储为空';
COMMENT ON TABLE shared.sys_config IS '系统配置表';
COMMENT ON TABLE shared.sys_config_change IS '系统配置变更记录；只记录值实际变化的配置';
COMMENT ON COLUMN shared.sys_config_change.old_value IS '修改前的自定义值；NULL 表示修改前使用默认值或平台值';
COMMENT ON COLUMN shared.sys_config_change.new_value IS '修改后的自定义值；NULL 表示恢复默认';
COMMENT ON TABLE shared.sys_cron IS '定时任务表';
COMMENT ON COLUMN shared.sys_cron.definition_version IS '任务定义版本，配置或启用状态变更后递增';
COMMENT ON COLUMN shared.sys_cron.next_trigger_at IS '下一次计划触发时间，持久化调度依据';
COMMENT ON COLUMN shared.sys_cron.misfire_policy IS '错过触发策略: 0忽略，1合并补执行一次';
COMMENT ON TABLE shared.sys_cron_log IS '定时任务持久执行队列与历史日志';
COMMENT ON COLUMN shared.sys_cron_log.task_id IS '任务定义历史快照引用，允许任务删除后保留';
COMMENT ON COLUMN shared.sys_cron_log.definition_version IS '领取执行所依据的任务定义版本';
COMMENT ON COLUMN shared.sys_cron_log.trigger_kind IS '触发方式: scheduled/manual/retry';
COMMENT ON COLUMN shared.sys_cron_log.request_id IS '租户范围内唯一触发标识，防止重复排队';
COMMENT ON COLUMN shared.sys_cron_log.scheduled_at IS '计划触发时刻，仅定时触发使用';
COMMENT ON COLUMN shared.sys_cron_log.status IS '执行状态: 0运行中/1成功/2失败/3排队中/4已取消/5结果未知';
COMMENT ON COLUMN shared.sys_cron_log.retry_of IS '重试来源日志的历史引用，允许来源按保留期清理';
COMMENT ON COLUMN shared.sys_cron_log.lease_owner IS '当前执行租约标识';
COMMENT ON COLUMN shared.sys_cron_log.lease_until IS '当前执行租约到期时间';
COMMENT ON COLUMN shared.sys_cron_log.server_node_id IS '领取本次执行的 Server 节点号（server_node.node_id），节点号会被后来的进程复用，不作强关系';
COMMENT ON COLUMN shared.sys_cron_log.timeout_at IS '本次执行截止时间';
COMMENT ON COLUMN shared.sys_cron_log.cancel_requested IS '等待执行者观察的取消请求';
COMMENT ON COLUMN shared.sys_cron_log.text_params IS 'error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染';
COMMENT ON TABLE shared.sys_dict_data IS '字典数据表';
COMMENT ON TABLE shared.sys_dict_type IS '字典类型表';
COMMENT ON COLUMN shared.sys_dict_type.name IS '字典名称';
COMMENT ON COLUMN shared.sys_dict_type.type IS '字典类型编码';
COMMENT ON COLUMN shared.sys_dict_type.is_builtin IS '系统内置字典：页面按固定值使用，不能删除、改编码或停用，字典项只能改显示';
COMMENT ON TABLE shared.log_forward_target IS '日志外发目标：平台目标属于默认租户，可按租户范围外发；租户目标只外发本租户日志';
COMMENT ON COLUMN shared.log_forward_target.kind IS '目标类型：kafka、elasticsearch（含 OpenSearch）、splunk（HEC）、http（NDJSON）';
COMMENT ON COLUMN shared.log_forward_target.log_types IS '外发的日志种类：operation、admin_login、member_login、cron、sms、job、runtime（运行日志只限平台目标）';
COMMENT ON COLUMN shared.log_forward_target.tenant_scope IS '租户范围：own 本租户（租户目标）；platform 只发平台租户；all 全部租户；include 只发指定租户；exclude 全部租户但排除指定租户';
COMMENT ON COLUMN shared.log_forward_target.scope_tenant_ids IS 'include、exclude 时的租户编号列表';
COMMENT ON COLUMN shared.log_forward_target.include_bodies IS '是否带请求参数、响应和变更前后';
COMMENT ON COLUMN shared.log_forward_target.settings IS '连接设置（不含密钥）：地址、topic、索引、认证方式等';
COMMENT ON COLUMN shared.log_forward_target.secret_ciphertext IS '密码、令牌、API Key 的密文，用平台加密主密钥信封加密，绑定租户和目标编号';
COMMENT ON COLUMN shared.log_forward_target.revision IS '外发设置版本：日志种类、租户范围、类型、名称、启停变化时加 1，用于给租户管理员发通知';
COMMENT ON COLUMN shared.log_forward_target.effective_from IS '从这个时间之后的日志开始外发；启用、重新发送时更新';
COMMENT ON COLUMN shared.log_forward_target.last_error IS '最近一次发送失败的原因（翻译编码），与 last_error_params 一起按查看人语言显示';
COMMENT ON COLUMN shared.sms_send_log.finished_at IS '发送有结果（成功、失败或结果未知）的时间；为空表示还在排队或发送中。日志外发按它推进进度';
COMMENT ON TABLE shared.log_forward_cursor IS '日志外发进度：每个目标、日志所属租户、日志种类各一行，记已发到的完成时间和日志编号';
COMMENT ON TABLE shared.sys_log IS '操作日志表';
COMMENT ON COLUMN shared.sys_log.title IS '操作标题的翻译编码，读出时按查看人的语言渲染';
COMMENT ON COLUMN shared.sys_log.text_params IS '标题的参数（模块、操作），与标题编码一起渲染';
COMMENT ON COLUMN shared.sys_log.change_detail IS '变更前后：业务交给本次请求的变更列表（对象类型、编号、动作、改前、改后），请求成功时由操作日志中间件写入；空数组表示没有';
COMMENT ON COLUMN shared.sys_log.target_type IS '操作对象类型：第一条变更的对象类型（如 tenant、role），没有变更时为空';
COMMENT ON COLUMN shared.sys_log.target_ids IS '操作对象编号列表：本次请求变更的全部对象编号，按操作对象查询用；空数组表示没有';
COMMENT ON COLUMN shared.sys_log.trace_id IS '请求的链路编号，与服务器日志对照用';
COMMENT ON COLUMN shared.sys_log.finished_at IS '请求结束、结果写好的时间；为空表示结果待确认。日志外发按它推进进度';
COMMENT ON TABLE shared.sys_login_log IS '登录日志表';
COMMENT ON COLUMN shared.sys_login_log.user_id IS '登录账号 ID：登录时对应到本地账号才写入，否则为 0；弱关系，账号删除后日志保留。“仅本人”数据范围按它过滤，不按会被修改的用户名';
COMMENT ON COLUMN shared.sys_login_log.alert_reason IS '完成登录时识别的异常原因：device 新设备，location 新地点，both 两者，空表示未触发提醒';
COMMENT ON COLUMN shared.sys_login_log.device_hash IS '登录设备标识的哈希（浏览器首次登录时生成的随机标识），只在登录成功时写入，用于识别新设备登录；空表示没有设备标识';
COMMENT ON TABLE shared.monitor_request_bucket IS '租户请求遥测一分钟聚合桶';
COMMENT ON TABLE shared.monitor_alert_rule IS '系统监控告警规则';
COMMENT ON TABLE shared.monitor_alert_incident IS '系统监控告警生命周期事件';
COMMENT ON COLUMN shared.monitor_alert_incident.text_params IS 'summary 的参数：摘要存翻译编码，读出时按查看人的语言渲染';
COMMENT ON TABLE shared.monitor_alert_delivery IS '系统监控告警投递记录';
COMMENT ON COLUMN shared.monitor_alert_rule.bot_ids IS '选了机器人渠道时的告警机器人（alert_bot）编号，都发';
COMMENT ON COLUMN shared.monitor_alert_rule.bot_user_ids IS '选了机器人渠道时另外私信的后台账号编号，发送时账号已停用的不发';
COMMENT ON COLUMN shared.monitor_alert_rule.observed_since IS '观察起点：连续检查从这个时间开始，离线时长和排队时长不早于它算起，避免停机、维护结束后误报';
COMMENT ON COLUMN shared.monitor_alert_delivery.retryable IS '失败后还会不会自动重试：再发也一样会失败的（如接收方要求跳转）为 false，人工重试时恢复为 true';
COMMENT ON COLUMN shared.monitor_alert_delivery.kind IS '通知内容：firing 告警，resolved 恢复';
COMMENT ON COLUMN shared.monitor_alert_delivery.text_params IS 'error 的参数：系统写的原因和失败原因存翻译编码，读出时按查看人的语言渲染';
COMMENT ON TABLE shared.sys_export_task IS '租户异步导出任务及受保护附件引用';
COMMENT ON COLUMN shared.sys_export_task.queued_at IS '开始排队的时间；人工重试时更新，用于计算积压时长';
COMMENT ON COLUMN shared.sys_export_task.text_params IS 'error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染';
COMMENT ON TABLE shared.tenant_member IS '租户业务会员表';
COMMENT ON COLUMN shared.tenant_member.user_id IS '租户内唯一且不可复用的业务用户ID';
COMMENT ON COLUMN shared.tenant_member.real_name IS '会员真实姓名';
COMMENT ON COLUMN shared.tenant_member.birthday IS '会员出生日期';
COMMENT ON COLUMN shared.tenant_member.avatar_attachment_id IS '会员头像附件ID';
COMMENT ON COLUMN shared.tenant_member.anonymized_at IS '删除满保留年数后清除个人数据的时间；为空表示资料完整，本人注销的会员可以用原登录方式恢复';
COMMENT ON COLUMN shared.tenant_member.login_failure_reset_at IS '登录失败计数重置点，由找回密码和管理员重置密码写入；之前各 IP 的密码登录失败不再计入，为空表示从未重置';
COMMENT ON COLUMN shared.tenant_member.password_history IS '之前用过的密码的 bcrypt 哈希（JSON 数组，新的在前），只保留历史密码检查需要的个数';
COMMENT ON COLUMN shared.tenant_member.mfa_secret IS '二次验证（TOTP）密钥密文，用平台加密主密钥信封加密并绑定租户和会员；NULL 表示没有密钥';
COMMENT ON COLUMN shared.tenant_member.mfa_required IS '此账号需要绑定二次验证，独立于租户策略';
COMMENT ON COLUMN shared.tenant_member.locked_until IS '手动锁定截止时间';
COMMENT ON COLUMN shared.tenant_member.valid_from IS '账号生效时间';
COMMENT ON COLUMN shared.tenant_member.valid_until IS '账号失效时间';
COMMENT ON COLUMN shared.tenant_member.must_change_password IS '管理员设置的密码需要本人修改';
COMMENT ON COLUMN shared.tenant_member.password_change_request_id IS '下次登录改密要求编号，0 表示无要求';
COMMENT ON COLUMN shared.tenant_member.password_changed_at IS '本地密码最后设置时间';
COMMENT ON COLUMN shared.tenant_member.released_at IS '删除满 30 天后释放账号名、联系电话和登录方式的时间（每日任务写入）；释放后这几项不再占用，可以给新会员用，记录里仍保留原值，本人登录不能再恢复，回收站恢复时原值没被别人占用才能恢复。为空表示未删除或还在 30 天冷静期内';
COMMENT ON COLUMN shared.tenant_member.mfa_enabled_at IS '二次验证开启时间；NULL 表示未开启（有密钥时为待确认的绑定）';
COMMENT ON COLUMN shared.tenant_member.mfa_last_used_step IS '最近一次被接受的 TOTP 时间步，同一时间步及更早的动态码不能再用（防重放）';
COMMENT ON COLUMN shared.tenant_member.mfa_recovery_codes IS '尚未使用的二次验证恢复码的带密钥哈希（JSON 数组），用过即删除，不保存明文';
COMMENT ON INDEX shared.uk_tenant_member_username IS '账号名在租户内唯一，删除不满 30 天的会员也占用（冷静期内可以恢复）；删除满 30 天释放（released_at 不为空）后不再占用，原账号名可以重新注册';
COMMENT ON INDEX shared.uk_tenant_member_phone IS '联系电话在租户内唯一，删除不满 30 天的会员也占用；删除满 30 天释放（released_at 不为空）后不再占用';
COMMENT ON TABLE shared.tenant_member_level IS '租户会员等级表';
COMMENT ON TABLE shared.tenant_member_login_log IS '租户会员登录日志表';
COMMENT ON COLUMN shared.tenant_member_login_log.location IS '按登录 IP 解析的归属地（国家、省、市），内网地址为“内网”，解析不到时为空';
COMMENT ON COLUMN shared.tenant_member_login_log.alert_reason IS '完成登录时识别的异常原因：device 新设备，location 新地点，both 两者，空表示未触发提醒';
COMMENT ON COLUMN shared.tenant_member_login_log.device_hash IS '登录设备标识的哈希（浏览器首次登录时生成的随机标识），只在登录成功时写入，用于识别新设备登录；空表示没有设备标识';
COMMENT ON TABLE shared.tenant_member_points_log IS '租户会员积分流水表';
COMMENT ON COLUMN shared.tenant_member_points_log.request_id IS '管理员积分调整的租户级幂等标识，系统积分事件无需填写';
COMMENT ON TABLE shared.tenant_member_group IS '租户会员分组表';
COMMENT ON TABLE shared.tenant_member_menu IS '租户会员中心菜单表';
COMMENT ON TABLE shared.tenant_member_group_menu IS '租户会员分组菜单关系表';
COMMENT ON TABLE shared.tenant_member_balance_log IS '租户会员资金流水表';
COMMENT ON TABLE shared.tenant_member_checkin IS '租户会员每日签到记录表';
COMMENT ON TABLE shared.tenant_member_notice IS '租户会员通知表';
COMMENT ON COLUMN shared.tenant_member_notice.text_params IS '系统消息（source_kind 为 system）标题和正文共用的参数：这类消息的 title、content 存翻译编码，读出时按查看人的语言渲染；商家发布的通知是用户填写的内容，不用这一列';
COMMENT ON COLUMN shared.tenant_member_notice.source_kind IS '消息来源：announcement 是商家发布的通知（用户填写的内容），system 是系统写的安全提醒等（title、content 存翻译编码）';
COMMENT ON TABLE shared.tenant_member_notice_recipient IS '租户会员通知收件人表';
COMMENT ON TABLE shared.sms_template IS '租户短信模板表';
COMMENT ON TABLE shared.sms_send_log IS '租户短信发送日志表';
COMMENT ON COLUMN shared.sms_send_log.text_params IS 'error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染';
-- 平台租户 default 的分区：由 tenant_partitions.sql 的函数建在 default 自己的 schema 里，下面的种子数据经父表写进这些分区。
SELECT public.vogo_create_tenant_partitions('default');
-- seed: shared.admin_dept
INSERT INTO shared.admin_dept (id, tenant_id, pid, level, tree_path, name, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', 0, 1, '0/', 'dept.seed.headquarters', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', 1, 2, '0/1/', 'dept.seed.technology', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', 1, 2, '0/1/', 'dept.seed.marketing', 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.sys_dict_type
-- 平台内置字典对所有租户可见，租户建立同编码字典即可覆盖；内置字典的名称、备注和标签存翻译编码（dict.seed.*），接口按请求语言返回。
INSERT INTO shared.sys_dict_type (id, tenant_id, name, type, status, remark, is_builtin, created_at, updated_at)
VALUES
  (1, 'default', 'dict.seed.types.sys_user_gender', 'sys_user_gender', 1, 'dict.seed.builtin_remark', TRUE, NOW(), NOW()),
  (2, 'default', 'dict.seed.types.sys_common_status', 'sys_common_status', 1, 'dict.seed.builtin_remark', TRUE, NOW(), NOW());
-- seed: shared.sys_dict_data
INSERT INTO shared.sys_dict_data (id, tenant_id, dict_type, label, value, list_class, is_default, status, sort, created_at, updated_at)
VALUES
  (11, 'default', 'sys_user_gender', 'dict.seed.user_gender.unknown', '0', 'default', false, 1, 1, NOW(), NOW()),
  (12, 'default', 'sys_user_gender', 'dict.seed.user_gender.male', '1', 'blue', true, 1, 2, NOW(), NOW()),
  (13, 'default', 'sys_user_gender', 'dict.seed.user_gender.female', '2', 'magenta', false, 1, 3, NOW(), NOW()),
  (21, 'default', 'sys_common_status', 'dict.seed.common_status.enabled', '1', 'green', true, 1, 1, NOW(), NOW()),
  (22, 'default', 'sys_common_status', 'dict.seed.common_status.disabled', '2', 'default', false, 1, 2, NOW(), NOW());
-- seed: shared.sys_config
INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (120078, 'default', 'basic', '官网模板', 'site.template', 'clean', 'string', 1, 2, '官网使用的模板：clean / gradient / midnight', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120079, 'default', 'site', '官网首页 SEO', 'site.seo', '{"seoTitle":"Vogo SaaS 平台","seoKeywords":"","seoDescription":"Vogo 是面向多租户业务的 SaaS 运营底座，提供租户、会员、官网内容、任务与监控能力。"}', 'json', 1, 0, '官网设置保存，系统配置页不显示', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120080, 'default', 'site', '官网首页板块 hero', 'site.section.hero', '{"title":"一套系统，交付每一个租户","subtitle":"租户隔离、会员、内容与运维一体化的 SaaS 底座。开箱即用，按套餐授权给每个租户。","content":"","image":"/site/console.webp","linkUrl":"","extra":{"primaryAction":{"text":"免费试用","url":"/member"},"secondaryAction":{"text":"查看文档","url":"/docs"},"highlights":["数据库行级隔离","LDAP / SAML 企业登录","支持私有化部署"]},"status":1}', 'json', 1, 0, '官网设置保存，系统配置页不显示', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120081, 'default', 'site', '官网首页板块 features', 'site.section.features', '{"title":"平台核心能力","subtitle":"从租户开通到日常运营，一个后台全部完成","content":"","image":"","linkUrl":"","extra":{"items":[{"icon":"layers","title":"多租户与套餐","description":"每个租户独立的数据边界，套餐决定可用功能。","points":["租户开通与到期提醒","套餐授权与订阅订单","租户备份与恢复"]},{"icon":"users","title":"统一会员体系","description":"前台会员按租户隔离，与后台账号相互独立。","points":["密码、短信、扫码与第三方登录","等级、分组、积分与签到","资金流水与会员通知"]},{"icon":"shield","title":"企业身份与安全","description":"接入企业已有的账号体系，访问全程可控、可查。","points":["LDAP、SAML 与飞书、钉钉、企业微信登录","登录策略、二次验证与 IP 名单","操作审计与登录日志"]},{"icon":"file-text","title":"官网与内容","description":"平台与每个租户都能维护自己的官网和文档。","points":["文章发布与官网模板","Markdown 文档","每个租户独立官网"]},{"icon":"bell","title":"审批与通知","description":"流程审批与通知集中处理，消息按渠道送达。","points":["审批流程定义与办理","站内通知与公告","邮件、短信等外发渠道"]},{"icon":"cpu","title":"任务与 Agent","description":"独立部署的 Agent 主动连接平台领取任务。","points":["远程 Agent 安全接入","定时调度与失败重试","执行日志与告警"]},{"icon":"activity","title":"监控与告警","description":"请求、主机与告警集中查看，异常及时通知。","points":["服务监控与请求分析","慢接口与错误率排行","告警规则与事件处理"]},{"icon":"globe","title":"开放 API","description":"把接口开放给自有应用和外部开发者。","points":["应用授权与访问令牌","在线接口文档","调用日志与用量"]}]},"status":1}', 'json', 1, 0, '官网设置保存，系统配置页不显示', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120082, 'default', 'site', '官网首页板块 showcase', 'site.section.showcase', '{"title":"核心场景","subtitle":"","content":"","image":"","linkUrl":"","extra":{"items":[{"kicker":"租户与套餐","title":"所有租户，一张表管到底","description":"域名、套餐、到期时间和联系人集中管理，开通、续费和停用都在同一处完成。","image":"/site/tenants.webp","points":[{"title":"套餐决定可用功能","text":"菜单和接口按套餐授权，用户数与存储可设上限"},{"title":"数据库行级隔离","text":"由数据库按租户过滤数据，不只靠业务代码"}]},{"kicker":"任务中心","title":"任务交给 Agent，结果尽在掌握","description":"独立部署的 Agent 主动连接平台领取任务，失败自动重试并触发告警。","image":"/site/tasks.webp","points":[{"title":"证书双向认证","text":"每个 Agent 独立身份，按运行环境隔离"},{"title":"失败即告警","text":"邮件、飞书、钉钉、企业微信等多渠道通知"}],"link":{"text":"了解任务中心","url":"/docs"}},{"kicker":"会员运营","title":"会员从注册到留存，都在一处","description":"每个租户管理自己的会员，登录方式、等级分组和积分余额都可以单独设置。","image":"/site/members.webp","points":[{"title":"多种登录方式","text":"密码、短信、扫码与第三方账号"},{"title":"积分与资金有据可查","text":"每一次变动都留下流水记录"}]},{"kicker":"租户官网","title":"每个租户，都有自己的官网","description":"平台与租户共用同一套内容后台，各自选择模板、品牌色和域名。","image":"/site/websites.webp","points":[{"title":"三套模板随时切换","text":"切换模板不影响已填写的内容"},{"title":"内容自己维护","text":"首页板块、文章和文档都在后台编辑"}]}]},"status":1}', 'json', 1, 0, '官网设置保存，系统配置页不显示', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120083, 'default', 'site', '官网首页板块 cta', 'site.section.cta', '{"title":"准备好交付你的第一个租户了吗？","subtitle":"后台、官网与 API 由同一个服务提供，部署简单。","content":"","image":"","linkUrl":"","extra":{"primaryAction":{"text":"开始使用","url":"/member"},"secondaryAction":{"text":"阅读文档","url":"/docs"}},"status":1}', 'json', 1, 0, '官网设置保存，系统配置页不显示', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120084, 'default', 'site', '官网首页板块 footer', 'site.section.footer', '{"title":"","subtitle":"","content":"面向多租户业务的 SaaS 运营底座。","image":"","linkUrl":"","extra":{"columns":[{"title":"产品","links":[{"text":"首页","url":"/"},{"text":"后台登录","url":"/admin/"}]},{"title":"资源","links":[{"text":"文档","url":"/docs"},{"text":"最新动态","url":"/news"}]}]},"status":1}', 'json', 1, 0, '官网设置保存，系统配置页不显示', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.agent_runtime_environment
INSERT INTO shared.agent_runtime_environment (id, tenant_id, code, name, description, is_default, status, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1500001, 'default', 'default', 'Default Runtime', 'Default Agent runtime environment', TRUE, 'enabled', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.agent_configuration
INSERT INTO shared.agent_configuration (id, tenant_id, runtime_environment_id, agent_type, route_strategy, block_strategy, max_concurrency, settings, revision, status, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1500101, 'default', 1500001, 'task', 'round_robin', 'serial', 100, '{"diagnosticIntervalSeconds":30,"diagnosticRetentionDays":30}'::jsonb, 1, 'enabled', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.admin_menu
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (100, 'default', 0, 1, '0/', 'Dashboard', 'menu.seed.Dashboard', '/dashboard', '', 'lucide:layout-dashboard', 1, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (101, 'default', 100, 2, '0/100/', 'Analytics', 'menu.seed.Analytics', '/analytics', '#/views/dashboard/analytics/index.vue', 'lucide:area-chart', 2, '', '', FALSE, TRUE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (150, 'default', 0, 1, '0/', 'Organization', 'menu.seed.Organization', '/organization', '', 'lucide:contact-round', 1, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (200, 'default', 0, 1, '0/', 'System', 'menu.seed.System', '/system', '', 'lucide:settings', 1, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (201, 'default', 150, 2, '0/150/', 'UserManagement', 'menu.seed.UserManagement', '/system/user', '#/views/system/user/index.vue', 'lucide:users', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (202, 'default', 200, 2, '0/200/', 'RoleManagement', 'menu.seed.RoleManagement', '/system/role', '#/views/system/role/index.vue', 'lucide:shield', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (203, 'default', 200, 2, '0/200/', 'MenuManagement', 'menu.seed.MenuManagement', '/system/menu', '#/views/system/menu/index.vue', 'lucide:list-tree', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (204, 'default', 150, 2, '0/150/', 'DeptManagement', 'menu.seed.DeptManagement', '/system/dept', '#/views/system/dept/index.vue', 'lucide:building-2', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (205, 'default', 150, 2, '0/150/', 'PostManagement', 'menu.seed.PostManagement', '/system/post', '#/views/system/post/index.vue', 'lucide:briefcase', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (206, 'default', 200, 2, '0/200/', 'DictManagement', 'menu.seed.DictManagement', '/system/dict', '#/views/system/dict/index.vue', 'lucide:book-open', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (207, 'default', 200, 2, '0/200/', 'ConfigManagement', 'menu.seed.ConfigManagement', '/system/config', '#/views/system/config/index.vue', 'lucide:sliders-horizontal', 2, '', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (208, 'default', 200, 2, '0/200/', 'AttachmentManagement', 'menu.seed.AttachmentManagement', '/system/attachment', '#/views/system/attachment/index.vue', 'lucide:paperclip', 2, '', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (209, 'default', 200, 2, '0/200/', 'CronManagement', 'menu.seed.CronManagement', '/system/cron', '#/views/system/cron/index.vue', 'lucide:clock', 2, '', '', FALSE, FALSE, 1, 12, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (210, 'default', 1900, 2, '0/1900/', 'NoticeManagement', 'menu.seed.NoticeManagement', '/notification-center/publish', '#/views/notification-center/publish.vue', 'lucide:bell', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (213, 'default', 200, 2, '0/200/', 'ExportTaskManagement', 'menu.seed.ExportTaskManagement', '/system/export-task', '#/views/system/export-task/index.vue', 'lucide:download', 2, '', '', FALSE, FALSE, 1, 17, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (215, 'default', 200, 2, '0/200/', 'StorageConfigManagement', 'menu.seed.StorageConfigManagement', '/system/storage-config', '#/views/system/storage-config/index.vue', 'lucide:hard-drive', 2, '', '', FALSE, FALSE, 1, 19, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (216, 'default', 200, 2, '0/200/', 'MySubscription', 'menu.seed.MySubscription', '/system/subscription', '#/views/system/subscription/index.vue', 'lucide:badge-check', 2, '', '', FALSE, FALSE, 1, 20, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (217, 'default', 200, 2, '0/200/', 'TenantDataExport', 'menu.seed.TenantDataExport', '/system/data-export', '#/views/system/data-export/index.vue', 'lucide:database-backup', 2, '', '', FALSE, FALSE, 1, 21, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (214, 'default', 200, 2, '0/200/', 'QueueManagement', 'menu.seed.QueueManagement', '/system/queue', '#/views/system/queue/index.vue', 'lucide:list-restart', 2, '', '', FALSE, FALSE, 1, 18, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1400, 'default', 0, 1, '0/', 'JobCenter', 'menu.seed.JobCenter', '/task-center', '', 'lucide:workflow', 1, '', '/task-center/overview', FALSE, FALSE, 1, 14, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1401, 'default', 1400, 2, '0/1400/', 'JobCenterOverview', 'menu.seed.JobCenterOverview', '/task-center/overview', '#/views/task-center/overview/index.vue', 'lucide:gauge', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1402, 'default', 1400, 2, '0/1400/', 'JobCenterJobs', 'menu.seed.JobCenterJobs', '/task-center/jobs', '#/views/task-center/jobs/index.vue', 'lucide:list-checks', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1403, 'default', 1400, 2, '0/1400/', 'JobCenterConfiguration', 'menu.seed.JobCenterConfiguration', '/task-center/configuration', '#/views/task-center/configuration/index.vue', 'lucide:settings-2', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1404, 'default', 1400, 2, '0/1400/', 'JobCenterExecutions', 'menu.seed.JobCenterExecutions', '/task-center/executions', '#/views/task-center/executions/index.vue', 'lucide:scroll-text', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1405, 'default', 1400, 2, '0/1400/', 'JobCenterAlerts', 'menu.seed.JobCenterAlerts', '/task-center/alerts', '#/views/task-center/alerts/index.vue', 'lucide:bell-ring', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1500, 'default', 0, 1, '0/', 'AgentManager', 'menu.seed.AgentManager', '/agent-manager', '', 'lucide:network', 1, '', '/agent-manager/environments', FALSE, FALSE, 1, 12, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1501, 'default', 1500, 2, '0/1500/', 'AgentRuntimeEnvironments', 'menu.seed.AgentRuntimeEnvironments', '/agent-manager/environments', '#/views/agent-manager/environments/index.vue', 'lucide:boxes', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1502, 'default', 1500, 2, '0/1500/', 'AgentNodes', 'menu.seed.AgentNodes', '/agent-manager/nodes', '#/views/agent-manager/nodes/index.vue', 'lucide:monitor-dot', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1503, 'default', 1500, 2, '0/1500/', 'AgentConfiguration', 'menu.seed.AgentConfiguration', '/agent-manager/configuration', '#/views/agent-manager/configuration/index.vue', 'lucide:sliders-horizontal', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1504, 'default', 1500, 2, '0/1500/', 'AgentDiagnostics', 'menu.seed.AgentDiagnostics', '/agent-manager/diagnostics', '#/views/agent-manager/diagnostics/index.vue', 'lucide:activity', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1601, 'default', 1906, 3, '0/1900/1906/', 'SmsTemplate', 'menu.seed.SmsTemplate', '/notification-center/templates/sms', '#/views/notification-center/sms-template.vue', 'lucide:file-text', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1603, 'default', 1907, 3, '0/1900/1907/', 'SmsLog', 'menu.seed.SmsLog', '/notification-center/deliveries/sms', '#/views/notification-center/sms-log.vue', 'lucide:history', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2400, 'default', 0, 1, '0/', 'ServerCenter', 'menu.seed.ServerCenter', '/server-center', '', 'lucide:server', 1, '', '', FALSE, FALSE, 1, 11, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2500, 'default', 0, 1, '0/', 'SecurityCenter', 'menu.seed.SecurityCenter', '/security', '', 'lucide:shield-check', 1, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2501, 'default', 2500, 2, '0/2500/', 'LoginAlerts', 'menu.seed.LoginAlerts', '/security/login-alerts', '#/views/security/login-alerts/index.vue', 'lucide:shield-alert', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2502, 'default', 2500, 2, '0/2500/', 'LoginPolicy', 'menu.seed.LoginPolicy', '/security/login-policy', '#/views/security/login-policy/index.vue', 'lucide:key-round', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2503, 'default', 2500, 2, '0/2500/', 'IpAccess', 'menu.seed.IpAccess', '/security/ip-access', '#/views/security/ip-access/index.vue', 'lucide:list-filter', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2504, 'default', 2500, 2, '0/2500/', 'NetworkSecurity', 'menu.seed.NetworkSecurity', '/security/network', '#/views/security/network/index.vue', 'lucide:shield-ellipsis', 2, '', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (25010, 'default', 2501, 3, '0/2500/2501/', 'AdminLoginAlerts', 'menu.seed.AdminLoginAlerts', '', '', '', 3, 'security:admin-alert:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (25011, 'default', 2501, 3, '0/2500/2501/', 'MemberLoginAlerts', 'menu.seed.MemberLoginAlerts', '', '', '', 3, 'security:member-alert:list', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (25020, 'default', 2502, 3, '0/2500/2502/', 'LoginPolicyView', 'menu.seed.LoginPolicyView', '', '', '', 3, 'security:login-policy:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (25021, 'default', 2502, 3, '0/2500/2502/', 'LoginPolicyEdit', 'menu.seed.LoginPolicyEdit', '', '', '', 3, 'security:login-policy:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (25030, 'default', 2503, 3, '0/2500/2503/', 'IpAllowlistView', 'menu.seed.IpAllowlistView', '', '', '', 3, 'security:ip-allowlist:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (25031, 'default', 2503, 3, '0/2500/2503/', 'IpAllowlistEdit', 'menu.seed.IpAllowlistEdit', '', '', '', 3, 'security:ip-allowlist:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (25032, 'default', 2503, 3, '0/2500/2503/', 'IpBlocklistView', 'menu.seed.IpBlocklistView', '', '', '', 3, 'platform:ip-blocklist:list', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (25033, 'default', 2503, 3, '0/2500/2503/', 'IpBlocklistEdit', 'menu.seed.IpBlocklistEdit', '', '', '', 3, 'platform:ip-blocklist:edit', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (25040, 'default', 2504, 3, '0/2500/2504/', 'NetworkSecurityView', 'menu.seed.NetworkSecurityView', '', '', '', 3, 'platform:network-security:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (25041, 'default', 2504, 3, '0/2500/2504/', 'NetworkSecurityEdit', 'menu.seed.NetworkSecurityEdit', '', '', '', 3, 'platform:network-security:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (300, 'default', 0, 1, '0/', 'Monitor', 'menu.seed.Monitor', '/monitor', '', 'lucide:activity', 1, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (301, 'default', 2500, 2, '0/2500/', 'OnlineUser', 'menu.seed.OnlineUser', '/security/online', '#/views/security/online/index.vue', 'lucide:users', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (302, 'default', 300, 2, '0/300/', 'ServerMonitor', 'menu.seed.ServerMonitor', '/monitor/server', '#/views/monitor/server/index.vue', 'lucide:server', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (303, 'default', 2500, 2, '0/2500/', 'OperLogManagement', 'menu.seed.OperLogManagement', '/security/oper-log', '#/views/security/oper-log/index.vue', 'lucide:file-text', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (304, 'default', 2500, 2, '0/2500/', 'LoginLogManagement', 'menu.seed.LoginLogManagement', '/security/login-log', '#/views/security/login-log/index.vue', 'lucide:log-in', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (305, 'default', 300, 2, '0/300/', 'MonitorOverview', 'menu.seed.MonitorOverview', '/monitor/overview', '#/views/monitor/overview/index.vue', 'lucide:gauge', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (306, 'default', 300, 2, '0/300/', 'MonitorRequest', 'menu.seed.MonitorRequest', '/monitor/request', '#/views/monitor/request/index.vue', 'lucide:chart-no-axes-combined', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (307, 'default', 300, 2, '0/300/', 'MonitorAlertRule', 'menu.seed.MonitorAlertRule', '/monitor/alert-rule', '#/views/monitor/alert-rule/index.vue', 'lucide:bell-ring', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (308, 'default', 300, 2, '0/300/', 'MonitorAlertIncident', 'menu.seed.MonitorAlertIncident', '/monitor/alert-incident', '#/views/monitor/alert-incident/index.vue', 'lucide:triangle-alert', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (309, 'default', 200, 2, '0/200/', 'LogForward', 'menu.seed.LogForward', '/system/log-forward', '#/views/system/log-forward/index.vue', 'lucide:send', 2, '', '', FALSE, FALSE, 1, 13, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (310, 'default', 2400, 2, '0/2400/', 'ServerProfiling', 'menu.seed.ServerProfiling', '/server-center/profiling', '#/views/server-center/profiling/index.vue', 'lucide:flame', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (400, 'default', 0, 1, '0/', 'Tenant', 'menu.seed.Tenant', '/tenant', '', 'lucide:building-2', 1, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (402, 'default', 400, 2, '0/400/', 'TenantList', 'menu.seed.TenantList', '/tenant/list', '#/views/tenant/list/index.vue', 'lucide:list', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (401, 'default', 400, 2, '0/400/', 'TenantPackage', 'menu.seed.TenantPackage', '/tenant/package', '#/views/tenant/package/index.vue', 'lucide:package', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (405, 'default', 400, 2, '0/400/', 'TenantCommerce', 'menu.seed.TenantCommerce', '/tenant/commerce', '#/views/tenant/commerce/index.vue', 'lucide:credit-card', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (407, 'default', 400, 2, '0/400/', 'TenantPaymentConfig', 'menu.seed.TenantPaymentConfig', '/tenant/payment-config', '#/views/tenant/payment-config/index.vue', 'lucide:settings-2', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2301, 'default', 400, 2, '0/400/', 'PlatformMemberOAuthApps', 'menu.seed.PlatformMemberOAuthApps', '/tenant/login-apps', '#/views/member/auth/index.vue', 'lucide:key-round', 2, 'platform:member-oauth-app:list', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (406, 'default', 400, 2, '0/400/', 'TenantBackup', 'menu.seed.TenantBackup', '/tenant/backup', '#/views/tenant/backup/index.vue', 'lucide:archive-restore', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (500, 'default', 0, 1, '0/', 'DevTools', 'menu.seed.DevTools', '/dev', '', 'lucide:code', 1, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (501, 'default', 500, 2, '0/500/', 'CodeGenerator', 'menu.seed.CodeGenerator', '/dev/gen', '#/views/dev/gen/index.vue', 'lucide:file-code', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (502, 'default', 500, 2, '0/500/', 'GenConfig', 'menu.seed.GenConfig', '/dev/gen/config/:id', '#/views/dev/gen/visual.vue', '', 2, '', '', TRUE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (600, 'default', 0, 1, '0/', 'Member', 'menu.seed.Member', '/member', '', 'lucide:users-round', 1, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (601, 'default', 600, 2, '0/600/', 'TenantMemberList', 'menu.seed.TenantMemberList', '/member/list', '#/views/member/list/index.vue', 'lucide:user-round', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (602, 'default', 600, 2, '0/600/', 'TenantMemberLevel', 'menu.seed.TenantMemberLevel', '/member/level', '#/views/member/level/index.vue', 'lucide:badge', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (605, 'default', 600, 2, '0/600/', 'TenantMemberGroup', 'menu.seed.TenantMemberGroup', '/member/group', '#/views/member/group/index.vue', 'lucide:users-round', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (603, 'default', 600, 2, '0/600/', 'TenantMemberPointsLog', 'menu.seed.TenantMemberPointsLog', '/member/points-log', '#/views/member/points-log/index.vue', 'lucide:coins', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (606, 'default', 600, 2, '0/600/', 'TenantMemberBalanceLog', 'menu.seed.TenantMemberBalanceLog', '/member/balance-log', '#/views/member/balance-log/index.vue', 'lucide:wallet-cards', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (607, 'default', 600, 2, '0/600/', 'TenantMemberCheckin', 'menu.seed.TenantMemberCheckin', '/member/checkin', '#/views/member/checkin/index.vue', 'lucide:calendar-check', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (608, 'default', 600, 2, '0/600/', 'TenantMemberNotice', 'menu.seed.TenantMemberNotice', '/member/notice', '#/views/member/notice/index.vue', 'lucide:mail', 2, '', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (609, 'default', 600, 2, '0/600/', 'TenantMemberMenu', 'menu.seed.TenantMemberMenu', '/member/menu', '#/views/member/menu/index.vue', 'lucide:panel-top', 2, '', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2300, 'default', 600, 2, '0/600/', 'MemberAuth', 'menu.seed.MemberAuth', '/member/auth', '#/views/member/auth/index.vue', 'lucide:shield-check', 2, '', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (604, 'default', 600, 2, '0/600/', 'TenantMemberLoginLog', 'menu.seed.TenantMemberLoginLog', '/member/login-log', '#/views/member/login-log/index.vue', 'lucide:log-in', 2, '', '', FALSE, FALSE, 1, 10, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (700, 'default', 0, 1, '0/', 'Content', 'menu.seed.Content', '/cms', '', 'lucide:newspaper', 1, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (702, 'default', 700, 2, '0/700/', 'CmsArticle', 'menu.seed.CmsArticle', '/cms/article', '#/views/cms/article/index.vue', 'lucide:file-text', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (704, 'default', 700, 2, '0/700/', 'CmsDocument', 'menu.seed.CmsDocument', '/cms/docs', '#/views/cms/docs/index.vue', 'lucide:notebook-text', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (706, 'default', 700, 2, '0/700/', 'CmsSite', 'menu.seed.CmsSite', '/cms/site', '#/views/cms/site/index.vue', 'lucide:globe', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1011, 'default', 101, 3, '0/100/101/', 'DashboardStatsView', 'menu.seed.DashboardStatsView', '', '', '', 3, 'dashboard:stats:view', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2010, 'default', 201, 3, '0/150/201/', 'UserList', 'menu.seed.UserList', '', '', '', 3, 'system:user:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2011, 'default', 201, 3, '0/150/201/', 'UserAdd', 'menu.seed.UserAdd', '', '', '', 3, 'system:user:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2012, 'default', 201, 3, '0/150/201/', 'UserEdit', 'menu.seed.UserEdit', '', '', '', 3, 'system:user:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2013, 'default', 201, 3, '0/150/201/', 'UserDelete', 'menu.seed.UserDelete', '', '', '', 3, 'system:user:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2014, 'default', 201, 3, '0/150/201/', 'UserResetPwd', 'menu.seed.UserResetPwd', '', '', '', 3, 'system:user:resetPwd', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2015, 'default', 201, 3, '0/150/201/', 'UserImport', 'menu.seed.UserImport', '', '', '', 3, 'system:user:import', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2016, 'default', 201, 3, '0/150/201/', 'UserExport', 'menu.seed.UserExport', '', '', '', 3, 'system:user:export', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2017, 'default', 201, 3, '0/150/201/', 'UserUnlock', 'menu.seed.UserUnlock', '', '', '', 3, 'system:user:unlock', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2018, 'default', 201, 3, '0/150/201/', 'UserLock', 'menu.seed.UserLock', '', '', '', 3, 'system:user:lock', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2019, 'default', 201, 3, '0/150/201/', 'UserResetMfa', 'menu.seed.UserResetMfa', '', '', '', 3, 'system:user:resetMfa', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (20110, 'default', 201, 3, '0/150/201/', 'UserForcePasswordChange', 'menu.seed.UserForcePasswordChange', '', '', '', 3, 'system:user:forcePasswordChange', '', FALSE, FALSE, 1, 10, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (20111, 'default', 201, 3, '0/150/201/', 'UserSecurity', 'menu.seed.UserSecurity', '', '', '', 3, 'system:user:security', '', FALSE, FALSE, 1, 11, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (20112, 'default', 201, 3, '0/150/201/', 'UserPolicy', 'menu.seed.UserPolicy', '', '', '', 3, 'system:user:policy', '', FALSE, FALSE, 1, 12, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (20113, 'default', 201, 3, '0/150/201/', 'UserDelivery', 'menu.seed.UserDelivery', '', '', '', 3, 'system:user:delivery', '', FALSE, FALSE, 1, 13, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (20114, 'default', 201, 3, '0/150/201/', 'UserDevice', 'menu.seed.UserDevice', '', '', '', 3, 'system:user:device', '', FALSE, FALSE, 1, 14, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2020, 'default', 202, 3, '0/200/202/', 'RoleList', 'menu.seed.RoleList', '', '', '', 3, 'system:role:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2021, 'default', 202, 3, '0/200/202/', 'RoleAdd', 'menu.seed.RoleAdd', '', '', '', 3, 'system:role:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2022, 'default', 202, 3, '0/200/202/', 'RoleEdit', 'menu.seed.RoleEdit', '', '', '', 3, 'system:role:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2023, 'default', 202, 3, '0/200/202/', 'RoleDelete', 'menu.seed.RoleDelete', '', '', '', 3, 'system:role:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2030, 'default', 203, 3, '0/200/203/', 'MenuList', 'menu.seed.MenuList', '', '', '', 3, 'system:menu:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2031, 'default', 203, 3, '0/200/203/', 'MenuAdd', 'menu.seed.MenuAdd', '', '', '', 3, 'system:menu:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2032, 'default', 203, 3, '0/200/203/', 'MenuEdit', 'menu.seed.MenuEdit', '', '', '', 3, 'system:menu:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2033, 'default', 203, 3, '0/200/203/', 'MenuDelete', 'menu.seed.MenuDelete', '', '', '', 3, 'system:menu:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2040, 'default', 204, 3, '0/150/204/', 'DeptList', 'menu.seed.DeptList', '', '', '', 3, 'system:dept:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2041, 'default', 204, 3, '0/150/204/', 'DeptAdd', 'menu.seed.DeptAdd', '', '', '', 3, 'system:dept:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2042, 'default', 204, 3, '0/150/204/', 'DeptEdit', 'menu.seed.DeptEdit', '', '', '', 3, 'system:dept:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2043, 'default', 204, 3, '0/150/204/', 'DeptDelete', 'menu.seed.DeptDelete', '', '', '', 3, 'system:dept:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2050, 'default', 205, 3, '0/150/205/', 'PostList', 'menu.seed.PostList', '', '', '', 3, 'system:post:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2051, 'default', 205, 3, '0/150/205/', 'PostAdd', 'menu.seed.PostAdd', '', '', '', 3, 'system:post:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2052, 'default', 205, 3, '0/150/205/', 'PostEdit', 'menu.seed.PostEdit', '', '', '', 3, 'system:post:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2053, 'default', 205, 3, '0/150/205/', 'PostDelete', 'menu.seed.PostDelete', '', '', '', 3, 'system:post:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2060, 'default', 206, 3, '0/200/206/', 'DictTypeList', 'menu.seed.DictTypeList', '', '', '', 3, 'system:dict-type:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2061, 'default', 206, 3, '0/200/206/', 'DictTypeAdd', 'menu.seed.DictTypeAdd', '', '', '', 3, 'system:dict-type:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2062, 'default', 206, 3, '0/200/206/', 'DictTypeEdit', 'menu.seed.DictTypeEdit', '', '', '', 3, 'system:dict-type:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2063, 'default', 206, 3, '0/200/206/', 'DictTypeDelete', 'menu.seed.DictTypeDelete', '', '', '', 3, 'system:dict-type:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2065, 'default', 206, 3, '0/200/206/', 'DictDataAdd', 'menu.seed.DictDataAdd', '', '', '', 3, 'system:dict-data:add', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2066, 'default', 206, 3, '0/200/206/', 'DictDataEdit', 'menu.seed.DictDataEdit', '', '', '', 3, 'system:dict-data:edit', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2067, 'default', 206, 3, '0/200/206/', 'DictDataDelete', 'menu.seed.DictDataDelete', '', '', '', 3, 'system:dict-data:delete', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2069, 'default', 206, 3, '0/200/206/', 'DictDataList', 'menu.seed.DictDataList', '', '', '', 3, 'system:dict-data:list', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (20601, 'default', 206, 3, '0/200/206/', 'DictTypeImport', 'menu.seed.DictTypeImport', '', '', '', 3, 'system:dict-type:import', '', FALSE, FALSE, 1, 10, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (20602, 'default', 206, 3, '0/200/206/', 'DictTypeExport', 'menu.seed.DictTypeExport', '', '', '', 3, 'system:dict-type:export', '', FALSE, FALSE, 1, 11, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2070, 'default', 207, 3, '0/200/207/', 'ConfigList', 'menu.seed.ConfigList', '', '', '', 3, 'system:config:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2072, 'default', 207, 3, '0/200/207/', 'ConfigEdit', 'menu.seed.ConfigEdit', '', '', '', 3, 'system:config:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2080, 'default', 208, 3, '0/200/208/', 'AttachmentList', 'menu.seed.AttachmentList', '', '', '', 3, 'system:attachment:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2081, 'default', 208, 3, '0/200/208/', 'AttachmentUpload', 'menu.seed.AttachmentUpload', '', '', '', 3, 'system:attachment:upload', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2082, 'default', 208, 3, '0/200/208/', 'AttachmentDelete', 'menu.seed.AttachmentDelete', '', '', '', 3, 'system:attachment:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2083, 'default', 208, 3, '0/200/208/', 'AttachmentRename', 'menu.seed.AttachmentRename', '', '', '', 3, 'system:attachment:rename', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2090, 'default', 209, 3, '0/200/209/', 'CronList', 'menu.seed.CronList', '', '', '', 3, 'system:cron:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2091, 'default', 209, 3, '0/200/209/', 'CronAdd', 'menu.seed.CronAdd', '', '', '', 3, 'system:cron:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2092, 'default', 209, 3, '0/200/209/', 'CronEdit', 'menu.seed.CronEdit', '', '', '', 3, 'system:cron:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2093, 'default', 209, 3, '0/200/209/', 'CronDelete', 'menu.seed.CronDelete', '', '', '', 3, 'system:cron:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2095, 'default', 209, 3, '0/200/209/', 'CronRun', 'menu.seed.CronRun', '', '', '', 3, 'system:cron:run', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2096, 'default', 209, 3, '0/200/209/', 'CronLogList', 'menu.seed.CronLogList', '', '', '', 3, 'system:cron:log-list', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2097, 'default', 209, 3, '0/200/209/', 'CronLogRetry', 'menu.seed.CronLogRetry', '', '', '', 3, 'system:cron:log-retry', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2100, 'default', 210, 3, '0/1900/210/', 'NoticeList', 'menu.seed.NoticeList', '', '', '', 3, 'system:notice:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2101, 'default', 210, 3, '0/1900/210/', 'NoticeAdd', 'menu.seed.NoticeAdd', '', '', '', 3, 'system:notice:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2102, 'default', 210, 3, '0/1900/210/', 'NoticeEdit', 'menu.seed.NoticeEdit', '', '', '', 3, 'system:notice:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2103, 'default', 210, 3, '0/1900/210/', 'NoticeDelete', 'menu.seed.NoticeDelete', '', '', '', 3, 'system:notice:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2104, 'default', 210, 3, '0/1900/210/', 'NoticeStatus', 'menu.seed.NoticeStatus', '', '', '', 3, 'system:notice:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),

  (3010, 'default', 301, 3, '0/2500/301/', 'OnlineList', 'menu.seed.OnlineList', '', '', '', 3, 'security:online:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3011, 'default', 301, 3, '0/2500/301/', 'OnlineKick', 'menu.seed.OnlineKick', '', '', '', 3, 'security:online:kick', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3021, 'default', 302, 3, '0/300/302/', 'ServerView', 'menu.seed.ServerView', '', '', '', 3, 'monitor:server:view', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3030, 'default', 303, 3, '0/2500/303/', 'OperLogList', 'menu.seed.OperLogList', '', '', '', 3, 'security:oper-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3040, 'default', 304, 3, '0/2500/304/', 'LoginLogList', 'menu.seed.LoginLogList', '', '', '', 3, 'security:login-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4010, 'default', 401, 3, '0/400/401/', 'TenantPackageList', 'menu.seed.TenantPackageList', '', '', '', 3, 'tenant:package:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4017, 'default', 401, 3, '0/400/401/', 'TenantPackageExport', 'menu.seed.TenantPackageExport', '', '', '', 3, 'tenant:package:export', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4011, 'default', 401, 3, '0/400/401/', 'TenantPackageEdit', 'menu.seed.TenantPackageEdit', '', '', '', 3, 'tenant:package:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4012, 'default', 401, 3, '0/400/401/', 'TenantPackageDelete', 'menu.seed.TenantPackageDelete', '', '', '', 3, 'tenant:package:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4014, 'default', 401, 3, '0/400/401/', 'TenantPackageDetail', 'menu.seed.TenantPackageDetail', '', '', '', 3, 'tenant:package:detail', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4015, 'default', 401, 3, '0/400/401/', 'TenantPackagePreviewSync', 'menu.seed.TenantPackagePreviewSync', '', '', '', 3, 'tenant:package:sync-preview', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4016, 'default', 401, 3, '0/400/401/', 'TenantPackageSync', 'menu.seed.TenantPackageSync', '', '', '', 3, 'tenant:package:sync', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4020, 'default', 402, 3, '0/400/402/', 'TenantListView', 'menu.seed.TenantListView', '', '', '', 3, 'tenant:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4021, 'default', 402, 3, '0/400/402/', 'TenantEdit', 'menu.seed.TenantEdit', '', '', '', 3, 'tenant:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4022, 'default', 402, 3, '0/400/402/', 'TenantDelete', 'menu.seed.TenantDelete', '', '', '', 3, 'tenant:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4023, 'default', 402, 3, '0/400/402/', 'TenantStatus', 'menu.seed.TenantStatus', '', '', '', 3, 'tenant:status', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4092, 'default', 402, 3, '0/400/402/', 'TenantBatchStatus', 'menu.seed.TenantBatchStatus', '', '', '', 3, 'tenant:batch-status', '', FALSE, FALSE, 1, 12, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4091, 'default', 402, 3, '0/400/402/', 'TenantExport', 'menu.seed.TenantExport', '', '', '', 3, 'tenant:export', '', FALSE, FALSE, 1, 11, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4024, 'default', 402, 3, '0/400/402/', 'TenantQuota', 'menu.seed.TenantQuota', '', '', '', 3, 'tenant:quota', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4025, 'default', 402, 3, '0/400/402/', 'TenantDetailView', 'menu.seed.TenantDetailView', '', '', '', 3, 'tenant:detail', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4026, 'default', 402, 3, '0/400/402/', 'TenantStatsView', 'menu.seed.TenantStatsView', '', '', '', 3, 'tenant:stats', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4027, 'default', 402, 3, '0/400/402/', 'TenantRenew', 'menu.seed.TenantRenew', '', '', '', 3, 'tenant:renew', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4028, 'default', 402, 3, '0/400/402/', 'TenantRenewRecordView', 'menu.seed.TenantRenewRecordView', '', '', '', 3, 'tenant:renew-record:list', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4029, 'default', 402, 3, '0/400/402/', 'TenantAdminPasswordReset', 'menu.seed.TenantAdminPasswordReset', '', '', '', 3, 'tenant:admin-password:reset', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4051, 'default', 405, 3, '0/400/405/', 'TenantCommerceList', 'menu.seed.TenantCommerceList', '', '', '', 3, 'tenant:commerce:list', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4052, 'default', 405, 3, '0/400/405/', 'TenantCommerceOrder', 'menu.seed.TenantCommerceOrder', '', '', '', 3, 'tenant:commerce:order', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4053, 'default', 405, 3, '0/400/405/', 'TenantCommercePay', 'menu.seed.TenantCommercePay', '', '', '', 3, 'tenant:commerce:pay', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4054, 'default', 405, 3, '0/400/405/', 'TenantCommerceInvoice', 'menu.seed.TenantCommerceInvoice', '', '', '', 3, 'tenant:commerce:invoice', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4055, 'default', 405, 3, '0/400/405/', 'TenantCommerceContract', 'menu.seed.TenantCommerceContract', '', '', '', 3, 'tenant:commerce:contract', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4057, 'default', 405, 3, '0/400/405/', 'TenantCommerceBatchClose', 'menu.seed.TenantCommerceBatchClose', '', '', '', 3, 'tenant:commerce:batch-close', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4056, 'default', 407, 3, '0/400/407/', 'TenantCommerceConfig', 'menu.seed.TenantCommerceConfig', '', '', '', 3, 'tenant:commerce:config', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4061, 'default', 406, 3, '0/400/406/', 'TenantBackupList', 'menu.seed.TenantBackupList', '', '', '', 3, 'tenant:backup:list', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4062, 'default', 406, 3, '0/400/406/', 'TenantBackupExport', 'menu.seed.TenantBackupExport', '', '', '', 3, 'tenant:backup:export', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4063, 'default', 406, 3, '0/400/406/', 'TenantBackupRestore', 'menu.seed.TenantBackupRestore', '', '', '', 3, 'tenant:backup:restore', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4064, 'default', 406, 3, '0/400/406/', 'TenantBackupDownload', 'menu.seed.TenantBackupDownload', '', '', '', 3, 'tenant:backup:download', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5010, 'default', 501, 3, '0/500/501/', 'GenList', 'menu.seed.GenList', '', '', '', 3, 'dev:gen:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5011, 'default', 501, 3, '0/500/501/', 'GenEdit', 'menu.seed.GenEdit', '', '', '', 3, 'dev:gen:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5012, 'default', 501, 3, '0/500/501/', 'GenDelete', 'menu.seed.GenDelete', '', '', '', 3, 'dev:gen:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5013, 'default', 501, 3, '0/500/501/', 'GenSync', 'menu.seed.GenSync', '', '', '', 3, 'dev:gen:sync', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5014, 'default', 501, 3, '0/500/501/', 'GenExecute', 'menu.seed.GenExecute', '', '', '', 3, 'dev:gen:execute', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5015, 'default', 501, 3, '0/500/501/', 'GenDetail', 'menu.seed.GenDetail', '', '', '', 3, 'dev:gen:detail', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5016, 'default', 501, 3, '0/500/501/', 'GenPreview', 'menu.seed.GenPreview', '', '', '', 3, 'dev:gen:preview', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6010, 'default', 601, 3, '0/600/601/', 'TenantMemberListView', 'menu.seed.TenantMemberListView', '', '', '', 3, 'member:tenant-member:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6011, 'default', 601, 3, '0/600/601/', 'TenantMemberAdd', 'menu.seed.TenantMemberAdd', '', '', '', 3, 'member:tenant-member:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6012, 'default', 601, 3, '0/600/601/', 'TenantMemberEdit', 'menu.seed.TenantMemberEdit', '', '', '', 3, 'member:tenant-member:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6013, 'default', 601, 3, '0/600/601/', 'TenantMemberDelete', 'menu.seed.TenantMemberDelete', '', '', '', 3, 'member:tenant-member:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6015, 'default', 601, 3, '0/600/601/', 'TenantMemberResetPassword', 'menu.seed.TenantMemberResetPassword', '', '', '', 3, 'member:tenant-member:reset-password', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6016, 'default', 601, 3, '0/600/601/', 'TenantMemberPointsAdjust', 'menu.seed.TenantMemberPointsAdjust', '', '', '', 3, 'member:tenant-member:points', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6017, 'default', 601, 3, '0/600/601/', 'TenantMemberImport', 'menu.seed.TenantMemberImport', '', '', '', 3, 'member:tenant-member:import', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6018, 'default', 601, 3, '0/600/601/', 'TenantMemberExport', 'menu.seed.TenantMemberExport', '', '', '', 3, 'member:tenant-member:export', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6019, 'default', 601, 3, '0/600/601/', 'TenantMemberResetMfa', 'menu.seed.TenantMemberResetMfa', '', '', '', 3, 'member:tenant-member:reset-mfa', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (60111, 'default', 601, 3, '0/600/601/', 'TenantMemberSecurity', 'menu.seed.TenantMemberSecurity', '', '', '', 3, 'member:tenant-member:security', '', FALSE, FALSE, 1, 11, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (60112, 'default', 601, 3, '0/600/601/', 'TenantMemberPolicy', 'menu.seed.TenantMemberPolicy', '', '', '', 3, 'member:tenant-member:policy', '', FALSE, FALSE, 1, 12, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (60113, 'default', 601, 3, '0/600/601/', 'TenantMemberDelivery', 'menu.seed.TenantMemberDelivery', '', '', '', 3, 'member:tenant-member:delivery', '', FALSE, FALSE, 1, 13, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (60114, 'default', 601, 3, '0/600/601/', 'TenantMemberDevice', 'menu.seed.TenantMemberDevice', '', '', '', 3, 'member:tenant-member:device', '', FALSE, FALSE, 1, 14, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (60115, 'default', 601, 3, '0/600/601/', 'TenantMemberForcePasswordChange', 'menu.seed.TenantMemberForcePasswordChange', '', '', '', 3, 'member:tenant-member:force-password-change', '', FALSE, FALSE, 1, 15, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (60116, 'default', 601, 3, '0/600/601/', 'TenantMemberLock', 'menu.seed.TenantMemberLock', '', '', '', 3, 'member:tenant-member:lock', '', FALSE, FALSE, 1, 16, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (60117, 'default', 601, 3, '0/600/601/', 'TenantMemberUnlock', 'menu.seed.TenantMemberUnlock', '', '', '', 3, 'member:tenant-member:unlock', '', FALSE, FALSE, 1, 17, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (60118, 'default', 601, 3, '0/600/601/', 'TenantMemberKick', 'menu.seed.TenantMemberKick', '', '', '', 3, 'member:tenant-member:kick', '', FALSE, FALSE, 1, 18, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6020, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelList', 'menu.seed.TenantMemberLevelList', '', '', '', 3, 'member:level:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6021, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelAdd', 'menu.seed.TenantMemberLevelAdd', '', '', '', 3, 'member:level:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6022, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelEdit', 'menu.seed.TenantMemberLevelEdit', '', '', '', 3, 'member:level:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6023, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelDelete', 'menu.seed.TenantMemberLevelDelete', '', '', '', 3, 'member:level:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6030, 'default', 603, 3, '0/600/603/', 'TenantMemberPointsLogList', 'menu.seed.TenantMemberPointsLogList', '', '', '', 3, 'member:points-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6040, 'default', 604, 3, '0/600/604/', 'TenantMemberLoginLogList', 'menu.seed.TenantMemberLoginLogList', '', '', '', 3, 'member:login-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7020, 'default', 702, 3, '0/700/702/', 'CmsArticleList', 'menu.seed.CmsArticleList', '', '', '', 3, 'cms:article:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7021, 'default', 702, 3, '0/700/702/', 'CmsArticleAdd', 'menu.seed.CmsArticleAdd', '', '', '', 3, 'cms:article:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7022, 'default', 702, 3, '0/700/702/', 'CmsArticleEdit', 'menu.seed.CmsArticleEdit', '', '', '', 3, 'cms:article:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7023, 'default', 702, 3, '0/700/702/', 'CmsArticleDelete', 'menu.seed.CmsArticleDelete', '', '', '', 3, 'cms:article:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14010, 'default', 1401, 3, '0/1400/1401/', 'JobCenterOverviewView', 'menu.seed.JobCenterOverviewView', '', '', '', 3, 'job-center:overview:view', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14020, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobList', 'menu.seed.JobCenterJobList', '', '', '', 3, 'job-center:job:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14021, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobAdd', 'menu.seed.JobCenterJobAdd', '', '', '', 3, 'job-center:job:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14022, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobEdit', 'menu.seed.JobCenterJobEdit', '', '', '', 3, 'job-center:job:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14023, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobDelete', 'menu.seed.JobCenterJobDelete', '', '', '', 3, 'job-center:job:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14025, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobTrigger', 'menu.seed.JobCenterJobTrigger', '', '', '', 3, 'job-center:job:trigger', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14027, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobScript', 'menu.seed.JobCenterJobScript', '', '', '', 3, 'job-center:job:script', '', FALSE, FALSE, 1, 7, 'menu.seed.JobCenterJobScript_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14030, 'default', 1403, 3, '0/1400/1403/', 'JobCenterConfigurationList', 'menu.seed.JobCenterConfigurationList', '', '', '', 3, 'job-center:configuration:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14031, 'default', 1403, 3, '0/1400/1403/', 'JobCenterConfigurationManage', 'menu.seed.JobCenterConfigurationManage', '', '', '', 3, 'job-center:configuration:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14040, 'default', 1404, 3, '0/1400/1404/', 'JobCenterExecutionList', 'menu.seed.JobCenterExecutionList', '', '', '', 3, 'job-center:execution:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14041, 'default', 1404, 3, '0/1400/1404/', 'JobCenterExecutionCancel', 'menu.seed.JobCenterExecutionCancel', '', '', '', 3, 'job-center:execution:cancel', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14042, 'default', 1404, 3, '0/1400/1404/', 'JobCenterExecutionRetry', 'menu.seed.JobCenterExecutionRetry', '', '', '', 3, 'job-center:execution:retry', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14050, 'default', 1405, 3, '0/1400/1405/', 'JobCenterAlertList', 'menu.seed.JobCenterAlertList', '', '', '', 3, 'job-center:alert:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14051, 'default', 1405, 3, '0/1400/1405/', 'JobCenterAlertManage', 'menu.seed.JobCenterAlertManage', '', '', '', 3, 'job-center:alert:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15010, 'default', 1501, 3, '0/1500/1501/', 'AgentEnvironmentList', 'menu.seed.AgentEnvironmentList', '', '', '', 3, 'agent-manager:environment:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15011, 'default', 1501, 3, '0/1500/1501/', 'AgentEnvironmentManage', 'menu.seed.AgentEnvironmentManage', '', '', '', 3, 'agent-manager:environment:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15020, 'default', 1502, 3, '0/1500/1502/', 'AgentNodeList', 'menu.seed.AgentNodeList', '', '', '', 3, 'agent-manager:node:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15021, 'default', 1502, 3, '0/1500/1502/', 'AgentNodeApprove', 'menu.seed.AgentNodeApprove', '', '', '', 3, 'agent-manager:node:approve', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15022, 'default', 1502, 3, '0/1500/1502/', 'AgentNodeStatus', 'menu.seed.AgentNodeStatus', '', '', '', 3, 'agent-manager:node:status', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15023, 'default', 1502, 3, '0/1500/1502/', 'AgentNodeDrain', 'menu.seed.AgentNodeDrain', '', '', '', 3, 'agent-manager:node:drain', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15024, 'default', 1502, 3, '0/1500/1502/', 'AgentNodeDelete', 'menu.seed.AgentNodeDelete', '', '', '', 3, 'agent-manager:node:delete', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15026, 'default', 1502, 3, '0/1500/1502/', 'AgentConnectionList', 'menu.seed.AgentConnectionList', '', '', '', 3, 'agent-manager:connection:list', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15030, 'default', 1503, 3, '0/1500/1503/', 'AgentConfigurationList', 'menu.seed.AgentConfigurationList', '', '', '', 3, 'agent-manager:configuration:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15031, 'default', 1503, 3, '0/1500/1503/', 'AgentConfigurationManage', 'menu.seed.AgentConfigurationManage', '', '', '', 3, 'agent-manager:configuration:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15032, 'default', 1503, 3, '0/1500/1503/', 'AgentCertificateAuthorityManage', 'menu.seed.AgentCertificateAuthorityManage', '', '', '', 3, 'agent-manager:ca:manage', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15033, 'default', 1503, 3, '0/1500/1503/', 'AgentConfigurationPackage', 'menu.seed.AgentConfigurationPackage', '', '', '', 3, 'agent-manager:configuration:package', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15040, 'default', 1504, 3, '0/1500/1504/', 'AgentDiagnosticList', 'menu.seed.AgentDiagnosticList', '', '', '', 3, 'agent-manager:diagnostic:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15041, 'default', 1504, 3, '0/1500/1504/', 'AgentProfilingList', 'menu.seed.AgentProfilingList', '', '', '', 3, 'agent-manager:profiling:list', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15042, 'default', 1504, 3, '0/1500/1504/', 'AgentProfilingCollect', 'menu.seed.AgentProfilingCollect', '', '', '', 3, 'agent-manager:profiling:collect', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15043, 'default', 1504, 3, '0/1500/1504/', 'AgentProfilingDelete', 'menu.seed.AgentProfilingDelete', '', '', '', 3, 'agent-manager:profiling:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2130, 'default', 213, 3, '0/200/213/', 'ExportTaskList', 'menu.seed.ExportTaskList', '', '', '', 3, 'system:export:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2131, 'default', 213, 3, '0/200/213/', 'ExportTaskCreate', 'menu.seed.ExportTaskCreate', '', '', '', 3, 'system:export:create', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2132, 'default', 213, 3, '0/200/213/', 'ExportTaskCancel', 'menu.seed.ExportTaskCancel', '', '', '', 3, 'system:export:cancel', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2133, 'default', 213, 3, '0/200/213/', 'ExportTaskRetry', 'menu.seed.ExportTaskRetry', '', '', '', 3, 'system:export:retry', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2134, 'default', 213, 3, '0/200/213/', 'ExportTaskDownload', 'menu.seed.ExportTaskDownload', '', '', '', 3, 'system:export:download', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2135, 'default', 213, 3, '0/200/213/', 'ExportTaskAudit', 'menu.seed.ExportTaskAudit', '', '', '', 3, 'system:export:audit', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2140, 'default', 214, 3, '0/200/214/', 'QueueList', 'menu.seed.QueueList', '', '', '', 3, 'system:queue:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2141, 'default', 214, 3, '0/200/214/', 'QueueRetry', 'menu.seed.QueueRetry', '', '', '', 3, 'system:queue:retry', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2142, 'default', 214, 3, '0/200/214/', 'QueueCancel', 'menu.seed.QueueCancel', '', '', '', 3, 'system:queue:cancel', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2150, 'default', 215, 3, '0/200/215/', 'StorageConfigList', 'menu.seed.StorageConfigList', '', '', '', 3, 'system:storage-config:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2151, 'default', 215, 3, '0/200/215/', 'StorageConfigEdit', 'menu.seed.StorageConfigEdit', '', '', '', 3, 'system:storage-config:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2152, 'default', 215, 3, '0/200/215/', 'StorageConfigDelete', 'menu.seed.StorageConfigDelete', '', '', '', 3, 'system:storage-config:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2153, 'default', 215, 3, '0/200/215/', 'StorageConfigTest', 'menu.seed.StorageConfigTest', '', '', '', 3, 'system:storage-config:test', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2154, 'default', 215, 3, '0/200/215/', 'StorageConfigMigrate', 'menu.seed.StorageConfigMigrate', '', '', '', 3, 'system:storage-config:migrate', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2160, 'default', 216, 3, '0/200/216/', 'MySubscriptionView', 'menu.seed.MySubscriptionView', '', '', '', 3, 'system:subscription:view', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2161, 'default', 216, 3, '0/200/216/', 'MySubscriptionRenew', 'menu.seed.MySubscriptionRenew', '', '', '', 3, 'system:subscription:renew', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2162, 'default', 216, 3, '0/200/216/', 'MySubscriptionCancel', 'menu.seed.MySubscriptionCancel', '', '', '', 3, 'system:subscription:cancel', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2170, 'default', 217, 3, '0/200/217/', 'TenantDataExportList', 'menu.seed.TenantDataExportList', '', '', '', 3, 'system:data-export:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2171, 'default', 217, 3, '0/200/217/', 'TenantDataExportCreate', 'menu.seed.TenantDataExportCreate', '', '', '', 3, 'system:data-export:create', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2172, 'default', 217, 3, '0/200/217/', 'TenantDataExportDownload', 'menu.seed.TenantDataExportDownload', '', '', '', 3, 'system:data-export:download', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3050, 'default', 305, 3, '0/300/305/', 'MonitorOverviewView', 'menu.seed.MonitorOverviewView', '', '', '', 3, 'monitor:overview:view', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3060, 'default', 306, 3, '0/300/306/', 'MonitorRequestView', 'menu.seed.MonitorRequestView', '', '', '', 3, 'monitor:request:view', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3070, 'default', 307, 3, '0/300/307/', 'MonitorAlertRuleList', 'menu.seed.MonitorAlertRuleList', '', '', '', 3, 'monitor:alert-rule:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3071, 'default', 307, 3, '0/300/307/', 'MonitorAlertRuleManage', 'menu.seed.MonitorAlertRuleManage', '', '', '', 3, 'monitor:alert-rule:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3080, 'default', 308, 3, '0/300/308/', 'MonitorAlertIncidentList', 'menu.seed.MonitorAlertIncidentList', '', '', '', 3, 'monitor:alert:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3081, 'default', 308, 3, '0/300/308/', 'MonitorAlertAcknowledge', 'menu.seed.MonitorAlertAcknowledge', '', '', '', 3, 'monitor:alert:acknowledge', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3082, 'default', 308, 3, '0/300/308/', 'MonitorAlertResolve', 'menu.seed.MonitorAlertResolve', '', '', '', 3, 'monitor:alert:resolve', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3083, 'default', 308, 3, '0/300/308/', 'MonitorAlertSilence', 'menu.seed.MonitorAlertSilence', '', '', '', 3, 'monitor:alert:silence', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3090, 'default', 309, 3, '0/200/309/', 'LogForwardList', 'menu.seed.LogForwardList', '', '', '', 3, 'system:log-forward:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3091, 'default', 309, 3, '0/200/309/', 'LogForwardManage', 'menu.seed.LogForwardManage', '', '', '', 3, 'system:log-forward:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3100, 'default', 310, 3, '0/2400/310/', 'ServerProfilingList', 'menu.seed.ServerProfilingList', '', '', '', 3, 'server-center:profiling:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3101, 'default', 310, 3, '0/2400/310/', 'ServerProfilingCollect', 'menu.seed.ServerProfilingCollect', '', '', '', 3, 'server-center:profiling:collect', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3102, 'default', 310, 3, '0/2400/310/', 'ServerProfilingDelete', 'menu.seed.ServerProfilingDelete', '', '', '', 3, 'server-center:profiling:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6050, 'default', 605, 3, '0/600/605/', 'TenantMemberGroupList', 'menu.seed.TenantMemberGroupList', '', '', '', 3, 'member:group:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6051, 'default', 605, 3, '0/600/605/', 'TenantMemberGroupAdd', 'menu.seed.TenantMemberGroupAdd', '', '', '', 3, 'member:group:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6052, 'default', 605, 3, '0/600/605/', 'TenantMemberGroupEdit', 'menu.seed.TenantMemberGroupEdit', '', '', '', 3, 'member:group:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6053, 'default', 605, 3, '0/600/605/', 'TenantMemberGroupDelete', 'menu.seed.TenantMemberGroupDelete', '', '', '', 3, 'member:group:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6060, 'default', 606, 3, '0/600/606/', 'TenantMemberBalanceList', 'menu.seed.TenantMemberBalanceList', '', '', '', 3, 'member:balance:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6061, 'default', 606, 3, '0/600/606/', 'TenantMemberBalanceAdjust', 'menu.seed.TenantMemberBalanceAdjust', '', '', '', 3, 'member:balance:adjust', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6070, 'default', 607, 3, '0/600/607/', 'TenantMemberCheckinList', 'menu.seed.TenantMemberCheckinList', '', '', '', 3, 'member:checkin:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6080, 'default', 608, 3, '0/600/608/', 'TenantMemberNoticeList', 'menu.seed.TenantMemberNoticeList', '', '', '', 3, 'member:notice:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6081, 'default', 608, 3, '0/600/608/', 'TenantMemberNoticeAdd', 'menu.seed.TenantMemberNoticeAdd', '', '', '', 3, 'member:notice:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6082, 'default', 608, 3, '0/600/608/', 'TenantMemberNoticeEdit', 'menu.seed.TenantMemberNoticeEdit', '', '', '', 3, 'member:notice:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6083, 'default', 608, 3, '0/600/608/', 'TenantMemberNoticeDelete', 'menu.seed.TenantMemberNoticeDelete', '', '', '', 3, 'member:notice:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6084, 'default', 608, 3, '0/600/608/', 'TenantMemberNoticePublish', 'menu.seed.TenantMemberNoticePublish', '', '', '', 3, 'member:notice:publish', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6090, 'default', 609, 3, '0/600/609/', 'TenantMemberMenuList', 'menu.seed.TenantMemberMenuList', '', '', '', 3, 'member:menu:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6091, 'default', 609, 3, '0/600/609/', 'TenantMemberMenuManage', 'menu.seed.TenantMemberMenuManage', '', '', '', 3, 'member:menu:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (23010, 'default', 2300, 3, '0/600/2300/', 'MemberAuthPermission0', 'menu.seed.MemberAuthPermission0', '', '', 'lucide:shield-check', 3, 'member:oauth-provider:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (23011, 'default', 2300, 3, '0/600/2300/', 'MemberAuthPermission1', 'menu.seed.MemberAuthPermission1', '', '', 'lucide:shield-check', 3, 'member:oauth-provider:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (23012, 'default', 2300, 3, '0/600/2300/', 'MemberAuthPermission2', 'menu.seed.MemberAuthPermission2', '', '', 'lucide:shield-check', 3, 'member:oauth-provider:switch', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (23013, 'default', 2300, 3, '0/600/2300/', 'MemberAuthPermission3', 'menu.seed.MemberAuthPermission3', '', '', 'lucide:shield-check', 3, 'member:sms-login:view', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (23014, 'default', 2300, 3, '0/600/2300/', 'MemberAuthPermission4', 'menu.seed.MemberAuthPermission4', '', '', 'lucide:shield-check', 3, 'member:sms-login:manage', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (23015, 'default', 2300, 3, '0/600/2300/', 'MemberAuthPermission5', 'menu.seed.MemberAuthPermission5', '', '', 'lucide:shield-check', 3, 'member:sms-login:status', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (23016, 'default', 2301, 3, '0/400/2301/', 'MemberAuthPermission6', 'menu.seed.MemberAuthPermission6', '', '', 'lucide:shield-check', 3, 'platform:member-oauth-app:list', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (23017, 'default', 2301, 3, '0/400/2301/', 'MemberAuthPermission7', 'menu.seed.MemberAuthPermission7', '', '', 'lucide:shield-check', 3, 'platform:member-oauth-app:manage', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (23018, 'default', 2301, 3, '0/400/2301/', 'MemberAuthPermission8', 'menu.seed.MemberAuthPermission8', '', '', 'lucide:shield-check', 3, 'platform:member-oauth-app:disable', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (23019, 'default', 2301, 3, '0/400/2301/', 'MemberAuthPermission9', 'menu.seed.MemberAuthPermission9', '', '', 'lucide:shield-check', 3, 'platform:member-oauth-app:grant', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7040, 'default', 704, 3, '0/700/704/', 'CmsDocumentList', 'menu.seed.CmsDocumentList', '', '', '', 3, 'cms:doc:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7041, 'default', 704, 3, '0/700/704/', 'CmsDocumentAdd', 'menu.seed.CmsDocumentAdd', '', '', '', 3, 'cms:doc:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7042, 'default', 704, 3, '0/700/704/', 'CmsDocumentEdit', 'menu.seed.CmsDocumentEdit', '', '', '', 3, 'cms:doc:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7043, 'default', 704, 3, '0/700/704/', 'CmsDocumentDelete', 'menu.seed.CmsDocumentDelete', '', '', '', 3, 'cms:doc:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7044, 'default', 704, 3, '0/700/704/', 'CmsDocumentPublish', 'menu.seed.CmsDocumentPublish', '', '', '', 3, 'cms:doc:publish', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7060, 'default', 706, 3, '0/700/706/', 'CmsSiteView', 'menu.seed.CmsSiteView', '', '', '', 3, 'cms:site:view', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7061, 'default', 706, 3, '0/700/706/', 'CmsSiteEdit', 'menu.seed.CmsSiteEdit', '', '', '', 3, 'cms:site:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (16010, 'default', 1601, 4, '0/1900/1906/1601/', 'SmsTemplateList', 'menu.seed.SmsTemplateList', '', '', '', 3, 'sms:template:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (16011, 'default', 1601, 4, '0/1900/1906/1601/', 'SmsTemplateManage', 'menu.seed.SmsTemplateManage', '', '', '', 3, 'sms:template:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (16030, 'default', 1603, 4, '0/1900/1907/1603/', 'SmsLogList', 'menu.seed.SmsLogList', '', '', '', 3, 'sms:log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (16031, 'default', 1603, 4, '0/1900/1907/1603/', 'SmsSend', 'menu.seed.SmsSend', '', '', '', 3, 'sms:send', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.admin_post
INSERT INTO shared.admin_post (id, tenant_id, name, code, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', 'post.seed.ceo', 'ceo', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', 'post.seed.cto', 'cto', 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', 'post.seed.dev', 'dev', 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.admin_role
INSERT INTO shared.admin_role (id, tenant_id, name, code, is_builtin, data_scope, field_permissions, valid_from, valid_until, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', 'role.seed.superadmin', 'superadmin', TRUE, 1, '["*"]', NULL, NULL, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', 'role.seed.admin', 'admin', TRUE, 1, '["system:user.email:editable"]', NULL, NULL, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', 'role.seed.user', 'user', FALSE, 4, '[]', NULL, NULL, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
COMMENT ON COLUMN shared.admin_user_role.delete_batch_id IS '当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑';
COMMENT ON COLUMN shared.admin_user_role.deleted_at IS '软删除时间；NULL 表示有效关联';
COMMENT ON COLUMN shared.admin_user_role.deleted_by IS '执行删除的后台用户 ID';
COMMENT ON COLUMN shared.admin_user_data_scope.delete_batch_id IS '当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑';
COMMENT ON COLUMN shared.admin_user_data_scope.deleted_at IS '软删除时间；NULL 表示有效关联';
COMMENT ON COLUMN shared.admin_user_data_scope.deleted_by IS '执行删除的后台用户 ID';
COMMENT ON COLUMN shared.admin_role_menu.delete_batch_id IS '当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑';
COMMENT ON COLUMN shared.admin_role_menu.deleted_at IS '软删除时间；NULL 表示有效关联';
COMMENT ON COLUMN shared.admin_role_menu.deleted_by IS '执行删除的后台用户 ID';
COMMENT ON COLUMN shared.admin_role_dept.delete_batch_id IS '当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑';
COMMENT ON COLUMN shared.admin_role_dept.deleted_at IS '软删除时间；NULL 表示有效关联';
COMMENT ON COLUMN shared.admin_role_dept.deleted_by IS '执行删除的后台用户 ID';
COMMENT ON COLUMN shared.admin_user.delete_batch_id IS '当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑';
COMMENT ON COLUMN shared.admin_role.delete_batch_id IS '当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑';
COMMENT ON COLUMN shared.admin_menu.delete_batch_id IS '当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑';
COMMENT ON COLUMN shared.admin_dept.delete_batch_id IS '当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑';

-- seed: shared.admin_role_menu
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10001, 'default', 1, 100, NOW()),
  (10002, 'default', 1, 101, NOW()),
  (10003, 'default', 1, 150, NOW()),
  (10004, 'default', 1, 200, NOW()),
  (10005, 'default', 1, 201, NOW()),
  (10006, 'default', 1, 2011, NOW()),
  (10007, 'default', 1, 2012, NOW()),
  (10008, 'default', 1, 2013, NOW()),
  (10009, 'default', 1, 2014, NOW()),
  (10055, 'default', 1, 2015, NOW()),
  (10056, 'default', 1, 2016, NOW()),
  (10010, 'default', 1, 202, NOW()),
  (10011, 'default', 1, 2021, NOW()),
  (10012, 'default', 1, 2022, NOW()),
  (10013, 'default', 1, 2023, NOW()),
  (10014, 'default', 1, 203, NOW()),
  (10015, 'default', 1, 2031, NOW()),
  (10016, 'default', 1, 2032, NOW()),
  (10017, 'default', 1, 2033, NOW()),
  (10018, 'default', 1, 204, NOW()),
  (10019, 'default', 1, 2041, NOW()),
  (10020, 'default', 1, 2042, NOW()),
  (10021, 'default', 1, 2043, NOW()),
  (10022, 'default', 1, 205, NOW()),
  (10023, 'default', 1, 2051, NOW()),
  (10024, 'default', 1, 2052, NOW()),
  (10025, 'default', 1, 2053, NOW()),
  (10100, 'default', 1, 400, NOW()),
  (10101, 'default', 1, 401, NOW()),
  (10102, 'default', 1, 4011, NOW()),
  (10103, 'default', 1, 4012, NOW()),
  (10105, 'default', 1, 402, NOW()),
  (10106, 'default', 1, 4021, NOW()),
  (10107, 'default', 1, 4022, NOW()),
  (10108, 'default', 1, 4023, NOW()),
  (194092, 'default', 1, 4092, NOW()),
  (194091, 'default', 1, 4091, NOW()),
  (194017, 'default', 1, 4017, NOW()),
  (10109, 'default', 1, 4024, NOW()),
  (10415, 'default', 1, 4015, NOW()),
  (10416, 'default', 1, 4016, NOW()),
  (10500, 'default', 1, 405, NOW()),
  (10501, 'default', 1, 4051, NOW()),
  (10502, 'default', 1, 4052, NOW()),
  (10503, 'default', 1, 4053, NOW()),
  (10504, 'default', 1, 4054, NOW()),
  (10505, 'default', 1, 4055, NOW()),
  (10506, 'default', 1, 4056, NOW()),
  (10507, 'default', 1, 4057, NOW()),
  (10600, 'default', 1, 406, NOW()),
  (10601, 'default', 1, 4061, NOW()),
  (10602, 'default', 1, 4062, NOW()),
  (10603, 'default', 1, 4063, NOW()),
  (10604, 'default', 1, 4064, NOW()),
  (10605, 'default', 1, 407, NOW()),
  (11001, 'default', 1, 206, NOW()),
  (11002, 'default', 1, 207, NOW()),
  (11003, 'default', 1, 208, NOW()),
  (11004, 'default', 1, 209, NOW()),
  (11005, 'default', 1, 210, NOW()),
  (11006, 'default', 1, 300, NOW()),
  (11007, 'default', 1, 301, NOW()),
  (11008, 'default', 1, 302, NOW()),
  (11009, 'default', 1, 303, NOW()),
  (11010, 'default', 1, 304, NOW()),
  (11011, 'default', 1, 500, NOW()),
  (11012, 'default', 1, 501, NOW()),
  (11013, 'default', 1, 502, NOW()),
  (11014, 'default', 1, 2061, NOW()),
  (11015, 'default', 1, 2062, NOW()),
  (11016, 'default', 1, 2063, NOW()),
  (11018, 'default', 1, 2065, NOW()),
  (11019, 'default', 1, 2066, NOW()),
  (11020, 'default', 1, 2067, NOW()),
  (11045, 'default', 1, 20601, NOW()),
  (11046, 'default', 1, 20602, NOW()),
  (11023, 'default', 1, 2072, NOW()),
  (11025, 'default', 1, 2081, NOW()),
  (11026, 'default', 1, 2082, NOW()),
  (11047, 'default', 1, 2083, NOW()),
  (11027, 'default', 1, 2091, NOW()),
  (11028, 'default', 1, 2092, NOW()),
  (11029, 'default', 1, 2093, NOW()),
  (11054, 'default', 1, 2095, NOW()),
  (11055, 'default', 1, 2096, NOW()),
  (11056, 'default', 1, 2097, NOW()),
  (11031, 'default', 1, 2101, NOW()),
  (11032, 'default', 1, 2102, NOW()),
  (11033, 'default', 1, 2103, NOW()),
  (11034, 'default', 1, 2104, NOW()),
  (11052, 'default', 1, 2017, NOW()),
  (11053, 'default', 1, 2018, NOW()),
  (11059, 'default', 1, 20110, NOW()),
  (11060, 'default', 1, 20111, NOW()),
  (11061, 'default', 1, 20112, NOW()),
  (11062, 'default', 1, 20113, NOW()),
  (11063, 'default', 1, 20114, NOW()),
  (11058, 'default', 1, 2019, NOW()),
  (11035, 'default', 1, 3011, NOW()),
  (11040, 'default', 1, 5011, NOW()),
  (11041, 'default', 1, 5012, NOW()),
  (11042, 'default', 1, 5013, NOW()),
  (11043, 'default', 1, 5014, NOW()),
  (12001, 'default', 1, 1011, NOW()),
  (12002, 'default', 1, 2010, NOW()),
  (12003, 'default', 1, 2020, NOW()),
  (12004, 'default', 1, 2030, NOW()),
  (12005, 'default', 1, 2040, NOW()),
  (12006, 'default', 1, 2050, NOW()),
  (12007, 'default', 1, 2060, NOW()),
  (12008, 'default', 1, 2069, NOW()),
  (12009, 'default', 1, 2070, NOW()),
  (12010, 'default', 1, 2080, NOW()),
  (12011, 'default', 1, 2090, NOW()),
  (12012, 'default', 1, 2100, NOW()),
  (12013, 'default', 1, 3010, NOW()),
  (12014, 'default', 1, 3021, NOW()),
  (12015, 'default', 1, 3030, NOW()),
  (12016, 'default', 1, 3040, NOW()),
  (12017, 'default', 1, 4010, NOW()),
  (12018, 'default', 1, 4014, NOW()),
  (12019, 'default', 1, 4020, NOW()),
  (12020, 'default', 1, 4025, NOW()),
  (12021, 'default', 1, 4026, NOW()),
  (12025, 'default', 1, 4027, NOW()),
  (12026, 'default', 1, 4028, NOW()),
  (12027, 'default', 1, 4029, NOW()),
  (12022, 'default', 1, 5010, NOW()),
  (12023, 'default', 1, 5015, NOW()),
  (12024, 'default', 1, 5016, NOW()),
  (13000, 'default', 1, 600, NOW()),
  (13001, 'default', 1, 601, NOW()),
  (13002, 'default', 1, 602, NOW()),
  (13003, 'default', 1, 603, NOW()),
  (13004, 'default', 1, 604, NOW()),
  (13005, 'default', 1, 700, NOW()),
  (13007, 'default', 1, 702, NOW()),
  (13014, 'default', 1, 6010, NOW()),
  (13015, 'default', 1, 6011, NOW()),
  (13016, 'default', 1, 6012, NOW()),
  (13017, 'default', 1, 6013, NOW()),
  (13019, 'default', 1, 6015, NOW()),
  (13020, 'default', 1, 6016, NOW()),
  (13045, 'default', 1, 6017, NOW()),
  (13046, 'default', 1, 6018, NOW()),
  (13047, 'default', 1, 6019, NOW()),
  (13048, 'default', 1, 60111, NOW()),
  (13049, 'default', 1, 60112, NOW()),
  (13050, 'default', 1, 60113, NOW()),
  (13051, 'default', 1, 60114, NOW()),
  (13052, 'default', 1, 60115, NOW()),
  (13053, 'default', 1, 60116, NOW()),
  (13054, 'default', 1, 60117, NOW()),
  (13055, 'default', 1, 60118, NOW()),
  (13021, 'default', 1, 6020, NOW()),
  (13022, 'default', 1, 6021, NOW()),
  (13023, 'default', 1, 6022, NOW()),
  (13024, 'default', 1, 6023, NOW()),
  (13025, 'default', 1, 6030, NOW()),
  (13026, 'default', 1, 6040, NOW()),
  (13031, 'default', 1, 7020, NOW()),
  (13032, 'default', 1, 7021, NOW()),
  (13033, 'default', 1, 7022, NOW()),
  (13034, 'default', 1, 7023, NOW()),
  (17000, 'default', 1, 1400, NOW()),
  (17001, 'default', 1, 1401, NOW()),
  (17002, 'default', 1, 1402, NOW()),
  (17003, 'default', 1, 1403, NOW()),
  (17004, 'default', 1, 1404, NOW()),
  (17005, 'default', 1, 1405, NOW()),
  (17010, 'default', 1, 14010, NOW()),
  (17020, 'default', 1, 14020, NOW()),
  (17021, 'default', 1, 14021, NOW()),
  (17022, 'default', 1, 14022, NOW()),
  (17023, 'default', 1, 14023, NOW()),
  (17025, 'default', 1, 14025, NOW()),
  (17027, 'default', 1, 14027, NOW()),
  (17030, 'default', 1, 14030, NOW()),
  (17031, 'default', 1, 14031, NOW()),
  (17040, 'default', 1, 14040, NOW()),
  (17041, 'default', 1, 14041, NOW()),
  (17042, 'default', 1, 14042, NOW()),
  (17050, 'default', 1, 14050, NOW()),
  (17051, 'default', 1, 14051, NOW()),
  (18000, 'default', 1, 1500, NOW()),
  (18001, 'default', 1, 1501, NOW()),
  (18002, 'default', 1, 1502, NOW()),
  (18003, 'default', 1, 1503, NOW()),
  (18004, 'default', 1, 1504, NOW()),
  (18010, 'default', 1, 15010, NOW()),
  (18011, 'default', 1, 15011, NOW()),
  (18020, 'default', 1, 15020, NOW()),
  (18021, 'default', 1, 15021, NOW()),
  (18022, 'default', 1, 15022, NOW()),
  (18023, 'default', 1, 15023, NOW()),
  (18024, 'default', 1, 15024, NOW()),
  (18026, 'default', 1, 15026, NOW()),
  (18030, 'default', 1, 15030, NOW()),
  (18031, 'default', 1, 15031, NOW()),
  (18032, 'default', 1, 15032, NOW()),
  (18033, 'default', 1, 15033, NOW()),
  (18040, 'default', 1, 15040, NOW()),
  (18041, 'default', 1, 15041, NOW()),
  (18042, 'default', 1, 15042, NOW()),
  (18043, 'default', 1, 15043, NOW());
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
SELECT id + 2000000, tenant_id, 1, id, NOW()
FROM shared.admin_menu
WHERE tenant_id = 'default'
  AND id IN (
    2400, 2500, 2501, 2502, 2503, 2504, 25010, 25011, 25020, 25021, 25030, 25031, 25032, 25033, 25040, 25041,
    213, 214, 215, 305, 306, 307, 308, 309, 310, 605, 606, 607, 608, 609, 704, 706,
    1601, 1603,
    2130, 2131, 2132, 2133, 2134, 2135, 2140, 2141, 2142, 2150, 2151, 2152, 2153,
    3050, 3060, 3070, 3071, 3080, 3081, 3082, 3083, 3090, 3091, 3100, 3101, 3102,
    6050, 6051, 6052, 6053, 6060, 6061, 6070,
    6080, 6081, 6082, 6083, 6084, 6090, 6091,
    7040, 7041, 7042, 7043, 7044, 7060, 7061,
    16010, 16011, 16030, 16031
  );
-- 平台管理员默认继承原有模块的菜单基线，仍受超级管理员账号保护等后端权限边界约束。
-- 下文新增的 API、通知及流程功能仅预授超管；归入通知中心的旧公告与短信仍继承既有授权。
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
SELECT id + 1000000, tenant_id, 2, menu_id, created_at
FROM shared.admin_role_menu
WHERE tenant_id = 'default' AND role_id = 1;
-- seed: shared.admin_user
INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, email, phone, notification_preferences, gender, dept_id, post_ids, status, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at, must_change_password)
VALUES
  (1, 'default', 'admin', '$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC', 'Admin', '', '', '{"accountSecurity": true, "systemMessage": true, "todoTask": true}', 0, 1, '', 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL, TRUE);
-- seed: shared.admin_user_role
INSERT INTO shared.admin_user_role (id, tenant_id, user_id, role_id, created_at)
VALUES
  (1, 'default', 1, 1, NOW());

-- seed: shared.sys_cron
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, misfire_policy, concurrent, status, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (801, 'default', 'cron.seed.tenant_expire_check', 'tenant', 'tenant_expire_check', '0 0 0 * * *', 1, FALSE, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (802, 'default', 'cron.seed.tenant_expire_notify', 'tenant', 'tenant_expire_notify', '0 0 9 * * *', 1, FALSE, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (803, 'default', 'cron.seed.attachment_delete_queue', 'system', 'attachment_delete_queue', '0 */10 * * * *', 1, FALSE, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (805, 'default', 'cron.seed.monitor_alert_evaluate', 'monitor', 'monitor_alert_evaluate', '5 * * * * *', 1, FALSE, 1, 'cron.seed.monitor_alert_evaluate_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (806, 'default', 'cron.seed.export_task_process', 'system', 'export_task_process', '*/5 * * * * *', 1, FALSE, 1, 'cron.seed.export_task_process_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (807, 'default', 'cron.seed.ops_retention_cleanup', 'system', 'ops_retention_cleanup', '0 15 * * * *', 1, FALSE, 1, 'cron.seed.ops_retention_cleanup_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (808, 'default', 'cron.seed.cleanExpiredLogs', 'system', 'cleanExpiredLogs', '0 30 2 * * *', 1, FALSE, 1, 'cron.seed.cleanExpiredLogs_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (809, 'default', 'cron.seed.sms_send_recovery', 'system', 'sms_send_recovery', '0 */5 * * * *', 1, FALSE, 1, 'cron.seed.sms_send_recovery_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (810, 'default', 'cron.seed.tenant_archive_purge', 'tenant', 'tenant_archive_purge', '0 0 3 * * *', 1, FALSE, 1, 'cron.seed.tenant_archive_purge_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (811, 'default', 'cron.seed.orphan_integrity_scan', 'system', 'orphan_integrity_scan', '0 0 4 * * *', 1, FALSE, 1, 'cron.seed.orphan_integrity_scan_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (812, 'default', 'cron.seed.storage_migration_process', 'system', 'storage_migration_process', '*/10 * * * * *', 1, FALSE, 1, 'cron.seed.storage_migration_process_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (813, 'default', 'cron.seed.member_deleted_release', 'member', 'member_deleted_release', '0 20 3 * * *', 1, FALSE, 1, 'cron.seed.member_deleted_release_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (814, 'default', 'cron.seed.open_api_token_expiry_notify', 'system', 'open_api_token_expiry_notify', '0 0 9 * * *', 1, FALSE, 1, 'cron.seed.open_api_token_expiry_notify_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (815, 'default', 'cron.seed.stat_summary_refresh', 'monitor', 'stat_summary_refresh', '0 25 * * * *', 1, FALSE, 1, 'cron.seed.stat_summary_refresh_remark', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (816, 'default', 'cron.seed.agent_certificate_expiry_notify', 'system', 'agent_certificate_expiry_notify', '0 5 9 * * *', 1, FALSE, 1, 'cron.seed.agent_certificate_expiry_notify_remark', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.tenant_member_level
INSERT INTO shared.tenant_member_level (id, tenant_id, name, code, points_min, discount, status, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (610001, 'default', '普通会员', 'normal', 0, '1.00', 1, '', NULL, NULL, NULL, NOW(), NOW(), NULL);

-- 新增按钮权限，不自动给普通角色/租户管理员赋权。
WITH resources(prefix, seed_code, base_id) AS (
  VALUES ('agent-manager:ca','agent-manager:configuration:list',823020530119990),
  ('agent-manager:certificate','agent-manager:configuration:list',823714832369770),
  ('agent-manager:configuration','agent-manager:configuration:list',823639548850840),
  ('agent-manager:enrollment','agent-manager:configuration:list',823461543645510),
  ('agent-manager:environment','agent-manager:environment:list',823766648581750),
  ('agent-manager:node','agent-manager:node:list',823063797477900),
  ('cms:article','cms:article:list',823446019734880),
  ('cms:doc','cms:doc:list',823514137649860),
  ('cms:doc-category','cms:doc:list',823103640653210),
  ('dev:gen','dev:gen:list',823562357059550),
  ('job-center:alert','job-center:alert:list',823168729111610),
  ('job-center:dependency','job-center:job:list',823419730020390),
  ('job-center:job','job-center:job:list',823403761873750),
  ('member:group','member:group:list',0),
  ('member:level','member:level:list',823617640819500),
  ('member:menu','member:menu:list',0),
  ('member:notice','member:notice:list',823217274488290),
  ('member:tenant-member','member:tenant-member:list',823387740185830),
  ('monitor:alert-rule','monitor:alert-rule:list',823954532747080),
  ('sms:template','sms:template:list',823685073537330),
  ('system:attachment','system:attachment:list',823912401680960),
  ('system:cron','system:cron:list',823435326438540),
  ('system:dept','system:dept:list',0),
  ('system:dict-data','system:dict-data:list',823664498762000),
  ('system:dict-type','system:dict-type:list',823574159808070),
  ('system:menu','system:menu:list',0),
  ('system:notice','system:notice:list',823861069263680),
  ('system:post','system:post:list',0),
  ('system:role','system:role:list',0),
  ('system:user','system:user:list',0),
  ('tenant','tenant:list',823247741383190),
  ('tenant:contract','tenant:commerce:contract',823989733288610),
  ('tenant:invoice','tenant:commerce:invoice',823112097235010),
  ('tenant:order','tenant:commerce:list',823444348268510),
  ('tenant:package','tenant:package:list',823408327768430)
), actions(action, ordinal) AS (
  VALUES ('list', 1), ('restore', 2), ('purge', 3)
)
INSERT INTO shared.admin_menu
  (id, tenant_id, pid, level, tree_path, name, title, type, auth_code, status, sort, created_at, updated_at)
SELECT CASE WHEN resources.base_id = 0 THEN 820000000000000 + original.id * 10 ELSE resources.base_id END + actions.ordinal,
       original.tenant_id, original.pid, original.level, original.tree_path,
       replace(resources.prefix, ':', '_') || '_deleted_' || actions.action,
       'menu.seed.' || replace(resources.prefix, ':', '_') || '_deleted_' || actions.action, 3,
       resources.prefix || ':deleted:' || actions.action, 1, 90 + actions.ordinal, NOW(), NOW()
FROM resources
JOIN shared.admin_menu original ON original.auth_code = resources.seed_code
CROSS JOIN actions
WHERE original.tenant_id = 'default' AND original.deleted_at IS NULL AND original.status = 1
  AND NOT EXISTS (
    SELECT 1 FROM shared.admin_menu existing
    WHERE existing.tenant_id = original.tenant_id
      AND existing.auth_code = resources.prefix || ':deleted:' || actions.action
      AND existing.deleted_at IS NULL
  );

COMMENT ON COLUMN shared.tenant_member_group_menu.deleted_by IS '执行删除的后台用户 ID';
COMMENT ON COLUMN shared.tenant_member_group_menu.deleted_at IS '软删除时间；NULL 表示有效菜单授权';
COMMENT ON COLUMN shared.tenant_member_group_menu.delete_batch_id IS '所属会员菜单删除批次；NULL 表示独立取消授权';
COMMENT ON COLUMN shared.tenant_member_menu.delete_batch_id IS '当前会员菜单软删除批次，用于恢复同批次分组授权';

-- Enterprise identity sources and employee organization records.
COMMENT ON COLUMN shared.admin_user.local_login_enabled IS '本地密码登录开关；目录账号默认关闭，不允许普通资料编辑修改';
COMMENT ON COLUMN shared.admin_user.identity_source_id IS '后台账号身份源；0 为本地账号；会员账号不使用该字段';
COMMENT ON COLUMN shared.admin_dept.identity_source_id IS '组织同步来源；0 为手工部门，来源部门禁止手工修改组织归属';

CREATE TABLE shared.admin_identity_source (
 id bigint NOT NULL,
 tenant_id varchar(32) NOT NULL,
 name varchar(128) NOT NULL,
kind varchar(16) NOT NULL CHECK(kind IN ('ldap','wecom','lark','feishu','dingtalk','okta','authing','entra','google_workspace','keycloak','moka','beisen','oauth2','oidc','saml')),
status smallint NOT NULL DEFAULT 2 CHECK(status IN (1,2)),
version bigint NOT NULL DEFAULT 1 CHECK(version>0),
settings jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(settings)='object'),
auto_create boolean NOT NULL DEFAULT false,
sync_interval integer NOT NULL DEFAULT 3600 CHECK(sync_interval BETWEEN 300 AND 86400),
stale_seconds integer NOT NULL DEFAULT 600 CHECK(stale_seconds BETWEEN 60 AND 3600),
max_revoke_percent integer NOT NULL DEFAULT 20 CHECK(max_revoke_percent BETWEEN 0 AND 100),
root_dept_id bigint NOT NULL DEFAULT 0,
next_sync_at timestamptz,
last_sync_at timestamptz,
last_error varchar(256) NOT NULL DEFAULT '',
created_by bigint, updated_by bigint,
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.admin_identity_source IS '后台企业身份源连接、同步策略及乐观配置版本';
COMMENT ON COLUMN shared.admin_identity_source.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_source ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_source FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_identity_source ON shared.admin_identity_source USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.admin_external_identity (
 id bigint NOT NULL,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
 employee_id bigint NOT NULL DEFAULT 0,
 employment_status varchar(16) NOT NULL DEFAULT 'unknown' CHECK (employment_status IN ('unknown','active','disabled','missing')),
external_id varchar(512) NOT NULL,
user_id bigint,
username varchar(128) NOT NULL,
display_name varchar(128) NOT NULL DEFAULT '',
status varchar(16) NOT NULL DEFAULT 'active' CHECK(status IN ('active','disabled','revoked','missing','conflict')),
verified_at timestamptz,
valid_until timestamptz,
source_version bigint NOT NULL DEFAULT 0,
snapshot jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(snapshot)='object'),
reason varchar(256) NOT NULL DEFAULT '',
delete_batch_id bigint,
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,source_id,external_id),
 PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.admin_external_identity IS '后台账号的稳定企业身份绑定；撤销记录防止自动重建';
COMMENT ON COLUMN shared.admin_external_identity.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_external_identity ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_external_identity FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_external_identity ON shared.admin_external_identity USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.admin_identity_org_unit (
 id bigint NOT NULL,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
external_id varchar(512) NOT NULL,
external_name varchar(128) NOT NULL DEFAULT '',
parent_external_id varchar(512) NOT NULL DEFAULT '',
dept_id bigint NOT NULL,
status varchar(16) NOT NULL DEFAULT 'active' CHECK(status IN ('active','disabled','missing','revoked','unresolved')),
updated_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,source_id,external_id),
 PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.admin_identity_org_unit IS '企业组织单位与本地部门的稳定映射';
COMMENT ON COLUMN shared.admin_identity_org_unit.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_org_unit ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_org_unit FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_identity_org_unit ON shared.admin_identity_org_unit USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.admin_identity_mapping (
 id bigint NOT NULL,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
external_group varchar(512) NOT NULL,
role_id bigint NOT NULL,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,source_id,external_group,role_id),
 PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.admin_identity_mapping IS '企业准入组到本地非内置角色的显式映射';
COMMENT ON COLUMN shared.admin_identity_mapping.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_mapping ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_mapping FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_identity_mapping ON shared.admin_identity_mapping USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.admin_identity_role_grant (
 id bigint NOT NULL,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
identity_id bigint NOT NULL,
mapping_id bigint NOT NULL,
user_id bigint NOT NULL,
role_id bigint NOT NULL,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,identity_id,mapping_id),
 PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.admin_identity_role_grant IS '企业目录派生角色授权，与手工角色授权分开保存';
COMMENT ON COLUMN shared.admin_identity_role_grant.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_role_grant ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_role_grant FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_identity_role_grant ON shared.admin_identity_role_grant USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.admin_identity_sync_run (
 id bigint NOT NULL,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
source_version bigint NOT NULL,
mode varchar(16) NOT NULL CHECK(mode IN ('preview','scheduled')),
status varchar(16) NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','running','ready','applied','failed')),
actor_id bigint NOT NULL DEFAULT 0,
lease_until timestamptz,
snapshot jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(snapshot)='object'),
summary jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(summary)='object'),
error_message varchar(256) NOT NULL DEFAULT '',
created_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz,
 PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.admin_identity_sync_run IS '组织同步租约、预览和执行汇总；终态保留 30 天';
COMMENT ON COLUMN shared.admin_identity_sync_run.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_sync_run ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_sync_run FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_identity_sync_run ON shared.admin_identity_sync_run USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.admin_identity_sync_item (
 id bigint NOT NULL,
 tenant_id varchar(32) NOT NULL,
 run_id bigint NOT NULL,
object_type varchar(16) NOT NULL CHECK(object_type IN ('user','department')),
external_id varchar(512) NOT NULL,
name varchar(128) NOT NULL DEFAULT '',
action varchar(16) NOT NULL CHECK(action IN ('create','update','revoke','conflict','skip')),
reason varchar(256) NOT NULL DEFAULT '',
text_params jsonb NOT NULL DEFAULT '{}'::jsonb,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,run_id,object_type,external_id),
 PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.admin_identity_sync_item IS '组织同步逐项变更及冲突，随批次清理';
COMMENT ON COLUMN shared.admin_identity_sync_item.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_sync_item ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_sync_item FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_identity_sync_item ON shared.admin_identity_sync_item USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.admin_identity_ticket (
 id bigint NOT NULL,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
source_version bigint NOT NULL,
state_hash varchar(64) NOT NULL,
browser_hash varchar(64) NOT NULL,
payload jsonb NOT NULL DEFAULT '{}'::jsonb CHECK(jsonb_typeof(payload)='object'),
expires_at timestamptz NOT NULL,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,state_hash),
 PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.admin_identity_ticket IS '五分钟有效的浏览器绑定登录票据；state 仅摘要，SAML 验证结果加密，消费即删除';
COMMENT ON COLUMN shared.admin_identity_ticket.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_ticket ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_ticket FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_identity_ticket ON shared.admin_identity_ticket USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE UNIQUE INDEX IF NOT EXISTS uk_identity_active_binding ON shared.admin_external_identity(tenant_id,user_id) WHERE user_id IS NOT NULL AND status <> 'revoked';
CREATE INDEX IF NOT EXISTS idx_identity_freshness ON shared.admin_external_identity(tenant_id,source_id,status,valid_until);
CREATE INDEX IF NOT EXISTS idx_identity_source_list ON shared.admin_external_identity(tenant_id,source_id,id);
CREATE INDEX IF NOT EXISTS idx_identity_grants_user ON shared.admin_identity_role_grant(tenant_id,user_id,role_id);
CREATE INDEX IF NOT EXISTS idx_identity_run_status ON shared.admin_identity_sync_run(tenant_id,status,created_at,id);
CREATE INDEX IF NOT EXISTS idx_identity_run_source_list ON shared.admin_identity_sync_run(tenant_id,source_id,id);
CREATE INDEX IF NOT EXISTS idx_identity_ticket_expiry ON shared.admin_identity_ticket(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_identity_source_due ON shared.admin_identity_source(tenant_id,status,next_sync_at);
CREATE UNIQUE INDEX IF NOT EXISTS uk_identity_collecting ON shared.admin_identity_sync_run(tenant_id,source_id) WHERE status IN ('queued','running');
COMMENT ON COLUMN shared.admin_external_identity.user_id IS '有效绑定为同租户强关系；撤销后允许账号硬删除并置空，禁止同步自动重新准入';
COMMENT ON COLUMN shared.admin_external_identity.external_id IS '来源内稳定身份标识，覆盖撤销记录的唯一性阻止已删除用户被同步重建';
COMMENT ON COLUMN shared.admin_identity_mapping.role_id IS '同租户有效非内置角色；映射保存时校验授权边界，目标失效时授权失效';
COMMENT ON COLUMN shared.admin_identity_org_unit.dept_id IS '同租户生成部门的强关系，源部门失联只标记缺失，业务部门保留历史';
COMMENT ON COLUMN shared.admin_identity_source.settings IS '使用租户、来源 ID 与用途绑定的加密配置；禁止明文存储服务凭证';
COMMENT ON COLUMN shared.admin_identity_sync_run.snapshot IS '只用于有期限的同步执行预览的加密目录快照，不包含用户密码';
COMMENT ON COLUMN shared.admin_identity_sync_item.run_id IS '同租户同步批次强关系，随批次保留 30 天并分批清理';

CREATE INDEX IF NOT EXISTS identity_run_retention_idx ON shared.admin_identity_sync_run(tenant_id,created_at,id) WHERE status IN ('applied','failed');

COMMENT ON COLUMN shared.admin_identity_source.name IS '显示名称';
COMMENT ON COLUMN shared.admin_identity_source.kind IS '身份源类型：目录适配器、仅人事同步 moka/beisen 或仅登录 oauth2/oidc/saml';
COMMENT ON COLUMN shared.admin_identity_source.status IS '业务状态，不等同本地后台账号启停状态';
COMMENT ON COLUMN shared.admin_identity_source.version IS '乐观配置版本；修改后旧身份验证失效';
COMMENT ON COLUMN shared.admin_identity_source.auto_create IS '登录身份源允许准入且匹配角色后建号；人事数据源禁止建号';
COMMENT ON COLUMN shared.admin_identity_source.sync_interval IS '全量同步间隔秒数；登录身份源不大于状态有效期一半，人事数据源按配置执行';
COMMENT ON COLUMN shared.admin_identity_source.stale_seconds IS '目录身份验证结果最大有效秒数';
COMMENT ON COLUMN shared.admin_identity_source.max_revoke_percent IS '自动同步允许的撤销比例，超过阈值需人工核对';
COMMENT ON COLUMN shared.admin_identity_source.root_dept_id IS '来源独立根部门；0 表示尚未同步生成';
COMMENT ON COLUMN shared.admin_identity_source.next_sync_at IS '下一次目录检查时间';
COMMENT ON COLUMN shared.admin_identity_source.last_sync_at IS '最近成功应用完整快照的时间';
COMMENT ON COLUMN shared.admin_identity_source.last_error IS '脱敏后的最近同步错误';
COMMENT ON COLUMN shared.admin_identity_source.created_by IS '同租户后台创建人；历史审计引用';
COMMENT ON COLUMN shared.admin_identity_source.updated_by IS '同租户后台最后修改人；历史审计引用';
COMMENT ON COLUMN shared.admin_identity_source.created_at IS '创建时间';
COMMENT ON COLUMN shared.admin_identity_source.updated_at IS '更新时间';
COMMENT ON COLUMN shared.admin_external_identity.source_id IS '同租户 admin_identity_source.id；身份源仅停用不硬删除';
COMMENT ON COLUMN shared.admin_external_identity.username IS '目录登录名称快照；不是绑定标识';
COMMENT ON COLUMN shared.admin_external_identity.display_name IS '目录姓名快照';
COMMENT ON COLUMN shared.admin_external_identity.status IS '业务状态，不等同本地后台账号启停状态';
COMMENT ON COLUMN shared.admin_external_identity.verified_at IS '最近成功确认准入的时间';
COMMENT ON COLUMN shared.admin_external_identity.valid_until IS '目录身份状态验证结果截止时间';
COMMENT ON COLUMN shared.admin_external_identity.source_version IS '本次身份验证或同步绑定的来源配置版本';
COMMENT ON COLUMN shared.admin_external_identity.snapshot IS '同步预览密文或最小身份资料；不存储用户密码';
COMMENT ON COLUMN shared.admin_external_identity.reason IS '脱敏后的冲突或状态原因';
COMMENT ON COLUMN shared.admin_external_identity.delete_batch_id IS '可选本地删除审计批次；不用于自动恢复身份';
COMMENT ON COLUMN shared.admin_external_identity.created_at IS '创建时间';
COMMENT ON COLUMN shared.admin_external_identity.updated_at IS '更新时间';
COMMENT ON COLUMN shared.admin_identity_org_unit.source_id IS '同租户 admin_identity_source.id；身份源仅停用不硬删除';
COMMENT ON COLUMN shared.admin_identity_org_unit.external_id IS '来源内稳定对象 ID，改名移动不改变绑定';
COMMENT ON COLUMN shared.admin_identity_org_unit.parent_external_id IS '来源组织父 ID；空值为导入根';
COMMENT ON COLUMN shared.admin_identity_org_unit.status IS '业务状态，不等同本地后台账号启停状态';
COMMENT ON COLUMN shared.admin_identity_org_unit.updated_at IS '更新时间';
COMMENT ON COLUMN shared.admin_identity_mapping.source_id IS '同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除';
COMMENT ON COLUMN shared.admin_identity_mapping.external_group IS '直接组 DN、dept:组织ID 或 * 默认映射';
COMMENT ON COLUMN shared.admin_identity_mapping.created_at IS '创建时间';
COMMENT ON COLUMN shared.admin_identity_role_grant.source_id IS '同租户 admin_identity_source.id；身份源仅停用不硬删除';
COMMENT ON COLUMN shared.admin_identity_role_grant.identity_id IS '同租户、同来源 admin_external_identity.id';
COMMENT ON COLUMN shared.admin_identity_role_grant.mapping_id IS '同租户、同来源 admin_identity_mapping.id';
COMMENT ON COLUMN shared.admin_identity_role_grant.user_id IS '同租户后台用户强关系；撤销身份或删除账号时清理该派生授权';
COMMENT ON COLUMN shared.admin_identity_role_grant.role_id IS '同租户非内置角色，始终复验有效性';
COMMENT ON COLUMN shared.admin_identity_role_grant.created_at IS '创建时间';
COMMENT ON COLUMN shared.admin_identity_sync_run.source_id IS '同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除';
COMMENT ON COLUMN shared.admin_identity_sync_run.source_version IS '本次身份验证或同步绑定的来源配置版本';
COMMENT ON COLUMN shared.admin_identity_sync_run.mode IS 'preview 手动预览或 scheduled 自动检查';
COMMENT ON COLUMN shared.admin_identity_sync_run.status IS '业务状态，不等同本地后台账号启停状态';
COMMENT ON COLUMN shared.admin_identity_sync_run.actor_id IS '发起同步的后台用户；系统调度为 0';
COMMENT ON COLUMN shared.admin_identity_sync_run.lease_until IS '运行租约截止；中断读取不可应用';
COMMENT ON COLUMN shared.admin_identity_sync_run.summary IS '同步对象数量和撤销规模汇总';
COMMENT ON COLUMN shared.admin_identity_sync_run.error_message IS '安全的批次失败原因，不含上游密钥或响应正文';
COMMENT ON COLUMN shared.admin_identity_sync_run.created_at IS '创建时间';
COMMENT ON COLUMN shared.admin_identity_sync_run.finished_at IS '读取或应用完成时间';
COMMENT ON COLUMN shared.admin_identity_sync_item.object_type IS 'user 后台账号或 department 部门';
COMMENT ON COLUMN shared.admin_identity_sync_item.external_id IS '来源内稳定对象 ID，改名移动不改变绑定';
COMMENT ON COLUMN shared.admin_identity_sync_item.name IS '显示名称';
COMMENT ON COLUMN shared.admin_identity_sync_item.action IS 'create、update、revoke、conflict、skip';
COMMENT ON COLUMN shared.admin_identity_sync_item.reason IS '脱敏后的冲突或状态原因';
COMMENT ON COLUMN shared.admin_identity_sync_item.created_at IS '创建时间';
COMMENT ON COLUMN shared.admin_identity_sync_item.text_params IS 'reason 的参数：说明存翻译编码，读出时按查看人的语言渲染';
COMMENT ON COLUMN shared.admin_identity_ticket.source_id IS '同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除';
COMMENT ON COLUMN shared.admin_identity_ticket.source_version IS '本次身份验证或同步绑定的来源配置版本';
COMMENT ON COLUMN shared.admin_identity_ticket.state_hash IS 'OAuth/OIDC state 或 SAML RelayState 的 SHA-256 摘要';
COMMENT ON COLUMN shared.admin_identity_ticket.browser_hash IS 'HttpOnly 浏览器 nonce 的 SHA-256 摘要';
COMMENT ON COLUMN shared.admin_identity_ticket.expires_at IS '浏览器登录请求截止时间，五分钟后失效';
COMMENT ON COLUMN shared.admin_identity_ticket.created_at IS '创建时间';
COMMENT ON COLUMN shared.admin_identity_ticket.payload IS 'SAML 已验证身份的加密临时快照；租户和票据 ID 绑定，OAuth/OIDC 留空，随票据消费或过期删除';

-- Member authentication: current tenant schema.
COMMENT ON COLUMN shared.tenant_member.local_login_enabled IS '仅允许已设置本地密码的会员通过密码登录；第三方与短信新会员默认关闭';
COMMENT ON COLUMN shared.tenant_member.terms_version IS '注册时同意的用户协议版本（协议内容的最后修改时间）；后台创建的会员为空';
COMMENT ON COLUMN shared.tenant_member.privacy_version IS '注册时同意的隐私政策版本（政策内容的最后修改时间）；后台创建的会员为空';
COMMENT ON COLUMN shared.tenant_member.legal_accepted_at IS '注册时同意用户协议和隐私政策的时间；后台创建的会员为空';
COMMENT ON COLUMN shared.tenant_member.email_verified_at IS '会员在会员中心用邮箱验证码验证当前邮箱的时间；为空表示未验证，后台或导入修改邮箱时清空';

CREATE TABLE shared.tenant_member_oauth_provider (
id bigint NOT NULL, tenant_id varchar(32) NOT NULL,
provider varchar(24) NOT NULL CHECK(provider IN ('wechat_open','wechat_mp','qq','douyin','alipay','github','google','apple')),
mode varchar(16) NOT NULL DEFAULT 'disabled' CHECK(mode IN ('disabled','platform','custom')),
platform_app_id bigint NOT NULL DEFAULT 0 CHECK(platform_app_id>=0),
client_id varchar(256) NOT NULL DEFAULT '',
identity_namespace varchar(512) NOT NULL DEFAULT '',
credentials_cipher text NOT NULL DEFAULT '',
status smallint NOT NULL DEFAULT 2 CHECK(status IN (1,2)),
version bigint NOT NULL DEFAULT 1 CHECK(version>0),
security_version bigint NOT NULL DEFAULT 1 CHECK(security_version>0),
allow_registration boolean NOT NULL DEFAULT false,
is_primary boolean NOT NULL DEFAULT true,
migration_until timestamptz,
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
CHECK(mode<>'platform' OR platform_app_id>0),
PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.tenant_member_oauth_provider IS '租户会员第三方配置；平台应用为强关联，自有凭据按租户与记录加密';

COMMENT ON COLUMN shared.tenant_member_oauth_provider.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_oauth_provider ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_oauth_provider FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_oauth_provider ON shared.tenant_member_oauth_provider USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.tenant_member_identity (
id bigint NOT NULL, tenant_id varchar(32) NOT NULL,
member_id bigint NOT NULL,
provider varchar(24) NOT NULL CHECK(provider IN ('wechat_open','wechat_mp','qq','douyin','alipay','github','google','apple')),
identity_namespace varchar(512) NOT NULL,
subject varchar(512) COLLATE "C" NOT NULL,
union_subject varchar(512) NOT NULL DEFAULT '',
status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN ('active','unlinked','blocked','member_deleted')),
last_provider_id bigint NOT NULL,
upstream_grant_id bigint NOT NULL DEFAULT 0,
security_version bigint NOT NULL DEFAULT 1 CHECK(security_version>0),
display_name varchar(100) NOT NULL DEFAULT '',
credential_cipher text NOT NULL DEFAULT '',
last_authenticated_at timestamptz,
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
released_at timestamptz,
PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.tenant_member_identity IS '外部身份到本租户会员的强关系；封禁与删除保留拒绝复用标记';
COMMENT ON COLUMN shared.tenant_member_identity.released_at IS '会员删除满 30 天后释放这个第三方账号的时间：释放后不再占用，可以绑定给新会员，回收站恢复会员时没被别人绑定才能恢复；为空表示未释放';

COMMENT ON COLUMN shared.tenant_member_identity.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_identity ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_identity FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_identity ON shared.tenant_member_identity USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.tenant_member_oauth_flow (
id bigint NOT NULL, tenant_id varchar(32) NOT NULL,
provider_id bigint NOT NULL,
config_version bigint NOT NULL, platform_app_version bigint NOT NULL DEFAULT 0,
state_hash varchar(64) NOT NULL,
browser_hash varchar(64) NOT NULL DEFAULT '', completion_challenge varchar(64) NOT NULL,
entry_hash varchar(64) NOT NULL, result_hash varchar(64) NOT NULL DEFAULT '',
purpose varchar(24) NOT NULL CHECK(purpose IN ('login','bind','reauth','test')),
scene varchar(24) NOT NULL, member_id bigint NOT NULL DEFAULT 0, session_version bigint NOT NULL DEFAULT 0,
session_hash varchar(64) NOT NULL DEFAULT '', qr_session_id bigint NOT NULL DEFAULT 0,
origin varchar(512) NOT NULL, return_path varchar(128) NOT NULL DEFAULT '/auth/member/callback',
status varchar(40) NOT NULL DEFAULT 'created' CHECK(status IN ('created','started','callback_received','exchanging','verified','awaiting_registration_confirmation','completed','failed','expired')),
private_cipher text NOT NULL,
expires_at timestamptz NOT NULL, result_expires_at timestamptz,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,state_hash), UNIQUE(tenant_id,entry_hash),
PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.tenant_member_oauth_flow IS '短期会员授权状态机；浏览器证明与应用版本绑定；结果及私有状态加密';

COMMENT ON COLUMN shared.tenant_member_oauth_flow.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_oauth_flow ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_oauth_flow FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_oauth_flow ON shared.tenant_member_oauth_flow USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.tenant_member_identity_event (
id bigint NOT NULL, tenant_id varchar(32) NOT NULL,
member_id bigint NOT NULL DEFAULT 0, identity_id bigint NOT NULL DEFAULT 0,
provider varchar(24) NOT NULL DEFAULT '', action varchar(40) NOT NULL, result_code varchar(64) NOT NULL DEFAULT '',
trace_id varchar(128) NOT NULL DEFAULT '', event_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON COLUMN shared.tenant_member_identity_event.event_at IS '经供应商签名验证的事件时间；撤销时间水位使用，普通审计允许为空';
COMMENT ON TABLE shared.tenant_member_identity_event IS '会员认证审计历史快照；身份和会员允许后续失联，禁止凭据与完整号码';

COMMENT ON COLUMN shared.tenant_member_identity_event.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_identity_event ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_identity_event FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_identity_event ON shared.tenant_member_identity_event USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.tenant_member_oauth_revoke_task (
id bigint NOT NULL, tenant_id varchar(32) NOT NULL,
identity_id bigint NOT NULL DEFAULT 0, grant_id bigint NOT NULL DEFAULT 0,
provider_id bigint NOT NULL, generation bigint NOT NULL DEFAULT 1,
idempotency_key varchar(128) NOT NULL,
status varchar(16) NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','running','done','failed')),
credential_cipher text NOT NULL, attempts integer NOT NULL DEFAULT 0 CHECK(attempts>=0),
next_attempt_at timestamptz NOT NULL DEFAULT now(), lease_until timestamptz,
last_error_code varchar(64) NOT NULL DEFAULT '',
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,idempotency_key),
PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.tenant_member_oauth_revoke_task IS '上游撤销队列；本地解绑先提交；共享授权强关联以世代协调';

COMMENT ON COLUMN shared.tenant_member_oauth_revoke_task.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_oauth_revoke_task ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_oauth_revoke_task FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_oauth_revoke_task ON shared.tenant_member_oauth_revoke_task USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.tenant_member_qr_session (
id bigint NOT NULL, tenant_id varchar(32) NOT NULL,
provider_id bigint NOT NULL, config_version bigint NOT NULL,
scan_ticket_hash varchar(64) NOT NULL, poll_proof_hash varchar(64) NOT NULL, completion_challenge varchar(64) NOT NULL,
approved_flow_id bigint NOT NULL DEFAULT 0,
origin varchar(512) NOT NULL, device_hint varchar(200) NOT NULL DEFAULT '', display_code varchar(8) NOT NULL,
status varchar(16) NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','completed','cancelled','expired','registering')),
expires_at timestamptz NOT NULL, consumed_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,scan_ticket_hash),
PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.tenant_member_qr_session IS '电脑扫码父会话；手机独立授权，只允许批准一次，目标电脑一次性消费';

COMMENT ON COLUMN shared.tenant_member_qr_session.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_qr_session ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_qr_session FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_qr_session ON shared.tenant_member_qr_session USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.tenant_member_phone_identity (
id bigint NOT NULL, tenant_id varchar(32) NOT NULL,
member_id bigint NOT NULL, phone_cipher text NOT NULL, phone_hash varchar(64) NOT NULL,
hash_key_version varchar(64) NOT NULL, phone_masked varchar(32) NOT NULL,
status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN ('active','unlinked','blocked','member_deleted')),
verified_at timestamptz NOT NULL, security_version bigint NOT NULL DEFAULT 1 CHECK(security_version>0),
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
released_at timestamptz,
PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.tenant_member_phone_identity IS '已验证登录手机号强关联；联系资料修改不能改变本表';
COMMENT ON COLUMN shared.tenant_member_phone_identity.released_at IS '会员删除满 30 天后释放这个登录手机号的时间：释放后不再占用，可以给新会员注册或绑定，回收站恢复会员时没被别人用上才能恢复；为空表示未释放';

COMMENT ON COLUMN shared.tenant_member_phone_identity.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_phone_identity ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_phone_identity FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_phone_identity ON shared.tenant_member_phone_identity USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.tenant_member_sms_challenge (
id bigint NOT NULL, tenant_id varchar(32) NOT NULL,
phone_hash varchar(64) NOT NULL, key_version varchar(64) NOT NULL,
phone_cipher text NOT NULL, purpose varchar(24) NOT NULL CHECK(purpose IN ('login','bind_phone','change_phone','reauth')),
generation bigint NOT NULL CHECK(generation>0), code_mac varchar(64) NOT NULL,
browser_challenge varchar(64) NOT NULL,
member_id bigint NOT NULL DEFAULT 0, session_version bigint NOT NULL DEFAULT 0, session_hash varchar(64) NOT NULL DEFAULT '',
config_version bigint NOT NULL,
attempts integer NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 10),
request_id varchar(64) NOT NULL, send_log_id bigint NOT NULL DEFAULT 0,
delivery_status varchar(16) NOT NULL DEFAULT 'sending' CHECK(delivery_status IN ('sending','sent','failed','unknown')),
status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN ('active','verified','completed','expired','failed')),
operation_hash varchar(64) NOT NULL DEFAULT '',
expires_at timestamptz NOT NULL, consumed_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,request_id),
PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.tenant_member_sms_challenge IS '一次性验证码挑战；MAC 不可枚举，错误计数必须提交，明文码永不保存';

COMMENT ON COLUMN shared.tenant_member_sms_challenge.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_sms_challenge ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_sms_challenge FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_sms_challenge ON shared.tenant_member_sms_challenge USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.tenant_member_operation_grant (
id bigint NOT NULL, tenant_id varchar(32) NOT NULL,
member_id bigint NOT NULL, session_version bigint NOT NULL, session_hash varchar(64) NOT NULL,
proof_hash varchar(64) NOT NULL, action varchar(32) NOT NULL, source_kind varchar(16) NOT NULL,
source_id bigint NOT NULL DEFAULT 0, target_hash varchar(64) NOT NULL DEFAULT '',
expires_at timestamptz NOT NULL, consumed_at timestamptz,
UNIQUE(tenant_id,proof_hash),
PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.tenant_member_operation_grant IS '一次性凭据变更许可；绑定当前会员和会话，验证入口仅可用于指定操作';

COMMENT ON COLUMN shared.tenant_member_operation_grant.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_operation_grant ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_operation_grant FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_tenant_member_operation_grant ON shared.tenant_member_operation_grant USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE UNIQUE INDEX IF NOT EXISTS uk_member_oauth_primary ON shared.tenant_member_oauth_provider(tenant_id,provider) WHERE is_primary;
-- 删除满 30 天的会员的第三方账号和登录手机号释放（released_at 不为空）后不再占用，见 tenant_member.released_at。
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_identity_subject ON shared.tenant_member_identity(tenant_id,provider,identity_namespace,subject) WHERE status<>'unlinked' AND released_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_identity_account ON shared.tenant_member_identity(tenant_id,member_id,provider,identity_namespace) WHERE status='active';
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_phone_subject ON shared.tenant_member_phone_identity(tenant_id,phone_hash) WHERE status<>'unlinked' AND released_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_phone_account ON shared.tenant_member_phone_identity(tenant_id,member_id) WHERE status='active';
CREATE INDEX IF NOT EXISTS idx_tenant_member_oauth_flow_expiry ON shared.tenant_member_oauth_flow(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_qr_session_expiry ON shared.tenant_member_qr_session(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_sms_challenge_expiry ON shared.tenant_member_sms_challenge(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_operation_grant_expiry ON shared.tenant_member_operation_grant(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_member_identity_events_retention ON shared.tenant_member_identity_event(tenant_id,created_at,id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_member_identity_event_watermark ON shared.tenant_member_identity_event(tenant_id,provider,action,result_code) WHERE identity_id=0 AND action IN ('consent_watermark','deleted_watermark');
CREATE INDEX IF NOT EXISTS idx_member_identity_event_receipt ON shared.tenant_member_identity_event(tenant_id,identity_id,result_code) WHERE action='upstream_event';
CREATE INDEX IF NOT EXISTS idx_member_revoke_schedule ON shared.tenant_member_oauth_revoke_task(tenant_id,status,next_attempt_at,id);
CREATE INDEX IF NOT EXISTS idx_member_sms_phone_generation ON shared.tenant_member_sms_challenge(tenant_id,phone_hash,purpose,generation DESC);
CREATE INDEX IF NOT EXISTS idx_member_identity_provider ON shared.tenant_member_identity(tenant_id,last_provider_id,status,id);
-- 门户「账号安全」列会员的登录方式；uk_member_identity_account 只收 active 的。
CREATE INDEX idx_member_identity_member ON shared.tenant_member_identity USING btree (tenant_id, member_id);

-- 「登录配置」「登录应用」及其操作权限只预授平台超级管理员。
INSERT INTO shared.admin_role_menu(id,tenant_id,role_id,menu_id,created_at) SELECT 23000000+m.id,'default',r.id,m.id,NOW() FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (2300,2301,23010,23011,23012,23013,23014,23015,23016,23017,23018,23019) AND NOT EXISTS(SELECT 1 FROM shared.admin_role_menu rm WHERE rm.tenant_id='default' AND rm.role_id=r.id AND rm.menu_id=m.id AND rm.deleted_at IS NULL) ;

-- APIs remain closed until explicitly registered and enabled in the admin UI.
CREATE TABLE shared.open_api_registration (
    id bigint NOT NULL,
    tenant_id varchar(64) NOT NULL,
    code varchar(128) NOT NULL,
    name varchar(100) NOT NULL,
    name_en varchar(150) NOT NULL DEFAULT '',
    status smallint NOT NULL DEFAULT 2 CHECK (status IN (1,2)),
    auth_mode varchar(16) NOT NULL DEFAULT 'token' CHECK (auth_mode IN ('token','public')),
    public_key varchar(64) NOT NULL,
    job_id bigint NOT NULL DEFAULT 0 CHECK (job_id >= 0),
    developer_visible boolean NOT NULL DEFAULT false,
    remark varchar(500) NOT NULL DEFAULT '',
    created_by bigint NOT NULL DEFAULT 0,
    updated_by bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (tenant_id, code),
    UNIQUE (tenant_id, public_key),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
CREATE TABLE shared.open_api_developer (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    member_id bigint NOT NULL,
    display_name character varying(100) NOT NULL,
    contact_name character varying(100) DEFAULT ''::character varying NOT NULL,
    website character varying(255) DEFAULT ''::character varying NOT NULL,
    agreement_version character varying(32) DEFAULT ''::character varying NOT NULL,
    agreement_accepted_at timestamp with time zone,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint DEFAULT 0 NOT NULL,
    updated_by bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    CONSTRAINT open_api_developer_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_open_api_developer_member CHECK (member_id > 0),
    CONSTRAINT chk_open_api_developer_status CHECK (status IN (1, 2))
) PARTITION BY LIST (tenant_id);
CREATE UNIQUE INDEX uk_open_api_developer_member ON shared.open_api_developer USING btree (tenant_id, member_id);
CREATE TABLE shared.open_api_app (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(100) NOT NULL,
    description character varying(500) DEFAULT ''::character varying NOT NULL,
    owner_type character varying(16) NOT NULL,
    developer_id bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'pending'::character varying NOT NULL,
    api_codes jsonb DEFAULT '[]'::jsonb NOT NULL,
    job_id bigint DEFAULT 0 NOT NULL,
    ip_allowlist jsonb DEFAULT '[]'::jsonb NOT NULL,
    ip_allowlist_required boolean DEFAULT false NOT NULL,
    rate_limit_per_minute integer DEFAULT 6000 NOT NULL,
    daily_quota bigint DEFAULT 0 NOT NULL,
    pending_api_codes jsonb DEFAULT '[]'::jsonb NOT NULL,
    pending_reason character varying(500) DEFAULT ''::character varying NOT NULL,
    pending_at timestamp with time zone,
    review_remark character varying(500) DEFAULT ''::character varying NOT NULL,
    reviewed_by bigint DEFAULT 0 NOT NULL,
    reviewed_at timestamp with time zone,
    contact_email character varying(160) DEFAULT ''::character varying NOT NULL,
    last_used_at timestamp with time zone,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint DEFAULT 0 NOT NULL,
    updated_by bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    CONSTRAINT open_api_app_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_open_api_app_owner CHECK ((owner_type = 'tenant' AND developer_id = 0) OR (owner_type = 'developer' AND developer_id > 0)),
    CONSTRAINT chk_open_api_app_status CHECK (status IN ('pending', 'active', 'disabled', 'rejected')),
    CONSTRAINT chk_open_api_app_arrays CHECK (jsonb_typeof(api_codes) = 'array' AND jsonb_typeof(ip_allowlist) = 'array' AND jsonb_typeof(pending_api_codes) = 'array'),
    CONSTRAINT chk_open_api_app_scope CHECK (job_id >= 0),
    CONSTRAINT chk_open_api_app_rate CHECK (rate_limit_per_minute BETWEEN 1 AND 6000),
    CONSTRAINT chk_open_api_app_quota CHECK (daily_quota BETWEEN 0 AND 8640000)
) PARTITION BY LIST (tenant_id);
CREATE INDEX idx_open_api_app_developer ON shared.open_api_app USING btree (tenant_id, developer_id);
CREATE INDEX idx_open_api_app_status ON shared.open_api_app USING btree (tenant_id, status);
CREATE TABLE shared.open_api_token (
    id bigint NOT NULL,
    tenant_id varchar(64) NOT NULL,
    app_id bigint NOT NULL CHECK (app_id > 0),
    name varchar(100) NOT NULL,
    token_key varchar(64) NOT NULL,
    secret_hash varchar(64) NOT NULL,
    status smallint NOT NULL DEFAULT 1 CHECK (status IN (1,2)),
    expires_at timestamptz,
    last_used_at timestamptz,
    expiry_reminded smallint NOT NULL DEFAULT 0 CHECK (expiry_reminded IN (0,7,30)),
    remark varchar(500) NOT NULL DEFAULT '',
    created_by bigint NOT NULL DEFAULT 0,
    created_by_member bigint NOT NULL DEFAULT 0,
    updated_by bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (tenant_id, token_key),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
CREATE INDEX idx_open_api_token_app ON shared.open_api_token (tenant_id, app_id);
CREATE TABLE shared.open_api_call_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    app_id bigint DEFAULT 0 NOT NULL,
    token_key character varying(64) DEFAULT ''::character varying NOT NULL,
    registration_id bigint DEFAULT 0 NOT NULL,
    api_code character varying(128) DEFAULT ''::character varying NOT NULL,
    method character varying(16) DEFAULT ''::character varying NOT NULL,
    path character varying(512) DEFAULT ''::character varying NOT NULL,
    client_ip character varying(64) DEFAULT ''::character varying NOT NULL,
    user_agent character varying(512) DEFAULT ''::character varying NOT NULL,
    http_status smallint DEFAULT 0 NOT NULL,
    result character varying(16) NOT NULL,
    reason character varying(64) DEFAULT ''::character varying NOT NULL,
    duration_ms integer DEFAULT 0 NOT NULL,
    trace_id character varying(128) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT open_api_call_log_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_open_api_call_log_result CHECK (result IN ('ok', 'denied', 'limited', 'error'))
) PARTITION BY LIST (tenant_id);
CREATE INDEX idx_open_api_call_log_time ON shared.open_api_call_log USING btree (tenant_id, created_at DESC, id DESC);
CREATE INDEX idx_open_api_call_log_app ON shared.open_api_call_log USING btree (tenant_id, app_id, created_at DESC);
CREATE INDEX idx_open_api_call_log_trace ON shared.open_api_call_log USING btree (tenant_id, trace_id);
CREATE TABLE shared.open_api_usage_daily (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    stat_date date NOT NULL,
    app_id bigint DEFAULT 0 NOT NULL,
    api_code character varying(128) NOT NULL,
    total bigint DEFAULT 0 NOT NULL,
    ok bigint DEFAULT 0 NOT NULL,
    denied bigint DEFAULT 0 NOT NULL,
    limited bigint DEFAULT 0 NOT NULL,
    error bigint DEFAULT 0 NOT NULL,
    duration_ms_sum bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    CONSTRAINT open_api_usage_daily_pkey PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
CREATE UNIQUE INDEX uk_open_api_usage_daily_key ON shared.open_api_usage_daily USING btree (tenant_id, stat_date, app_id, api_code);
CREATE INDEX idx_open_api_usage_daily_app ON shared.open_api_usage_daily USING btree (tenant_id, app_id, stat_date);
COMMENT ON TABLE shared.open_api_registration IS '本租户开放接口发布记录；未注册或停用时默认拒绝调用';
COMMENT ON TABLE shared.open_api_developer IS '第三方开发者资料：租户会员填写资料并同意开发者协议后成为开发者';
COMMENT ON TABLE shared.open_api_app IS '开放接口的调用方（应用）：授权、业务范围、IP 白名单、限流和配额都在应用上';
COMMENT ON TABLE shared.open_api_token IS '应用的 API Token；明文仅签发时展示，停用和轮换实时生效';
COMMENT ON TABLE shared.open_api_call_log IS '开放接口调用日志；只追加，按保留天数清理';
COMMENT ON TABLE shared.open_api_usage_daily IS '开放接口按应用、接口、UTC 自然日汇总的调用次数';
COMMENT ON COLUMN shared.open_api_token.app_id IS '所属应用，同租户强引用；删除应用时同事务删除';
COMMENT ON COLUMN shared.open_api_token.secret_hash IS '高熵随机 Token 的 SHA-256 摘要，禁止向接口返回';
COMMENT ON COLUMN shared.open_api_token.expiry_reminded IS '已发的到期提醒档位：0 未提醒，30、7 为到期前天数';
COMMENT ON COLUMN shared.open_api_token.created_by_member IS '开发者签发时的会员 ID，弱引用；管理员签发时为 0';
COMMENT ON COLUMN shared.open_api_registration.public_key IS '公开地址选择器，不是凭证；仅公开并启用时允许使用';
COMMENT ON COLUMN shared.open_api_registration.developer_visible IS '开发者可申请：出现在开发者门户的文档和申请清单里';
ALTER TABLE shared.open_api_registration ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.open_api_registration FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_open_api_registration ON shared.open_api_registration
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
COMMENT ON COLUMN shared.open_api_registration.created_by IS '操作人弱引用；允许系统值 0 或人员删除后失联';
COMMENT ON COLUMN shared.open_api_registration.updated_by IS '最后操作人弱引用；允许系统值 0 或人员删除后失联';
ALTER TABLE shared.open_api_token ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.open_api_token FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_open_api_token ON shared.open_api_token
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
COMMENT ON COLUMN shared.open_api_token.created_by IS '操作人弱引用；允许系统值 0 或人员删除后失联';
COMMENT ON COLUMN shared.open_api_token.updated_by IS '最后操作人弱引用；允许系统值 0 或人员删除后失联';
COMMENT ON COLUMN shared.open_api_registration.job_id IS '同租户任务权限引用；0 表示未配置，失效或失联拒绝执行';
ALTER TABLE shared.open_api_developer ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_open_api_developer ON shared.open_api_developer USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.open_api_developer FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.open_api_app ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_open_api_app ON shared.open_api_app USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.open_api_app FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.open_api_call_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_open_api_call_log ON shared.open_api_call_log USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.open_api_call_log FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.open_api_usage_daily ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_open_api_usage_daily ON shared.open_api_usage_daily USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.open_api_usage_daily FORCE ROW LEVEL SECURITY;
COMMENT ON COLUMN shared.open_api_developer.member_id IS '租户会员，可撤销引用：会员停用或删除后开发者的应用全部拒绝调用，资料保留';
COMMENT ON COLUMN shared.open_api_developer.agreement_version IS '同意的开发者协议版本';
COMMENT ON COLUMN shared.open_api_developer.status IS '1 启用、2 停用；停用后开发者的应用全部拒绝调用';
COMMENT ON COLUMN shared.open_api_developer.created_by IS '操作人弱引用；开发者自己填写时为 0';
COMMENT ON COLUMN shared.open_api_developer.updated_by IS '最后操作的管理员弱引用；开发者自己修改时为 0';
COMMENT ON COLUMN shared.open_api_app.owner_type IS '应用类型：tenant 自有应用，developer 开发者应用';
COMMENT ON COLUMN shared.open_api_app.developer_id IS '所属开发者，同租户强引用；自有应用为 0';
COMMENT ON COLUMN shared.open_api_app.status IS 'pending 待审批、active 已启用、disabled 已停用、rejected 已驳回';
COMMENT ON COLUMN shared.open_api_app.api_codes IS '授权的接口代码数组';
COMMENT ON COLUMN shared.open_api_app.job_id IS '同租户任务权限引用；0 表示未配置，失效或失联拒绝执行';
COMMENT ON COLUMN shared.open_api_app.ip_allowlist IS '来源 IP 白名单（地址或 CIDR），为空不限，最多 50 条';
COMMENT ON COLUMN shared.open_api_app.ip_allowlist_required IS '管理员要求必须设 IP 白名单';
COMMENT ON COLUMN shared.open_api_app.rate_limit_per_minute IS '每分钟调用额度，1–6000';
COMMENT ON COLUMN shared.open_api_app.daily_quota IS '每个 UTC 自然日的调用配额，0 不限';
COMMENT ON COLUMN shared.open_api_app.pending_api_codes IS '待审批的申请接口；非空表示有待审批的应用申请或授权申请';
COMMENT ON COLUMN shared.open_api_app.pending_reason IS '申请理由';
COMMENT ON COLUMN shared.open_api_app.review_remark IS '最近一次审批意见；驳回时必填';
COMMENT ON COLUMN shared.open_api_app.reviewed_by IS '最近一次审批人弱引用';
COMMENT ON COLUMN shared.open_api_app.contact_email IS '自有应用的负责人邮箱，接收 Token 到期提醒';
COMMENT ON COLUMN shared.open_api_app.created_by IS '操作人弱引用；开发者创建时为 0';
COMMENT ON COLUMN shared.open_api_app.updated_by IS '最后操作的管理员弱引用；开发者修改时为 0';
COMMENT ON COLUMN shared.open_api_call_log.app_id IS '调用方应用，允许失联的弱引用；公开接口为 0';
COMMENT ON COLUMN shared.open_api_call_log.token_key IS 'Token 的 Key ID，不含密钥';
COMMENT ON COLUMN shared.open_api_call_log.registration_id IS '接口注册记录，允许失联的弱引用';
COMMENT ON COLUMN shared.open_api_call_log.path IS '实际请求路径，不含查询串';
COMMENT ON COLUMN shared.open_api_call_log.result IS 'ok 通过、denied 被拒、limited 限流或配额、error 业务出错';
COMMENT ON COLUMN shared.open_api_call_log.reason IS '被拒原因编码，通过时为空';
COMMENT ON COLUMN shared.open_api_usage_daily.stat_date IS 'UTC 自然日';
COMMENT ON COLUMN shared.open_api_usage_daily.app_id IS '调用方应用，允许失联的弱引用；公开接口为 0';
INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(1800,'default',0,1,'0/','APIManagement','menu.seed.APIManagement','/api-management','','lucide:plug-zap',1,'',1,10),
(1801,'default',1800,2,'0/1800/','APIRegistry','menu.seed.APIRegistry','/api-management/apis','#/views/api-management/apis/index.vue','lucide:code-xml',2,'open-api:api:list',1,1),
(1803,'default',1800,2,'0/1800/','APIApps','menu.seed.APIApps','/api-management/apps','#/views/api-management/apps/index.vue','lucide:app-window',2,'open-api:app:list',1,2),
(1804,'default',1800,2,'0/1800/','APICallLogs','menu.seed.APICallLogs','/api-management/logs','#/views/api-management/call-logs/index.vue','lucide:scroll-text',2,'open-api:log:list',1,3),
(18011,'default',1801,3,'0/1800/1801/','APIManage','menu.seed.APIManage','','','',3,'open-api:api:manage',1,1),
(18012,'default',1801,3,'0/1800/1801/','APIPublish','menu.seed.APIPublish','','','',3,'open-api:api:publish',1,2),
(18031,'default',1803,3,'0/1800/1803/','APIAppManage','menu.seed.APIAppManage','','','',3,'open-api:app:manage',1,1),
(18032,'default',1803,3,'0/1800/1803/','APIAppReview','menu.seed.APIAppReview','','','',3,'open-api:app:review',1,2);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at)
SELECT 1800000+m.id, 'default', r.id, m.id, CURRENT_TIMESTAMP FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (1800,1801,1803,1804,18011,18012,18031,18032);

INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) VALUES (18010,'default',1801,3,'0/1800/1801/','APIList','menu.seed.APIList',3,'open-api:api:list',1,0);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1818010,'default',id,18010,CURRENT_TIMESTAMP FROM shared.admin_role WHERE tenant_id='default' AND code='superadmin' AND deleted_at IS NULL;

INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) VALUES (18030,'default',1803,3,'0/1800/1803/','APIAppList','menu.seed.APIAppList',3,'open-api:app:list',1,0);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1818030,'default',id,18030,CURRENT_TIMESTAMP FROM shared.admin_role WHERE tenant_id='default' AND code='superadmin' AND deleted_at IS NULL;

INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) VALUES (18040,'default',1804,3,'0/1800/1804/','APICallLogList','menu.seed.APICallLogList',3,'open-api:log:list',1,0);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1818040,'default',id,18040,CURRENT_TIMESTAMP FROM shared.admin_role WHERE tenant_id='default' AND code='superadmin' AND deleted_at IS NULL;

COMMENT ON COLUMN shared.admin_notice.source_kind IS '通知来源分类：公告、系统提醒或任务告警';
COMMENT ON COLUMN shared.admin_notice.source_key IS '系统事件幂等标识，弱引用；允许源事件清理后失联';
COMMENT ON COLUMN shared.admin_notice.delivery_settings IS '首次发布的渠道与短信模板变量配置；发布后修改不重复投递，补发时按它投递';
CREATE UNIQUE INDEX admin_notice_source_once_idx ON shared.admin_notice(tenant_id,source_kind,source_key) WHERE source_key<>'';
-- 收件箱按 COALESCE(published_at, created_at) 倒序分页，表达式要和代码一致；按分类筛选用这条，不筛用下面那条。
CREATE INDEX idx_admin_notice_inbox_category ON shared.admin_notice USING btree (tenant_id, source_kind, (COALESCE(published_at, created_at)) DESC, id DESC) WHERE (deleted_at IS NULL AND status = 1);
CREATE INDEX idx_admin_notice_inbox ON shared.admin_notice USING btree (tenant_id, (COALESCE(published_at, created_at)) DESC, id DESC) WHERE (deleted_at IS NULL AND status = 1);
CREATE TABLE shared.notification_channel (
    id bigint NOT NULL,
    tenant_id character varying(32) NOT NULL,
    channel character varying(16) NOT NULL CHECK (channel IN ('email','sms','telegram','feishu','lark','wecom','dingtalk','webhook')),
    status smallint DEFAULT 2 NOT NULL CHECK (status IN (1,2)),
    settings jsonb NOT NULL CHECK (jsonb_typeof(settings)='object'),
    created_by bigint,
    updated_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT notification_channel_tenant_kind_key UNIQUE (tenant_id,channel),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
CREATE TABLE shared.notification_delivery (
    id bigint NOT NULL,
    tenant_id character varying(32) NOT NULL,
    notice_id bigint NOT NULL,
    user_id bigint NOT NULL,
    title character varying(128) NOT NULL,
    user_name character varying(100) DEFAULT '' NOT NULL,
    channel character varying(16) NOT NULL CHECK (channel IN ('email','sms','telegram','feishu','lark','wecom','dingtalk','webhook')),
    receiver_masked character varying(200) DEFAULT '' NOT NULL,
    target_key character varying(64) DEFAULT '' NOT NULL,
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload)='object'),
    status character varying(16) DEFAULT 'queued' NOT NULL CHECK (status IN ('queued','sending','sent','failed','unknown','cancelled')),
    attempts integer DEFAULT 0 NOT NULL CHECK (attempts>=0),
    scheduled_at timestamp with time zone DEFAULT now() NOT NULL,
    lease_until timestamp with time zone,
    sent_at timestamp with time zone,
    error character varying(200) DEFAULT '' NOT NULL,
    text_params jsonb DEFAULT '{}' NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT notification_delivery_once_key UNIQUE (tenant_id,notice_id,user_id,channel,target_key),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
CREATE INDEX notification_delivery_claim_idx ON shared.notification_delivery(tenant_id,status,id);
-- 投递记录列表按时间倒序分页（反向扫），保留期清理按时间正序取最旧的。
CREATE INDEX idx_notification_delivery_created ON shared.notification_delivery USING btree (tenant_id, created_at, id);
-- 公告列表按公告统计各状态的投递条数：状态放进索引，只读索引就能数，不用读带加密载荷的整行（100 万条从 0.7 秒降到 0.08 秒）。
CREATE INDEX idx_notification_delivery_notice ON shared.notification_delivery USING btree (tenant_id, notice_id, status);
CREATE INDEX notification_delivery_lease_idx ON shared.notification_delivery(tenant_id,lease_until,id) WHERE status='sending';
-- 模糊搜索（ILIKE '%关键字%'）用的 trigram 索引：普通索引用不上前后都带 % 的搜索，没有它只能把这个租户的行全扫一遍。
-- 投递记录按关键字搜（title ILIKE 或 user_name ILIKE），常同时按渠道、状态筛：渠道、状态放进同一个 GIN 索引（btree_gin），
-- 在索引里和关键字一起求交，不用取出全部关键字命中再逐行回表筛（1000 万条的租户从 2 秒降到 24 毫秒）。
CREATE INDEX idx_notification_delivery_title_trgm ON shared.notification_delivery USING gin (title gin_trgm_ops, channel, status);
CREATE INDEX idx_notification_delivery_user_name_trgm ON shared.notification_delivery USING gin (user_name gin_trgm_ops, channel, status);
COMMENT ON TABLE shared.notification_channel IS '租户通知渠道配置，配置整体加密；通过专用功能权限管理';
COMMENT ON TABLE shared.notification_delivery IS '通知外部投递历史及持久化队列；终态默认保留90天，按租户分批清理';
COMMENT ON COLUMN shared.notification_channel.settings IS '加密的SMTP、短信、机器人（群机器人地址、机器人应用两种，各自启停）或Webhook配置；密钥和完整网关URL不回显';
COMMENT ON COLUMN shared.notification_delivery.notice_id IS '消息历史快照引用，可失联；发送前校验消息有效，删除消息取消排队';
COMMENT ON COLUMN shared.notification_delivery.user_id IS '历史收件用户；发到群或 Webhook 时为0，每条通知每个目的地只发送一次';
COMMENT ON COLUMN shared.notification_delivery.target_key IS '机器人渠道的目的地标识（群机器人地址、群或私信的人），不含地址和密钥；发送时配置里已没有这个目的地就取消。其他渠道为空';
COMMENT ON COLUMN shared.notification_delivery.scheduled_at IS '最早发送时间；机器人被限速时往后推，不计入发送次数';
COMMENT ON COLUMN shared.notification_delivery.text_params IS 'error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染';
COMMENT ON COLUMN shared.notification_delivery.payload IS '加密的接收地址、内容和短信模板变量快照；模板为可失联引用，发送时重新校验';
COMMENT ON COLUMN shared.notification_delivery.receiver_masked IS '收件地址脱敏快照，真实地址仅存于加密载荷';
COMMENT ON COLUMN shared.notification_delivery.status IS 'queued排队，sending发送中，sent已交供应商，failed明确失败，unknown结果待确认，cancelled取消';
ALTER TABLE shared.notification_channel ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.notification_channel FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_notification_channel ON shared.notification_channel USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
COMMENT ON COLUMN shared.notification_channel.created_by IS '操作人弱引用，允许系统0或人员清理后失联';
ALTER TABLE shared.notification_delivery ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.notification_delivery FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_notification_delivery ON shared.notification_delivery USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
COMMENT ON COLUMN shared.notification_delivery.created_by IS '操作人弱引用，允许系统0或人员清理后失联';
COMMENT ON COLUMN shared.notification_channel.updated_by IS '最后操作人弱引用，允许人员清理后失联';
INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(1900,'default',0,1,'0/','NotificationCenter','menu.seed.NotificationCenter','/notification-center','','lucide:bell',1,'',1,15),
(1901,'default',1907,3,'0/1900/1907/','NotificationDeliveries','menu.seed.NotificationDeliveries','/notification-center/deliveries/notifications','#/views/notification-center/index.vue','lucide:send',2,'notification:delivery:list',1,1),
(1902,'default',1900,2,'0/1900/','NotificationChannels','menu.seed.NotificationChannels','/notification-center/channels','#/views/notification-center/channels.vue','lucide:radio',2,'notification:channel:list',1,3),
(19010,'default',1901,4,'0/1900/1907/1901/','NotificationDeliveryList','menu.seed.NotificationDeliveryList','','','',3,'notification:delivery:list',1,0),
(19011,'default',1901,4,'0/1900/1907/1901/','NotificationSend','menu.seed.NotificationSend','','','',3,'notification:send',1,1),
(19012,'default',1901,4,'0/1900/1907/1901/','NotificationRetry','menu.seed.NotificationRetry','','','',3,'notification:delivery:retry',1,2),
(19020,'default',1902,3,'0/1900/1902/','NotificationChannelList','menu.seed.NotificationChannelList','','','',3,'notification:channel:list',1,0),
(19021,'default',1902,3,'0/1900/1902/','NotificationChannelManage','menu.seed.NotificationChannelManage','','','',3,'notification:channel:manage',1,1),
(1908,'default',1907,3,'0/1900/1907/','BotMessages','menu.seed.BotMessages','/notification-center/deliveries/bot','#/views/notification-center/bot-message.vue','lucide:bot',2,'bot:message:list',1,2),
(19080,'default',1908,4,'0/1900/1907/1908/','BotMessageList','menu.seed.BotMessageList','','','',3,'bot:message:list',1,0),
(19081,'default',1908,4,'0/1900/1907/1908/','BotMessageRetry','menu.seed.BotMessageRetry','','','',3,'bot:message:retry',1,1);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1900000+m.id,'default',r.id,m.id,CURRENT_TIMESTAMP FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (1900,1901,1902,1908,19010,19011,19012,19020,19021,19080,19081);

-- Current tenant schema initialization. No startup DDL.
CREATE TABLE shared.flow_definition (
    id bigint NOT NULL,
    tenant_id varchar(32) NOT NULL,
    code varchar(80) NOT NULL,
    name varchar(128) NOT NULL,
    category varchar(80) DEFAULT '' NOT NULL,
    description varchar(1000) DEFAULT '' NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    draft jsonb DEFAULT '{"fields":[],"steps":[]}' NOT NULL CHECK (jsonb_typeof(draft)='object'),
    revision integer DEFAULT 1 NOT NULL CHECK(revision>0),
    published_version_id bigint DEFAULT 0 NOT NULL,
    created_by bigint NOT NULL,
    updated_by bigint NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    UNIQUE(tenant_id,code),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.flow_definition IS '流程中心；关系及保留规则见 docs/vogo/features/system/flow-center.md';
COMMENT ON COLUMN shared.flow_definition.published_version_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_definition.created_by IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_definition.updated_by IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_definition ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_definition FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_definition ON shared.flow_definition USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
CREATE TABLE shared.flow_version (
    id bigint NOT NULL,
    tenant_id varchar(32) NOT NULL,
    definition_id bigint NOT NULL,
    version integer NOT NULL CHECK(version>0),
    name varchar(128) NOT NULL,
    category varchar(80) DEFAULT '' NOT NULL,
    config jsonb NOT NULL CHECK(jsonb_typeof(config)='object'),
    created_by bigint NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    UNIQUE(tenant_id,definition_id,version),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.flow_version IS '流程中心；关系及保留规则见 docs/vogo/features/system/flow-center.md';
COMMENT ON COLUMN shared.flow_version.definition_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN shared.flow_version.created_by IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_version ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_version FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_version ON shared.flow_version USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
CREATE TABLE shared.flow_definition_role (
    id bigint NOT NULL,
    tenant_id varchar(32) NOT NULL,
    definition_id bigint NOT NULL,
    role_id bigint NOT NULL,
    UNIQUE(tenant_id,definition_id,role_id),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.flow_definition_role IS '流程中心；关系及保留规则见 docs/vogo/features/system/flow-center.md';
COMMENT ON COLUMN shared.flow_definition_role.definition_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN shared.flow_definition_role.role_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_definition_role ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_definition_role FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_definition_role ON shared.flow_definition_role USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
CREATE TABLE shared.flow_instance (
    id bigint NOT NULL,
    tenant_id varchar(32) NOT NULL,
    definition_id bigint NOT NULL,
    version_id bigint NOT NULL,
    version integer NOT NULL,
    flow_name varchar(128) NOT NULL,
    number varchar(80) NOT NULL,
    title varchar(128) NOT NULL,
    initiator_id bigint NOT NULL,
    initiator_name varchar(100) NOT NULL,
    dept_id bigint DEFAULT 0 NOT NULL,
    business_key varchar(128) DEFAULT '' NOT NULL,
    request_key varchar(80) NOT NULL,
    request_hash varchar(64) NOT NULL,
    priority varchar(16) DEFAULT 'normal' NOT NULL CHECK(priority IN ('normal','urgent','critical')),
    status varchar(16) DEFAULT 'running' NOT NULL CHECK(status IN ('running','returned','blocked','approved','rejected','withdrawn','cancelled')),
    step_index integer DEFAULT 0 NOT NULL CHECK(step_index>=0),
    round integer DEFAULT 1 NOT NULL CHECK(round>0),
    revision integer DEFAULT 1 NOT NULL CHECK(revision>0),
    form_data jsonb NOT NULL CHECK(jsonb_typeof(form_data)='object'),
    config_snapshot jsonb NOT NULL CHECK(jsonb_typeof(config_snapshot)='object'),
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    ended_at timestamptz,
    resubmit_by timestamptz,
    UNIQUE(tenant_id,number),
    UNIQUE(tenant_id,request_key),
    CHECK ((status IN ('approved','rejected','withdrawn','cancelled')) = (ended_at IS NOT NULL)),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.flow_instance IS '流程中心；关系及保留规则见 docs/vogo/features/system/flow-center.md';
COMMENT ON COLUMN shared.flow_instance.definition_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_instance.version_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_instance.initiator_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_instance.dept_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_instance ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_instance FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_instance ON shared.flow_instance USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
CREATE TABLE shared.flow_task (
    id bigint NOT NULL,
    tenant_id varchar(32) NOT NULL,
    instance_id bigint NOT NULL,
    step_index integer NOT NULL CHECK(step_index>=0),
    step_name varchar(128) NOT NULL,
    round integer NOT NULL CHECK(round>0),
    assignee_id bigint NOT NULL,
    assignee_name varchar(100) NOT NULL,
    original_user_id bigint NOT NULL,
    kind varchar(16) NOT NULL CHECK(kind IN ('approval','cc')),
    status varchar(16) DEFAULT 'pending' NOT NULL CHECK(status IN ('pending','approved','rejected','returned','read','cancelled')),
    due_at timestamptz,
    reminded_at timestamptz,
    created_at timestamptz DEFAULT now() NOT NULL,
    completed_at timestamptz,
    UNIQUE(tenant_id,instance_id,round,step_index,assignee_id,kind),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.flow_task IS '流程中心；关系及保留规则见 docs/vogo/features/system/flow-center.md';
COMMENT ON COLUMN shared.flow_task.instance_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN shared.flow_task.assignee_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_task.original_user_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_task ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_task FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_task ON shared.flow_task USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
CREATE TABLE shared.flow_event (
    id bigint NOT NULL,
    tenant_id varchar(32) NOT NULL,
    instance_id bigint NOT NULL,
    task_id bigint DEFAULT 0 NOT NULL,
    actor_id bigint DEFAULT 0 NOT NULL,
    actor_name varchar(100) DEFAULT '' NOT NULL,
    action varchar(32) NOT NULL,
    comment varchar(2000) DEFAULT '' NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    request_key varchar(80) NOT NULL,
    request_hash varchar(64) DEFAULT '' NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    UNIQUE(tenant_id,instance_id,request_key),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.flow_event IS '流程中心；关系及保留规则见 docs/vogo/features/system/flow-center.md';
COMMENT ON COLUMN shared.flow_event.instance_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN shared.flow_event.task_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_event.actor_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_event.text_params IS 'comment 的参数：系统写的意见（流程阻塞原因等）存翻译编码，读出时按查看人的语言渲染；审批人填写的意见不用这一列';
ALTER TABLE shared.flow_event ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_event FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_event ON shared.flow_event USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
CREATE TABLE shared.flow_delegation (
    id bigint NOT NULL,
    tenant_id varchar(32) NOT NULL,
    user_id bigint NOT NULL,
    delegate_id bigint NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    revision integer DEFAULT 1 NOT NULL CHECK(revision>0),
    updated_at timestamptz DEFAULT now() NOT NULL,
    CHECK(user_id<>delegate_id),
    CHECK(ends_at>starts_at),
    UNIQUE(tenant_id,user_id),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.flow_delegation IS '流程中心；关系及保留规则见 docs/vogo/features/system/flow-center.md';
COMMENT ON COLUMN shared.flow_delegation.user_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_delegation.delegate_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_delegation ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_delegation FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_delegation ON shared.flow_delegation USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
CREATE INDEX IF NOT EXISTS flow_definition_list_idx ON shared.flow_definition(tenant_id,updated_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS flow_instance_list_idx ON shared.flow_instance(tenant_id,created_at DESC,id DESC);
-- 流程体检在没有结束的实例里数有问题的。带上状态、标题和数据范围用的两列，只读索引就能数完：逐行回表时 100 万行的
-- 租户要读约 5.9 万个数据块。
CREATE INDEX IF NOT EXISTS flow_instance_active_idx ON shared.flow_instance(tenant_id,id) INCLUDE (title,dept_id,initiator_id,status) WHERE status IN ('running','returned','blocked');
CREATE INDEX IF NOT EXISTS flow_instance_creator_idx ON shared.flow_instance(tenant_id,initiator_id,status);
CREATE UNIQUE INDEX IF NOT EXISTS flow_instance_business_active_idx ON shared.flow_instance(tenant_id,definition_id,business_key) WHERE business_key<>'' AND status IN ('running','returned','blocked');
CREATE INDEX IF NOT EXISTS flow_instance_retention_idx ON shared.flow_instance(tenant_id,ended_at,id) WHERE ended_at IS NOT NULL;
-- 巡检按期限提醒、终止退回后没有重新提交的流程。
CREATE INDEX idx_flow_instance_resubmit_by ON shared.flow_instance USING btree (tenant_id, resubmit_by, id) WHERE status='returned';
-- 模糊搜索（ILIKE '%关键字%'）用的 trigram 索引：普通索引用不上前后都带 % 的搜索，没有它只能把这个租户的行全扫一遍。
CREATE INDEX idx_flow_instance_title_trgm ON shared.flow_instance USING gin (title gin_trgm_ops);
CREATE INDEX idx_flow_instance_number_trgm ON shared.flow_instance USING gin (number gin_trgm_ops);
CREATE INDEX idx_flow_instance_business_key_trgm ON shared.flow_instance USING gin (business_key gin_trgm_ops);
-- 流程实例按部门数据范围列表。
CREATE INDEX idx_flow_instance_dept ON shared.flow_instance USING btree (tenant_id, dept_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS flow_task_inbox_idx ON shared.flow_task(tenant_id,assignee_id,kind,status,id DESC);
-- 超时提醒按截止时间取未办的审批待办；流程体检按实例汇总它们，带上实例和处理人两列，只读索引。
CREATE INDEX IF NOT EXISTS flow_task_due_idx ON shared.flow_task(tenant_id,due_at,id) INCLUDE (instance_id,assignee_id) WHERE status='pending' AND kind='approval';
CREATE INDEX IF NOT EXISTS flow_event_history_idx ON shared.flow_event(tenant_id,instance_id,created_at,id);
-- 「已办」要列出本人转交出去的流程：转交后待办换成了接收人，只有操作记录里还有他。转交很少，只收这一种。
CREATE INDEX IF NOT EXISTS flow_event_transfer_idx ON shared.flow_event(tenant_id,actor_id,instance_id) WHERE action='transfer';
COMMENT ON COLUMN shared.flow_instance.config_snapshot IS '不可变流程版本快照，历史查询不依赖配置对象';
COMMENT ON COLUMN shared.flow_instance.status IS 'running 进行中、returned 已退回、blocked 停在异常、approved 已通过、rejected 已拒绝、withdrawn 发起人撤回、cancelled 被终止（管理员终止、退回逾期、恢复备份）';
COMMENT ON COLUMN shared.flow_instance.resubmit_by IS '退回后最晚重新提交时间，逾期由巡检终止；只在已退回时有值，NULL 表示没有期限';
COMMENT ON COLUMN shared.flow_instance.ended_at IS '终态默认保留180天，按租户每批最多100条联动清理任务和事件';
COMMENT ON COLUMN shared.flow_definition.draft IS '结构可变的表单字段及审批节点配置，发布时严格校验';

INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(2000,'default',0,1,'0/','FlowCenter','menu.seed.FlowCenter','/flow-center','','lucide:workflow',1,'',1,16),
(2001,'default',2000,2,'0/2000/','FlowTodo','menu.seed.FlowTodo','/flow-center/todo','#/views/flow-center/todo.vue','lucide:clipboard-check',2,'flow:task:list',1,1),
(2002,'default',2000,2,'0/2000/','FlowLaunch','menu.seed.FlowLaunch','/flow-center/start','#/views/flow-center/start.vue','lucide:send',2,'flow:start',1,2),
(2003,'default',2000,2,'0/2000/','FlowInstances','menu.seed.FlowInstances','/flow-center/instances','#/views/flow-center/instances.vue','lucide:git-pull-request',2,'flow:instance:list',1,3),
(2004,'default',2000,2,'0/2000/','FlowDefinitions','menu.seed.FlowDefinitions','/flow-center/definitions','#/views/flow-center/definitions.vue','lucide:workflow',2,'flow:definition:list',1,4),
(2005,'default',2000,2,'0/2000/','FlowHealth','menu.seed.FlowHealth','/flow-center/health','#/views/flow-center/health.vue','lucide:heart-pulse',2,'flow:health',1,5),
(20010,'default',2001,3,'0/2000/2001/','FlowTaskList','menu.seed.FlowTaskList','','','',3,'flow:task:list',1,0),
(20011,'default',2001,3,'0/2000/2001/','FlowTaskHandle','menu.seed.FlowTaskHandle','','','',3,'flow:task:handle',1,1),
(20020,'default',2002,3,'0/2000/2002/','FlowStart','menu.seed.FlowStart','','','',3,'flow:start',1,0),
(20030,'default',2003,3,'0/2000/2003/','FlowInstanceList','menu.seed.FlowInstanceList','','','',3,'flow:instance:list',1,0),
(20031,'default',2003,3,'0/2000/2003/','FlowInstanceManage','menu.seed.FlowInstanceManage','','','',3,'flow:instance:manage',1,1),
(20040,'default',2004,3,'0/2000/2004/','FlowDefinitionList','menu.seed.FlowDefinitionList','','','',3,'flow:definition:list',1,0),
(20041,'default',2004,3,'0/2000/2004/','FlowDefinitionManage','menu.seed.FlowDefinitionManage','','','',3,'flow:definition:manage',1,1),
(20042,'default',2004,3,'0/2000/2004/','FlowDefinitionPublish','menu.seed.FlowDefinitionPublish','','','',3,'flow:definition:publish',1,2),
(20050,'default',2005,3,'0/2000/2005/','FlowHealthCheck','menu.seed.FlowHealthCheck','','','',3,'flow:health',1,0),
(2006,'default',2000,2,'0/2000/','FlowBot','menu.seed.FlowBot','/flow-center/bot','#/views/flow-center/bot.vue','lucide:bot',2,'flow:bot:manage',1,6),
(20060,'default',2006,3,'0/2000/2006/','FlowBotManage','menu.seed.FlowBotManage','','','',3,'flow:bot:manage',1,0);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 2000000+m.id,'default',r.id,m.id,CURRENT_TIMESTAMP FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (2000,2001,2002,2003,2004,2005,2006,20010,20011,20020,20030,20031,20040,20041,20042,20050,20060);

CREATE TABLE shared.notification_message_template (
    id bigint NOT NULL,
    tenant_id varchar(32) NOT NULL,
    code varchar(80) NOT NULL,
    name varchar(100) NOT NULL,
    title varchar(128) NOT NULL,
    content text NOT NULL,
    channels jsonb NOT NULL DEFAULT '["inbox"]' CHECK(jsonb_typeof(channels)='array'),
    status smallint NOT NULL DEFAULT 1 CHECK(status IN (1,2)),
    remark varchar(500) NOT NULL DEFAULT '',
    created_by bigint,
    updated_by bigint,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(tenant_id,code),
    PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.notification_message_template IS '多渠道通知内容模板，停用保留历史配置，通过专用权限管理';
COMMENT ON COLUMN shared.notification_message_template.created_by IS '创建人弱引用，可为系统0';
COMMENT ON COLUMN shared.notification_message_template.updated_by IS '更新人弱引用，可失联';
COMMENT ON COLUMN shared.notification_message_template.channels IS '发布时建议的渠道；应用模板不绕过发送权限和渠道启用校验';
CREATE INDEX notification_template_list_idx ON shared.notification_message_template(tenant_id,status,updated_at DESC,id DESC);
ALTER TABLE shared.notification_message_template ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.notification_message_template FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_notification_message_template ON shared.notification_message_template USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(1906,'default',1900,2,'0/1900/','NotificationTemplateCenter','menu.seed.NotificationTemplateCenter','/notification-center/templates','','lucide:files',1,'',1,2),
(1907,'default',1900,2,'0/1900/','NotificationDeliveryCenter','menu.seed.NotificationDeliveryCenter','/notification-center/deliveries','','lucide:history',1,'',1,4),
(1903,'default',1900,2,'0/1900/','NotificationInbox','menu.seed.NotificationInbox','/notification-center/inbox','#/views/notification-center/inbox.vue','lucide:inbox',2,'',1,0),
(1904,'default',1906,3,'0/1900/1906/','NotificationTemplates','menu.seed.NotificationTemplates','/notification-center/templates/message','#/views/notification-center/templates.vue','lucide:files',2,'notification:template:list',1,0),
(19040,'default',1904,4,'0/1900/1906/1904/','NotificationTemplateList','menu.seed.NotificationTemplateList','','','',3,'notification:template:list',1,0),
(19041,'default',1904,4,'0/1900/1906/1904/','NotificationTemplateManage','menu.seed.NotificationTemplateManage','','','',3,'notification:template:manage',1,1)
;
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1900000+m.id,'default',r.id,m.id,CURRENT_TIMESTAMP FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (1903,1904,1906,1907,19040,19041) ;

-- Existing notice/SMS role grants need the new directory ancestors, without
-- granting any additional action, channel configuration or general templates.
WITH RECURSIVE ancestors AS (
 SELECT rm.role_id,m.pid AS menu_id FROM shared.admin_role_menu rm
 JOIN shared.admin_menu m ON m.tenant_id=rm.tenant_id AND m.id=rm.menu_id
 WHERE rm.tenant_id='default' AND rm.deleted_at IS NULL AND m.deleted_at IS NULL
 UNION
 SELECT a.role_id,m.pid FROM ancestors a JOIN shared.admin_menu m
 ON m.tenant_id='default' AND m.id=a.menu_id WHERE m.pid<>0 AND m.deleted_at IS NULL
)
INSERT INTO shared.admin_role_menu(id,tenant_id,role_id,menu_id,created_at)
SELECT 8000000+row_number() OVER (ORDER BY a.role_id,a.menu_id),'default',a.role_id,a.menu_id,now()
FROM ancestors a WHERE a.menu_id IN (1900,1906,1907)
AND NOT EXISTS (SELECT 1 FROM shared.admin_role_menu r WHERE r.tenant_id='default' AND r.role_id=a.role_id AND r.menu_id=a.menu_id AND r.deleted_at IS NULL);

INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort)
SELECT 2200,'default',150,2,'0/150/','IdentitySourceManagement','menu.seed.IdentitySourceManagement','/system/identity-source','#/views/system/identity-source/index.vue','lucide:network',2,'',1,4
WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=150 AND deleted_at IS NULL)
AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND name='IdentitySourceManagement' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22001,'default',2200,3,'0/150/2200/','IdentitySourceList','menu.seed.IdentitySourceList',3,'system:identity-source:list',1,1 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:list' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22002,'default',2200,3,'0/150/2200/','IdentitySourceManage','menu.seed.IdentitySourceManage',3,'system:identity-source:manage',1,2 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:manage' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22003,'default',2200,3,'0/150/2200/','IdentitySourceMapping','menu.seed.IdentitySourceMapping',3,'system:identity-source:mapping',1,3 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:mapping' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22004,'default',2200,3,'0/150/2200/','IdentitySourceTest','menu.seed.IdentitySourceTest',3,'system:identity-source:test',1,4 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:test' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22005,'default',2200,3,'0/150/2200/','IdentitySourceSync','menu.seed.IdentitySourceSync',3,'system:identity-source:sync',1,5 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:sync' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22006,'default',2200,3,'0/150/2200/','IdentitySourceBind','menu.seed.IdentitySourceBind',3,'system:identity-source:bind',1,6 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:bind' AND deleted_at IS NULL);
INSERT INTO shared.admin_role_menu(id,tenant_id,role_id,menu_id,created_at) SELECT 22000000+m.id,'default',r.id,m.id,NOW() FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND (m.id=2200 OR m.auth_code LIKE 'system:identity-source:%') AND NOT EXISTS(SELECT 1 FROM shared.admin_role_menu rm WHERE rm.tenant_id='default' AND rm.role_id=r.id AND rm.menu_id=m.id AND rm.deleted_at IS NULL);

-- Server中心的目录和 Server诊断已在上面预授平台管理员。以下为 Server节点（在运行的 Server 进程 public.server_node 和本地主密钥同步）、加密主密钥。
-- 加密主密钥能决定全部密文由谁解开，和同步主密钥一样只预授超管。
INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(2401,'default',2400,2,'0/2400/','ServerNodes','menu.seed.ServerNodes','/server-center/nodes','#/views/server-center/nodes/index.vue','lucide:server-cog',2,'server-center:node:list',1,1),
(24010,'default',2401,3,'0/2400/2401/','ServerNodeList','menu.seed.ServerNodeList','','','',3,'server-center:node:list',1,0),
(24011,'default',2401,3,'0/2400/2401/','ServerNodeSyncMasterKey','menu.seed.ServerNodeSyncMasterKey','','','',3,'server-center:node:sync-master-key',1,1),
(2402,'default',2400,2,'0/2400/','ServerEncryption','menu.seed.ServerEncryption','/server-center/encryption','#/views/server-center/encryption/index.vue','lucide:lock-keyhole',2,'server-center:encryption:list',1,3),
(24020,'default',2402,3,'0/2400/2402/','EncryptionView','menu.seed.EncryptionView','','','',3,'server-center:encryption:list',1,0),
(24021,'default',2402,3,'0/2400/2402/','EncryptionManage','menu.seed.EncryptionManage','','','',3,'server-center:encryption:manage',1,1);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 24000000+m.id,'default',r.id,m.id,CURRENT_TIMESTAMP FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (2401,24010,24011,2402,24020,24021);

CREATE INDEX IF NOT EXISTS idx_identity_employee ON shared.admin_external_identity(tenant_id,employee_id);
CREATE INDEX idx_admin_external_identity_username_trgm ON shared.admin_external_identity USING gin (username gin_trgm_ops);
CREATE INDEX idx_admin_external_identity_display_name_trgm ON shared.admin_external_identity USING gin (display_name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_identity_org_dept ON shared.admin_identity_org_unit(tenant_id,dept_id);

CREATE TABLE shared.admin_employee (
 id bigint NOT NULL,
 tenant_id varchar(32) NOT NULL,
 primary_identity_id bigint,
 user_id bigint,
 primary_dept_id bigint NOT NULL DEFAULT 0,
 primary_mode varchar(16) NOT NULL DEFAULT 'pending' CHECK (primary_mode IN ('pending','single','upstream','manual')),
 merged_into_id bigint NOT NULL DEFAULT 0,
 version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
 created_by bigint, updated_by bigint,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,primary_identity_id),
 UNIQUE(tenant_id,user_id),
 CHECK (primary_identity_id IS NULL OR primary_identity_id > 0),
 CHECK (user_id IS NULL OR user_id > 0),
 CHECK (primary_identity_id IS NOT NULL OR user_id IS NOT NULL OR merged_into_id > 0),
 PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.admin_employee IS '本地与外部来源的统一人员记录；组织任职不授予后台权限';
CREATE INDEX IF NOT EXISTS idx_employee_dept ON shared.admin_employee(tenant_id,primary_dept_id) WHERE merged_into_id=0;
ALTER TABLE shared.admin_employee ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_employee FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_employee ON shared.admin_employee USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

CREATE TABLE shared.admin_employee_department (
 id bigint NOT NULL,
 tenant_id varchar(32) NOT NULL,
 employee_id bigint NOT NULL,
 identity_id bigint NOT NULL,
 external_dept_id varchar(512) NOT NULL,
 dept_id bigint NOT NULL DEFAULT 0,
 status varchar(16) NOT NULL CHECK(status IN ('active','unresolved','missing')),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,identity_id,external_dept_id),
 PRIMARY KEY (tenant_id, id)
) PARTITION BY LIST (tenant_id);
COMMENT ON TABLE shared.admin_employee_department IS '按外部身份保存的多部门任职；dept_id=0 的关系等待映射';
CREATE INDEX IF NOT EXISTS idx_employee_department_employee ON shared.admin_employee_department(tenant_id,employee_id);
CREATE INDEX IF NOT EXISTS idx_employee_department_dept ON shared.admin_employee_department(tenant_id,dept_id,employee_id);
ALTER TABLE shared.admin_employee_department ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_employee_department FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_employee_department ON shared.admin_employee_department USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));

COMMENT ON COLUMN shared.admin_external_identity.employee_id IS '目录身份创建时关联的员工 ID；纯登录身份为 0';
COMMENT ON COLUMN shared.admin_external_identity.employment_status IS '目录员工状态，与后台登录准入状态分开';
COMMENT ON COLUMN shared.admin_identity_org_unit.external_name IS '来源部门名称，用于查看来源树';
COMMENT ON COLUMN shared.admin_employee.id IS '员工主键';
COMMENT ON COLUMN shared.admin_employee.tenant_id IS '可信租户标识，强制 RLS 隔离';
COMMENT ON COLUMN shared.admin_employee.primary_identity_id IS '资料主身份，同租户外部身份强关系；本地维护人员为 NULL';
COMMENT ON COLUMN shared.admin_employee.user_id IS '可选的同租户后台账号；软删除保留，硬删除时目录人员解除关联、本地人员随账号移除';
COMMENT ON COLUMN shared.admin_employee.primary_dept_id IS '员工主部门，0 表示待确认，不直接授予数据权限';
COMMENT ON COLUMN shared.admin_employee.primary_mode IS '主部门依据：pending/single/upstream/manual';
COMMENT ON COLUMN shared.admin_employee.merged_into_id IS '显式关联后的目标员工 ID，0 表示当前主记录';
COMMENT ON COLUMN shared.admin_employee.version IS '同步及人工调整的乐观锁版本';
COMMENT ON COLUMN shared.admin_employee.created_by IS '创建人';
COMMENT ON COLUMN shared.admin_employee.updated_by IS '最后操作人';
COMMENT ON COLUMN shared.admin_employee.created_at IS '创建时间';
COMMENT ON COLUMN shared.admin_employee.updated_at IS '更新时间';
COMMENT ON COLUMN shared.admin_employee_department.id IS '任职关系主键';
COMMENT ON COLUMN shared.admin_employee_department.tenant_id IS '可信租户标识，强制 RLS 隔离';
COMMENT ON COLUMN shared.admin_employee_department.employee_id IS '同租户独立员工 ID';
COMMENT ON COLUMN shared.admin_employee_department.identity_id IS '产生本条任职的外部身份 ID';
COMMENT ON COLUMN shared.admin_employee_department.external_dept_id IS '来源稳定部门 ID 或带 LDAP 属性前缀的未解析值';
COMMENT ON COLUMN shared.admin_employee_department.dept_id IS '映射到的本地部门 ID，0 表示待映射';
COMMENT ON COLUMN shared.admin_employee_department.status IS '任职状态：active/unresolved/missing';
COMMENT ON COLUMN shared.admin_employee_department.updated_at IS '更新时间';

-- 部门成员使用独立权限，不授予后台账号管理或身份源配置权限。
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort)
VALUES (2044,'default',204,3,'0/150/204/','DeptMembers','menu.seed.DeptMembers',3,'system:dept:members',1,4),
       (2045,'default',204,3,'0/150/204/','DeptMemberEdit','menu.seed.DeptMemberEdit',3,'system:dept:member-edit',1,5);
INSERT INTO shared.admin_role_menu(id,tenant_id,role_id,menu_id,created_at)
SELECT 2044000+r.id*10+m.id,'default',r.id,m.id,NOW()
FROM shared.admin_role r CROSS JOIN shared.admin_menu m
WHERE r.tenant_id='default' AND r.id IN (1,2) AND m.tenant_id='default' AND m.id IN (2044,2045);
-- 机器人消息：公共能力只存账号对应和发送队列，机器人配置由各模块存在自己的表里
-- （通知中心 notification_channel、告警 alert_bot、流程 flow_bot）。
CREATE TABLE shared.bot_user_link (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    platform character varying(16) NOT NULL,
    scope character varying(128) NOT NULL,
    user_id bigint NOT NULL,
    platform_user_id character varying(128) DEFAULT ''::character varying NOT NULL,
    contact_hash character varying(64) DEFAULT ''::character varying NOT NULL,
    miss_count integer DEFAULT 0 NOT NULL,
    checked_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT bot_user_link_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_bot_user_link_platform CHECK (platform IN ('feishu', 'lark', 'wecom', 'dingtalk')),
    CONSTRAINT chk_bot_user_link_miss_count CHECK (miss_count >= 0)
) PARTITION BY LIST (tenant_id);
CREATE UNIQUE INDEX uk_bot_user_link_user ON shared.bot_user_link USING btree (tenant_id, platform, scope, user_id);
CREATE INDEX idx_bot_user_link_checked ON shared.bot_user_link USING btree (tenant_id, platform, scope, checked_at);
COMMENT ON TABLE shared.bot_user_link IS '按手机号、邮箱查到的后台账号在企业聊天平台里的用户编号；没查到的也记下来，避免反复查';
COMMENT ON COLUMN shared.bot_user_link.scope IS '平台用户编号的适用范围：飞书、Lark 是 App ID，企业微信、钉钉是企业编号（没填时是应用标识）';
COMMENT ON COLUMN shared.bot_user_link.user_id IS '后台账号弱引用，账号永久删除后可失联，90天后清理';
COMMENT ON COLUMN shared.bot_user_link.platform_user_id IS '平台用户编号；空串表示查过、没找到';
COMMENT ON COLUMN shared.bot_user_link.contact_hash IS '查找时手机号和邮箱的哈希；账号改了手机号或邮箱后重新查';
COMMENT ON COLUMN shared.bot_user_link.miss_count IS '这次查找平台回答查无此人的次数；企业微信出错太多会停用查找接口，按范围和时间累计';
ALTER TABLE shared.bot_user_link ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_bot_user_link ON shared.bot_user_link USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.bot_user_link FORCE ROW LEVEL SECURITY;

CREATE TABLE shared.bot_message (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    source_kind character varying(32) NOT NULL,
    source_key character varying(128) NOT NULL,
    config_owner character varying(32) NOT NULL,
    config_id bigint NOT NULL,
    platform character varying(16) NOT NULL,
    target_kind character varying(16) NOT NULL,
    target_key character varying(64) NOT NULL,
    receiver_name character varying(200) DEFAULT ''::character varying NOT NULL,
    title character varying(200) NOT NULL,
    payload jsonb NOT NULL,
    status character varying(16) DEFAULT 'queued'::character varying NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    scheduled_at timestamp with time zone DEFAULT now() NOT NULL,
    lease_until timestamp with time zone,
    sent_at timestamp with time zone,
    error character varying(200) DEFAULT ''::character varying NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT bot_message_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_bot_message_target_kind CHECK (target_kind IN ('webhook', 'group', 'user')),
    CONSTRAINT chk_bot_message_status CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'cancelled')),
    CONSTRAINT chk_bot_message_attempts CHECK (attempts >= 0),
    CONSTRAINT chk_bot_message_json CHECK (jsonb_typeof(payload) = 'object' AND jsonb_typeof(text_params) = 'object')
) PARTITION BY LIST (tenant_id);
CREATE UNIQUE INDEX uk_bot_message_event ON shared.bot_message USING btree (tenant_id, source_kind, source_key, target_key);
CREATE INDEX idx_bot_message_claim ON shared.bot_message USING btree (tenant_id, scheduled_at, id) WHERE (status = 'queued');
CREATE INDEX idx_bot_message_lease ON shared.bot_message USING btree (tenant_id, lease_until, id) WHERE (status = 'sending');
CREATE INDEX idx_bot_message_created ON shared.bot_message USING btree (tenant_id, created_at, id);
COMMENT ON TABLE shared.bot_message IS '机器人发送队列和记录，给自己没有投递队列的模块用；终态保留90天，按租户分批清理';
COMMENT ON COLUMN shared.bot_message.source_kind IS '来源模块，如 flow';
COMMENT ON COLUMN shared.bot_message.source_key IS '来源模块里这次事件的标识；同一事件对同一目的地只入队一次';
COMMENT ON COLUMN shared.bot_message.config_owner IS '机器人配置归哪个模块，发送时按它和 config_id 读配置';
COMMENT ON COLUMN shared.bot_message.target_key IS '目的地标识，不含地址和密钥；发送时配置里已没有这个目的地就取消，不会改发到别处';
COMMENT ON COLUMN shared.bot_message.receiver_name IS '入队时的群名或收信人姓名，只用于显示';
COMMENT ON COLUMN shared.bot_message.payload IS '加密的消息内容和收信人编号，不含机器人密钥';
COMMENT ON COLUMN shared.bot_message.status IS 'queued排队，sending发送中，sent平台已接收，failed失败，cancelled取消';
COMMENT ON COLUMN shared.bot_message.scheduled_at IS '最早发送时间；被限速时往后推，不计入发送次数';
COMMENT ON COLUMN shared.bot_message.text_params IS 'error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染';
ALTER TABLE shared.bot_message ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_bot_message ON shared.bot_message USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.bot_message FORCE ROW LEVEL SECURITY;

-- 告警机器人：系统监控告警和任务中心告警共用，与通知中心的渠道配置无关。
CREATE TABLE shared.alert_bot (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(100) NOT NULL,
    platform character varying(16) NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    settings jsonb NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT alert_bot_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_alert_bot_platform CHECK (platform IN ('feishu', 'lark', 'wecom', 'dingtalk', 'telegram')),
    CONSTRAINT chk_alert_bot_status CHECK (status IN (1, 2)),
    CONSTRAINT chk_alert_bot_settings CHECK (jsonb_typeof(settings) = 'object')
) PARTITION BY LIST (tenant_id);
CREATE UNIQUE INDEX uk_alert_bot_name ON shared.alert_bot USING btree (tenant_id, name);
COMMENT ON TABLE shared.alert_bot IS '告警机器人：两种告警规则共用的机器人配置，每条属于一个平台';
COMMENT ON COLUMN shared.alert_bot.settings IS '加密的机器人配置（群机器人地址、机器人应用两种，各自启停）；密钥和完整地址不回显';
ALTER TABLE shared.alert_bot ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_alert_bot ON shared.alert_bot USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.alert_bot FORCE ROW LEVEL SECURITY;

-- 流程机器人：每个租户一条，流程站内信同时私信给同一个人。
CREATE TABLE shared.flow_bot (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    platform character varying(16) NOT NULL,
    status smallint DEFAULT 2 NOT NULL,
    settings jsonb NOT NULL,
    created_by bigint,
    updated_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT flow_bot_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT chk_flow_bot_platform CHECK (platform IN ('feishu', 'lark', 'wecom', 'dingtalk')),
    CONSTRAINT chk_flow_bot_status CHECK (status IN (1, 2)),
    CONSTRAINT chk_flow_bot_settings CHECK (jsonb_typeof(settings) = 'object')
) PARTITION BY LIST (tenant_id);
CREATE UNIQUE INDEX uk_flow_bot_tenant ON shared.flow_bot USING btree (tenant_id);
COMMENT ON TABLE shared.flow_bot IS '流程机器人：流程提醒私信用的机器人应用，每个租户一条';
COMMENT ON COLUMN shared.flow_bot.settings IS '加密的机器人应用配置；密钥不回显';
ALTER TABLE shared.flow_bot ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_bot ON shared.flow_bot USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
ALTER TABLE shared.flow_bot FORCE ROW LEVEL SECURITY;

-- 上面新建的表也给平台租户 default 建分区，再写人员种子。
SELECT public.vogo_create_tenant_partitions('default');
-- 唯一默认账号为 admin，归属总部；本地账号的所属部门即人员主部门。
INSERT INTO shared.admin_employee(id,tenant_id,user_id,primary_dept_id,primary_mode)
VALUES (1,'default',1,1,'manual');

-- 图库：锁屏背景等场景使用的图片。平台租户（default）的图片作为平台内置图片供所有租户只读使用。
CREATE TABLE shared.sys_gallery_image (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(64) NOT NULL,
    attachment_id bigint NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    created_by bigint,
    updated_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sys_gallery_image_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT ck_sys_gallery_image_status CHECK (status IN (1, 2))
) PARTITION BY LIST (tenant_id);
CREATE INDEX idx_sys_gallery_image_tenant_sort ON shared.sys_gallery_image USING btree (tenant_id, sort, id);
CREATE UNIQUE INDEX uk_sys_gallery_image_attachment ON shared.sys_gallery_image USING btree (tenant_id, attachment_id);
CREATE INDEX idx_sys_gallery_image_name_trgm ON shared.sys_gallery_image USING gin (name gin_trgm_ops);
ALTER TABLE shared.sys_gallery_image ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_gallery_image ON shared.sys_gallery_image USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_gallery_image FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.sys_gallery_image IS '图库图片表；平台租户的图片为平台内置图片';
COMMENT ON COLUMN shared.sys_gallery_image.id IS '主键';
COMMENT ON COLUMN shared.sys_gallery_image.tenant_id IS '租户标识，default 为平台内置图片';
COMMENT ON COLUMN shared.sys_gallery_image.name IS '图片名称';
COMMENT ON COLUMN shared.sys_gallery_image.attachment_id IS '同租户附件 ID';
COMMENT ON COLUMN shared.sys_gallery_image.status IS '状态：1 启用，2 停用';
COMMENT ON COLUMN shared.sys_gallery_image.sort IS '排序，越小越靠前';
COMMENT ON COLUMN shared.sys_gallery_image.created_by IS '创建人';
COMMENT ON COLUMN shared.sys_gallery_image.updated_by IS '最后操作人';
COMMENT ON COLUMN shared.sys_gallery_image.created_at IS '创建时间';
COMMENT ON COLUMN shared.sys_gallery_image.updated_at IS '更新时间';

INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort)
VALUES (2210,'default',200,2,'0/200/','GalleryManagement','menu.seed.GalleryManagement','/system/gallery','#/views/system/gallery/index.vue','lucide:images',2,'',1,10);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort)
VALUES (22101,'default',2210,3,'0/200/2210/','GalleryList','menu.seed.GalleryList',3,'system:gallery:list',1,0),
       (22102,'default',2210,3,'0/200/2210/','GalleryAdd','menu.seed.GalleryAdd',3,'system:gallery:add',1,1),
       (22103,'default',2210,3,'0/200/2210/','GalleryEdit','menu.seed.GalleryEdit',3,'system:gallery:edit',1,2),
       (22104,'default',2210,3,'0/200/2210/','GalleryDelete','menu.seed.GalleryDelete',3,'system:gallery:delete',1,3);
INSERT INTO shared.admin_role_menu(id,tenant_id,role_id,menu_id,created_at)
SELECT 22100000+m.id,'default',r.id,m.id,NOW()
FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL
WHERE m.tenant_id='default' AND m.id IN (2210,22101,22102,22103,22104);

-- 平台租户 default 补齐后面新建的表的分区。可视化建表追加的表在自己那一段末尾再调一次。
SELECT public.vogo_create_tenant_partitions('default');

-- 租户到期提醒短信：平台按模板编码 tenant_expiry_reminder 给租户管理员发到期提醒。服务商模板编号和签名由平台填写后启用，
-- 未启用或平台没有启用短信渠道时只发站内信。
INSERT INTO shared.sms_template (id, tenant_id, code, name, content, provider_template_id, signature, status, remark)
VALUES (1, 'default', 'tenant_expiry_reminder', '租户到期提醒', '您的租户「{{tenant_name}}」将于 {{expire_date}} 到期，请及时续费以免影响正常使用。', '', '', 2, '平台给租户管理员发送到期提醒时使用，保持编码不变；填写服务商模板编号和签名后启用');

-- 日志外发变更通知短信：平台的外发目标开始外发某租户的日志、停用或删除时，按模板编码 log_forward_notice 给该租户管理员发短信，
-- 详细内容在站内信和邮件里。服务商模板编号和签名由平台填写后启用，未启用或平台没有启用短信渠道时只发站内信和邮件。
INSERT INTO shared.sms_template (id, tenant_id, code, name, content, provider_template_id, signature, status, remark)
VALUES (2, 'default', 'log_forward_notice', '日志外发变更通知', '平台对您的租户「{{tenant_name}}」的日志外发有变更：{{event}}。详情请登录后台查看站内信。', '', '', 2, '平台外发租户日志（开始外发、停止外发、删除外发目标）时通知租户管理员，保持编码不变；填写服务商模板编号和签名后启用');

-- 平台官网的使用文档：只属于平台租户，新建租户不带任何文档。正文是 Markdown，在后台「内容管理 → 文档管理」修改。
INSERT INTO shared.cms_category (id, tenant_id, pid, name, slug, type, status, sort, created_by, path_status)
VALUES
  (130001, 'default', 0, '开始使用', 'getting-started', 'doc', 1, 10, NULL, 1),
  (130002, 'default', 0, '租户与会员', 'tenants-and-members', 'doc', 1, 20, NULL, 1),
  (130003, 'default', 0, '自动化与监控', 'automation', 'doc', 1, 30, NULL, 1),
  (130004, 'default', 0, '开放与安全', 'security-and-api', 'doc', 1, 40, NULL, 1);
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130101, 'default', 130001, '产品介绍', 'introduction', '了解 Vogo 由哪些部分组成，平台和租户各自负责什么。', $doc$
Vogo 是一套多租户业务系统的底座。一次部署同时服务很多家客户，每家客户是一个**租户**：有自己的管理员、会员、官网和数据，彼此看不到对方。

## 它由哪几部分组成

| 部分 | 给谁用 | 入口 |
| --- | --- | --- |
| 管理后台 | 平台运营人员、各租户的管理员 | `/admin/` |
| 官网 | 访客和会员 | `/` |
| 开放 API | 自有应用和外部开发者 | `/api/v1` |
| Agent | 在你指定的机器上执行任务 | 独立程序，主动连接平台 |

管理后台、官网和 API 由同一个 Server 提供，依赖 PostgreSQL 和 Redis。只有需要执行任务时才部署 Agent。

## 平台与租户

- **平台**负责开通租户、制定套餐、查看全局运行情况。
- **租户**在套餐范围内管理自己的员工、会员、内容和任务。

> [!NOTE] 后台账号和会员是两套账号
> 员工用后台账号登录管理后台，访客用会员账号登录官网。两者互不相通，会员不会因为登录获得后台权限。

## 数据怎么隔离

租户业务表都带租户编号，并由 PostgreSQL 的行级安全策略按租户过滤。即使某处查询漏写了条件，也读不到其他租户的数据。

## 接下来

- 第一次使用，从[安装与部署](/docs/installation)开始。
- 已经装好，直接看[第一次登录](/docs/first-login)。
$doc$, 'doc', 1, 10, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130102, 'default', 130001, '安装与部署', 'installation', '准备数据库、修改配置，把 Server 跑起来。', $doc$
## 准备环境

| 依赖 | 说明 |
| --- | --- |
| PostgreSQL | 保存全部业务数据 |
| Redis | 会话、限流和节点间通知 |
| Go 1.26、Node 24.16、pnpm 11.16 | 只在从源码构建时需要 |

## 初始化数据库

准备一个空的数据库，用建表账号依次执行前三个文件，再由运维执行一次授权：

```bash
psql -d vogo -f server/manifest/sql/public.sql
psql -d vogo -f server/manifest/sql/tenant_partitions.sql
psql -d vogo -f server/manifest/sql/shared.sql
psql -d vogo -f server/manifest/sql/roles.sql
```

> [!WARNING] 只在空库上执行一次
> 这些文件是初始化快照，不是升级脚本，不能在已经初始化过的库上重复执行。

Server 使用 `roles.sql` 创建的受限账号连接数据库，不要让它使用建表账号。

## 修改启动配置

启动必需的项写在 `server/manifest/config/config.yaml`，其余参数都在后台设置：

```yaml
system:
  mode: product # 线上环境，会打开全部生产检查

server:
  address: ':8888'

database:
  default:
    host: 127.0.0.1
    port: '5432'
    user: 运行账号 # 由 roles.sql 创建
    name: vogo
```

数据库密码、Redis 密码和 JWT 密钥也在这个文件里，请换成自己的值，并限制文件的读取权限。

## 构建与启动

```bash
# 构建两套前端并打包进 Server，产物在 dist/vogo
cd web && pnpm install --frozen-lockfile
pnpm build:vogo
```

启动后访问 `http://你的地址:8888/admin/` 进入管理后台。

> [!TIP] 本地开发
> 可以分别启动 Server、后台和官网，改动会立即生效：在 `server` 运行 `gf run main.go`，在 `web` 运行 `pnpm dev:antd-vogo` 和 `pnpm dev:portal`。
$doc$, 'doc', 1, 20, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130103, 'default', 130001, '第一次登录', 'first-login', '修改初始密码，完成上线前的基础设置。', $doc$
## 登录并修改密码

打开 `/admin/`，用内置管理员账号登录。第一次登录必须先修改初始密码，改完才能使用其他功能。

登录页按访问的域名识别租户：平台地址登录的是平台，租户绑定的域名登录的是该租户。

## 建议先完成的设置

1. 在「系统管理 → 系统配置」填写系统名称、Logo 和页脚信息，后台和官网共用。
2. 在「Server中心 → 加密主密钥」配置主密钥。身份源、通知渠道、任务的加密参数都依赖它。
3. 在「安全中心 → 安全策略」收紧登录规则。新装系统的默认值偏宽松，方便部署和测试。
4. 在「通知中心 → 渠道配置」配置邮件或短信，否则告警和到期提醒只有站内信。
5. 在「内容管理 → 官网设置」选择官网模板并填写首页内容。

> [!IMPORTANT] 主密钥要单独备份
> 主密钥丢失后，用它加密的配置无法恢复。备份请和数据库备份分开存放。

## 邀请同事

在「组织架构 → 用户管理」新增账号，分配部门和角色。角色决定三件事：能用哪些功能、能看哪些部门的数据、能看到哪些字段。

企业已有账号体系时，可以改用[企业身份源](/docs/identity-sources)登录，不用逐个建号。
$doc$, 'doc', 1, 30, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130104, 'default', 130002, '开通租户', 'create-tenant', '新增租户、绑定域名，以及到期后会发生什么。', $doc$
## 新增租户

在「租户管理 → 租户列表」点「新增租户」，填写名称、联系人和套餐，可以同时绑定域名。

租户编号由系统生成，不能修改。提交后系统在后台依次完成：

1. 建立该租户的数据分区。
2. 创建租户管理员账号和员工档案。
3. 按套餐初始化菜单和角色。
4. 创建默认的任务运行环境。

全部完成后租户才会出现在列表里。管理员的初始密码只在开通时显示一次，请及时交给对方。

## 绑定域名

租户绑定自己的域名后，用该域名可以打开它的官网和后台。没有绑定时，在平台域名下访问。

## 续费与到期

| 状态 | 后台 | 会员登录 |
| --- | --- | --- |
| 启用 | 可用 | 可用 |
| 已过期，在宽限期内 | 只能查看，不能修改 | 不可用 |
| 已停用 | 不可用 | 不可用 |

宽限期的天数在编辑租户时设置，结束后自动停用。

到期前系统会给租户管理员发提醒。平台可以在列表里直接续费，租户也可以在「系统管理 → 我的套餐」查看用量和到期时间。
$doc$, 'doc', 1, 40, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130105, 'default', 130002, '套餐与用量', 'packages', '用套餐控制每个租户能用的功能和用量上限。', $doc$
套餐决定一个租户**能用什么**和**能用多少**。在「租户管理 → 套餐管理」维护。

## 功能范围

勾选套餐包含的菜单和按钮。租户内的角色只能在这个范围里授权，接口同样按套餐校验，不是只在页面上隐藏。

只属于平台的功能，例如租户管理和代码生成，不能放进套餐。

## 用量上限

| 项目 | 说明 |
| --- | --- |
| 用户数 | 后台账号的数量上限 |
| 存储空间 | 附件占用的总量上限 |
| 自定义品牌 | 是否允许租户使用自己的 Logo 和品牌色 |

某个租户需要特殊额度时，在租户编辑里单独设置，优先于套餐的值。填 0 表示不限。

## 更换与删除

- 新建租户和更换套餐时，只能选已启用的套餐。
- 还有租户在用，或有待支付的订单指向它时，套餐不能删除。

> [!TIP]
> 想停止售卖某个套餐，停用即可。已经在用的租户不受影响。
$doc$, 'doc', 1, 50, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130106, 'default', 130002, '会员登录', 'member-login', '开放哪些登录方式，会员怎么管理自己的账号。', $doc$
会员是租户官网的用户。同一个人在两个租户注册，是两个互不相干的会员。

## 支持的登录方式

- 账号密码
- 手机号验证码
- 微信、QQ、抖音、支付宝
- GitHub、Google、Apple

在「会员管理 → 登录配置」选择开放哪些方式。第三方登录可以使用平台授权的共用应用，也可以填写租户自己的应用。

## 首次登录

用第三方账号或手机号首次登录时，需要确认后才创建会员。系统不会因为邮箱、昵称或手机号相同就自动合并两个会员。

所有注册方式都要勾选同意《用户协议》和《隐私政策》，系统会记下同意的是哪个版本。

## 账号安全

会员可以在官网自行绑定或解绑登录方式、修改密码、开启二次验证。最后一种可用的登录方式不能移除。

> [!NOTE] 注销有 30 天冷静期
> 冷静期内用原来的方式重新登录即可恢复账号，账号名和手机号也会一直保留。

## 积分与资金

积分和余额的每次变动都会留下流水，记录变动前后的数值和原因，可以在「积分流水」和「资金流水」里查询。
$doc$, 'doc', 1, 60, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130107, 'default', 130002, '备份与删除', 'tenant-backup', '备份、恢复单个租户，以及安全地删除租户。', $doc$
## 手动备份

先在「租户管理 → 租户列表」把租户设为维护，再到「租户管理 → 备份恢复」开始备份。维护期间租户只能查看，不能修改，这样备份出来的数据前后一致。

备份在后台执行，完成后记得解除维护。

失败会自动重试，最多 3 次。只有完整写完的备份才能下载和恢复。

## 恢复

恢复同样要求租户在维护中。它会用备份里的数据替换该租户现在的业务数据，其他租户不受影响。会员的登录凭据和第三方绑定不会回滚，恢复后会员需要重新登录。

## 删除租户

删除分三步，缺一步都不能继续：

1. 把租户设为维护。
2. 点「归档」，等待归档完成。
3. 点「删除」。

> [!CAUTION] 归档后不要解除维护
> 解除维护后数据可能又有改动，之前的归档不再可用，需要重新归档。

删除后备份记录仍然保留，可以用来追溯和恢复。
$doc$, 'doc', 1, 70, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130108, 'default', 130003, '创建任务', 'jobs', '按计划触发任务，设置重试和告警。', $doc$
任务中心负责按计划触发任务，真正执行的是部署在你机器上的 [Agent](/docs/agents)。

## 三种任务

| 类型 | 做什么 |
| --- | --- |
| HTTP | 请求一个地址，可以设置方法、请求头和内容 |
| Python | 运行 Agent 内置的 Python 脚本 |
| Go | 运行 Agent 内置的 Go 处理程序 |

Python 和 Go 任务只能选择 Agent 已经上报的脚本，后台不能上传或编写脚本。

## 触发方式

- **Cron**：按表达式触发，保存前可以预览之后五次的时间。
- **固定间隔**：每隔一段时间触发一次，不管上一次是否结束。
- **固定延时**：上一次结束后，等待指定时间再触发。
- **手动或接口**：在后台点击，或者由[开放 API](/docs/open-api) 触发。

自动触发的相邻两次至少间隔 10 秒。

## 选择由谁执行

任务绑定的是运行环境，不是某台机器。还可以用标签缩小范围，例如只让带有 `region: hangzhou` 的节点执行。节点增减后不用修改任务。

## 失败处理

可以设置超时时间、重试次数和重试间隔。上一次还没结束又到了触发时间，可以选择排队、丢弃这一次，或者中止上一次。

任务失败或超时后，按「任务中心 → 任务告警」的规则发送通知。

> [!TIP] 密码类参数请勾选「加密」
> 加密后的参数在页面上只显示「已设置」，执行记录里也不会保存它的内容。
$doc$, 'doc', 1, 80, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130109, 'default', 130003, '接入 Agent', 'agents', '在自己的机器上部署执行程序，并接入平台。', $doc$
Agent 是独立运行的程序，由它主动连接平台领取任务，所以执行任务的机器不需要开放入站端口。

## 接入步骤

1. 在 Server 配置里开启 Agent 网关，并配置好加密主密钥。
2. 在「Agent中心 → 运行环境」新建环境，例如生产和预发。
3. 在「Agent中心 → 节点配置」设置证书，按系统和架构下载 Agent。
4. 在目标机器上检查并启动：

```bash
# 检查能否连上平台
./vogo-agent-task -health-check

# 启动
./vogo-agent-task
```

下载的程序已经带有平台地址和环境信息，不需要另写配置文件。

## 审核节点

下载时可以选择是否附带一次性票据：

| 方式 | 适合 |
| --- | --- |
| 带票据 | 自动化部署，首次连接直接可用 |
| 不带票据 | 人工审核，在「Agent节点」里批准后可用 |

## 安全

Agent 和平台之间使用双向证书认证。每个节点有自己的证书和身份，停用或删除后连接会立即断开。

## 升级与下线

先在「Agent节点」把节点设为排空，它不再领取新任务。等正在运行的任务结束后，再停止进程。
$doc$, 'doc', 1, 90, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130110, 'default', 130003, '监控与告警', 'monitoring', '查看运行状态，在出问题时收到通知。', $doc$
## 监控大盘

「系统监控 → 监控大盘」汇总请求量、错误率、响应耗时、主机资源和依赖状态。点模块可以继续查看具体接口。

「请求分析」按接口列出慢请求数、平均耗时和 P95 耗时，适合定位变慢的功能。

## 告警规则

在「系统监控 → 告警规则」新增规则，每分钟评估一次。常用的指标：

| 指标 | 什么时候告警 |
| --- | --- |
| 主机 CPU、内存、磁盘使用率 | 任一节点超过阈值 |
| PostgreSQL、Redis 可用性 | 任一节点连接失败 |
| Agent 离线时长 | 有节点离线超过设定时间 |
| 任务排队时长 | 排队最久的任务超过设定时间 |

可以要求连续命中几次才告警，避免偶发波动造成打扰。

## 通知与恢复

告警可以发到站内信、邮件、Webhook，以及飞书、Lark、企业微信、钉钉等机器人。指标恢复正常后会再发一条恢复通知，写明持续了多久。

> [!TIP] 计划内的维护
> 给规则设置静默期，期间不会发送通知。
$doc$, 'doc', 1, 100, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130111, 'default', 130003, '审批流程', 'flows', '设计表单和审批节点，处理待办。', $doc$
## 定义流程

在「流程中心 → 流程定义」依次完成：

1. 填写名称和分类。
2. 设计申请表单。
3. 编排审批和抄送节点。
4. 选择哪些角色可以发起。
5. 检查并发布。

修改草稿不影响已发布的版本，进行中的流程始终按发起时的版本走完。

## 审批节点

| 设置 | 说明 |
| --- | --- |
| 处理人 | 指定用户、角色成员，或发起人的部门负责人 |
| 会签 | 所有处理人都同意才通过 |
| 或签 | 任意一人同意就通过 |
| 条件 | 按表单内容决定是否经过这个节点 |

抄送只是告知，不影响流程继续。

## 办理

审批人在「流程中心 → 我的待办」处理，可以同意、拒绝、退回或转交。待办按紧急程度和截止时间排列。

休假时可以设置委托，生效期内新产生的审批会交给受托人。

> [!NOTE] 审批人离职或停用怎么办
> 流程会停在该节点并通知管理员。管理员在流程详情里改派给其他人，流程继续往下走。
$doc$, 'doc', 1, 110, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130112, 'default', 130004, '企业身份源', 'identity-sources', '用企业已有的账号登录后台，并同步组织架构。', $doc$
让员工用企业已有的账号登录后台，并把部门和人员同步过来。只用于后台账号，与会员登录无关。

## 支持的来源

| 来源 | 登录 | 同步组织 |
| --- | --- | --- |
| LDAP、Active Directory | 支持 | 支持 |
| 企业微信、飞书、Lark、钉钉 | 支持 | 支持 |
| Okta、Authing、Entra ID、Google Workspace、Keycloak | 支持 | 支持 |
| Moka People、北森 | 不支持 | 支持 |
| 通用 OAuth 2.0、OIDC、SAML 2.0 | 支持 | 不支持 |

## 配置步骤

1. 在「组织架构 → 身份源管理」新建身份源，新建后默认停用。
2. 填写连接信息，测试连接和登录。
3. 设置哪些部门或用户组可以登录。
4. 设置部门或用户组对应的角色。
5. 生成同步预览，核对新增、变更和冲突后启用。

> [!WARNING] 同名账号不会自动合并
> 已有的本地账号需要在「账号绑定」里手动绑定。绑定后本地密码不再可用，改由企业账号验证。

## 自动创建账号

默认关闭。开启时必须同时设置准入范围和角色映射，并且不能映射到内置的管理员角色。
$doc$, 'doc', 1, 120, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130113, 'default', 130004, '登录安全', 'login-security', '锁定、验证码、二次验证和管理员保护。', $doc$
登录相关的规则集中在「安全中心」。新装系统的默认值偏宽松，上线前请按需要收紧。

## 默认规则

| 规则 | 默认值 |
| --- | --- |
| 登录失败锁定 | 失败 5 次，锁定 30 分钟 |
| 图形验证码 | 失败 3 次后要求输入 |
| 密码长度 | 至少 8 位 |
| 密码有效期 | 不过期 |
| 二次验证 | 不强制 |

锁定只针对出错的那个 IP 和账号，其他地方登录同一个账号不受影响。

## 上线前检查

- 要求后台账号开启二次验证。
- 设置密码复杂度，并禁止重复使用最近的密码。
- 给后台设置登录 IP 白名单。
- 开启异常登录提醒。

## 管理员的额外保护

重置管理员密码、修改管理员的邮箱或手机号、移除管理权限时，操作人要再输入一次自己的动态码。相关的人会收到通知。

> [!IMPORTANT] 先绑定验证器
> 操作人没有绑定验证器时，即使有权限也不能执行这些操作。请管理员先在「个人中心 → 账号安全」绑定。

## 日志

后台登录和操作都有记录，可以在「安全中心」查询和导出。也可以通过「系统管理 → 日志外发」推送到 Kafka、Elasticsearch、Splunk 或自己的 HTTP 接口。
$doc$, 'doc', 1, 130, NOW());
INSERT INTO shared.cms_article (id, tenant_id, category_id, title, slug, summary, content, type, status, sort, published_at)
VALUES (130114, 'default', 130004, '开放 API', 'open-api', '创建应用、签发 Token，从外部系统触发任务。', $doc$
外部系统通过应用和 Token 调用开放接口。目前开放的是**触发任务**。

## 创建应用

1. 在「API 管理 → 应用」新建应用。
2. 选择允许调用的接口，并指定可以触发的任务。
3. 按需要设置来源 IP 白名单、每分钟额度和每日配额。
4. 签发 Token。

> [!WARNING] Token 只显示一次
> 系统只保存摘要，关闭窗口后无法再次查看。请立即保存到安全的地方。

## 发起调用

```bash
curl -X POST https://你的域名/api/v1/job/trigger \
  -H "Authorization: Bearer $VOGO_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"requestId": "order-sync-20260101", "params": {"date": "2026-01-01"}}'
```

`requestId` 用来防止重复触发：同一个值重复提交，任务只执行一次。最长 64 个字符。

`params` 是传给任务的参数，可以不传。接口受理后立即返回执行编号，不等任务运行结束：

```json
{
  "executionId": "1893021745523",
  "accepted": true
}
```

## 轮换 Token

每个应用最多同时有 2 个有效的 Token。轮换时可以选择旧 Token 立即失效，或者保留 1 小时到 30 天的过渡期。

## 调用被拒绝

| 返回 | 常见原因 |
| --- | --- |
| 没有权限 | Token 错误或过期、应用未启用、IP 不在白名单、没有授权这个任务 |
| HTTP 429 | 超过每分钟额度或每日配额 |

具体原因在「API 管理 → 调用日志」里查看，不会返回给调用方。
$doc$, 'doc', 1, 140, NOW());

COMMIT;
