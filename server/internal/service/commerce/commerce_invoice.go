package commerce

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
	"vogo/utility/weburl"
)

// orderValidInvoiceCentsTx 返回订单上有效发票（已申请、已开具）的金额之和。调用方要先锁住订单行，让退款与开票串行。
func orderValidInvoiceCentsTx(ctx context.Context, tx gdb.TX, tenantId, orderId string) (int64, error) {
	value, err := onlyValidInvoices(pgmodel.PublicTX(ctx, tx, dao.TenantInvoice)).Where(do.TenantInvoice{TenantId: tenantId, OrderId: orderId}).
		Fields("COALESCE(SUM(amount_cents),0)").Value()
	return value.Int64(), err
}

// onlyValidInvoices 只留有效发票：已申请、已开具。
func onlyValidInvoices(query *gdb.Model) *gdb.Model {
	return query.WhereIn("status", []string{commerceInvoiceStatusApplied, commerceInvoiceStatusIssued}).WhereNull("deleted_at")
}

func normalizeCommerceInvoiceStatus(status string) (string, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case commerceInvoiceStatusApplied,
		commerceInvoiceStatusIssued,
		commerceInvoiceStatusRejected,
		commerceInvoiceStatusVoided:
		return status, nil
	default:
		return "", inputerror.New(consts.CodeParamInvalid, "commerce.invoice_status_invalid")
	}
}

// canTransitCommerceInvoiceStatus 只允许向前流转；同状态重入也不允许，否则已开发票的号码、附件会被重新提交的值改写。
func canTransitCommerceInvoiceStatus(from, to string) bool {
	switch from {
	case commerceInvoiceStatusApplied:
		return to == commerceInvoiceStatusIssued || to == commerceInvoiceStatusRejected
	case commerceInvoiceStatusIssued:
		return to == commerceInvoiceStatusVoided
	default:
		return false
	}
}

func normalizeCommerceInvoiceFile(attachmentIDValue string, fileURL string) (int64, string, error) {
	attachmentId, err := normalizeCommerceAttachmentID(attachmentIDValue, i18n.M("commerce.invoice_attachment_id"))
	if err != nil {
		return 0, "", err
	}
	fileURL = strings.TrimSpace(fileURL)
	if len(fileURL) > 512 {
		return 0, "", inputerror.New(consts.CodeParamInvalid, "commerce.invoice_file_url_too_long")
	}
	if err = weburl.Validate(fileURL, "commerce.invoice_file_url_invalid"); err != nil {
		return 0, "", err
	}
	return attachmentId, fileURL, nil
}

func (s *Service) InvoiceList(ctx context.Context, req *model.CommerceInvoiceListInput) (*model.CommerceInvoiceListOutput, error) {
	query := pgmodel.Public(ctx, dao.TenantInvoice).As("i").WhereNull("i.deleted_at")
	if req.TenantId != "" {
		query = query.Where("i.tenant_id", req.TenantId)
	}
	if req.Status != "" {
		query = query.Where("i.status", req.Status)
	}
	total, err := query.Count()
	if err != nil {
		return nil, err
	}
	order := listfilter.Order(ctx, "tenantInvoice", "i.", "i.created_at DESC, i.id DESC")
	var items []model.CommerceInvoiceItem
	if err = pgmodel.OrderedPage(query, "i.id", order, req.Page, req.PageSize).
		LeftJoin("public.tenant", "t", "t.id = i.tenant_id").
		LeftJoin("public.tenant_order", "o", "o.id = i.order_id").
		Fields(`i.id, i.tenant_id, COALESCE(t.name, '') AS tenant_name, i.order_id,
			COALESCE(o.order_no, '') AS order_no, i.title, i.tax_no, i.invoice_no,
			i.amount_cents, i.status, i.remark,
			COALESCE(i.attachment_id, 0) AS attachment_id, COALESCE(i.file_url, '') AS file_url,
			COALESCE(to_char(i.issued_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS issued_at,
			COALESCE(to_char(i.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at`).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CommerceInvoiceItem{}
	}
	return &model.CommerceInvoiceListOutput{Items: items, Total: total}, nil
}

