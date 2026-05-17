ALTER TABLE public.tenant_invoice
  ADD COLUMN IF NOT EXISTS attachment_id BIGINT NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS file_url VARCHAR(512) NOT NULL DEFAULT '';

COMMENT ON COLUMN public.tenant_invoice.attachment_id IS '电子发票附件ID';
COMMENT ON COLUMN public.tenant_invoice.file_url IS '电子发票文件地址';
