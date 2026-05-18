-- ============================================
-- Vogo 后台管理系统 - 当前态数据库初始化脚本
-- 生成日期: 2026-05-18
-- 说明: 当前线上一次性建库快照，不包含历史迁移过程。
-- ============================================

BEGIN;

CREATE SCHEMA IF NOT EXISTS shared;

SELECT set_config('app.tenant_id', 'default', false);

-- public.cron_distributed_lock
CREATE TABLE public.cron_distributed_lock (
    lock_key character varying(200) NOT NULL,
    owner character varying(64) DEFAULT ''::character varying NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    CONSTRAINT cron_distributed_lock_pkey PRIMARY KEY (lock_key)
);

-- public.platform_audit_log
CREATE TABLE public.platform_audit_log (
    id character varying(32) NOT NULL,
    module character varying(64) NOT NULL,
    action character varying(64) NOT NULL,
    target_id character varying(128) DEFAULT ''::character varying NOT NULL,
    actor_id bigint,
    actor_name character varying(64) DEFAULT ''::character varying NOT NULL,
    trace_id character varying(128) DEFAULT ''::character varying NOT NULL,
    before_data jsonb DEFAULT '{}'::jsonb NOT NULL,
    after_data jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT platform_audit_log_pkey PRIMARY KEY (id)
);

-- public.tenant
CREATE TABLE public.tenant (
    id character varying(32) NOT NULL,
    name character varying(100) NOT NULL,
    schema_mode character varying(20) DEFAULT 'shared'::character varying,
    schema_name character varying(64) DEFAULT 'shared'::character varying,
    db_host character varying(255),
    status smallint DEFAULT 1,
    remark text,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    package_id character varying(32),
    contact_name character varying(50),
    contact_phone character varying(20),
    contact_email character varying(100),
    domain character varying(200),
    logo character varying(500),
    theme jsonb DEFAULT '{}'::jsonb,
    expire_at timestamp with time zone,
    grace_days integer DEFAULT 7,
    sort integer DEFAULT 0,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    deleted_at timestamp with time zone,
    archive_status character varying(16) DEFAULT 'active'::character varying NOT NULL,
    archived_at timestamp with time zone,
    purge_after timestamp with time zone,
    system_name character varying(100) DEFAULT ''::character varying NOT NULL,
    CONSTRAINT tenant_pkey PRIMARY KEY (id)
);

-- public.tenant_backup_record
CREATE TABLE public.tenant_backup_record (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    type character varying(16) DEFAULT 'manual'::character varying NOT NULL,
    status character varying(16) DEFAULT 'running'::character varying NOT NULL,
    path character varying(1024) DEFAULT ''::character varying NOT NULL,
    size bigint DEFAULT 0 NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    driver character varying(16) DEFAULT 'local'::character varying NOT NULL,
    object_key character varying(1024) DEFAULT ''::character varying NOT NULL,
    url character varying(1024) DEFAULT ''::character varying NOT NULL,
    CONSTRAINT tenant_backup_record_pkey PRIMARY KEY (id)
);

-- public.tenant_contract
CREATE TABLE public.tenant_contract (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    order_id character varying(32) NOT NULL,
    name character varying(200) NOT NULL,
    attachment_id bigint DEFAULT 0 NOT NULL,
    attachment_url character varying(512) DEFAULT ''::character varying NOT NULL,
    status character varying(16) DEFAULT 'draft'::character varying NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    reviewed_by bigint,
    reviewed_at timestamp with time zone,
    archived_at timestamp with time zone,
    CONSTRAINT tenant_contract_pkey PRIMARY KEY (id)
);

-- public.tenant_invoice
CREATE TABLE public.tenant_invoice (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    order_id character varying(32) NOT NULL,
    title character varying(200) NOT NULL,
    tax_no character varying(64) DEFAULT ''::character varying NOT NULL,
    amount_cents bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'applied'::character varying NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    invoice_no character varying(64) DEFAULT ''::character varying NOT NULL,
    issued_at timestamp with time zone,
    attachment_id bigint DEFAULT 0 NOT NULL,
    file_url character varying(512) DEFAULT ''::character varying NOT NULL,
    CONSTRAINT tenant_invoice_pkey PRIMARY KEY (id)
);

-- public.tenant_order
CREATE TABLE public.tenant_order (
    id character varying(32) NOT NULL,
    order_no character varying(64) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    package_id character varying(32) NOT NULL,
    subject character varying(200) DEFAULT ''::character varying NOT NULL,
    amount_cents bigint DEFAULT 0 NOT NULL,
    currency character varying(8) DEFAULT 'CNY'::character varying NOT NULL,
    months integer DEFAULT 1 NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    pay_method character varying(32) DEFAULT ''::character varying NOT NULL,
    paid_at timestamp with time zone,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT tenant_order_pkey PRIMARY KEY (id),
    CONSTRAINT tenant_order_order_no_key UNIQUE (order_no)
);

-- public.tenant_package
CREATE TABLE public.tenant_package (
    id character varying(32) NOT NULL,
    name character varying(100) NOT NULL,
    code character varying(50) NOT NULL,
    max_users integer DEFAULT 0,
    max_storage bigint DEFAULT 0,
    max_apps integer DEFAULT 0,
    menu_ids jsonb DEFAULT '[]'::jsonb,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    version integer DEFAULT 1 NOT NULL,
    monthly_price_cents bigint DEFAULT 0 NOT NULL,
    CONSTRAINT tenant_package_pkey PRIMARY KEY (id)
);

-- public.tenant_package_sync_record
CREATE TABLE public.tenant_package_sync_record (
    id character varying(32) NOT NULL,
    package_id character varying(32) NOT NULL,
    package_version integer NOT NULL,
    tenant_count integer DEFAULT 0 NOT NULL,
    add_only boolean DEFAULT true NOT NULL,
    operator_id bigint,
    status character varying(16) DEFAULT 'success'::character varying NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT tenant_package_sync_record_pkey PRIMARY KEY (id)
);

-- public.tenant_payment
CREATE TABLE public.tenant_payment (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    order_id character varying(32) NOT NULL,
    provider character varying(32) NOT NULL,
    provider_trade_no character varying(128) NOT NULL,
    callback_id character varying(192) NOT NULL,
    amount_cents bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'success'::character varying NOT NULL,
    raw_payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    paid_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT tenant_payment_pkey PRIMARY KEY (id),
    CONSTRAINT tenant_payment_callback_id_key UNIQUE (callback_id)
);

-- public.tenant_payment_reconcile
CREATE TABLE public.tenant_payment_reconcile (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    payment_id character varying(32) NOT NULL,
    order_id character varying(32) NOT NULL,
    provider character varying(32) DEFAULT ''::character varying NOT NULL,
    provider_trade_no character varying(128) DEFAULT ''::character varying NOT NULL,
    status character varying(16) DEFAULT 'matched'::character varying NOT NULL,
    diff_cents bigint DEFAULT 0 NOT NULL,
    checked_at timestamp with time zone DEFAULT now(),
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT tenant_payment_reconcile_pkey PRIMARY KEY (id)
);

-- public.tenant_quota
CREATE TABLE public.tenant_quota (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    quota_key character varying(50) NOT NULL,
    quota_value bigint DEFAULT 0 NOT NULL,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT tenant_quota_pkey PRIMARY KEY (id)
);

-- public.tenant_refund
CREATE TABLE public.tenant_refund (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    order_id character varying(32) NOT NULL,
    amount_cents bigint DEFAULT 0 NOT NULL,
    status character varying(16) DEFAULT 'success'::character varying NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    refunded_at timestamp with time zone,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT tenant_refund_pkey PRIMARY KEY (id)
);

-- public.tenant_renewal_record
CREATE TABLE public.tenant_renewal_record (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    months integer NOT NULL,
    old_expire_at timestamp with time zone,
    new_expire_at timestamp with time zone NOT NULL,
    operator_id bigint,
    remark text,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT tenant_renewal_record_pkey PRIMARY KEY (id)
);

