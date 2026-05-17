CREATE TABLE IF NOT EXISTS public.tenant_refund (
    id           VARCHAR(32) PRIMARY KEY,
    tenant_id    VARCHAR(32) NOT NULL,
    order_id     VARCHAR(32) NOT NULL,
    amount_cents BIGINT NOT NULL DEFAULT 0,
    status       VARCHAR(16) NOT NULL DEFAULT 'success',
    reason       TEXT NOT NULL DEFAULT '',
    refunded_at  TIMESTAMPTZ,
    created_by   BIGINT,
    created_at   TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tenant_refund_tenant ON public.tenant_refund (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_refund_order ON public.tenant_refund (order_id);

CREATE TABLE IF NOT EXISTS public.tenant_payment_reconcile (
    id                VARCHAR(32) PRIMARY KEY,
    tenant_id          VARCHAR(32) NOT NULL,
    payment_id         VARCHAR(32) NOT NULL,
    order_id           VARCHAR(32) NOT NULL,
    provider           VARCHAR(32) NOT NULL DEFAULT '',
    provider_trade_no  VARCHAR(128) NOT NULL DEFAULT '',
    status             VARCHAR(16) NOT NULL DEFAULT 'matched',
    diff_cents         BIGINT NOT NULL DEFAULT 0,
    checked_at         TIMESTAMPTZ DEFAULT NOW(),
    created_at         TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tenant_payment_reconcile_tenant ON public.tenant_payment_reconcile (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_payment_reconcile_payment ON public.tenant_payment_reconcile (payment_id);

COMMENT ON TABLE public.tenant_refund IS '租户退款记录表';
COMMENT ON TABLE public.tenant_payment_reconcile IS '租户支付对账记录表';
