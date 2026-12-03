-- ============================================
-- Vogo 后台管理系统 - shared schema 当前态初始化脚本
-- 生成日期: 2026-05-18
-- 说明: 当前态初始化快照，不包含历史迁移过程；执行前由操作者自行准备空数据库。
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
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_dept_pkey PRIMARY KEY (id)
);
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
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_menu_pkey PRIMARY KEY (id)
);
-- shared.admin_notice
CREATE TABLE shared.admin_notice (
    source_kind character varying(16) DEFAULT 'announcement' NOT NULL CHECK (source_kind IN ('announcement','system','task')),
    source_key character varying(128) DEFAULT '' NOT NULL,
    delivery_settings jsonb DEFAULT '{}' NOT NULL CHECK (jsonb_typeof(delivery_settings)='object'),
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    title character varying(128) NOT NULL,
    content text DEFAULT ''::text,
    type smallint DEFAULT 1,
    status smallint DEFAULT 1,
    target_type character varying(16) DEFAULT 'all'::character varying NOT NULL,
    target_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    published_at timestamp with time zone,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT admin_notice_pkey PRIMARY KEY (id),
    delete_batch_id bigint
);
COMMENT ON COLUMN shared.admin_notice.delete_batch_id IS '所属主记录删除批次；独立删除为空';
-- shared.admin_notice_recipient
CREATE TABLE shared.admin_notice_recipient (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    notice_id bigint NOT NULL,
    user_id bigint NOT NULL,
    is_read boolean DEFAULT false NOT NULL,
    read_at timestamp with time zone,
    dismissed_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT admin_notice_recipient_pkey PRIMARY KEY (id),
    deleted_by bigint,
    delete_batch_id bigint
);
COMMENT ON COLUMN shared.admin_notice_recipient.delete_batch_id IS '所属主记录删除批次；独立删除为空';
COMMENT ON COLUMN shared.admin_notice_recipient.deleted_by IS '删除人';
-- shared.admin_post
CREATE TABLE shared.admin_post (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(64) NOT NULL,
    code character varying(64) NOT NULL,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT admin_post_pkey PRIMARY KEY (id)
);
-- shared.admin_role
CREATE TABLE shared.admin_role (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(64) NOT NULL,
    code character varying(64) NOT NULL,
    data_scope smallint DEFAULT 3,
    field_permissions jsonb DEFAULT '[]'::jsonb NOT NULL,
    api_permissions jsonb DEFAULT '[]'::jsonb NOT NULL,
    CONSTRAINT chk_admin_role_api_permissions CHECK (jsonb_typeof(api_permissions) = 'array'),
    valid_from timestamp with time zone,
    valid_until timestamp with time zone,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    is_builtin boolean DEFAULT false NOT NULL,
    delete_batch_id bigint,
    CONSTRAINT admin_role_pkey PRIMARY KEY (id),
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
);
-- shared.admin_role_menu
CREATE TABLE shared.admin_role_menu (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    role_id bigint NOT NULL,
    menu_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    deleted_by bigint,
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_role_menu_pkey PRIMARY KEY (id)
);
-- shared.admin_role_dept
CREATE TABLE shared.admin_role_dept (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    role_id bigint NOT NULL,
    dept_id bigint NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    deleted_by bigint,
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_role_dept_pkey PRIMARY KEY (id)
);
-- shared.admin_user
CREATE TABLE shared.admin_user (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    username character varying(64) NOT NULL,
    password character varying(128),
    local_login_enabled boolean NOT NULL DEFAULT true,
    identity_source_id bigint NOT NULL DEFAULT 0,
    real_name character varying(64) DEFAULT ''::character varying,
    avatar character varying(255) DEFAULT ''::character varying,
    email character varying(128) DEFAULT ''::character varying,
    phone character varying(20) DEFAULT ''::character varying,
    notification_preferences jsonb DEFAULT '{"systemMessage": true, "announcement": true}'::jsonb NOT NULL,
    gender smallint DEFAULT 0,
    dept_id bigint DEFAULT 0,
    post_ids character varying(255) DEFAULT ''::character varying,
    valid_from timestamp with time zone,
    valid_until timestamp with time zone,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    must_change_password boolean DEFAULT false NOT NULL,
    locked_until timestamp with time zone,
    last_login_at timestamp with time zone,
    delete_batch_id bigint,
    login_failure_reset_at timestamp with time zone,
    lock_screen_preferences jsonb,
    preferences jsonb,
    CONSTRAINT admin_user_pkey PRIMARY KEY (id),
    CONSTRAINT chk_admin_user_local_credential CHECK (NOT local_login_enabled OR (password IS NOT NULL AND length(password)>0)),
    CONSTRAINT chk_admin_user_validity CHECK (valid_from IS NULL OR valid_until IS NULL OR valid_until >= valid_from)
);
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
);
-- shared.admin_user_role
CREATE TABLE shared.admin_user_role (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    user_id bigint NOT NULL,
    role_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    deleted_by bigint,
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_user_role_pkey PRIMARY KEY (id)
);
-- shared.admin_user_data_scope
CREATE TABLE shared.admin_user_data_scope (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    user_id bigint NOT NULL,
    dept_id bigint NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    deleted_by bigint,
    deleted_at timestamp with time zone,
    delete_batch_id bigint,
    CONSTRAINT admin_user_data_scope_pkey PRIMARY KEY (id)
);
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
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT cms_article_pkey PRIMARY KEY (id),
    CONSTRAINT chk_cms_article_category CHECK (category_id >= 0),
    CONSTRAINT chk_cms_article_status CHECK (status IN (0, 1, 2))
);
-- shared.cms_block
CREATE TABLE shared.cms_block (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    page_slug character varying(120) DEFAULT 'home'::character varying NOT NULL,
    code character varying(120) NOT NULL,
    title character varying(160) NOT NULL,
    subtitle character varying(255) DEFAULT ''::character varying NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    image character varying(512) DEFAULT ''::character varying NOT NULL,
    link_url character varying(512) DEFAULT ''::character varying NOT NULL,
    extra jsonb DEFAULT '{}'::jsonb NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    delete_parent_id bigint,
    CONSTRAINT cms_block_pkey PRIMARY KEY (id),
    CONSTRAINT chk_cms_block_status CHECK (status IN (1, 2)),
    CONSTRAINT chk_cms_block_extra CHECK (jsonb_typeof(extra) = 'object')
);
COMMENT ON COLUMN shared.cms_block.delete_parent_id IS '软删除时的原父记录 ID，防止同名父记录重建后关联错位';
CREATE INDEX idx_cms_block_deleted_parent ON shared.cms_block (tenant_id,delete_parent_id) WHERE deleted_at IS NOT NULL;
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
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT cms_category_pkey PRIMARY KEY (id),
    CONSTRAINT chk_cms_category_parent CHECK (pid >= 0),
    CONSTRAINT chk_cms_category_status CHECK (status IN (1, 2))
);
-- shared.cms_page
CREATE TABLE shared.cms_page (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    title character varying(160) NOT NULL,
    slug character varying(120) NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    seo_title character varying(200) DEFAULT ''::character varying NOT NULL,
    seo_keywords character varying(255) DEFAULT ''::character varying NOT NULL,
    seo_description character varying(500) DEFAULT ''::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT cms_page_pkey PRIMARY KEY (id),
    CONSTRAINT chk_cms_page_status CHECK (status IN (1, 2))
);
-- shared.gen_codes
CREATE TABLE shared.gen_codes (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    gen_type integer DEFAULT 10 NOT NULL,
    gen_template integer DEFAULT 0,
    var_name character varying(255) NOT NULL,
    options jsonb DEFAULT '{"tree":{"titleColumn":"","styleType":1},"headOps":[],"columnOps":[],"autoOps":[],"menu":{"pid":"0","icon":"","name":"","sort":0},"presetStep":{"formGridCols":2}}'::jsonb NOT NULL,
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
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT gen_codes_pkey PRIMARY KEY (id),
    CONSTRAINT chk_gen_codes_options CHECK (
        jsonb_typeof(options) = 'object'
        AND options ?& ARRAY['tree', 'headOps', 'columnOps', 'autoOps', 'menu', 'presetStep']
        AND jsonb_typeof(options->'tree') = 'object'
        AND (options->'tree') ?& ARRAY['titleColumn', 'styleType']
        AND jsonb_typeof(options->'headOps') = 'array'
        AND jsonb_typeof(options->'columnOps') = 'array'
        AND jsonb_typeof(options->'autoOps') = 'array'
        AND jsonb_typeof(options->'menu') = 'object'
        AND (options->'menu') ?& ARRAY['pid', 'icon', 'name', 'sort']
        AND jsonb_typeof(options->'presetStep') = 'object'
        AND (options->'presetStep') ? 'formGridCols'
    ),
    CONSTRAINT chk_gen_codes_master_columns CHECK (jsonb_typeof(master_columns) = 'array')
);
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
    created_at timestamp with time zone DEFAULT now(),
    updated_by bigint,
    deleted_by bigint,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    CONSTRAINT sys_attachment_pkey PRIMARY KEY (id)
);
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
    retry_count integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    queued_at timestamp with time zone DEFAULT now() NOT NULL,
    processed_at timestamp with time zone,
    purge_requested boolean DEFAULT false NOT NULL,
    CONSTRAINT sys_attachment_delete_queue_pkey PRIMARY KEY (id),
    CONSTRAINT chk_sys_attachment_delete_queue_locator CHECK (btrim(url) <> '')
);
COMMENT ON COLUMN shared.sys_attachment_delete_queue.queued_at IS '开始等待处理的时间；人工重试或重新申请清理时更新，用于计算积压时长';
COMMENT ON COLUMN shared.sys_attachment_delete_queue.purge_requested IS '已请求永久删除；对象清理成功后才移除元数据，与恢复互斥';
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
    CONSTRAINT sys_export_task_pkey PRIMARY KEY (id),
    CONSTRAINT chk_sys_export_task_status CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled', 'expired')),
    CONSTRAINT chk_sys_export_task_progress CHECK (progress BETWEEN 0 AND 100),
    CONSTRAINT chk_sys_export_task_row_count CHECK (row_count >= 0),
    CONSTRAINT chk_sys_export_task_attachment CHECK (attachment_id >= 0),
    CONSTRAINT chk_sys_export_task_query CHECK (jsonb_typeof(query) = 'object')
);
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
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_config_pkey PRIMARY KEY (id)
);
-- shared.sys_config_change
CREATE TABLE shared.sys_config_change (
    id bigint NOT NULL,
    tenant_id character varying(32) NOT NULL,
    config_key character varying(128) NOT NULL,
    old_value text,
    new_value text,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sys_config_change_pkey PRIMARY KEY (id)
);
-- shared.app_config
CREATE TABLE shared.app_config (
    id bigint NOT NULL,
    config_key character varying(128) NOT NULL,
    config_value text DEFAULT ''::text,
    value_type character varying(32) DEFAULT 'string'::character varying,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT app_config_pkey PRIMARY KEY (id)
);
-- shared.config_app
CREATE TABLE shared.config_app (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    app_id character varying(64) NOT NULL,
    name character varying(128) NOT NULL,
    owner character varying(128) DEFAULT ''::character varying NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT config_app_pkey PRIMARY KEY (id)
);
-- shared.config_environment
CREATE TABLE shared.config_environment (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    app_id bigint NOT NULL,
    code character varying(32) NOT NULL,
    name character varying(64) NOT NULL,
    require_approval boolean DEFAULT false NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT config_environment_pkey PRIMARY KEY (id)
);
-- shared.config_cluster
CREATE TABLE shared.config_cluster (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    environment_id bigint NOT NULL,
    code character varying(64) NOT NULL,
    name character varying(128) NOT NULL,
    data_center character varying(64) DEFAULT ''::character varying NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT config_cluster_pkey PRIMARY KEY (id)
);
-- shared.config_namespace
CREATE TABLE shared.config_namespace (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    app_id bigint NOT NULL,
    cluster_id bigint NOT NULL,
    name character varying(128) NOT NULL,
    format character varying(16) DEFAULT 'properties'::character varying NOT NULL,
    is_public boolean DEFAULT false NOT NULL,
    current_release_id bigint,
    current_gray_release_id bigint,
    draft_version bigint DEFAULT 0 NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT config_namespace_pkey PRIMARY KEY (id)
);
-- shared.config_namespace_link
CREATE TABLE shared.config_namespace_link (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    target_cluster_id bigint NOT NULL,
    source_namespace_id bigint NOT NULL,
    namespace_name character varying(128) NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT config_namespace_link_pkey PRIMARY KEY (id)
);
-- shared.config_item
CREATE TABLE shared.config_item (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    namespace_id bigint NOT NULL,
    key character varying(256) NOT NULL,
    value text DEFAULT ''::text NOT NULL,
    value_type character varying(16) DEFAULT 'string'::character varying NOT NULL,
    is_secret boolean DEFAULT false NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT config_item_pkey PRIMARY KEY (id)
);
-- shared.config_release
CREATE TABLE shared.config_release (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    namespace_id bigint NOT NULL,
    release_key character varying(64) NOT NULL,
    version bigint NOT NULL,
    source_draft_version bigint DEFAULT 0 NOT NULL,
    title character varying(128) NOT NULL,
    comment text DEFAULT ''::text NOT NULL,
    release_type character varying(16) DEFAULT 'normal'::character varying NOT NULL,
    snapshot jsonb DEFAULT '{}'::jsonb NOT NULL,
    checksum character varying(64) NOT NULL,
    gray_rule jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(16) DEFAULT 'pending'::character varying NOT NULL,
    base_release_id bigint,
    requested_by bigint,
    reviewed_by bigint,
    review_comment text DEFAULT ''::text NOT NULL,
    requested_at timestamp with time zone DEFAULT now(),
    reviewed_at timestamp with time zone,
    published_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    CONSTRAINT config_release_pkey PRIMARY KEY (id)
);
-- shared.config_release_message
CREATE TABLE shared.config_release_message (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    app_id bigint NOT NULL,
    environment_id bigint NOT NULL,
    cluster_id bigint NOT NULL,
    namespace_id bigint NOT NULL,
    namespace_name character varying(128) NOT NULL,
    release_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT config_release_message_pkey PRIMARY KEY (id)
);
-- shared.config_instance
CREATE TABLE shared.config_instance (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    app_id bigint NOT NULL,
    environment_id bigint NOT NULL,
    cluster_name character varying(64) NOT NULL,
    data_center character varying(64) DEFAULT ''::character varying NOT NULL,
    namespace_name character varying(128) NOT NULL,
    key_id character varying(64) NOT NULL,
    client_ip character varying(64) DEFAULT ''::character varying NOT NULL,
    labels jsonb DEFAULT '{}'::jsonb NOT NULL,
    release_key character varying(64) DEFAULT ''::character varying NOT NULL,
    last_seen_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    CONSTRAINT config_instance_pkey PRIMARY KEY (id)
);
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
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    definition_version bigint DEFAULT 1 NOT NULL,
    next_trigger_at timestamp with time zone,
    CONSTRAINT sys_cron_pkey PRIMARY KEY (id),
    CONSTRAINT chk_sys_cron_version CHECK (definition_version > 0),
    CONSTRAINT chk_sys_cron_misfire CHECK (misfire_policy IN (0, 1)),
    CONSTRAINT chk_sys_cron_status CHECK (status IN (1, 2))
);
-- shared.sys_cron_log
CREATE TABLE shared.sys_cron_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    task_name character varying(128) NOT NULL,
    invoke_target character varying(255) NOT NULL,
    status smallint DEFAULT 3 NOT NULL,
    error text DEFAULT ''::text NOT NULL,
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
    CONSTRAINT sys_cron_log_pkey PRIMARY KEY (id),
    CONSTRAINT uk_sys_cron_log_request UNIQUE (tenant_id, request_id),
    CONSTRAINT chk_sys_cron_log_version CHECK (definition_version > 0),
    CONSTRAINT chk_sys_cron_log_trigger CHECK (trigger_kind IN ('scheduled', 'manual', 'retry')),
    CONSTRAINT chk_sys_cron_log_status CHECK (status IN (0, 1, 2, 3, 4, 5))
);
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
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    delete_parent_id bigint,
    CONSTRAINT sys_dict_data_pkey PRIMARY KEY (id)
);
COMMENT ON COLUMN shared.sys_dict_data.delete_parent_id IS '软删除时的原父记录 ID，防止同名父记录重建后关联错位';
CREATE INDEX idx_sys_dict_data_deleted_parent ON shared.sys_dict_data (tenant_id,delete_parent_id) WHERE deleted_at IS NOT NULL;
-- shared.sys_dict_type
CREATE TABLE shared.sys_dict_type (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(64) NOT NULL,
    type character varying(64) NOT NULL,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    is_builtin boolean DEFAULT false NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_dict_type_pkey PRIMARY KEY (id)
);
-- shared.sys_log
CREATE TABLE shared.sys_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    title character varying(128) DEFAULT ''::character varying,
    method character varying(16) DEFAULT ''::character varying,
    url character varying(512) DEFAULT ''::character varying,
    ip character varying(64) DEFAULT ''::character varying,
    user_agent character varying(512) DEFAULT ''::character varying,
    request_body text DEFAULT ''::text,
    response_body text DEFAULT ''::text,
    status smallint DEFAULT 1,
    duration integer DEFAULT 0,
    user_id bigint DEFAULT 0,
    username character varying(64) DEFAULT ''::character varying,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT sys_log_pkey PRIMARY KEY (id)
);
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
    login_time timestamp with time zone DEFAULT now(),
    CONSTRAINT sys_login_log_pkey PRIMARY KEY (id)
);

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
    CONSTRAINT monitor_request_bucket_pkey PRIMARY KEY (id),
    CONSTRAINT chk_monitor_request_bucket_status_class CHECK (status_class IN ('2xx', '3xx', '4xx', '5xx')),
    CONSTRAINT chk_monitor_request_bucket_counts CHECK (request_count >= 0 AND error_count >= 0 AND slow_count >= 0 AND duration_sum_ms >= 0 AND duration_max_ms >= 0),
    CONSTRAINT chk_monitor_request_bucket_histogram CHECK (jsonb_typeof(duration_buckets) = 'array')
);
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
    silenced_until timestamp with time zone,
	current_hits integer DEFAULT 0 NOT NULL,
	last_evaluated_at timestamp with time zone,
	last_notified_at timestamp with time zone,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT monitor_alert_rule_pkey PRIMARY KEY (id),
    CONSTRAINT chk_monitor_alert_rule_metric CHECK (metric IN ('request.error_rate', 'request.p95_ms', 'host.cpu_percent', 'host.memory_percent', 'host.disk_percent', 'database.available', 'redis.available', 'telemetry.dropped', 'cron.failed_count', 'queue.backlog_seconds')),
    CONSTRAINT chk_monitor_alert_rule_comparator CHECK (comparator IN ('>', '>=', '<', '<=', '=', '!=')),
    CONSTRAINT chk_monitor_alert_rule_limits CHECK (window_minutes > 0 AND consecutive_hits > 0 AND cooldown_seconds >= 60 AND current_hits >= 0),
    CONSTRAINT chk_monitor_alert_rule_status CHECK (status IN (1, 2)),
    CONSTRAINT chk_monitor_alert_rule_json CHECK (jsonb_typeof(channels) = 'array' AND jsonb_typeof(receivers) IN ('array', 'object'))
);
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
    detail jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT monitor_alert_incident_pkey PRIMARY KEY (id),
    CONSTRAINT chk_monitor_alert_incident_status CHECK (status IN ('firing', 'acknowledged', 'resolved')),
    CONSTRAINT chk_monitor_alert_incident_occurrence CHECK (occurrence_count > 0),
    CONSTRAINT chk_monitor_alert_incident_detail CHECK (jsonb_typeof(detail) = 'object')
);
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
    scheduled_at timestamp with time zone DEFAULT now() NOT NULL,
    sent_at timestamp with time zone,
    error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT monitor_alert_delivery_pkey PRIMARY KEY (id),
    CONSTRAINT chk_monitor_alert_delivery_channel CHECK (channel IN ('inbox', 'email', 'webhook')),
    CONSTRAINT chk_monitor_alert_delivery_status CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'cancelled')),
    CONSTRAINT chk_monitor_alert_delivery_retry CHECK (retry_count >= 0)
);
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
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    avatar_attachment_id bigint,
    local_login_enabled boolean NOT NULL DEFAULT true,
    CONSTRAINT tenant_member_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_member_user_id_format CHECK (user_id ~ '^[a-z0-9]{10}$' AND user_id ~ '[a-z]' AND user_id ~ '[0-9]'),
    CONSTRAINT chk_tenant_member_balance_nonnegative CHECK (balance >= 0),
    CONSTRAINT chk_tenant_member_points_nonnegative CHECK (points >= 0),
    CONSTRAINT chk_tenant_member_gender CHECK (gender IN (0, 1, 2)),
    CONSTRAINT chk_tenant_member_status CHECK (status IN (1, 2)),
    CONSTRAINT chk_tenant_member_avatar CHECK (avatar_attachment_id IS NULL OR avatar_attachment_id >= 0),
    CONSTRAINT chk_tenant_member_local_credential CHECK(NOT local_login_enabled OR (password IS NOT NULL AND length(password)>0))
);
-- shared.tenant_member_level
CREATE TABLE shared.tenant_member_level (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(100) NOT NULL,
    code character varying(64) NOT NULL,
    points_min bigint DEFAULT 0 NOT NULL,
    discount numeric(5,2) DEFAULT 1.00 NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT tenant_member_level_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_member_level_values CHECK (points_min >= 0 AND discount >= 0 AND discount <= 1),
    CONSTRAINT chk_tenant_member_level_status CHECK (status IN (1, 2))
);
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
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT tenant_member_login_log_pkey PRIMARY KEY (id)
);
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
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT tenant_member_points_log_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_member_points_log_balance CHECK (balance >= 0),
    CONSTRAINT chk_member_points_request CHECK ((change_type <> 'adjust' OR request_id IS NOT NULL) AND (request_id IS NULL OR request_id ~ '^[A-Za-z0-9_-]{16,64}$'))
);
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
    CONSTRAINT tenant_member_group_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_member_group_status CHECK (status IN (1, 2))
);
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
    CONSTRAINT tenant_member_menu_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_member_menu_type CHECK (menu_type IN ('menu', 'link')),
    CONSTRAINT chk_tenant_member_menu_status CHECK (status IN (1, 2))
);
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
    CONSTRAINT tenant_member_group_menu_pkey PRIMARY KEY (id)
);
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
    CONSTRAINT tenant_member_balance_log_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_member_balance_values CHECK (before_balance >= 0 AND after_balance >= 0)
);
-- shared.tenant_member_checkin
CREATE TABLE shared.tenant_member_checkin (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    member_id bigint NOT NULL,
    checkin_date date NOT NULL,
    reward_points bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tenant_member_checkin_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_member_checkin_reward CHECK (reward_points >= 0)
);
-- shared.tenant_member_notice
CREATE TABLE shared.tenant_member_notice (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    title character varying(200) NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    target_type character varying(16) DEFAULT 'all'::character varying NOT NULL,
    target_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    status smallint DEFAULT 0 NOT NULL,
    published_at timestamp with time zone,
    sort integer DEFAULT 0 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT tenant_member_notice_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_member_notice_target CHECK (target_type IN ('all', 'groups', 'members')),
    CONSTRAINT chk_tenant_member_notice_status CHECK (status IN (0, 1, 2)),
    CONSTRAINT chk_tenant_member_notice_targets CHECK (jsonb_typeof(target_ids) = 'array'),
    delete_batch_id bigint
);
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
    CONSTRAINT tenant_member_notice_recipient_pkey PRIMARY KEY (id),
    delete_batch_id bigint
);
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
    CONSTRAINT sms_template_pkey PRIMARY KEY (id),
    CONSTRAINT chk_sms_template_status CHECK (status IN (1, 2))
);
-- shared.sms_variable
CREATE TABLE shared.sms_variable (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    code character varying(64) NOT NULL,
    name character varying(128) NOT NULL,
    example character varying(255) DEFAULT ''::character varying NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT sms_variable_pkey PRIMARY KEY (id),
    CONSTRAINT chk_sms_variable_status CHECK (status IN (1, 2))
);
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
    sent_at timestamp with time zone,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sms_send_log_pkey PRIMARY KEY (id),
    CONSTRAINT chk_sms_send_log_request_id CHECK (request_id ~ '^([A-Za-z0-9_-]{16,64}|sys:[a-z]+(:[0-9]+)+)$'),
    CONSTRAINT chk_sms_send_log_status CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'unknown')),
    CONSTRAINT chk_sms_send_log_variables CHECK (jsonb_typeof(variables) = 'object')
);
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
    CONSTRAINT agent_runtime_environment_pkey PRIMARY KEY (id),
    CONSTRAINT chk_agent_runtime_environment_status CHECK (status IN ('disabled', 'enabled')),
    delete_batch_id bigint
);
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
    trusted_execution boolean DEFAULT false NOT NULL,
    settings jsonb DEFAULT '{}'::jsonb NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    status character varying(16) DEFAULT 'enabled'::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT agent_configuration_pkey PRIMARY KEY (id),
    CONSTRAINT chk_agent_configuration_type CHECK (agent_type ~ '^[a-z][a-z0-9_-]{0,31}$'),
    CONSTRAINT chk_agent_configuration_route CHECK (route_strategy IN ('first', 'last', 'round_robin', 'random', 'consistent_hash', 'lfu', 'lru', 'failover', 'busyover', 'sharding_broadcast')),
    CONSTRAINT chk_agent_configuration_block CHECK (block_strategy IN ('serial', 'discard_later', 'cover_early')),
    CONSTRAINT chk_agent_configuration_limits CHECK (max_concurrency > 0 AND revision > 0),
    CONSTRAINT chk_agent_configuration_json CHECK (jsonb_typeof(settings) = 'object'),
    CONSTRAINT chk_agent_configuration_status CHECK (status IN ('disabled', 'enabled')),
    delete_batch_id bigint
);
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
    CONSTRAINT agent_enrollment_ticket_pkey PRIMARY KEY (id),
    CONSTRAINT chk_agent_enrollment_ticket_hash CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    -- 用过的票据在节点删除时作废（revoked），保留使用记录便于追溯。
    CONSTRAINT chk_agent_enrollment_ticket_usage CHECK (
        (status IN ('consumed', 'revoked') AND used_at IS NOT NULL
            AND used_machine_id ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$'
            AND used_agent_id ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$')
        OR (status <> 'consumed' AND used_machine_id = '' AND used_agent_id = '')
    ),
    CONSTRAINT chk_agent_enrollment_ticket_status CHECK (status IN ('issued', 'consumed', 'revoked', 'expired'))
);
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
    total_slots integer DEFAULT 1 NOT NULL,
    available_slots integer DEFAULT 0 NOT NULL,
    config_revision bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'pending'::character varying NOT NULL,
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
    CONSTRAINT agent_node_pkey PRIMARY KEY (id),
    CONSTRAINT chk_agent_node_machine_id CHECK (machine_id ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$'),
    CONSTRAINT chk_agent_node_type CHECK (agent_type ~ '^[a-z][a-z0-9_-]{0,31}$'),
    CONSTRAINT chk_agent_node_agent_id CHECK (agent_id ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$'),
    CONSTRAINT chk_agent_node_slots CHECK (total_slots > 0 AND available_slots >= 0 AND available_slots <= total_slots),
    CONSTRAINT chk_agent_node_labels CHECK (jsonb_typeof(labels) = 'object'),
    CONSTRAINT chk_agent_node_capabilities CHECK (jsonb_typeof(capabilities) = 'array'),
    CONSTRAINT chk_agent_node_status CHECK (status IN ('pending', 'online', 'offline', 'draining', 'disabled', 'revoked'))
);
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
    CONSTRAINT agent_certificate_authority_pkey PRIMARY KEY (id),
    CONSTRAINT chk_agent_certificate_authority_ciphertext CHECK (jsonb_typeof(private_key_ciphertext) = 'object'),
    CONSTRAINT chk_agent_certificate_authority_validity CHECK (not_after > not_before),
    CONSTRAINT chk_agent_certificate_authority_status CHECK (status IN ('disabled', 'enabled', 'revoked'))
);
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
    CONSTRAINT agent_node_certificate_pkey PRIMARY KEY (id),
    CONSTRAINT chk_agent_node_certificate_validity CHECK (not_after > not_before),
    CONSTRAINT chk_agent_node_certificate_status CHECK (status IN ('disabled', 'enabled', 'revoked'))
);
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
    CONSTRAINT agent_diagnostic_sample_pkey PRIMARY KEY (id),
    CONSTRAINT chk_agent_diagnostic_sample_values CHECK (cpu_percent >= 0 AND memory_bytes >= 0 AND heap_bytes >= 0 AND disk_free_bytes >= 0 AND goroutines >= 0 AND gc_pause_ns >= 0 AND open_fds >= 0 AND running_tasks >= 0 AND queue_depth >= 0 AND spool_bytes >= 0 AND outbox_items >= 0 AND dead_letter_items >= 0 AND reconnect_count >= 0 AND websocket_rtt_ms >= 0),
    CONSTRAINT chk_agent_diagnostic_sample_json CHECK (jsonb_typeof(handler_metrics) = 'object')
);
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
    CONSTRAINT job_definition_pkey PRIMARY KEY (id),
    CONSTRAINT chk_job_definition_schedule CHECK (schedule_type IN ('cron', 'fixed_interval', 'fixed_delay', 'none')),
    CONSTRAINT chk_job_definition_schedule_value CHECK ((schedule_type = 'cron' AND cron_expression <> '') OR (schedule_type IN ('fixed_interval', 'fixed_delay') AND interval_seconds >= 10) OR schedule_type = 'none'),
    CONSTRAINT chk_job_definition_misfire CHECK (misfire_policy IN ('ignore', 'fire_once', 'catch_up')),
    CONSTRAINT chk_job_definition_handler CHECK (handler_type IN ('http', 'command', 'shell', 'python', 'nodejs', 'php', 'powershell')),
    CONSTRAINT chk_job_definition_route CHECK (route_strategy IN ('inherit', 'first', 'last', 'round_robin', 'random', 'consistent_hash', 'lfu', 'lru', 'failover', 'busyover', 'sharding_broadcast')),
    CONSTRAINT chk_job_definition_block CHECK (block_strategy IN ('inherit', 'serial', 'discard_later', 'cover_early')),
    CONSTRAINT chk_job_definition_limits CHECK (timeout_seconds >= 0 AND retry_count >= 0 AND retry_interval_seconds >= 0 AND shard_count BETWEEN 1 AND 1000 AND max_concurrency > 0),
    CONSTRAINT chk_job_definition_json CHECK (jsonb_typeof(handler_params) = 'object' AND jsonb_typeof(agent_selector) = 'object'),
    CONSTRAINT chk_job_definition_status CHECK (status IN ('disabled', 'enabled')),
    delete_batch_id bigint
);
COMMENT ON COLUMN shared.job_definition.delete_batch_id IS '所属主记录删除批次；独立删除为空';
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
    CONSTRAINT job_dependency_pkey PRIMARY KEY (id),
    CONSTRAINT chk_job_dependency_cycle CHECK (parent_job_id <> child_job_id),
    CONSTRAINT chk_job_dependency_condition CHECK (condition IN ('success', 'failure', 'completed')),
    CONSTRAINT chk_job_dependency_status CHECK (status IN ('disabled', 'enabled')),
    delete_batch_id bigint
);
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
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT job_execution_pkey PRIMARY KEY (id),
    CONSTRAINT chk_job_execution_trigger CHECK (trigger_type IN ('cron', 'fixed_interval', 'fixed_delay', 'manual', 'api', 'parent', 'retry')),
    CONSTRAINT chk_job_execution_status CHECK (status IN ('queued', 'dispatching', 'running', 'succeeded', 'failed', 'timed_out', 'cancelling', 'cancelled', 'skipped')),
    CONSTRAINT chk_job_execution_progress CHECK (progress BETWEEN 0 AND 100),
    CONSTRAINT chk_job_execution_shards CHECK (total_shards > 0 AND success_shards >= 0 AND failed_shards >= 0),
    CONSTRAINT chk_job_execution_json CHECK (jsonb_typeof(definition_snapshot) = 'object' AND jsonb_typeof(trigger_params) = 'object' AND jsonb_typeof(result) = 'object')
);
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
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT job_execution_shard_pkey PRIMARY KEY (id),
    CONSTRAINT chk_job_execution_shard_index CHECK (shard_index >= 0 AND shard_index < shard_total),
    CONSTRAINT chk_job_execution_shard_status CHECK (status IN ('queued', 'dispatching', 'running', 'succeeded', 'failed', 'timed_out', 'cancelling', 'cancelled', 'skipped'))
);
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
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT job_execution_attempt_pkey PRIMARY KEY (id),
    CONSTRAINT chk_job_execution_attempt_no CHECK (attempt_no > 0),
    CONSTRAINT chk_job_execution_attempt_lease CHECK (lease_token >= 0),
    CONSTRAINT chk_job_execution_attempt_status CHECK (status IN ('queued', 'dispatching', 'running', 'succeeded', 'failed', 'timed_out', 'cancelling', 'cancelled', 'skipped')),
    log_bytes bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_job_execution_attempt_log_bytes CHECK (log_bytes >= 0)
);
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
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT job_log_chunk_pkey PRIMARY KEY (id),
    CONSTRAINT chk_job_log_chunk_seq CHECK (seq >= 0),
    CONSTRAINT chk_job_log_chunk_stream CHECK (stream IN ('stdout', 'stderr', 'system')),
    CONSTRAINT chk_job_log_chunk_level CHECK (level IN ('debug', 'info', 'warn', 'error'))
);
-- shared.job_alert_rule
CREATE TABLE shared.job_alert_rule (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    job_id bigint DEFAULT 0 NOT NULL,
    name character varying(128) NOT NULL,
    event_types jsonb DEFAULT '[]'::jsonb NOT NULL,
    channel character varying(16) NOT NULL,
    receivers jsonb DEFAULT '[]'::jsonb NOT NULL,
    cooldown_seconds integer DEFAULT 300 NOT NULL,
    status character varying(16) DEFAULT 'enabled'::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT job_alert_rule_pkey PRIMARY KEY (id),
    CONSTRAINT chk_job_alert_rule_status CHECK (status IN ('disabled', 'enabled')),
    CONSTRAINT chk_job_alert_rule_channel CHECK (channel IN ('inbox', 'email', 'webhook')),
    CONSTRAINT chk_job_alert_rule_cooldown CHECK (cooldown_seconds >= 60),
    CONSTRAINT chk_job_alert_rule_json CHECK (jsonb_typeof(event_types) = 'array' AND jsonb_typeof(receivers) = 'array')
);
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
    scheduled_at timestamp with time zone DEFAULT now() NOT NULL,
    sent_at timestamp with time zone,
    error_message text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT job_alert_event_pkey PRIMARY KEY (id),
    CONSTRAINT chk_job_alert_event_status CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'cancelled')),
    CONSTRAINT chk_job_alert_event_retry CHECK (retry_count >= 0),
    CONSTRAINT chk_job_alert_event_json CHECK (jsonb_typeof(payload) = 'object')
);
-- shared.agent_runtime_environment indexes
CREATE UNIQUE INDEX uk_agent_runtime_environment_code ON shared.agent_runtime_environment USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_agent_runtime_environment_default ON shared.agent_runtime_environment USING btree (tenant_id) WHERE (is_default = true AND deleted_at IS NULL);
CREATE INDEX idx_agent_runtime_environment_status ON shared.agent_runtime_environment USING btree (tenant_id, status) WHERE (deleted_at IS NULL);
-- shared.agent_configuration indexes
CREATE UNIQUE INDEX uk_agent_configuration_scope ON shared.agent_configuration USING btree (tenant_id, runtime_environment_id, agent_type) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_configuration_status ON shared.agent_configuration USING btree (tenant_id, status) WHERE (deleted_at IS NULL);
-- shared.agent_enrollment_ticket indexes
CREATE UNIQUE INDEX uk_agent_enrollment_ticket_token_hash ON shared.agent_enrollment_ticket USING btree (token_hash) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_enrollment_ticket_configuration ON shared.agent_enrollment_ticket USING btree (tenant_id, configuration_id, status, expires_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_enrollment_ticket_expiry ON shared.agent_enrollment_ticket USING btree (tenant_id, status, expires_at) WHERE (status = 'issued' AND deleted_at IS NULL);
-- shared.agent_node indexes
CREATE UNIQUE INDEX uk_agent_node_identity ON shared.agent_node USING btree (tenant_id, runtime_environment_id, agent_type, agent_id) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_agent_node_token_id ON shared.agent_node USING btree (tenant_id, token_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_node_environment_status ON shared.agent_node USING btree (tenant_id, runtime_environment_id, agent_type, status) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_node_machine ON shared.agent_node USING btree (tenant_id, runtime_environment_id, machine_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_agent_node_last_seen ON shared.agent_node USING btree (tenant_id, last_seen_at) WHERE (deleted_at IS NULL);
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
-- shared.job_definition indexes
CREATE UNIQUE INDEX uk_job_definition_code ON shared.job_definition USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_definition_due ON shared.job_definition USING btree (tenant_id, status, next_trigger_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_definition_environment ON shared.job_definition USING btree (tenant_id, runtime_environment_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_definition_dept ON shared.job_definition USING btree (tenant_id, dept_id) WHERE (deleted_at IS NULL);
-- shared.job_dependency indexes
CREATE UNIQUE INDEX uk_job_dependency_edge ON shared.job_dependency USING btree (tenant_id, parent_job_id, child_job_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_dependency_child ON shared.job_dependency USING btree (tenant_id, child_job_id, status) WHERE (deleted_at IS NULL);
-- shared.job_execution indexes
CREATE UNIQUE INDEX uk_job_execution_trigger ON shared.job_execution USING btree (tenant_id, trigger_key) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_execution_job_created ON shared.job_execution USING btree (tenant_id, job_id, created_at DESC) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_execution_status_created ON shared.job_execution USING btree (tenant_id, status, created_at DESC) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_execution_terminal_finished ON shared.job_execution USING btree (tenant_id, finished_at) WHERE (status IN ('succeeded', 'failed', 'timed_out', 'cancelled', 'skipped') AND deleted_at IS NULL);
CREATE INDEX idx_job_execution_parent ON shared.job_execution USING btree (tenant_id, parent_execution_id) WHERE (parent_execution_id IS NOT NULL AND deleted_at IS NULL);
CREATE INDEX idx_job_execution_created ON shared.job_execution USING btree (tenant_id, created_at);
-- shared.job_execution_shard indexes
CREATE UNIQUE INDEX uk_job_execution_shard ON shared.job_execution_shard USING btree (tenant_id, execution_id, shard_index) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_execution_shard_status ON shared.job_execution_shard USING btree (tenant_id, status, updated_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_execution_shard_agent ON shared.job_execution_shard USING btree (tenant_id, assigned_agent_id, status) WHERE (deleted_at IS NULL);
-- shared.job_execution_attempt indexes
CREATE UNIQUE INDEX uk_job_execution_attempt ON shared.job_execution_attempt USING btree (tenant_id, shard_id, attempt_no) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_execution_attempt_available ON shared.job_execution_attempt USING btree (tenant_id, status, available_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_execution_attempt_lease ON shared.job_execution_attempt USING btree (tenant_id, lease_expires_at) WHERE (status = 'running' AND deleted_at IS NULL);
CREATE INDEX idx_job_execution_attempt_agent ON shared.job_execution_attempt USING btree (tenant_id, agent_id, status) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_execution_attempt_execution ON shared.job_execution_attempt USING btree (tenant_id, execution_id, shard_id, attempt_no) WHERE (deleted_at IS NULL);
-- shared.job_log_chunk indexes
CREATE UNIQUE INDEX uk_job_log_chunk_seq ON shared.job_log_chunk USING btree (tenant_id, attempt_id, seq) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_log_chunk_execution ON shared.job_log_chunk USING btree (tenant_id, execution_id, id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_log_chunk_created ON shared.job_log_chunk USING btree (tenant_id, created_at) WHERE (deleted_at IS NULL);
-- shared.job_alert_rule indexes
CREATE INDEX idx_job_alert_rule_job ON shared.job_alert_rule USING btree (tenant_id, job_id, status) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_alert_rule_status ON shared.job_alert_rule USING btree (tenant_id, status) WHERE (deleted_at IS NULL);
-- shared.job_alert_event indexes
CREATE UNIQUE INDEX uk_job_alert_event_dedupe_v2 ON shared.job_alert_event USING btree (tenant_id, dedupe_key, channel) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_alert_event_dispatch ON shared.job_alert_event USING btree (tenant_id, status, scheduled_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_alert_event_execution ON shared.job_alert_event USING btree (tenant_id, execution_id, created_at DESC) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_alert_event_rule ON shared.job_alert_event USING btree (tenant_id, rule_id, created_at DESC) WHERE (deleted_at IS NULL);
CREATE INDEX idx_job_alert_event_job ON shared.job_alert_event USING btree (tenant_id, job_id, created_at DESC) WHERE (deleted_at IS NULL);
-- shared.monitor_request_bucket indexes
CREATE UNIQUE INDEX uk_monitor_request_bucket ON shared.monitor_request_bucket USING btree (tenant_id, bucket_at, method, route, status_class);
CREATE INDEX idx_monitor_request_bucket_range ON shared.monitor_request_bucket USING btree (tenant_id, bucket_at DESC);
CREATE INDEX idx_monitor_request_bucket_route ON shared.monitor_request_bucket USING btree (tenant_id, route, bucket_at DESC);
-- shared.monitor_alert_rule indexes
CREATE INDEX idx_monitor_alert_rule_status ON shared.monitor_alert_rule USING btree (tenant_id, status, sort) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_monitor_alert_rule_name ON shared.monitor_alert_rule USING btree (tenant_id, name) WHERE (deleted_at IS NULL);
-- shared.monitor_alert_incident indexes
CREATE UNIQUE INDEX uk_monitor_alert_incident_open ON shared.monitor_alert_incident USING btree (tenant_id, rule_id, dedupe_key) WHERE (status <> 'resolved' AND deleted_at IS NULL);
CREATE INDEX idx_monitor_alert_incident_status ON shared.monitor_alert_incident USING btree (tenant_id, status, last_seen_at DESC) WHERE (deleted_at IS NULL);
-- shared.monitor_alert_delivery indexes
CREATE INDEX idx_monitor_alert_delivery_dispatch ON shared.monitor_alert_delivery USING btree (tenant_id, status, scheduled_at);
CREATE INDEX idx_monitor_alert_delivery_incident ON shared.monitor_alert_delivery USING btree (tenant_id, incident_id, created_at DESC);
CREATE INDEX idx_monitor_alert_delivery_retention ON shared.monitor_alert_delivery USING btree (tenant_id, updated_at, id) WHERE (status IN ('sent', 'cancelled') OR (status = 'failed' AND retry_count >= 5));
-- shared.admin_dept indexes
CREATE INDEX idx_admin_dept_pid ON shared.admin_dept USING btree (pid);
CREATE INDEX idx_admin_dept_status ON shared.admin_dept USING btree (status);
CREATE INDEX idx_admin_dept_tenant_id ON shared.admin_dept USING btree (tenant_id);
-- shared.admin_menu indexes
CREATE INDEX idx_admin_menu_pid ON shared.admin_menu USING btree (pid);
CREATE INDEX idx_admin_menu_status ON shared.admin_menu USING btree (status);
CREATE INDEX idx_admin_menu_tenant_id ON shared.admin_menu USING btree (tenant_id);
CREATE UNIQUE INDEX uk_admin_menu_name ON shared.admin_menu USING btree (tenant_id, name) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_admin_menu_button_auth_code ON shared.admin_menu USING btree (tenant_id, auth_code) WHERE (type = 3 AND deleted_at IS NULL);
-- shared.admin_notice indexes
CREATE INDEX idx_admin_notice_status ON shared.admin_notice USING btree (status);
CREATE INDEX idx_admin_notice_tenant_id ON shared.admin_notice USING btree (tenant_id);
-- shared.admin_notice_recipient indexes
CREATE INDEX idx_admin_notice_recipient_user ON shared.admin_notice_recipient USING btree (tenant_id, user_id, is_read);
CREATE INDEX idx_admin_notice_recipient_notice ON shared.admin_notice_recipient USING btree (tenant_id, notice_id);
CREATE UNIQUE INDEX uk_admin_notice_recipient ON shared.admin_notice_recipient USING btree (tenant_id, notice_id, user_id) WHERE (deleted_at IS NULL);
-- shared.admin_post indexes
CREATE INDEX idx_admin_post_status ON shared.admin_post USING btree (status);
CREATE INDEX idx_admin_post_tenant_id ON shared.admin_post USING btree (tenant_id);
CREATE UNIQUE INDEX uk_admin_post_code ON shared.admin_post USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
-- shared.admin_role indexes
CREATE INDEX idx_admin_role_status ON shared.admin_role USING btree (status);
CREATE INDEX idx_admin_role_tenant_id ON shared.admin_role USING btree (tenant_id);
CREATE INDEX idx_admin_role_valid_from ON shared.admin_role USING btree (tenant_id, valid_from);
CREATE INDEX idx_admin_role_valid_until ON shared.admin_role USING btree (tenant_id, valid_until);
CREATE UNIQUE INDEX uk_admin_role_code ON shared.admin_role USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
-- shared.admin_role_menu indexes
CREATE INDEX idx_admin_role_menu_role_id ON shared.admin_role_menu USING btree (role_id);
CREATE INDEX idx_admin_role_menu_tenant_id ON shared.admin_role_menu USING btree (tenant_id);
CREATE UNIQUE INDEX uk_admin_role_menu ON shared.admin_role_menu USING btree (tenant_id, role_id, menu_id) WHERE (deleted_at IS NULL);
-- shared.admin_role_dept indexes
CREATE INDEX idx_admin_role_dept_dept_id ON shared.admin_role_dept USING btree (dept_id);
CREATE INDEX idx_admin_role_dept_role_id ON shared.admin_role_dept USING btree (role_id);
CREATE INDEX idx_admin_role_dept_tenant_id ON shared.admin_role_dept USING btree (tenant_id);
CREATE UNIQUE INDEX uk_admin_role_dept ON shared.admin_role_dept USING btree (tenant_id, role_id, dept_id) WHERE (deleted_at IS NULL);
-- shared.admin_user indexes
CREATE INDEX idx_admin_user_dept_id ON shared.admin_user USING btree (dept_id);
CREATE INDEX idx_admin_user_status ON shared.admin_user USING btree (status);
CREATE INDEX idx_admin_user_tenant_id ON shared.admin_user USING btree (tenant_id);
CREATE INDEX idx_admin_user_valid_from ON shared.admin_user USING btree (tenant_id, valid_from);
CREATE INDEX idx_admin_user_valid_until ON shared.admin_user USING btree (tenant_id, valid_until);
CREATE UNIQUE INDEX uk_admin_user_username ON shared.admin_user USING btree (tenant_id, username) WHERE (deleted_at IS NULL);
-- shared.admin_user_role indexes
CREATE INDEX idx_admin_user_role_role_id ON shared.admin_user_role USING btree (role_id);
CREATE INDEX idx_admin_user_role_tenant_id ON shared.admin_user_role USING btree (tenant_id);
CREATE INDEX idx_admin_user_role_user_id ON shared.admin_user_role USING btree (user_id);
CREATE UNIQUE INDEX uk_admin_user_role ON shared.admin_user_role USING btree (tenant_id, user_id, role_id) WHERE (deleted_at IS NULL);
-- shared.admin_user_data_scope indexes
CREATE INDEX idx_admin_user_data_scope_dept_id ON shared.admin_user_data_scope USING btree (dept_id);
CREATE INDEX idx_admin_user_data_scope_tenant_id ON shared.admin_user_data_scope USING btree (tenant_id);
CREATE INDEX idx_admin_user_data_scope_user_id ON shared.admin_user_data_scope USING btree (user_id);
CREATE UNIQUE INDEX uk_admin_user_data_scope ON shared.admin_user_data_scope USING btree (tenant_id, user_id, dept_id) WHERE (deleted_at IS NULL);
-- shared.cms_article indexes
CREATE INDEX idx_cms_article_status ON shared.cms_article USING btree (status);
CREATE INDEX idx_cms_article_tenant ON shared.cms_article USING btree (tenant_id);
CREATE INDEX idx_cms_article_category ON shared.cms_article USING btree (tenant_id, category_id, created_at DESC) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_cms_article_slug ON shared.cms_article USING btree (tenant_id, type, slug) WHERE (deleted_at IS NULL);
-- shared.cms_block indexes
CREATE INDEX idx_cms_block_page ON shared.cms_block USING btree (tenant_id, page_slug, sort, id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_cms_block_tenant ON shared.cms_block USING btree (tenant_id);
CREATE UNIQUE INDEX uk_cms_block_code ON shared.cms_block USING btree (tenant_id, page_slug, code) WHERE (deleted_at IS NULL);
-- shared.cms_category indexes
CREATE INDEX idx_cms_category_tenant ON shared.cms_category USING btree (tenant_id);
CREATE UNIQUE INDEX uk_cms_category_slug ON shared.cms_category USING btree (tenant_id, slug) WHERE (deleted_at IS NULL);
-- shared.cms_page indexes
CREATE INDEX idx_cms_page_tenant ON shared.cms_page USING btree (tenant_id);
CREATE INDEX idx_cms_page_status ON shared.cms_page USING btree (tenant_id, status, sort, id) WHERE (deleted_at IS NULL);
CREATE UNIQUE INDEX uk_cms_page_slug ON shared.cms_page USING btree (tenant_id, slug) WHERE (deleted_at IS NULL);
-- shared.gen_codes indexes
CREATE INDEX idx_gen_codes_tenant ON shared.gen_codes USING btree (tenant_id);
CREATE UNIQUE INDEX uk_gen_codes_table ON shared.gen_codes USING btree (tenant_id, table_name) WHERE (deleted_at IS NULL);
-- shared.sys_attachment indexes
CREATE INDEX idx_sys_attachment_created_at ON shared.sys_attachment USING btree (created_at);
CREATE INDEX idx_sys_attachment_deleted_at ON shared.sys_attachment USING btree (deleted_at);
CREATE INDEX idx_sys_attachment_tenant_id ON shared.sys_attachment USING btree (tenant_id);
-- shared.sys_attachment_delete_queue indexes
CREATE INDEX idx_sys_attachment_delete_queue_status ON shared.sys_attachment_delete_queue USING btree (status);
CREATE INDEX idx_sys_attachment_delete_queue_claim ON shared.sys_attachment_delete_queue USING btree (tenant_id, status, processed_at, created_at);
CREATE INDEX idx_sys_attachment_delete_queue_tenant ON shared.sys_attachment_delete_queue USING btree (tenant_id);
CREATE INDEX idx_sys_attachment_delete_queue_retention ON shared.sys_attachment_delete_queue USING btree (tenant_id, processed_at, id) WHERE (status IN ('done', 'cancelled') AND processed_at IS NOT NULL);
-- shared.sys_export_task indexes
CREATE INDEX idx_sys_export_task_status ON shared.sys_export_task USING btree (tenant_id, status, created_at DESC) WHERE (deleted_at IS NULL);
CREATE INDEX idx_sys_export_task_expires ON shared.sys_export_task USING btree (tenant_id, status, expires_at, id) WHERE (deleted_at IS NULL AND (status = 'succeeded' OR (status = 'expired' AND attachment_id > 0)));
CREATE INDEX idx_sys_export_task_attachment ON shared.sys_export_task USING btree (tenant_id, attachment_id) WHERE (attachment_id > 0);
-- shared.sys_config indexes
CREATE INDEX idx_sys_config_group ON shared.sys_config USING btree (group_name);
CREATE INDEX idx_sys_config_tenant_id ON shared.sys_config USING btree (tenant_id);
CREATE UNIQUE INDEX uk_sys_config_key ON shared.sys_config USING btree (tenant_id, key) WHERE (deleted_at IS NULL);
CREATE INDEX idx_sys_config_change_tenant_time ON shared.sys_config_change USING btree (tenant_id, created_at DESC, id DESC);
-- shared.app_config indexes
CREATE UNIQUE INDEX uk_app_config_key ON shared.app_config USING btree (config_key) WHERE (deleted_at IS NULL);
-- shared.config_app indexes
CREATE INDEX idx_config_app_tenant_id ON shared.config_app USING btree (tenant_id);
CREATE UNIQUE INDEX uk_config_app_id ON shared.config_app USING btree (tenant_id, app_id) WHERE (deleted_at IS NULL);
-- shared.config_environment indexes
CREATE INDEX idx_config_environment_app ON shared.config_environment USING btree (tenant_id, app_id);
CREATE UNIQUE INDEX uk_config_environment_code ON shared.config_environment USING btree (tenant_id, app_id, code) WHERE (deleted_at IS NULL);
-- shared.config_cluster indexes
CREATE INDEX idx_config_cluster_environment ON shared.config_cluster USING btree (tenant_id, environment_id);
CREATE UNIQUE INDEX uk_config_cluster_code ON shared.config_cluster USING btree (tenant_id, environment_id, code, data_center) WHERE (deleted_at IS NULL);
-- shared.config_namespace indexes
CREATE INDEX idx_config_namespace_app ON shared.config_namespace USING btree (tenant_id, app_id);
CREATE INDEX idx_config_namespace_cluster ON shared.config_namespace USING btree (tenant_id, cluster_id);
CREATE UNIQUE INDEX uk_config_namespace_name ON shared.config_namespace USING btree (tenant_id, cluster_id, name) WHERE (deleted_at IS NULL);
-- shared.config_namespace_link indexes
CREATE INDEX idx_config_namespace_link_source ON shared.config_namespace_link USING btree (tenant_id, source_namespace_id);
CREATE UNIQUE INDEX uk_config_namespace_link_target ON shared.config_namespace_link USING btree (tenant_id, target_cluster_id, namespace_name) WHERE (deleted_at IS NULL);
-- shared.config_item indexes
CREATE INDEX idx_config_item_namespace ON shared.config_item USING btree (tenant_id, namespace_id);
CREATE INDEX idx_config_item_search ON shared.config_item USING btree (tenant_id, key);
CREATE UNIQUE INDEX uk_config_item_key ON shared.config_item USING btree (tenant_id, namespace_id, key) WHERE (deleted_at IS NULL);
-- shared.config_release indexes
CREATE INDEX idx_config_release_namespace ON shared.config_release USING btree (tenant_id, namespace_id, version DESC);
CREATE INDEX idx_config_release_status ON shared.config_release USING btree (tenant_id, status, created_at DESC);
CREATE UNIQUE INDEX uk_config_release_key ON shared.config_release USING btree (tenant_id, release_key);
CREATE UNIQUE INDEX uk_config_release_version ON shared.config_release USING btree (tenant_id, namespace_id, version);
-- shared.config_release_message indexes
CREATE INDEX idx_config_release_message_scope ON shared.config_release_message USING btree (tenant_id, app_id, environment_id, cluster_id, id);
CREATE INDEX idx_config_release_message_namespace ON shared.config_release_message USING btree (tenant_id, namespace_id, id);
CREATE INDEX idx_config_release_message_created ON shared.config_release_message USING btree (tenant_id, created_at);
-- shared.config_instance indexes
CREATE INDEX idx_config_instance_seen ON shared.config_instance USING btree (tenant_id, last_seen_at DESC);
CREATE UNIQUE INDEX uk_config_instance_client ON shared.config_instance USING btree (tenant_id, app_id, environment_id, cluster_name, data_center, namespace_name, key_id, client_ip);
-- shared.sys_cron indexes
CREATE INDEX idx_sys_cron_due ON shared.sys_cron (tenant_id, next_trigger_at, id) WHERE status = 1 AND deleted_at IS NULL;
CREATE INDEX idx_sys_cron_tenant_id ON shared.sys_cron USING btree (tenant_id);
-- shared.sys_cron_log indexes
CREATE INDEX idx_sys_cron_log_queue ON shared.sys_cron_log (tenant_id, status, created_at, id) WHERE status IN (0, 3);
CREATE INDEX idx_sys_cron_log_task_status ON shared.sys_cron_log (tenant_id, task_id, status);
CREATE INDEX idx_sys_cron_log_lease ON shared.sys_cron_log (tenant_id, lease_until, id) WHERE status = 0;
CREATE INDEX idx_sys_cron_log_tenant_created ON shared.sys_cron_log USING btree (tenant_id, created_at);
CREATE INDEX idx_sys_cron_log_retry_of ON shared.sys_cron_log USING btree (retry_of);
-- shared.sys_dict_data indexes
CREATE INDEX idx_sys_dict_data_dict_type ON shared.sys_dict_data USING btree (dict_type);
CREATE INDEX idx_sys_dict_data_tenant_id ON shared.sys_dict_data USING btree (tenant_id);
CREATE UNIQUE INDEX uk_sys_dict_data_value ON shared.sys_dict_data USING btree (tenant_id, dict_type, value) WHERE (deleted_at IS NULL);
-- shared.sys_dict_type indexes
CREATE INDEX idx_sys_dict_type_tenant_id ON shared.sys_dict_type USING btree (tenant_id);
CREATE UNIQUE INDEX uk_sys_dict_type ON shared.sys_dict_type USING btree (tenant_id, type) WHERE (deleted_at IS NULL);
-- shared.sys_log indexes
CREATE INDEX idx_sys_log_tenant_created ON shared.sys_log USING btree (tenant_id, created_at);
CREATE INDEX idx_sys_log_tenant_user_created ON shared.sys_log USING btree (tenant_id, user_id, created_at DESC);
-- shared.sys_login_log indexes
CREATE INDEX idx_sys_login_log_tenant_login_time ON shared.sys_login_log USING btree (tenant_id, login_time);
CREATE INDEX idx_sys_login_log_failure_window ON shared.sys_login_log USING btree (tenant_id, username, login_time DESC) WHERE (status = 2);
CREATE INDEX idx_sys_login_log_tenant_user_time ON shared.sys_login_log USING btree (tenant_id, user_id, login_time DESC);

-- shared.tenant_member indexes
CREATE INDEX idx_tenant_member_status ON shared.tenant_member USING btree (status);
CREATE INDEX idx_tenant_member_tenant ON shared.tenant_member USING btree (tenant_id);
CREATE INDEX idx_tenant_member_group ON shared.tenant_member USING btree (tenant_id, group_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_member_level ON shared.tenant_member USING btree (tenant_id, level_id) WHERE (level_id IS NOT NULL AND deleted_at IS NULL);
CREATE UNIQUE INDEX uk_tenant_member_phone ON shared.tenant_member USING btree (tenant_id, phone) WHERE ((deleted_at IS NULL) AND ((phone)::text <> ''::text));
CREATE UNIQUE INDEX uk_tenant_member_user_id ON shared.tenant_member USING btree (tenant_id, user_id);
CREATE UNIQUE INDEX uk_tenant_member_username ON shared.tenant_member USING btree (tenant_id, lower((username)::text)) WHERE (deleted_at IS NULL);
-- shared.tenant_member_level indexes
CREATE INDEX idx_tenant_member_level_tenant ON shared.tenant_member_level USING btree (tenant_id);
CREATE UNIQUE INDEX uk_tenant_member_level_code ON shared.tenant_member_level USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
-- shared.tenant_member_login_log indexes
CREATE INDEX idx_tenant_member_login_log_retention ON shared.tenant_member_login_log USING btree (tenant_id, created_at, id);
-- shared.tenant_member_points_log indexes
CREATE INDEX idx_tenant_member_points_log_member ON shared.tenant_member_points_log USING btree (member_id);
CREATE INDEX idx_tenant_member_points_log_tenant ON shared.tenant_member_points_log USING btree (tenant_id);
CREATE UNIQUE INDEX uk_member_points_request ON shared.tenant_member_points_log (tenant_id, request_id) WHERE request_id IS NOT NULL;
-- shared.tenant_member_group indexes
CREATE UNIQUE INDEX uk_tenant_member_group_code ON shared.tenant_member_group USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_member_group_status ON shared.tenant_member_group USING btree (tenant_id, status, sort) WHERE (deleted_at IS NULL);
-- shared.tenant_member_menu indexes
CREATE INDEX idx_tenant_member_menu_tree ON shared.tenant_member_menu USING btree (tenant_id, pid, sort) WHERE (deleted_at IS NULL);
-- shared.tenant_member_group_menu indexes
CREATE UNIQUE INDEX uk_tenant_member_group_menu ON shared.tenant_member_group_menu USING btree (tenant_id, group_id, menu_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_member_group_menu_menu ON shared.tenant_member_group_menu USING btree (tenant_id, menu_id);
-- shared.tenant_member_balance_log indexes
CREATE UNIQUE INDEX uk_tenant_member_balance_biz_no ON shared.tenant_member_balance_log USING btree (tenant_id, biz_no);
CREATE INDEX idx_tenant_member_balance_log_member ON shared.tenant_member_balance_log USING btree (tenant_id, member_id, created_at DESC);
-- shared.tenant_member_checkin indexes
CREATE UNIQUE INDEX uk_tenant_member_checkin_day ON shared.tenant_member_checkin USING btree (tenant_id, member_id, checkin_date);
CREATE INDEX idx_tenant_member_checkin_date ON shared.tenant_member_checkin USING btree (tenant_id, checkin_date DESC);
-- shared.tenant_member_notice indexes
CREATE INDEX idx_tenant_member_notice_status ON shared.tenant_member_notice USING btree (tenant_id, status, published_at DESC) WHERE (deleted_at IS NULL);
-- shared.tenant_member_notice_recipient indexes
CREATE UNIQUE INDEX uk_tenant_member_notice_recipient ON shared.tenant_member_notice_recipient USING btree (tenant_id, notice_id, member_id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_member_notice_recipient_inbox ON shared.tenant_member_notice_recipient USING btree (tenant_id, member_id, is_read, created_at DESC) WHERE (deleted_at IS NULL);
-- shared.sms_template indexes
CREATE UNIQUE INDEX uk_sms_template_code ON shared.sms_template USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
CREATE INDEX idx_sms_template_status ON shared.sms_template USING btree (tenant_id, status) WHERE (deleted_at IS NULL);
-- shared.sms_variable indexes
CREATE UNIQUE INDEX uk_sms_variable_code ON shared.sms_variable USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
-- shared.sms_send_log indexes
CREATE UNIQUE INDEX uk_sms_send_log_request ON shared.sms_send_log USING btree (tenant_id, request_id);
CREATE INDEX idx_sms_send_log_created ON shared.sms_send_log USING btree (tenant_id, created_at DESC);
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
ALTER TABLE shared.sms_variable ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sms_variable ON shared.sms_variable USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sms_variable FORCE ROW LEVEL SECURITY;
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
ALTER TABLE shared.cms_block ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_cms_block ON shared.cms_block USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.cms_block FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.cms_category ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_cms_category ON shared.cms_category USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.cms_category FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.cms_page ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_cms_page ON shared.cms_page USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.cms_page FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.gen_codes ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_gen_codes ON shared.gen_codes USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.gen_codes FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_attachment ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_attachment ON shared.sys_attachment USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_attachment FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_attachment_delete_queue ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_attachment_delete_queue ON shared.sys_attachment_delete_queue USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_attachment_delete_queue FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_config ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_config ON shared.sys_config USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_config FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_config_change ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_config_change ON shared.sys_config_change USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_config_change FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.config_app ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_config_app ON shared.config_app USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.config_app FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.config_environment ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_config_environment ON shared.config_environment USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.config_environment FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.config_cluster ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_config_cluster ON shared.config_cluster USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.config_cluster FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.config_namespace ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_config_namespace ON shared.config_namespace USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.config_namespace FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.config_namespace_link ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_config_namespace_link ON shared.config_namespace_link USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.config_namespace_link FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.config_item ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_config_item ON shared.config_item USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.config_item FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.config_release ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_config_release ON shared.config_release USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.config_release FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.config_release_message ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_config_release_message ON shared.config_release_message USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.config_release_message FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.config_instance ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_config_instance ON shared.config_instance USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.config_instance FORCE ROW LEVEL SECURITY;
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
COMMENT ON TABLE shared.agent_certificate_authority IS '运行环境 mTLS CA；私钥仅保存 AES-GCM 密文';
COMMENT ON TABLE shared.agent_node_certificate IS '由环境 CA 签发的 Agent 节点证书';
COMMENT ON TABLE shared.agent_diagnostic_sample IS 'Agent 性能与运行诊断时序样本';
COMMENT ON TABLE shared.job_definition IS '任务定义；调度类型与触发来源分离';
COMMENT ON TABLE shared.job_dependency IS '任务父子依赖边';
COMMENT ON TABLE shared.job_execution IS '任务执行实例';
COMMENT ON TABLE shared.job_execution_shard IS '任务执行分片';
COMMENT ON TABLE shared.job_execution_attempt IS '分片执行尝试与租约';
COMMENT ON COLUMN shared.job_execution_attempt.lease_token IS '数据库单调递增 fencing token；Agent 协议以 opaque string 传输';
COMMENT ON COLUMN shared.job_execution_attempt.log_bytes IS '已写入日志的累计计费字节（内容字节加每块固定开销），达到上限后不再写入';
COMMENT ON TABLE shared.job_log_chunk IS '可增量拉取的执行日志块';
COMMENT ON TABLE shared.job_alert_rule IS '任务失败等事件的告警规则';
COMMENT ON COLUMN shared.job_alert_rule.job_id IS '关联任务 ID；0 表示全局规则，匹配本租户所有任务';
COMMENT ON TABLE shared.job_alert_event IS '告警发送事件与幂等记录';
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
COMMENT ON COLUMN shared.admin_notice.target_type IS '接收范围(all全部 users指定用户)';
COMMENT ON COLUMN shared.admin_notice.target_ids IS '指定接收用户ID数组';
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
COMMENT ON COLUMN shared.admin_role.api_permissions IS '显式开放 API 许可；不含后台菜单权限，不支持通配';
COMMENT ON COLUMN shared.admin_role.valid_from IS '角色生效时间';
COMMENT ON COLUMN shared.admin_role.valid_until IS '角色失效时间';
COMMENT ON TABLE shared.admin_role_menu IS '角色菜单关联表';
COMMENT ON TABLE shared.admin_role_dept IS '角色可见部门数据权限表';
COMMENT ON TABLE shared.admin_user IS '用户表';
COMMENT ON COLUMN shared.admin_user.username IS '用户名';
COMMENT ON COLUMN shared.admin_user.password IS '密码';
COMMENT ON COLUMN shared.admin_user.real_name IS '真实姓名';
COMMENT ON COLUMN shared.admin_user.avatar IS '头像';
COMMENT ON COLUMN shared.admin_user.email IS '邮箱';
COMMENT ON COLUMN shared.admin_user.phone IS '手机号';
COMMENT ON COLUMN shared.admin_user.notification_preferences IS '站内消息推送偏好';
COMMENT ON COLUMN shared.admin_user.lock_screen_preferences IS '个人锁屏背景设置，NULL 表示沿用租户设置';
COMMENT ON COLUMN shared.admin_user.preferences IS '个人偏好设置（外观、布局、语言等），只记与默认值不同的项；NULL 表示全部使用默认值';
COMMENT ON COLUMN shared.admin_user.gender IS '性别(0未知 1男 2女)';
COMMENT ON COLUMN shared.admin_user.dept_id IS '账号所属部门，数据权限依据，0 表示未分配；本地账号与人员主部门一致';
COMMENT ON COLUMN shared.admin_user.post_ids IS '岗位ID列表(逗号分隔)';
COMMENT ON COLUMN shared.admin_user.valid_from IS '账号生效时间';
COMMENT ON COLUMN shared.admin_user.valid_until IS '账号失效时间';
COMMENT ON COLUMN shared.admin_user.locked_until IS '管理员手动锁定截止时间；为空或早于当前时间表示未锁定，不作为失败计数重置点';
COMMENT ON COLUMN shared.admin_user.login_failure_reset_at IS '登录失败计数重置点，只由解除锁定写入；之前各 IP 的登录失败不再计入，为空表示从未解除';
COMMENT ON COLUMN shared.admin_user.last_login_at IS '最近一次登录成功的时间；登录不计为修改账号';
COMMENT ON COLUMN shared.admin_user.must_change_password IS '是否要求用户下次登录后先修改密码';
COMMENT ON TABLE shared.auth_session_version IS '后台用户与会员的数据库权威会话版本；安全状态变更时在同一事务内递增';
COMMENT ON COLUMN shared.auth_session_version.principal_type IS '主体类型：admin 后台用户，member 前台会员';
COMMENT ON COLUMN shared.auth_session_version.version IS '单调递增会话版本，JWT 必须与数据库当前值一致';
COMMENT ON TABLE shared.admin_user_role IS '用户角色关联表';
COMMENT ON TABLE shared.admin_user_data_scope IS '用户可见部门数据权限表';
COMMENT ON TABLE shared.cms_article IS 'CMS 文章表';
COMMENT ON TABLE shared.cms_block IS 'CMS 页面区块表';
COMMENT ON TABLE shared.cms_category IS 'CMS 文档分类表';
COMMENT ON TABLE shared.cms_page IS 'CMS 页面表';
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
COMMENT ON TABLE shared.sys_config IS '系统配置表';
COMMENT ON TABLE shared.sys_config_change IS '系统配置变更记录；只记录值实际变化的配置';
COMMENT ON COLUMN shared.sys_config_change.old_value IS '修改前的自定义值；NULL 表示修改前使用默认值或平台值';
COMMENT ON COLUMN shared.sys_config_change.new_value IS '修改后的自定义值；NULL 表示恢复默认';
COMMENT ON TABLE shared.app_config IS '应用配置表';
COMMENT ON TABLE shared.config_app IS '租户配置中心应用表';
COMMENT ON TABLE shared.config_environment IS '配置中心应用环境表';
COMMENT ON COLUMN shared.config_environment.require_approval IS '发布是否必须由另一名管理员审批';
COMMENT ON TABLE shared.config_cluster IS '配置中心环境集群表';
COMMENT ON COLUMN shared.config_cluster.data_center IS '数据中心标识，空值表示默认数据中心';
COMMENT ON TABLE shared.config_namespace IS '配置中心命名空间表';
COMMENT ON COLUMN shared.config_namespace.is_public IS '是否允许同租户其他应用关联';
COMMENT ON TABLE shared.config_namespace_link IS '同租户共享命名空间关联表';
COMMENT ON TABLE shared.config_item IS '配置中心工作区草稿配置项';
COMMENT ON COLUMN shared.config_item.is_secret IS '配置值是否加密存储并在管理端遮蔽';
COMMENT ON TABLE shared.config_release IS '配置中心不可变发布快照';
COMMENT ON COLUMN shared.config_release.release_type IS '发布类型: normal/gray/rollback';
COMMENT ON COLUMN shared.config_release.source_draft_version IS '创建发布时的草稿版本，用于避免回滚覆盖后续编辑';
COMMENT ON COLUMN shared.config_release.status IS '状态: pending/published/rejected/stopped';
COMMENT ON TABLE shared.config_release_message IS '客户端长轮询发布通知消息';
COMMENT ON TABLE shared.config_instance IS '配置客户端实例与版本上报';
COMMENT ON COLUMN shared.config_instance.data_center IS '实际命中集群的数据中心标识，回退到默认集群时为空';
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
COMMENT ON COLUMN shared.sys_cron_log.timeout_at IS '本次执行截止时间';
COMMENT ON COLUMN shared.sys_cron_log.cancel_requested IS '等待执行者观察的取消请求';
COMMENT ON TABLE shared.sys_dict_data IS '字典数据表';
COMMENT ON TABLE shared.sys_dict_type IS '字典类型表';
COMMENT ON COLUMN shared.sys_dict_type.name IS '字典名称';
COMMENT ON COLUMN shared.sys_dict_type.type IS '字典类型编码';
COMMENT ON COLUMN shared.sys_dict_type.is_builtin IS '系统内置字典：页面按固定值使用，不能删除、改编码或停用，字典项只能改显示';
COMMENT ON TABLE shared.sys_log IS '操作日志表';
COMMENT ON TABLE shared.sys_login_log IS '登录日志表';
COMMENT ON COLUMN shared.sys_login_log.user_id IS '登录账号 ID：登录时对应到本地账号才写入，否则为 0；弱关系，账号删除后日志保留。“仅本人”数据范围按它过滤，不按会被修改的用户名';
COMMENT ON TABLE shared.monitor_request_bucket IS '租户请求遥测一分钟聚合桶';
COMMENT ON TABLE shared.monitor_alert_rule IS '系统监控告警规则';
COMMENT ON TABLE shared.monitor_alert_incident IS '系统监控告警生命周期事件';
COMMENT ON TABLE shared.monitor_alert_delivery IS '系统监控告警投递记录';
COMMENT ON TABLE shared.sys_export_task IS '租户异步导出任务及受保护附件引用';
COMMENT ON COLUMN shared.sys_export_task.queued_at IS '开始排队的时间；人工重试时更新，用于计算积压时长';
COMMENT ON TABLE shared.tenant_member IS '租户业务会员表';
COMMENT ON COLUMN shared.tenant_member.user_id IS '租户内唯一且不可复用的业务用户ID';
COMMENT ON COLUMN shared.tenant_member.real_name IS '会员真实姓名';
COMMENT ON COLUMN shared.tenant_member.birthday IS '会员出生日期';
COMMENT ON COLUMN shared.tenant_member.avatar_attachment_id IS '会员头像附件ID';
COMMENT ON TABLE shared.tenant_member_level IS '租户会员等级表';
COMMENT ON TABLE shared.tenant_member_login_log IS '租户会员登录日志表';
COMMENT ON TABLE shared.tenant_member_points_log IS '租户会员积分流水表';
COMMENT ON COLUMN shared.tenant_member_points_log.request_id IS '管理员积分调整的租户级幂等标识，系统积分事件无需填写';
COMMENT ON TABLE shared.tenant_member_group IS '租户会员分组表';
COMMENT ON TABLE shared.tenant_member_menu IS '租户会员中心菜单表';
COMMENT ON TABLE shared.tenant_member_group_menu IS '租户会员分组菜单关系表';
COMMENT ON TABLE shared.tenant_member_balance_log IS '租户会员资金流水表';
COMMENT ON TABLE shared.tenant_member_checkin IS '租户会员每日签到记录表';
COMMENT ON TABLE shared.tenant_member_notice IS '租户会员通知表';
COMMENT ON TABLE shared.tenant_member_notice_recipient IS '租户会员通知收件人表';
COMMENT ON TABLE shared.sms_template IS '租户短信模板表';
COMMENT ON TABLE shared.sms_variable IS '租户短信模板变量表';
COMMENT ON TABLE shared.sms_send_log IS '租户短信发送日志表';
-- seed: shared.admin_dept
INSERT INTO shared.admin_dept (id, tenant_id, pid, level, tree_path, name, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', 0, 1, '0/', '总部', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', 1, 2, '0/1/', '技术部', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', 1, 2, '0/1/', '市场部', 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.sys_dict_type
-- 平台内置字典对所有租户可见，租户建立同编码字典即可覆盖；标签以 dict. 开头时由界面按语言翻译。
INSERT INTO shared.sys_dict_type (id, tenant_id, name, type, status, sort, remark, is_builtin, created_at, updated_at)
VALUES
  (1, 'default', '用户性别', 'sys_user_gender', 1, 1, '平台内置字典', TRUE, NOW(), NOW()),
  (2, 'default', '通用状态', 'sys_common_status', 1, 2, '平台内置字典', TRUE, NOW(), NOW());
-- seed: shared.sys_dict_data
INSERT INTO shared.sys_dict_data (id, tenant_id, dict_type, label, value, list_class, is_default, status, sort, created_at, updated_at)
VALUES
  (11, 'default', 'sys_user_gender', 'dict.userGender.unknown', '0', 'default', false, 1, 1, NOW(), NOW()),
  (12, 'default', 'sys_user_gender', 'dict.userGender.male', '1', 'blue', true, 1, 2, NOW(), NOW()),
  (13, 'default', 'sys_user_gender', 'dict.userGender.female', '2', 'magenta', false, 1, 3, NOW(), NOW()),
  (21, 'default', 'sys_common_status', 'dict.commonStatus.enabled', '1', 'green', true, 1, 1, NOW(), NOW()),
  (22, 'default', 'sys_common_status', 'dict.commonStatus.disabled', '2', 'default', false, 1, 2, NOW(), NOW());
-- seed: shared.sys_config
INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (120001, 'default', 'brand', '系统名称', 'brand.systemName', 'Vogo SaaS 平台', 'string', 1, 1, '登录页和官网显示的名称，未设置时使用平台的名称', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120081, 'default', 'brand', 'Logo', 'brand.logo', '', 'image', 1, 2, 'https 地址或以 / 开头的站内路径，留空使用内置 Logo', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120082, 'default', 'brand', '暗色 Logo', 'brand.logoDark', '', 'image', 1, 3, '暗色外观下使用，留空使用 Logo', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120083, 'default', 'brand', '浏览器标签图标', 'brand.favicon', '', 'image', 1, 4, 'https 地址或以 / 开头的站内路径，留空使用内置图标', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120084, 'default', 'brand', '品牌主色', 'brand.primaryColor', '', 'color', 1, 5, '后台和官网共用，留空使用默认颜色', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120085, 'default', 'brand', '默认外观', 'brand.defaultAppearance', 'auto', 'select', 1, 6, '用户自己没有切换过外观时使用', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120086, 'default', 'brand', '登录页标语', 'brand.loginSlogan', '', 'string', 1, 7, '留空使用内置标语', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120087, 'default', 'brand', '登录页配图', 'brand.loginImage', '', 'image', 1, 8, '显示在登录页标语上方，https 地址或以 / 开头的站内路径，留空使用内置配图', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120088, 'default', 'footer', '版权所有方', 'footer.copyrightOwner', '', 'string', 1, 1, '登录页和官网页脚的版权行，留空使用系统名称', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120089, 'default', 'footer', '备案号', 'footer.icp', '', 'string', 1, 2, '绑定了自有域名的租户需填写该域名的备案号；没有绑定自有域名时，未填写则显示平台的备案号', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120090, 'default', 'footer', '客服电话', 'footer.servicePhone', '', 'string', 1, 3, '显示在官网页脚', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120091, 'default', 'footer', '客服邮箱', 'footer.serviceEmail', '', 'string', 1, 4, '显示在官网页脚', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120002, 'default', 'basic', '显示后台入口', 'site.adminEntryEnabled', 'true', 'boolean', 1, 1, '官网是否展示后台入口', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120078, 'default', 'basic', '官网模板', 'site.template', 'clean', 'string', 1, 2, '官网使用的模板：clean / gradient / midnight', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120003, 'default', 'basic', '默认首页路径', 'tenant.defaultHomePath', '/analytics', 'string', 1, 2, '后台登录后的默认首页', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120004, 'default', 'basic', '维护模式', 'system.maintenance.enabled', 'false', 'boolean', 1, 3, '开启后只有本租户进入维护，管理员仍可进入系统参数关闭', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120005, 'default', 'basic', '维护提示文案', 'system.maintenance.message', '系统维护中，请稍后再试', 'textarea', 1, 4, '本租户维护时对用户展示的提示', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120079, 'default', 'basic', '全局维护模式', 'platform.maintenance.enabled', 'false', 'boolean', 1, 5, '开启后平台租户以外的所有租户都进入维护，只有平台能关闭', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120080, 'default', 'basic', '全局维护提示文案', 'platform.maintenance.message', '系统维护中，请稍后再试', 'textarea', 1, 6, '全局维护时对租户用户展示的提示', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120006, 'default', 'basic', '系统时区', 'system.timezone', 'Asia/Shanghai', 'string', 1, 7, '系统默认时区', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120092, 'default', 'basic', '接口请求大小上限 MB', 'system.requestMaxBodyMb', '8', 'number', 1, 8, '上传以外的接口单次请求的大小上限；上传接口跟随上传大小上限', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120021, 'default', 'auth', '访问令牌有效分钟数', 'auth.accessTokenExpireMinutes', '120', 'number', 1, 1, '后台访问令牌有效时间', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120023, 'default', 'auth', '单账号仅保留一个会话', 'auth.singleSessionOnly', 'false', 'boolean', 1, 3, '启用后同一账号新登录会挤下旧会话', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120025, 'default', 'auth', '允许记住账号', 'auth.rememberAccountEnabled', 'true', 'boolean', 1, 4, '后台登录页是否允许记住账号，永不保存密码', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120011, 'default', 'security', '登录失败锁定次数', 'security.login.maxFailedAttempts', '5', 'number', 1, 1, '同一 IP 对同一账号在锁定时长内失败达到该次数后，暂停该 IP 登录该账号，0 表示不锁定', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120012, 'default', 'security', '登录失败锁定分钟数', 'security.login.lockMinutes', '30', 'number', 1, 2, '统计登录失败次数的时间范围，也是暂停登录的时长', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120014, 'default', 'security', '重置后强制改密', 'security.password.forceChangeOnReset', 'true', 'boolean', 1, 3, '管理员重置密码后要求用户首次登录修改密码', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120015, 'default', 'security', '密码最小长度', 'security.password.minLength', '10', 'number', 1, 4, '后台用户和会员密码最少字符数，最低为8', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120016, 'default', 'security', '密码包含大写字母', 'security.password.requireUppercase', 'true', 'boolean', 1, 5, '密码必须包含至少一个大写字母', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120017, 'default', 'security', '密码包含小写字母', 'security.password.requireLowercase', 'true', 'boolean', 1, 6, '密码必须包含至少一个小写字母', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120018, 'default', 'security', '密码包含数字', 'security.password.requireNumber', 'true', 'boolean', 1, 7, '密码必须包含至少一个数字', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120019, 'default', 'security', '密码包含特殊字符', 'security.password.requireSpecial', 'true', 'boolean', 1, 8, '密码必须包含至少一个特殊字符', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120031, 'default', 'monitor', '慢请求阈值毫秒', 'monitor.slowRequestThresholdMs', '1000', 'number', 1, 1, '服务监控中判定慢请求的耗时阈值', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120033, 'default', 'monitor', '遥测保留天数', 'monitor.telemetryRetentionDays', '30', 'number', 1, 3, '请求聚合桶和宿主机采样保留天数', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120034, 'default', 'member', '每日签到积分', 'member.checkinPoints', '1', 'number', 1, 1, '会员每日首次签到奖励积分', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120093, 'default', 'member', '会员登录有效分钟数', 'member.accessTokenExpireMinutes', '120', 'number', 1, 2, '官网会员登录后的有效时间', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120035, 'default', 'export', '导出保留天数', 'export.retentionDays', '7', 'number', 1, 1, '成功导出文件的保留天数', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120052, 'default', 'upload', '上传大小上限 MB', 'upload.maxSizeMb', '100', 'number', 1, 2, '单文件上传大小上限', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120053, 'default', 'upload', '允许文件后缀', 'upload.allowedExt', '.jpg,.jpeg,.png,.gif,.webp,.pdf,.txt,.doc,.docx,.xls,.xlsx,.zip', 'textarea', 1, 3, '逗号分隔，留空表示不限制', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120054, 'default', 'upload', '签名链接有效秒数', 'upload.signUrlExpireSeconds', '300', 'number', 1, 4, '私有文件临时访问链接有效时间，最长 1 小时', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120103, 'default', 'lockScreen', '无操作自动锁屏', 'lockScreen.autoLockMinutes', '0', 'select', 1, 1, '超过这段时间没有操作就自动锁屏；用户可以在个人中心改成更短的时间', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120097, 'default', 'lockScreen', '锁屏背景', 'lockScreen.backgroundMode', 'theme', 'select', 1, 2, '跟随主题色、使用下方的颜色，或播放图库图片', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120098, 'default', 'lockScreen', '锁屏背景色', 'lockScreen.backgroundColor', '', 'color', 1, 3, '锁屏背景为颜色时使用，留空跟随主题色', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120099, 'default', 'lockScreen', '图库播放方式', 'lockScreen.playMode', 'sequential', 'select', 1, 4, '固定一张、按顺序或随机播放图库中启用的图片', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120100, 'default', 'lockScreen', '固定显示的图片', 'lockScreen.imageId', '', 'gallery-image', 1, 5, '播放方式为固定一张时使用；图片停用或删除后改为按顺序播放', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120101, 'default', 'lockScreen', '图片切换间隔秒数', 'lockScreen.intervalSeconds', '30', 'select', 1, 6, '按顺序或随机播放时每张图片停留的时间', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120102, 'default', 'lockScreen', '允许用户自行设置背景', 'lockScreen.allowUserOverride', 'false', 'boolean', 1, 7, '开启后用户可以在个人中心选择自己的锁屏背景，关闭后统一使用这里的背景', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120061, 'default', 'audit', '操作日志模块', 'sys.log.module', 'auth,user,role,menu,dept,post,dict-type,dict-data,config,config-center,job-center,agent-manager,attachment,cron,notice,member,cms,monitor,sms,export-task,queue,storage-config,identity-source', 'textarea', 1, 1, '按 /admin/ 后的第一段路由匹配，逗号分隔；写操作与文件下载始终记录', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120062, 'default', 'audit', '登录日志保留天数', 'audit.loginLog.retentionDays', '180', 'number', 1, 2, '登录日志清理任务参考值', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120063, 'default', 'audit', '操作日志保留天数', 'audit.operLog.retentionDays', '180', 'number', 1, 3, '操作日志清理任务参考值', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120065, 'default', 'audit', '任务日志保留天数', 'audit.cronLog.retentionDays', '180', 'number', 1, 4, '定时任务日志清理任务参考值', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120064, 'default', 'audit', '会员登录日志保留天数', 'audit.memberLoginLog.retentionDays', '180', 'number', 1, 5, '会员登录日志清理任务参考值', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120066, 'default', 'audit', '短信发送日志保留天数', 'audit.smsSendLog.retentionDays', '180', 'number', 1, 6, '仅清理已结束的短信发送记录', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120067, 'default', 'audit', '终态队列保留天数', 'audit.queue.retentionDays', '30', 'number', 1, 7, '清理已完成或已取消的附件与告警投递队列，以及已结束且文件已清理的导出任务记录', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120068, 'default', 'audit', '离线配置实例保留天数', 'audit.configInstance.retentionDays', '7', 'number', 1, 8, '清理超过保留期未上报心跳的配置客户端实例', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120094, 'default', 'audit', '任务日志保留天数', 'audit.jobLog.retentionDays', '30', 'number', 1, 9, '任务中心执行日志的保留天数', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120095, 'default', 'audit', '任务执行记录保留天数', 'audit.jobExecution.retentionDays', '90', 'number', 1, 10, '已结束的任务执行记录及分片、尝试记录的保留天数', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120096, 'default', 'audit', '任务告警保留天数', 'audit.jobAlert.retentionDays', '90', 'number', 1, 11, '已结束的任务告警事件保留天数', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120069, 'default', 'audit', '套餐同步历史保留天数', 'audit.packageSync.retentionDays', '365', 'number', 1, 9, '平台套餐菜单同步记录保留天数', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.agent_runtime_environment
INSERT INTO shared.agent_runtime_environment (id, tenant_id, code, name, description, is_default, status, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1500001, 'default', 'default', 'Default Runtime', 'Default Agent runtime environment', TRUE, 'enabled', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.agent_configuration
INSERT INTO shared.agent_configuration (id, tenant_id, runtime_environment_id, agent_type, route_strategy, block_strategy, max_concurrency, trusted_execution, settings, revision, status, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1500101, 'default', 1500001, 'task', 'round_robin', 'serial', 100, FALSE, '{"diagnosticIntervalSeconds":30,"diagnosticRetentionDays":30}'::jsonb, 1, 'enabled', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.admin_menu
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (100, 'default', 0, 1, '0/', 'Dashboard', 'Dashboard', '/dashboard', '', 'lucide:layout-dashboard', 1, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (101, 'default', 100, 2, '0/100/', 'Analytics', '分析页', '/analytics', '#/views/dashboard/analytics/index.vue', 'lucide:area-chart', 2, '', '', FALSE, TRUE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (200, 'default', 0, 1, '0/', 'System', '系统管理', '/system', '', 'lucide:settings', 1, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (201, 'default', 200, 2, '0/200/', 'UserManagement', '用户管理', '/system/user', '#/views/system/user/index.vue', 'lucide:users', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (202, 'default', 200, 2, '0/200/', 'RoleManagement', '角色管理', '/system/role', '#/views/system/role/index.vue', 'lucide:shield', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (203, 'default', 200, 2, '0/200/', 'MenuManagement', '菜单管理', '/system/menu', '#/views/system/menu/index.vue', 'lucide:list-tree', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (204, 'default', 200, 2, '0/200/', 'DeptManagement', '部门管理', '/system/dept', '#/views/system/dept/index.vue', 'lucide:building-2', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (205, 'default', 200, 2, '0/200/', 'PostManagement', '岗位管理', '/system/post', '#/views/system/post/index.vue', 'lucide:briefcase', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (206, 'default', 200, 2, '0/200/', 'DictManagement', '字典管理', '/system/dict', '#/views/system/dict/index.vue', 'lucide:book-open', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (207, 'default', 200, 2, '0/200/', 'ConfigManagement', '系统配置', '/system/config', '#/views/system/config/index.vue', 'lucide:sliders-horizontal', 2, '', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (208, 'default', 200, 2, '0/200/', 'AttachmentManagement', '文件管理', '/system/attachment', '#/views/system/attachment/index.vue', 'lucide:paperclip', 2, '', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (209, 'default', 200, 2, '0/200/', 'CronManagement', '系统任务', '/system/cron', '#/views/system/cron/index.vue', 'lucide:clock', 2, '', '', FALSE, FALSE, 1, 12, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (210, 'default', 1900, 2, '0/1900/', 'NoticeManagement', '发布通知', '/notification-center/publish', '#/views/notification-center/publish.vue', 'lucide:bell', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (213, 'default', 200, 2, '0/200/', 'ExportTaskManagement', '导出任务', '/system/export-task', '#/views/system/export-task/index.vue', 'lucide:download', 2, '', '', FALSE, FALSE, 1, 17, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (215, 'default', 200, 2, '0/200/', 'StorageConfigManagement', '存储配置', '/system/storage-config', '#/views/system/storage-config/index.vue', 'lucide:hard-drive', 2, '', '', FALSE, FALSE, 1, 19, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (214, 'default', 200, 2, '0/200/', 'QueueManagement', '业务队列', '/system/queue', '#/views/system/queue/index.vue', 'lucide:list-restart', 2, '', '', FALSE, FALSE, 1, 18, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1300, 'default', 0, 1, '0/', 'ConfigCenter', '配置中心', '/config-center', '', 'lucide:radio-tower', 1, '', '/config-center/config', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1301, 'default', 1300, 2, '0/1300/', 'ConfigCenterConfig', '配置管理', '/config-center/config', '#/views/config-center/config/index.vue', 'lucide:sliders-horizontal', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1302, 'default', 1300, 2, '0/1300/', 'ConfigCenterRelease', '发布管理', '/config-center/releases', '#/views/config-center/releases/index.vue', 'lucide:history', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1303, 'default', 1300, 2, '0/1300/', 'ConfigCenterInstances', '客户端实例', '/config-center/instances', '#/views/config-center/instances/index.vue', 'lucide:key-round', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1400, 'default', 0, 1, '0/', 'JobCenter', '任务中心', '/task-center', '', 'lucide:workflow', 1, '', '/task-center/overview', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1401, 'default', 1400, 2, '0/1400/', 'JobCenterOverview', '任务概览', '/task-center/overview', '#/views/task-center/overview/index.vue', 'lucide:gauge', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1402, 'default', 1400, 2, '0/1400/', 'JobCenterJobs', '任务管理', '/task-center/jobs', '#/views/task-center/jobs/index.vue', 'lucide:list-checks', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1403, 'default', 1400, 2, '0/1400/', 'JobCenterConfiguration', 'Task Agent 配置', '/task-center/configuration', '#/views/task-center/configuration/index.vue', 'lucide:settings-2', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1404, 'default', 1400, 2, '0/1400/', 'JobCenterExecutions', '执行记录', '/task-center/executions', '#/views/task-center/executions/index.vue', 'lucide:scroll-text', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1405, 'default', 1400, 2, '0/1400/', 'JobCenterAlerts', '告警规则', '/task-center/alerts', '#/views/task-center/alerts/index.vue', 'lucide:bell-ring', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1500, 'default', 0, 1, '0/', 'AgentManager', 'Agent中心', '/agent-manager', '', 'lucide:network', 1, '', '/agent-manager/environments', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1501, 'default', 1500, 2, '0/1500/', 'AgentRuntimeEnvironments', '运行环境', '/agent-manager/environments', '#/views/agent-manager/environments/index.vue', 'lucide:boxes', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1502, 'default', 1500, 2, '0/1500/', 'AgentNodes', 'Agent管理', '/agent-manager/nodes', '#/views/agent-manager/nodes/index.vue', 'lucide:server-cog', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1503, 'default', 1500, 2, '0/1500/', 'AgentConfiguration', 'Agent 配置', '/agent-manager/configuration', '#/views/agent-manager/configuration/index.vue', 'lucide:sliders-horizontal', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1504, 'default', 1500, 2, '0/1500/', 'AgentDiagnostics', '性能诊断', '/agent-manager/diagnostics', '#/views/agent-manager/diagnostics/index.vue', 'lucide:activity', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1601, 'default', 1906, 3, '0/1900/1906/', 'SmsTemplate', '短信模板', '/notification-center/templates/sms', '#/views/notification-center/sms-template.vue', 'lucide:file-text', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1602, 'default', 1906, 3, '0/1900/1906/', 'SmsVariable', '短信变量', '/notification-center/templates/variables', '#/views/notification-center/sms-variable.vue', 'lucide:braces', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1603, 'default', 1907, 3, '0/1900/1907/', 'SmsLog', '短信明细', '/notification-center/deliveries/sms', '#/views/notification-center/sms-log.vue', 'lucide:history', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (300, 'default', 0, 1, '0/', 'Monitor', '系统监控', '/monitor', '', 'lucide:activity', 1, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (301, 'default', 300, 2, '0/300/', 'OnlineUser', '在线用户', '/monitor/online', '#/views/monitor/online/index.vue', 'lucide:users', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (302, 'default', 300, 2, '0/300/', 'ServerMonitor', '服务监控', '/monitor/server', '#/views/monitor/server/index.vue', 'lucide:server', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (303, 'default', 300, 2, '0/300/', 'OperLogManagement', '操作日志', '/monitor/oper-log', '#/views/system/oper-log/index.vue', 'lucide:file-text', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (304, 'default', 300, 2, '0/300/', 'LoginLogManagement', '登录日志', '/monitor/login-log', '#/views/system/login-log/index.vue', 'lucide:log-in', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (305, 'default', 300, 2, '0/300/', 'MonitorOverview', '监控大盘', '/monitor/overview', '#/views/monitor/overview/index.vue', 'lucide:gauge', 2, '', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (306, 'default', 300, 2, '0/300/', 'MonitorRequest', '请求分析', '/monitor/request', '#/views/monitor/request/index.vue', 'lucide:chart-no-axes-combined', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (307, 'default', 300, 2, '0/300/', 'MonitorAlertRule', '告警规则', '/monitor/alert-rule', '#/views/monitor/alert-rule/index.vue', 'lucide:bell-ring', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (308, 'default', 300, 2, '0/300/', 'MonitorAlertIncident', '告警事件', '/monitor/alert-incident', '#/views/monitor/alert-incident/index.vue', 'lucide:triangle-alert', 2, '', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (400, 'default', 0, 1, '0/', 'Tenant', '租户管理', '/tenant', '', 'lucide:building-2', 1, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (401, 'default', 400, 2, '0/400/', 'TenantPackage', '套餐管理', '/tenant/package', '#/views/tenant/package/index.vue', 'lucide:package', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (402, 'default', 400, 2, '0/400/', 'TenantList', '租户列表', '/tenant/list', '#/views/tenant/list/index.vue', 'lucide:list', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (403, 'default', 400, 2, '0/400/', 'TenantDetail', '租户详情', '/tenant/detail/:id', '#/views/tenant/detail/index.vue', '', 2, '', '', TRUE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (404, 'default', 400, 2, '0/400/', 'PlatformAudit', '平台审计', '/tenant/audit', '#/views/tenant/audit/index.vue', 'lucide:shield-check', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (405, 'default', 400, 2, '0/400/', 'TenantCommerce', '订阅订单', '/tenant/commerce', '#/views/tenant/commerce/index.vue', 'lucide:credit-card', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (407, 'default', 400, 2, '0/400/', 'TenantPaymentConfig', '支付配置', '/tenant/payment-config', '#/views/tenant/payment-config/index.vue', 'lucide:settings-2', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (406, 'default', 400, 2, '0/400/', 'TenantBackup', '备份恢复', '/tenant/backup', '#/views/tenant/backup/index.vue', 'lucide:archive-restore', 2, '', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (500, 'default', 0, 1, '0/', 'DevTools', '开发工具', '/dev', '', 'lucide:code', 1, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (501, 'default', 500, 2, '0/500/', 'CodeGenerator', '代码生成', '/dev/gen', '#/views/dev/gen/index.vue', 'lucide:file-code', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (502, 'default', 500, 2, '0/500/', 'GenConfig', '生成配置', '/dev/gen/config/:id', '#/views/dev/gen/config.vue', '', 2, '', '', TRUE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (503, 'default', 500, 2, '0/500/', 'VisualCodeGenerator', '可视化代码生成', '/dev/gen/visual', '#/views/dev/gen/visual.vue', 'lucide:blocks', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (600, 'default', 0, 1, '0/', 'Member', '会员管理', '/member', '', 'lucide:users-round', 1, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (601, 'default', 600, 2, '0/600/', 'TenantMemberList', '会员列表', '/member/list', '#/views/member/list/index.vue', 'lucide:user-round', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (602, 'default', 600, 2, '0/600/', 'TenantMemberLevel', '会员等级', '/member/level', '#/views/member/level/index.vue', 'lucide:badge', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (603, 'default', 600, 2, '0/600/', 'TenantMemberPointsLog', '积分流水', '/member/points-log', '#/views/member/points-log/index.vue', 'lucide:coins', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (604, 'default', 600, 2, '0/600/', 'TenantMemberLoginLog', '登陆日志', '/member/login-log', '#/views/member/login-log/index.vue', 'lucide:log-in', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (605, 'default', 600, 2, '0/600/', 'TenantMemberGroup', '会员分组', '/member/group', '#/views/member/group/index.vue', 'lucide:users-round', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (606, 'default', 600, 2, '0/600/', 'TenantMemberBalanceLog', '资金流水', '/member/balance-log', '#/views/member/balance-log/index.vue', 'lucide:wallet-cards', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (607, 'default', 600, 2, '0/600/', 'TenantMemberCheckin', '签到记录', '/member/checkin', '#/views/member/checkin/index.vue', 'lucide:calendar-check', 2, '', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (608, 'default', 600, 2, '0/600/', 'TenantMemberNotice', '会员通知', '/member/notice', '#/views/member/notice/index.vue', 'lucide:mail', 2, '', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (609, 'default', 600, 2, '0/600/', 'TenantMemberMenu', '会员菜单', '/member/menu', '#/views/member/menu/index.vue', 'lucide:panel-top', 2, '', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (700, 'default', 0, 1, '0/', 'Content', '内容管理', '/cms', '', 'lucide:newspaper', 1, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (702, 'default', 700, 2, '0/700/', 'CmsArticle', '文章管理', '/cms/article', '#/views/cms/article/index.vue', 'lucide:file-text', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (704, 'default', 700, 2, '0/700/', 'CmsDocument', '文档中心', '/cms/docs', '#/views/cms/docs/index.vue', 'lucide:notebook-text', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (706, 'default', 700, 2, '0/700/', 'CmsSite', '官网设置', '/cms/site', '#/views/cms/site/index.vue', 'lucide:globe', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1011, 'default', 101, 3, '0/100/101/', 'DashboardStatsView', '查看分析统计', '', '', '', 3, 'dashboard:stats:view', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2010, 'default', 201, 3, '0/200/201/', 'UserList', '查看用户', '', '', '', 3, 'system:user:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2011, 'default', 201, 3, '0/200/201/', 'UserAdd', '新增用户', '', '', '', 3, 'system:user:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2012, 'default', 201, 3, '0/200/201/', 'UserEdit', '编辑用户', '', '', '', 3, 'system:user:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2013, 'default', 201, 3, '0/200/201/', 'UserDelete', '删除用户', '', '', '', 3, 'system:user:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2014, 'default', 201, 3, '0/200/201/', 'UserResetPwd', '重置密码', '', '', '', 3, 'system:user:resetPwd', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2015, 'default', 201, 3, '0/200/201/', 'UserImport', '导入用户', '', '', '', 3, 'system:user:import', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2016, 'default', 201, 3, '0/200/201/', 'UserExport', '导出用户', '', '', '', 3, 'system:user:export', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2017, 'default', 201, 3, '0/200/201/', 'UserUnlock', '解除账号锁定', '', '', '', 3, 'system:user:unlock', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2018, 'default', 201, 3, '0/200/201/', 'UserLock', '锁定账号', '', '', '', 3, 'system:user:lock', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2020, 'default', 202, 3, '0/200/202/', 'RoleList', '查看角色', '', '', '', 3, 'system:role:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2021, 'default', 202, 3, '0/200/202/', 'RoleAdd', '新增角色', '', '', '', 3, 'system:role:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2022, 'default', 202, 3, '0/200/202/', 'RoleEdit', '编辑角色', '', '', '', 3, 'system:role:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2023, 'default', 202, 3, '0/200/202/', 'RoleDelete', '删除角色', '', '', '', 3, 'system:role:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2030, 'default', 203, 3, '0/200/203/', 'MenuList', '查看菜单', '', '', '', 3, 'system:menu:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2031, 'default', 203, 3, '0/200/203/', 'MenuAdd', '新增菜单', '', '', '', 3, 'system:menu:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2032, 'default', 203, 3, '0/200/203/', 'MenuEdit', '编辑菜单', '', '', '', 3, 'system:menu:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2033, 'default', 203, 3, '0/200/203/', 'MenuDelete', '删除菜单', '', '', '', 3, 'system:menu:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2040, 'default', 204, 3, '0/200/204/', 'DeptList', '查看部门', '', '', '', 3, 'system:dept:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2041, 'default', 204, 3, '0/200/204/', 'DeptAdd', '新增部门', '', '', '', 3, 'system:dept:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2042, 'default', 204, 3, '0/200/204/', 'DeptEdit', '编辑部门', '', '', '', 3, 'system:dept:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2043, 'default', 204, 3, '0/200/204/', 'DeptDelete', '删除部门', '', '', '', 3, 'system:dept:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2050, 'default', 205, 3, '0/200/205/', 'PostList', '查看岗位', '', '', '', 3, 'system:post:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2051, 'default', 205, 3, '0/200/205/', 'PostAdd', '新增岗位', '', '', '', 3, 'system:post:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2052, 'default', 205, 3, '0/200/205/', 'PostEdit', '编辑岗位', '', '', '', 3, 'system:post:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2053, 'default', 205, 3, '0/200/205/', 'PostDelete', '删除岗位', '', '', '', 3, 'system:post:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2060, 'default', 206, 3, '0/200/206/', 'DictTypeList', '查看字典类型', '', '', '', 3, 'system:dict-type:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2061, 'default', 206, 3, '0/200/206/', 'DictTypeAdd', '新增字典类型', '', '', '', 3, 'system:dict-type:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2062, 'default', 206, 3, '0/200/206/', 'DictTypeEdit', '编辑字典类型', '', '', '', 3, 'system:dict-type:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2063, 'default', 206, 3, '0/200/206/', 'DictTypeDelete', '删除字典类型', '', '', '', 3, 'system:dict-type:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2064, 'default', 206, 3, '0/200/206/', 'DictTypeStatus', '启停字典类型', '', '', '', 3, 'system:dict-type:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2065, 'default', 206, 3, '0/200/206/', 'DictDataAdd', '新增字典数据', '', '', '', 3, 'system:dict-data:add', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2066, 'default', 206, 3, '0/200/206/', 'DictDataEdit', '编辑字典数据', '', '', '', 3, 'system:dict-data:edit', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2067, 'default', 206, 3, '0/200/206/', 'DictDataDelete', '删除字典数据', '', '', '', 3, 'system:dict-data:delete', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2068, 'default', 206, 3, '0/200/206/', 'DictDataStatus', '启停字典数据', '', '', '', 3, 'system:dict-data:status', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2069, 'default', 206, 3, '0/200/206/', 'DictDataList', '查看字典数据', '', '', '', 3, 'system:dict-data:list', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (20601, 'default', 206, 3, '0/200/206/', 'DictTypeImport', '导入字典', '', '', '', 3, 'system:dict-type:import', '', FALSE, FALSE, 1, 10, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (20602, 'default', 206, 3, '0/200/206/', 'DictTypeExport', '导出字典', '', '', '', 3, 'system:dict-type:export', '', FALSE, FALSE, 1, 11, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2070, 'default', 207, 3, '0/200/207/', 'ConfigList', '查看系统配置', '', '', '', 3, 'system:config:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2072, 'default', 207, 3, '0/200/207/', 'ConfigEdit', '编辑系统配置', '', '', '', 3, 'system:config:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13100, 'default', 1301, 3, '0/1300/1301/', 'ConfigCenterAppList', '查看配置应用', '', '', '', 3, 'config-center:app:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13101, 'default', 1301, 3, '0/1300/1301/', 'ConfigCenterAppManage', '管理配置应用', '', '', '', 3, 'config-center:app:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13102, 'default', 1301, 3, '0/1300/1301/', 'ConfigCenterNamespaceManage', '管理环境集群及命名空间', '', '', '', 3, 'config-center:namespace:manage', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13103, 'default', 1301, 3, '0/1300/1301/', 'ConfigCenterItemList', '查看配置项', '', '', '', 3, 'config-center:item:list', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13104, 'default', 1301, 3, '0/1300/1301/', 'ConfigCenterItemEdit', '编辑配置项', '', '', '', 3, 'config-center:item:edit', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13105, 'default', 1301, 3, '0/1300/1301/', 'ConfigCenterImportExport', '导入导出配置', '', '', '', 3, 'config-center:item:import-export', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13106, 'default', 1301, 3, '0/1300/1301/', 'ConfigCenterSharedManage', '管理共享命名空间', '', '', '', 3, 'config-center:shared:manage', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13107, 'default', 1301, 3, '0/1300/1301/', 'ConfigCenterSearch', '全局搜索配置', '', '', '', 3, 'config-center:search', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13108, 'default', 1301, 3, '0/1300/1301/', 'ConfigCenterSecretRead', '下发加密配置', '', '', '', 3, 'config-center:secret:read', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13110, 'default', 1302, 3, '0/1300/1302/', 'ConfigCenterReleaseList', '查看发布记录', '', '', '', 3, 'config-center:release:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13111, 'default', 1302, 3, '0/1300/1302/', 'ConfigCenterReleasePublish', '发布配置', '', '', '', 3, 'config-center:release:publish', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13112, 'default', 1302, 3, '0/1300/1302/', 'ConfigCenterReleaseReview', '审批发布', '', '', '', 3, 'config-center:release:review', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13113, 'default', 1302, 3, '0/1300/1302/', 'ConfigCenterReleaseRollback', '回滚配置', '', '', '', 3, 'config-center:release:rollback', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13114, 'default', 1302, 3, '0/1300/1302/', 'ConfigCenterGrayRelease', '管理灰度发布', '', '', '', 3, 'config-center:release:gray', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13122, 'default', 1303, 3, '0/1300/1303/', 'ConfigCenterInstanceList', '查看客户端实例', '', '', '', 3, 'config-center:instance:list', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2080, 'default', 208, 3, '0/200/208/', 'AttachmentList', '查看文件', '', '', '', 3, 'system:attachment:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2081, 'default', 208, 3, '0/200/208/', 'AttachmentUpload', '上传文件', '', '', '', 3, 'system:attachment:upload', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2082, 'default', 208, 3, '0/200/208/', 'AttachmentDelete', '删除文件', '', '', '', 3, 'system:attachment:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2083, 'default', 208, 3, '0/200/208/', 'AttachmentRename', '重命名文件', '', '', '', 3, 'system:attachment:rename', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2090, 'default', 209, 3, '0/200/209/', 'CronList', '查看系统任务', '', '', '', 3, 'system:cron:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2091, 'default', 209, 3, '0/200/209/', 'CronAdd', '新增系统任务', '', '', '', 3, 'system:cron:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2092, 'default', 209, 3, '0/200/209/', 'CronEdit', '编辑系统任务', '', '', '', 3, 'system:cron:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2093, 'default', 209, 3, '0/200/209/', 'CronDelete', '删除系统任务', '', '', '', 3, 'system:cron:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2094, 'default', 209, 3, '0/200/209/', 'CronStatus', '启停系统任务', '', '', '', 3, 'system:cron:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2095, 'default', 209, 3, '0/200/209/', 'CronRun', '立即执行任务', '', '', '', 3, 'system:cron:run', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2096, 'default', 209, 3, '0/200/209/', 'CronLogList', '查看系统任务日志', '', '', '', 3, 'system:cron:log-list', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2097, 'default', 209, 3, '0/200/209/', 'CronLogRetry', '重试失败系统任务', '', '', '', 3, 'system:cron:log-retry', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2098, 'default', 209, 3, '0/200/209/', 'CronLogClear', '清理系统任务日志', '', '', '', 3, 'system:cron:log-clear', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2100, 'default', 210, 3, '0/1900/210/', 'NoticeList', '查看通知公告', '', '', '', 3, 'system:notice:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2101, 'default', 210, 3, '0/1900/210/', 'NoticeAdd', '新增通知公告', '', '', '', 3, 'system:notice:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2102, 'default', 210, 3, '0/1900/210/', 'NoticeEdit', '编辑通知公告', '', '', '', 3, 'system:notice:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2103, 'default', 210, 3, '0/1900/210/', 'NoticeDelete', '删除通知公告', '', '', '', 3, 'system:notice:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2104, 'default', 210, 3, '0/1900/210/', 'NoticeStatus', '启停通知公告', '', '', '', 3, 'system:notice:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),

  (3010, 'default', 301, 3, '0/300/301/', 'OnlineList', '查看在线用户', '', '', '', 3, 'monitor:online:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3011, 'default', 301, 3, '0/300/301/', 'OnlineKick', '踢出在线用户', '', '', '', 3, 'monitor:online:kick', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3021, 'default', 302, 3, '0/300/302/', 'ServerView', '查看服务监控', '', '', '', 3, 'monitor:server:view', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3030, 'default', 303, 3, '0/300/303/', 'OperLogList', '查看操作日志', '', '', '', 3, 'monitor:oper-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3031, 'default', 303, 3, '0/300/303/', 'OperLogDelete', '删除操作日志', '', '', '', 3, 'monitor:oper-log:delete', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3032, 'default', 303, 3, '0/300/303/', 'OperLogClean', '清空操作日志', '', '', '', 3, 'monitor:oper-log:clean', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3040, 'default', 304, 3, '0/300/304/', 'LoginLogList', '查看登录日志', '', '', '', 3, 'monitor:login-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3041, 'default', 304, 3, '0/300/304/', 'LoginLogDelete', '删除登录日志', '', '', '', 3, 'monitor:login-log:delete', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3042, 'default', 304, 3, '0/300/304/', 'LoginLogClean', '清空登录日志', '', '', '', 3, 'monitor:login-log:clean', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4010, 'default', 401, 3, '0/400/401/', 'TenantPackageList', '查看套餐', '', '', '', 3, 'tenant:package:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4011, 'default', 401, 3, '0/400/401/', 'TenantPackageEdit', '编辑套餐', '', '', '', 3, 'tenant:package:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4012, 'default', 401, 3, '0/400/401/', 'TenantPackageDelete', '删除套餐', '', '', '', 3, 'tenant:package:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4013, 'default', 401, 3, '0/400/401/', 'TenantPackageStatus', '启停套餐', '', '', '', 3, 'tenant:package:status', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4014, 'default', 401, 3, '0/400/401/', 'TenantPackageDetail', '查看套餐详情', '', '', '', 3, 'tenant:package:detail', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4015, 'default', 401, 3, '0/400/401/', 'TenantPackagePreviewSync', '预览套餐同步', '', '', '', 3, 'tenant:package:sync-preview', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4016, 'default', 401, 3, '0/400/401/', 'TenantPackageSync', '同步套餐菜单', '', '', '', 3, 'tenant:package:sync', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4020, 'default', 402, 3, '0/400/402/', 'TenantListView', '查看租户', '', '', '', 3, 'tenant:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4021, 'default', 402, 3, '0/400/402/', 'TenantEdit', '编辑租户', '', '', '', 3, 'tenant:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4022, 'default', 402, 3, '0/400/402/', 'TenantDelete', '删除租户', '', '', '', 3, 'tenant:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4023, 'default', 402, 3, '0/400/402/', 'TenantStatus', '启停租户', '', '', '', 3, 'tenant:status', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4024, 'default', 402, 3, '0/400/402/', 'TenantQuota', '配额管理', '', '', '', 3, 'tenant:quota', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4025, 'default', 402, 3, '0/400/402/', 'TenantDetailView', '查看租户详情', '', '', '', 3, 'tenant:detail', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4026, 'default', 402, 3, '0/400/402/', 'TenantStatsView', '查看租户统计', '', '', '', 3, 'tenant:stats', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4027, 'default', 402, 3, '0/400/402/', 'TenantRenew', '续费租户', '', '', '', 3, 'tenant:renew', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4028, 'default', 402, 3, '0/400/402/', 'TenantRenewRecordView', '查看续费记录', '', '', '', 3, 'tenant:renew-record:list', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4041, 'default', 404, 3, '0/400/404/', 'PlatformAuditList', '查看平台审计', '', '', '', 3, 'platform:audit:list', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4051, 'default', 405, 3, '0/400/405/', 'TenantCommerceList', '查看商业化数据', '', '', '', 3, 'tenant:commerce:list', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4052, 'default', 405, 3, '0/400/405/', 'TenantCommerceOrder', '创建订单', '', '', '', 3, 'tenant:commerce:order', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4053, 'default', 405, 3, '0/400/405/', 'TenantCommercePay', '确认支付', '', '', '', 3, 'tenant:commerce:pay', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4054, 'default', 405, 3, '0/400/405/', 'TenantCommerceInvoice', '发票管理', '', '', '', 3, 'tenant:commerce:invoice', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4055, 'default', 405, 3, '0/400/405/', 'TenantCommerceContract', '合同管理', '', '', '', 3, 'tenant:commerce:contract', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4056, 'default', 407, 3, '0/400/407/', 'TenantCommerceConfig', '支付配置', '', '', '', 3, 'tenant:commerce:config', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4061, 'default', 406, 3, '0/400/406/', 'TenantBackupList', '查看备份', '', '', '', 3, 'tenant:backup:list', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4062, 'default', 406, 3, '0/400/406/', 'TenantBackupExport', '导出备份', '', '', '', 3, 'tenant:backup:export', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4063, 'default', 406, 3, '0/400/406/', 'TenantBackupRestore', '恢复备份', '', '', '', 3, 'tenant:backup:restore', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4064, 'default', 406, 3, '0/400/406/', 'TenantBackupDownload', '下载备份', '', '', '', 3, 'tenant:backup:download', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5010, 'default', 501, 3, '0/500/501/', 'GenList', '查看生成配置', '', '', '', 3, 'dev:gen:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5011, 'default', 501, 3, '0/500/501/', 'GenEdit', '保存生成配置', '', '', '', 3, 'dev:gen:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5012, 'default', 501, 3, '0/500/501/', 'GenDelete', '删除生成配置', '', '', '', 3, 'dev:gen:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5013, 'default', 501, 3, '0/500/501/', 'GenSync', '同步表字段', '', '', '', 3, 'dev:gen:sync', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5014, 'default', 501, 3, '0/500/501/', 'GenExecute', '执行代码生成', '', '', '', 3, 'dev:gen:execute', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5015, 'default', 501, 3, '0/500/501/', 'GenDetail', '查看生成详情', '', '', '', 3, 'dev:gen:detail', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (5016, 'default', 501, 3, '0/500/501/', 'GenPreview', '预览生成代码', '', '', '', 3, 'dev:gen:preview', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6010, 'default', 601, 3, '0/600/601/', 'TenantMemberListView', '查看会员', '', '', '', 3, 'member:tenant-member:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6011, 'default', 601, 3, '0/600/601/', 'TenantMemberAdd', '新增会员', '', '', '', 3, 'member:tenant-member:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6012, 'default', 601, 3, '0/600/601/', 'TenantMemberEdit', '编辑会员', '', '', '', 3, 'member:tenant-member:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6013, 'default', 601, 3, '0/600/601/', 'TenantMemberDelete', '删除会员', '', '', '', 3, 'member:tenant-member:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6014, 'default', 601, 3, '0/600/601/', 'TenantMemberStatus', '启停会员', '', '', '', 3, 'member:tenant-member:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6015, 'default', 601, 3, '0/600/601/', 'TenantMemberResetPassword', '重置会员密码', '', '', '', 3, 'member:tenant-member:reset-password', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6016, 'default', 601, 3, '0/600/601/', 'TenantMemberPointsAdjust', '调整积分', '', '', '', 3, 'member:tenant-member:points', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6017, 'default', 601, 3, '0/600/601/', 'TenantMemberImport', '导入会员', '', '', '', 3, 'member:tenant-member:import', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6018, 'default', 601, 3, '0/600/601/', 'TenantMemberExport', '导出会员', '', '', '', 3, 'member:tenant-member:export', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6020, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelList', '查看会员等级', '', '', '', 3, 'member:level:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6021, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelAdd', '新增会员等级', '', '', '', 3, 'member:level:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6022, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelEdit', '编辑会员等级', '', '', '', 3, 'member:level:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6023, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelDelete', '删除会员等级', '', '', '', 3, 'member:level:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6030, 'default', 603, 3, '0/600/603/', 'TenantMemberPointsLogList', '查看积分流水', '', '', '', 3, 'member:points-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6040, 'default', 604, 3, '0/600/604/', 'TenantMemberLoginLogList', '查看会员登录日志', '', '', '', 3, 'member:login-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7020, 'default', 702, 3, '0/700/702/', 'CmsArticleList', '查看文章', '', '', '', 3, 'cms:article:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7021, 'default', 702, 3, '0/700/702/', 'CmsArticleAdd', '新增文章', '', '', '', 3, 'cms:article:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7022, 'default', 702, 3, '0/700/702/', 'CmsArticleEdit', '编辑文章', '', '', '', 3, 'cms:article:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7023, 'default', 702, 3, '0/700/702/', 'CmsArticleDelete', '删除文章', '', '', '', 3, 'cms:article:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14010, 'default', 1401, 3, '0/1400/1401/', 'JobCenterOverviewView', '查看任务概览', '', '', '', 3, 'job-center:overview:view', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14020, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobList', '查看任务', '', '', '', 3, 'job-center:job:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14021, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobAdd', '新增任务', '', '', '', 3, 'job-center:job:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14022, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobEdit', '编辑任务', '', '', '', 3, 'job-center:job:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14023, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobDelete', '删除任务', '', '', '', 3, 'job-center:job:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14024, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobStatus', '启停任务', '', '', '', 3, 'job-center:job:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14025, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobTrigger', '触发任务', '', '', '', 3, 'job-center:job:trigger', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14027, 'default', 1402, 3, '0/1400/1402/', 'JobCenterJobScript', '管理脚本任务', '', '', '', 3, 'job-center:job:script', '', FALSE, FALSE, 1, 7, '允许在可信运行环境的 Task Agent 中运行命令与脚本，属于高风险权限', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14030, 'default', 1403, 3, '0/1400/1403/', 'JobCenterConfigurationList', '查看 Task Agent 配置', '', '', '', 3, 'job-center:configuration:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14031, 'default', 1403, 3, '0/1400/1403/', 'JobCenterConfigurationManage', '管理 Task Agent 配置', '', '', '', 3, 'job-center:configuration:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14040, 'default', 1404, 3, '0/1400/1404/', 'JobCenterExecutionList', '查看执行记录', '', '', '', 3, 'job-center:execution:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14041, 'default', 1404, 3, '0/1400/1404/', 'JobCenterExecutionCancel', '取消执行', '', '', '', 3, 'job-center:execution:cancel', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14042, 'default', 1404, 3, '0/1400/1404/', 'JobCenterExecutionRetry', '重试执行', '', '', '', 3, 'job-center:execution:retry', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14050, 'default', 1405, 3, '0/1400/1405/', 'JobCenterAlertList', '查看告警规则与投递记录', '', '', '', 3, 'job-center:alert:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (14051, 'default', 1405, 3, '0/1400/1405/', 'JobCenterAlertManage', '管理告警规则与失败重试', '', '', '', 3, 'job-center:alert:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15010, 'default', 1501, 3, '0/1500/1501/', 'AgentEnvironmentList', '查看运行环境', '', '', '', 3, 'agent-manager:environment:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15011, 'default', 1501, 3, '0/1500/1501/', 'AgentEnvironmentManage', '管理运行环境', '', '', '', 3, 'agent-manager:environment:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15020, 'default', 1502, 3, '0/1500/1502/', 'AgentNodeList', '查看 Agent 节点', '', '', '', 3, 'agent-manager:node:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15021, 'default', 1502, 3, '0/1500/1502/', 'AgentNodeApprove', '批准 Agent 节点接入', '', '', '', 3, 'agent-manager:node:approve', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15022, 'default', 1502, 3, '0/1500/1502/', 'AgentNodeStatus', '启停 Agent 节点', '', '', '', 3, 'agent-manager:node:status', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15023, 'default', 1502, 3, '0/1500/1502/', 'AgentNodeDrain', '排空 Agent 节点', '', '', '', 3, 'agent-manager:node:drain', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15024, 'default', 1502, 3, '0/1500/1502/', 'AgentNodeDelete', '删除 Agent 节点', '', '', '', 3, 'agent-manager:node:delete', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15026, 'default', 1502, 3, '0/1500/1502/', 'AgentConnectionList', '查看 Agent 连接', '', '', '', 3, 'agent-manager:connection:list', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15030, 'default', 1503, 3, '0/1500/1503/', 'AgentConfigurationList', '查看 Agent 配置', '', '', '', 3, 'agent-manager:configuration:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15031, 'default', 1503, 3, '0/1500/1503/', 'AgentConfigurationManage', '管理 Agent 配置', '', '', '', 3, 'agent-manager:configuration:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15032, 'default', 1503, 3, '0/1500/1503/', 'AgentCertificateAuthorityManage', '管理 mTLS CA', '', '', '', 3, 'agent-manager:ca:manage', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15033, 'default', 1503, 3, '0/1500/1503/', 'AgentConfigurationPackage', '下载 Agent 安装包', '', '', '', 3, 'agent-manager:configuration:package', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (15040, 'default', 1504, 3, '0/1500/1504/', 'AgentDiagnosticList', '查看性能诊断', '', '', '', 3, 'agent-manager:diagnostic:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2130, 'default', 213, 3, '0/200/213/', 'ExportTaskList', '查看导出任务', '', '', '', 3, 'system:export:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2131, 'default', 213, 3, '0/200/213/', 'ExportTaskCreate', '创建导出任务', '', '', '', 3, 'system:export:create', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2132, 'default', 213, 3, '0/200/213/', 'ExportTaskCancel', '取消导出任务', '', '', '', 3, 'system:export:cancel', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2133, 'default', 213, 3, '0/200/213/', 'ExportTaskRetry', '重试导出任务', '', '', '', 3, 'system:export:retry', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2134, 'default', 213, 3, '0/200/213/', 'ExportTaskDownload', '下载导出文件', '', '', '', 3, 'system:export:download', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2135, 'default', 213, 3, '0/200/213/', 'ExportTaskAudit', '查看全部导出任务', '', '', '', 3, 'system:export:audit', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2140, 'default', 214, 3, '0/200/214/', 'QueueList', '查看业务队列', '', '', '', 3, 'system:queue:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2141, 'default', 214, 3, '0/200/214/', 'QueueRetry', '重试队列项', '', '', '', 3, 'system:queue:retry', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2142, 'default', 214, 3, '0/200/214/', 'QueueCancel', '取消队列项', '', '', '', 3, 'system:queue:cancel', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2150, 'default', 215, 3, '0/200/215/', 'StorageConfigList', '查看存储配置', '', '', '', 3, 'system:storage-config:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2151, 'default', 215, 3, '0/200/215/', 'StorageConfigEdit', '维护存储配置', '', '', '', 3, 'system:storage-config:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2152, 'default', 215, 3, '0/200/215/', 'StorageConfigDelete', '删除存储配置', '', '', '', 3, 'system:storage-config:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2153, 'default', 215, 3, '0/200/215/', 'StorageConfigTest', '测试存储连通性', '', '', '', 3, 'system:storage-config:test', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2154, 'default', 215, 3, '0/200/215/', 'StorageConfigMigrate', '迁移存储文件', '', '', '', 3, 'system:storage-config:migrate', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3050, 'default', 305, 3, '0/300/305/', 'MonitorOverviewView', '查看监控大盘', '', '', '', 3, 'monitor:overview:view', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3060, 'default', 306, 3, '0/300/306/', 'MonitorRequestView', '查看请求分析', '', '', '', 3, 'monitor:request:view', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3070, 'default', 307, 3, '0/300/307/', 'MonitorAlertRuleList', '查看系统告警规则', '', '', '', 3, 'monitor:alert-rule:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3071, 'default', 307, 3, '0/300/307/', 'MonitorAlertRuleManage', '管理系统告警规则', '', '', '', 3, 'monitor:alert-rule:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3080, 'default', 308, 3, '0/300/308/', 'MonitorAlertIncidentList', '查看系统告警事件', '', '', '', 3, 'monitor:alert:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3081, 'default', 308, 3, '0/300/308/', 'MonitorAlertAcknowledge', '确认系统告警', '', '', '', 3, 'monitor:alert:acknowledge', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3082, 'default', 308, 3, '0/300/308/', 'MonitorAlertResolve', '解决系统告警', '', '', '', 3, 'monitor:alert:resolve', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3083, 'default', 308, 3, '0/300/308/', 'MonitorAlertSilence', '静默系统告警', '', '', '', 3, 'monitor:alert:silence', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6050, 'default', 605, 3, '0/600/605/', 'TenantMemberGroupList', '查看会员分组', '', '', '', 3, 'member:group:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6051, 'default', 605, 3, '0/600/605/', 'TenantMemberGroupAdd', '新增会员分组', '', '', '', 3, 'member:group:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6052, 'default', 605, 3, '0/600/605/', 'TenantMemberGroupEdit', '编辑会员分组', '', '', '', 3, 'member:group:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6053, 'default', 605, 3, '0/600/605/', 'TenantMemberGroupDelete', '删除会员分组', '', '', '', 3, 'member:group:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6060, 'default', 606, 3, '0/600/606/', 'TenantMemberBalanceList', '查看资金流水', '', '', '', 3, 'member:balance:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6061, 'default', 606, 3, '0/600/606/', 'TenantMemberBalanceAdjust', '调整会员资金', '', '', '', 3, 'member:balance:adjust', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6070, 'default', 607, 3, '0/600/607/', 'TenantMemberCheckinList', '查看签到记录', '', '', '', 3, 'member:checkin:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6080, 'default', 608, 3, '0/600/608/', 'TenantMemberNoticeList', '查看会员通知', '', '', '', 3, 'member:notice:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6081, 'default', 608, 3, '0/600/608/', 'TenantMemberNoticeAdd', '新增会员通知', '', '', '', 3, 'member:notice:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6082, 'default', 608, 3, '0/600/608/', 'TenantMemberNoticeEdit', '编辑会员通知', '', '', '', 3, 'member:notice:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6083, 'default', 608, 3, '0/600/608/', 'TenantMemberNoticeDelete', '删除会员通知', '', '', '', 3, 'member:notice:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6084, 'default', 608, 3, '0/600/608/', 'TenantMemberNoticePublish', '发布会员通知', '', '', '', 3, 'member:notice:publish', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6090, 'default', 609, 3, '0/600/609/', 'TenantMemberMenuList', '查看会员菜单', '', '', '', 3, 'member:menu:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6091, 'default', 609, 3, '0/600/609/', 'TenantMemberMenuManage', '管理会员菜单', '', '', '', 3, 'member:menu:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7040, 'default', 704, 3, '0/700/704/', 'CmsDocumentList', '查看文档', '', '', '', 3, 'cms:doc:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7041, 'default', 704, 3, '0/700/704/', 'CmsDocumentAdd', '新增文档', '', '', '', 3, 'cms:doc:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7042, 'default', 704, 3, '0/700/704/', 'CmsDocumentEdit', '编辑文档', '', '', '', 3, 'cms:doc:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7043, 'default', 704, 3, '0/700/704/', 'CmsDocumentDelete', '删除文档', '', '', '', 3, 'cms:doc:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7044, 'default', 704, 3, '0/700/704/', 'CmsDocumentPublish', '发布文档', '', '', '', 3, 'cms:doc:publish', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7060, 'default', 706, 3, '0/700/706/', 'CmsSiteView', '查看官网设置', '', '', '', 3, 'cms:site:view', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7061, 'default', 706, 3, '0/700/706/', 'CmsSiteEdit', '修改官网设置', '', '', '', 3, 'cms:site:edit', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (16010, 'default', 1601, 4, '0/1900/1906/1601/', 'SmsTemplateList', '查看短信模板', '', '', '', 3, 'sms:template:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (16011, 'default', 1601, 4, '0/1900/1906/1601/', 'SmsTemplateManage', '管理短信模板', '', '', '', 3, 'sms:template:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (16020, 'default', 1602, 4, '0/1900/1906/1602/', 'SmsVariableList', '查看短信变量', '', '', '', 3, 'sms:variable:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (16021, 'default', 1602, 4, '0/1900/1906/1602/', 'SmsVariableManage', '管理短信变量', '', '', '', 3, 'sms:variable:manage', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (16030, 'default', 1603, 4, '0/1900/1907/1603/', 'SmsLogList', '查看短信发送日志', '', '', '', 3, 'sms:log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (16031, 'default', 1603, 4, '0/1900/1907/1603/', 'SmsSend', '发送短信', '', '', '', 3, 'sms:send', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.admin_post
INSERT INTO shared.admin_post (id, tenant_id, name, code, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', '总经理', 'ceo', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', '技术总监', 'cto', 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', '开发工程师', 'dev', 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.admin_role
INSERT INTO shared.admin_role (id, tenant_id, name, code, is_builtin, data_scope, field_permissions, valid_from, valid_until, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', '超级管理员', 'superadmin', TRUE, 1, '["*"]', NULL, NULL, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', '管理员', 'admin', TRUE, 1, '["system:user.email:editable"]', NULL, NULL, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', '普通用户', 'user', FALSE, 4, '[]', NULL, NULL, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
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
  (10104, 'default', 1, 4013, NOW()),
  (10105, 'default', 1, 402, NOW()),
  (10106, 'default', 1, 4021, NOW()),
  (10107, 'default', 1, 4022, NOW()),
  (10108, 'default', 1, 4023, NOW()),
  (10109, 'default', 1, 4024, NOW()),
  (10110, 'default', 1, 403, NOW()),
  (10404, 'default', 1, 404, NOW()),
  (10415, 'default', 1, 4015, NOW()),
  (10416, 'default', 1, 4016, NOW()),
  (10441, 'default', 1, 4041, NOW()),
  (10500, 'default', 1, 405, NOW()),
  (10501, 'default', 1, 4051, NOW()),
  (10502, 'default', 1, 4052, NOW()),
  (10503, 'default', 1, 4053, NOW()),
  (10504, 'default', 1, 4054, NOW()),
  (10505, 'default', 1, 4055, NOW()),
  (10506, 'default', 1, 4056, NOW()),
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
  (11044, 'default', 1, 503, NOW()),
  (11014, 'default', 1, 2061, NOW()),
  (11015, 'default', 1, 2062, NOW()),
  (11016, 'default', 1, 2063, NOW()),
  (11017, 'default', 1, 2064, NOW()),
  (11018, 'default', 1, 2065, NOW()),
  (11019, 'default', 1, 2066, NOW()),
  (11020, 'default', 1, 2067, NOW()),
  (11021, 'default', 1, 2068, NOW()),
  (11045, 'default', 1, 20601, NOW()),
  (11046, 'default', 1, 20602, NOW()),
  (11023, 'default', 1, 2072, NOW()),
  (11025, 'default', 1, 2081, NOW()),
  (11026, 'default', 1, 2082, NOW()),
  (11047, 'default', 1, 2083, NOW()),
  (11027, 'default', 1, 2091, NOW()),
  (11028, 'default', 1, 2092, NOW()),
  (11029, 'default', 1, 2093, NOW()),
  (11030, 'default', 1, 2094, NOW()),
  (11054, 'default', 1, 2095, NOW()),
  (11055, 'default', 1, 2096, NOW()),
  (11056, 'default', 1, 2097, NOW()),
  (11057, 'default', 1, 2098, NOW()),
  (11031, 'default', 1, 2101, NOW()),
  (11032, 'default', 1, 2102, NOW()),
  (11033, 'default', 1, 2103, NOW()),
  (11034, 'default', 1, 2104, NOW()),
  (11052, 'default', 1, 2017, NOW()),
  (11053, 'default', 1, 2018, NOW()),
  (11035, 'default', 1, 3011, NOW()),
  (11036, 'default', 1, 3031, NOW()),
  (11037, 'default', 1, 3032, NOW()),
  (11038, 'default', 1, 3041, NOW()),
  (11039, 'default', 1, 3042, NOW()),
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
  (13018, 'default', 1, 6014, NOW()),
  (13019, 'default', 1, 6015, NOW()),
  (13020, 'default', 1, 6016, NOW()),
  (13045, 'default', 1, 6017, NOW()),
  (13046, 'default', 1, 6018, NOW()),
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
  (16000, 'default', 1, 1300, NOW()),
  (16001, 'default', 1, 1301, NOW()),
  (16002, 'default', 1, 1302, NOW()),
  (16003, 'default', 1, 1303, NOW()),
  (16010, 'default', 1, 13100, NOW()),
  (16011, 'default', 1, 13101, NOW()),
  (16012, 'default', 1, 13102, NOW()),
  (16013, 'default', 1, 13103, NOW()),
  (16014, 'default', 1, 13104, NOW()),
  (16015, 'default', 1, 13105, NOW()),
  (16016, 'default', 1, 13106, NOW()),
  (16017, 'default', 1, 13107, NOW()),
  (16018, 'default', 1, 13108, NOW()),
  (16020, 'default', 1, 13110, NOW()),
  (16021, 'default', 1, 13111, NOW()),
  (16022, 'default', 1, 13112, NOW()),
  (16023, 'default', 1, 13113, NOW()),
  (16024, 'default', 1, 13114, NOW()),
  (16032, 'default', 1, 13122, NOW()),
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
  (17024, 'default', 1, 14024, NOW()),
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
  (18040, 'default', 1, 15040, NOW());
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
SELECT id + 2000000, tenant_id, 1, id, NOW()
FROM shared.admin_menu
WHERE tenant_id = 'default'
  AND id IN (
    213, 214, 215, 305, 306, 307, 308, 605, 606, 607, 608, 609, 704, 706,
    1601, 1602, 1603,
    2130, 2131, 2132, 2133, 2134, 2135, 2140, 2141, 2142, 2150, 2151, 2152, 2153,
    3050, 3060, 3070, 3071, 3080, 3081, 3082, 3083,
    6050, 6051, 6052, 6053, 6060, 6061, 6070,
    6080, 6081, 6082, 6083, 6084, 6090, 6091,
    7040, 7041, 7042, 7043, 7044, 7060, 7061,
    16010, 16011, 16020, 16021, 16030, 16031
  );
-- 平台管理员默认继承原有模块的菜单基线，仍受超级管理员账号保护等后端权限边界约束。
-- 下文新增的 API、通知及流程功能仅预授超管；归入通知中心的旧公告与短信仍继承既有授权。
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
SELECT id + 1000000, tenant_id, 2, menu_id, created_at
FROM shared.admin_role_menu
WHERE tenant_id = 'default' AND role_id = 1;
-- seed: shared.admin_user
INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, avatar, email, phone, notification_preferences, gender, dept_id, post_ids, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at, must_change_password)
VALUES
  (1, 'default', 'admin', '$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC', 'Admin', '', '', '', '{"systemMessage": true, "announcement": true}', 0, 1, '', 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL, FALSE);
-- seed: shared.admin_user_role
INSERT INTO shared.admin_user_role (id, tenant_id, user_id, role_id, created_at)
VALUES
  (1, 'default', 1, 1, NOW());

-- seed: shared.cms_block
INSERT INTO shared.cms_block (id, tenant_id, page_slug, code, title, subtitle, content, image, link_url, extra, status, sort, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (720001, 'default', 'home', 'hero', '一套系统，交付每一个租户', '租户隔离、会员、内容、配置与运维一体化的 SaaS 底座。开箱即用，按套餐授权给每个租户。', '', '', '', '{"primaryAction":{"text":"免费试用","url":"/member"},"secondaryAction":{"text":"查看文档","url":"/docs"},"highlights":["数据库行级隔离","LDAP / SAML 企业登录","支持私有化部署"]}'::jsonb, 1, 2, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (720002, 'default', 'home', 'features', '平台核心能力', '从租户开通到日常运营，一个后台全部完成', '', '', '', '{"items":[{"icon":"layers","title":"多租户与套餐","description":"每个租户独立的数据边界，套餐决定可用功能。","points":["租户开通与到期提醒","套餐授权与订阅订单","租户备份与恢复"]},{"icon":"users","title":"统一会员体系","description":"前台会员按租户隔离，与后台账号相互独立。","points":["密码、短信、扫码与第三方登录","等级、分组、积分与签到","资金流水与会员通知"]},{"icon":"file-text","title":"官网与内容","description":"平台与每个租户都能维护自己的官网和文档。","points":["文章发布与官网模板","Markdown 文档中心","每个租户独立官网"]},{"icon":"sliders","title":"配置中心","description":"面向租户自有服务的多环境配置管理。","points":["按应用、环境与命名空间管理","版本化发布","客户端实时感知变更"]},{"icon":"cpu","title":"任务与 Agent","description":"独立部署的 Agent 主动连接平台领取任务。","points":["远程 Agent 安全接入","定时调度与失败重试","执行日志与告警"]},{"icon":"activity","title":"监控与告警","description":"请求、主机与告警集中查看，异常及时通知。","points":["服务监控与请求分析","告警规则与事件处理","操作审计与登录日志"]}]}'::jsonb, 1, 3, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (720003, 'default', 'home', 'showcase', '核心场景', '', '', '', '', '{"items":[{"kicker":"配置中心","title":"多环境配置，统一发布","description":"按应用、环境、集群和命名空间管理配置，客户端通过长轮询实时感知变更。","points":[{"title":"版本化发布","text":"每次发布都有记录，变更可追溯"},{"title":"实例可观测","text":"查看每个客户端当前加载的配置"}],"link":{"text":"了解配置中心","url":"/docs"}},{"kicker":"任务中心","title":"任务交给 Agent，结果尽在掌握","description":"独立部署的 Agent 主动连接平台领取任务，失败自动重试并触发告警。","points":[{"title":"证书双向认证","text":"每个 Agent 独立身份，按运行环境隔离"},{"title":"失败即告警","text":"邮件、飞书、钉钉、企业微信等多渠道通知"}],"link":{"text":"了解任务中心","url":"/docs"}}]}'::jsonb, 1, 4, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (720004, 'default', 'home', 'cta', '准备好交付你的第一个租户了吗？', '后台、官网与 API 由同一个服务提供，部署简单。', '', '', '', '{"primaryAction":{"text":"开始使用","url":"/member"},"secondaryAction":{"text":"阅读文档","url":"/docs"}}'::jsonb, 1, 7, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (720005, 'default', 'home', 'footer', '', '', '面向多租户业务的 SaaS 运营底座。', '', '', '{"columns":[{"title":"产品","links":[{"text":"首页","url":"/"},{"text":"会员中心","url":"/member"},{"text":"后台登录","url":"/admin/"}]},{"title":"资源","links":[{"text":"文档中心","url":"/docs"},{"text":"最新动态","url":"/news"}]}]}'::jsonb, 1, 8, NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.cms_page
INSERT INTO shared.cms_page (id, tenant_id, title, slug, status, seo_title, seo_keywords, seo_description, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (710001, 'default', '首页', 'home', 1, 'Vogo SaaS 平台', '', 'Vogo 是面向多租户业务的 SaaS 运营底座，提供租户、会员、官网内容、配置、任务与监控能力。', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.sys_cron
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, misfire_policy, concurrent, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (801, 'default', '租户到期检查', 'tenant', 'tenant_expire_check', '0 0 0 * * *', 1, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (802, 'default', '租户到期通知', 'tenant', 'tenant_expire_notify', '0 0 9 * * *', 1, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (803, 'default', '附件远端对象延迟删除', 'system', 'attachment_delete_queue', '0 */10 * * * *', 1, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (804, 'default', '监控宿主机采样', 'monitor', 'monitor_collect', '0 * * * * *', 1, FALSE, 1, 1, '全局保存一分钟宿主机和依赖健康样本', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (805, 'default', '系统告警评估', 'monitor', 'monitor_alert_evaluate', '5 * * * * *', 1, FALSE, 1, 2, '评估遥测与宿主机规则并推进告警生命周期', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (806, 'default', '异步导出任务处理', 'system', 'export_task_process', '*/5 * * * * *', 1, FALSE, 1, 3, '领取并处理待执行的租户导出任务', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (807, 'default', '运维历史数据清理', 'system', 'ops_retention_cleanup', '0 15 * * * *', 1, FALSE, 1, 4, '清理到期遥测、监控样本、终态队列、系统任务日志、离线实例、套餐同步记录、导出文件，以及超出保留数的配置发布记录和过期发布通知', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (808, 'default', '系统日志保留清理', 'system', 'cleanExpiredLogs', '0 30 2 * * *', 1, FALSE, 1, 5, '按租户配置分批清理后台、会员、短信日志与平台审计记录', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (809, 'default', '短信发送结果恢复', 'system', 'sms_send_recovery', '0 */5 * * * *', 1, FALSE, 1, 6, '将长时间未确认的发送中记录标记为未知，禁止自动重发', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (810, 'default', '租户归档到期清理', 'tenant', 'tenant_archive_purge', '0 0 3 * * *', 1, FALSE, 1, 7, '仅清理已成功归档且超过保留期的租户数据', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (811, 'default', '数据完整性巡检', 'system', 'orphan_integrity_scan', '0 0 4 * * *', 1, FALSE, 1, 8, '只读检查孤儿关系并记录失败日志，不自动删除数据', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (812, 'default', '附件存储迁移', 'system', 'storage_migration_process', '*/10 * * * * *', 1, FALSE, 1, 9, '继续正在进行的存储迁移，每次复制一批文件', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.tenant_member_level
INSERT INTO shared.tenant_member_level (id, tenant_id, name, code, points_min, discount, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (610001, 'default', '普通会员', 'normal', 0, '1.00', 1, 1, '', NULL, NULL, NULL, NOW(), NOW(), NULL);

-- 运行角色只读写业务数据；vogo_ddl 只能执行固定结构化 SECURITY DEFINER 函数。
REVOKE CREATE ON SCHEMA shared FROM vogo_app;
REVOKE ALL ON SCHEMA shared FROM vogo_ddl;
REVOKE ALL ON ALL TABLES IN SCHEMA shared FROM vogo_ddl;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA shared FROM vogo_ddl;
GRANT USAGE ON SCHEMA shared TO vogo_app;
GRANT USAGE, CREATE ON SCHEMA shared TO vogo_schema_owner;
-- NOLOGIN owner 用于 CREATE TABLE ... LIKE 和受控可视化建表；不授予业务写权限。
GRANT SELECT ON ALL TABLES IN SCHEMA shared TO vogo_schema_owner;
ALTER DEFAULT PRIVILEGES IN SCHEMA shared GRANT SELECT ON TABLES TO vogo_schema_owner;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA shared TO vogo_app;
GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA shared TO vogo_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA shared GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vogo_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA shared GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO vogo_app;

-- 新增按钮权限，不自动给普通角色/租户管理员赋权。
WITH resources(prefix, seed_code, label, base_id) AS (
  VALUES ('agent-manager:ca','agent-manager:configuration:list','证书颁发机构',823020530119990),
  ('agent-manager:certificate','agent-manager:configuration:list','节点证书',823714832369770),
  ('agent-manager:configuration','agent-manager:configuration:list','Agent 配置',823639548850840),
  ('agent-manager:enrollment','agent-manager:configuration:list','注册凭证',823461543645510),
  ('agent-manager:environment','agent-manager:environment:list','运行环境',823766648581750),
  ('agent-manager:node','agent-manager:node:list','Agent 节点',823063797477900),
  ('cms:article','cms:article:list','文章',823446019734880),
  ('cms:doc','cms:doc:list','文档',823514137649860),
  ('cms:doc-category','cms:doc:list','文档分类',823103640653210),
  ('config-center:app','config-center:app:list','配置应用',823059313252810),
  ('config-center:cluster','config-center:app:list','配置集群',823009808498730),
  ('config-center:environment','config-center:app:list','配置环境',823085232218700),
  ('config-center:item','config-center:item:list','配置项',823790175272820),
  ('config-center:link','config-center:item:list','共享命名空间关联',823578520295540),
  ('config-center:namespace','config-center:item:list','命名空间',823582427698090),
  ('dev:gen','dev:gen:list','代码生成配置',823562357059550),
  ('job-center:alert','job-center:alert:list','告警规则',823168729111610),
  ('job-center:alert-event','job-center:alert:list','告警投递历史',823044029758810),
  ('job-center:attempt','job-center:execution:list','执行尝试',823801535364270),
  ('job-center:dependency','job-center:job:list','任务依赖',823419730020390),
  ('job-center:execution','job-center:execution:list','执行历史',823604383333850),
  ('job-center:job','job-center:job:list','任务定义',823403761873750),
  ('job-center:log','job-center:execution:list','执行日志',823771895177980),
  ('job-center:shard','job-center:execution:list','执行分片',823661879791130),
  ('member:group','member:group:list','会员分组',0),
  ('member:level','member:level:list','会员等级',823617640819500),
  ('member:menu','member:menu:list','会员菜单',0),
  ('member:notice','member:notice:list','会员通知',823217274488290),
  ('member:tenant-member','member:tenant-member:list','会员',823387740185830),
  ('monitor:alert-incident','monitor:alert:list','监控告警事件',823032198612850),
  ('monitor:alert-rule','monitor:alert-rule:list','监控告警规则',823954532747080),
  ('sms:template','sms:template:list','短信模板',823685073537330),
  ('sms:variable','sms:variable:list','短信变量',823202286402800),
  ('system:attachment','system:attachment:list','附件',823912401680960),
  ('system:cron','system:cron:list','系统任务',823435326438540),
  ('system:dept','system:dept:list','部门',0),
  ('system:dict-data','system:dict-data:list','字典项',823664498762000),
  ('system:dict-type','system:dict-type:list','字典类型',823574159808070),
  ('system:menu','system:menu:list','后台菜单',0),
  ('system:notice','system:notice:list','系统通知',823861069263680),
  ('system:post','system:post:list','岗位',0),
  ('system:role','system:role:list','角色',0),
  ('system:user','system:user:list','用户',0),
  ('tenant','tenant:list','租户',823247741383190),
  ('tenant:contract','tenant:commerce:contract','合同',823989733288610),
  ('tenant:invoice','tenant:commerce:invoice','发票',823112097235010),
  ('tenant:order','tenant:commerce:list','订单',823444348268510),
  ('tenant:package','tenant:package:list','租户套餐',823408327768430),
  ('tenant:quota','tenant:list','租户配额',823722306006320),
  ('tenant:subscription','tenant:commerce:list','订阅',823909347133620)
), actions(action, title, ordinal) AS (
  VALUES ('list', '查询已删除', 1), ('restore', '恢复', 2), ('purge', '永久删除', 3)
)
INSERT INTO shared.admin_menu
  (id, tenant_id, pid, level, tree_path, name, title, type, auth_code, status, sort, created_at, updated_at)
SELECT CASE WHEN resources.base_id = 0 THEN 820000000000000 + original.id * 10 ELSE resources.base_id END + actions.ordinal,
       original.tenant_id, original.pid, original.level, original.tree_path,
       replace(resources.prefix, ':', '_') || '_deleted_' || actions.action, actions.title || resources.label, 3,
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
 id bigint PRIMARY KEY,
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
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE shared.admin_identity_source IS '后台企业身份源连接、同步策略及乐观配置版本';
COMMENT ON COLUMN shared.admin_identity_source.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_source ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_source FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='admin_identity_source' AND policyname='tenant_isolation_admin_identity_source') THEN
 CREATE POLICY tenant_isolation_admin_identity_source ON shared.admin_identity_source USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.admin_identity_source TO vogo_app;

CREATE TABLE shared.admin_external_identity (
 id bigint PRIMARY KEY,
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
UNIQUE(tenant_id,source_id,external_id)
);
COMMENT ON TABLE shared.admin_external_identity IS '后台账号的稳定企业身份绑定；撤销记录防止自动重建';
COMMENT ON COLUMN shared.admin_external_identity.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_external_identity ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_external_identity FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='admin_external_identity' AND policyname='tenant_isolation_admin_external_identity') THEN
 CREATE POLICY tenant_isolation_admin_external_identity ON shared.admin_external_identity USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.admin_external_identity TO vogo_app;

CREATE TABLE shared.admin_identity_org_unit (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
external_id varchar(512) NOT NULL,
external_name varchar(128) NOT NULL DEFAULT '',
parent_external_id varchar(512) NOT NULL DEFAULT '',
dept_id bigint NOT NULL,
status varchar(16) NOT NULL DEFAULT 'active' CHECK(status IN ('active','disabled','missing','revoked','unresolved')),
updated_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,source_id,external_id)
);
COMMENT ON TABLE shared.admin_identity_org_unit IS '企业组织单位与本地部门的稳定映射';
COMMENT ON COLUMN shared.admin_identity_org_unit.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_org_unit ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_org_unit FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='admin_identity_org_unit' AND policyname='tenant_isolation_admin_identity_org_unit') THEN
 CREATE POLICY tenant_isolation_admin_identity_org_unit ON shared.admin_identity_org_unit USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.admin_identity_org_unit TO vogo_app;

CREATE TABLE shared.admin_identity_mapping (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
external_group varchar(512) NOT NULL,
role_id bigint NOT NULL,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,source_id,external_group,role_id)
);
COMMENT ON TABLE shared.admin_identity_mapping IS '企业准入组到本地非内置角色的显式映射';
COMMENT ON COLUMN shared.admin_identity_mapping.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_mapping ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_mapping FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='admin_identity_mapping' AND policyname='tenant_isolation_admin_identity_mapping') THEN
 CREATE POLICY tenant_isolation_admin_identity_mapping ON shared.admin_identity_mapping USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.admin_identity_mapping TO vogo_app;

CREATE TABLE shared.admin_identity_role_grant (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
identity_id bigint NOT NULL,
mapping_id bigint NOT NULL,
user_id bigint NOT NULL,
role_id bigint NOT NULL,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,identity_id,mapping_id)
);
COMMENT ON TABLE shared.admin_identity_role_grant IS '企业目录派生角色授权，与手工角色授权分开保存';
COMMENT ON COLUMN shared.admin_identity_role_grant.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_role_grant ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_role_grant FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='admin_identity_role_grant' AND policyname='tenant_isolation_admin_identity_role_grant') THEN
 CREATE POLICY tenant_isolation_admin_identity_role_grant ON shared.admin_identity_role_grant USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.admin_identity_role_grant TO vogo_app;

CREATE TABLE shared.admin_identity_sync_run (
 id bigint PRIMARY KEY,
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
created_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz
);
COMMENT ON TABLE shared.admin_identity_sync_run IS '组织同步租约、预览和执行汇总；终态保留 30 天';
COMMENT ON COLUMN shared.admin_identity_sync_run.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_sync_run ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_sync_run FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='admin_identity_sync_run' AND policyname='tenant_isolation_admin_identity_sync_run') THEN
 CREATE POLICY tenant_isolation_admin_identity_sync_run ON shared.admin_identity_sync_run USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.admin_identity_sync_run TO vogo_app;

CREATE TABLE shared.admin_identity_sync_item (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 run_id bigint NOT NULL,
object_type varchar(16) NOT NULL CHECK(object_type IN ('user','department')),
external_id varchar(512) NOT NULL,
name varchar(128) NOT NULL DEFAULT '',
action varchar(16) NOT NULL CHECK(action IN ('create','update','revoke','conflict','skip')),
reason varchar(256) NOT NULL DEFAULT '',
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,run_id,object_type,external_id)
);
COMMENT ON TABLE shared.admin_identity_sync_item IS '组织同步逐项变更及冲突，随批次清理';
COMMENT ON COLUMN shared.admin_identity_sync_item.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_sync_item ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_sync_item FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='admin_identity_sync_item' AND policyname='tenant_isolation_admin_identity_sync_item') THEN
 CREATE POLICY tenant_isolation_admin_identity_sync_item ON shared.admin_identity_sync_item USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.admin_identity_sync_item TO vogo_app;

CREATE TABLE shared.admin_identity_ticket (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
source_version bigint NOT NULL,
state_hash varchar(64) NOT NULL,
browser_hash varchar(64) NOT NULL,
payload jsonb NOT NULL DEFAULT '{}'::jsonb CHECK(jsonb_typeof(payload)='object'),
expires_at timestamptz NOT NULL,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,state_hash)
);
COMMENT ON TABLE shared.admin_identity_ticket IS '五分钟有效的浏览器绑定登录票据；state 仅摘要，SAML 验证结果加密，消费即删除';
COMMENT ON COLUMN shared.admin_identity_ticket.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE shared.admin_identity_ticket ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_identity_ticket FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='admin_identity_ticket' AND policyname='tenant_isolation_admin_identity_ticket') THEN
 CREATE POLICY tenant_isolation_admin_identity_ticket ON shared.admin_identity_ticket USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.admin_identity_ticket TO vogo_app;

CREATE UNIQUE INDEX IF NOT EXISTS uk_identity_active_binding ON shared.admin_external_identity(tenant_id,user_id) WHERE user_id IS NOT NULL AND status <> 'revoked';
CREATE INDEX IF NOT EXISTS idx_identity_freshness ON shared.admin_external_identity(tenant_id,source_id,status,valid_until);
CREATE INDEX IF NOT EXISTS idx_identity_grants_user ON shared.admin_identity_role_grant(tenant_id,user_id,role_id);
CREATE INDEX IF NOT EXISTS idx_identity_run_status ON shared.admin_identity_sync_run(tenant_id,status,created_at,id);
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
COMMENT ON COLUMN shared.admin_identity_ticket.source_id IS '同租户 admin_identity_source.id；随未同步过账号和部门的身份源一起删除';
COMMENT ON COLUMN shared.admin_identity_ticket.source_version IS '本次身份验证或同步绑定的来源配置版本';
COMMENT ON COLUMN shared.admin_identity_ticket.state_hash IS 'OAuth/OIDC state 或 SAML RelayState 的 SHA-256 摘要';
COMMENT ON COLUMN shared.admin_identity_ticket.browser_hash IS 'HttpOnly 浏览器 nonce 的 SHA-256 摘要';
COMMENT ON COLUMN shared.admin_identity_ticket.expires_at IS '浏览器登录请求截止时间，五分钟后失效';
COMMENT ON COLUMN shared.admin_identity_ticket.created_at IS '创建时间';
COMMENT ON COLUMN shared.admin_identity_ticket.payload IS 'SAML 已验证身份的加密临时快照；租户和票据 ID 绑定，OAuth/OIDC 留空，随票据消费或过期删除';



-- BEGIN MEMBER AUTHENTICATION
-- Member authentication: current tenant schema.
COMMENT ON COLUMN shared.tenant_member.local_login_enabled IS '仅允许已设置本地密码的会员通过密码登录；第三方与短信新会员默认关闭';

CREATE TABLE shared.tenant_member_oauth_provider (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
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
CHECK(mode<>'platform' OR platform_app_id>0)
);
COMMENT ON TABLE shared.tenant_member_oauth_provider IS '租户会员第三方配置；平台应用为强关联，自有凭据按租户与记录加密';

COMMENT ON COLUMN shared.tenant_member_oauth_provider.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_oauth_provider ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_oauth_provider FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='tenant_member_oauth_provider' AND policyname='tenant_isolation_tenant_member_oauth_provider') THEN
CREATE POLICY tenant_isolation_tenant_member_oauth_provider ON shared.tenant_member_oauth_provider USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON shared.tenant_member_oauth_provider TO vogo_app;

CREATE TABLE shared.tenant_member_identity (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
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
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE shared.tenant_member_identity IS '外部身份到本租户会员的强关系；封禁与删除保留拒绝复用标记';

COMMENT ON COLUMN shared.tenant_member_identity.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_identity ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_identity FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='tenant_member_identity' AND policyname='tenant_isolation_tenant_member_identity') THEN
CREATE POLICY tenant_isolation_tenant_member_identity ON shared.tenant_member_identity USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON shared.tenant_member_identity TO vogo_app;

CREATE TABLE shared.tenant_member_oauth_flow (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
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
UNIQUE(tenant_id,state_hash), UNIQUE(tenant_id,entry_hash)
);
COMMENT ON TABLE shared.tenant_member_oauth_flow IS '短期会员授权状态机；浏览器证明与应用版本绑定；结果及私有状态加密';

COMMENT ON COLUMN shared.tenant_member_oauth_flow.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_oauth_flow ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_oauth_flow FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='tenant_member_oauth_flow' AND policyname='tenant_isolation_tenant_member_oauth_flow') THEN
CREATE POLICY tenant_isolation_tenant_member_oauth_flow ON shared.tenant_member_oauth_flow USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON shared.tenant_member_oauth_flow TO vogo_app;

CREATE TABLE shared.tenant_member_identity_event (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
member_id bigint NOT NULL DEFAULT 0, identity_id bigint NOT NULL DEFAULT 0,
provider varchar(24) NOT NULL DEFAULT '', action varchar(40) NOT NULL, result_code varchar(64) NOT NULL DEFAULT '',
trace_id varchar(128) NOT NULL DEFAULT '', event_at timestamptz, created_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON COLUMN shared.tenant_member_identity_event.event_at IS '经供应商签名验证的事件时间；撤销时间水位使用，普通审计允许为空';
COMMENT ON TABLE shared.tenant_member_identity_event IS '会员认证审计历史快照；身份和会员允许后续失联，禁止凭据与完整号码';

COMMENT ON COLUMN shared.tenant_member_identity_event.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_identity_event ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_identity_event FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='tenant_member_identity_event' AND policyname='tenant_isolation_tenant_member_identity_event') THEN
CREATE POLICY tenant_isolation_tenant_member_identity_event ON shared.tenant_member_identity_event USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON shared.tenant_member_identity_event TO vogo_app;

CREATE TABLE shared.tenant_member_oauth_revoke_task (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
identity_id bigint NOT NULL DEFAULT 0, grant_id bigint NOT NULL DEFAULT 0,
provider_id bigint NOT NULL, generation bigint NOT NULL DEFAULT 1,
idempotency_key varchar(128) NOT NULL,
status varchar(16) NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','running','done','failed')),
credential_cipher text NOT NULL, attempts integer NOT NULL DEFAULT 0 CHECK(attempts>=0),
next_attempt_at timestamptz NOT NULL DEFAULT now(), lease_until timestamptz,
last_error_code varchar(64) NOT NULL DEFAULT '',
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,idempotency_key)
);
COMMENT ON TABLE shared.tenant_member_oauth_revoke_task IS '上游撤销队列；本地解绑先提交；共享授权强关联以世代协调';

COMMENT ON COLUMN shared.tenant_member_oauth_revoke_task.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_oauth_revoke_task ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_oauth_revoke_task FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='tenant_member_oauth_revoke_task' AND policyname='tenant_isolation_tenant_member_oauth_revoke_task') THEN
CREATE POLICY tenant_isolation_tenant_member_oauth_revoke_task ON shared.tenant_member_oauth_revoke_task USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON shared.tenant_member_oauth_revoke_task TO vogo_app;

CREATE TABLE shared.tenant_member_qr_session (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
provider_id bigint NOT NULL, config_version bigint NOT NULL,
scan_ticket_hash varchar(64) NOT NULL, poll_proof_hash varchar(64) NOT NULL, completion_challenge varchar(64) NOT NULL,
approved_flow_id bigint NOT NULL DEFAULT 0,
origin varchar(512) NOT NULL, device_hint varchar(200) NOT NULL DEFAULT '', display_code varchar(8) NOT NULL,
status varchar(16) NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','completed','cancelled','expired','registering')),
expires_at timestamptz NOT NULL, consumed_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,scan_ticket_hash)
);
COMMENT ON TABLE shared.tenant_member_qr_session IS '电脑扫码父会话；手机独立授权，只允许批准一次，目标电脑一次性消费';

COMMENT ON COLUMN shared.tenant_member_qr_session.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_qr_session ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_qr_session FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='tenant_member_qr_session' AND policyname='tenant_isolation_tenant_member_qr_session') THEN
CREATE POLICY tenant_isolation_tenant_member_qr_session ON shared.tenant_member_qr_session USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON shared.tenant_member_qr_session TO vogo_app;

CREATE TABLE shared.tenant_member_phone_identity (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
member_id bigint NOT NULL, phone_cipher text NOT NULL, phone_hash varchar(64) NOT NULL,
hash_key_version varchar(64) NOT NULL, phone_masked varchar(32) NOT NULL,
status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN ('active','unlinked','blocked','member_deleted')),
verified_at timestamptz NOT NULL, security_version bigint NOT NULL DEFAULT 1 CHECK(security_version>0),
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE shared.tenant_member_phone_identity IS '已验证登录手机号强关联；联系资料修改不能改变本表';

COMMENT ON COLUMN shared.tenant_member_phone_identity.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_phone_identity ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_phone_identity FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='tenant_member_phone_identity' AND policyname='tenant_isolation_tenant_member_phone_identity') THEN
CREATE POLICY tenant_isolation_tenant_member_phone_identity ON shared.tenant_member_phone_identity USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON shared.tenant_member_phone_identity TO vogo_app;

CREATE TABLE shared.tenant_member_sms_config (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL UNIQUE,
enabled boolean NOT NULL DEFAULT false, allow_registration boolean NOT NULL DEFAULT false,
template_id bigint NOT NULL DEFAULT 0,
config_version bigint NOT NULL DEFAULT 1 CHECK(config_version>0), security_version bigint NOT NULL DEFAULT 1 CHECK(security_version>0),
allowed_prefixes jsonb NOT NULL DEFAULT '["+86"]' CHECK(jsonb_typeof(allowed_prefixes)='array'),
hour_limit integer NOT NULL DEFAULT 5 CHECK(hour_limit BETWEEN 1 AND 20),
day_limit integer NOT NULL DEFAULT 10 CHECK(day_limit BETWEEN 1 AND 100),
tenant_day_limit integer NOT NULL DEFAULT 1000 CHECK(tenant_day_limit BETWEEN 1 AND 100000),
code_expire_minutes integer NOT NULL DEFAULT 5 CHECK(code_expire_minutes BETWEEN 1 AND 30),
max_attempts integer NOT NULL DEFAULT 5 CHECK(max_attempts BETWEEN 1 AND 10),
resend_interval_seconds integer NOT NULL DEFAULT 60 CHECK(resend_interval_seconds BETWEEN 30 AND 300),
updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE shared.tenant_member_sms_config IS '租户会员短信认证配置；模板和通知通道为启用时校验的强引用';
COMMENT ON COLUMN shared.tenant_member_sms_config.code_expire_minutes IS '验证码有效期（分钟）；签发时写入过期时间，修改配置使旧版本验证码失效';
COMMENT ON COLUMN shared.tenant_member_sms_config.max_attempts IS '单条验证码最多错误验证次数；配置版本必须一致';
COMMENT ON COLUMN shared.tenant_member_sms_config.resend_interval_seconds IS '同一租户同一手机号两次发送的最短间隔（秒）';

COMMENT ON COLUMN shared.tenant_member_sms_config.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_sms_config ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_sms_config FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='tenant_member_sms_config' AND policyname='tenant_isolation_tenant_member_sms_config') THEN
CREATE POLICY tenant_isolation_tenant_member_sms_config ON shared.tenant_member_sms_config USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON shared.tenant_member_sms_config TO vogo_app;

CREATE TABLE shared.tenant_member_sms_challenge (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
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
UNIQUE(tenant_id,request_id)
);
COMMENT ON TABLE shared.tenant_member_sms_challenge IS '一次性验证码挑战；MAC 不可枚举，错误计数必须提交，明文码永不保存';

COMMENT ON COLUMN shared.tenant_member_sms_challenge.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_sms_challenge ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_sms_challenge FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='tenant_member_sms_challenge' AND policyname='tenant_isolation_tenant_member_sms_challenge') THEN
CREATE POLICY tenant_isolation_tenant_member_sms_challenge ON shared.tenant_member_sms_challenge USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON shared.tenant_member_sms_challenge TO vogo_app;

CREATE TABLE shared.tenant_member_sms_budget (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
bucket_kind varchar(24) NOT NULL, bucket_key_hash varchar(64) NOT NULL,
window_start timestamptz NOT NULL,
reserved_count bigint NOT NULL DEFAULT 0 CHECK(reserved_count>=0),
generation bigint NOT NULL DEFAULT 0 CHECK(generation>=0), last_sent_at timestamptz,
expires_at timestamptz NOT NULL,
UNIQUE(tenant_id,bucket_kind,bucket_key_hash,window_start)
);
COMMENT ON TABLE shared.tenant_member_sms_budget IS '持久化短信额度与号码发送代次互斥；失败或未知发送不自动返还费用预算';

COMMENT ON COLUMN shared.tenant_member_sms_budget.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_sms_budget ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_sms_budget FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='tenant_member_sms_budget' AND policyname='tenant_isolation_tenant_member_sms_budget') THEN
CREATE POLICY tenant_isolation_tenant_member_sms_budget ON shared.tenant_member_sms_budget USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON shared.tenant_member_sms_budget TO vogo_app;

CREATE TABLE shared.tenant_member_operation_grant (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
member_id bigint NOT NULL, session_version bigint NOT NULL, session_hash varchar(64) NOT NULL,
proof_hash varchar(64) NOT NULL, action varchar(32) NOT NULL, source_kind varchar(16) NOT NULL,
source_id bigint NOT NULL DEFAULT 0, target_hash varchar(64) NOT NULL DEFAULT '',
expires_at timestamptz NOT NULL, consumed_at timestamptz,
UNIQUE(tenant_id,proof_hash)
);
COMMENT ON TABLE shared.tenant_member_operation_grant IS '一次性凭据变更许可；绑定当前会员和会话，验证入口仅可用于指定操作';

COMMENT ON COLUMN shared.tenant_member_operation_grant.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE shared.tenant_member_operation_grant ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.tenant_member_operation_grant FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='tenant_member_operation_grant' AND policyname='tenant_isolation_tenant_member_operation_grant') THEN
CREATE POLICY tenant_isolation_tenant_member_operation_grant ON shared.tenant_member_operation_grant USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON shared.tenant_member_operation_grant TO vogo_app;
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_oauth_primary ON shared.tenant_member_oauth_provider(tenant_id,provider) WHERE is_primary;
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_identity_subject ON shared.tenant_member_identity(tenant_id,provider,identity_namespace,subject) WHERE status<>'unlinked';
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_identity_account ON shared.tenant_member_identity(tenant_id,member_id,provider,identity_namespace) WHERE status='active';
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_phone_subject ON shared.tenant_member_phone_identity(tenant_id,phone_hash) WHERE status<>'unlinked';
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_phone_account ON shared.tenant_member_phone_identity(tenant_id,member_id) WHERE status='active';
CREATE INDEX IF NOT EXISTS idx_tenant_member_oauth_flow_expiry ON shared.tenant_member_oauth_flow(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_qr_session_expiry ON shared.tenant_member_qr_session(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_sms_challenge_expiry ON shared.tenant_member_sms_challenge(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_sms_budget_expiry ON shared.tenant_member_sms_budget(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_operation_grant_expiry ON shared.tenant_member_operation_grant(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_member_identity_events_retention ON shared.tenant_member_identity_event(tenant_id,created_at,id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_member_identity_event_watermark ON shared.tenant_member_identity_event(tenant_id,provider,action,result_code) WHERE identity_id=0 AND action IN ('consent_watermark','deleted_watermark');
CREATE INDEX IF NOT EXISTS idx_member_identity_event_receipt ON shared.tenant_member_identity_event(tenant_id,identity_id,result_code) WHERE action='upstream_event';
CREATE INDEX IF NOT EXISTS idx_member_revoke_schedule ON shared.tenant_member_oauth_revoke_task(tenant_id,status,next_attempt_at,id);
CREATE INDEX IF NOT EXISTS idx_member_sms_phone_generation ON shared.tenant_member_sms_challenge(tenant_id,phone_hash,purpose,generation DESC);
CREATE INDEX IF NOT EXISTS idx_member_identity_provider ON shared.tenant_member_identity(tenant_id,last_provider_id,status,id);
-- END MEMBER AUTHENTICATION

-- Member authentication menus: only the default tenant template is granted here.
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort,created_at,updated_at) VALUES
(2300,'default',600,2,'0/600/','MemberAuth','登陆配置','/member/auth','#/views/member/auth/index.vue','lucide:shield-check',2,'',1,10,NOW(),NOW()),
(2301,'default',600,2,'0/600/','PlatformMemberOAuthApps','登陆应用','/member/platform-apps','#/views/member/auth/index.vue','lucide:shield-check',2,'platform:member-oauth-app:list',1,11,NOW(),NOW()),
(23010,'default',2300,3,'0/600/2300/','MemberAuthPermission0','查看会员登录配置','','','lucide:shield-check',3,'member:oauth-provider:list',1,0,NOW(),NOW()),
(23011,'default',2300,3,'0/600/2300/','MemberAuthPermission1','管理会员登录配置','','','lucide:shield-check',3,'member:oauth-provider:manage',1,1,NOW(),NOW()),
(23012,'default',2300,3,'0/600/2300/','MemberAuthPermission2','切换会员登录应用','','','lucide:shield-check',3,'member:oauth-provider:switch',1,2,NOW(),NOW()),
(23013,'default',2300,3,'0/600/2300/','MemberAuthPermission3','查看短信登录配置','','','lucide:shield-check',3,'member:sms-login:view',1,3,NOW(),NOW()),
(23014,'default',2300,3,'0/600/2300/','MemberAuthPermission4','管理短信登录配置','','','lucide:shield-check',3,'member:sms-login:manage',1,4,NOW(),NOW()),
(23015,'default',2300,3,'0/600/2300/','MemberAuthPermission5','启停短信登录','','','lucide:shield-check',3,'member:sms-login:status',1,5,NOW(),NOW()),
(23016,'default',2301,3,'0/600/2301/','MemberAuthPermission6','查看公共登录应用','','','lucide:shield-check',3,'platform:member-oauth-app:list',1,6,NOW(),NOW()),
(23017,'default',2301,3,'0/600/2301/','MemberAuthPermission7','管理公共登录应用','','','lucide:shield-check',3,'platform:member-oauth-app:manage',1,7,NOW(),NOW()),
(23018,'default',2301,3,'0/600/2301/','MemberAuthPermission8','启停公共登录应用','','','lucide:shield-check',3,'platform:member-oauth-app:disable',1,8,NOW(),NOW()),
(23019,'default',2301,3,'0/600/2301/','MemberAuthPermission9','授权租户使用公共应用','','','lucide:shield-check',3,'platform:member-oauth-app:grant',1,9,NOW(),NOW())
;
INSERT INTO shared.admin_role_menu(id,tenant_id,role_id,menu_id,created_at) SELECT 23000000+m.id,'default',r.id,m.id,NOW() FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (2300,2301,23010,23011,23012,23013,23014,23015,23016,23017,23018,23019) AND NOT EXISTS(SELECT 1 FROM shared.admin_role_menu rm WHERE rm.tenant_id='default' AND rm.role_id=r.id AND rm.menu_id=m.id AND rm.deleted_at IS NULL) ;

-- BEGIN OPEN API MANAGEMENT
-- APIs remain closed until explicitly registered and enabled in the admin UI.
CREATE TABLE shared.open_api_group (
    id bigint PRIMARY KEY,
    tenant_id varchar(64) NOT NULL,
    code varchar(64) NOT NULL CHECK (code ~ '^[a-z][a-z0-9_-]*$'),
    name varchar(100) NOT NULL,
    name_en varchar(150) NOT NULL DEFAULT '',
    status smallint NOT NULL DEFAULT 1 CHECK (status IN (1,2)),
    sort integer NOT NULL DEFAULT 0,
    remark varchar(500) NOT NULL DEFAULT '',
    created_by bigint NOT NULL DEFAULT 0,
    updated_by bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (tenant_id, code)
);
CREATE TABLE shared.open_api_registration (
    id bigint PRIMARY KEY,
    tenant_id varchar(64) NOT NULL,
    code varchar(128) NOT NULL,
    group_id bigint NOT NULL CHECK (group_id > 0),
    name varchar(100) NOT NULL,
    name_en varchar(150) NOT NULL DEFAULT '',
    status smallint NOT NULL DEFAULT 2 CHECK (status IN (1,2)),
    auth_mode varchar(16) NOT NULL DEFAULT 'token' CHECK (auth_mode IN ('token','public')),
    public_key varchar(64) NOT NULL,
    config_app_id bigint NOT NULL DEFAULT 0 CHECK (config_app_id >= 0),
    config_environment_id bigint NOT NULL DEFAULT 0 CHECK (config_environment_id >= 0),
    namespace_scopes jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(namespace_scopes) = 'array'),
    job_id bigint NOT NULL DEFAULT 0 CHECK (job_id >= 0),
    remark varchar(500) NOT NULL DEFAULT '',
    created_by bigint NOT NULL DEFAULT 0,
    updated_by bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (tenant_id, code),
    UNIQUE (tenant_id, public_key)
);
CREATE INDEX idx_open_api_registration_group ON shared.open_api_registration (tenant_id, group_id);
CREATE TABLE shared.open_api_token (
    id bigint PRIMARY KEY,
    tenant_id varchar(64) NOT NULL,
    name varchar(100) NOT NULL,
    token_key varchar(64) NOT NULL,
    secret_hash varchar(64) NOT NULL,
    role_id bigint NOT NULL CHECK (role_id > 0),
    status smallint NOT NULL DEFAULT 1 CHECK (status IN (1,2)),
    expires_at timestamptz,
    last_used_at timestamptz,
    config_app_id bigint NOT NULL DEFAULT 0 CHECK (config_app_id >= 0),
    config_environment_id bigint NOT NULL DEFAULT 0 CHECK (config_environment_id >= 0),
    namespace_scopes jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(namespace_scopes) = 'array'),
    job_id bigint NOT NULL DEFAULT 0 CHECK (job_id >= 0),
    remark varchar(500) NOT NULL DEFAULT '',
    created_by bigint NOT NULL DEFAULT 0,
    updated_by bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (tenant_id, token_key)
);
CREATE INDEX idx_open_api_token_list ON shared.open_api_token (tenant_id, created_at DESC, id DESC);
CREATE INDEX idx_open_api_token_role ON shared.open_api_token (tenant_id, role_id);
COMMENT ON TABLE shared.open_api_group IS '开放 API 业务分组；仍被注册接口引用时禁止删除';
COMMENT ON TABLE shared.open_api_registration IS '本租户开放接口发布记录；未注册或停用时默认拒绝调用';
COMMENT ON TABLE shared.open_api_token IS '统一 API Token；明文仅签发时展示，停用和轮换实时生效';
COMMENT ON COLUMN shared.open_api_registration.group_id IS '同租户分组强关系，事务内校验并锁定分组；禁止删除仍有接口的分组';
COMMENT ON COLUMN shared.open_api_token.role_id IS '同租户可撤销权限引用；角色失效或失联立即拒绝调用';
COMMENT ON COLUMN shared.open_api_token.secret_hash IS '高熵随机 Token 的 SHA-256 摘要，禁止向接口返回';
COMMENT ON COLUMN shared.open_api_registration.public_key IS '公开地址选择器，不是凭证；仅公开并启用时允许使用';
ALTER TABLE shared.open_api_group ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.open_api_group FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_open_api_group ON shared.open_api_group
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
COMMENT ON COLUMN shared.open_api_group.created_by IS '操作人弱引用；允许系统值 0 或人员删除后失联';
COMMENT ON COLUMN shared.open_api_group.updated_by IS '最后操作人弱引用；允许系统值 0 或人员删除后失联';
GRANT SELECT, INSERT, UPDATE, DELETE ON shared.open_api_group TO vogo_app;
ALTER TABLE shared.open_api_registration ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.open_api_registration FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_open_api_registration ON shared.open_api_registration
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
COMMENT ON COLUMN shared.open_api_registration.created_by IS '操作人弱引用；允许系统值 0 或人员删除后失联';
COMMENT ON COLUMN shared.open_api_registration.updated_by IS '最后操作人弱引用；允许系统值 0 或人员删除后失联';
GRANT SELECT, INSERT, UPDATE, DELETE ON shared.open_api_registration TO vogo_app;
ALTER TABLE shared.open_api_token ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.open_api_token FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_open_api_token ON shared.open_api_token
    USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true));
COMMENT ON COLUMN shared.open_api_token.created_by IS '操作人弱引用；允许系统值 0 或人员删除后失联';
COMMENT ON COLUMN shared.open_api_token.updated_by IS '最后操作人弱引用；允许系统值 0 或人员删除后失联';
GRANT SELECT, INSERT, UPDATE, DELETE ON shared.open_api_token TO vogo_app;
COMMENT ON COLUMN shared.open_api_registration.config_app_id IS '同租户配置应用权限引用；0 表示未配置，失效或失联拒绝访问';
COMMENT ON COLUMN shared.open_api_registration.config_environment_id IS '同租户配置环境权限引用，必须属于配置应用；失效或失联拒绝访问';
COMMENT ON COLUMN shared.open_api_registration.namespace_scopes IS '配置命名空间访问策略白名单；公开模式必须显式列出名称，不允许通配';
COMMENT ON COLUMN shared.open_api_registration.job_id IS '同租户任务权限引用；0 表示未配置，失效或失联拒绝执行';
COMMENT ON COLUMN shared.open_api_token.config_app_id IS '同租户配置应用权限引用；0 表示未配置，失效或失联拒绝访问';
COMMENT ON COLUMN shared.open_api_token.config_environment_id IS '同租户配置环境权限引用，必须属于配置应用；失效或失联拒绝访问';
COMMENT ON COLUMN shared.open_api_token.namespace_scopes IS '配置命名空间访问策略白名单；公开模式必须显式列出名称，不允许通配';
COMMENT ON COLUMN shared.open_api_token.job_id IS '同租户任务权限引用；0 表示未配置，失效或失联拒绝执行';
INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(1800,'default',0,1,'0/','APIManagement','API 管理','/api-management','','lucide:plug-zap',1,'',1,10),
(1801,'default',1800,2,'0/1800/','APIRegistry','接口注册','/api-management/apis','#/views/api-management/index.vue','lucide:code-xml',2,'open-api:api:list',1,1),
(1802,'default',1800,2,'0/1800/','APIGroups','API 分组','/api-management/groups','#/views/api-management/index.vue','lucide:folders',2,'open-api:group:list',1,2),
(1803,'default',1800,2,'0/1800/','APITokens','API Token','/api-management/tokens','#/views/api-management/index.vue','lucide:key-round',2,'open-api:token:list',1,3),
(18011,'default',1801,3,'0/1800/1801/','APIManage','管理接口','','','',3,'open-api:api:manage',1,1),
(18012,'default',1801,3,'0/1800/1801/','APIPublish','发布公开接口','','','',3,'open-api:api:publish',1,2),
(18021,'default',1802,3,'0/1800/1802/','APIGroupManage','管理 API 分组','','','',3,'open-api:group:manage',1,1),
(18031,'default',1803,3,'0/1800/1803/','APITokenManage','管理 API Token','','','',3,'open-api:token:manage',1,1);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at)
SELECT 1800000+m.id, 'default', r.id, m.id, CURRENT_TIMESTAMP FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (1800,1801,1802,1803,18011,18012,18021,18031);
-- END OPEN API MANAGEMENT

INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) VALUES (18010,'default',1801,3,'0/1800/1801/','APIList','查询接口',3,'open-api:api:list',1,0);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1818010,'default',id,18010,CURRENT_TIMESTAMP FROM shared.admin_role WHERE tenant_id='default' AND code='superadmin' AND deleted_at IS NULL;

INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) VALUES (18020,'default',1802,3,'0/1800/1802/','APIGroupList','查询 API 分组',3,'open-api:group:list',1,0);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1818020,'default',id,18020,CURRENT_TIMESTAMP FROM shared.admin_role WHERE tenant_id='default' AND code='superadmin' AND deleted_at IS NULL;

INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) VALUES (18030,'default',1803,3,'0/1800/1803/','APITokenList','查询 API Token',3,'open-api:token:list',1,0);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1818030,'default',id,18030,CURRENT_TIMESTAMP FROM shared.admin_role WHERE tenant_id='default' AND code='superadmin' AND deleted_at IS NULL;

-- BEGIN NOTIFICATION CENTER
COMMENT ON COLUMN shared.admin_notice.source_kind IS '通知来源分类：公告、系统提醒或任务告警';
COMMENT ON COLUMN shared.admin_notice.source_key IS '系统事件幂等标识，弱引用；允许源事件清理后失联';
COMMENT ON COLUMN shared.admin_notice.delivery_settings IS '首次发布的渠道与短信模板变量配置；发布后修改不重复投递';
CREATE UNIQUE INDEX admin_notice_source_once_idx ON shared.admin_notice(tenant_id,source_kind,source_key) WHERE source_key<>'';
CREATE INDEX admin_notice_inbox_category_idx ON shared.admin_notice(tenant_id,source_kind,published_at DESC,id DESC) WHERE deleted_at IS NULL AND status=1;
CREATE TABLE shared.notification_channel (
    id bigint NOT NULL PRIMARY KEY,
    tenant_id character varying(32) NOT NULL,
    channel character varying(16) NOT NULL CHECK (channel IN ('email','sms','telegram','lark','wecom','dingtalk','webhook')),
    status smallint DEFAULT 2 NOT NULL CHECK (status IN (1,2)),
    settings jsonb NOT NULL CHECK (jsonb_typeof(settings)='object'),
    created_by bigint,
    updated_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT notification_channel_tenant_kind_key UNIQUE (tenant_id,channel)
);
CREATE TABLE shared.notification_delivery (
    id bigint NOT NULL PRIMARY KEY,
    tenant_id character varying(32) NOT NULL,
    notice_id bigint NOT NULL,
    user_id bigint NOT NULL,
    title character varying(128) NOT NULL,
    user_name character varying(100) DEFAULT '' NOT NULL,
    channel character varying(16) NOT NULL CHECK (channel IN ('email','sms','telegram','lark','wecom','dingtalk','webhook')),
    receiver_masked character varying(200) DEFAULT '' NOT NULL,
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload)='object'),
    status character varying(16) DEFAULT 'queued' NOT NULL CHECK (status IN ('queued','sending','sent','failed','unknown','cancelled')),
    attempts integer DEFAULT 0 NOT NULL CHECK (attempts>=0),
    lease_until timestamp with time zone,
    sent_at timestamp with time zone,
    error character varying(200) DEFAULT '' NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT notification_delivery_once_key UNIQUE (tenant_id,notice_id,user_id,channel)
);
CREATE INDEX notification_delivery_claim_idx ON shared.notification_delivery(tenant_id,status,id);
CREATE INDEX notification_delivery_retention_idx ON shared.notification_delivery(tenant_id,created_at,id) WHERE status IN ('sent','failed','unknown','cancelled');
CREATE INDEX notification_delivery_lease_idx ON shared.notification_delivery(tenant_id,lease_until,id) WHERE status='sending';
COMMENT ON TABLE shared.notification_channel IS '租户通知渠道配置，配置整体加密；通过专用功能权限管理';
COMMENT ON TABLE shared.notification_delivery IS '通知外部投递历史及持久化队列；终态默认保留90天，按租户分批清理';
COMMENT ON COLUMN shared.notification_channel.settings IS '加密的SMTP、短信、机器人或Webhook配置；密钥和完整网关URL不回显';
COMMENT ON COLUMN shared.notification_delivery.notice_id IS '消息历史快照引用，可失联；发送前校验消息有效，删除消息取消排队';
COMMENT ON COLUMN shared.notification_delivery.user_id IS '历史收件用户；共享机器人目标使用0，每条通知每个共享渠道只发送一次';
COMMENT ON COLUMN shared.notification_delivery.payload IS '加密的接收地址、内容和短信模板变量快照；模板为可失联引用，发送时重新校验';
COMMENT ON COLUMN shared.notification_delivery.receiver_masked IS '收件地址脱敏快照，真实地址仅存于加密载荷';
COMMENT ON COLUMN shared.notification_delivery.status IS 'queued排队，sending发送中，sent已交供应商，failed明确失败，unknown结果待确认，cancelled取消';
ALTER TABLE shared.notification_channel ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.notification_channel FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_notification_channel ON shared.notification_channel USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.notification_channel TO vogo_app;
COMMENT ON COLUMN shared.notification_channel.created_by IS '操作人弱引用，允许系统0或人员清理后失联';
ALTER TABLE shared.notification_delivery ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.notification_delivery FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_notification_delivery ON shared.notification_delivery USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.notification_delivery TO vogo_app;
COMMENT ON COLUMN shared.notification_delivery.created_by IS '操作人弱引用，允许系统0或人员清理后失联';
COMMENT ON COLUMN shared.notification_channel.updated_by IS '最后操作人弱引用，允许人员清理后失联';
INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(1900,'default',0,1,'0/','NotificationCenter','通知中心','/notification-center','','lucide:bell',1,'',1,11),
(1901,'default',1907,3,'0/1900/1907/','NotificationDeliveries','通知投递','/notification-center/deliveries/notifications','#/views/notification-center/index.vue','lucide:send',2,'notification:delivery:list',1,1),
(1902,'default',1900,2,'0/1900/','NotificationChannels','渠道配置','/notification-center/channels','#/views/notification-center/channels.vue','lucide:radio',2,'notification:channel:list',1,3),
(19010,'default',1901,4,'0/1900/1907/1901/','NotificationDeliveryList','查询投递记录','','','',3,'notification:delivery:list',1,0),
(19011,'default',1901,4,'0/1900/1907/1901/','NotificationSend','公告外部渠道投递','','','',3,'notification:send',1,1),
(19012,'default',1901,4,'0/1900/1907/1901/','NotificationRetry','重试明确失败的投递','','','',3,'notification:delivery:retry',1,2),
(19020,'default',1902,3,'0/1900/1902/','NotificationChannelList','查看渠道配置','','','',3,'notification:channel:list',1,0),
(19021,'default',1902,3,'0/1900/1902/','NotificationChannelManage','配置通知渠道','','','',3,'notification:channel:manage',1,1);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1900000+m.id,'default',r.id,m.id,CURRENT_TIMESTAMP FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (1900,1901,1902,19010,19011,19012,19020,19021);
-- END NOTIFICATION CENTER

-- BEGIN FLOW CENTER
-- Current tenant schema initialization. No startup DDL.
CREATE TABLE shared.flow_definition (
    id bigint PRIMARY KEY,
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
    UNIQUE(tenant_id,code)
);
COMMENT ON TABLE shared.flow_definition IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN shared.flow_definition.published_version_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_definition.created_by IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_definition.updated_by IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_definition ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_definition FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_definition ON shared.flow_definition USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.flow_definition TO vogo_app;
CREATE TABLE shared.flow_version (
    id bigint PRIMARY KEY,
    tenant_id varchar(32) NOT NULL,
    definition_id bigint NOT NULL,
    version integer NOT NULL CHECK(version>0),
    name varchar(128) NOT NULL,
    category varchar(80) DEFAULT '' NOT NULL,
    config jsonb NOT NULL CHECK(jsonb_typeof(config)='object'),
    created_by bigint NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    UNIQUE(tenant_id,definition_id,version)
);
COMMENT ON TABLE shared.flow_version IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN shared.flow_version.definition_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN shared.flow_version.created_by IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_version ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_version FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_version ON shared.flow_version USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.flow_version TO vogo_app;
CREATE TABLE shared.flow_definition_role (
    id bigint PRIMARY KEY,
    tenant_id varchar(32) NOT NULL,
    definition_id bigint NOT NULL,
    role_id bigint NOT NULL,
    UNIQUE(tenant_id,definition_id,role_id)
);
COMMENT ON TABLE shared.flow_definition_role IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN shared.flow_definition_role.definition_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN shared.flow_definition_role.role_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_definition_role ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_definition_role FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_definition_role ON shared.flow_definition_role USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.flow_definition_role TO vogo_app;
CREATE TABLE shared.flow_instance (
    id bigint PRIMARY KEY,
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
    status varchar(16) DEFAULT 'running' NOT NULL CHECK(status IN ('running','returned','blocked','approved','rejected','cancelled')),
    step_index integer DEFAULT 0 NOT NULL CHECK(step_index>=0),
    round integer DEFAULT 1 NOT NULL CHECK(round>0),
    revision integer DEFAULT 1 NOT NULL CHECK(revision>0),
    form_data jsonb NOT NULL CHECK(jsonb_typeof(form_data)='object'),
    config_snapshot jsonb NOT NULL CHECK(jsonb_typeof(config_snapshot)='object'),
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    ended_at timestamptz,
    UNIQUE(tenant_id,number),
    UNIQUE(tenant_id,request_key),
    CHECK ((status IN ('approved','rejected','cancelled')) = (ended_at IS NOT NULL))
);
COMMENT ON TABLE shared.flow_instance IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN shared.flow_instance.definition_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_instance.version_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_instance.initiator_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_instance.dept_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_instance ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_instance FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_instance ON shared.flow_instance USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.flow_instance TO vogo_app;
CREATE TABLE shared.flow_task (
    id bigint PRIMARY KEY,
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
    UNIQUE(tenant_id,instance_id,round,step_index,assignee_id,kind)
);
COMMENT ON TABLE shared.flow_task IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN shared.flow_task.instance_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN shared.flow_task.assignee_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_task.original_user_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_task ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_task FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_task ON shared.flow_task USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.flow_task TO vogo_app;
CREATE TABLE shared.flow_event (
    id bigint PRIMARY KEY,
    tenant_id varchar(32) NOT NULL,
    instance_id bigint NOT NULL,
    task_id bigint DEFAULT 0 NOT NULL,
    actor_id bigint DEFAULT 0 NOT NULL,
    actor_name varchar(100) DEFAULT '' NOT NULL,
    action varchar(32) NOT NULL,
    comment varchar(2000) DEFAULT '' NOT NULL,
    request_key varchar(80) NOT NULL,
    request_hash varchar(64) DEFAULT '' NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    UNIQUE(tenant_id,instance_id,request_key)
);
COMMENT ON TABLE shared.flow_event IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN shared.flow_event.instance_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN shared.flow_event.task_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_event.actor_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_event ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_event FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_event ON shared.flow_event USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.flow_event TO vogo_app;
CREATE TABLE shared.flow_delegation (
    id bigint PRIMARY KEY,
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
    UNIQUE(tenant_id,user_id)
);
COMMENT ON TABLE shared.flow_delegation IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN shared.flow_delegation.user_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN shared.flow_delegation.delegate_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_delegation ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_delegation FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_delegation ON shared.flow_delegation USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.flow_delegation TO vogo_app;
CREATE TABLE shared.flow_runtime (
    id bigint PRIMARY KEY,
    tenant_id varchar(32) NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    max_active integer DEFAULT 50 NOT NULL CHECK(max_active BETWEEN 1 AND 500),
    default_due_hours integer DEFAULT 24 NOT NULL CHECK(default_due_hours BETWEEN 1 AND 8760),
    reminder_minutes integer DEFAULT 240 NOT NULL CHECK(reminder_minutes BETWEEN 5 AND 10080),
    history_days integer DEFAULT 180 NOT NULL CHECK(history_days BETWEEN 30 AND 3650),
    timeout_enabled boolean DEFAULT true NOT NULL,
    revision integer DEFAULT 1 NOT NULL CHECK(revision>0),
    updated_by bigint DEFAULT 0 NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    UNIQUE(tenant_id)
);
COMMENT ON TABLE shared.flow_runtime IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN shared.flow_runtime.updated_by IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE shared.flow_runtime ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.flow_runtime FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_flow_runtime ON shared.flow_runtime USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.flow_runtime TO vogo_app;
CREATE INDEX IF NOT EXISTS flow_definition_list_idx ON shared.flow_definition(tenant_id,updated_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS flow_instance_list_idx ON shared.flow_instance(tenant_id,created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS flow_instance_creator_idx ON shared.flow_instance(tenant_id,initiator_id,status);
CREATE UNIQUE INDEX IF NOT EXISTS flow_instance_business_active_idx ON shared.flow_instance(tenant_id,definition_id,business_key) WHERE business_key<>'' AND status IN ('running','returned','blocked');
CREATE INDEX IF NOT EXISTS flow_instance_retention_idx ON shared.flow_instance(tenant_id,ended_at,id) WHERE ended_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS flow_task_inbox_idx ON shared.flow_task(tenant_id,assignee_id,kind,status,id DESC);
CREATE INDEX IF NOT EXISTS flow_task_due_idx ON shared.flow_task(tenant_id,due_at,id) WHERE status='pending' AND kind='approval';
CREATE INDEX IF NOT EXISTS flow_event_history_idx ON shared.flow_event(tenant_id,instance_id,created_at,id);
COMMENT ON COLUMN shared.flow_instance.config_snapshot IS '不可变流程版本快照，历史查询不依赖配置对象';
COMMENT ON COLUMN shared.flow_instance.ended_at IS '终态默认保留180天，按租户每批最多100条联动清理任务和事件';
COMMENT ON COLUMN shared.flow_definition.draft IS '结构可变的表单字段及审批节点配置，发布时严格校验';

INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(2000,'default',0,1,'0/','FlowCenter','流程中心','/flow-center','','lucide:workflow',1,'',1,12),
(2001,'default',2000,2,'0/2000/','FlowTodo','我的待办','/flow-center/todo','#/views/flow-center/todo.vue','lucide:clipboard-check',2,'flow:task:list',1,1),
(2002,'default',2000,2,'0/2000/','FlowLaunch','发起流程','/flow-center/start','#/views/flow-center/start.vue','lucide:send',2,'flow:start',1,2),
(2003,'default',2000,2,'0/2000/','FlowInstances','流程实例','/flow-center/instances','#/views/flow-center/instances.vue','lucide:git-pull-request',2,'flow:instance:list',1,3),
(2004,'default',2000,2,'0/2000/','FlowDefinitions','流程定义','/flow-center/definitions','#/views/flow-center/definitions.vue','lucide:workflow',2,'flow:definition:list',1,4),
(2005,'default',2000,2,'0/2000/','FlowHealth','流程体检','/flow-center/health','#/views/flow-center/health.vue','lucide:heart-pulse',2,'flow:health',1,5),
(2006,'default',2000,2,'0/2000/','FlowRuntime','运行配置','/flow-center/runtime','#/views/flow-center/runtime.vue','lucide:settings',2,'flow:runtime:list',1,6),
(20010,'default',2001,3,'0/2000/2001/','FlowTaskList','查看我的待办','','','',3,'flow:task:list',1,0),
(20011,'default',2001,3,'0/2000/2001/','FlowTaskHandle','办理审批和设置委托','','','',3,'flow:task:handle',1,1),
(20020,'default',2002,3,'0/2000/2002/','FlowStart','发起及撤回本人的流程','','','',3,'flow:start',1,0),
(20030,'default',2003,3,'0/2000/2003/','FlowInstanceList','查看相关流程实例','','','',3,'flow:instance:list',1,0),
(20031,'default',2003,3,'0/2000/2003/','FlowInstanceManage','管理数据范围内的流程','','','',3,'flow:instance:manage',1,1),
(20040,'default',2004,3,'0/2000/2004/','FlowDefinitionList','查看流程定义','','','',3,'flow:definition:list',1,0),
(20041,'default',2004,3,'0/2000/2004/','FlowDefinitionManage','编辑流程及发起授权','','','',3,'flow:definition:manage',1,1),
(20042,'default',2004,3,'0/2000/2004/','FlowDefinitionPublish','发布流程版本','','','',3,'flow:definition:publish',1,2),
(20050,'default',2005,3,'0/2000/2005/','FlowHealthCheck','检查流程问题','','','',3,'flow:health',1,0),
(20060,'default',2006,3,'0/2000/2006/','FlowRuntimeList','查看流程运行配置','','','',3,'flow:runtime:list',1,0),
(20061,'default',2006,3,'0/2000/2006/','FlowRuntimeManage','修改流程运行配置','','','',3,'flow:runtime:manage',1,1);
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 2000000+m.id,'default',r.id,m.id,CURRENT_TIMESTAMP FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (2000,2001,2002,2003,2004,2005,2006,20010,20011,20020,20030,20031,20040,20041,20042,20050,20060,20061);
-- END FLOW CENTER

CREATE TABLE shared.notification_message_template (
    id bigint PRIMARY KEY,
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
    UNIQUE(tenant_id,code)
);
COMMENT ON TABLE shared.notification_message_template IS '多渠道通知内容模板，停用保留历史配置，通过专用权限管理';
COMMENT ON COLUMN shared.notification_message_template.created_by IS '创建人弱引用，可为系统0';
COMMENT ON COLUMN shared.notification_message_template.updated_by IS '更新人弱引用，可失联';
COMMENT ON COLUMN shared.notification_message_template.channels IS '发布时建议的渠道；应用模板不绕过发送权限和渠道启用校验';
CREATE INDEX notification_template_list_idx ON shared.notification_message_template(tenant_id,status,updated_at DESC,id DESC);
ALTER TABLE shared.notification_message_template ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.notification_message_template FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_notification_message_template ON shared.notification_message_template USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true));
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.notification_message_template TO vogo_app;
INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(1906,'default',1900,2,'0/1900/','NotificationTemplateCenter','消息模板','/notification-center/templates','','lucide:files',1,'',1,2),
(1907,'default',1900,2,'0/1900/','NotificationDeliveryCenter','投递记录','/notification-center/deliveries','','lucide:history',1,'',1,4),
(1903,'default',1900,2,'0/1900/','NotificationInbox','我的通知','/notification-center/inbox','#/views/notification-center/inbox.vue','lucide:inbox',2,'',1,0),
(1904,'default',1906,3,'0/1900/1906/','NotificationTemplates','通用模板','/notification-center/templates/message','#/views/notification-center/templates.vue','lucide:files',2,'notification:template:list',1,0),
(19040,'default',1904,4,'0/1900/1906/1904/','NotificationTemplateList','查看消息模板','','','',3,'notification:template:list',1,0),
(19041,'default',1904,4,'0/1900/1906/1904/','NotificationTemplateManage','管理消息模板','','','',3,'notification:template:manage',1,1)
;
INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1900000+m.id,'default',r.id,m.id,CURRENT_TIMESTAMP FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (1903,1904,1906,1907,19040,19041) ;
-- END NOTIFICATION TEMPLATES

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
SELECT 2200,'default',200,2,'0/200/','IdentitySourceManagement','身份源管理','/system/identity-source','#/views/system/identity-source/index.vue','lucide:network',2,'',1,16
WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=200 AND deleted_at IS NULL)
AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND name='IdentitySourceManagement' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22001,'default',2200,3,'0/200/2200/','IdentitySourceList','查询身份源',3,'system:identity-source:list',1,1 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:list' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22002,'default',2200,3,'0/200/2200/','IdentitySourceManage','管理身份源连接',3,'system:identity-source:manage',1,2 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:manage' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22003,'default',2200,3,'0/200/2200/','IdentitySourceMapping','配置身份准入与角色映射',3,'system:identity-source:mapping',1,3 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:mapping' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22004,'default',2200,3,'0/200/2200/','IdentitySourceTest','测试身份源',3,'system:identity-source:test',1,4 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:test' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22005,'default',2200,3,'0/200/2200/','IdentitySourceSync','同步组织与账号',3,'system:identity-source:sync',1,5 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:sync' AND deleted_at IS NULL);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22006,'default',2200,3,'0/200/2200/','IdentitySourceBind','绑定与撤销企业账号',3,'system:identity-source:bind',1,6 WHERE EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM shared.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:bind' AND deleted_at IS NULL);
INSERT INTO shared.admin_role_menu(id,tenant_id,role_id,menu_id,created_at) SELECT 22000000+m.id,'default',r.id,m.id,NOW() FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND (m.id=2200 OR m.auth_code LIKE 'system:identity-source:%') AND NOT EXISTS(SELECT 1 FROM shared.admin_role_menu rm WHERE rm.tenant_id='default' AND rm.role_id=r.id AND rm.menu_id=m.id AND rm.deleted_at IS NULL);

CREATE INDEX IF NOT EXISTS idx_identity_employee ON shared.admin_external_identity(tenant_id,employee_id);
CREATE INDEX IF NOT EXISTS idx_identity_org_dept ON shared.admin_identity_org_unit(tenant_id,dept_id);

CREATE TABLE shared.admin_employee (
 id bigint PRIMARY KEY,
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
 CHECK (primary_identity_id IS NOT NULL OR user_id IS NOT NULL OR merged_into_id > 0)
);
COMMENT ON TABLE shared.admin_employee IS '本地与外部来源的统一人员记录；组织任职不授予后台权限';
CREATE INDEX IF NOT EXISTS idx_employee_dept ON shared.admin_employee(tenant_id,primary_dept_id) WHERE merged_into_id=0;
ALTER TABLE shared.admin_employee ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_employee FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='admin_employee' AND policyname='tenant_isolation_admin_employee') THEN
 CREATE POLICY tenant_isolation_admin_employee ON shared.admin_employee USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.admin_employee TO vogo_app;

CREATE TABLE shared.admin_employee_department (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 employee_id bigint NOT NULL,
 identity_id bigint NOT NULL,
 external_dept_id varchar(512) NOT NULL,
 dept_id bigint NOT NULL DEFAULT 0,
 status varchar(16) NOT NULL CHECK(status IN ('active','unresolved','missing')),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,identity_id,external_dept_id)
);
COMMENT ON TABLE shared.admin_employee_department IS '按外部身份保存的多部门任职；dept_id=0 的关系等待映射';
CREATE INDEX IF NOT EXISTS idx_employee_department_employee ON shared.admin_employee_department(tenant_id,employee_id);
CREATE INDEX IF NOT EXISTS idx_employee_department_dept ON shared.admin_employee_department(tenant_id,dept_id,employee_id);
ALTER TABLE shared.admin_employee_department ENABLE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_employee_department FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='shared' AND tablename='admin_employee_department' AND policyname='tenant_isolation_admin_employee_department') THEN
 CREATE POLICY tenant_isolation_admin_employee_department ON shared.admin_employee_department USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON shared.admin_employee_department TO vogo_app;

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
VALUES (2044,'default',204,3,'0/200/204/','DeptMembers','查看部门成员',3,'system:dept:members',1,4),
       (2045,'default',204,3,'0/200/204/','DeptMemberEdit','管理人员归属',3,'system:dept:member-edit',1,5);
INSERT INTO shared.admin_role_menu(id,tenant_id,role_id,menu_id,created_at)
SELECT 2044000+r.id*10+m.id,'default',r.id,m.id,NOW()
FROM shared.admin_role r CROSS JOIN shared.admin_menu m
WHERE r.tenant_id='default' AND r.id IN (1,2) AND m.tenant_id='default' AND m.id IN (2044,2045);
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
    CONSTRAINT sys_gallery_image_pkey PRIMARY KEY (id),
    CONSTRAINT ck_sys_gallery_image_status CHECK (status IN (1, 2))
);
CREATE INDEX idx_sys_gallery_image_tenant_sort ON shared.sys_gallery_image USING btree (tenant_id, sort, id);
CREATE UNIQUE INDEX uk_sys_gallery_image_attachment ON shared.sys_gallery_image USING btree (tenant_id, attachment_id);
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
VALUES (2210,'default',200,2,'0/200/','GalleryManagement','图库管理','/system/gallery','#/views/system/gallery/index.vue','lucide:images',2,'',1,10);
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort)
VALUES (22101,'default',2210,3,'0/200/2210/','GalleryList','查看图库',3,'system:gallery:list',1,0),
       (22102,'default',2210,3,'0/200/2210/','GalleryAdd','上传图片',3,'system:gallery:add',1,1),
       (22103,'default',2210,3,'0/200/2210/','GalleryEdit','编辑图片',3,'system:gallery:edit',1,2),
       (22104,'default',2210,3,'0/200/2210/','GalleryDelete','删除图片',3,'system:gallery:delete',1,3);
INSERT INTO shared.admin_role_menu(id,tenant_id,role_id,menu_id,created_at)
SELECT 22100000+m.id,'default',r.id,m.id,NOW()
FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL
WHERE m.tenant_id='default' AND m.id IN (2210,22101,22102,22103,22104);

COMMIT;