-- public.tenant_schema_version
CREATE TABLE public.tenant_schema_version (
    tenant_id character varying(32) NOT NULL,
    schema_name character varying(64) NOT NULL,
    version character varying(32) DEFAULT '000000'::character varying NOT NULL,
    status character varying(16) DEFAULT 'success'::character varying NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    applied_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    CONSTRAINT tenant_schema_version_pkey PRIMARY KEY (tenant_id)
);

-- public.tenant_subscription
CREATE TABLE public.tenant_subscription (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    package_id character varying(32) NOT NULL,
    status character varying(16) DEFAULT 'active'::character varying NOT NULL,
    start_at timestamp with time zone,
    expire_at timestamp with time zone,
    auto_renew boolean DEFAULT false NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT tenant_subscription_pkey PRIMARY KEY (id)
);

-- shared.admin_dept
CREATE TABLE shared.admin_dept (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    pid bigint DEFAULT 0,
    level smallint DEFAULT 1,
    tree_path character varying(255) DEFAULT ''::character varying,
    name character varying(64) NOT NULL,
    leader character varying(64) DEFAULT ''::character varying,
    phone character varying(20) DEFAULT ''::character varying,
    email character varying(128) DEFAULT ''::character varying,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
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
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT admin_menu_pkey PRIMARY KEY (id)
);

-- shared.admin_notice
CREATE TABLE shared.admin_notice (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    title character varying(128) NOT NULL,
    content text DEFAULT ''::text,
    type smallint DEFAULT 1,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT admin_notice_pkey PRIMARY KEY (id)
);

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
    data_scope smallint DEFAULT 1,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT admin_role_pkey PRIMARY KEY (id)
);

-- shared.admin_role_menu
CREATE TABLE shared.admin_role_menu (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    role_id bigint NOT NULL,
    menu_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT admin_role_menu_pkey PRIMARY KEY (id)
);

-- shared.admin_user
CREATE TABLE shared.admin_user (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    username character varying(64) NOT NULL,
    password character varying(128) NOT NULL,
    real_name character varying(64) DEFAULT ''::character varying,
    avatar character varying(255) DEFAULT ''::character varying,
    email character varying(128) DEFAULT ''::character varying,
    phone character varying(20) DEFAULT ''::character varying,
    gender smallint DEFAULT 0,
    dept_id bigint DEFAULT 0,
    post_ids character varying(255) DEFAULT ''::character varying,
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
    CONSTRAINT admin_user_pkey PRIMARY KEY (id)
);

-- shared.admin_user_role
CREATE TABLE shared.admin_user_role (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    user_id bigint NOT NULL,
    role_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT admin_user_role_pkey PRIMARY KEY (id)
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
    published_at timestamp with time zone,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT cms_article_pkey PRIMARY KEY (id)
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
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT cms_block_pkey PRIMARY KEY (id)
);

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
    CONSTRAINT cms_category_pkey PRIMARY KEY (id)
);

-- shared.cms_page
CREATE TABLE shared.cms_page (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    title character varying(160) NOT NULL,
    slug character varying(120) NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    seo_title character varying(200) DEFAULT ''::character varying NOT NULL,
    seo_keywords character varying(255) DEFAULT ''::character varying NOT NULL,
    seo_description character varying(500) DEFAULT ''::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT cms_page_pkey PRIMARY KEY (id)
);

-- shared.gen_codes
CREATE TABLE shared.gen_codes (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    gen_type integer DEFAULT 10 NOT NULL,
    gen_template integer DEFAULT 0,
    var_name character varying(255) NOT NULL,
    options jsonb DEFAULT '{}'::jsonb,
    db_name character varying(128) DEFAULT 'default'::character varying,
    table_name character varying(255) NOT NULL,
    table_comment character varying(255) DEFAULT ''::character varying,
    module_name character varying(64) NOT NULL,
    business_name character varying(64) NOT NULL,
    schema_name character varying(64) DEFAULT 'shared'::character varying,
    master_columns jsonb DEFAULT '[]'::jsonb,
    gen_status smallint DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT gen_codes_pkey PRIMARY KEY (id)
);

-- shared.sys_app
CREATE TABLE shared.sys_app (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(100) NOT NULL,
    code character varying(64) NOT NULL,
    type character varying(32) DEFAULT 'web'::character varying NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_app_pkey PRIMARY KEY (id)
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
    url character varying(512) DEFAULT ''::character varying NOT NULL,
    status character varying(16) DEFAULT 'pending'::character varying NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    retry_count integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    processed_at timestamp with time zone,
    CONSTRAINT sys_attachment_delete_queue_pkey PRIMARY KEY (id)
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

-- shared.sys_cron
CREATE TABLE shared.sys_cron (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(128) NOT NULL,
    group_name character varying(64) DEFAULT 'default'::character varying,
    invoke_target character varying(512) NOT NULL,
    cron_expression character varying(64) NOT NULL,
    misfire_policy smallint DEFAULT 1,
    concurrent boolean DEFAULT false,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_cron_pkey PRIMARY KEY (id)
);

-- shared.sys_cron_log
CREATE TABLE shared.sys_cron_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    task_name character varying(128) NOT NULL,
    invoke_target character varying(255) NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    duration integer DEFAULT 0 NOT NULL,
    started_at timestamp with time zone NOT NULL,
    finished_at timestamp with time zone,
    CONSTRAINT sys_cron_log_pkey PRIMARY KEY (id)
);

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
    CONSTRAINT sys_dict_data_pkey PRIMARY KEY (id)
);

