SELECT set_config('app.tenant_id', 'default', true);

DELETE FROM shared.admin_role_menu WHERE menu_id IN (405, 4051, 4052, 4053, 4054, 4055);
DELETE FROM shared.admin_menu WHERE id IN (405, 4051, 4052, 4053, 4054, 4055);

DROP TABLE IF EXISTS public.tenant_contract;
DROP TABLE IF EXISTS public.tenant_invoice;
DROP TABLE IF EXISTS public.tenant_payment;
DROP TABLE IF EXISTS public.tenant_order;
DROP TABLE IF EXISTS public.tenant_subscription;

ALTER TABLE public.tenant_package DROP COLUMN IF EXISTS monthly_price_cents;
