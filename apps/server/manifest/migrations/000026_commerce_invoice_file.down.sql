ALTER TABLE public.tenant_invoice
  DROP COLUMN IF EXISTS file_url,
  DROP COLUMN IF EXISTS attachment_id;