-- shared.sys_dict_type
CREATE TABLE shared.sys_dict_type (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(64) NOT NULL,
    type character varying(64) NOT NULL,
    status smallint DEFAULT 1,
    sort integer DEFAULT 0,
    remark text,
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

-- shared.tenant_member
CREATE TABLE shared.tenant_member (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    username character varying(100) NOT NULL,
    phone character varying(32) DEFAULT ''::character varying NOT NULL,
    email character varying(160) DEFAULT ''::character varying NOT NULL,
    password character varying(255) NOT NULL,
    nickname character varying(100) DEFAULT ''::character varying NOT NULL,
    avatar character varying(512) DEFAULT ''::character varying NOT NULL,
    gender smallint DEFAULT 0 NOT NULL,
    level_id bigint,
    points bigint DEFAULT 0 NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    last_login_at timestamp with time zone,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT tenant_member_pkey PRIMARY KEY (id)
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
    CONSTRAINT tenant_member_level_pkey PRIMARY KEY (id)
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
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT tenant_member_points_log_pkey PRIMARY KEY (id)
);

-- public.platform_audit_log indexes
CREATE INDEX idx_platform_audit_created ON public.platform_audit_log USING btree (created_at);
CREATE INDEX idx_platform_audit_module ON public.platform_audit_log USING btree (module, action);
CREATE INDEX idx_platform_audit_target ON public.platform_audit_log USING btree (target_id);
CREATE INDEX idx_platform_audit_trace ON public.platform_audit_log USING btree (trace_id);

-- public.tenant indexes
CREATE INDEX idx_tenant_package_id ON public.tenant USING btree (package_id);
CREATE UNIQUE INDEX uk_tenant_domain ON public.tenant USING btree (lower((domain)::text)) WHERE ((domain IS NOT NULL) AND ((domain)::text <> ''::text) AND (deleted_at IS NULL));

-- public.tenant_backup_record indexes
CREATE INDEX idx_tenant_backup_created ON public.tenant_backup_record USING btree (created_at);
CREATE INDEX idx_tenant_backup_status ON public.tenant_backup_record USING btree (status);
CREATE INDEX idx_tenant_backup_tenant ON public.tenant_backup_record USING btree (tenant_id);

-- public.tenant_contract indexes
CREATE INDEX idx_tenant_contract_order ON public.tenant_contract USING btree (order_id);
CREATE INDEX idx_tenant_contract_tenant ON public.tenant_contract USING btree (tenant_id);

-- public.tenant_invoice indexes
CREATE INDEX idx_tenant_invoice_order ON public.tenant_invoice USING btree (order_id);
CREATE INDEX idx_tenant_invoice_tenant ON public.tenant_invoice USING btree (tenant_id);

-- public.tenant_order indexes
CREATE INDEX idx_tenant_order_package ON public.tenant_order USING btree (package_id);
CREATE INDEX idx_tenant_order_status ON public.tenant_order USING btree (status);
CREATE INDEX idx_tenant_order_tenant ON public.tenant_order USING btree (tenant_id);

-- public.tenant_package indexes
CREATE UNIQUE INDEX uk_tenant_package_code ON public.tenant_package USING btree (code) WHERE (deleted_at IS NULL);

-- public.tenant_package_sync_record indexes
CREATE INDEX idx_tenant_package_sync_created ON public.tenant_package_sync_record USING btree (created_at);
CREATE INDEX idx_tenant_package_sync_package ON public.tenant_package_sync_record USING btree (package_id);

-- public.tenant_payment indexes
CREATE INDEX idx_tenant_payment_order ON public.tenant_payment USING btree (order_id);
CREATE INDEX idx_tenant_payment_tenant ON public.tenant_payment USING btree (tenant_id);

-- public.tenant_payment_reconcile indexes
CREATE INDEX idx_tenant_payment_reconcile_payment ON public.tenant_payment_reconcile USING btree (payment_id);
CREATE INDEX idx_tenant_payment_reconcile_tenant ON public.tenant_payment_reconcile USING btree (tenant_id);

-- public.tenant_quota indexes
CREATE INDEX idx_tenant_quota_tenant ON public.tenant_quota USING btree (tenant_id);
CREATE UNIQUE INDEX uk_tenant_quota ON public.tenant_quota USING btree (tenant_id, quota_key) WHERE (deleted_at IS NULL);

-- public.tenant_refund indexes
CREATE INDEX idx_tenant_refund_order ON public.tenant_refund USING btree (order_id);
CREATE INDEX idx_tenant_refund_tenant ON public.tenant_refund USING btree (tenant_id);

-- public.tenant_renewal_record indexes
CREATE INDEX idx_tenant_renewal_created_at ON public.tenant_renewal_record USING btree (created_at);
CREATE INDEX idx_tenant_renewal_tenant ON public.tenant_renewal_record USING btree (tenant_id);

-- public.tenant_subscription indexes
CREATE INDEX idx_tenant_subscription_expire ON public.tenant_subscription USING btree (expire_at);
CREATE INDEX idx_tenant_subscription_package ON public.tenant_subscription USING btree (package_id);
CREATE UNIQUE INDEX uk_tenant_subscription_active ON public.tenant_subscription USING btree (tenant_id) WHERE (deleted_at IS NULL);

-- shared.admin_dept indexes
CREATE INDEX idx_admin_dept_pid ON shared.admin_dept USING btree (pid);
CREATE INDEX idx_admin_dept_status ON shared.admin_dept USING btree (status);
CREATE INDEX idx_admin_dept_tenant_id ON shared.admin_dept USING btree (tenant_id);

-- shared.admin_menu indexes
CREATE INDEX idx_admin_menu_pid ON shared.admin_menu USING btree (pid);
CREATE INDEX idx_admin_menu_status ON shared.admin_menu USING btree (status);
CREATE INDEX idx_admin_menu_tenant_id ON shared.admin_menu USING btree (tenant_id);

-- shared.admin_notice indexes
CREATE INDEX idx_admin_notice_status ON shared.admin_notice USING btree (status);
CREATE INDEX idx_admin_notice_tenant_id ON shared.admin_notice USING btree (tenant_id);

-- shared.admin_post indexes
CREATE INDEX idx_admin_post_status ON shared.admin_post USING btree (status);
CREATE INDEX idx_admin_post_tenant_id ON shared.admin_post USING btree (tenant_id);
CREATE UNIQUE INDEX uk_admin_post_code ON shared.admin_post USING btree (tenant_id, code) WHERE (deleted_at IS NULL);

-- shared.admin_role indexes
CREATE INDEX idx_admin_role_status ON shared.admin_role USING btree (status);
CREATE INDEX idx_admin_role_tenant_id ON shared.admin_role USING btree (tenant_id);
CREATE UNIQUE INDEX uk_admin_role_code ON shared.admin_role USING btree (tenant_id, code) WHERE (deleted_at IS NULL);

-- shared.admin_role_menu indexes
CREATE INDEX idx_admin_role_menu_role_id ON shared.admin_role_menu USING btree (role_id);
CREATE INDEX idx_admin_role_menu_tenant_id ON shared.admin_role_menu USING btree (tenant_id);
CREATE UNIQUE INDEX uk_admin_role_menu ON shared.admin_role_menu USING btree (tenant_id, role_id, menu_id);

-- shared.admin_user indexes
CREATE INDEX idx_admin_user_dept_id ON shared.admin_user USING btree (dept_id);
CREATE INDEX idx_admin_user_status ON shared.admin_user USING btree (status);
CREATE INDEX idx_admin_user_tenant_id ON shared.admin_user USING btree (tenant_id);
CREATE UNIQUE INDEX uk_admin_user_username ON shared.admin_user USING btree (tenant_id, username) WHERE (deleted_at IS NULL);

-- shared.admin_user_role indexes
CREATE INDEX idx_admin_user_role_role_id ON shared.admin_user_role USING btree (role_id);
CREATE INDEX idx_admin_user_role_tenant_id ON shared.admin_user_role USING btree (tenant_id);
CREATE INDEX idx_admin_user_role_user_id ON shared.admin_user_role USING btree (user_id);
CREATE UNIQUE INDEX uk_admin_user_role ON shared.admin_user_role USING btree (tenant_id, user_id, role_id);

-- shared.cms_article indexes
CREATE INDEX idx_cms_article_status ON shared.cms_article USING btree (status);
CREATE INDEX idx_cms_article_tenant ON shared.cms_article USING btree (tenant_id);
CREATE UNIQUE INDEX uk_cms_article_slug ON shared.cms_article USING btree (tenant_id, slug) WHERE (deleted_at IS NULL);

-- shared.cms_block indexes
CREATE INDEX idx_cms_block_page ON shared.cms_block USING btree (page_slug);
CREATE INDEX idx_cms_block_tenant ON shared.cms_block USING btree (tenant_id);
CREATE UNIQUE INDEX uk_cms_block_code ON shared.cms_block USING btree (tenant_id, page_slug, code) WHERE (deleted_at IS NULL);

-- shared.cms_category indexes
CREATE INDEX idx_cms_category_tenant ON shared.cms_category USING btree (tenant_id);
CREATE UNIQUE INDEX uk_cms_category_slug ON shared.cms_category USING btree (tenant_id, slug) WHERE (deleted_at IS NULL);

-- shared.cms_page indexes
CREATE INDEX idx_cms_page_tenant ON shared.cms_page USING btree (tenant_id);
CREATE UNIQUE INDEX uk_cms_page_slug ON shared.cms_page USING btree (tenant_id, slug) WHERE (deleted_at IS NULL);

-- shared.gen_codes indexes
CREATE INDEX idx_gen_codes_tenant ON shared.gen_codes USING btree (tenant_id);
CREATE UNIQUE INDEX uk_gen_codes_table ON shared.gen_codes USING btree (tenant_id, table_name) WHERE (deleted_at IS NULL);

-- shared.sys_app indexes
CREATE INDEX idx_sys_app_tenant_id ON shared.sys_app USING btree (tenant_id);
CREATE UNIQUE INDEX uk_sys_app_tenant_code ON shared.sys_app USING btree (tenant_id, code) WHERE (deleted_at IS NULL);

-- shared.sys_attachment indexes
CREATE INDEX idx_sys_attachment_created_at ON shared.sys_attachment USING btree (created_at);
CREATE INDEX idx_sys_attachment_deleted_at ON shared.sys_attachment USING btree (deleted_at);
CREATE INDEX idx_sys_attachment_tenant_id ON shared.sys_attachment USING btree (tenant_id);

-- shared.sys_attachment_delete_queue indexes
CREATE INDEX idx_sys_attachment_delete_queue_status ON shared.sys_attachment_delete_queue USING btree (status);
CREATE INDEX idx_sys_attachment_delete_queue_tenant ON shared.sys_attachment_delete_queue USING btree (tenant_id);

-- shared.sys_config indexes
CREATE INDEX idx_sys_config_group ON shared.sys_config USING btree (group_name);
CREATE INDEX idx_sys_config_tenant_id ON shared.sys_config USING btree (tenant_id);
CREATE UNIQUE INDEX uk_sys_config_key ON shared.sys_config USING btree (tenant_id, key) WHERE (deleted_at IS NULL);

-- shared.sys_cron indexes
CREATE INDEX idx_sys_cron_tenant_id ON shared.sys_cron USING btree (tenant_id);

-- shared.sys_cron_log indexes
CREATE INDEX idx_sys_cron_log_started ON shared.sys_cron_log USING btree (started_at);
CREATE INDEX idx_sys_cron_log_tenant ON shared.sys_cron_log USING btree (tenant_id);

-- shared.sys_dict_data indexes
CREATE INDEX idx_sys_dict_data_dict_type ON shared.sys_dict_data USING btree (dict_type);
CREATE INDEX idx_sys_dict_data_tenant_id ON shared.sys_dict_data USING btree (tenant_id);

-- shared.sys_dict_type indexes
CREATE INDEX idx_sys_dict_type_tenant_id ON shared.sys_dict_type USING btree (tenant_id);
CREATE UNIQUE INDEX uk_sys_dict_type ON shared.sys_dict_type USING btree (tenant_id, type) WHERE (deleted_at IS NULL);

-- shared.sys_log indexes
CREATE INDEX idx_sys_log_created_at ON shared.sys_log USING btree (created_at);
CREATE INDEX idx_sys_log_tenant_id ON shared.sys_log USING btree (tenant_id);
CREATE INDEX idx_sys_log_user_id ON shared.sys_log USING btree (user_id);

-- shared.sys_login_log indexes
CREATE INDEX idx_sys_login_log_login_time ON shared.sys_login_log USING btree (login_time);
CREATE INDEX idx_sys_login_log_tenant_id ON shared.sys_login_log USING btree (tenant_id);
CREATE INDEX idx_sys_login_log_username ON shared.sys_login_log USING btree (username);

-- shared.tenant_member indexes
CREATE INDEX idx_tenant_member_status ON shared.tenant_member USING btree (status);
CREATE INDEX idx_tenant_member_tenant ON shared.tenant_member USING btree (tenant_id);
CREATE UNIQUE INDEX uk_tenant_member_email ON shared.tenant_member USING btree (tenant_id, lower((email)::text)) WHERE ((deleted_at IS NULL) AND ((email)::text <> ''::text));
CREATE UNIQUE INDEX uk_tenant_member_phone ON shared.tenant_member USING btree (tenant_id, phone) WHERE ((deleted_at IS NULL) AND ((phone)::text <> ''::text));
CREATE UNIQUE INDEX uk_tenant_member_username ON shared.tenant_member USING btree (tenant_id, lower((username)::text)) WHERE (deleted_at IS NULL);

-- shared.tenant_member_level indexes
CREATE INDEX idx_tenant_member_level_tenant ON shared.tenant_member_level USING btree (tenant_id);
CREATE UNIQUE INDEX uk_tenant_member_level_code ON shared.tenant_member_level USING btree (tenant_id, code) WHERE (deleted_at IS NULL);

-- shared.tenant_member_login_log indexes
CREATE INDEX idx_tenant_member_login_log_created ON shared.tenant_member_login_log USING btree (created_at);
CREATE INDEX idx_tenant_member_login_log_tenant ON shared.tenant_member_login_log USING btree (tenant_id);

-- shared.tenant_member_points_log indexes
CREATE INDEX idx_tenant_member_points_log_member ON shared.tenant_member_points_log USING btree (member_id);
CREATE INDEX idx_tenant_member_points_log_tenant ON shared.tenant_member_points_log USING btree (tenant_id);

ALTER TABLE shared.admin_dept ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_dept ON shared.admin_dept USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_dept FORCE ROW LEVEL SECURITY;

ALTER TABLE shared.admin_menu ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_menu ON shared.admin_menu USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_menu FORCE ROW LEVEL SECURITY;

ALTER TABLE shared.admin_notice ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_notice ON shared.admin_notice USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_notice FORCE ROW LEVEL SECURITY;

ALTER TABLE shared.admin_post ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_post ON shared.admin_post USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_post FORCE ROW LEVEL SECURITY;

ALTER TABLE shared.admin_role ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_role ON shared.admin_role USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_role FORCE ROW LEVEL SECURITY;

ALTER TABLE shared.admin_role_menu ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_role_menu ON shared.admin_role_menu USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_role_menu FORCE ROW LEVEL SECURITY;

ALTER TABLE shared.admin_user ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_user ON shared.admin_user USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_user FORCE ROW LEVEL SECURITY;

ALTER TABLE shared.admin_user_role ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_user_role ON shared.admin_user_role USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_user_role FORCE ROW LEVEL SECURITY;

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

ALTER TABLE shared.sys_app ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_app ON shared.sys_app USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));

