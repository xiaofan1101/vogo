-- ============================================
-- Vogo 后台管理系统 - public schema 当前态初始化脚本
-- 生成日期: 2026-05-18
-- 说明: 当前态初始化快照，不包含历史迁移过程；执行前由操作者自行准备空数据库。
-- 执行顺序: 建表账号（如 Archery）依次执行本文件和 shared.sql，只建表、索引、RLS 和写种子数据，不涉及任何数据库账号；
--           之后由运维执行 roles.sql 给运行账号授权。
-- ============================================

BEGIN;

-- 新建的数据库自带 public；被删过时按 PostgreSQL 默认的属主 pg_database_owner 建回。需要建表账号在库上有 CREATE 权限，数据库属主默认就有。
CREATE SCHEMA IF NOT EXISTS public AUTHORIZATION pg_database_owner;

-- 模糊搜索（列 ILIKE '%关键字%'）用的 trigram 索引（shared.sql 里 gin_trgm_ops 的索引）要 pg_trgm 扩展；
-- 关键字和等值筛选（渠道、状态等）合成一个 GIN 索引要 btree_gin 扩展（2026-12-15 维护人定）。两个都是 PostgreSQL
-- 自带的可信扩展：在库上有 CREATE 权限的建表账号就能装。各家云和自建的要求见 docs/vogo/development/database.md
-- 的「部署前数据库要满足的条件」。
CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;
CREATE EXTENSION IF NOT EXISTS btree_gin WITH SCHEMA public;

SELECT set_config('app.tenant_id', 'default', false);

-- public.server_node
CREATE TABLE public.server_node (
    node_id smallint NOT NULL,
    instance_id character varying(128) DEFAULT ''::character varying NOT NULL,
    hostname character varying(255) DEFAULT ''::character varying NOT NULL,
    pod_name character varying(255) DEFAULT ''::character varying NOT NULL,
    pod_uid character varying(128) DEFAULT ''::character varying NOT NULL,
    ip character varying(64) DEFAULT ''::character varying NOT NULL,
    version character varying(64) DEFAULT ''::character varying NOT NULL,
    build_commit character varying(64) DEFAULT ''::character varying NOT NULL,
    built_at timestamp with time zone,
    started_at timestamp with time zone DEFAULT now() NOT NULL,
    master_keys jsonb DEFAULT '[]'::jsonb NOT NULL,
    master_key_sync_public_key text DEFAULT ''::text NOT NULL,
    master_key_sync_signature character varying(64) DEFAULT ''::character varying NOT NULL,
    master_keys_reported_at timestamp with time zone,
    lease_until timestamp with time zone NOT NULL,
    last_renew_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    master_key_probe jsonb,
    master_key_probed_at timestamp with time zone,
    host_disks jsonb DEFAULT '[]'::jsonb NOT NULL,
    host_disks_at timestamp with time zone,
    CONSTRAINT server_node_host_disks_check CHECK (jsonb_typeof(host_disks) = 'array'),
    CONSTRAINT server_node_master_key_probe_check CHECK (jsonb_typeof(master_key_probe) = 'object'),
    CONSTRAINT server_node_pkey PRIMARY KEY (node_id),
    CONSTRAINT server_node_node_id_check CHECK (node_id >= 0 AND node_id <= 1023),
    CONSTRAINT server_node_master_keys_check CHECK (jsonb_typeof(master_keys) = 'array')
);

