-- ============================================
-- Vogo 后台管理系统 - public schema 当前态初始化脚本
-- 生成日期: 2026-05-18
-- 说明: 当前态初始化快照，不包含历史迁移过程；执行前由操作者自行准备空数据库。
-- ============================================

BEGIN;

CREATE SCHEMA IF NOT EXISTS public;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO PUBLIC;

SELECT set_config('app.tenant_id', 'default', false);

-- Server 运行账号与初始化/迁移管理账号分离。默认密码仅用于本地开发，生产部署必须覆盖。
DO $vogo_app_role$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'vogo_app') THEN
        CREATE ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD '123456';
    END IF;
END
$vogo_app_role$;
ALTER ROLE vogo_app LOGIN NOSUPERUSER NOBYPASSRLS;
DO $vogo_app_database$
BEGIN
    EXECUTE format('GRANT CONNECT, CREATE ON DATABASE %I TO vogo_app', current_database());
END
$vogo_app_database$;

-- public.cron_distributed_lock
CREATE TABLE public.cron_distributed_lock (
    lock_key character varying(200) NOT NULL,
    owner character varying(64) DEFAULT ''::character varying NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    CONSTRAINT cron_distributed_lock_pkey PRIMARY KEY (lock_key)
);
-- public.server_node_lease
CREATE TABLE public.server_node_lease (
    node_id smallint NOT NULL,
    instance_id character varying(128) DEFAULT ''::character varying NOT NULL,
    hostname character varying(255) DEFAULT ''::character varying NOT NULL,
    pod_name character varying(255) DEFAULT ''::character varying NOT NULL,
    pod_uid character varying(128) DEFAULT ''::character varying NOT NULL,
    ip character varying(64) DEFAULT ''::character varying NOT NULL,
    lease_until timestamp with time zone NOT NULL,
    last_renew_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT server_node_lease_pkey PRIMARY KEY (node_id),
    CONSTRAINT server_node_lease_node_id_check CHECK (node_id >= 0 AND node_id <= 1023)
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
-- public.config_access_key_locator
CREATE TABLE public.config_access_key_locator (
    key_id character varying(64) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    app_id bigint NOT NULL,
    environment_id bigint NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    CONSTRAINT config_access_key_locator_pkey PRIMARY KEY (key_id)
);
-- public.agent_identity_locator
CREATE TABLE public.agent_identity_locator (
    token_id character varying(64) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    runtime_environment_id bigint NOT NULL,
    node_id bigint NOT NULL,
    agent_type character varying(32) NOT NULL,
    status character varying(16) DEFAULT 'active'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT agent_identity_locator_pkey PRIMARY KEY (token_id),
    CONSTRAINT chk_agent_identity_locator_type CHECK (agent_type IN ('task')),
    CONSTRAINT chk_agent_identity_locator_status CHECK (status IN ('active', 'disabled', 'revoked'))
);
-- public.job_trigger_identity_locator
CREATE TABLE public.job_trigger_identity_locator (
    token_id character varying(64) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    job_id bigint NOT NULL,
    status character varying(16) DEFAULT 'active'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT job_trigger_identity_locator_pkey PRIMARY KEY (token_id),
    CONSTRAINT chk_job_trigger_identity_locator_status CHECK (status IN ('active', 'revoked'))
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
-- public.platform_audit_log indexes
CREATE INDEX idx_platform_audit_created ON public.platform_audit_log USING btree (created_at);
CREATE INDEX idx_platform_audit_module ON public.platform_audit_log USING btree (module, action);
CREATE INDEX idx_platform_audit_target ON public.platform_audit_log USING btree (target_id);
CREATE INDEX idx_platform_audit_trace ON public.platform_audit_log USING btree (trace_id);
-- public.server_node_lease indexes
CREATE INDEX idx_server_node_lease_until ON public.server_node_lease USING btree (lease_until);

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
-- public.config_access_key_locator indexes
CREATE INDEX idx_config_access_key_locator_tenant ON public.config_access_key_locator USING btree (tenant_id, app_id, environment_id);
-- public.job identity locator indexes
CREATE INDEX idx_agent_identity_locator_tenant ON public.agent_identity_locator USING btree (tenant_id, runtime_environment_id, node_id);
CREATE INDEX idx_job_trigger_identity_locator_tenant ON public.job_trigger_identity_locator USING btree (tenant_id, job_id);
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
COMMENT ON TABLE public.cron_distributed_lock IS '定时任务跨实例锁';
COMMENT ON TABLE public.server_node_lease IS 'Server 分布式 Snowflake 节点租约表';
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
COMMENT ON TABLE public.config_access_key_locator IS '配置中心接入密钥租户定位索引，不保存密钥或配置内容';
COMMENT ON TABLE public.agent_identity_locator IS '通用 Agent Bearer token 租户与运行环境定位索引，仅保存公开 token_id 与路由字段，不保存密钥';
COMMENT ON TABLE public.job_trigger_identity_locator IS '任务 API 触发 token 租户定位索引，仅保存公开 token_id 与路由字段，不保存密钥';
COMMENT ON COLUMN public.tenant_package.max_users IS '最大用户数，0=不限';
COMMENT ON COLUMN public.tenant_package.max_storage IS '最大存储空间(MB)，0=不限';
COMMENT ON COLUMN public.tenant_package.menu_ids IS '可用菜单ID列表';
COMMENT ON COLUMN public.tenant_package.version IS '套餐版本号，菜单或配额变更时递增';
COMMENT ON COLUMN public.tenant_package.monthly_price_cents IS '套餐单月价格，单位分，0=免费或线下定价';
COMMENT ON TABLE public.tenant_package_sync_record IS '租户套餐菜单同步记录表';
COMMENT ON TABLE public.tenant_payment IS '租户支付流水表';
COMMENT ON TABLE public.tenant_payment_reconcile IS '租户支付对账记录表';
COMMENT ON TABLE public.tenant_quota IS '租户配额覆盖表';
COMMENT ON COLUMN public.tenant_quota.quota_key IS '配额项: max_users/max_storage';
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
-- seed: public.tenant
INSERT INTO public.tenant (id, name, schema_mode, schema_name, db_host, status, remark, created_at, updated_at, package_id, contact_name, contact_phone, contact_email, domain, logo, theme, expire_at, grace_days, sort, created_by, updated_by, deleted_by, deleted_at, archive_status, archived_at, purge_after, system_name)
VALUES
  ('default', '默认租户', 'shared', 'shared', NULL, 1, NULL, NOW(), NOW(), NULL, NULL, NULL, NULL, NULL, NULL, '{}', NULL, 7, 0, NULL, NULL, NULL, NULL, 'active', NULL, NULL, '');

GRANT USAGE ON SCHEMA public TO vogo_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO vogo_app;
GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA public TO vogo_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vogo_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO vogo_app;

COMMIT;