ALTER TABLE shared.sys_attachment ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_attachment ON shared.sys_attachment USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_attachment FORCE ROW LEVEL SECURITY;

ALTER TABLE shared.sys_attachment_delete_queue ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_attachment_delete_queue ON shared.sys_attachment_delete_queue USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_attachment_delete_queue FORCE ROW LEVEL SECURITY;

ALTER TABLE shared.sys_config ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_config ON shared.sys_config USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_config FORCE ROW LEVEL SECURITY;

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

COMMENT ON TABLE public.cron_distributed_lock IS '定时任务跨实例锁';

COMMENT ON TABLE public.platform_audit_log IS '平台控制面审计日志';

COMMENT ON COLUMN public.tenant.status IS '状态: 1启用 2停用 3已过期 4宽限期';
COMMENT ON COLUMN public.tenant.package_id IS '关联套餐ID';
COMMENT ON COLUMN public.tenant.contact_name IS '联系人姓名';
COMMENT ON COLUMN public.tenant.contact_phone IS '联系人电话';
COMMENT ON COLUMN public.tenant.contact_email IS '联系人邮箱';
COMMENT ON COLUMN public.tenant.domain IS '独立域名';
COMMENT ON COLUMN public.tenant.logo IS '租户Logo URL';
COMMENT ON COLUMN public.tenant.theme IS '主题定制JSON';
COMMENT ON COLUMN public.tenant.expire_at IS '到期时间';
COMMENT ON COLUMN public.tenant.grace_days IS '宽限天数';
COMMENT ON COLUMN public.tenant.sort IS '排序';
COMMENT ON COLUMN public.tenant.archive_status IS '归档状态: active/pending/archived/purged';
COMMENT ON COLUMN public.tenant.archived_at IS '归档完成时间';
COMMENT ON COLUMN public.tenant.purge_after IS '允许清理租户 schema 的最早时间';
COMMENT ON COLUMN public.tenant.system_name IS '租户前台显示系统名称';

