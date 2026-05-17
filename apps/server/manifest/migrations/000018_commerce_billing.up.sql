ALTER TABLE public.tenant_package ADD COLUMN IF NOT EXISTS monthly_price_cents BIGINT NOT NULL DEFAULT 0;
COMMENT ON COLUMN public.tenant_package.monthly_price_cents IS '套餐单月价格，单位分，0=免费或线下定价';

CREATE TABLE IF NOT EXISTS public.tenant_subscription (
    id          VARCHAR(32) PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL,
    package_id  VARCHAR(32) NOT NULL,
    status      VARCHAR(16) NOT NULL DEFAULT 'active',
    start_at    TIMESTAMPTZ,
    expire_at   TIMESTAMPTZ,
    auto_renew  BOOLEAN NOT NULL DEFAULT FALSE,
    remark      TEXT NOT NULL DEFAULT '',
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_subscription_active
    ON public.tenant_subscription (tenant_id)
 WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_tenant_subscription_package ON public.tenant_subscription (package_id);
CREATE INDEX IF NOT EXISTS idx_tenant_subscription_expire ON public.tenant_subscription (expire_at);

CREATE TABLE IF NOT EXISTS public.tenant_order (
    id            VARCHAR(32) PRIMARY KEY,
    order_no      VARCHAR(64) NOT NULL UNIQUE,
    tenant_id     VARCHAR(32) NOT NULL,
    package_id    VARCHAR(32) NOT NULL,
    subject       VARCHAR(200) NOT NULL DEFAULT '',
    amount_cents  BIGINT NOT NULL DEFAULT 0,
    currency      VARCHAR(8) NOT NULL DEFAULT 'CNY',
    months        INT NOT NULL DEFAULT 1,
    status        SMALLINT NOT NULL DEFAULT 1,
    pay_method    VARCHAR(32) NOT NULL DEFAULT '',
    paid_at       TIMESTAMPTZ,
    remark        TEXT NOT NULL DEFAULT '',
    created_by    BIGINT,
    updated_by    BIGINT,
    deleted_by    BIGINT,
    created_at    TIMESTAMPTZ DEFAULT NOW(),
    updated_at    TIMESTAMPTZ DEFAULT NOW(),
    deleted_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_tenant_order_tenant ON public.tenant_order (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_order_package ON public.tenant_order (package_id);
CREATE INDEX IF NOT EXISTS idx_tenant_order_status ON public.tenant_order (status);

CREATE TABLE IF NOT EXISTS public.tenant_payment (
    id                VARCHAR(32) PRIMARY KEY,
    tenant_id         VARCHAR(32) NOT NULL,
    order_id          VARCHAR(32) NOT NULL,
    provider          VARCHAR(32) NOT NULL,
    provider_trade_no VARCHAR(128) NOT NULL,
    callback_id       VARCHAR(192) NOT NULL UNIQUE,
    amount_cents      BIGINT NOT NULL DEFAULT 0,
    status            VARCHAR(16) NOT NULL DEFAULT 'success',
    raw_payload       JSONB NOT NULL DEFAULT '{}',
    paid_at           TIMESTAMPTZ,
    created_at        TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tenant_payment_tenant ON public.tenant_payment (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_payment_order ON public.tenant_payment (order_id);

CREATE TABLE IF NOT EXISTS public.tenant_invoice (
    id           VARCHAR(32) PRIMARY KEY,
    tenant_id    VARCHAR(32) NOT NULL,
    order_id     VARCHAR(32) NOT NULL,
    title        VARCHAR(200) NOT NULL,
    tax_no       VARCHAR(64) NOT NULL DEFAULT '',
    amount_cents BIGINT NOT NULL DEFAULT 0,
    status       VARCHAR(16) NOT NULL DEFAULT 'applied',
    remark       TEXT NOT NULL DEFAULT '',
    created_by   BIGINT,
    updated_by   BIGINT,
    deleted_by   BIGINT,
    created_at   TIMESTAMPTZ DEFAULT NOW(),
    updated_at   TIMESTAMPTZ DEFAULT NOW(),
    deleted_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_tenant_invoice_tenant ON public.tenant_invoice (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_invoice_order ON public.tenant_invoice (order_id);

CREATE TABLE IF NOT EXISTS public.tenant_contract (
    id             VARCHAR(32) PRIMARY KEY,
    tenant_id      VARCHAR(32) NOT NULL,
    order_id       VARCHAR(32) NOT NULL,
    name           VARCHAR(200) NOT NULL,
    attachment_id  BIGINT NOT NULL DEFAULT 0,
    attachment_url VARCHAR(512) NOT NULL DEFAULT '',
    status         VARCHAR(16) NOT NULL DEFAULT 'draft',
    remark         TEXT NOT NULL DEFAULT '',
    created_by     BIGINT,
    updated_by     BIGINT,
    deleted_by     BIGINT,
    created_at     TIMESTAMPTZ DEFAULT NOW(),
    updated_at     TIMESTAMPTZ DEFAULT NOW(),
    deleted_at     TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_tenant_contract_tenant ON public.tenant_contract (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_contract_order ON public.tenant_contract (order_id);

COMMENT ON TABLE public.tenant_subscription IS '租户订阅表';
COMMENT ON TABLE public.tenant_order IS '租户订单表';
COMMENT ON TABLE public.tenant_payment IS '租户支付流水表';
COMMENT ON TABLE public.tenant_invoice IS '租户发票表';
COMMENT ON TABLE public.tenant_contract IS '租户合同表';
COMMENT ON COLUMN public.tenant_order.status IS '状态: 1待支付 2已支付 3已关闭';

SELECT set_config('app.tenant_id', 'default', true);

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES (405, 'default', 400, 2, '0/400/', 'TenantCommerce', '订阅订单', '/tenant/commerce', '#/views/tenant/commerce/index.vue', 'lucide:credit-card', 2, 1, 5)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (4051, 'default', 405, 3, '0/400/405/', 'TenantCommerceList', '查看商业化数据', '', '', '', 3, 'tenant:commerce:list', 1, 1),
  (4052, 'default', 405, 3, '0/400/405/', 'TenantCommerceOrder', '创建订单', '', '', '', 3, 'tenant:commerce:order', 1, 2),
  (4053, 'default', 405, 3, '0/400/405/', 'TenantCommercePay', '确认支付', '', '', '', 3, 'tenant:commerce:pay', 1, 3),
  (4054, 'default', 405, 3, '0/400/405/', 'TenantCommerceInvoice', '发票管理', '', '', '', 3, 'tenant:commerce:invoice', 1, 4),
  (4055, 'default', 405, 3, '0/400/405/', 'TenantCommerceContract', '合同管理', '', '', '', 3, 'tenant:commerce:contract', 1, 5)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (10500, 'default', 1, 405, NOW()),
  (10501, 'default', 1, 4051, NOW()),
  (10502, 'default', 1, 4052, NOW()),
  (10503, 'default', 1, 4053, NOW()),
  (10504, 'default', 1, 4054, NOW()),
  (10505, 'default', 1, 4055, NOW())
ON CONFLICT DO NOTHING;