func (s *Service) InvoiceApply(ctx context.Context, req *model.CommerceInvoiceApplyInput) (*model.CommerceInvoiceApplyOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("%d", snowflake.GenID())
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var order struct {
			Id          string `json:"id"`
			TenantId    string `json:"tenant_id"`
			AmountCents int64  `json:"amount_cents"`
			Status      int    `json:"status"`
		}
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantOrder).
			Fields("id, tenant_id, amount_cents, status").
			Where(do.TenantOrder{Id: req.OrderId}).
			WhereNull("deleted_at").LockUpdate().Scan(&order); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if order.Id == "" || order.Status != commerceOrderStatusPaid {
			return inputerror.New(consts.CodeParamInvalid, "commerce.invoice_requires_paid_order")
		}
		// 订单行锁与退款创建串行：可开票金额 = 订单金额 - 有效发票（已申请、已开具） - 已退款和退款中的金额。
		invoiced, err := orderValidInvoiceCentsTx(ctx, tx, order.TenantId, order.Id)
		if err != nil {
			return err
		}
		refunded, err := orderReservedRefundCentsTx(ctx, tx, order.TenantId, order.Id)
		if err != nil {
			return err
		}
		available := order.AmountCents - invoiced - refunded
		if available <= 0 {
			return inputerror.New(consts.CodeParamInvalid, "commerce.invoice_amount_exhausted")
		}
		_, err = pgmodel.PublicTX(ctx, tx, dao.TenantInvoice).Data(do.TenantInvoice{
			Id: id, TenantId: order.TenantId, OrderId: order.Id, Title: req.Title,
			TaxNo: req.TaxNo, AmountCents: available, Status: commerceInvoiceStatusApplied,
			Remark: req.Remark, CreatedBy: bizctx.UserID(ctx),
		}).Insert()
		return err
	})
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "commerce_invoice", "apply", id, nil, req)
	return &model.CommerceInvoiceApplyOutput{Id: id}, nil
}

func (s *Service) InvoiceStatus(ctx context.Context, req *model.CommerceInvoiceStatusInput) (*model.CommerceInvoiceStatusOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	status, err := normalizeCommerceInvoiceStatus(req.Status)
	if err != nil {
		return nil, err
	}
	invoiceNo := strings.TrimSpace(req.InvoiceNo)
	if status == commerceInvoiceStatusIssued && invoiceNo == "" {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.invoice_no_required")
	}
	attachmentId, fileURL, err := normalizeCommerceInvoiceFile(req.AttachmentId, req.FileUrl)
	if err != nil {
		return nil, err
	}

	var result model.CommerceInvoiceStatusOutput
	// 状态流转依赖 FOR UPDATE 与条件 CASE 更新，保留参数化 Raw SQL 以确保并发状态机原子性。
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var invoice struct {
			Id       string `json:"id"`
			TenantId string `json:"tenant_id"`
			Status   string `json:"status"`
		}
		if err := tx.Ctx(ctx).Raw(`
				SELECT id, tenant_id, status
				  FROM public.tenant_invoice
			 WHERE id = $1 AND deleted_at IS NULL
			 FOR UPDATE
		`, req.Id).Scan(&invoice); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if invoice.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.invoice_not_found")
		}
		if !canTransitCommerceInvoiceStatus(invoice.Status, status) {
			return inputerror.New(consts.CodeParamInvalid, "commerce.invoice_transition_invalid")
		}

		now := time.Now().UTC()
		updateResult, err := tx.ExecContext(ctx, `
				UPDATE public.tenant_invoice
			   SET status = $1::text,
			       invoice_no = CASE WHEN $1::text = 'issued' THEN $2 ELSE invoice_no END,
			       issued_at = CASE WHEN $1::text = 'issued' THEN $3 ELSE issued_at END,
			       remark = $4,
			       updated_by = $5,
			       updated_at = $3,
			       attachment_id = CASE WHEN $1::text = 'issued' THEN $7 ELSE attachment_id END,
			       file_url = CASE WHEN $1::text = 'issued' THEN $8 ELSE file_url END
				 WHERE id = $6 AND tenant_id = $9 AND deleted_at IS NULL
			`, status, invoiceNo, now, req.Remark, bizctx.UserID(ctx), invoice.Id, attachmentId, fileURL, invoice.TenantId)
		if err != nil {
			return err
		}
		if err = requireSingleCommerceRow(updateResult, "发票状态已变化，请重新查询"); err != nil {
			return err
		}
		result.Id = invoice.Id
		result.Status = status
		return nil
	})
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "commerce_invoice", "status", req.Id, nil, req)
	return &result, nil
}