COMMENT ON TABLE public.tenant_backup_record IS '租户备份记录表';
COMMENT ON COLUMN public.tenant_backup_record.status IS '状态: queued/running/success/failed/restored';
COMMENT ON COLUMN public.tenant_backup_record.driver IS '备份文件存储驱动: local/s3/minio/oss';
COMMENT ON COLUMN public.tenant_backup_record.object_key IS '对象存储 Key，本地存储时为本地路径';
COMMENT ON COLUMN public.tenant_backup_record.url IS '对象存储公开访问地址，可为空';

COMMENT ON TABLE public.tenant_contract IS '租户合同表';
COMMENT ON COLUMN public.tenant_contract.status IS '状态: draft草稿 reviewing审核中 approved已通过 rejected已驳回 signed已签署 archived已归档';
COMMENT ON COLUMN public.tenant_contract.reviewed_at IS '审核时间';
COMMENT ON COLUMN public.tenant_contract.archived_at IS '归档时间';

COMMENT ON TABLE public.tenant_invoice IS '租户发票表';
COMMENT ON COLUMN public.tenant_invoice.status IS '状态: applied已申请 issued已开具 rejected已驳回 voided已作废';
COMMENT ON COLUMN public.tenant_invoice.invoice_no IS '发票号码';
COMMENT ON COLUMN public.tenant_invoice.issued_at IS '开具时间';
COMMENT ON COLUMN public.tenant_invoice.attachment_id IS '电子发票附件ID';
COMMENT ON COLUMN public.tenant_invoice.file_url IS '电子发票文件地址';

COMMENT ON TABLE public.tenant_order IS '租户订单表';
COMMENT ON COLUMN public.tenant_order.status IS '状态: 1待支付 2已支付 3已关闭';

COMMENT ON TABLE public.tenant_package IS '租户套餐表';
COMMENT ON COLUMN public.tenant_package.max_users IS '最大用户数，0=不限';
COMMENT ON COLUMN public.tenant_package.max_storage IS '最大存储空间(MB)，0=不限';
COMMENT ON COLUMN public.tenant_package.max_apps IS '最大应用数，0=不限';
COMMENT ON COLUMN public.tenant_package.menu_ids IS '可用菜单ID列表';
COMMENT ON COLUMN public.tenant_package.version IS '套餐版本号，菜单或配额变更时递增';
COMMENT ON COLUMN public.tenant_package.monthly_price_cents IS '套餐单月价格，单位分，0=免费或线下定价';

COMMENT ON TABLE public.tenant_package_sync_record IS '租户套餐菜单同步记录表';

COMMENT ON TABLE public.tenant_payment IS '租户支付流水表';

COMMENT ON TABLE public.tenant_payment_reconcile IS '租户支付对账记录表';

COMMENT ON TABLE public.tenant_quota IS '租户配额覆盖表';
COMMENT ON COLUMN public.tenant_quota.quota_key IS '配额项: max_users/max_storage/max_apps';
COMMENT ON COLUMN public.tenant_quota.quota_value IS '覆盖值，0=不限制';

COMMENT ON TABLE public.tenant_refund IS '租户退款记录表';

COMMENT ON TABLE public.tenant_renewal_record IS '租户续费记录表';
COMMENT ON COLUMN public.tenant_renewal_record.months IS '续费月数';
COMMENT ON COLUMN public.tenant_renewal_record.old_expire_at IS '续费前到期时间';
COMMENT ON COLUMN public.tenant_renewal_record.new_expire_at IS '续费后到期时间';

COMMENT ON TABLE public.tenant_schema_version IS '独立租户 schema 迁移版本表';
COMMENT ON COLUMN public.tenant_schema_version.tenant_id IS '租户ID';
COMMENT ON COLUMN public.tenant_schema_version.schema_name IS '租户 schema 名称';
COMMENT ON COLUMN public.tenant_schema_version.version IS '已应用的最新租户 schema 迁移版本';
COMMENT ON COLUMN public.tenant_schema_version.status IS '迁移状态: success/failed';
COMMENT ON COLUMN public.tenant_schema_version.error IS '最近一次迁移失败原因';

COMMENT ON TABLE public.tenant_subscription IS '租户订阅表';

COMMENT ON TABLE shared.admin_dept IS '部门表';
COMMENT ON COLUMN shared.admin_dept.pid IS '父级ID';
COMMENT ON COLUMN shared.admin_dept.level IS '层级深度';
COMMENT ON COLUMN shared.admin_dept.tree_path IS '关系路径';
COMMENT ON COLUMN shared.admin_dept.name IS '部门名称';
COMMENT ON COLUMN shared.admin_dept.leader IS '负责人';
COMMENT ON COLUMN shared.admin_dept.phone IS '联系电话';
COMMENT ON COLUMN shared.admin_dept.email IS '邮箱';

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

COMMENT ON TABLE shared.admin_notice IS '通知公告表';
COMMENT ON COLUMN shared.admin_notice.type IS '类型(1通知 2公告)';

COMMENT ON TABLE shared.admin_post IS '岗位表';
COMMENT ON COLUMN shared.admin_post.name IS '岗位名称';
COMMENT ON COLUMN shared.admin_post.code IS '岗位编码';

COMMENT ON TABLE shared.admin_role IS '角色表';
COMMENT ON COLUMN shared.admin_role.name IS '角色名称';
COMMENT ON COLUMN shared.admin_role.code IS '角色编码';
COMMENT ON COLUMN shared.admin_role.data_scope IS '数据范围(1全部 2本部门 3部门及下级 4仅本人)';

COMMENT ON TABLE shared.admin_role_menu IS '角色菜单关联表';

COMMENT ON TABLE shared.admin_user IS '用户表';
COMMENT ON COLUMN shared.admin_user.username IS '用户名';
COMMENT ON COLUMN shared.admin_user.password IS '密码';
COMMENT ON COLUMN shared.admin_user.real_name IS '真实姓名';
COMMENT ON COLUMN shared.admin_user.avatar IS '头像';
COMMENT ON COLUMN shared.admin_user.email IS '邮箱';
COMMENT ON COLUMN shared.admin_user.phone IS '手机号';
COMMENT ON COLUMN shared.admin_user.gender IS '性别(0未知 1男 2女)';
COMMENT ON COLUMN shared.admin_user.dept_id IS '部门ID';
COMMENT ON COLUMN shared.admin_user.post_ids IS '岗位ID列表(逗号分隔)';
COMMENT ON COLUMN shared.admin_user.must_change_password IS '是否要求用户下次登录后先修改密码';

COMMENT ON TABLE shared.admin_user_role IS '用户角色关联表';

COMMENT ON TABLE shared.cms_article IS 'CMS 文章表';

COMMENT ON TABLE shared.cms_block IS 'CMS 页面区块表';

COMMENT ON TABLE shared.cms_category IS 'CMS 内容分类表';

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

COMMENT ON TABLE shared.sys_app IS '租户应用表';

COMMENT ON TABLE shared.sys_attachment IS '附件表';

COMMENT ON TABLE shared.sys_attachment_delete_queue IS '附件远端对象延迟删除队列表';

COMMENT ON TABLE shared.sys_config IS '系统配置表';

COMMENT ON TABLE shared.sys_cron IS '定时任务表';

COMMENT ON TABLE shared.sys_cron_log IS '定时任务执行日志';

COMMENT ON TABLE shared.sys_dict_data IS '字典数据表';

COMMENT ON TABLE shared.sys_dict_type IS '字典类型表';
COMMENT ON COLUMN shared.sys_dict_type.name IS '字典名称';
COMMENT ON COLUMN shared.sys_dict_type.type IS '字典类型编码';

COMMENT ON TABLE shared.sys_log IS '操作日志表';

COMMENT ON TABLE shared.sys_login_log IS '登录日志表';

COMMENT ON TABLE shared.tenant_member IS '租户业务会员表';

COMMENT ON TABLE shared.tenant_member_level IS '租户会员等级表';

