package commerce

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemconfig "vogo/internal/service/system/config"
	tenantrenewal "vogo/internal/service/tenant/renewal"
	"vogo/utility/snowflake"
	"vogo/utility/weburl"
)

const (
	commerceOrderStatusPending = consts.TenantOrderStatusPending
	commerceOrderStatusPaid    = consts.TenantOrderStatusPaid
	commerceOrderStatusClosed  = consts.TenantOrderStatusClosed

	commerceInvoiceStatusApplied  = "applied"
	commerceInvoiceStatusIssued   = "issued"
	commerceInvoiceStatusRejected = "rejected"
	commerceInvoiceStatusVoided   = "voided"

	commerceContractStatusDraft     = "draft"
	commerceContractStatusReviewing = "reviewing"
	commerceContractStatusApproved  = "approved"
	commerceContractStatusRejected  = "rejected"
	commerceContractStatusSigned    = "signed"
	commerceContractStatusArchived  = "archived"
)

type sCommerce struct{}

type paymentCallbackSignPayload struct {
	Provider        string
	OrderId         string
	ProviderTradeNo string
	AmountCents     int64
	Timestamp       string
	Nonce           string
}

var (
	commerceService        = &sCommerce{}
	orderNoTenantSanitizer = regexp.MustCompile(`[^A-Za-z0-9]+`)
	refundRequestIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,32}$`)
)

func Commerce() *sCommerce {
	return commerceService
}

func requireSingleCommerceRow(result sql.Result, message string) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return gerror.New(message)
	}
	return nil
}

func buildCommerceOrderNo(tenantId string, now time.Time, seq int64) string {
	tenantPart := strings.ToUpper(orderNoTenantSanitizer.ReplaceAllString(tenantId, ""))
	if tenantPart == "" {
		tenantPart = "TENANT"
	}
	return fmt.Sprintf("ORD%s%s%d", now.UTC().Format("20060102150405"), tenantPart, seq)
}

func NormalizePaymentCallbackKey(provider, providerTradeNo string) (string, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	providerTradeNo = strings.TrimSpace(providerTradeNo)
	if provider == "" {
		return "", inputerror.New(consts.CodeParamMissing, "commerce.provider_required")
	}
	if providerTradeNo == "" {
		return "", inputerror.New(consts.CodeParamMissing, "commerce.provider_trade_no_required")
	}
	return provider + ":" + providerTradeNo, nil
}

func calculateOrderAmountCents(unitAmountCents int64, months int) (int64, error) {
	if unitAmountCents < 0 {
		return 0, inputerror.New(consts.CodeParamInvalid, "commerce.unit_amount_negative")
	}
	if months <= 0 {
		return 0, inputerror.New(consts.CodeParamInvalid, "commerce.months_not_positive")
	}
	return unitAmountCents * int64(months), nil
}

func normalizeCommerceCurrency(currency string) string {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		return "CNY"
	}
	return currency
}

// normalizeCommerceSubject 返回订单标题：没填时按建单人的请求语言生成默认标题。写进去之后是可以修改的数据，读出不再翻译。
func normalizeCommerceSubject(ctx context.Context, subject, tenantName, packageName string, months int) string {
	subject = strings.TrimSpace(subject)
	if subject != "" {
		return subject
	}
	return i18n.T(ctx, "commerce.order_subject_default", i18n.Params{"tenantName": tenantName, "packageName": packageName, "months": months})
}

// orderPaidRenewalRemark 是订单支付后写进续费记录的备注，写入后是数据。后台登记收款按登记人的请求语言写；
// 支付回调来自支付平台，没有查看人的语言，用默认语言。
func orderPaidRenewalRemark(ctx context.Context, orderNo string, manual bool) string {
	lang := i18n.Default
	if manual {
		lang = i18n.FromContext(ctx)
	}
	return i18n.Text(lang, "commerce.renewal_remark_order_paid", i18n.Params{"orderNo": orderNo})
}

func paymentCallbackCanonicalString(payload paymentCallbackSignPayload) string {
	return fmt.Sprintf(
		"amountCents=%d&nonce=%s&orderId=%s&provider=%s&providerTradeNo=%s&timestamp=%s",
		payload.AmountCents,
		payload.Nonce,
		payload.OrderId,
		strings.ToLower(strings.TrimSpace(payload.Provider)),
		payload.ProviderTradeNo,
		payload.Timestamp,
	)
}

func signPaymentCallback(secret string, payload paymentCallbackSignPayload) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(paymentCallbackCanonicalString(payload)))
	return hex.EncodeToString(mac.Sum(nil))
}

func verifyPaymentCallbackSignature(secret string, payload paymentCallbackSignPayload, signature string) bool {
	secret = strings.TrimSpace(secret)
	signature = strings.TrimSpace(signature)
	if secret == "" || signature == "" {
		return false
	}
	expected := signPaymentCallback(secret, payload)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(signature)) == 1
}

func validateRefundAmountCents(amount, paidAmount, refundedAmount int64) error {
	if amount <= 0 {
		return inputerror.New(consts.CodeParamInvalid, "commerce.refund_amount_not_positive")
	}
	if amount > paidAmount-refundedAmount {
		return inputerror.New(consts.CodeParamInvalid, "commerce.refund_amount_exceeds_refundable")
	}
	return nil
}

// commerceReservingRefundStatuses 是占用订单金额的退款状态：退款中、已退款和结果异常待核对的都算。
var commerceReservingRefundStatuses = []string{commerceRefundPending, commerceRefundProcessing, commerceRefundSuccess, commerceRefundAbnormal}

// orderReservedRefundCentsTx 返回订单上占用金额的退款之和。调用方要先锁住订单行，让退款与开票串行。
func orderReservedRefundCentsTx(ctx context.Context, tx gdb.TX, tenantId, orderId string) (int64, error) {
	value, err := pgmodel.PublicTX(ctx, tx, dao.TenantRefund).Where(do.TenantRefund{TenantId: tenantId, OrderId: orderId}).
		WhereIn("status", commerceReservingRefundStatuses).Fields("COALESCE(SUM(amount_cents),0)").Value()
	return value.Int64(), err
}

// orderValidInvoiceCentsTx 返回订单上有效发票（已申请、已开具）的金额之和。调用方要先锁住订单行，让退款与开票串行。
func orderValidInvoiceCentsTx(ctx context.Context, tx gdb.TX, tenantId, orderId string) (int64, error) {
	value, err := pgmodel.PublicTX(ctx, tx, dao.TenantInvoice).Where(do.TenantInvoice{TenantId: tenantId, OrderId: orderId}).
		WhereIn("status", []string{commerceInvoiceStatusApplied, commerceInvoiceStatusIssued}).WhereNull("deleted_at").
		Fields("COALESCE(SUM(amount_cents),0)").Value()
	return value.Int64(), err
}

func validateRefundRequestID(requestID string) error {
	if !refundRequestIDPattern.MatchString(strings.TrimSpace(requestID)) {
		return inputerror.New(consts.CodeParamInvalid, "commerce.refund_request_id_invalid")
	}
	return nil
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

// normalizeCommerceAttachmentID 解析附件 ID；field 是报错里的字段名称（编码），按请求语言翻译。
func normalizeCommerceAttachmentID(value string, field i18n.Message) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	attachmentId, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, inputerror.Invalid("commerce.attachment_field_invalid", i18n.Params{"field": field})
	}
	if attachmentId < 0 {
		return 0, inputerror.Invalid("commerce.attachment_field_negative", i18n.Params{"field": field})
	}
	return attachmentId, nil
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

func normalizeCommerceContractStatus(status string) (string, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case commerceContractStatusDraft,
		commerceContractStatusReviewing,
		commerceContractStatusApproved,
		commerceContractStatusRejected,
		commerceContractStatusSigned,
		commerceContractStatusArchived:
		return status, nil
	default:
		return "", inputerror.New(consts.CodeParamInvalid, "commerce.contract_status_invalid")
	}
}

func canTransitCommerceContractStatus(from, to string) bool {
	if from == to {
		return true
	}
	switch from {
	case commerceContractStatusDraft, commerceContractStatusRejected:
		return to == commerceContractStatusReviewing
	case commerceContractStatusReviewing:
		return to == commerceContractStatusApproved || to == commerceContractStatusRejected
	case commerceContractStatusApproved:
		return to == commerceContractStatusSigned || to == commerceContractStatusArchived
	case commerceContractStatusSigned:
		return to == commerceContractStatusArchived
	default:
		return false
	}
}

func (s *sCommerce) OrderList(ctx context.Context, req *model.CommerceOrderListInput) (*model.CommerceOrderListOutput, error) {
	// 软删除条件在这里显式带上表别名；关联的租户表、套餐表也有 deleted_at，ORM 自动追加的不带别名条件会引起列名歧义。
	query := pgmodel.Public(ctx, dao.TenantOrder).As("o").Unscoped().WhereNull("o.deleted_at")
	if req.TenantId != "" {
		query = query.Where("o.tenant_id", req.TenantId)
	}
	if req.Status > 0 {
		query = query.Where("o.status", req.Status)
	}
	if req.OrderNo != "" {
		query = query.Where(fieldpolicy.KeywordSQL(ctx, "o.order_no ILIKE ?"), pgmodel.LikeContains(req.OrderNo))
	}
	total, err := query.Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.CommerceOrderItem
	if err = query.
		LeftJoin("public.tenant", "t", "t.id = o.tenant_id").
		LeftJoin("public.tenant_package", "tp", "tp.id = o.package_id").
		Fields(`o.id, o.order_no, o.tenant_id, COALESCE(t.name, '') AS tenant_name,
			o.package_id, COALESCE(tp.name, '') AS package_name, o.subject,
			o.amount_cents, o.currency, o.months, o.status, o.pay_method, o.order_type,
			COALESCE(to_char(o.paid_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS paid_at,
			COALESCE(to_char(o.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at`).
		OrderDesc("o.created_at").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CommerceOrderItem{}
	}
	return &model.CommerceOrderListOutput{Items: items, Total: total}, nil
}

func (s *sCommerce) OrderCreate(ctx context.Context, req *model.CommerceOrderCreateInput) (*model.CommerceOrderCreateOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	if err := tenantvalidation.RejectPlatformTenant(req.TenantId, "tenant.platform_tenant_cannot_order"); err != nil {
		return nil, err
	}
	var tenant struct {
		Id   string `json:"id"`
		Name string `json:"name"`
	}
	if err := pgmodel.Public(ctx, dao.Tenant).
		Fields("id, name").
		Where(do.Tenant{Id: req.TenantId}).
		WhereNull("deleted_at").
		Scan(&tenant); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if tenant.Id == "" {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.tenant_or_package_not_found")
	}

	now := time.Now().UTC()
	id := fmt.Sprintf("%d", snowflake.GenID())
	orderNo := buildCommerceOrderNo(req.TenantId, now, snowflake.GenID()%1000000)
	var amount int64
	// 套餐行加共享锁直到订单写入提交：删除套餐先加排他锁再检查待支付订单，不会在检查之后又冒出指向它的订单。
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		// 租户行加共享锁：删除租户先锁租户行再检查待支付订单，不会在检查之后又冒出这个租户的订单。
		lockedTenant, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id").Where(do.Tenant{Id: req.TenantId}).WhereNull("deleted_at").LockShared().Value()
		if err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if lockedTenant.IsEmpty() {
			return inputerror.New(consts.CodeParamInvalid, "commerce.tenant_or_package_not_found")
		}
		var tenantPackage struct {
			Id                string `json:"id"`
			Name              string `json:"name"`
			MonthlyPriceCents int64  `json:"monthly_price_cents"`
		}
		if err := tx.Ctx(ctx).Raw(`SELECT id, name, COALESCE(monthly_price_cents, 0) AS monthly_price_cents
			FROM public.tenant_package WHERE id=$1 AND deleted_at IS NULL FOR SHARE`, req.PackageId).Scan(&tenantPackage); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if tenantPackage.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.tenant_or_package_not_found")
		}
		unitAmount := req.UnitAmountCents
		if unitAmount == 0 {
			unitAmount = tenantPackage.MonthlyPriceCents
		}
		if amount, err = calculateOrderAmountCents(unitAmount, req.Months); err != nil {
			return err
		}
		subject := normalizeCommerceSubject(ctx, req.Subject, tenant.Name, tenantPackage.Name, req.Months)
		_, err = pgmodel.PublicTX(ctx, tx, dao.TenantOrder).Data(do.TenantOrder{
			Id: id, OrderNo: orderNo, TenantId: req.TenantId, PackageId: req.PackageId,
			Subject: subject, AmountCents: amount, Currency: normalizeCommerceCurrency(req.Currency),
			Months: req.Months, Status: commerceOrderStatusPending, OrderType: consts.TenantOrderTypePlatform, CreatedBy: bizctx.UserID(ctx),
		}).Insert()
		return err
	})
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "commerce_order", "create", id, nil, req)
	return &model.CommerceOrderCreateOutput{Id: id, OrderNo: orderNo, AmountCents: amount}, nil
}

// OrderPay 后台确认订单收款：核实款项到账后登记收款凭证，订单按已支付开通。不向任何第三方发起请求。
func (s *sCommerce) OrderPay(ctx context.Context, req *model.CommerceOrderPayInput) (*model.CommerceOrderPayOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	voucherNo, remark, err := normalizeManualPaymentVoucher(req.VoucherNo, req.Remark)
	if err != nil {
		return nil, err
	}
	providerCfg, err := paymentProviderConfigFromCtx(ctx, req.Provider)
	if err != nil {
		return nil, err
	}
	if !providerCfg.Enabled {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.provider_disabled")
	}
	if !providerCfg.ManualConfirm {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.provider_manual_confirm_not_allowed")
	}
	manual := &manualPaymentConfirmation{Remark: remark, ConfirmedBy: bizctx.UserID(ctx), ConfirmedByName: bizctx.Username(ctx)}
	result, err := s.completeOrderPayment(ctx, req.OrderId, providerCfg.Code, voucherNo, manual)
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "commerce_order", "pay", req.OrderId, nil, map[string]interface{}{
		"provider":  providerCfg.Code,
		"voucherNo": voucherNo,
		"remark":    remark,
	})
	return result, nil
}

// completeOrderPayment 记录一笔到账并开通订单。manual 非空表示后台登记收款凭证的手工确认：
// 已支付订单不再重复登记，同一渠道的凭证号已登记过时拒绝；渠道回调传 nil，重复到达的回调按幂等成功返回。
func (s *sCommerce) completeOrderPayment(ctx context.Context, orderId, provider, providerTradeNo string, manual *manualPaymentConfirmation) (*model.CommerceOrderPayOutput, error) {
	callbackKey, err := NormalizePaymentCallbackKey(provider, providerTradeNo)
	if err != nil {
		return nil, err
	}
	var result model.CommerceOrderPayOutput
	paidTenantId := ""
	// 订单支付包含行锁、幂等 ON CONFLICT 以及多表原子更新，ORM 无法清晰表达该事务语义，保留参数化 Raw SQL。
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var order struct {
			Id          string `json:"id"`
			OrderNo     string `json:"order_no"`
			TenantId    string `json:"tenant_id"`
			PackageId   string `json:"package_id"`
			AmountCents int64  `json:"amount_cents"`
			Months      int    `json:"months"`
			Status      int    `json:"status"`
		}
		if err := tx.Ctx(ctx).Raw(`
			SELECT id, order_no, tenant_id, package_id, amount_cents, months, status
			  FROM public.tenant_order
			 WHERE id = $1 AND deleted_at IS NULL
			 FOR UPDATE
		`, orderId).Scan(&order); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if order.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.order_not_found")
		}
		result.OrderId = order.Id
		result.Status = order.Status
		if order.Status == commerceOrderStatusPaid {
			if manual != nil {
				return commerceInputError("commerce.order_already_paid")
			}
			result.Status = commerceOrderStatusPaid
			return nil
		}
		// 平台租户没有套餐和到期时间；订单的套餐必须仍然存在（删除套餐时会检查待支付订单），否则付款后租户配额无法计算。
		if err := tenantvalidation.RejectPlatformTenant(order.TenantId, "tenant.platform_tenant_cannot_activate_package"); err != nil {
			return err
		}
		// 套餐行加共享锁：删除套餐会等这笔付款提交，且待支付订单存在时删除会被拒绝，正常情况下这里总能找到套餐。
		lockedPackage, err := tx.Ctx(ctx).Raw("SELECT id FROM public.tenant_package WHERE id=$1 AND deleted_at IS NULL FOR SHARE", order.PackageId).Value()
		if err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if lockedPackage.IsEmpty() {
			return inputerror.New(consts.CodeParamInvalid, "commerce.order_package_not_found")
		}

		now := time.Now().UTC()
		rawPayload, err := orderPaymentRawPayload(provider, providerTradeNo, manual, now)
		if err != nil {
			return err
		}
		insertResult, err := tx.ExecContext(ctx, `
			INSERT INTO public.tenant_payment
				(id, tenant_id, order_id, provider, provider_trade_no, callback_id, amount_cents, status, raw_payload, paid_at, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'success', $8::jsonb, $9, $9)
			ON CONFLICT (callback_id) DO NOTHING
		`, fmt.Sprintf("%d", snowflake.GenID()), order.TenantId, order.Id, strings.ToLower(provider), providerTradeNo, callbackKey, order.AmountCents,
			string(rawPayload), now)
		if err != nil {
			return err
		}
		affected, err := insertResult.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			if manual != nil {
				return commerceInputError("commerce.voucher_no_duplicate")
			}
			return gerror.New("支付回调标识已存在但订单尚未完成，需要人工核查这笔支付")
		}

		var tenantRow struct {
			Id       string `json:"id"`
			ExpireAt string `json:"expire_at"`
		}
		if err := tx.Ctx(ctx).Raw(`
			SELECT id, COALESCE(to_char(expire_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS expire_at
			  FROM public.tenant
			 WHERE id = $1 AND deleted_at IS NULL
			 FOR UPDATE
		`, order.TenantId).Scan(&tenantRow); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if tenantRow.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.order_tenant_not_found")
		}
		newExpireAt, err := tenantrenewal.CalculateRenewExpireAt(tenantRow.ExpireAt, order.Months, now)
		if err != nil {
			return err
		}

		orderUpdateResult, err := tx.ExecContext(ctx, `
			UPDATE public.tenant_order
			   SET status = $1, pay_method = $2, paid_at = $3, updated_at = $3
			 WHERE id = $4 AND tenant_id = $5 AND status = $6 AND deleted_at IS NULL
		`, commerceOrderStatusPaid, strings.ToLower(provider), now, order.Id, order.TenantId, commerceOrderStatusPending)
		if err != nil {
			return err
		}
		if err = requireSingleCommerceRow(orderUpdateResult, "订单状态已变化，请重新查询"); err != nil {
			return err
		}
		tenantUpdateResult, err := tx.ExecContext(ctx, `
			UPDATE public.tenant
			   SET package_id = $1, expire_at = $2, status = $3, archive_status = 'active',
			       purge_after = NULL, updated_by = $4, updated_at = $5
			 WHERE id = $6 AND deleted_at IS NULL
		`, order.PackageId, newExpireAt, consts.TenantStatusEnabled, bizctx.UserID(ctx), now, order.TenantId)
		if err != nil {
			return err
		}
		if err = requireSingleCommerceRow(tenantUpdateResult, "订单所属租户不存在或已删除"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO public.tenant_renewal_record
				(id, tenant_id, months, old_expire_at, new_expire_at, operator_id, remark, created_at)
			VALUES ($1, $2, $3, NULLIF($4, '')::timestamptz, $5, $6, $7, $8)
		`, fmt.Sprintf("%d", snowflake.GenID()), order.TenantId, order.Months, tenantRow.ExpireAt, newExpireAt, bizctx.UserID(ctx), orderPaidRenewalRemark(ctx, order.OrderNo, manual != nil), now); err != nil {
			return err
		}
		result.Status = commerceOrderStatusPaid
		result.ExpireAt = newExpireAt.Format(time.RFC3339)
		paidTenantId = order.TenantId
		return nil
	})
	if err != nil {
		return nil, err
	}
	// 订单可能换了套餐，能否自定义品牌随之变化。
	if paidTenantId != "" {
		tenancy.AfterCommit(ctx, func(ctx context.Context) { systemconfig.Config().InvalidatePublicProfile(ctx, paidTenantId) })
	}
	return &result, nil
}

func (s *sCommerce) completeOrderPaymentByOrderNo(ctx context.Context, provider, orderNo, providerTradeNo string, amountCents int64) (*model.CommerceOrderPayOutput, error) {
	var order struct {
		Id          string `json:"id"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := pgmodel.Public(ctx, dao.TenantOrder).
		Fields("id, amount_cents").
		Where(do.TenantOrder{OrderNo: strings.TrimSpace(orderNo)}).
		WhereNull("deleted_at").
		Scan(&order); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if order.Id == "" {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.order_not_found")
	}
	if order.AmountCents != amountCents {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.payment_amount_mismatch")
	}
	return s.completeOrderPayment(ctx, order.Id, provider, providerTradeNo, nil)
}

func (s *sCommerce) PaymentChannelList(ctx context.Context, req *model.CommercePaymentChannelListInput) (*model.CommercePaymentChannelListOutput, error) {
	providers := enabledPaymentProviderConfigs(ctx)
	items := make([]model.CommercePaymentChannelItem, 0, len(providers))
	for _, provider := range providers {
		items = append(items, model.CommercePaymentChannelItem{
			Code:          provider.Code,
			Name:          provider.Name,
			ManualConfirm: provider.ManualConfirm,
		})
	}
	return &model.CommercePaymentChannelListOutput{Items: items}, nil
}

func (s *sCommerce) PaymentList(ctx context.Context, req *model.CommercePaymentListInput) (*model.CommercePaymentListOutput, error) {
	query := pgmodel.Public(ctx, dao.TenantPayment).As("p")
	if req.TenantId != "" {
		query = query.Where("p.tenant_id", req.TenantId)
	}
	if req.OrderId != "" {
		query = query.Where("p.order_id", req.OrderId)
	}
	if req.Provider != "" {
		query = query.Where("p.provider", strings.ToLower(req.Provider))
	}
	total, err := query.Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.CommercePaymentItem
	if err = query.
		LeftJoin("public.tenant_order", "o", "o.id = p.order_id").
		Fields(`p.id, p.tenant_id, p.order_id, COALESCE(o.order_no, '') AS order_no,
			p.provider, p.provider_trade_no, p.amount_cents, p.status,
			COALESCE(to_char(p.paid_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS paid_at,
			COALESCE(to_char(p.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at,
			COALESCE(p.raw_payload->>'remark', '') AS remark,
			COALESCE(p.raw_payload->>'confirmedByName', '') AS confirmed_by_name,
			COALESCE(p.raw_payload->>'confirmedAt', '') AS confirmed_at`).
		OrderDesc("p.created_at").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CommercePaymentItem{}
	}
	return &model.CommercePaymentListOutput{Items: items, Total: total}, nil
}

func (s *sCommerce) RefundList(ctx context.Context, req *model.CommerceRefundListInput) (*model.CommerceRefundListOutput, error) {
	query := pgmodel.Public(ctx, dao.TenantRefund).As("r")
	if req.TenantId != "" {
		query = query.Where("r.tenant_id", req.TenantId)
	}
	if req.OrderId != "" {
		query = query.Where("r.order_id", req.OrderId)
	}
	if req.Status != "" {
		query = query.Where("r.status", req.Status)
	}
	total, err := query.Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.CommerceRefundItem
	if err = query.
		LeftJoin("public.tenant_order", "o", "o.id = r.order_id").
		Fields(`r.id, r.tenant_id, r.order_id, COALESCE(o.order_no, '') AS order_no,
			r.amount_cents, r.status, r.reason, r.provider, r.provider_refund_no, r.last_error_code,
			COALESCE(to_char(r.refunded_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS refunded_at,
			COALESCE(to_char(r.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at`).
		OrderDesc("r.created_at").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CommerceRefundItem{}
	}
	return &model.CommerceRefundListOutput{Items: items, Total: total}, nil
}

type commerceRefundPlan struct {
	Id, TenantId, OrderId, OrderNo, Currency, Reason, Provider, ProviderTradeNo, ProviderRefundNo, Status string
	AmountCents, OrderAmountCents                                                                         int64
	CreatedAt                                                                                             time.Time
}

func (p commerceRefundPlan) providerRequest() paymentProviderRefundRequest {
	return paymentProviderRefundRequest{RefundNo: p.Id, OrderNo: p.OrderNo, ProviderTradeNo: p.ProviderTradeNo, AmountCents: p.AmountCents, OrderAmountCents: p.OrderAmountCents, Currency: p.Currency, Reason: p.Reason}
}

func (s *sCommerce) RefundCreate(ctx context.Context, req *model.CommerceRefundCreateInput) (*model.CommerceRefundCreateOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	if err := validateRefundRequestID(req.RequestId); err != nil {
		return nil, err
	}
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return nil, gerror.New("退款必须在业务短事务边界之外执行")
	}
	plan, err := prepareCommerceRefund(ctx, req)
	if err != nil {
		return nil, err
	}
	if plan.Status != commerceRefundPending {
		return &model.CommerceRefundCreateOutput{Id: plan.Id, Status: plan.Status}, nil
	}
	result := successfulRefundResult(plan.providerRequest())
	if isOfficialPaymentProvider(plan.Provider) {
		providerCfg, err := paymentProviderConfigFromCtx(ctx, plan.Provider)
		if err != nil {
			return nil, err
		}
		if !providerCfg.Enabled {
			return nil, inputerror.New(consts.CodeParamInvalid, "commerce.provider_disabled")
		}
		result, err = refundPaymentProvider(ctx, providerCfg, plan.providerRequest())
		if err != nil {
			g.Log().Errorf(ctx, "调用支付渠道退款失败 provider=%s refund_id=%s error=%s", plan.Provider, plan.Id, safelog.DiagnosticError(err))
			// The committed intent and original refund number survive an unknown
			// remote outcome. Never generate a second refund when retrying.
			return nil, err
		}
	}
	status, err := applyCommerceRefundResult(ctx, plan, result)
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "commerce_refund", "create", plan.Id, nil, req)
	return &model.CommerceRefundCreateOutput{Id: plan.Id, Status: status}, nil
}

func prepareCommerceRefund(ctx context.Context, req *model.CommerceRefundCreateInput) (commerceRefundPlan, error) {
	plan := commerceRefundPlan{Id: strings.TrimSpace(req.RequestId), OrderId: strings.TrimSpace(req.OrderId), AmountCents: req.AmountCents, Reason: strings.TrimSpace(req.Reason), Status: commerceRefundPending}
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var order struct {
			Id, OrderNo, TenantId, Currency string
			AmountCents                     int64
			Status                          int
		}
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantOrder).Where("id", plan.OrderId).Fields("id,order_no,tenant_id,currency,amount_cents,status").LockUpdate().Scan(&order); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if order.Id == "" || order.Status != commerceOrderStatusPaid {
			return inputerror.New(consts.CodeParamInvalid, "commerce.refund_requires_paid_order")
		}
		plan.TenantId, plan.OrderNo, plan.Currency, plan.OrderAmountCents = order.TenantId, order.OrderNo, order.Currency, order.AmountCents
		var existing entity.TenantRefund
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantRefund).Where(do.TenantRefund{Id: plan.Id, TenantId: order.TenantId}).Fields("id,order_id,amount_cents,status,reason,provider,provider_trade_no,provider_refund_no,created_at").LockUpdate().Scan(&existing); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if existing.Id != "" {
			if existing.OrderId != plan.OrderId || existing.AmountCents != plan.AmountCents || strings.TrimSpace(existing.Reason) != plan.Reason {
				return inputerror.New(consts.CodeParamInvalid, "commerce.refund_request_id_conflict")
			}
			plan.Status, plan.Provider, plan.ProviderTradeNo, plan.ProviderRefundNo = existing.Status, existing.Provider, existing.ProviderTradeNo, existing.ProviderRefundNo
			if existing.CreatedAt != nil {
				plan.CreatedAt = existing.CreatedAt.Time
			}
			return nil
		}
		reserved, err := orderReservedRefundCentsTx(ctx, tx, order.TenantId, order.Id)
		if err != nil {
			return err
		}
		if err := validateRefundAmountCents(plan.AmountCents, order.AmountCents, reserved); err != nil {
			return err
		}
		// 开票加退款不超过订单金额：已开票的部分不能直接退，要先驳回或作废发票（与开票扣掉退款对称）。
		invoiced, err := orderValidInvoiceCentsTx(ctx, tx, order.TenantId, order.Id)
		if err != nil {
			return err
		}
		if plan.AmountCents > order.AmountCents-reserved-invoiced {
			return inputerror.New(consts.CodeParamInvalid, "commerce.refund_exceeds_uninvoiced")
		}
		var payment struct{ Provider, ProviderTradeNo string }
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantPayment).Where(do.TenantPayment{TenantId: order.TenantId, OrderId: order.Id, Status: "success"}).Fields("provider,provider_trade_no").Order("paid_at DESC NULLS LAST, created_at DESC").Limit(1).Scan(&payment); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if strings.TrimSpace(payment.Provider) == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.refund_payment_missing")
		}
		plan.Provider, plan.ProviderTradeNo, plan.CreatedAt = payment.Provider, payment.ProviderTradeNo, time.Now().UTC()
		insertResult, err := pgmodel.PublicTX(ctx, tx, dao.TenantRefund).Data(do.TenantRefund{Id: plan.Id, TenantId: plan.TenantId, OrderId: plan.OrderId, AmountCents: plan.AmountCents, Status: plan.Status, Reason: plan.Reason, Provider: plan.Provider, ProviderTradeNo: plan.ProviderTradeNo, CreatedBy: bizctx.UserID(ctx), NextQueryAt: gtime.New(plan.CreatedAt.Add(time.Minute))}).Insert()
		if err != nil {
			return err
		}
		return requireSingleCommerceRow(insertResult, "退款申请写入失败")
	})
	return plan, err
}

func (s *sCommerce) PaymentCallback(ctx context.Context, req *model.CommercePaymentCallbackInput) (*model.CommercePaymentCallbackOutput, error) {
	providerCfg, err := paymentProviderConfigFromCtx(ctx, req.Provider)
	if err != nil {
		return nil, err
	}
	if !providerCfg.Enabled {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.provider_disabled")
	}
	// 线下收款没有渠道回调，只能由后台登记收款凭证确认，回调入口不能绕过凭证登记。
	if providerCfg.Code == offlinePaymentProviderCode {
		return nil, commerceInputError("commerce.offline_payment_manual_only")
	}
	payload := paymentCallbackSignPayload{
		AmountCents:     req.AmountCents,
		Nonce:           req.Nonce,
		OrderId:         req.OrderId,
		Provider:        providerCfg.Code,
		ProviderTradeNo: req.ProviderTradeNo,
		Timestamp:       req.Timestamp,
	}
	if !verifyPaymentCallbackSignature(providerCfg.CallbackSecret, payload, req.Signature) {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.callback_signature_invalid")
	}
	var order struct {
		Id          string `json:"id"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := pgmodel.Public(ctx, dao.TenantOrder).
		Fields("id, amount_cents").
		Where(do.TenantOrder{Id: req.OrderId}).
		WhereNull("deleted_at").
		Scan(&order); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if order.Id == "" {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.order_not_found")
	}
	if order.AmountCents != req.AmountCents {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.payment_amount_mismatch")
	}

	payRes, err := s.completeOrderPayment(ctx, req.OrderId, providerCfg.Code, req.ProviderTradeNo, nil)
	if err != nil {
		return nil, err
	}
	return &model.CommercePaymentCallbackOutput{
		OrderId:  payRes.OrderId,
		Status:   payRes.Status,
		ExpireAt: payRes.ExpireAt,
	}, nil
}

func (s *sCommerce) InvoiceList(ctx context.Context, req *model.CommerceInvoiceListInput) (*model.CommerceInvoiceListOutput, error) {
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
	offset := (req.Page - 1) * req.PageSize
	var items []model.CommerceInvoiceItem
	if err = query.
		LeftJoin("public.tenant", "t", "t.id = i.tenant_id").
		LeftJoin("public.tenant_order", "o", "o.id = i.order_id").
		Fields(`i.id, i.tenant_id, COALESCE(t.name, '') AS tenant_name, i.order_id,
			COALESCE(o.order_no, '') AS order_no, i.title, i.tax_no, i.invoice_no,
			i.amount_cents, i.status, i.remark,
			COALESCE(i.attachment_id, 0) AS attachment_id, COALESCE(i.file_url, '') AS file_url,
			COALESCE(to_char(i.issued_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS issued_at,
			COALESCE(to_char(i.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at`).
		OrderDesc("i.created_at").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CommerceInvoiceItem{}
	}
	return &model.CommerceInvoiceListOutput{Items: items, Total: total}, nil
}

func (s *sCommerce) InvoiceApply(ctx context.Context, req *model.CommerceInvoiceApplyInput) (*model.CommerceInvoiceApplyOutput, error) {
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

func (s *sCommerce) InvoiceStatus(ctx context.Context, req *model.CommerceInvoiceStatusInput) (*model.CommerceInvoiceStatusOutput, error) {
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

func (s *sCommerce) ContractList(ctx context.Context, req *model.CommerceContractListInput) (*model.CommerceContractListOutput, error) {
	query := pgmodel.Public(ctx, dao.TenantContract).As("c").WhereNull("c.deleted_at")
	if req.TenantId != "" {
		query = query.Where("c.tenant_id", req.TenantId)
	}
	if req.Status != "" {
		query = query.Where("c.status", req.Status)
	}
	total, err := query.Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.CommerceContractItem
	if err = query.
		LeftJoin("public.tenant", "t", "t.id = c.tenant_id").
		LeftJoin("public.tenant_order", "o", "o.id = c.order_id").
		Fields(`c.id, c.tenant_id, COALESCE(t.name, '') AS tenant_name, c.order_id,
			COALESCE(o.order_no, '') AS order_no, c.name, c.attachment_id,
			c.attachment_url, c.status, c.remark,
			COALESCE(to_char(c.reviewed_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS reviewed_at,
			COALESCE(to_char(c.archived_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS archived_at,
			COALESCE(to_char(c.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at`).
		OrderDesc("c.created_at").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CommerceContractItem{}
	}
	return &model.CommerceContractListOutput{Items: items, Total: total}, nil
}

func (s *sCommerce) ContractSave(ctx context.Context, req *model.CommerceContractSaveInput) (*model.CommerceContractSaveOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	id := req.Id
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = commerceContractStatusDraft
	}
	status, err := normalizeCommerceContractStatus(status)
	if err != nil {
		return nil, err
	}
	if status != commerceContractStatusDraft {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.contract_save_draft_only")
	}
	attachmentId, err := normalizeCommerceAttachmentID(req.AttachmentId, i18n.M("commerce.contract_attachment_id"))
	if err != nil {
		return nil, err
	}
	if err = weburl.Validate(req.AttachmentUrl, "commerce.contract_attachment_url_invalid"); err != nil {
		return nil, err
	}
	if id == "" {
		id = fmt.Sprintf("%d", snowflake.GenID())
	}
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var order struct {
			Id       string `json:"id"`
			TenantId string `json:"tenant_id"`
		}
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantOrder).Fields("id, tenant_id").
			Where(do.TenantOrder{Id: req.OrderId}).WhereNull("deleted_at").LockUpdate().Scan(&order); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if order.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.order_not_found")
		}
		if req.Id == "" {
			_, err := pgmodel.PublicTX(ctx, tx, dao.TenantContract).Data(do.TenantContract{
				Id: id, TenantId: order.TenantId, OrderId: order.Id, Name: req.Name,
				AttachmentId: attachmentId, AttachmentUrl: req.AttachmentUrl, Status: status,
				Remark: req.Remark, CreatedBy: bizctx.UserID(ctx),
			}).Insert()
			return err
		}

		var current struct {
			Id     string `json:"id"`
			Status string `json:"status"`
		}
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantContract).Fields("id, status").
			Where(do.TenantContract{Id: id, TenantId: order.TenantId, OrderId: order.Id}).
			WhereNull("deleted_at").LockUpdate().Scan(&current); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if current.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.contract_order_mismatch")
		}
		if current.Status != commerceContractStatusDraft && current.Status != commerceContractStatusRejected {
			return inputerror.New(consts.CodeParamInvalid, "commerce.contract_not_editable")
		}
		updateResult, err := pgmodel.PublicTX(ctx, tx, dao.TenantContract).
			Data(do.TenantContract{
				Name: req.Name, AttachmentId: attachmentId, AttachmentUrl: req.AttachmentUrl,
				Status: status, Remark: req.Remark, UpdatedBy: bizctx.UserID(ctx),
			}).
			Where(do.TenantContract{Id: id, TenantId: order.TenantId, OrderId: order.Id}).
			WhereNull("deleted_at").Update()
		if err != nil {
			return err
		}
		return requireSingleCommerceRow(updateResult, "合同状态已变化，请重新查询")
	})
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "commerce_contract", "save", id, nil, req)
	return &model.CommerceContractSaveOutput{Id: id}, nil
}

func (s *sCommerce) ContractStatus(ctx context.Context, req *model.CommerceContractStatusInput) (*model.CommerceContractStatusOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	status, err := normalizeCommerceContractStatus(req.Status)
	if err != nil {
		return nil, err
	}
	if status == commerceContractStatusDraft {
		return nil, inputerror.New(consts.CodeParamInvalid, "commerce.contract_cannot_revert_draft")
	}

	var result model.CommerceContractStatusOutput
	// 合同状态机依赖 FOR UPDATE 和条件时间字段更新，保留参数化 Raw SQL 以保证并发流转原子性。
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var contract struct {
			Id            string `json:"id"`
			TenantId      string `json:"tenant_id"`
			Status        string `json:"status"`
			AttachmentId  int64  `json:"attachment_id"`
			AttachmentUrl string `json:"attachment_url"`
		}
		if err := tx.Ctx(ctx).Raw(`
				SELECT id, tenant_id, status, attachment_id, attachment_url
			  FROM public.tenant_contract
			 WHERE id = $1 AND deleted_at IS NULL
			 FOR UPDATE
		`, req.Id).Scan(&contract); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if contract.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.contract_not_found")
		}
		if status == commerceContractStatusReviewing && contract.AttachmentId == 0 && strings.TrimSpace(contract.AttachmentUrl) == "" {
			return inputerror.New(consts.CodeParamInvalid, "commerce.contract_attachment_required")
		}
		if !canTransitCommerceContractStatus(contract.Status, status) {
			return inputerror.New(consts.CodeParamInvalid, "commerce.contract_transition_invalid")
		}

		now := time.Now().UTC()
		updateResult, err := tx.ExecContext(ctx, `
				UPDATE public.tenant_contract
			   SET status = $1::text,
			       remark = $2,
			       reviewed_by = CASE WHEN $1::text IN ('approved', 'rejected') THEN $3 ELSE reviewed_by END,
			       reviewed_at = CASE WHEN $1::text IN ('approved', 'rejected') THEN $4 ELSE reviewed_at END,
			       archived_at = CASE WHEN $1::text = 'archived' THEN $4 ELSE archived_at END,
			       updated_by = $3,
			       updated_at = $4
				 WHERE id = $5 AND tenant_id = $6 AND deleted_at IS NULL
			`, status, req.Remark, bizctx.UserID(ctx), now, contract.Id, contract.TenantId)
		if err != nil {
			return err
		}
		if err = requireSingleCommerceRow(updateResult, "合同状态已变化，请重新查询"); err != nil {
			return err
		}
		result.Id = contract.Id
		result.Status = status
		return nil
	})
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "commerce_contract", "status", req.Id, nil, req)
	return &result, nil
}
