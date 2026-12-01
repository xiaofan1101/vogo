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
    EXECUTE format('GRANT CREATE ON DATABASE %I TO vogo_schema_owner', current_database());
END
$vogo_app_database$;
GRANT USAGE, CREATE ON SCHEMA public TO vogo_schema_owner;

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
-- public.monitor_host_sample
CREATE TABLE public.monitor_host_sample (
    id bigint NOT NULL,
    instance_id character varying(128) NOT NULL,
    sampled_at timestamp with time zone NOT NULL,
    available boolean DEFAULT false NOT NULL,
    cpu_percent numeric(7,3) DEFAULT 0 NOT NULL,
    memory_total bigint DEFAULT 0 NOT NULL,
    memory_used bigint DEFAULT 0 NOT NULL,
    memory_percent numeric(7,3) DEFAULT 0 NOT NULL,
    disk_total bigint DEFAULT 0 NOT NULL,
    disk_used bigint DEFAULT 0 NOT NULL,
    disk_percent numeric(7,3) DEFAULT 0 NOT NULL,
    network_received_bytes bigint DEFAULT 0 NOT NULL,
    network_sent_bytes bigint DEFAULT 0 NOT NULL,
    process_cpu_percent numeric(7,3) DEFAULT 0 NOT NULL,
    process_memory_bytes bigint DEFAULT 0 NOT NULL,
    goroutine_num integer DEFAULT 0 NOT NULL,
    database_available boolean DEFAULT false NOT NULL,
    redis_available boolean DEFAULT false NOT NULL,
    message character varying(255) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT monitor_host_sample_pkey PRIMARY KEY (id),
    CONSTRAINT chk_monitor_host_sample_values CHECK (cpu_percent >= 0 AND memory_total >= 0 AND memory_used >= 0 AND memory_percent >= 0 AND disk_total >= 0 AND disk_used >= 0 AND disk_percent >= 0 AND network_received_bytes >= 0 AND network_sent_bytes >= 0 AND process_cpu_percent >= 0 AND process_memory_bytes >= 0 AND goroutine_num >= 0)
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
    CONSTRAINT tenant_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_archive_status CHECK (archive_status IN ('active', 'archived', 'purging', 'purged')),
    CONSTRAINT chk_tenant_platform CHECK (id <> 'default' OR (package_id IS NULL AND expire_at IS NULL AND status = 1)),
    CONSTRAINT chk_tenant_grace_days CHECK (grace_days BETWEEN 0 AND 365),
    CONSTRAINT chk_tenant_archive_timestamps CHECK (
        (archive_status = 'active' AND archived_at IS NULL AND purge_after IS NULL)
        OR (archive_status IN ('archived', 'purging', 'purged') AND archived_at IS NOT NULL AND purge_after IS NOT NULL)
    )
);
-- public.tenant_backup_record
CREATE TABLE public.tenant_backup_record (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    type character varying(16) DEFAULT 'manual'::character varying NOT NULL,
    status character varying(16) DEFAULT 'queued'::character varying NOT NULL,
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
    attempts integer DEFAULT 0 NOT NULL,
    lease_token character varying(64) DEFAULT '' NOT NULL,
    lease_until timestamp with time zone,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    CONSTRAINT tenant_backup_record_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_backup_attempts CHECK (attempts >= 0),
    CONSTRAINT chk_tenant_backup_type CHECK (type IN ('manual', 'archive')),
    CONSTRAINT chk_tenant_backup_status CHECK (status IN ('queued', 'running', 'success', 'failed')),
    CONSTRAINT chk_tenant_backup_lease CHECK (
        (status = 'running' AND lease_token <> '' AND lease_until IS NOT NULL)
        OR (status <> 'running' AND lease_token = '' AND lease_until IS NULL)
    )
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
    CONSTRAINT tenant_contract_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_contract_attachment CHECK (attachment_id >= 0),
    CONSTRAINT chk_tenant_contract_status CHECK (status IN ('draft', 'reviewing', 'approved', 'rejected', 'signed', 'archived'))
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
    CONSTRAINT tenant_invoice_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_invoice_amount CHECK (amount_cents >= 0),
    CONSTRAINT chk_tenant_invoice_attachment CHECK (attachment_id >= 0),
    CONSTRAINT chk_tenant_invoice_status CHECK (status IN ('applied', 'issued', 'rejected', 'voided')),
    CONSTRAINT chk_tenant_invoice_issued CHECK (status <> 'issued' OR (invoice_no <> '' AND issued_at IS NOT NULL))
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
    CONSTRAINT tenant_order_order_no_key UNIQUE (order_no),
    CONSTRAINT chk_tenant_order_amount CHECK (amount_cents >= 0),
    CONSTRAINT chk_tenant_order_months CHECK (months > 0),
    CONSTRAINT chk_tenant_order_status CHECK (status IN (1, 2, 3)),
    CONSTRAINT chk_tenant_order_currency CHECK (currency <> ''),
    CONSTRAINT chk_tenant_order_not_platform CHECK (tenant_id <> 'default')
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
    allow_custom_brand boolean DEFAULT false NOT NULL,
    CONSTRAINT tenant_package_pkey PRIMARY KEY (id)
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
    CONSTRAINT tenant_payment_callback_id_key UNIQUE (callback_id),
    CONSTRAINT chk_tenant_payment_amount CHECK (amount_cents >= 0),
    CONSTRAINT chk_tenant_payment_status CHECK (status IN ('success')),
    CONSTRAINT chk_tenant_payment_payload CHECK (jsonb_typeof(raw_payload) = 'object')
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
    CONSTRAINT tenant_payment_reconcile_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_payment_reconcile_status CHECK (status IN ('matched', 'mismatch'))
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
    status character varying(16) DEFAULT 'pending'::character varying NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    refunded_at timestamp with time zone,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now(),
    provider character varying(32) DEFAULT '' NOT NULL,
    provider_trade_no character varying(128) DEFAULT '' NOT NULL,
    provider_refund_no character varying(128) DEFAULT '' NOT NULL,
    next_query_at timestamp with time zone DEFAULT now() NOT NULL,
    last_query_at timestamp with time zone,
    last_error_code character varying(64) DEFAULT '' NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tenant_refund_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_refund_amount CHECK (amount_cents > 0),
    CONSTRAINT chk_tenant_refund_status CHECK (status IN ('pending', 'processing', 'success', 'closed', 'abnormal'))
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
-- public.monitor_host_sample indexes
CREATE UNIQUE INDEX uk_monitor_host_sample_instance_time ON public.monitor_host_sample USING btree (instance_id, sampled_at);
CREATE INDEX idx_monitor_host_sample_range ON public.monitor_host_sample USING btree (sampled_at DESC);
-- public.server_node_lease indexes
CREATE INDEX idx_server_node_lease_until ON public.server_node_lease USING btree (lease_until);

-- public.tenant indexes
CREATE INDEX idx_tenant_package_id ON public.tenant USING btree (package_id);
CREATE INDEX idx_tenant_archive_purge ON public.tenant USING btree (purge_after, id) WHERE (deleted_at IS NOT NULL AND archive_status IN ('archived', 'purging') AND purge_after IS NOT NULL);
CREATE UNIQUE INDEX uk_tenant_domain ON public.tenant USING btree (lower((domain)::text)) WHERE ((domain IS NOT NULL) AND ((domain)::text <> ''::text) AND (deleted_at IS NULL));
CREATE UNIQUE INDEX uk_tenant_isolated_schema_name ON public.tenant USING btree (schema_name) WHERE (schema_mode = 'isolated' AND deleted_at IS NULL);
-- public.tenant_backup_record indexes
CREATE INDEX idx_tenant_backup_queue ON public.tenant_backup_record (next_attempt_at, created_at, id) WHERE status = 'queued' AND type = 'manual';
CREATE INDEX idx_tenant_backup_lease ON public.tenant_backup_record (lease_until, id) WHERE status = 'running';
CREATE INDEX idx_tenant_backup_created ON public.tenant_backup_record USING btree (created_at);
CREATE INDEX idx_tenant_backup_status_created ON public.tenant_backup_record USING btree (status, created_at DESC);
CREATE INDEX idx_tenant_backup_tenant_created ON public.tenant_backup_record USING btree (tenant_id, created_at DESC);
CREATE INDEX idx_tenant_backup_archive_success ON public.tenant_backup_record USING btree (tenant_id) WHERE (type = 'archive' AND status = 'success');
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
-- public.job identity locator indexes
CREATE INDEX idx_agent_identity_locator_tenant ON public.agent_identity_locator USING btree (tenant_id, runtime_environment_id, node_id);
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
CREATE INDEX idx_tenant_refund_query ON public.tenant_refund (provider, next_query_at, id) WHERE status IN ('pending', 'processing', 'abnormal');
CREATE INDEX idx_tenant_refund_order ON public.tenant_refund USING btree (order_id);
CREATE INDEX idx_tenant_refund_tenant ON public.tenant_refund USING btree (tenant_id);
-- public.tenant_renewal_record indexes
CREATE INDEX idx_tenant_renewal_created_at ON public.tenant_renewal_record USING btree (created_at);
CREATE INDEX idx_tenant_renewal_tenant ON public.tenant_renewal_record USING btree (tenant_id);
-- public.tenant_subscription indexes
CREATE INDEX idx_tenant_subscription_expire ON public.tenant_subscription USING btree (expire_at);
CREATE INDEX idx_tenant_subscription_package ON public.tenant_subscription USING btree (package_id);
CREATE UNIQUE INDEX uk_tenant_subscription_active ON public.tenant_subscription USING btree (tenant_id) WHERE (deleted_at IS NULL);
COMMENT ON TABLE public.server_node_lease IS 'Server 分布式 Snowflake 节点租约表';
COMMENT ON TABLE public.platform_audit_log IS '平台控制面审计日志';
COMMENT ON TABLE public.monitor_host_sample IS 'Server 宿主机、进程与依赖健康全局历史采样';
COMMENT ON COLUMN public.tenant.status IS '状态: 1启用 2停用 3已过期 4宽限期';
COMMENT ON COLUMN public.tenant.package_id IS '关联套餐ID';
COMMENT ON COLUMN public.tenant.contact_name IS '联系人姓名';
COMMENT ON COLUMN public.tenant.contact_phone IS '联系人电话';
COMMENT ON COLUMN public.tenant.contact_email IS '联系人邮箱';
COMMENT ON COLUMN public.tenant.domain IS '独立域名';
COMMENT ON COLUMN public.tenant.expire_at IS '到期时间';
COMMENT ON COLUMN public.tenant.grace_days IS '宽限天数';
COMMENT ON COLUMN public.tenant.sort IS '排序';
COMMENT ON COLUMN public.tenant.archive_status IS '归档状态: active/archived/purging/purged';
COMMENT ON COLUMN public.tenant.archived_at IS '归档完成时间';
COMMENT ON COLUMN public.tenant.purge_after IS '允许清理租户 schema 的最早时间';
COMMENT ON TABLE public.tenant_backup_record IS '租户备份记录表';
COMMENT ON COLUMN public.tenant_backup_record.attempts IS '已领取执行次数，恢复重试也计入';
COMMENT ON COLUMN public.tenant_backup_record.lease_token IS '当前执行租约标识，防止过期执行者覆盖结果';
COMMENT ON COLUMN public.tenant_backup_record.lease_until IS '当前执行租约到期时间';
COMMENT ON COLUMN public.tenant_backup_record.next_attempt_at IS '下一次可领取时间';
COMMENT ON COLUMN public.tenant_backup_record.started_at IS '最近一次执行开始时间';
COMMENT ON COLUMN public.tenant_backup_record.finished_at IS '最终完成时间';
COMMENT ON COLUMN public.tenant_backup_record.status IS '状态: queued/running/success/failed';
COMMENT ON COLUMN public.tenant_backup_record.driver IS '备份文件存储驱动: local/s3/minio/oss';
COMMENT ON COLUMN public.tenant_backup_record.object_key IS '对象存储 Key，本地存储时为本地路径';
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
COMMENT ON TABLE public.agent_identity_locator IS '通用 Agent Bearer token 租户与运行环境定位索引，仅保存公开 token_id 与路由字段，不保存密钥';
COMMENT ON COLUMN public.tenant_package.max_users IS '最大用户数，0=不限';
COMMENT ON COLUMN public.tenant_package.max_storage IS '最大存储空间(MB)，0=不限';
COMMENT ON COLUMN public.tenant_package.menu_ids IS '可用菜单ID列表';
COMMENT ON COLUMN public.tenant_package.version IS '套餐版本号，菜单或配额变更时递增';
COMMENT ON COLUMN public.tenant_package.monthly_price_cents IS '套餐单月价格，单位分，0=免费或线下定价';
COMMENT ON COLUMN public.tenant_package.allow_custom_brand IS '是否允许租户自定义品牌（系统名称、Logo、主色等），关闭时使用平台品牌';
COMMENT ON TABLE public.tenant_package_sync_record IS '租户套餐菜单同步记录表';
COMMENT ON TABLE public.tenant_payment IS '租户支付流水表';
COMMENT ON TABLE public.tenant_payment_reconcile IS '租户支付对账记录表';
COMMENT ON TABLE public.tenant_quota IS '租户配额覆盖表';
COMMENT ON COLUMN public.tenant_quota.quota_key IS '配额项: max_users/max_storage/rate_limit_scale';
COMMENT ON COLUMN public.tenant_quota.quota_value IS '覆盖值：max_users/max_storage 为 0 表示不限制；rate_limit_scale 为后台限流倍率（1-1000，租户额度=每账号额度×倍率）';
COMMENT ON TABLE public.tenant_refund IS '租户退款记录表';
COMMENT ON COLUMN public.tenant_refund.status IS '退款状态: pending/processing/success/closed/abnormal';
COMMENT ON COLUMN public.tenant_refund.provider IS '退款申请时的支付渠道快照';
COMMENT ON COLUMN public.tenant_refund.provider_trade_no IS '原成功支付的渠道交易号快照';
COMMENT ON COLUMN public.tenant_refund.provider_refund_no IS '渠道退款单号';
COMMENT ON COLUMN public.tenant_refund.next_query_at IS '下一次允许查询渠道退款状态的时间';
COMMENT ON COLUMN public.tenant_refund.last_query_at IS '最近一次查询渠道退款状态的时间';
COMMENT ON COLUMN public.tenant_refund.last_error_code IS '最近查询错误分类，不保存渠道原始敏感响应';
COMMENT ON TABLE public.tenant_renewal_record IS '租户续费记录表';
COMMENT ON COLUMN public.tenant_renewal_record.months IS '续费月数';
COMMENT ON COLUMN public.tenant_renewal_record.old_expire_at IS '续费前到期时间';
COMMENT ON COLUMN public.tenant_renewal_record.new_expire_at IS '续费后到期时间';
COMMENT ON TABLE public.tenant_subscription IS '租户订阅表';
-- seed: public.tenant
INSERT INTO public.tenant (id, name, schema_mode, schema_name, db_host, status, remark, created_at, updated_at, package_id, contact_name, contact_phone, contact_email, domain, expire_at, grace_days, sort, created_by, updated_by, deleted_by, deleted_at, archive_status, archived_at, purge_after)
VALUES
  ('default', '默认租户', 'shared', 'shared', NULL, 1, NULL, NOW(), NOW(), NULL, NULL, NULL, NULL, NULL, NULL, 7, 0, NULL, NULL, NULL, NULL, 'active', NULL, NULL);

-- isolated schema 的 DDL 必须与租户元数据处于同一事务。函数 owner 无登录能力，
-- 运行角色只能执行该固定流程，不能直接获得数据库 CREATE 或任意 DDL 权限。
GRANT SELECT ON public.tenant TO vogo_schema_owner;
CREATE OR REPLACE FUNCTION public.vogo_provision_tenant_schema(target_schema text)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $vogo_provision_tenant_schema$
DECLARE
    source_table record;
    isolation_policy name;
BEGIN
    IF target_schema IS NULL OR octet_length(target_schema) > 63 OR target_schema !~ '^tenant_[a-z0-9_]+$' THEN
        RAISE EXCEPTION 'invalid isolated tenant schema' USING ERRCODE = '22023';
    END IF;
    IF NOT EXISTS (
        SELECT 1
          FROM public.tenant
         WHERE schema_mode = 'isolated'
           AND schema_name = target_schema
           AND deleted_at IS NULL
    ) THEN
        RAISE EXCEPTION 'isolated tenant schema is not registered' USING ERRCODE = '42501';
    END IF;

    EXECUTE format('CREATE SCHEMA %I AUTHORIZATION vogo_schema_owner', target_schema);
    IF NOT EXISTS (
        SELECT 1
          FROM pg_catalog.pg_namespace namespace
          JOIN pg_catalog.pg_roles schema_owner ON schema_owner.oid = namespace.nspowner
         WHERE namespace.nspname = target_schema
           AND schema_owner.rolname = 'vogo_schema_owner'
    ) THEN
        RAISE EXCEPTION 'isolated tenant schema owner verification failed' USING ERRCODE = '42501';
    END IF;
    EXECUTE format('GRANT USAGE ON SCHEMA %I TO vogo_app', target_schema);
    EXECUTE format('REVOKE ALL ON SCHEMA %I FROM vogo_ddl', target_schema);

    FOR source_table IN
        SELECT table_info.tablename AS table_name
          FROM pg_catalog.pg_tables table_info
          JOIN pg_catalog.pg_namespace namespace ON namespace.nspname = table_info.schemaname
          JOIN pg_catalog.pg_class relation
            ON relation.relnamespace = namespace.oid
           AND relation.relname = table_info.tablename
         WHERE table_info.schemaname = 'shared'
           AND relation.relrowsecurity
           AND relation.relforcerowsecurity
           AND EXISTS (
               SELECT 1
                 FROM pg_catalog.pg_policies policy
                WHERE policy.schemaname = table_info.schemaname
                  AND policy.tablename = table_info.tablename
                  AND policy.policyname = ('tenant_isolation_' || table_info.tablename)::name
           )
         ORDER BY table_info.tablename
    LOOP
        EXECUTE format(
            'CREATE TABLE %I.%I (LIKE %I.%I INCLUDING ALL)',
            target_schema,
            source_table.table_name,
            'shared',
            source_table.table_name
        );
        IF NOT EXISTS (
            SELECT 1
              FROM pg_catalog.pg_attribute attribute
              JOIN pg_catalog.pg_class relation ON relation.oid = attribute.attrelid
              JOIN pg_catalog.pg_namespace namespace ON namespace.oid = relation.relnamespace
             WHERE namespace.nspname = target_schema
               AND relation.relname = source_table.table_name
               AND attribute.attname = 'tenant_id'
               AND attribute.attnum > 0
               AND NOT attribute.attisdropped
        ) THEN
            RAISE EXCEPTION 'isolated tenant table % lacks tenant_id', source_table.table_name USING ERRCODE = '42501';
        END IF;
        isolation_policy := ('tenant_isolation_' || source_table.table_name)::name;
        EXECUTE format('ALTER TABLE %I.%I ENABLE ROW LEVEL SECURITY', target_schema, source_table.table_name);
        EXECUTE format('ALTER TABLE %I.%I FORCE ROW LEVEL SECURITY', target_schema, source_table.table_name);
        EXECUTE format(
            'CREATE POLICY %I ON %I.%I USING ((tenant_id)::text = current_setting(''app.tenant_id''::text, true)) WITH CHECK ((tenant_id)::text = current_setting(''app.tenant_id''::text, true))',
            isolation_policy,
            target_schema,
            source_table.table_name
        );
    END LOOP;

    IF EXISTS (
        SELECT 1
          FROM pg_catalog.pg_class relation
          JOIN pg_catalog.pg_namespace namespace ON namespace.oid = relation.relnamespace
          JOIN pg_catalog.pg_roles table_owner ON table_owner.oid = relation.relowner
         WHERE namespace.nspname = target_schema
           AND relation.relkind = 'r'
           AND (
               table_owner.rolname <> 'vogo_schema_owner'
               OR NOT relation.relrowsecurity
               OR NOT relation.relforcerowsecurity
               OR NOT EXISTS (
                   SELECT 1
                     FROM pg_catalog.pg_attribute attribute
                    WHERE attribute.attrelid = relation.oid
                      AND attribute.attname = 'tenant_id'
                      AND attribute.attnum > 0
                      AND NOT attribute.attisdropped
               )
               OR NOT EXISTS (
                   SELECT 1
                     FROM pg_catalog.pg_policies policy
                    WHERE policy.schemaname = target_schema
                      AND policy.tablename = relation.relname
                      AND policy.policyname = ('tenant_isolation_' || relation.relname)::name
                      AND policy.qual LIKE '%tenant_id%current_setting%app.tenant_id%'
                      AND policy.with_check LIKE '%tenant_id%current_setting%app.tenant_id%'
               )
           )
    ) THEN
        RAISE EXCEPTION 'isolated tenant schema security verification failed' USING ERRCODE = '42501';
    END IF;

    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA %I TO vogo_app', target_schema);
    EXECUTE format('GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA %I TO vogo_app', target_schema);
    EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA %I GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vogo_app', target_schema);
    EXECUTE format('ALTER DEFAULT PRIVILEGES IN SCHEMA %I GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO vogo_app', target_schema);
END
$vogo_provision_tenant_schema$;
ALTER FUNCTION public.vogo_provision_tenant_schema(text) OWNER TO vogo_schema_owner;
REVOKE ALL ON FUNCTION public.vogo_provision_tenant_schema(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.vogo_provision_tenant_schema(text) FROM vogo_ddl;
GRANT EXECUTE ON FUNCTION public.vogo_provision_tenant_schema(text) TO vogo_app;

-- 可视化建表只接受结构化列定义。登录角色 vogo_ddl 没有任何业务 schema CREATE，
-- 新表天然归属 NOLOGIN 的 vogo_schema_owner，不能由 DDL 登录凭据 ALTER/DROP 或绕过 RLS。
CREATE OR REPLACE FUNCTION public.vogo_create_visual_table(
    target_schema text,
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
    IF target_schema IS NULL
       OR octet_length(target_schema) > 63
       OR target_schema !~ '^[A-Za-z_][A-Za-z0-9_]*$'
       OR (
           target_schema <> 'shared'
           AND (
               target_schema !~ '^tenant_[a-z0-9_]+$'
               OR NOT EXISTS (
                   SELECT 1
                     FROM public.tenant
                    WHERE schema_mode = 'isolated'
                      AND schema_name = target_schema
                      AND deleted_at IS NULL
               )
           )
       ) THEN
        RAISE EXCEPTION 'invalid or unmanaged visual table schema' USING ERRCODE = '22023';
    END IF;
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
    -- 请求事务的 search_path 是“租户 schema, public”：与 public、pg_catalog 中任何关系同名的表会遮蔽平台表。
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
            column_definition := column_definition || ' DEFAULT current_setting(''app.tenant_id''::text, true)';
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
ALTER FUNCTION public.vogo_create_visual_table(text, text, jsonb, text) OWNER TO vogo_schema_owner;
REVOKE ALL ON FUNCTION public.vogo_create_visual_table(text, text, jsonb, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.vogo_create_visual_table(text, text, jsonb, text) FROM vogo_app;
GRANT EXECUTE ON FUNCTION public.vogo_create_visual_table(text, text, jsonb, text) TO vogo_ddl;

GRANT USAGE ON SCHEMA public TO vogo_app;
GRANT USAGE ON SCHEMA public TO vogo_ddl;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO vogo_app;
GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA public TO vogo_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vogo_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO vogo_app;

COMMIT;

-- BEGIN OPEN API MANAGEMENT
-- Global lookup only; no secrets or business payloads are stored here.
CREATE TABLE public.open_api_access_locator (
    key_id varchar(64) PRIMARY KEY,
    kind varchar(16) NOT NULL CHECK (kind IN ('token','public')),
    tenant_id varchar(64) NOT NULL,
    record_id bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (tenant_id, kind, record_id)
);
COMMENT ON TABLE public.open_api_access_locator IS '开放接口定位；与对应租户 Token 或注册记录事务同步，孤儿拒绝访问';
COMMENT ON COLUMN public.open_api_access_locator.record_id IS 'kind 指定的同租户主记录强引用；创建删除在同一事务，无外键';
GRANT SELECT, INSERT, UPDATE, DELETE ON public.open_api_access_locator TO vogo_app;
-- END OPEN API MANAGEMENT

-- BEGIN STORAGE CONFIG
-- 平台维护的附件存储配置；附件记录上传时使用的配置，下载、删除按该配置执行。
CREATE TABLE public.sys_storage_config (
id bigint PRIMARY KEY,
name varchar(64) NOT NULL,
driver varchar(16) NOT NULL CHECK(driver IN ('local','s3','minio','oss')),
local_path varchar(255) NOT NULL DEFAULT '',
endpoint varchar(255) NOT NULL DEFAULT '',
bucket varchar(128) NOT NULL DEFAULT '',
region varchar(64) NOT NULL DEFAULT '',
public_base_url varchar(255) NOT NULL DEFAULT '',
access_key varchar(255) NOT NULL DEFAULT '',
secret_cipher text NOT NULL DEFAULT '',
is_default boolean NOT NULL DEFAULT false,
status smallint NOT NULL DEFAULT 1 CHECK(status IN (1,2)),
in_use boolean NOT NULL DEFAULT false,
remark varchar(255) NOT NULL DEFAULT '',
created_by bigint, updated_by bigint,
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_sys_storage_config_default ON public.sys_storage_config (is_default) WHERE is_default;
COMMENT ON TABLE public.sys_storage_config IS '平台附件存储配置；新上传使用默认配置，已使用的配置只能停用不能删除';
COMMENT ON COLUMN public.sys_storage_config.access_key IS 'AccessKey ID；S3 / MinIO 为空时使用环境变量或云上角色凭据';
COMMENT ON COLUMN public.sys_storage_config.secret_cipher IS '加密后的 SecretKey，接口不回传';
COMMENT ON COLUMN public.sys_storage_config.in_use IS '已有附件使用该配置，之后只能停用';
GRANT SELECT,INSERT,UPDATE,DELETE ON public.sys_storage_config TO vogo_app;
INSERT INTO public.sys_storage_config (id, name, driver, local_path, is_default, status, remark)
VALUES (1, '本地存储', 'local', './resource/upload', true, 1, '平台内置的本地存储');
CREATE TABLE public.sys_storage_migration (
id bigint PRIMARY KEY,
source_config_id bigint NOT NULL,
target_config_id bigint NOT NULL,
status varchar(16) NOT NULL DEFAULT 'running' CHECK(status IN ('running','done','stopped')),
total_count integer NOT NULL DEFAULT 0,
migrated_count integer NOT NULL DEFAULT 0,
failed_count integer NOT NULL DEFAULT 0,
cursor_tenant_id varchar(32) NOT NULL DEFAULT '',
cursor_attachment_id bigint NOT NULL DEFAULT 0,
last_error text NOT NULL DEFAULT '',
consecutive_failures integer NOT NULL DEFAULT 0,
created_by bigint,
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz,
CHECK(source_config_id <> target_config_id)
);
CREATE UNIQUE INDEX uk_sys_storage_migration_running ON public.sys_storage_migration ((true)) WHERE status = 'running';
COMMENT ON TABLE public.sys_storage_migration IS '附件存储迁移任务；把文件复制到目标配置后改指向目标，源对象保留，同一时间只运行一个';
COMMENT ON COLUMN public.sys_storage_migration.status IS 'running 进行中；done 已处理完全部文件；stopped 管理员停止或目标存储不可用而停止，last_error 说明原因';
COMMENT ON COLUMN public.sys_storage_migration.consecutive_failures IS '连续写入目标存储失败的次数；成功一次清零，达到上限后停止迁移';
COMMENT ON COLUMN public.sys_storage_migration.cursor_tenant_id IS '按租户编号顺序处理，记录正在处理的租户';
COMMENT ON COLUMN public.sys_storage_migration.cursor_attachment_id IS '当前租户已处理到的附件编号，失败的文件跳过并计入 failed_count';
GRANT SELECT,INSERT,UPDATE,DELETE ON public.sys_storage_migration TO vogo_app;
-- END STORAGE CONFIG

-- BEGIN MEMBER AUTHENTICATION
-- Member social login: current platform objects.
CREATE TABLE public.platform_member_oauth_app (
id bigint PRIMARY KEY,
provider varchar(24) NOT NULL CHECK(provider IN ('wechat_open','wechat_mp','qq','douyin','alipay','github','google','apple')),
name varchar(100) NOT NULL,
client_id varchar(256) NOT NULL,
identity_namespace varchar(512) NOT NULL,
credentials_cipher text NOT NULL,
status smallint NOT NULL DEFAULT 2 CHECK(status IN (1,2)),
version bigint NOT NULL DEFAULT 1 CHECK(version>0),
security_version bigint NOT NULL DEFAULT 1 CHECK(security_version>0),
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE public.platform_member_oauth_app IS '平台托管会员第三方应用；密文凭据只由认证服务和有权平台管理路径读取';

GRANT SELECT,INSERT,UPDATE,DELETE ON public.platform_member_oauth_app TO vogo_app;

CREATE TABLE public.platform_member_oauth_app_tenant (
id bigint PRIMARY KEY,
app_id bigint NOT NULL,
tenant_id varchar(32) NOT NULL,
status smallint NOT NULL DEFAULT 1 CHECK(status IN (1,2)),
version bigint NOT NULL DEFAULT 1 CHECK(version>0),
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,app_id)
);
COMMENT ON TABLE public.platform_member_oauth_app_tenant IS '公共应用的租户授权强关联；写入时锁定有效应用和租户';

GRANT SELECT,INSERT,UPDATE,DELETE ON public.platform_member_oauth_app_tenant TO vogo_app;

CREATE TABLE public.platform_member_oauth_grant (
id bigint PRIMARY KEY,
app_id bigint NOT NULL,
authorization_namespace varchar(512) NOT NULL,
subject_hash varchar(64) NOT NULL,
status varchar(16) NOT NULL DEFAULT 'active' CHECK(status IN ('active','revoking','revoked')),
generation bigint NOT NULL DEFAULT 1 CHECK(generation>0),
active_reference_count bigint NOT NULL DEFAULT 0 CHECK(active_reference_count>=0),
credential_cipher text NOT NULL DEFAULT '',
updated_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(authorization_namespace,subject_hash)
);
COMMENT ON TABLE public.platform_member_oauth_grant IS '共享上游授权与撤销世代；跨租户引用只供平台认证编排';

GRANT SELECT,INSERT,UPDATE,DELETE ON public.platform_member_oauth_grant TO vogo_app;
-- END MEMBER AUTHENTICATION