COMMENT ON TABLE shared.tenant_member_login_log IS '租户会员登录日志表';

COMMENT ON TABLE shared.tenant_member_points_log IS '租户会员积分流水表';

-- seed: public.tenant
INSERT INTO public.tenant (id, name, schema_mode, schema_name, db_host, status, remark, created_at, updated_at, package_id, contact_name, contact_phone, contact_email, domain, logo, theme, expire_at, grace_days, sort, created_by, updated_by, deleted_by, deleted_at, archive_status, archived_at, purge_after, system_name)
VALUES
  ('default', '默认租户', 'shared', 'shared', NULL, 1, NULL, NOW(), NOW(), NULL, NULL, NULL, NULL, NULL, NULL, '{}', NULL, 7, 0, NULL, NULL, NULL, NULL, 'active', NULL, NULL, '')
ON CONFLICT DO NOTHING;

-- seed: shared.admin_dept
INSERT INTO shared.admin_dept (id, tenant_id, pid, level, tree_path, name, leader, phone, email, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', 0, 1, '0/', '总部', '', '', '', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', 1, 2, '0/1/', '技术部', '', '', '', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', 1, 2, '0/1/', '市场部', '', '', '', 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL)
ON CONFLICT DO NOTHING;

-- seed: shared.admin_menu
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (100, 'default', 0, 1, '0/', 'Dashboard', 'Dashboard', '/dashboard', '', 'lucide:layout-dashboard', 1, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (101, 'default', 100, 2, '0/100/', 'Analytics', '分析页', '/analytics', '#/views/dashboard/analytics/index.vue', 'lucide:area-chart', 2, '', '', FALSE, TRUE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (102, 'default', 100, 2, '0/100/', 'Workspace', '工作台', '/workspace', '#/views/dashboard/workspace/index.vue', 'carbon:workspace', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (200, 'default', 0, 1, '0/', 'System', '系统管理', '/system', '', 'lucide:settings', 1, '', '', FALSE, FALSE, 1, 10, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (201, 'default', 200, 2, '0/200/', 'UserManagement', '用户管理', '/system/user', '#/views/system/user/index.vue', 'lucide:users', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (202, 'default', 200, 2, '0/200/', 'RoleManagement', '角色管理', '/system/role', '#/views/system/role/index.vue', 'lucide:shield', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (203, 'default', 200, 2, '0/200/', 'MenuManagement', '菜单管理', '/system/menu', '#/views/system/menu/index.vue', 'lucide:list-tree', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (204, 'default', 200, 2, '0/200/', 'DeptManagement', '部门管理', '/system/dept', '#/views/system/dept/index.vue', 'lucide:building-2', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (205, 'default', 200, 2, '0/200/', 'PostManagement', '岗位管理', '/system/post', '#/views/system/post/index.vue', 'lucide:briefcase', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (206, 'default', 200, 2, '0/200/', 'DictManagement', '字典管理', '/system/dict', '#/views/system/dict/index.vue', 'lucide:book-open', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (207, 'default', 200, 2, '0/200/', 'ConfigManagement', '系统配置', '/system/config', '#/views/system/config/index.vue', 'lucide:sliders-horizontal', 2, '', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (208, 'default', 200, 2, '0/200/', 'AttachmentManagement', '文件管理', '/system/attachment', '#/views/system/attachment/index.vue', 'lucide:paperclip', 2, '', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (209, 'default', 200, 2, '0/200/', 'CronManagement', '定时任务', '/system/cron', '#/views/system/cron/index.vue', 'lucide:clock', 2, '', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (210, 'default', 200, 2, '0/200/', 'NoticeManagement', '通知公告', '/system/notice', '#/views/system/notice/index.vue', 'lucide:bell', 2, '', '', FALSE, FALSE, 1, 10, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (300, 'default', 0, 1, '0/', 'Monitor', '系统监控', '/monitor', '', 'lucide:activity', 1, '', '', FALSE, FALSE, 1, 20, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (301, 'default', 300, 2, '0/300/', 'OnlineUser', '在线用户', '/monitor/online', '#/views/monitor/online/index.vue', 'lucide:users', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (302, 'default', 300, 2, '0/300/', 'ServerMonitor', '服务监控', '/monitor/server', '#/views/monitor/server/index.vue', 'lucide:server', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (303, 'default', 300, 2, '0/300/', 'OperLogManagement', '操作日志', '/monitor/oper-log', '#/views/system/oper-log/index.vue', 'lucide:file-text', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (304, 'default', 300, 2, '0/300/', 'LoginLogManagement', '登录日志', '/monitor/login-log', '#/views/system/login-log/index.vue', 'lucide:log-in', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (400, 'default', 0, 1, '0/', 'Tenant', '租户管理', '/tenant', '', 'lucide:building-2', 1, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (401, 'default', 400, 2, '0/400/', 'TenantPackage', '套餐管理', '/tenant/package', '#/views/tenant/package/index.vue', 'lucide:package', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (402, 'default', 400, 2, '0/400/', 'TenantList', '租户列表', '/tenant/list', '#/views/tenant/list/index.vue', 'lucide:list', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (403, 'default', 400, 2, '0/400/', 'TenantDetail', '租户详情', '/tenant/detail/:id', '#/views/tenant/detail/index.vue', '', 2, '', '', TRUE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (404, 'default', 400, 2, '0/400/', 'PlatformAudit', '平台审计', '/tenant/audit', '#/views/tenant/audit/index.vue', 'lucide:shield-check', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (405, 'default', 400, 2, '0/400/', 'TenantCommerce', '订阅订单', '/tenant/commerce', '#/views/tenant/commerce/index.vue', 'lucide:credit-card', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (406, 'default', 400, 2, '0/400/', 'TenantBackup', '备份恢复', '/tenant/backup', '#/views/tenant/backup/index.vue', 'lucide:archive-restore', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (500, 'default', 0, 1, '0/', 'DevTools', '开发工具', '/dev', '', 'lucide:code', 1, '', '', FALSE, FALSE, 1, 30, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (501, 'default', 500, 2, '0/500/', 'CodeGenerator', '代码生成', '/dev/gen', '#/views/dev/gen/index.vue', 'lucide:file-code', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (502, 'default', 500, 2, '0/500/', 'GenConfig', '生成配置', '/dev/gen/config/:id', '#/views/dev/gen/config.vue', '', 2, '', '', TRUE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (600, 'default', 0, 1, '0/', 'Member', '会员管理', '/member', '', 'lucide:users-round', 1, '', '', FALSE, FALSE, 1, 12, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (601, 'default', 600, 2, '0/600/', 'TenantMemberList', '会员列表', '/member/list', '#/views/member/list/index.vue', 'lucide:user-round', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (602, 'default', 600, 2, '0/600/', 'TenantMemberLevel', '会员等级', '/member/level', '#/views/member/level/index.vue', 'lucide:badge', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (603, 'default', 600, 2, '0/600/', 'TenantMemberPointsLog', '积分流水', '/member/points-log', '#/views/member/points-log/index.vue', 'lucide:coins', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (604, 'default', 600, 2, '0/600/', 'TenantMemberLoginLog', '会员登录日志', '/member/login-log', '#/views/member/login-log/index.vue', 'lucide:log-in', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (700, 'default', 0, 1, '0/', 'Content', '内容管理', '/cms', '', 'lucide:newspaper', 1, '', '', FALSE, FALSE, 1, 13, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (701, 'default', 700, 2, '0/700/', 'CmsCategory', '内容分类', '/cms/category', '#/views/cms/category/index.vue', 'lucide:folder-tree', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (702, 'default', 700, 2, '0/700/', 'CmsArticle', '文章管理', '/cms/article', '#/views/cms/article/index.vue', 'lucide:file-text', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (703, 'default', 700, 2, '0/700/', 'CmsBlock', '页面区块', '/cms/block', '#/views/cms/block/index.vue', 'lucide:layout-template', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (800, 'default', 0, 1, '0/', 'Ops', '运维管理', '/ops', '', 'lucide:server-cog', 1, '', '', FALSE, FALSE, 1, 21, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (801, 'default', 800, 2, '0/800/', 'OpsOverview', '运维总览', '/ops/overview', '#/views/ops/overview/index.vue', 'lucide:gauge', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (802, 'default', 800, 2, '0/800/', 'OpsCronLog', '任务日志', '/ops/cron-log', '#/views/ops/cron-log/index.vue', 'lucide:scroll-text', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (803, 'default', 800, 2, '0/800/', 'OpsMigration', '迁移状态', '/ops/migration', '#/views/ops/migration/index.vue', 'lucide:database-zap', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (804, 'default', 800, 2, '0/800/', 'OpsStorage', '存储状态', '/ops/storage', '#/views/ops/storage/index.vue', 'lucide:hard-drive', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1011, 'default', 101, 3, '0/100/101/', 'DashboardStatsView', '查看分析统计', '', '', '', 3, 'dashboard:stats:view', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2010, 'default', 201, 3, '0/200/201/', 'UserList', '查看用户', '', '', '', 3, 'system:user:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2011, 'default', 201, 3, '0/200/201/', 'UserAdd', '新增用户', '', '', '', 3, 'system:user:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2012, 'default', 201, 3, '0/200/201/', 'UserEdit', '编辑用户', '', '', '', 3, 'system:user:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2013, 'default', 201, 3, '0/200/201/', 'UserDelete', '删除用户', '', '', '', 3, 'system:user:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2014, 'default', 201, 3, '0/200/201/', 'UserResetPwd', '重置密码', '', '', '', 3, 'system:user:resetPwd', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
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
  (2070, 'default', 207, 3, '0/200/207/', 'ConfigList', '查看系统配置', '', '', '', 3, 'system:config:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2071, 'default', 207, 3, '0/200/207/', 'ConfigAdd', '新增系统配置', '', '', '', 3, 'system:config:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2072, 'default', 207, 3, '0/200/207/', 'ConfigEdit', '编辑系统配置', '', '', '', 3, 'system:config:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2073, 'default', 207, 3, '0/200/207/', 'ConfigDelete', '删除系统配置', '', '', '', 3, 'system:config:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2080, 'default', 208, 3, '0/200/208/', 'AttachmentList', '查看文件', '', '', '', 3, 'system:attachment:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2081, 'default', 208, 3, '0/200/208/', 'AttachmentUpload', '上传文件', '', '', '', 3, 'system:attachment:upload', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2082, 'default', 208, 3, '0/200/208/', 'AttachmentDelete', '删除文件', '', '', '', 3, 'system:attachment:delete', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2090, 'default', 209, 3, '0/200/209/', 'CronList', '查看定时任务', '', '', '', 3, 'system:cron:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2091, 'default', 209, 3, '0/200/209/', 'CronAdd', '新增定时任务', '', '', '', 3, 'system:cron:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2092, 'default', 209, 3, '0/200/209/', 'CronEdit', '编辑定时任务', '', '', '', 3, 'system:cron:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2093, 'default', 209, 3, '0/200/209/', 'CronDelete', '删除定时任务', '', '', '', 3, 'system:cron:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2094, 'default', 209, 3, '0/200/209/', 'CronStatus', '启停定时任务', '', '', '', 3, 'system:cron:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2100, 'default', 210, 3, '0/200/210/', 'NoticeList', '查看通知公告', '', '', '', 3, 'system:notice:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2101, 'default', 210, 3, '0/200/210/', 'NoticeAdd', '新增通知公告', '', '', '', 3, 'system:notice:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2102, 'default', 210, 3, '0/200/210/', 'NoticeEdit', '编辑通知公告', '', '', '', 3, 'system:notice:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2103, 'default', 210, 3, '0/200/210/', 'NoticeDelete', '删除通知公告', '', '', '', 3, 'system:notice:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2104, 'default', 210, 3, '0/200/210/', 'NoticeStatus', '启停通知公告', '', '', '', 3, 'system:notice:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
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
  (4041, 'default', 404, 3, '0/400/404/', 'PlatformAuditList', '查看平台审计', '', '', '', 3, 'platform:audit:list', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4051, 'default', 405, 3, '0/400/405/', 'TenantCommerceList', '查看商业化数据', '', '', '', 3, 'tenant:commerce:list', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4052, 'default', 405, 3, '0/400/405/', 'TenantCommerceOrder', '创建订单', '', '', '', 3, 'tenant:commerce:order', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4053, 'default', 405, 3, '0/400/405/', 'TenantCommercePay', '确认支付', '', '', '', 3, 'tenant:commerce:pay', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4054, 'default', 405, 3, '0/400/405/', 'TenantCommerceInvoice', '发票管理', '', '', '', 3, 'tenant:commerce:invoice', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4055, 'default', 405, 3, '0/400/405/', 'TenantCommerceContract', '合同管理', '', '', '', 3, 'tenant:commerce:contract', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (4056, 'default', 405, 3, '0/400/405/', 'TenantCommerceConfig', '支付配置', '', '', '', 3, 'tenant:commerce:config', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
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
  (6020, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelList', '查看会员等级', '', '', '', 3, 'member:level:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6021, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelAdd', '新增会员等级', '', '', '', 3, 'member:level:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6022, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelEdit', '编辑会员等级', '', '', '', 3, 'member:level:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6023, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelDelete', '删除会员等级', '', '', '', 3, 'member:level:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6030, 'default', 603, 3, '0/600/603/', 'TenantMemberPointsLogList', '查看积分流水', '', '', '', 3, 'member:points-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (6040, 'default', 604, 3, '0/600/604/', 'TenantMemberLoginLogList', '查看会员登录日志', '', '', '', 3, 'member:login-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7010, 'default', 701, 3, '0/700/701/', 'CmsCategoryList', '查看内容分类', '', '', '', 3, 'cms:category:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7011, 'default', 701, 3, '0/700/701/', 'CmsCategoryAdd', '新增内容分类', '', '', '', 3, 'cms:category:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7012, 'default', 701, 3, '0/700/701/', 'CmsCategoryEdit', '编辑内容分类', '', '', '', 3, 'cms:category:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7013, 'default', 701, 3, '0/700/701/', 'CmsCategoryDelete', '删除内容分类', '', '', '', 3, 'cms:category:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7020, 'default', 702, 3, '0/700/702/', 'CmsArticleList', '查看文章', '', '', '', 3, 'cms:article:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7021, 'default', 702, 3, '0/700/702/', 'CmsArticleAdd', '新增文章', '', '', '', 3, 'cms:article:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7022, 'default', 702, 3, '0/700/702/', 'CmsArticleEdit', '编辑文章', '', '', '', 3, 'cms:article:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7023, 'default', 702, 3, '0/700/702/', 'CmsArticleDelete', '删除文章', '', '', '', 3, 'cms:article:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7030, 'default', 703, 3, '0/700/703/', 'CmsBlockList', '查看页面区块', '', '', '', 3, 'cms:block:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7031, 'default', 703, 3, '0/700/703/', 'CmsBlockAdd', '新增页面区块', '', '', '', 3, 'cms:block:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7032, 'default', 703, 3, '0/700/703/', 'CmsBlockEdit', '编辑页面区块', '', '', '', 3, 'cms:block:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (7033, 'default', 703, 3, '0/700/703/', 'CmsBlockDelete', '删除页面区块', '', '', '', 3, 'cms:block:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (8010, 'default', 801, 3, '0/800/801/', 'OpsOverviewView', '查看运维总览', '', '', '', 3, 'ops:overview:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (8020, 'default', 802, 3, '0/800/802/', 'OpsCronLogList', '查看任务日志', '', '', '', 3, 'ops:cron-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (8030, 'default', 803, 3, '0/800/803/', 'OpsMigrationList', '查看迁移状态', '', '', '', 3, 'ops:migration:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (8040, 'default', 804, 3, '0/800/804/', 'OpsStorageList', '查看存储状态', '', '', '', 3, 'ops:storage:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL)
ON CONFLICT DO NOTHING;

-- seed: shared.admin_post
INSERT INTO shared.admin_post (id, tenant_id, name, code, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', '总经理', 'ceo', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', '技术总监', 'cto', 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', '开发工程师', 'dev', 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL)
ON CONFLICT DO NOTHING;

-- seed: shared.admin_role
INSERT INTO shared.admin_role (id, tenant_id, name, code, data_scope, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', '超级管理员', 'super', 1, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', '管理员', 'admin', 1, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', '普通用户', 'user', 4, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL)
ON CONFLICT DO NOTHING;

-- seed: shared.admin_role_menu
INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10001, 'default', 1, 100, NOW()),
  (10002, 'default', 1, 101, NOW()),
  (10003, 'default', 1, 102, NOW()),
  (10004, 'default', 1, 200, NOW()),
  (10005, 'default', 1, 201, NOW()),
  (10006, 'default', 1, 2011, NOW()),
  (10007, 'default', 1, 2012, NOW()),
  (10008, 'default', 1, 2013, NOW()),
  (10009, 'default', 1, 2014, NOW()),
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
  (11017, 'default', 1, 2064, NOW()),
  (11018, 'default', 1, 2065, NOW()),
  (11019, 'default', 1, 2066, NOW()),
  (11020, 'default', 1, 2067, NOW()),
  (11021, 'default', 1, 2068, NOW()),
  (11022, 'default', 1, 2071, NOW()),
  (11023, 'default', 1, 2072, NOW()),
  (11024, 'default', 1, 2073, NOW()),
  (11025, 'default', 1, 2081, NOW()),
  (11026, 'default', 1, 2082, NOW()),
  (11027, 'default', 1, 2091, NOW()),
  (11028, 'default', 1, 2092, NOW()),
  (11029, 'default', 1, 2093, NOW()),
  (11030, 'default', 1, 2094, NOW()),
  (11031, 'default', 1, 2101, NOW()),
  (11032, 'default', 1, 2102, NOW()),
  (11033, 'default', 1, 2103, NOW()),
  (11034, 'default', 1, 2104, NOW()),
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
  (12022, 'default', 1, 5010, NOW()),
  (12023, 'default', 1, 5015, NOW()),
  (12024, 'default', 1, 5016, NOW()),
  (13000, 'default', 1, 600, NOW()),
  (13001, 'default', 1, 601, NOW()),
  (13002, 'default', 1, 602, NOW()),
  (13003, 'default', 1, 603, NOW()),
  (13004, 'default', 1, 604, NOW()),
  (13005, 'default', 1, 700, NOW()),
  (13006, 'default', 1, 701, NOW()),
  (13007, 'default', 1, 702, NOW()),
  (13008, 'default', 1, 703, NOW()),
  (13009, 'default', 1, 800, NOW()),
  (13010, 'default', 1, 801, NOW()),
  (13011, 'default', 1, 802, NOW()),
  (13012, 'default', 1, 803, NOW()),
  (13013, 'default', 1, 804, NOW()),
  (13014, 'default', 1, 6010, NOW()),
  (13015, 'default', 1, 6011, NOW()),
  (13016, 'default', 1, 6012, NOW()),
  (13017, 'default', 1, 6013, NOW()),
  (13018, 'default', 1, 6014, NOW()),
  (13019, 'default', 1, 6015, NOW()),
  (13020, 'default', 1, 6016, NOW()),
  (13021, 'default', 1, 6020, NOW()),
  (13022, 'default', 1, 6021, NOW()),
  (13023, 'default', 1, 6022, NOW()),
  (13024, 'default', 1, 6023, NOW()),
  (13025, 'default', 1, 6030, NOW()),
  (13026, 'default', 1, 6040, NOW()),
  (13027, 'default', 1, 7010, NOW()),
  (13028, 'default', 1, 7011, NOW()),
  (13029, 'default', 1, 7012, NOW()),
  (13030, 'default', 1, 7013, NOW()),
  (13031, 'default', 1, 7020, NOW()),
  (13032, 'default', 1, 7021, NOW()),
  (13033, 'default', 1, 7022, NOW()),
  (13034, 'default', 1, 7023, NOW()),
  (13035, 'default', 1, 7030, NOW()),
  (13036, 'default', 1, 7031, NOW()),
  (13037, 'default', 1, 7032, NOW()),
  (13038, 'default', 1, 7033, NOW()),
  (13039, 'default', 1, 8010, NOW()),
  (13040, 'default', 1, 8020, NOW()),
  (13041, 'default', 1, 8030, NOW()),
  (13042, 'default', 1, 8040, NOW())
ON CONFLICT DO NOTHING;

-- seed: shared.admin_user
INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, avatar, email, phone, gender, dept_id, post_ids, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at, must_change_password)
VALUES
  (1, 'default', 'admin', '$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC', 'Admin', '', '', '', 0, 0, '', 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL, FALSE),
  (2, 'default', 'operator', '$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC', 'Operator', '', '', '', 0, 0, '', 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL, FALSE)
ON CONFLICT DO NOTHING;

-- seed: shared.admin_user_role
INSERT INTO shared.admin_user_role (id, tenant_id, user_id, role_id, created_at)
VALUES
  (1, 'default', 1, 1, NOW()),
  (2, 'default', 2, 2, NOW())
ON CONFLICT DO NOTHING;

-- seed: shared.cms_block
INSERT INTO shared.cms_block (id, tenant_id, page_slug, code, title, subtitle, content, image, link_url, extra, status, sort, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (720001, 'default', 'home', 'hero', 'Vogo SaaS 管理平台', '一套可租户化授权的后台、官网和会员系统', '用统一租户模型管理后台、官网内容、会员和运维能力。', '', '/auth/login', '{}', 1, 1, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (720002, 'default', 'home', 'features', '核心能力', '租户、权限、支付、CMS、会员、运维一体化', '适合快速搭建可商业化交付的 SaaS 后台。', '', '', '{}', 1, 2, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (720003, 'default', 'home', 'pricing', '灵活套餐', '按应用能力和资源配额授权给租户', '平台管理能力保留给平台租户，业务能力可授权给普通租户。', '', '', '{}', 1, 3, NULL, NULL, NULL, NOW(), NOW(), NULL)
ON CONFLICT DO NOTHING;

-- seed: shared.cms_page
INSERT INTO shared.cms_page (id, tenant_id, title, slug, status, seo_title, seo_keywords, seo_description, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (710001, 'default', '首页', 'home', 1, 'Vogo SaaS 平台', '', 'Vogo SaaS 多租户后台管理系统', NULL, NULL, NULL, NOW(), NOW(), NULL)
ON CONFLICT DO NOTHING;

-- seed: shared.sys_cron
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, misfire_policy, concurrent, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (801, 'default', '租户到期检查', 'tenant', 'tenant_expire_check', '0 0 0 * * *', 0, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (802, 'default', '租户到期通知', 'tenant', 'tenant_expire_notify', '0 0 9 * * *', 0, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (803, 'default', '附件远端对象延迟删除', 'system', 'attachment_delete_queue', '0 */10 * * * *', 0, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL)
ON CONFLICT DO NOTHING;

-- seed: shared.tenant_member_level
INSERT INTO shared.tenant_member_level (id, tenant_id, name, code, points_min, discount, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (610001, 'default', '普通会员', 'normal', 0, '1.00', 1, 1, '', NULL, NULL, NULL, NOW(), NOW(), NULL)
ON CONFLICT DO NOTHING;

COMMIT;
