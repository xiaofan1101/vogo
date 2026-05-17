ALTER TABLE public.tenant_contract
  DROP COLUMN IF EXISTS archived_at,
  DROP COLUMN IF EXISTS reviewed_at,
  DROP COLUMN IF EXISTS reviewed_by;

ALTER TABLE public.tenant_invoice
  DROP COLUMN IF EXISTS issued_at,
  DROP COLUMN IF EXISTS invoice_no;