-- public.monitor_host_sample
CREATE TABLE public.monitor_host_sample (
    id bigint NOT NULL,
    instance_id character varying(128) NOT NULL,
    node_id smallint,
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
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT monitor_host_sample_pkey PRIMARY KEY (id),
    CONSTRAINT chk_monitor_host_sample_values CHECK (cpu_percent >= 0 AND memory_total >= 0 AND memory_used >= 0 AND memory_percent >= 0 AND disk_total >= 0 AND disk_used >= 0 AND disk_percent >= 0 AND network_received_bytes >= 0 AND network_sent_bytes >= 0 AND process_cpu_percent >= 0 AND process_memory_bytes >= 0 AND goroutine_num >= 0)
);
-- public.tenant
CREATE TABLE public.tenant (
    id character varying(32) NOT NULL,
    name character varying(100) NOT NULL,
    status smallint DEFAULT 1,
    remark text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    package_id character varying(32),
    contact_name character varying(50),
    contact_phone character varying(20),
    contact_email character varying(100),
    domain character varying(200),
    expire_at timestamp with time zone,
    grace_days integer DEFAULT 7,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    deleted_at timestamp with time zone,
    archive_status character varying(16) DEFAULT 'active'::character varying NOT NULL,
    archived_at timestamp with time zone,
    purge_after timestamp with time zone,
    quota_max_users bigint,
    quota_max_storage bigint,
    quota_rate_limit_scale integer,
    CONSTRAINT tenant_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_quota_max_users CHECK (quota_max_users IS NULL OR quota_max_users >= 0),
    CONSTRAINT chk_tenant_quota_max_storage CHECK (quota_max_storage IS NULL OR quota_max_storage >= 0),
    CONSTRAINT chk_tenant_quota_rate_limit_scale CHECK (quota_rate_limit_scale IS NULL OR quota_rate_limit_scale BETWEEN 1 AND 1000),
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
    language character varying(16) DEFAULT 'zh-CN'::character varying NOT NULL,
    created_by bigint,
    updated_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    driver character varying(16) DEFAULT 'local'::character varying NOT NULL,
    object_key character varying(1024) DEFAULT ''::character varying NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    lease_token character varying(64) DEFAULT '' NOT NULL,
    lease_until timestamp with time zone,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    expires_at timestamp with time zone,
    progress jsonb DEFAULT '{}'::jsonb NOT NULL,
    storage_config_id bigint,
    CONSTRAINT tenant_backup_record_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_backup_attempts CHECK (attempts >= 0),
    CONSTRAINT chk_tenant_backup_type CHECK (type IN ('manual', 'archive', 'data_export')),
    CONSTRAINT chk_tenant_backup_progress CHECK (jsonb_typeof(progress) = 'object'),
    CONSTRAINT chk_tenant_backup_status CHECK (status IN ('queued', 'running', 'success', 'failed', 'expired')),
    CONSTRAINT chk_tenant_backup_data_export_expiry CHECK ((type = 'data_export') = (expires_at IS NOT NULL)),
    CONSTRAINT chk_tenant_backup_expired_status CHECK (status <> 'expired' OR type = 'data_export'),
    CONSTRAINT chk_tenant_backup_storage CHECK ((driver = 'local') = (storage_config_id IS NULL)),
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
    created_at timestamp with time zone DEFAULT now() NOT NULL,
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
    created_at timestamp with time zone DEFAULT now() NOT NULL,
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
-- public.tenant_member_restore
CREATE TABLE public.tenant_member_restore (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    backup_id character varying(32) NOT NULL,
    scope character varying(16) NOT NULL,
    member_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    status character varying(16) DEFAULT 'queued'::character varying NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    lease_token character varying(64) DEFAULT '' NOT NULL,
    lease_until timestamp with time zone,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    cursor_member_id bigint DEFAULT 0 NOT NULL,
    total_count integer DEFAULT 0 NOT NULL,
    processed_count integer DEFAULT 0 NOT NULL,
    restored_count integer DEFAULT 0 NOT NULL,
    skipped_count integer DEFAULT 0 NOT NULL,
    skips jsonb DEFAULT '[]'::jsonb NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    created_by bigint DEFAULT 0 NOT NULL,
    created_by_name character varying(64) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tenant_member_restore_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_member_restore_scope CHECK (scope IN ('members', 'changed')),
    CONSTRAINT chk_tenant_member_restore_status CHECK (status IN ('queued', 'running', 'success', 'failed')),
    CONSTRAINT chk_tenant_member_restore_member_ids CHECK (jsonb_typeof(member_ids) = 'array'),
    CONSTRAINT chk_tenant_member_restore_skips CHECK (jsonb_typeof(skips) = 'array'),
    CONSTRAINT chk_tenant_member_restore_counts CHECK (attempts >= 0 AND total_count >= 0 AND processed_count >= 0 AND restored_count >= 0 AND skipped_count >= 0),
    CONSTRAINT chk_tenant_member_restore_lease CHECK (
        (status = 'running' AND lease_token <> '' AND lease_until IS NOT NULL)
        OR (status <> 'running' AND lease_token = '' AND lease_until IS NULL)
    )
);
-- public.tenant_restore
CREATE TABLE public.tenant_restore (
    id character varying(32) NOT NULL,
    tenant_id character varying(32) NOT NULL,
    backup_id character varying(32) NOT NULL,
    status character varying(16) DEFAULT 'queued'::character varying NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    lease_token character varying(64) DEFAULT ''::character varying NOT NULL,
    lease_until timestamp with time zone,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    error character varying(255) DEFAULT ''::character varying NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    renamed_admins jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_by bigint DEFAULT 0 NOT NULL,
    created_by_name character varying(64) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tenant_restore_pkey PRIMARY KEY (id),
    CONSTRAINT chk_tenant_restore_status CHECK (status IN ('queued', 'running', 'success', 'failed')),
    CONSTRAINT chk_tenant_restore_attempts CHECK (attempts >= 0),
    CONSTRAINT chk_tenant_restore_text_params CHECK (jsonb_typeof(text_params) = 'object'),
    CONSTRAINT chk_tenant_restore_renamed_admins CHECK (jsonb_typeof(renamed_admins) = 'array'),
    CONSTRAINT chk_tenant_restore_lease CHECK (
        (status = 'running' AND lease_token <> '' AND lease_until IS NOT NULL)
        OR (status <> 'running' AND lease_token = '' AND lease_until IS NULL)
    )
);
-- public.tenant_maintenance
CREATE TABLE public.tenant_maintenance (
    tenant_id character varying(32) NOT NULL,
    started_at timestamp with time zone DEFAULT now() NOT NULL,
    started_by bigint DEFAULT 0 NOT NULL,
    started_by_name character varying(64) DEFAULT ''::character varying NOT NULL,
    CONSTRAINT tenant_maintenance_pkey PRIMARY KEY (tenant_id)
);
-- public.platform_maintenance
CREATE TABLE public.platform_maintenance (
    id boolean DEFAULT true NOT NULL,
    started_at timestamp with time zone DEFAULT now() NOT NULL,
    started_by bigint DEFAULT 0 NOT NULL,
    started_by_name character varying(64) DEFAULT ''::character varying NOT NULL,
    CONSTRAINT platform_maintenance_pkey PRIMARY KEY (id),
    CONSTRAINT chk_platform_maintenance_single CHECK (id)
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
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now(),
    deleted_at timestamp with time zone,
    order_type character varying(16) DEFAULT 'platform'::character varying NOT NULL,
    CONSTRAINT tenant_order_pkey PRIMARY KEY (id),
    CONSTRAINT tenant_order_order_no_key UNIQUE (order_no),
    CONSTRAINT chk_tenant_order_amount CHECK (amount_cents >= 0),
    CONSTRAINT chk_tenant_order_months CHECK (months > 0),
    CONSTRAINT chk_tenant_order_status CHECK (status IN (1, 2, 3)),
    CONSTRAINT chk_tenant_order_currency CHECK (currency <> ''),
    CONSTRAINT chk_tenant_order_type CHECK (order_type IN ('platform', 'renewal')),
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
    sort integer DEFAULT 0 NOT NULL,
    remark text,
    created_by bigint,
    updated_by bigint,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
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
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tenant_payment_pkey PRIMARY KEY (id),
    CONSTRAINT tenant_payment_callback_id_key UNIQUE (callback_id),
    CONSTRAINT chk_tenant_payment_amount CHECK (amount_cents >= 0),
    CONSTRAINT chk_tenant_payment_status CHECK (status IN ('success')),
    CONSTRAINT chk_tenant_payment_payload CHECK (jsonb_typeof(raw_payload) = 'object')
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
    created_at timestamp with time zone DEFAULT now() NOT NULL,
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
    source character varying(16) NOT NULL,
    order_no character varying(64) DEFAULT ''::character varying NOT NULL,
    old_expire_at timestamp with time zone,
    new_expire_at timestamp with time zone NOT NULL,
    operator_id bigint,
    remark text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT chk_tenant_renewal_source CHECK (source IN ('platform', 'order')),
    CONSTRAINT tenant_renewal_record_pkey PRIMARY KEY (id)
);
-- public.tenant_provision
CREATE TABLE public.tenant_provision (
    tenant_id character varying(32) NOT NULL,
    name character varying(100) NOT NULL,
    package_id character varying(32) NOT NULL,
    contact_name character varying(50) DEFAULT ''::character varying NOT NULL,
    contact_phone character varying(20) DEFAULT ''::character varying NOT NULL,
    contact_email character varying(100) DEFAULT ''::character varying NOT NULL,
    domain character varying(200) DEFAULT ''::character varying NOT NULL,
    expire_at timestamp with time zone NOT NULL,
    grace_days integer DEFAULT 7 NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark text DEFAULT ''::text NOT NULL,
    quota_overrides jsonb DEFAULT '{}'::jsonb NOT NULL,
    reprovision boolean DEFAULT false NOT NULL,
    admin_user_id bigint NOT NULL,
    admin_password_hash character varying(255) NOT NULL,
    admin_must_change_password boolean DEFAULT false NOT NULL,
    created_by bigint,
    state character varying(16) DEFAULT 'pending'::character varying NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    error character varying(255) DEFAULT ''::character varying NOT NULL,
    text_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    lease_until timestamp with time zone,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tenant_provision_pkey PRIMARY KEY (tenant_id),
    CONSTRAINT chk_tenant_provision_state CHECK (state IN ('pending', 'running', 'failed')),
    CONSTRAINT chk_tenant_provision_attempts CHECK (attempts >= 0),
    CONSTRAINT chk_tenant_provision_grace_days CHECK (grace_days BETWEEN 0 AND 365),
    CONSTRAINT chk_tenant_provision_lease CHECK ((state = 'running') = (lease_until IS NOT NULL)),
    CONSTRAINT chk_tenant_provision_text_params CHECK (jsonb_typeof(text_params) = 'object'),
    CONSTRAINT chk_tenant_provision_quota_overrides CHECK (jsonb_typeof(quota_overrides) = 'object')
);
-- public.monitor_host_sample indexes
CREATE UNIQUE INDEX uk_monitor_host_sample_instance_time ON public.monitor_host_sample USING btree (instance_id, sampled_at);
CREATE INDEX idx_monitor_host_sample_range ON public.monitor_host_sample USING btree (sampled_at DESC);
-- public.server_node indexes
CREATE INDEX idx_server_node_lease_until ON public.server_node USING btree (lease_until);

-- public.tenant indexes
CREATE INDEX idx_tenant_package_id ON public.tenant USING btree (package_id);
CREATE INDEX idx_tenant_archive_purge ON public.tenant USING btree (purge_after, id) WHERE (deleted_at IS NOT NULL AND archive_status IN ('archived', 'purging') AND purge_after IS NOT NULL);
CREATE UNIQUE INDEX uk_tenant_domain ON public.tenant USING btree (lower((domain)::text)) WHERE ((domain IS NOT NULL) AND ((domain)::text <> ''::text) AND (deleted_at IS NULL));
-- public.tenant_backup_record indexes
CREATE INDEX idx_tenant_backup_queue ON public.tenant_backup_record (next_attempt_at, created_at, id) WHERE status = 'queued' AND type IN ('manual', 'archive');
CREATE UNIQUE INDEX uk_tenant_backup_unfinished ON public.tenant_backup_record (tenant_id) WHERE type IN ('manual', 'archive') AND status IN ('queued', 'running');
CREATE INDEX idx_tenant_backup_lease ON public.tenant_backup_record (lease_until, id) WHERE status = 'running';
CREATE INDEX idx_tenant_backup_created ON public.tenant_backup_record USING btree (created_at);
CREATE INDEX idx_tenant_backup_status_created ON public.tenant_backup_record USING btree (status, created_at DESC);
CREATE INDEX idx_tenant_backup_tenant_created ON public.tenant_backup_record USING btree (tenant_id, created_at DESC);
CREATE INDEX idx_tenant_backup_archive_success ON public.tenant_backup_record USING btree (tenant_id) WHERE (type = 'archive' AND status = 'success');
CREATE UNIQUE INDEX uk_tenant_data_export_unfinished ON public.tenant_backup_record (tenant_id) WHERE type = 'data_export' AND status IN ('queued', 'running');
CREATE INDEX idx_tenant_data_export_queue ON public.tenant_backup_record (next_attempt_at, created_at, id) WHERE status = 'queued' AND type = 'data_export';
CREATE INDEX idx_tenant_data_export_expiry ON public.tenant_backup_record (expires_at, id) WHERE type = 'data_export' AND status IN ('success', 'failed');
-- public.tenant_contract indexes
CREATE INDEX idx_tenant_contract_order ON public.tenant_contract USING btree (order_id);
CREATE INDEX idx_tenant_contract_tenant ON public.tenant_contract USING btree (tenant_id);
CREATE INDEX idx_tenant_contract_created ON public.tenant_contract USING btree (created_at DESC) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_contract_reviewed ON public.tenant_contract USING btree (reviewed_at, id) WHERE (deleted_at IS NULL);
-- public.tenant_invoice indexes
CREATE INDEX idx_tenant_invoice_order ON public.tenant_invoice USING btree (order_id);
CREATE INDEX idx_tenant_invoice_tenant ON public.tenant_invoice USING btree (tenant_id);
CREATE INDEX idx_tenant_invoice_created ON public.tenant_invoice USING btree (created_at DESC) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_invoice_amount ON public.tenant_invoice USING btree (amount_cents, id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_invoice_number ON public.tenant_invoice USING btree (invoice_no, id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_invoice_issued ON public.tenant_invoice USING btree (issued_at, id) WHERE (deleted_at IS NULL);
-- public.tenant_member_restore indexes
-- 同一租户同时只能有一个排队或进行中的会员资料恢复：两个任务同时改同一批会员会互相覆盖。
CREATE UNIQUE INDEX uk_tenant_member_restore_unfinished ON public.tenant_member_restore (tenant_id) WHERE status IN ('queued', 'running');
-- 后台任务领取排队的（到了下次尝试时间）和租约已过期的运行中任务。
CREATE INDEX idx_tenant_member_restore_queue ON public.tenant_member_restore (next_attempt_at, created_at, id) WHERE status = 'queued';
CREATE INDEX idx_tenant_member_restore_lease ON public.tenant_member_restore (lease_until, id) WHERE status = 'running';
-- 平台备份列表里按备份列出它的会员资料恢复任务，新的在前。
CREATE INDEX idx_tenant_member_restore_backup ON public.tenant_member_restore (backup_id, created_at DESC, id DESC);
-- public.tenant_restore indexes
-- 同一租户同时只能有一个排队或进行中的恢复回原租户（和会员资料恢复的互斥在发起时锁住租户行再核对）。
CREATE UNIQUE INDEX uk_tenant_restore_unfinished ON public.tenant_restore (tenant_id) WHERE status IN ('queued', 'running');
-- 后台任务领取排队的（到了下次尝试时间）和租约已过期的运行中任务。
CREATE INDEX idx_tenant_restore_queue ON public.tenant_restore (next_attempt_at, created_at, id) WHERE status = 'queued';
CREATE INDEX idx_tenant_restore_lease ON public.tenant_restore (lease_until, id) WHERE status = 'running';
-- 平台备份的恢复弹窗按备份列出它的恢复任务，新的在前。
CREATE INDEX idx_tenant_restore_backup ON public.tenant_restore (backup_id, created_at DESC, id DESC);
-- public.tenant_order indexes
CREATE INDEX idx_tenant_order_package ON public.tenant_order USING btree (package_id);
CREATE INDEX idx_tenant_order_status ON public.tenant_order USING btree (status);
-- 单租户和平台订单分别按金额翻页。保留完整租户前缀供备份等包含已删除订单的查询使用。
CREATE INDEX idx_tenant_order_tenant ON public.tenant_order USING btree (tenant_id, amount_cents, id) INCLUDE (deleted_at);
CREATE INDEX idx_tenant_order_amount ON public.tenant_order USING btree (amount_cents, id) WHERE (deleted_at IS NULL);
CREATE INDEX idx_tenant_order_paid ON public.tenant_order USING btree (paid_at, id) WHERE (deleted_at IS NULL);
-- 同一租户同时只能有一笔待支付的续费申请：并发提交时由这个唯一索引兜底。
CREATE UNIQUE INDEX uk_tenant_order_pending_renewal ON public.tenant_order USING btree (tenant_id) WHERE (order_type = 'renewal' AND status = 1 AND deleted_at IS NULL);
-- 平台订单列表按创建时间倒序翻页（sCommerce.OrderList）。
CREATE INDEX idx_tenant_order_created ON public.tenant_order USING btree (created_at DESC) WHERE (deleted_at IS NULL);
-- public.tenant_package indexes
CREATE UNIQUE INDEX uk_tenant_package_code ON public.tenant_package USING btree (code) WHERE (deleted_at IS NULL);
-- public.job identity locator indexes
CREATE INDEX idx_agent_identity_locator_tenant ON public.agent_identity_locator USING btree (tenant_id, runtime_environment_id, node_id);
-- public.tenant_payment indexes
CREATE INDEX idx_tenant_payment_order ON public.tenant_payment USING btree (order_id);
CREATE INDEX idx_tenant_payment_tenant ON public.tenant_payment USING btree (tenant_id);
CREATE INDEX idx_tenant_payment_created ON public.tenant_payment USING btree (created_at DESC);
CREATE INDEX idx_tenant_payment_amount ON public.tenant_payment USING btree (amount_cents, id);
-- public.tenant_refund indexes
CREATE INDEX idx_tenant_refund_query ON public.tenant_refund (provider, next_query_at, id) WHERE status IN ('pending', 'processing', 'abnormal');
CREATE INDEX idx_tenant_refund_order ON public.tenant_refund USING btree (order_id);
CREATE INDEX idx_tenant_refund_tenant ON public.tenant_refund USING btree (tenant_id);
CREATE INDEX idx_tenant_refund_created ON public.tenant_refund USING btree (created_at DESC);
CREATE INDEX idx_tenant_refund_amount ON public.tenant_refund USING btree (amount_cents, id);
CREATE INDEX idx_tenant_refund_refunded ON public.tenant_refund USING btree (refunded_at, id);
-- public.tenant_renewal_record indexes
CREATE INDEX idx_tenant_renewal_created_at ON public.tenant_renewal_record USING btree (created_at);
CREATE INDEX idx_tenant_renewal_tenant ON public.tenant_renewal_record USING btree (tenant_id);
-- public.tenant_provision indexes
-- 创建中的租户先占住域名：和 uk_tenant_domain 一样不区分大小写，只收非空域名。
CREATE UNIQUE INDEX uk_tenant_provision_domain ON public.tenant_provision USING btree (lower((domain)::text)) WHERE ((domain)::text <> ''::text);
-- 后台建租户领取排队的行（pending 且到了下次尝试时间，或 running 但租约已过期）。
CREATE INDEX idx_tenant_provision_claim ON public.tenant_provision USING btree (state, next_attempt_at);
COMMENT ON TABLE public.server_node IS 'Server 节点：每个运行中的 Server 进程按 Snowflake 节点号租约占一行，后台「Server中心 → Server节点」读取';
COMMENT ON COLUMN public.server_node.master_key_probe IS '本节点最近一次主密钥探测的状态、失败项、原因编码和主密钥标识，不含密钥内容';
COMMENT ON COLUMN public.server_node.master_key_probed_at IS '本节点最近一次主密钥探测完成时间，未上报时为空';
COMMENT ON COLUMN public.server_node.host_disks IS '所在机器最近一次采集的磁盘分区：[{mountPoint, device, fsType, total, used, usedPercent, own}]，own 是程序目录所在的分区，不留历史';
COMMENT ON COLUMN public.server_node.host_disks_at IS 'host_disks 的采集时间，从未采到时为空';
COMMENT ON COLUMN public.server_node.master_keys IS '本节点主密钥目录里的本地主密钥：[{fingerprint, generatedAt}]，不含密钥内容';
COMMENT ON COLUMN public.server_node.master_key_sync_public_key IS '本进程同步主密钥用的临时 ML-KEM-1024 封装公钥（base64），解封私钥只在进程内存里';
COMMENT ON COLUMN public.server_node.master_key_sync_signature IS '节点号、实例标识和封装公钥的 HMAC（由配置文件里的 jwt.accessSecret 派生的密钥），发送方核对后才发主密钥';
COMMENT ON TABLE public.monitor_host_sample IS 'Server 宿主机、进程与依赖健康全局历史采样';
COMMENT ON COLUMN public.monitor_host_sample.node_id IS '采样进程的 Server 节点号（server_node.node_id），节点号会被后来的进程复用，要和 instance_id 一起认';
COMMENT ON COLUMN public.monitor_host_sample.text_params IS 'message 的参数：采集说明存翻译编码，读出时按查看人的语言渲染';
COMMENT ON COLUMN public.tenant.status IS '状态: 1启用 2停用 3已过期（只读，宽限天数过后停用）';
COMMENT ON COLUMN public.tenant.package_id IS '关联套餐ID';
COMMENT ON COLUMN public.tenant.contact_name IS '联系人姓名';
COMMENT ON COLUMN public.tenant.contact_phone IS '联系人电话';
COMMENT ON COLUMN public.tenant.contact_email IS '联系人邮箱';
COMMENT ON COLUMN public.tenant.domain IS '独立域名';
COMMENT ON COLUMN public.tenant.expire_at IS '到期时间';
COMMENT ON COLUMN public.tenant.grace_days IS '宽限天数';
COMMENT ON COLUMN public.tenant.quota_max_users IS '用户数配额覆盖值；为空时用套餐的值，0 表示不限';
COMMENT ON COLUMN public.tenant.quota_max_storage IS '存储配额覆盖值；为空时用套餐的值，0 表示不限';
COMMENT ON COLUMN public.tenant.quota_rate_limit_scale IS '后台限流倍率（1-1000，租户额度=每账号额度×倍率）；为空时用默认倍率 10';
COMMENT ON COLUMN public.tenant.archive_status IS '归档状态: active/archived/purging/purged';
COMMENT ON COLUMN public.tenant.archived_at IS '归档完成时间';
COMMENT ON COLUMN public.tenant.purge_after IS '允许清理租户数据的最早时间';
COMMENT ON TABLE public.tenant_member_restore IS '从备份恢复会员资料的后台任务：把指定会员（或备份里资料和现在不同的全部会员）的资料列改回备份里的值';
COMMENT ON COLUMN public.tenant_member_restore.backup_id IS '用的备份（tenant_backup_record.id，manual 或 archive）';
COMMENT ON COLUMN public.tenant_member_restore.scope IS '范围: members 指定会员（member_ids）/changed 备份里有、资料和现在不同的全部会员';
COMMENT ON COLUMN public.tenant_member_restore.member_ids IS '指定的会员编号（字符串数组，最多 1000 个）；scope=changed 时为空数组';
COMMENT ON COLUMN public.tenant_member_restore.status IS '状态: queued/running/success/failed';
COMMENT ON COLUMN public.tenant_member_restore.attempts IS '已领取执行次数，最多 3 次';
COMMENT ON COLUMN public.tenant_member_restore.lease_token IS '当前执行租约标识，每一批写回前核对，防止过期执行者继续改会员';
COMMENT ON COLUMN public.tenant_member_restore.lease_until IS '当前执行租约到期时间';
COMMENT ON COLUMN public.tenant_member_restore.next_attempt_at IS '下一次可领取时间';
COMMENT ON COLUMN public.tenant_member_restore.cursor_member_id IS '已处理完的最后一个会员编号：每批和这批的改动在同一事务里推进，重试从这里接着做，不会重复改';
COMMENT ON COLUMN public.tenant_member_restore.total_count IS '要处理的会员数（指定的会员数，或备份里的会员数）';
COMMENT ON COLUMN public.tenant_member_restore.processed_count IS '已处理的会员数';
COMMENT ON COLUMN public.tenant_member_restore.restored_count IS '至少改回了一列资料的会员数';
COMMENT ON COLUMN public.tenant_member_restore.skipped_count IS '跳过的项数：整个会员跳过算一项，会员的一列跳过算一项';
COMMENT ON COLUMN public.tenant_member_restore.skips IS '跳过明细（会员编号、列、原因编码），按处理顺序最多保留前 1000 条';
COMMENT ON COLUMN public.tenant_member_restore.error IS '任务失败的原因编码，按查看人的语言显示';
COMMENT ON COLUMN public.tenant_member_restore.created_by_name IS '发起人的账号名，写会员改动的操作日志用';
COMMENT ON TABLE public.tenant_restore IS '把备份恢复回它所属租户的后台任务：接口只登记任务并让租户进入维护状态，后台任务在一个事务里写回数据';
COMMENT ON COLUMN public.tenant_restore.backup_id IS '用的备份（tenant_backup_record.id，manual 或 archive）';
COMMENT ON COLUMN public.tenant_restore.status IS '状态: queued/running/success/failed';
COMMENT ON COLUMN public.tenant_restore.attempts IS '已领取执行次数，最多 3 次';
COMMENT ON COLUMN public.tenant_restore.lease_token IS '当前执行租约标识，写回事务提交前核对，租约被别的执行者接手时这次写回回滚';
COMMENT ON COLUMN public.tenant_restore.lease_until IS '当前执行租约到期时间，执行期间每 15 秒续约';
COMMENT ON COLUMN public.tenant_restore.next_attempt_at IS '下一次可领取时间';
COMMENT ON COLUMN public.tenant_restore.error IS '失败或等待重试的原因编码，按查看人的语言显示';
COMMENT ON COLUMN public.tenant_restore.text_params IS 'error 的参数';
COMMENT ON COLUMN public.tenant_restore.renamed_admins IS '恢复后账号名撞上、换了名字的管理员：[{id, from, to}]';
COMMENT ON COLUMN public.tenant_restore.created_by_name IS '发起人的账号名，写恢复完成的操作日志用';
COMMENT ON TABLE public.tenant_maintenance IS '租户维护状态：平台在租户列表手动设为维护，维护期间租户只能看、不能改；备份、归档、恢复、删除都要先设维护。一个租户最多一条，平台手动解除或随租户删除';
COMMENT ON COLUMN public.tenant_maintenance.started_at IS '进入维护的时间';
COMMENT ON COLUMN public.tenant_maintenance.started_by IS '设为维护的平台用户';
COMMENT ON COLUMN public.tenant_maintenance.started_by_name IS '设为维护的平台用户的账号名';
COMMENT ON TABLE public.platform_maintenance IS '平台整体维护：有这一行时平台租户以外的全部租户只能看、不能改，平台手动解除';
COMMENT ON COLUMN public.platform_maintenance.id IS '固定为 true，保证只有一行';
COMMENT ON COLUMN public.platform_maintenance.started_at IS '进入维护的时间';
COMMENT ON COLUMN public.platform_maintenance.started_by IS '设为维护的平台用户';
COMMENT ON COLUMN public.platform_maintenance.started_by_name IS '设为维护的平台用户的账号名';
COMMENT ON TABLE public.tenant_backup_record IS '租户备份记录表';
COMMENT ON COLUMN public.tenant_backup_record.attempts IS '已领取执行次数，恢复重试也计入';
COMMENT ON COLUMN public.tenant_backup_record.lease_token IS '当前执行租约标识，防止过期执行者覆盖结果';
COMMENT ON COLUMN public.tenant_backup_record.lease_until IS '当前执行租约到期时间';
COMMENT ON COLUMN public.tenant_backup_record.next_attempt_at IS '下一次可领取时间';
COMMENT ON COLUMN public.tenant_backup_record.started_at IS '最近一次执行开始时间';
COMMENT ON COLUMN public.tenant_backup_record.finished_at IS '最终完成时间';
COMMENT ON COLUMN public.tenant_backup_record.type IS '类型: manual 平台人工备份/archive 删除前归档/data_export 租户自助数据导出';
COMMENT ON COLUMN public.tenant_backup_record.status IS '状态: queued/running/success/failed/expired（expired 仅数据导出，文件已按保留期清理）';
COMMENT ON COLUMN public.tenant_backup_record.expires_at IS '数据导出文件和下载资格的到期时间；仅 data_export 有值';
COMMENT ON COLUMN public.tenant_backup_record.driver IS '备份文件存储驱动: local/s3/minio/oss/cos/us3，非 local 时与 storage_config_id 对应的存储配置一致';
COMMENT ON COLUMN public.tenant_backup_record.object_key IS '对象存储 Key，本地存储时为本地路径';
COMMENT ON COLUMN public.tenant_backup_record.storage_config_id IS '文件同步到的平台存储配置（sys_storage_config.id）；NULL 表示只存本地备份目录。创建时按系统配置的备份存放位置记下，之后的上传、下载和清理都用这一套';
COMMENT ON COLUMN public.tenant_backup_record.progress IS '人工备份、删除前归档的断点：做完的表和进行中的表写到哪一批（主键、行数、压缩片段的长度和校验状态），中断后接着做';
COMMENT ON COLUMN public.tenant_backup_record.language IS '发起数据导出的人的界面语言（zh-CN、en-US、zh-TW 等，见 i18n.Languages），导出包里的说明文件按这个语言生成；备份和归档用默认语言';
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
COMMENT ON COLUMN public.tenant_order.order_type IS '订单类型: platform平台建单 renewal租户续费申请';
COMMENT ON TABLE public.tenant_package IS '租户套餐表';
COMMENT ON TABLE public.agent_identity_locator IS '通用 Agent Bearer token 租户与运行环境定位索引，仅保存公开 token_id 与路由字段，不保存密钥';
COMMENT ON COLUMN public.tenant_package.max_users IS '最大用户数，0=不限';
COMMENT ON COLUMN public.tenant_package.max_storage IS '最大存储空间(MB)，0=不限';
COMMENT ON COLUMN public.tenant_package.menu_ids IS '可用菜单ID列表';
COMMENT ON COLUMN public.tenant_package.version IS '套餐版本号，菜单或配额变更时递增';
COMMENT ON COLUMN public.tenant_package.monthly_price_cents IS '套餐单月价格，单位分，0=免费或线下定价';
COMMENT ON COLUMN public.tenant_package.allow_custom_brand IS '是否允许租户自定义品牌（系统名称、Logo、主色等），关闭时使用平台品牌';
COMMENT ON TABLE public.tenant_payment IS '租户支付流水表';
COMMENT ON TABLE public.tenant_refund IS '租户退款记录表';
COMMENT ON COLUMN public.tenant_refund.status IS '退款状态: pending/processing/success/closed/abnormal';
COMMENT ON COLUMN public.tenant_refund.provider IS '退款申请时的支付渠道快照';
COMMENT ON COLUMN public.tenant_refund.provider_trade_no IS '原成功支付的渠道交易号快照';
COMMENT ON COLUMN public.tenant_refund.provider_refund_no IS '渠道退款单号';
COMMENT ON COLUMN public.tenant_refund.next_query_at IS '下一次允许查询渠道退款状态的时间';
COMMENT ON COLUMN public.tenant_refund.last_query_at IS '最近一次查询渠道退款状态的时间';
COMMENT ON COLUMN public.tenant_refund.last_error_code IS '最近查询错误分类，不保存渠道原始敏感响应';
COMMENT ON TABLE public.tenant_renewal_record IS '租户续费记录表';
COMMENT ON COLUMN public.tenant_renewal_record.source IS '来源：platform 平台续费、order 续费订单付款';
COMMENT ON COLUMN public.tenant_renewal_record.order_no IS '付款续费的订单号，平台续费为空';
COMMENT ON COLUMN public.tenant_renewal_record.old_expire_at IS '续费前到期时间';
COMMENT ON COLUMN public.tenant_renewal_record.new_expire_at IS '续费后到期时间';
COMMENT ON TABLE public.tenant_provision IS '创建中和创建失败的租户：新增租户的请求只写这一行，后台任务在一个事务里建好租户（租户行、分区、默认运行环境、管理员、员工、角色菜单）并删掉这一行';
COMMENT ON COLUMN public.tenant_provision.tenant_id IS '要建的租户号；创建中的先占住，新增租户时不能再用';
COMMENT ON COLUMN public.tenant_provision.domain IS '独立域名，空表示不绑定；创建中的先占住（不区分大小写）';
COMMENT ON COLUMN public.tenant_provision.status IS '建好后的租户状态: 1启用 2停用 3已过期（只读，宽限天数过后停用）';
COMMENT ON COLUMN public.tenant_provision.quota_overrides IS '新增时填的配额覆盖值：{"max_users": 50, "max_storage": 1024, "rate_limit_scale": 20}，只有填了的项；建好后写进 tenant 的 quota_* 列';
COMMENT ON COLUMN public.tenant_provision.reprovision IS '用数据已清除的租户的原租户号重新开通：建之前核对旧租户行是已清除的并删掉它，其余和新增一样从零建，不带旧数据';
COMMENT ON COLUMN public.tenant_provision.admin_user_id IS '要建的租户管理员的用户编号，新增时生成，重试也用它';
COMMENT ON COLUMN public.tenant_provision.admin_password_hash IS '管理员初始密码的 bcrypt 哈希；明文只在新增租户的响应里出现一次';
COMMENT ON COLUMN public.tenant_provision.admin_must_change_password IS '管理员首次登录是否必须改密码，按新增时的安全配置记下';
COMMENT ON COLUMN public.tenant_provision.created_by IS '新增租户的平台用户，建好后记为租户和内置数据的创建人';
COMMENT ON COLUMN public.tenant_provision.state IS '处理状态: pending 排队/等待重试，running 创建中，failed 创建失败（重试或取消）';
COMMENT ON COLUMN public.tenant_provision.attempts IS '已领取处理的次数；失败后重试清零';
COMMENT ON COLUMN public.tenant_provision.error IS '最近一次失败的原因编码，按查看人的语言显示；参数在 text_params';
COMMENT ON COLUMN public.tenant_provision.text_params IS 'error 的参数';
COMMENT ON COLUMN public.tenant_provision.lease_until IS '创建中的租约到期时间；处理的 Server 退出后，过期的行由别的 Server 重新领取';
COMMENT ON COLUMN public.tenant_provision.next_attempt_at IS '最早可以领取的时间；临时失败后按退避推后';
-- seed: public.tenant
INSERT INTO public.tenant (id, name, status, remark, created_at, updated_at, package_id, contact_name, contact_phone, contact_email, domain, expire_at, grace_days, created_by, updated_by, deleted_by, deleted_at, archive_status, archived_at, purge_after)
VALUES
  ('default', '默认租户', 1, NULL, NOW(), NOW(), NULL, NULL, NULL, NULL, NULL, NULL, 7, NULL, NULL, NULL, NULL, 'active', NULL, NULL);

COMMIT;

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

-- 平台维护的附件存储配置；附件记录上传时使用的配置，下载、删除按该配置执行。
CREATE TABLE public.sys_storage_config (
id bigint PRIMARY KEY,
name varchar(64) NOT NULL,
driver varchar(16) NOT NULL CHECK(driver IN ('local','s3','minio','oss','cos','us3')),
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
COMMENT ON COLUMN public.sys_storage_config.driver IS 'local 本地目录；s3、minio、cos（腾讯云 COS）、us3（UCloud US3）走 S3 协议，oss（阿里云 OSS）走 OSS 协议';
COMMENT ON COLUMN public.sys_storage_config.access_key IS 'AccessKey ID；S3 / MinIO 为空时使用环境变量或云上角色凭据，OSS、COS、US3 必填';
COMMENT ON COLUMN public.sys_storage_config.secret_cipher IS '加密后的 SecretKey，接口不回传';
COMMENT ON COLUMN public.sys_storage_config.in_use IS '已有附件使用该配置，之后只能停用';
INSERT INTO public.sys_storage_config (id, name, driver, local_path, is_default, status, remark)
VALUES (1, '本地存储', 'local', 'default', true, 1, '平台内置的本地存储，文件在数据目录的 upload/default/ 下');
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
text_params jsonb NOT NULL DEFAULT '{}'::jsonb,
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
COMMENT ON COLUMN public.sys_storage_migration.text_params IS 'last_error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染';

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
