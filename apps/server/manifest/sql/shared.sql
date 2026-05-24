-- ============================================
-- Vogo 后台管理系统 - shared schema 当前态初始化脚本
-- 生成日期: 2026-05-18
-- 说明: 当前线上一次性建库快照，不包含历史迁移过程。
-- ============================================

BEGIN;

CREATE SCHEMA IF NOT EXISTS shared;

SELECT set_config('app.tenant_id', 'default', false);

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
    data_scope smallint DEFAULT 3,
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
-- shared.admin_role_dept
CREATE TABLE shared.admin_role_dept (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    role_id bigint NOT NULL,
    dept_id bigint NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT admin_role_dept_pkey PRIMARY KEY (id)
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
-- shared.admin_user_data_scope
CREATE TABLE shared.admin_user_data_scope (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    user_id bigint NOT NULL,
    dept_id bigint NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now(),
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
    remark text DEFAULT ''::text NOT NULL,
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
    sort integer DEFAULT 0,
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
-- shared.sys_rule_set
CREATE TABLE shared.sys_rule_set (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    scope character varying(16) DEFAULT 'tenant'::character varying NOT NULL,
    name character varying(128) NOT NULL,
    code character varying(128) NOT NULL,
    scene character varying(32) DEFAULT 'risk'::character varying NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_rule_set_pkey PRIMARY KEY (id)
);
-- shared.sys_rule
CREATE TABLE shared.sys_rule (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    set_id bigint DEFAULT 0 NOT NULL,
    scope character varying(16) DEFAULT 'tenant'::character varying NOT NULL,
    name character varying(128) NOT NULL,
    code character varying(128) DEFAULT ''::character varying NOT NULL,
    event_type character varying(128) NOT NULL,
    decision_type character varying(32) DEFAULT 'event'::character varying NOT NULL,
    decision character varying(16) DEFAULT 'allow'::character varying NOT NULL,
    condition_expression text DEFAULT 'true'::text NOT NULL,
    condition_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    priority integer DEFAULT 0 NOT NULL,
    stop_on_match boolean DEFAULT false NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_rule_pkey PRIMARY KEY (id)
);
-- shared.sys_rule_action
CREATE TABLE shared.sys_rule_action (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    rule_id bigint NOT NULL,
    action_type character varying(64) NOT NULL,
    action_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_rule_action_pkey PRIMARY KEY (id)
);
-- shared.sys_data_integration_field_template
CREATE TABLE shared.sys_data_integration_field_template (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    scope character varying(16) DEFAULT 'tenant'::character varying NOT NULL,
    event_type character varying(128) NOT NULL,
    title character varying(128) NOT NULL,
    fields jsonb DEFAULT '[]'::jsonb NOT NULL,
    examples jsonb DEFAULT '[]'::jsonb NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_data_integration_field_template_pkey PRIMARY KEY (id)
);
-- shared.sys_rule_action_definition
CREATE TABLE shared.sys_rule_action_definition (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    scope character varying(16) DEFAULT 'tenant'::character varying NOT NULL,
    action_type character varying(128) NOT NULL,
    executor_type character varying(64) NOT NULL,
    action_group character varying(64) DEFAULT 'custom'::character varying NOT NULL,
    title character varying(128) NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    async_only boolean DEFAULT false NOT NULL,
    param_schema jsonb DEFAULT '{}'::jsonb NOT NULL,
    config_schema jsonb DEFAULT '{}'::jsonb NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_rule_action_definition_pkey PRIMARY KEY (id)
);
-- shared.sys_rule_execution_log
CREATE TABLE shared.sys_rule_execution_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    rule_id bigint,
    event_type character varying(128) DEFAULT ''::character varying NOT NULL,
    decision character varying(16) DEFAULT 'allow'::character varying NOT NULL,
    matched boolean DEFAULT false NOT NULL,
    input jsonb DEFAULT '{}'::jsonb NOT NULL,
    output jsonb DEFAULT '{}'::jsonb NOT NULL,
    action_result jsonb DEFAULT '[]'::jsonb NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    duration integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT sys_rule_execution_log_pkey PRIMARY KEY (id)
);
-- shared.sys_rule_event_queue
CREATE TABLE shared.sys_rule_event_queue (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    event_type character varying(128) NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(16) DEFAULT 'pending'::character varying NOT NULL,
    retry_count integer DEFAULT 0 NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    scheduled_at timestamp with time zone DEFAULT now(),
    processed_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    CONSTRAINT sys_rule_event_queue_pkey PRIMARY KEY (id)
);
-- shared.sys_data_integration_source
CREATE TABLE shared.sys_data_integration_source (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(128) NOT NULL,
    code character varying(128) NOT NULL,
    source_type character varying(32) NOT NULL,
    config jsonb DEFAULT '{}'::jsonb NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_data_integration_source_pkey PRIMARY KEY (id)
);
-- shared.sys_data_integration_clean_task
CREATE TABLE shared.sys_data_integration_clean_task (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    source_id bigint NOT NULL,
    name character varying(128) NOT NULL,
    code character varying(128) NOT NULL,
    event_type character varying(128) NOT NULL,
    config jsonb DEFAULT '{}'::jsonb NOT NULL,
    clean_enabled boolean DEFAULT false NOT NULL,
    clean_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    clean_error_policy character varying(16) DEFAULT 'skip'::character varying NOT NULL,
    dispatch_config jsonb DEFAULT '{"targets":[{"type":"strategy_engine","enabled":true}],"mode":"parallel","failurePolicy":"continue"}'::jsonb NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_data_integration_clean_task_pkey PRIMARY KEY (id)
);
-- shared.sys_data_integration_sink
CREATE TABLE shared.sys_data_integration_sink (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    name character varying(128) NOT NULL,
    code character varying(128) NOT NULL,
    sink_type character varying(32) NOT NULL,
    config jsonb DEFAULT '{}'::jsonb NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_data_integration_sink_pkey PRIMARY KEY (id)
);
-- shared.sys_data_integration_clean_log
CREATE TABLE shared.sys_data_integration_clean_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    source_id bigint DEFAULT 0 NOT NULL,
    source_code character varying(128) DEFAULT ''::character varying NOT NULL,
    event_type character varying(128) DEFAULT ''::character varying NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    decision character varying(16) DEFAULT ''::character varying NOT NULL,
    matched_rule_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    status character varying(16) DEFAULT 'success'::character varying NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT sys_data_integration_clean_log_pkey PRIMARY KEY (id)
);
-- shared.sys_rule_output_log
CREATE TABLE shared.sys_rule_output_log (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    sink_id bigint DEFAULT 0 NOT NULL,
    sink_code character varying(128) DEFAULT ''::character varying NOT NULL,
    sink_type character varying(32) DEFAULT ''::character varying NOT NULL,
    event_type character varying(128) DEFAULT ''::character varying NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(16) DEFAULT 'success'::character varying NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT sys_rule_output_log_pkey PRIMARY KEY (id)
);
-- shared.sys_security_event
CREATE TABLE shared.sys_security_event (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    event_type character varying(128) DEFAULT ''::character varying NOT NULL,
    attack_type character varying(64) DEFAULT ''::character varying NOT NULL,
    risk_level character varying(16) DEFAULT 'low'::character varying NOT NULL,
    risk_score integer DEFAULT 0 NOT NULL,
    source_ip character varying(64) DEFAULT ''::character varying NOT NULL,
    username character varying(64) DEFAULT ''::character varying NOT NULL,
    user_id bigint DEFAULT 0,
    path character varying(512) DEFAULT ''::character varying NOT NULL,
    method character varying(16) DEFAULT ''::character varying NOT NULL,
    user_agent character varying(512) DEFAULT ''::character varying NOT NULL,
    evidence jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(16) DEFAULT 'open'::character varying NOT NULL,
    matched_rule_id bigint DEFAULT 0,
    handled_by bigint DEFAULT 0,
    handled_remark text DEFAULT ''::text NOT NULL,
    handled_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now(),
    CONSTRAINT sys_security_event_pkey PRIMARY KEY (id)
);
-- shared.sys_security_ip_block
CREATE TABLE shared.sys_security_ip_block (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    ip character varying(64) NOT NULL,
    reason character varying(255) DEFAULT ''::character varying NOT NULL,
    source character varying(32) DEFAULT 'manual'::character varying NOT NULL,
    expires_at timestamp with time zone,
    status smallint DEFAULT 1 NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_security_ip_block_pkey PRIMARY KEY (id)
);
-- shared.sys_security_account_lock
CREATE TABLE shared.sys_security_account_lock (
    id bigint NOT NULL,
    tenant_id character varying(32) DEFAULT 'default'::character varying NOT NULL,
    username character varying(64) DEFAULT ''::character varying NOT NULL,
    user_id bigint DEFAULT 0,
    reason character varying(255) DEFAULT ''::character varying NOT NULL,
    expires_at timestamp with time zone,
    status smallint DEFAULT 1 NOT NULL,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    CONSTRAINT sys_security_account_lock_pkey PRIMARY KEY (id)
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
-- shared.admin_role_dept indexes
CREATE INDEX idx_admin_role_dept_dept_id ON shared.admin_role_dept USING btree (dept_id);
CREATE INDEX idx_admin_role_dept_role_id ON shared.admin_role_dept USING btree (role_id);
CREATE INDEX idx_admin_role_dept_tenant_id ON shared.admin_role_dept USING btree (tenant_id);
CREATE UNIQUE INDEX uk_admin_role_dept ON shared.admin_role_dept USING btree (tenant_id, role_id, dept_id);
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
-- shared.admin_user_data_scope indexes
CREATE INDEX idx_admin_user_data_scope_dept_id ON shared.admin_user_data_scope USING btree (dept_id);
CREATE INDEX idx_admin_user_data_scope_tenant_id ON shared.admin_user_data_scope USING btree (tenant_id);
CREATE INDEX idx_admin_user_data_scope_user_id ON shared.admin_user_data_scope USING btree (user_id);
CREATE UNIQUE INDEX uk_admin_user_data_scope ON shared.admin_user_data_scope USING btree (tenant_id, user_id, dept_id);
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
-- shared.app_config indexes
CREATE UNIQUE INDEX uk_app_config_key ON shared.app_config USING btree (config_key) WHERE (deleted_at IS NULL);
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
-- shared.sys_rule_set indexes
CREATE INDEX idx_sys_rule_set_tenant_scene ON shared.sys_rule_set USING btree (tenant_id, scene, status);
CREATE UNIQUE INDEX uk_sys_rule_set_code ON shared.sys_rule_set USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
-- shared.sys_rule indexes
CREATE INDEX idx_sys_rule_set_id ON shared.sys_rule USING btree (tenant_id, set_id);
CREATE INDEX idx_sys_rule_tenant_event ON shared.sys_rule USING btree (tenant_id, event_type, status);
CREATE INDEX idx_sys_rule_priority ON shared.sys_rule USING btree (priority);
CREATE UNIQUE INDEX uk_sys_rule_code ON shared.sys_rule USING btree (tenant_id, code) WHERE ((deleted_at IS NULL) AND ((code)::text <> ''::text));
-- shared.sys_rule_action indexes
CREATE INDEX idx_sys_rule_action_rule ON shared.sys_rule_action USING btree (tenant_id, rule_id);
-- shared.sys_data_integration_field_template indexes
CREATE INDEX idx_sys_data_integration_field_template_type ON shared.sys_data_integration_field_template USING btree (tenant_id, event_type, status);
CREATE UNIQUE INDEX uk_sys_data_integration_field_template_type ON shared.sys_data_integration_field_template USING btree (tenant_id, event_type) WHERE (deleted_at IS NULL);
-- shared.sys_rule_action_definition indexes
CREATE INDEX idx_sys_rule_action_definition_group ON shared.sys_rule_action_definition USING btree (tenant_id, action_group, status);
CREATE UNIQUE INDEX uk_sys_rule_action_definition_type ON shared.sys_rule_action_definition USING btree (tenant_id, action_type) WHERE (deleted_at IS NULL);
-- shared.sys_rule_execution_log indexes
CREATE INDEX idx_sys_rule_execution_log_created ON shared.sys_rule_execution_log USING btree (tenant_id, created_at);
CREATE INDEX idx_sys_rule_execution_log_rule ON shared.sys_rule_execution_log USING btree (tenant_id, rule_id);
-- shared.sys_rule_event_queue indexes
CREATE INDEX idx_sys_rule_event_queue_status ON shared.sys_rule_event_queue USING btree (status, scheduled_at);
CREATE INDEX idx_sys_rule_event_queue_tenant ON shared.sys_rule_event_queue USING btree (tenant_id);
-- shared.sys_data_integration_source indexes
CREATE INDEX idx_sys_data_integration_source_type ON shared.sys_data_integration_source USING btree (tenant_id, source_type, status);
CREATE UNIQUE INDEX uk_sys_data_integration_source_code ON shared.sys_data_integration_source USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
-- shared.sys_data_integration_clean_task indexes
CREATE INDEX idx_sys_data_integration_clean_task_source ON shared.sys_data_integration_clean_task USING btree (tenant_id, source_id, status);
CREATE INDEX idx_sys_data_integration_clean_task_event ON shared.sys_data_integration_clean_task USING btree (tenant_id, event_type, status);
CREATE UNIQUE INDEX uk_sys_data_integration_clean_task_code ON shared.sys_data_integration_clean_task USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
-- shared.sys_data_integration_sink indexes
CREATE INDEX idx_sys_data_integration_sink_type ON shared.sys_data_integration_sink USING btree (tenant_id, sink_type, status);
CREATE UNIQUE INDEX uk_sys_data_integration_sink_code ON shared.sys_data_integration_sink USING btree (tenant_id, code) WHERE (deleted_at IS NULL);
-- shared.sys_data_integration_clean_log indexes
CREATE INDEX idx_sys_data_integration_clean_log_created ON shared.sys_data_integration_clean_log USING btree (tenant_id, created_at);
CREATE INDEX idx_sys_data_integration_clean_log_source ON shared.sys_data_integration_clean_log USING btree (tenant_id, source_code, event_type);
-- shared.sys_rule_output_log indexes
CREATE INDEX idx_sys_rule_output_log_created ON shared.sys_rule_output_log USING btree (tenant_id, created_at);
CREATE INDEX idx_sys_rule_output_log_source ON shared.sys_rule_output_log USING btree (tenant_id, sink_code, status);
-- shared.sys_security_event indexes
CREATE INDEX idx_sys_security_event_attack ON shared.sys_security_event USING btree (tenant_id, attack_type);
CREATE INDEX idx_sys_security_event_created ON shared.sys_security_event USING btree (tenant_id, created_at);
CREATE INDEX idx_sys_security_event_ip ON shared.sys_security_event USING btree (tenant_id, source_ip);
CREATE INDEX idx_sys_security_event_status ON shared.sys_security_event USING btree (tenant_id, status);
-- shared.sys_security_ip_block indexes
CREATE UNIQUE INDEX uk_sys_security_ip_block ON shared.sys_security_ip_block USING btree (tenant_id, ip) WHERE (deleted_at IS NULL);
-- shared.sys_security_account_lock indexes
CREATE INDEX idx_sys_security_account_lock_user ON shared.sys_security_account_lock USING btree (tenant_id, username);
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
ALTER TABLE shared.admin_role_dept ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_role_dept ON shared.admin_role_dept USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_role_dept FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.admin_user ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_admin_user ON shared.admin_user USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.admin_user FORCE ROW LEVEL SECURITY;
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

ALTER TABLE shared.sys_rule_set ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_rule_set ON shared.sys_rule_set USING ((((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text) OR (((scope)::text = 'platform'::text) AND ((tenant_id)::text = 'default'::text))));
ALTER TABLE shared.sys_rule_set FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_rule ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_rule ON shared.sys_rule USING ((((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text) OR (((scope)::text = 'platform'::text) AND ((tenant_id)::text = 'default'::text))));
ALTER TABLE shared.sys_rule FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_rule_action ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_rule_action ON shared.sys_rule_action USING ((((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text) OR ((tenant_id)::text = 'default'::text)));
ALTER TABLE shared.sys_rule_action FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_data_integration_field_template ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_data_integration_field_template ON shared.sys_data_integration_field_template USING ((((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text) OR (((scope)::text = 'platform'::text) AND ((tenant_id)::text = 'default'::text))));
ALTER TABLE shared.sys_data_integration_field_template FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_rule_action_definition ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_rule_action_definition ON shared.sys_rule_action_definition USING ((((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text) OR (((scope)::text = 'platform'::text) AND ((tenant_id)::text = 'default'::text))));
ALTER TABLE shared.sys_rule_action_definition FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_rule_execution_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_rule_execution_log ON shared.sys_rule_execution_log USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_rule_execution_log FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_rule_event_queue ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_rule_event_queue ON shared.sys_rule_event_queue USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_rule_event_queue FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_data_integration_source ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_data_integration_source ON shared.sys_data_integration_source USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_data_integration_source FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_data_integration_clean_task ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_data_integration_clean_task ON shared.sys_data_integration_clean_task USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_data_integration_clean_task FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_data_integration_sink ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_data_integration_sink ON shared.sys_data_integration_sink USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_data_integration_sink FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_data_integration_clean_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_data_integration_clean_log ON shared.sys_data_integration_clean_log USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_data_integration_clean_log FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_rule_output_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_rule_output_log ON shared.sys_rule_output_log USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_rule_output_log FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_security_event ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_security_event ON shared.sys_security_event USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_security_event FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_security_ip_block ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_security_ip_block ON shared.sys_security_ip_block USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_security_ip_block FORCE ROW LEVEL SECURITY;
ALTER TABLE shared.sys_security_account_lock ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation_sys_security_account_lock ON shared.sys_security_account_lock USING (((tenant_id)::text = ((current_setting('app.tenant_id'::text, true))::character varying)::text));
ALTER TABLE shared.sys_security_account_lock FORCE ROW LEVEL SECURITY;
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
COMMENT ON TABLE shared.admin_role_dept IS '角色可见部门数据权限表';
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
COMMENT ON TABLE shared.admin_user_data_scope IS '用户可见部门数据权限表';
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
COMMENT ON TABLE shared.app_config IS '应用配置表';
COMMENT ON TABLE shared.sys_cron IS '定时任务表';
COMMENT ON TABLE shared.sys_cron_log IS '定时任务执行日志';
COMMENT ON TABLE shared.sys_dict_data IS '字典数据表';
COMMENT ON TABLE shared.sys_dict_type IS '字典类型表';
COMMENT ON COLUMN shared.sys_dict_type.name IS '字典名称';
COMMENT ON COLUMN shared.sys_dict_type.type IS '字典类型编码';
COMMENT ON TABLE shared.sys_log IS '操作日志表';
COMMENT ON TABLE shared.sys_login_log IS '登录日志表';
COMMENT ON TABLE shared.sys_rule_set IS '策略引擎策略集表';
COMMENT ON TABLE shared.sys_rule IS '策略引擎策略表';
COMMENT ON TABLE shared.sys_rule_action IS '策略引擎动作表';
COMMENT ON TABLE shared.sys_data_integration_field_template IS '数据集成字段模板表';
COMMENT ON TABLE shared.sys_rule_action_definition IS '策略引擎动作定义表';
COMMENT ON TABLE shared.sys_rule_execution_log IS '策略执行日志表';
COMMENT ON TABLE shared.sys_rule_event_queue IS '策略异步事件队列表';
COMMENT ON TABLE shared.sys_data_integration_source IS '数据集成数据源表';
COMMENT ON TABLE shared.sys_data_integration_clean_task IS '数据集成数据清洗任务表';
COMMENT ON COLUMN shared.sys_data_integration_clean_task.clean_enabled IS '是否启用数据清洗';
COMMENT ON COLUMN shared.sys_data_integration_clean_task.clean_config IS '数据清洗可视化配置';
COMMENT ON COLUMN shared.sys_data_integration_clean_task.clean_error_policy IS '清洗失败策略: skip=记录失败并跳过 keep_raw=输出原始数据到下游 stop_task=停止任务';
COMMENT ON COLUMN shared.sys_data_integration_clean_task.dispatch_config IS '清洗后多下游分发配置';
COMMENT ON TABLE shared.sys_data_integration_sink IS '数据集成输出目标表';
COMMENT ON TABLE shared.sys_data_integration_clean_log IS '数据集成清洗日志表';
COMMENT ON TABLE shared.sys_rule_output_log IS '策略引擎输出日志表';
COMMENT ON TABLE shared.sys_security_event IS '安全攻击检测事件表';
COMMENT ON TABLE shared.sys_security_ip_block IS '安全 IP 封禁表';
COMMENT ON TABLE shared.sys_security_account_lock IS '安全账号锁定表';
COMMENT ON TABLE shared.tenant_member IS '租户业务会员表';
COMMENT ON TABLE shared.tenant_member_level IS '租户会员等级表';
COMMENT ON TABLE shared.tenant_member_login_log IS '租户会员登录日志表';
COMMENT ON TABLE shared.tenant_member_points_log IS '租户会员积分流水表';
-- seed: shared.admin_dept
INSERT INTO shared.admin_dept (id, tenant_id, pid, level, tree_path, name, leader, phone, email, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', 0, 1, '0/', '总部', '', '', '', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', 1, 2, '0/1/', '技术部', '', '', '', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', 1, 2, '0/1/', '市场部', '', '', '', 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.sys_config
INSERT INTO shared.sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (120001, 'default', 'basic', '平台名称', 'site.name', 'Vogo SaaS 平台', 'string', 1, 1, '用于后台标题和默认展示', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120002, 'default', 'basic', '显示后台入口', 'site.adminEntryEnabled', 'true', 'boolean', 1, 2, '官网是否展示后台入口', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120003, 'default', 'basic', '默认首页路径', 'tenant.defaultHomePath', '/dashboard/analytics', 'string', 1, 3, '后台登录后的默认首页', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120004, 'default', 'basic', '维护模式', 'system.maintenance.enabled', 'false', 'boolean', 1, 4, '是否进入系统维护状态', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120005, 'default', 'basic', '维护提示文案', 'system.maintenance.message', '系统维护中，请稍后再试', 'textarea', 1, 5, '维护模式对用户展示的提示', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120006, 'default', 'basic', '系统时区', 'system.timezone', 'Asia/Shanghai', 'string', 1, 6, '系统默认时区', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120021, 'default', 'auth', '访问令牌有效分钟数', 'auth.accessTokenExpireMinutes', '120', 'number', 1, 1, '后台访问令牌有效时间', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120022, 'default', 'auth', '刷新令牌有效天数', 'auth.refreshTokenExpireDays', '7', 'number', 1, 2, '后台刷新令牌有效时间', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120023, 'default', 'auth', '单账号仅保留一个会话', 'auth.singleSessionOnly', 'false', 'boolean', 1, 3, '启用后同一账号新登录会挤下旧会话', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120024, 'default', 'auth', '启用登录滑块验证', 'auth.loginCaptchaEnabled', 'true', 'boolean', 1, 4, '后台登录是否启用滑块验证', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120025, 'default', 'auth', '允许记住账号', 'auth.rememberAccountEnabled', 'true', 'boolean', 1, 5, '后台登录页是否允许记住账号', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120011, 'default', 'security', '登录失败锁定次数', 'security.login.maxFailedAttempts', '5', 'number', 1, 1, '同一账号连续失败达到该次数后进入锁定流程', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120012, 'default', 'security', '账号锁定分钟数', 'security.login.lockMinutes', '30', 'number', 1, 2, '登录失败触发锁定后的默认锁定时间', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120013, 'default', 'security', '阻断高风险请求', 'security.request.blockHighRisk', 'true', 'boolean', 1, 3, '安全检测命中高风险后是否直接阻断', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120014, 'default', 'security', '重置后强制改密', 'security.password.forceChangeOnReset', 'true', 'boolean', 1, 4, '管理员重置密码后要求用户首次登录修改密码', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120015, 'default', 'security', '默认封禁分钟数', 'security.ipBlock.defaultMinutes', '60', 'number', 1, 5, '安全封禁动作默认封禁时长', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120016, 'default', 'security', '接口限流每分钟请求数', 'security.rateLimit.perMinute', '600', 'number', 1, 6, '单来源默认接口访问限流阈值', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120051, 'default', 'upload', '默认存储驱动', 'upload.driver', 'local', 'select', 1, 1, '附件上传默认存储驱动', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120052, 'default', 'upload', '上传大小上限 MB', 'upload.maxSizeMb', '100', 'number', 1, 2, '单文件上传大小上限', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120053, 'default', 'upload', '允许文件后缀', 'upload.allowedExt', '.jpg,.jpeg,.png,.gif,.pdf,.txt,.doc,.docx,.xls,.xlsx,.zip', 'textarea', 1, 3, '逗号分隔，留空表示不限制', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120054, 'default', 'upload', '签名链接有效秒数', 'upload.signUrlExpireSeconds', '300', 'number', 1, 4, '私有文件临时访问链接有效时间', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120055, 'default', 'upload', '本地存储目录', 'upload.localPath', './resource/upload', 'string', 1, 5, '本地附件存储目录', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120056, 'default', 'upload', '本地访问前缀', 'upload.publicPrefix', '/api/v1/upload', 'string', 1, 6, '本地附件访问 URL 前缀', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120071, 'default', 'object-storage', 'S3 Endpoint', 'upload.s3.endpoint', '', 'string', 1, 1, 'S3 兼容对象存储 Endpoint', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120072, 'default', 'object-storage', 'S3 Bucket', 'upload.s3.bucket', '', 'string', 1, 2, 'S3 Bucket 名称', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120073, 'default', 'object-storage', 'S3 Region', 'upload.s3.region', 'us-east-1', 'string', 1, 3, 'S3 区域', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120074, 'default', 'object-storage', 'S3 公开访问域名', 'upload.s3.publicBaseUrl', '', 'string', 1, 4, 'S3 文件公开访问域名，可为空', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120075, 'default', 'object-storage', 'OSS Endpoint', 'upload.oss.endpoint', '', 'string', 1, 5, 'OSS Endpoint', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120076, 'default', 'object-storage', 'OSS Bucket', 'upload.oss.bucket', '', 'string', 1, 6, 'OSS Bucket 名称', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120077, 'default', 'object-storage', 'OSS 公开访问域名', 'upload.oss.publicBaseUrl', '', 'string', 1, 7, 'OSS 文件公开访问域名，可为空', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120061, 'default', 'audit', '操作日志模块', 'sys.log.module', 'auth,user,role,menu,dept,post,dict,config,attachment,cron,notice,member,cms,strategy,data-integration', 'textarea', 1, 1, '需要记录操作日志的模块，逗号分隔', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120062, 'default', 'audit', '登录日志保留天数', 'audit.loginLog.retentionDays', '180', 'number', 1, 2, '登录日志清理任务参考值', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120063, 'default', 'audit', '操作日志保留天数', 'audit.operLog.retentionDays', '180', 'number', 1, 3, '操作日志清理任务参考值', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120064, 'default', 'audit', '安全事件保留天数', 'audit.securityEvent.retentionDays', '365', 'number', 1, 4, '安全检测事件默认保留天数', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (120065, 'default', 'audit', '任务日志保留天数', 'audit.cronLog.retentionDays', '180', 'number', 1, 5, '定时任务日志清理任务参考值', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.admin_menu
INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, redirect, hide_in_menu, affix_tab, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (100, 'default', 0, 1, '0/', 'Dashboard', 'Dashboard', '/dashboard', '', 'lucide:layout-dashboard', 1, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (101, 'default', 100, 2, '0/100/', 'Analytics', '分析页', '/analytics', '#/views/dashboard/analytics/index.vue', 'lucide:area-chart', 2, '', '', FALSE, TRUE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (102, 'default', 100, 2, '0/100/', 'Workspace', '工作台', '/workspace', '#/views/dashboard/workspace/index.vue', 'carbon:workspace', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (200, 'default', 0, 1, '0/', 'System', '系统管理', '/system', '', 'lucide:settings', 1, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (201, 'default', 200, 2, '0/200/', 'UserManagement', '用户管理', '/system/user', '#/views/system/user/index.vue', 'lucide:users', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (202, 'default', 200, 2, '0/200/', 'RoleManagement', '角色管理', '/system/role', '#/views/system/role/index.vue', 'lucide:shield', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (203, 'default', 200, 2, '0/200/', 'MenuManagement', '菜单管理', '/system/menu', '#/views/system/menu/index.vue', 'lucide:list-tree', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (204, 'default', 200, 2, '0/200/', 'DeptManagement', '部门管理', '/system/dept', '#/views/system/dept/index.vue', 'lucide:building-2', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (205, 'default', 200, 2, '0/200/', 'PostManagement', '岗位管理', '/system/post', '#/views/system/post/index.vue', 'lucide:briefcase', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (206, 'default', 200, 2, '0/200/', 'DictManagement', '字典管理', '/system/dict', '#/views/system/dict/index.vue', 'lucide:book-open', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (207, 'default', 200, 2, '0/200/', 'ConfigManagement', '系统配置', '/system/config', '#/views/system/config/index.vue', 'lucide:sliders-horizontal', 2, '', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1201, 'default', 200, 2, '0/200/', 'AppConfigManagement', '应用配置', '/system/app-config', '#/views/system/app-config/index.vue', 'lucide:settings-2', 2, '', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (208, 'default', 200, 2, '0/200/', 'AttachmentManagement', '文件管理', '/system/attachment', '#/views/system/attachment/index.vue', 'lucide:paperclip', 2, '', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (209, 'default', 200, 2, '0/200/', 'CronManagement', '定时任务', '/system/cron', '#/views/system/cron/index.vue', 'lucide:clock', 2, '', '', FALSE, FALSE, 1, 10, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (210, 'default', 200, 2, '0/200/', 'NoticeManagement', '通知公告', '/system/notice', '#/views/system/notice/index.vue', 'lucide:bell', 2, '', '', FALSE, FALSE, 1, 11, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (300, 'default', 0, 1, '0/', 'Monitor', '系统监控', '/monitor', '', 'lucide:activity', 1, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (301, 'default', 300, 2, '0/300/', 'OnlineUser', '在线用户', '/monitor/online', '#/views/monitor/online/index.vue', 'lucide:users', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (302, 'default', 300, 2, '0/300/', 'ServerMonitor', '服务监控', '/monitor/server', '#/views/monitor/server/index.vue', 'lucide:server', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (303, 'default', 300, 2, '0/300/', 'OperLogManagement', '操作日志', '/monitor/oper-log', '#/views/system/oper-log/index.vue', 'lucide:file-text', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (304, 'default', 300, 2, '0/300/', 'LoginLogManagement', '登录日志', '/monitor/login-log', '#/views/system/login-log/index.vue', 'lucide:log-in', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (400, 'default', 0, 1, '0/', 'Tenant', '租户管理', '/tenant', '', 'lucide:building-2', 1, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (401, 'default', 400, 2, '0/400/', 'TenantPackage', '套餐管理', '/tenant/package', '#/views/tenant/package/index.vue', 'lucide:package', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (402, 'default', 400, 2, '0/400/', 'TenantList', '租户列表', '/tenant/list', '#/views/tenant/list/index.vue', 'lucide:list', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (403, 'default', 400, 2, '0/400/', 'TenantDetail', '租户详情', '/tenant/detail/:id', '#/views/tenant/detail/index.vue', '', 2, '', '', TRUE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (404, 'default', 400, 2, '0/400/', 'PlatformAudit', '平台审计', '/tenant/audit', '#/views/tenant/audit/index.vue', 'lucide:shield-check', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (405, 'default', 400, 2, '0/400/', 'TenantCommerce', '订阅订单', '/tenant/commerce', '#/views/tenant/commerce/index.vue', 'lucide:credit-card', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (406, 'default', 400, 2, '0/400/', 'TenantBackup', '备份恢复', '/tenant/backup', '#/views/tenant/backup/index.vue', 'lucide:archive-restore', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (500, 'default', 0, 1, '0/', 'DevTools', '开发工具', '/dev', '', 'lucide:code', 1, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (501, 'default', 500, 2, '0/500/', 'CodeGenerator', '代码生成', '/dev/gen', '#/views/dev/gen/index.vue', 'lucide:file-code', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (502, 'default', 500, 2, '0/500/', 'GenConfig', '生成配置', '/dev/gen/config/:id', '#/views/dev/gen/config.vue', '', 2, '', '', TRUE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (503, 'default', 500, 2, '0/500/', 'VisualCodeGenerator', '可视化代码生成', '/dev/gen/visual', '#/views/dev/gen/visual.vue', 'lucide:blocks', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (600, 'default', 0, 1, '0/', 'Member', '会员管理', '/member', '', 'lucide:users-round', 1, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (601, 'default', 600, 2, '0/600/', 'TenantMemberList', '会员列表', '/member/list', '#/views/member/list/index.vue', 'lucide:user-round', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (602, 'default', 600, 2, '0/600/', 'TenantMemberLevel', '会员等级', '/member/level', '#/views/member/level/index.vue', 'lucide:badge', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (603, 'default', 600, 2, '0/600/', 'TenantMemberPointsLog', '积分流水', '/member/points-log', '#/views/member/points-log/index.vue', 'lucide:coins', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (604, 'default', 600, 2, '0/600/', 'TenantMemberLoginLog', '会员登录日志', '/member/login-log', '#/views/member/login-log/index.vue', 'lucide:log-in', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (700, 'default', 0, 1, '0/', 'Content', '内容管理', '/cms', '', 'lucide:newspaper', 1, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (701, 'default', 700, 2, '0/700/', 'CmsCategory', '内容分类', '/cms/category', '#/views/cms/category/index.vue', 'lucide:folder-tree', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (702, 'default', 700, 2, '0/700/', 'CmsArticle', '文章管理', '/cms/article', '#/views/cms/article/index.vue', 'lucide:file-text', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (703, 'default', 700, 2, '0/700/', 'CmsBlock', '页面区块', '/cms/block', '#/views/cms/block/index.vue', 'lucide:layout-template', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (802, 'default', 200, 2, '0/200/', 'SystemCronLog', '任务日志', '/system/cron-log', '#/views/system/cron-log/index.vue', 'lucide:scroll-text', 2, '', '', FALSE, FALSE, 1, 13, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (803, 'default', 200, 2, '0/200/', 'SystemMigration', '迁移状态', '/system/migration', '#/views/system/migration/index.vue', 'lucide:database-zap', 2, '', '', FALSE, FALSE, 1, 14, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (804, 'default', 200, 2, '0/200/', 'SystemStorage', '存储状态', '/system/storage', '#/views/system/storage/index.vue', 'lucide:hard-drive', 2, '', '', FALSE, FALSE, 1, 15, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (900, 'default', 0, 1, '0/', 'About', '关于', '/about', '#/views/_core/about/index.vue', 'lucide:copyright', 2, '', '', FALSE, FALSE, 1, 9999, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1100, 'default', 0, 1, '0/', 'DataIntegration', '数据集成', '/data-integration', '', 'lucide:database', 1, '', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1000, 'default', 0, 1, '0/', 'StrategyEngine', '策略引擎', '/strategy', '', 'lucide:workflow', 1, '', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1300, 'default', 0, 1, '0/', 'AgentManagement', 'Agent 管理', '/agent', '', 'lucide:server-cog', 1, '', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1301, 'default', 1300, 2, '0/1300/', 'AgentWorkbench', '工作台', '/agent/workbench', '#/views/agent/workbench/index.vue', 'lucide:monitor-cog', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1302, 'default', 1300, 2, '0/1300/', 'AgentNode', '节点管理', '/agent/node', '#/views/agent/node/index.vue', 'lucide:server', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1303, 'default', 1300, 2, '0/1300/', 'AgentTask', '运行任务', '/agent/task', '#/views/agent/task/index.vue', 'lucide:list-checks', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1304, 'default', 1300, 2, '0/1300/', 'AgentShard', '执行分片', '/agent/shard', '#/views/agent/shard/index.vue', 'lucide:git-branch', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1305, 'default', 1300, 2, '0/1300/', 'AgentField', '采集字段', '/agent/field', '#/views/agent/field/index.vue', 'lucide:braces', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1001, 'default', 1000, 2, '0/1000/', 'StrategyWorkbench', '工作台', '/strategy/workbench', '#/views/strategy/workbench/index.vue', 'lucide:gauge', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1008, 'default', 1100, 2, '0/1100/', 'DataIntegrationSource', '数据源', '/data-integration/source', '#/views/data-integration/source/index.vue', 'lucide:database', 2, '', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1014, 'default', 1100, 2, '0/1100/', 'DataIntegrationClean', '数据清洗', '/data-integration/clean', '#/views/data-integration/clean/index.vue', 'lucide:wand-sparkles', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1003, 'default', 1100, 2, '0/1100/', 'DataIntegrationFieldTemplate', '字段模板', '/data-integration/field-template', '#/views/data-integration/field-template/index.vue', 'lucide:braces', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1015, 'default', 1100, 2, '0/1100/', 'DataIntegrationConfig', '数据集成配置', '/data-integration/config', '#/views/data-integration/config/index.vue', 'lucide:settings-2', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1002, 'default', 1000, 2, '0/1000/', 'StrategyList', '策略管理', '/strategy/list', '#/views/strategy/list/index.vue', 'lucide:list-checks', 2, '', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1009, 'default', 1000, 2, '0/1000/', 'StrategyEventSchema', '事件模型', '/strategy/event-schema', '#/views/strategy/event-schema/index.vue', 'lucide:braces', 2, '', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1004, 'default', 1000, 2, '0/1000/', 'StrategyActionList', '动作定义', '/strategy/action', '#/views/strategy/action/index.vue', 'lucide:shield-check', 2, '', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1005, 'default', 1000, 2, '0/1000/', 'StrategyTestRunner', '测试运行', '/strategy/test', '#/views/strategy/test/index.vue', 'lucide:play-circle', 2, '', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1006, 'default', 1000, 2, '0/1000/', 'StrategyExecutionLog', '执行日志', '/strategy/log', '#/views/strategy/log/index.vue', 'lucide:scroll-text', 2, '', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1007, 'default', 1000, 2, '0/1000/', 'StrategySecurityDetection', '安全检测', '/strategy/security', '#/views/strategy/security/index.vue', 'lucide:shield-alert', 2, '', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1010, 'default', 1000, 2, '0/1000/', 'StrategyIngestLog', '接入日志', '/strategy/ingest-log', '#/views/strategy/ingest-log/index.vue', 'lucide:inbox', 2, '', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1012, 'default', 1000, 2, '0/1000/', 'StrategyOutputLog', '输出日志', '/strategy/output-log', '#/views/strategy/output-log/index.vue', 'lucide:logs', 2, '', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1013, 'default', 1000, 2, '0/1000/', 'StrategyEventQueue', '事件队列', '/strategy/event-queue', '#/views/strategy/event-queue/index.vue', 'lucide:refresh-cw', 2, '', '', FALSE, FALSE, 1, 10, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (1017, 'default', 1000, 2, '0/1000/', 'StrategyConfig', '策略配置', '/strategy/config', '#/views/strategy/config/index.vue', 'lucide:settings-2', 2, '', '', FALSE, FALSE, 1, 11, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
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
  (12010, 'default', 1201, 3, '0/200/1201/', 'AppConfigList', '查看应用配置', '', '', '', 3, 'system:app-config:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (12011, 'default', 1201, 3, '0/200/1201/', 'AppConfigAdd', '新增应用配置', '', '', '', 3, 'system:app-config:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (12012, 'default', 1201, 3, '0/200/1201/', 'AppConfigEdit', '编辑应用配置', '', '', '', 3, 'system:app-config:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (12013, 'default', 1201, 3, '0/200/1201/', 'AppConfigDelete', '删除应用配置', '', '', '', 3, 'system:app-config:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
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
  (10020, 'default', 1002, 3, '0/1000/1002/', 'StrategySetList', '查看策略集', '', '', '', 3, 'strategy:set:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10021, 'default', 1002, 3, '0/1000/1002/', 'StrategySetAdd', '新增策略集', '', '', '', 3, 'strategy:set:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10022, 'default', 1002, 3, '0/1000/1002/', 'StrategySetEdit', '编辑策略集', '', '', '', 3, 'strategy:set:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10023, 'default', 1002, 3, '0/1000/1002/', 'StrategySetDelete', '删除策略集', '', '', '', 3, 'strategy:set:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10024, 'default', 1002, 3, '0/1000/1002/', 'StrategySetStatus', '启停策略集', '', '', '', 3, 'strategy:set:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10030, 'default', 1002, 3, '0/1000/1002/', 'StrategyListButton', '查看策略', '', '', '', 3, 'strategy:policy:list', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10031, 'default', 1002, 3, '0/1000/1002/', 'StrategyAdd', '新增策略', '', '', '', 3, 'strategy:policy:add', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10032, 'default', 1002, 3, '0/1000/1002/', 'StrategyEdit', '编辑策略', '', '', '', 3, 'strategy:policy:edit', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10033, 'default', 1002, 3, '0/1000/1002/', 'StrategyDelete', '删除策略', '', '', '', 3, 'strategy:policy:delete', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10034, 'default', 1002, 3, '0/1000/1002/', 'StrategyStatus', '启停策略', '', '', '', 3, 'strategy:policy:status', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (100900, 'default', 1009, 3, '0/1000/1009/', 'StrategyEventSchemaListButton', '查看事件模型', '', '', '', 3, 'strategy:event-schema:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (100901, 'default', 1009, 3, '0/1000/1009/', 'StrategyEventSchemaAddButton', '新增事件模型', '', '', '', 3, 'strategy:event-schema:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (100902, 'default', 1009, 3, '0/1000/1009/', 'StrategyEventSchemaEditButton', '编辑事件模型', '', '', '', 3, 'strategy:event-schema:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (100903, 'default', 1009, 3, '0/1000/1009/', 'StrategyEventSchemaDeleteButton', '删除事件模型', '', '', '', 3, 'strategy:event-schema:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (100904, 'default', 1009, 3, '0/1000/1009/', 'StrategyEventSchemaStatusButton', '启停事件模型', '', '', '', 3, 'strategy:event-schema:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10040, 'default', 1004, 3, '0/1000/1004/', 'StrategyActionListButton', '查看动作定义', '', '', '', 3, 'strategy:action:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10041, 'default', 1004, 3, '0/1000/1004/', 'StrategyActionAddButton', '新增动作定义', '', '', '', 3, 'strategy:action:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10042, 'default', 1004, 3, '0/1000/1004/', 'StrategyActionEditButton', '编辑动作定义', '', '', '', 3, 'strategy:action:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10043, 'default', 1004, 3, '0/1000/1004/', 'StrategyActionDeleteButton', '删除动作定义', '', '', '', 3, 'strategy:action:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10044, 'default', 1004, 3, '0/1000/1004/', 'StrategyActionStatusButton', '启停动作定义', '', '', '', 3, 'strategy:action:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10050, 'default', 1005, 3, '0/1000/1005/', 'StrategyTest', '测试策略', '', '', '', 3, 'strategy:policy:test', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10060, 'default', 1006, 3, '0/1000/1006/', 'StrategyLogList', '查看策略日志', '', '', '', 3, 'strategy:log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10070, 'default', 1007, 3, '0/1000/1007/', 'SecurityEventList', '查看安全事件', '', '', '', 3, 'security:event:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10071, 'default', 1007, 3, '0/1000/1007/', 'SecurityEventStatus', '处理安全事件', '', '', '', 3, 'security:event:status', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10072, 'default', 1007, 3, '0/1000/1007/', 'SecurityBlockIpList', '查看IP封禁', '', '', '', 3, 'security:block-ip:list', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10073, 'default', 1007, 3, '0/1000/1007/', 'SecurityBlockIpAdd', '新增IP封禁', '', '', '', 3, 'security:block-ip:add', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10074, 'default', 1007, 3, '0/1000/1007/', 'SecurityBlockIpEdit', '编辑IP封禁', '', '', '', 3, 'security:block-ip:edit', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10075, 'default', 1007, 3, '0/1000/1007/', 'SecurityBlockIpDelete', '删除IP封禁', '', '', '', 3, 'security:block-ip:delete', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10076, 'default', 1007, 3, '0/1000/1007/', 'SecurityAccountUnlock', '解锁账号', '', '', '', 3, 'security:account:unlock', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10077, 'default', 1007, 3, '0/1000/1007/', 'SecurityStats', '查看安全统计', '', '', '', 3, 'security:stats', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10080, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSourceListButton', '查看数据源', '', '', '', 3, 'data-integration:source:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10081, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSourceAddButton', '新增数据源', '', '', '', 3, 'data-integration:source:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10082, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSourceEditButton', '编辑数据源', '', '', '', 3, 'data-integration:source:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10083, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSourceDeleteButton', '删除数据源', '', '', '', 3, 'data-integration:source:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10084, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSourceStatusButton', '启停数据源', '', '', '', 3, 'data-integration:source:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10085, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSourceTestButton', '测试数据源', '', '', '', 3, 'data-integration:source:test', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10090, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSinkListButton', '查看输出目标', '', '', '', 3, 'data-integration:sink:list', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10091, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSinkAddButton', '新增输出目标', '', '', '', 3, 'data-integration:sink:add', '', FALSE, FALSE, 1, 7, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10092, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSinkEditButton', '编辑输出目标', '', '', '', 3, 'data-integration:sink:edit', '', FALSE, FALSE, 1, 8, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10093, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSinkDeleteButton', '删除输出目标', '', '', '', 3, 'data-integration:sink:delete', '', FALSE, FALSE, 1, 9, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10094, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSinkStatusButton', '启停输出目标', '', '', '', 3, 'data-integration:sink:status', '', FALSE, FALSE, 1, 10, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10095, 'default', 1008, 3, '0/1100/1008/', 'DataIntegrationSinkTestButton', '测试输出目标', '', '', '', 3, 'data-integration:sink:test', '', FALSE, FALSE, 1, 11, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10140, 'default', 1014, 3, '0/1100/1014/', 'DataIntegrationCleanListButton', '查看数据清洗', '', '', '', 3, 'data-integration:clean:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10141, 'default', 1014, 3, '0/1100/1014/', 'DataIntegrationCleanAddButton', '新增数据清洗', '', '', '', 3, 'data-integration:clean:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10142, 'default', 1014, 3, '0/1100/1014/', 'DataIntegrationCleanEditButton', '编辑数据清洗', '', '', '', 3, 'data-integration:clean:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10143, 'default', 1014, 3, '0/1100/1014/', 'DataIntegrationCleanDeleteButton', '删除数据清洗', '', '', '', 3, 'data-integration:clean:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10144, 'default', 1014, 3, '0/1100/1014/', 'DataIntegrationCleanStatusButton', '启停数据清洗', '', '', '', 3, 'data-integration:clean:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10145, 'default', 1014, 3, '0/1100/1014/', 'DataIntegrationCleanTestButton', '测试数据清洗', '', '', '', 3, 'data-integration:clean:test', '', FALSE, FALSE, 1, 5, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10146, 'default', 1014, 3, '0/1100/1014/', 'DataIntegrationCleanSampleButton', '采样数据清洗字段', '', '', '', 3, 'data-integration:clean:sample', '', FALSE, FALSE, 1, 6, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13010, 'default', 1302, 3, '0/1300/1302/', 'AgentListButton', '查看Agent', '', '', '', 3, 'agent:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13011, 'default', 1302, 3, '0/1300/1302/', 'AgentApproveButton', '批准Agent', '', '', '', 3, 'agent:approve', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13012, 'default', 1302, 3, '0/1300/1302/', 'AgentDispatchButton', '调度Agent', '', '', '', 3, 'agent:dispatch', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13013, 'default', 1302, 3, '0/1300/1302/', 'AgentRejectButton', '拒绝Agent', '', '', '', 3, 'agent:reject', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13014, 'default', 1305, 3, '0/1300/1305/', 'AgentFieldListButton', '查看采集字段', '', '', '', 3, 'agent:field:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13015, 'default', 1303, 3, '0/1300/1303/', 'AgentTaskListButton', '查看运行任务', '', '', '', 3, 'agent:task:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (13016, 'default', 1304, 3, '0/1300/1304/', 'AgentShardListButton', '查看执行分片', '', '', '', 3, 'agent:shard:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (100300, 'default', 1003, 3, '0/1100/1003/', 'DataIntegrationFieldTemplateListButton', '查看字段模板', '', '', '', 3, 'data-integration:field-template:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (100301, 'default', 1003, 3, '0/1100/1003/', 'DataIntegrationFieldTemplateAddButton', '新增字段模板', '', '', '', 3, 'data-integration:field-template:add', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (100302, 'default', 1003, 3, '0/1100/1003/', 'DataIntegrationFieldTemplateEditButton', '编辑字段模板', '', '', '', 3, 'data-integration:field-template:edit', '', FALSE, FALSE, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (100303, 'default', 1003, 3, '0/1100/1003/', 'DataIntegrationFieldTemplateDeleteButton', '删除字段模板', '', '', '', 3, 'data-integration:field-template:delete', '', FALSE, FALSE, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (100304, 'default', 1003, 3, '0/1100/1003/', 'DataIntegrationFieldTemplateStatusButton', '启停字段模板', '', '', '', 3, 'data-integration:field-template:status', '', FALSE, FALSE, 1, 4, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10100, 'default', 1010, 3, '0/1000/1010/', 'StrategyIngestLogList', '查看接入日志', '', '', '', 3, 'strategy:log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10120, 'default', 1012, 3, '0/1000/1012/', 'StrategyOutputLogList', '查看输出日志', '', '', '', 3, 'strategy:log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10130, 'default', 1013, 3, '0/1000/1013/', 'StrategyEventQueueList', '查看事件队列', '', '', '', 3, 'strategy:log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (10131, 'default', 1013, 3, '0/1000/1013/', 'StrategyEventQueueRetry', '重试事件队列', '', '', '', 3, 'strategy:log:retry', '', FALSE, FALSE, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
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
  (8020, 'default', 802, 3, '0/200/802/', 'SystemCronLogList', '查看任务日志', '', '', '', 3, 'system:cron-log:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (8030, 'default', 803, 3, '0/200/803/', 'SystemMigrationList', '查看迁移状态', '', '', '', 3, 'system:migration:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (8040, 'default', 804, 3, '0/200/804/', 'SystemStorageList', '查看存储状态', '', '', '', 3, 'system:storage:list', '', FALSE, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.admin_post
INSERT INTO shared.admin_post (id, tenant_id, name, code, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', '总经理', 'ceo', 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', '技术总监', 'cto', 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', '开发工程师', 'dev', 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.admin_role
INSERT INTO shared.admin_role (id, tenant_id, name, code, data_scope, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (1, 'default', '超级管理员', 'super', 1, 1, 1, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (2, 'default', '管理员', 'admin', 1, 1, 2, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (3, 'default', '普通用户', 'user', 4, 1, 3, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL);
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
  (11067, 'default', 1, 1100, NOW()),
  (11045, 'default', 1, 1000, NOW()),
  (11046, 'default', 1, 1001, NOW()),
  (11047, 'default', 1, 1002, NOW()),
  (11048, 'default', 1, 1003, NOW()),
  (11049, 'default', 1, 1004, NOW()),
  (11050, 'default', 1, 1005, NOW()),
  (11051, 'default', 1, 1006, NOW()),
  (11052, 'default', 1, 1007, NOW()),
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
  (11053, 'default', 1, 10021, NOW()),
  (11054, 'default', 1, 10022, NOW()),
  (11055, 'default', 1, 10023, NOW()),
  (11056, 'default', 1, 10024, NOW()),
  (11057, 'default', 1, 10031, NOW()),
  (11058, 'default', 1, 10032, NOW()),
  (11059, 'default', 1, 10033, NOW()),
  (11060, 'default', 1, 10034, NOW()),
  (11061, 'default', 1, 10050, NOW()),
  (11062, 'default', 1, 10071, NOW()),
  (11063, 'default', 1, 10073, NOW()),
  (11064, 'default', 1, 10074, NOW()),
  (11065, 'default', 1, 10075, NOW()),
  (11066, 'default', 1, 10076, NOW()),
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
  (12025, 'default', 1, 10020, NOW()),
  (12026, 'default', 1, 10030, NOW()),
  (12072, 'default', 1, 1009, NOW()),
  (12073, 'default', 1, 100900, NOW()),
  (12074, 'default', 1, 100901, NOW()),
  (12075, 'default', 1, 100902, NOW()),
  (12076, 'default', 1, 100903, NOW()),
  (12077, 'default', 1, 100904, NOW()),
  (12067, 'default', 1, 10040, NOW()),
  (12068, 'default', 1, 10041, NOW()),
  (12069, 'default', 1, 10042, NOW()),
  (12070, 'default', 1, 10043, NOW()),
  (12071, 'default', 1, 10044, NOW()),
  (12027, 'default', 1, 10060, NOW()),
  (12028, 'default', 1, 10070, NOW()),
  (12029, 'default', 1, 10072, NOW()),
  (12030, 'default', 1, 10077, NOW()),
  (12031, 'default', 1, 1008, NOW()),
  (12032, 'default', 1, 10080, NOW()),
  (12033, 'default', 1, 10081, NOW()),
  (12034, 'default', 1, 10082, NOW()),
  (12035, 'default', 1, 10083, NOW()),
  (12036, 'default', 1, 10084, NOW()),
  (12037, 'default', 1, 10085, NOW()),
  (12039, 'default', 1, 10090, NOW()),
  (12040, 'default', 1, 10091, NOW()),
  (12041, 'default', 1, 10092, NOW()),
  (12042, 'default', 1, 10093, NOW()),
  (12043, 'default', 1, 10094, NOW()),
  (12044, 'default', 1, 10095, NOW()),
  (12052, 'default', 1, 1014, NOW()),
  (12059, 'default', 1, 1015, NOW()),
  (12053, 'default', 1, 10140, NOW()),
  (12054, 'default', 1, 10141, NOW()),
  (12055, 'default', 1, 10142, NOW()),
  (12056, 'default', 1, 10143, NOW()),
  (12057, 'default', 1, 10144, NOW()),
  (12058, 'default', 1, 10145, NOW()),
  (12060, 'default', 1, 10146, NOW()),
  (12045, 'default', 1, 1010, NOW()),
  (12046, 'default', 1, 10100, NOW()),
  (12047, 'default', 1, 1012, NOW()),
  (12048, 'default', 1, 10120, NOW()),
  (12049, 'default', 1, 1013, NOW()),
  (12050, 'default', 1, 10130, NOW()),
  (12051, 'default', 1, 10131, NOW()),
  (12061, 'default', 1, 1300, NOW()),
  (12078, 'default', 1, 1301, NOW()),
  (12087, 'default', 1, 1302, NOW()),
  (12088, 'default', 1, 1303, NOW()),
  (12089, 'default', 1, 1304, NOW()),
  (12090, 'default', 1, 1305, NOW()),
  (12079, 'default', 1, 13010, NOW()),
  (12081, 'default', 1, 13011, NOW()),
  (12082, 'default', 1, 13012, NOW()),
  (12083, 'default', 1, 13013, NOW()),
  (12084, 'default', 1, 13014, NOW()),
  (12085, 'default', 1, 13015, NOW()),
  (12086, 'default', 1, 13016, NOW()),
  (12080, 'default', 1, 1017, NOW()),
  (12062, 'default', 1, 100300, NOW()),
  (12063, 'default', 1, 100301, NOW()),
  (12064, 'default', 1, 100302, NOW()),
  (12065, 'default', 1, 100303, NOW()),
  (12066, 'default', 1, 100304, NOW()),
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
  (13040, 'default', 1, 8020, NOW()),
  (13041, 'default', 1, 8030, NOW()),
  (13042, 'default', 1, 8040, NOW()),
  (15001, 'default', 1, 1201, NOW()),
  (15002, 'default', 1, 12010, NOW()),
  (15003, 'default', 1, 12011, NOW()),
  (15004, 'default', 1, 12012, NOW()),
  (15005, 'default', 1, 12013, NOW()),
  (14001, 'default', 1, 900, NOW()),
  (14002, 'default', 2, 900, NOW());
-- seed: shared.admin_user
INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, avatar, email, phone, gender, dept_id, post_ids, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at, must_change_password)
VALUES
  (1, 'default', 'admin', '$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC', 'Admin', '', '', '', 0, 0, '', 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL, FALSE),
  (2, 'default', 'operator', '$2a$10$Tj1PGFFcD5uYjHV2K58BsOSYqXuE9pRUGr6su28VfQAlWVMvkuhHC', 'Operator', '', '', '', 0, 0, '', 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL, FALSE);
-- seed: shared.admin_user_role
INSERT INTO shared.admin_user_role (id, tenant_id, user_id, role_id, created_at)
VALUES
  (1, 'default', 1, 1, NOW()),
  (2, 'default', 2, 2, NOW());
-- seed: shared.sys_rule_set
INSERT INTO shared.sys_rule_set (id, tenant_id, scope, name, code, scene, status, sort, remark, created_by, created_at)
VALUES
  (100001, 'default', 'platform', '安全攻击检测', 'security_attack_detection', 'security', 1, 1, '内置安全攻击检测策略集', 1, NOW()),
  (100002, 'default', 'platform', '登录风控', 'login_risk_control', 'risk', 1, 2, '账号登录和暴力破解风控策略集', 1, NOW()),
  (100003, 'default', 'platform', '会员营销自动化', 'member_marketing', 'marketing', 1, 3, '会员积分、等级和营销自动化策略集', 1, NOW());
-- seed: shared.sys_data_integration_field_template
INSERT INTO shared.sys_data_integration_field_template (id, tenant_id, scope, event_type, title, fields, examples, status, remark, created_by, created_at)
VALUES
  (101001, 'default', 'platform', 'security.request', '后台请求安全检测',
   '[{"name":"tenantId","type":"string","title":"租户ID"},{"name":"path","type":"string","title":"请求路径"},{"name":"method","type":"string","title":"请求方法"},{"name":"ip","type":"string","title":"来源IP"},{"name":"sourceIp","type":"string","title":"来源IP"},{"name":"userAgent","type":"string","title":"User-Agent"},{"name":"attackType","type":"string","title":"攻击类型"},{"name":"riskLevel","type":"string","title":"风险等级"},{"name":"riskScore","type":"int","title":"风险分"},{"name":"count","type":"int","title":"窗口计数"}]'::jsonb,
   '[{"tenantId":"default","path":"/api/v1/admin/member/list","sourceIp":"127.0.0.1","riskScore":90,"attackType":"sql_injection_probe"}]'::jsonb,
   1, '平台默认安全检测事件模型', 1, NOW()),
  (101002, 'default', 'platform', 'data.ingest', '通用数据接入',
   '[{"name":"tenantId","type":"string","title":"租户ID"},{"name":"sourceCode","type":"string","title":"数据源编码"},{"name":"sourceType","type":"string","title":"数据源类型"},{"name":"payload","type":"object","title":"接入数据"},{"name":"data","type":"object","title":"接入数据别名"}]'::jsonb,
   '[{"tenantId":"default","sourceCode":"risk-http","sourceType":"http","payload":{"amount":1000,"ip":"127.0.0.1"}}]'::jsonb,
   1, '外部 HTTP/Kafka/S3 等通用接入事件模型', 1, NOW()),
  (101003, 'default', 'platform', 'auth.login', '后台登录',
   '[{"name":"tenantId","type":"string","title":"租户ID"},{"name":"username","type":"string","title":"账号"},{"name":"ip","type":"string","title":"来源IP"},{"name":"success","type":"bool","title":"是否成功"},{"name":"count","type":"int","title":"窗口计数"},{"name":"riskScore","type":"int","title":"风险分"}]'::jsonb,
   '[{"tenantId":"default","username":"admin","ip":"127.0.0.1","success":false,"count":6}]'::jsonb,
   1, '后台登录风控事件模型', 1, NOW()),
  (101004, 'default', 'platform', 'member.login', '会员登录',
   '[{"name":"tenantId","type":"string","title":"租户ID"},{"name":"username","type":"string","title":"会员账号"},{"name":"ip","type":"string","title":"来源IP"},{"name":"success","type":"bool","title":"是否成功"},{"name":"count","type":"int","title":"窗口计数"},{"name":"riskScore","type":"int","title":"风险分"}]'::jsonb,
   '[{"tenantId":"default","username":"member001","ip":"127.0.0.1","success":true}]'::jsonb,
   1, '会员登录事件模型', 1, NOW()),
  (101005, 'default', 'platform', 'auth.login.failed', '后台登录失败',
   '[{"name":"tenantId","type":"string","title":"租户ID"},{"name":"username","type":"string","title":"账号"},{"name":"ip","type":"string","title":"来源IP"},{"name":"sourceIp","type":"string","title":"来源IP"},{"name":"userAgent","type":"string","title":"User-Agent"},{"name":"count","type":"int","title":"窗口计数"},{"name":"riskScore","type":"int","title":"风险分"}]'::jsonb,
   '[{"tenantId":"default","username":"admin","sourceIp":"127.0.0.1","count":6,"riskScore":30}]'::jsonb,
   1, '登录失败聚合检测事件模型', 1, NOW()),
  (101006, 'default', 'platform', 'permission.denied', '后台权限拒绝',
   '[{"name":"tenantId","type":"string","title":"租户ID"},{"name":"path","type":"string","title":"请求路径"},{"name":"method","type":"string","title":"请求方法"},{"name":"ip","type":"string","title":"来源IP"},{"name":"sourceIp","type":"string","title":"来源IP"},{"name":"username","type":"string","title":"账号"},{"name":"userId","type":"int","title":"用户ID"},{"name":"errorCode","type":"int","title":"错误码"},{"name":"count","type":"int","title":"窗口计数"},{"name":"riskScore","type":"int","title":"风险分"}]'::jsonb,
   '[{"tenantId":"default","path":"/api/v1/admin/tenant/list","method":"GET","sourceIp":"127.0.0.1","count":5,"riskScore":60}]'::jsonb,
   1, '越权探测和权限拒绝聚合事件模型', 1, NOW()),
  (101007, 'default', 'platform', 'cron.task.finished', '定时任务完成',
   '[{"name":"tenantId","type":"string","title":"租户ID"},{"name":"taskName","type":"string","title":"任务名称"},{"name":"invokeTarget","type":"string","title":"调用目标"},{"name":"status","type":"string","title":"状态"},{"name":"duration","type":"int","title":"耗时毫秒"},{"name":"error","type":"string","title":"错误信息"},{"name":"riskScore","type":"int","title":"风险分"}]'::jsonb,
   '[{"tenantId":"default","taskName":"策略事件队列处理","invokeTarget":"strategy_event_queue","status":"failed","error":"timeout"}]'::jsonb,
   1, '任务日志接入和异常检测事件模型', 1, NOW());
-- seed: shared.sys_rule_action_definition
INSERT INTO shared.sys_rule_action_definition (id, tenant_id, scope, action_type, executor_type, action_group, title, description, async_only, param_schema, config_schema, status, remark, created_by, created_at)
VALUES
  (102001, 'default', 'platform', 'output.send', 'output.send', 'output', '发送到输出目标', '将策略命中的告警发送到 HTTP/Kafka/飞书等输出目标', TRUE, '{"sinkCode":"string","message":"string","payload":"object"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102002, 'default', 'platform', 'webhook.call', 'webhook.call', 'system', '调用 HTTPS Webhook', '只允许异步 HTTPS Webhook', TRUE, '{"url":"string","method":"string","timeoutSeconds":"int"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102003, 'default', 'platform', 'system.write_log', 'system.write_log', 'system', '写系统日志', '', FALSE, '{"title":"string","content":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102004, 'default', 'platform', 'security.block_ip', 'security.block_ip', 'security', '封禁 IP', '按 ip/sourceIp 封禁来源 IP', FALSE, '{"ip":"string","reason":"string","expiresMinutes":"int"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102005, 'default', 'platform', 'security.lock_account', 'security.lock_account', 'security', '锁定账号', '', FALSE, '{"username":"string","userId":"int","reason":"string","expiresMinutes":"int"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102006, 'default', 'platform', 'security.write_event', 'security.write_event', 'security', '写安全事件', '', FALSE, '{"attackType":"string","riskLevel":"string","riskScore":"int"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102007, 'default', 'platform', 'risk.deny', 'risk.deny', 'risk', '拒绝操作', '', FALSE, '{"reason":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102008, 'default', 'platform', 'risk.review', 'risk.review', 'risk', '要求审核', '', FALSE, '{"reason":"string","queue":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102009, 'default', 'platform', 'risk.challenge', 'risk.challenge', 'risk', '要求二次校验', '', FALSE, '{"challengeType":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102010, 'default', 'platform', 'member.add_points', 'member.add_points', 'member', '增加会员积分', '', FALSE, '{"memberId":"int","points":"int","reason":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102011, 'default', 'platform', 'member.deduct_points', 'member.deduct_points', 'member', '扣减会员积分', '', FALSE, '{"memberId":"int","points":"int","reason":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102012, 'default', 'platform', 'member.adjust_level', 'member.adjust_level', 'member', '调整会员等级', '', FALSE, '{"memberId":"int","levelId":"int","reason":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102013, 'default', 'platform', 'member.disable', 'member.disable', 'member', '停用会员', '', FALSE, '{"memberId":"int","reason":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102014, 'default', 'platform', 'member.record_event', 'member.record_event', 'member', '记录会员事件', '', TRUE, '{"event":"string","memberId":"int","payload":"object"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102015, 'default', 'platform', 'system.notice', 'system.notice', 'system', '发送通知公告', '', TRUE, '{"title":"string","content":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102016, 'default', 'platform', 'system.trigger_cron', 'system.trigger_cron', 'system', '触发定时任务', '', TRUE, '{"invokeTarget":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102017, 'default', 'platform', 'security.alert', 'security.alert', 'security', '发送安全告警', '', TRUE, '{"sinkCode":"string","message":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102018, 'default', 'platform', 'security.kick_session', 'security.kick_session', 'security', '踢出在线会话', '', FALSE, '{"userId":"int"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102019, 'default', 'platform', 'security.force_password_change', 'security.force_password_change', 'security', '强制改密', '', FALSE, '{"username":"string","userId":"int"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102020, 'default', 'platform', 'security.raise_risk', 'security.raise_risk', 'security', '提升风险等级', '', FALSE, '{"riskLevel":"string","riskScore":"int","reason":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW()),
  (102021, 'default', 'platform', 'risk.mark_risk', 'risk.mark_risk', 'risk', '标记风险', '', FALSE, '{"riskLevel":"string","riskScore":"int","reason":"string"}'::jsonb, '{}'::jsonb, 1, '', 1, NOW());
-- seed: shared.sys_data_integration_sink
INSERT INTO shared.sys_data_integration_sink (id, tenant_id, name, code, sink_type, config, status, remark, created_by, created_at)
VALUES
  (105001, 'default', '默认日志输出目标', 'strategy-log', 'log', '{"level":"warning"}'::jsonb, 1, '策略引擎默认内置输出目标', 1, NOW());
-- seed: shared.sys_data_integration_source
INSERT INTO shared.sys_data_integration_source (id, tenant_id, name, code, source_type, config, status, remark, created_by, created_at)
VALUES
  (104001, 'default', 'HTTP 通用数据源', 'risk-http', 'http', '{"token":""}'::jsonb, 1, '外部系统可通过 /api/v1/data-integration/ingest 推送事件，事件模型由请求 eventType 或 payload.eventType 决定', 1, NOW());
-- seed: shared.sys_rule
INSERT INTO shared.sys_rule (id, tenant_id, set_id, scope, name, code, event_type, decision_type, decision, condition_expression, condition_json, priority, stop_on_match, status, remark, created_by, created_at)
VALUES
  (103001, 'default', 100001, 'platform', '高危安全请求阻断', 'security_request_high_risk_deny', 'security.request', 'sync', 'deny', 'riskScore >= 85', '{}'::jsonb, 100, TRUE, 1, '内置 SQL 注入、路径穿越、SSRF 等高危探测阻断策略', 1, NOW()),
  (103002, 'default', 100002, 'platform', '登录失败次数过多锁定账号', 'auth_login_failed_lock', 'auth.login.failed', 'event', 'challenge', 'count >= 5', '{}'::jsonb, 90, TRUE, 1, '5 分钟内登录失败达到阈值后锁定账号', 1, NOW()),
  (103003, 'default', 100001, 'platform', '权限拒绝频繁探测', 'permission_denied_probe_review', 'permission.denied', 'event', 'review', 'count >= 5 || riskScore >= 60', '{}'::jsonb, 80, TRUE, 1, '越权探测和权限拒绝聚合告警', 1, NOW()),
  (103004, 'default', 100001, 'platform', '外部接入高风险事件', 'data_ingest_high_risk_review', 'data.ingest', 'event', 'review', 'riskScore >= 80', '{}'::jsonb, 70, TRUE, 1, '外部 HTTP/Kafka/S3 接入数据的通用高风险告警策略', 1, NOW()),
  (103005, 'default', 100001, 'platform', '定时任务失败告警', 'cron_task_failed_alert', 'cron.task.finished', 'event', 'review', 'status == "failed" || error != ""', '{}'::jsonb, 60, TRUE, 1, '任务日志异常接入后的默认告警策略', 1, NOW());
-- seed: shared.sys_rule_action
INSERT INTO shared.sys_rule_action (id, tenant_id, rule_id, action_type, action_params, sort, status, created_by, created_at)
VALUES
  (103101, 'default', 103001, 'output.send', '{"sinkCode":"strategy-log","message":"高危安全请求已阻断"}'::jsonb, 0, 1, 1, NOW()),
  (103102, 'default', 103002, 'security.lock_account', '{"reason":"登录失败次数过多","expiresMinutes":30}'::jsonb, 0, 1, 1, NOW()),
  (103103, 'default', 103003, 'output.send', '{"sinkCode":"strategy-log","message":"权限拒绝频繁探测"}'::jsonb, 0, 1, 1, NOW()),
  (103104, 'default', 103004, 'output.send', '{"sinkCode":"strategy-log","message":"外部接入高风险事件"}'::jsonb, 0, 1, 1, NOW()),
  (103105, 'default', 103005, 'output.send', '{"sinkCode":"strategy-log","message":"定时任务执行失败"}'::jsonb, 0, 1, 1, NOW());
-- seed: shared.cms_block
INSERT INTO shared.cms_block (id, tenant_id, page_slug, code, title, subtitle, content, image, link_url, extra, status, sort, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (720001, 'default', 'home', 'hero', 'Vogo SaaS 管理平台', '一套可租户化授权的后台、官网和会员系统', '用统一租户模型管理后台、官网内容、会员和运维能力。', '', '/auth/login', '{}', 1, 1, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (720002, 'default', 'home', 'features', '核心能力', '租户、权限、支付、CMS、会员、运维一体化', '适合快速搭建可商业化交付的 SaaS 后台。', '', '', '{}', 1, 2, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (720003, 'default', 'home', 'pricing', '灵活套餐', '按应用能力和资源配额授权给租户', '平台管理能力保留给平台租户，业务能力可授权给普通租户。', '', '', '{}', 1, 3, NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.cms_page
INSERT INTO shared.cms_page (id, tenant_id, title, slug, status, seo_title, seo_keywords, seo_description, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (710001, 'default', '首页', 'home', 1, 'Vogo SaaS 平台', '', 'Vogo SaaS 多租户后台管理系统', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.sys_cron
INSERT INTO shared.sys_cron (id, tenant_id, name, group_name, invoke_target, cron_expression, misfire_policy, concurrent, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (801, 'default', '租户到期检查', 'tenant', 'tenant_expire_check', '0 0 0 * * *', 0, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (802, 'default', '租户到期通知', 'tenant', 'tenant_expire_notify', '0 0 9 * * *', 0, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (803, 'default', '附件远端对象延迟删除', 'system', 'attachment_delete_queue', '0 */10 * * * *', 0, FALSE, 1, 0, NULL, NULL, NULL, NULL, NOW(), NOW(), NULL),
  (804, 'default', '策略事件队列处理', 'strategy', 'strategy_event_queue', '0 */1 * * * *', 0, FALSE, 1, 0, '处理异步策略事件队列', NULL, NULL, NULL, NOW(), NOW(), NULL),
  (805, 'default', '数据集成数据源拉取', 'data-integration', 'data_integration_source_poll', '0 */5 * * * *', 0, FALSE, 1, 1, '轮询 S3/日志等非流式数据清洗，Kafka 由输入 Runner 常驻消费', NULL, NULL, NULL, NOW(), NOW(), NULL);
-- seed: shared.tenant_member_level
INSERT INTO shared.tenant_member_level (id, tenant_id, name, code, points_min, discount, status, sort, remark, created_by, updated_by, deleted_by, created_at, updated_at, deleted_at)
VALUES
  (610001, 'default', '普通会员', 'normal', 0, '1.00', 1, 1, '', NULL, NULL, NULL, NOW(), NOW(), NULL);

COMMIT;
