package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/commerce"
	"vogo/internal/consts"
	"vogo/utility"
)

const (
	commerceOrderStatusPending = 1
	commerceOrderStatusPaid    = 2
	commerceOrderStatusClosed  = 3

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
	commerceService          = &sCommerce{}
	orderNoTenantSanitizer   = regexp.MustCompile(`[^A-Za-z0-9]+`)
	commerceDefaultStartTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
)

func Commerce() *sCommerce {
	return commerceService
}

func ctxUserId(ctx context.Context) int64 {
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		return r.GetCtxVar(consts.CtxKeyUserId).Int64()
	}
	return 0
}

func buildCommerceOrderNo(tenantId string, now time.Time, seq int64) string {
	tenantPart := strings.ToUpper(orderNoTenantSanitizer.ReplaceAllString(tenantId, ""))
	if tenantPart == "" {
		tenantPart = "TENANT"
	}
	return fmt.Sprintf("ORD%s%s%d", now.UTC().Format("20060102150405"), tenantPart, seq)
}

func normalizePaymentCallbackKey(provider, providerTradeNo string) (string, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	providerTradeNo = strings.TrimSpace(providerTradeNo)
	if provider == "" {
		return "", gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "支付渠道不能为空")
	}
	if providerTradeNo == "" {
		return "", gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "支付流水号不能为空")
	}
	return provider + ":" + providerTradeNo, nil
}

func calculateOrderAmountCents(unitAmountCents int64, months int) (int64, error) {
	if unitAmountCents < 0 {
		return 0, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "单月金额不能小于0")
	}
	if months <= 0 {
		return 0, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "订阅月数必须大于0")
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

func normalizeCommerceSubject(subject, tenantName, packageName string, months int) string {
	subject = strings.TrimSpace(subject)
	if subject != "" {
		return subject
	}
	return fmt.Sprintf("%s - %s x %d个月", tenantName, packageName, months)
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
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "退款金额必须大于0")
	}
	if amount > paidAmount-refundedAmount {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "退款金额超过可退金额")
	}
	return nil
}

func reconcilePaymentStatus(orderAmount, paymentAmount int64, orderStatus int) string {
	if orderStatus == commerceOrderStatusPaid && orderAmount == paymentAmount {
		return "matched"
	}
	return "mismatch"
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
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "发票状态无效")
	}
}

func canTransitCommerceInvoiceStatus(from, to string) bool {
	if from == to {
		return true
	}
	switch from {
	case commerceInvoiceStatusApplied:
		return to == commerceInvoiceStatusIssued || to == commerceInvoiceStatusRejected
	case commerceInvoiceStatusIssued:
		return to == commerceInvoiceStatusVoided
	default:
		return false
	}
}

func normalizeCommerceAttachmentID(value string, fieldName string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	attachmentId, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), fieldName+"格式不正确")
	}
	if attachmentId < 0 {
		return 0, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), fieldName+"不能小于0")
	}
	return attachmentId, nil
}

func normalizeCommerceInvoiceFile(attachmentIDValue string, fileURL string) (int64, string, error) {
	attachmentId, err := normalizeCommerceAttachmentID(attachmentIDValue, "发票附件ID")
	if err != nil {
		return 0, "", err
	}
	fileURL = strings.TrimSpace(fileURL)
	if len(fileURL) > 512 {
		return 0, "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "电子发票文件地址不能超过512个字符")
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
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "合同状态无效")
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

func (s *sCommerce) SubscriptionList(ctx context.Context, req *v1.CommerceSubscriptionListReq) (*v1.CommerceSubscriptionListRes, error) {
	where := "ts.deleted_at IS NULL"
	args := []interface{}{}
	argIdx := 1
	if req.TenantId != "" {
		where += fmt.Sprintf(" AND ts.tenant_id = $%d", argIdx)
		args = append(args, req.TenantId)
		argIdx++
	}
	if req.Status != "" {
		where += fmt.Sprintf(" AND ts.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}

	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM public.tenant_subscription ts WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT ts.id, ts.tenant_id, COALESCE(t.name, '') AS tenant_name,
		       ts.package_id, COALESCE(tp.name, '') AS package_name, ts.status,
		       COALESCE(to_char(ts.start_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS start_at,
		       COALESCE(to_char(ts.expire_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS expire_at,
		       ts.auto_renew, COALESCE(to_char(ts.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at
		  FROM public.tenant_subscription ts
		  LEFT JOIN public.tenant t ON t.id = ts.tenant_id
		  LEFT JOIN public.tenant_package tp ON tp.id = ts.package_id
		 WHERE %s
		 ORDER BY ts.created_at DESC
		 LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var items []v1.CommerceSubscriptionItem
	if err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.CommerceSubscriptionItem{}
	}
	return &v1.CommerceSubscriptionListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sCommerce) OrderList(ctx context.Context, req *v1.CommerceOrderListReq) (*v1.CommerceOrderListRes, error) {
	where := "o.deleted_at IS NULL"
	args := []interface{}{}
	argIdx := 1
	if req.TenantId != "" {
		where += fmt.Sprintf(" AND o.tenant_id = $%d", argIdx)
		args = append(args, req.TenantId)
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND o.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	if req.OrderNo != "" {
		where += fmt.Sprintf(" AND o.order_no ILIKE $%d", argIdx)
		args = append(args, "%"+req.OrderNo+"%")
		argIdx++
	}

	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM public.tenant_order o WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT o.id, o.order_no, o.tenant_id, COALESCE(t.name, '') AS tenant_name,
		       o.package_id, COALESCE(tp.name, '') AS package_name, o.subject,
		       o.amount_cents, o.currency, o.months, o.status, o.pay_method,
		       COALESCE(to_char(o.paid_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS paid_at,
		       COALESCE(to_char(o.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at
		  FROM public.tenant_order o
		  LEFT JOIN public.tenant t ON t.id = o.tenant_id
		  LEFT JOIN public.tenant_package tp ON tp.id = o.package_id
		 WHERE %s
		 ORDER BY o.created_at DESC
		 LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var items []v1.CommerceOrderItem
	if err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.CommerceOrderItem{}
	}
	return &v1.CommerceOrderListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sCommerce) OrderCreate(ctx context.Context, req *v1.CommerceOrderCreateReq) (*v1.CommerceOrderCreateRes, error) {
	var target struct {
		TenantId          string `json:"tenant_id"`
		TenantName        string `json:"tenant_name"`
		PackageId         string `json:"package_id"`
		PackageName       string `json:"package_name"`
		MonthlyPriceCents int64  `json:"monthly_price_cents"`
	}
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT t.id AS tenant_id, t.name AS tenant_name,
		       tp.id AS package_id, tp.name AS package_name, COALESCE(tp.monthly_price_cents, 0) AS monthly_price_cents
		  FROM public.tenant t
		  JOIN public.tenant_package tp ON tp.id = $2 AND tp.deleted_at IS NULL
		 WHERE t.id = $1 AND t.deleted_at IS NULL
	`, req.TenantId, req.PackageId).Scan(&target); err != nil {
		return nil, err
	}
	if target.TenantId == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "租户或套餐不存在")
	}

	unitAmount := req.UnitAmountCents
	if unitAmount == 0 {
		unitAmount = target.MonthlyPriceCents
	}
	amount, err := calculateOrderAmountCents(unitAmount, req.Months)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	id := fmt.Sprintf("%d", utility.GenID())
	orderNo := buildCommerceOrderNo(req.TenantId, now, utility.GenID()%1000000)
	subject := normalizeCommerceSubject(req.Subject, target.TenantName, target.PackageName, req.Months)
	_, err = g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO public.tenant_order
			(id, order_no, tenant_id, package_id, subject, amount_cents, currency, months, status, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
	`, id, orderNo, req.TenantId, req.PackageId, subject, amount, normalizeCommerceCurrency(req.Currency), req.Months, commerceOrderStatusPending, ctxUserId(ctx), now)
	if err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "commerce_order", "create", id, nil, req)
	return &v1.CommerceOrderCreateRes{Id: id, OrderNo: orderNo, AmountCents: amount}, nil
}

func (s *sCommerce) OrderPay(ctx context.Context, req *v1.CommerceOrderPayReq) (*v1.CommerceOrderPayRes, error) {
	providerCfg, err := paymentProviderConfigFromCtx(ctx, req.Provider)
	if err != nil {
		return nil, err
	}
	if !providerCfg.Enabled {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "支付渠道未启用")
	}
	if !providerCfg.ManualConfirm {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "该支付渠道不允许后台手工确认")
	}
	providerTradeNo := strings.TrimSpace(req.ProviderTradeNo)
	if providerTradeNo == "" {
		providerTradeNo = req.OrderId
	}
	result, err := s.completeOrderPayment(ctx, req.OrderId, providerCfg.Code, providerTradeNo)
	if err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "commerce_order", "pay", req.OrderId, nil, map[string]interface{}{
		"provider":        providerCfg.Code,
		"providerTradeNo": providerTradeNo,
	})
	return result, nil
}

func (s *sCommerce) completeOrderPayment(ctx context.Context, orderId, provider, providerTradeNo string) (*v1.CommerceOrderPayRes, error) {
	callbackKey, err := normalizePaymentCallbackKey(provider, providerTradeNo)
	if err != nil {
		return nil, err
	}
	var result v1.CommerceOrderPayRes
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
		`, orderId).Scan(&order); err != nil {
			return err
		}
		if order.Id == "" {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "订单不存在")
		}
		result.OrderId = order.Id
		result.Status = order.Status
		if order.Status == commerceOrderStatusPaid {
			result.Status = commerceOrderStatusPaid
			return nil
		}

		now := time.Now().UTC()
		rawPayload, _ := json.Marshal(map[string]string{
			"provider":        strings.ToLower(provider),
			"providerTradeNo": providerTradeNo,
		})
		insertResult, err := tx.ExecContext(ctx, `
			INSERT INTO public.tenant_payment
				(id, tenant_id, order_id, provider, provider_trade_no, callback_id, amount_cents, status, raw_payload, paid_at, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'success', $8::jsonb, $9, $9)
			ON CONFLICT (callback_id) DO NOTHING
		`, fmt.Sprintf("%d", utility.GenID()), order.TenantId, order.Id, strings.ToLower(provider), providerTradeNo, callbackKey, order.AmountCents,
			string(rawPayload), now)
		if err != nil {
			return err
		}
		affected, _ := insertResult.RowsAffected()
		if affected == 0 {
			return nil
		}

		var tenantRow struct {
			ExpireAt string `json:"expire_at"`
		}
		if err := tx.Ctx(ctx).Raw(`
			SELECT COALESCE(to_char(expire_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS expire_at
			  FROM public.tenant
			 WHERE id = $1 AND deleted_at IS NULL
			 FOR UPDATE
		`, order.TenantId).Scan(&tenantRow); err != nil {
			return err
		}
		newExpireAt, err := calculateRenewExpireAt(tenantRow.ExpireAt, order.Months, now)
		if err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE public.tenant_order
			   SET status = $1, pay_method = $2, paid_at = $3, updated_at = $3
			 WHERE id = $4
		`, commerceOrderStatusPaid, strings.ToLower(provider), now, order.Id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE public.tenant
			   SET package_id = $1, expire_at = $2, status = $3, archive_status = 'active',
			       purge_after = NULL, updated_by = $4, updated_at = $5
			 WHERE id = $6 AND deleted_at IS NULL
		`, order.PackageId, newExpireAt, consts.TenantStatusEnabled, ctxUserId(ctx), now, order.TenantId); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO public.tenant_renewal_record
				(id, tenant_id, months, old_expire_at, new_expire_at, operator_id, remark, created_at)
			VALUES ($1, $2, $3, NULLIF($4, '')::timestamptz, $5, $6, $7, $8)
		`, fmt.Sprintf("%d", utility.GenID()), order.TenantId, order.Months, tenantRow.ExpireAt, newExpireAt, ctxUserId(ctx), "订单支付: "+order.OrderNo, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO public.tenant_subscription
				(id, tenant_id, package_id, status, start_at, expire_at, created_by, updated_by, created_at, updated_at)
			VALUES ($1, $2, $3, 'active', $4, $5, $6, $6, $7, $7)
			ON CONFLICT (tenant_id) WHERE deleted_at IS NULL
			DO UPDATE SET package_id = EXCLUDED.package_id,
			              status = 'active',
			              expire_at = EXCLUDED.expire_at,
			              updated_by = EXCLUDED.updated_by,
			              updated_at = EXCLUDED.updated_at
		`, fmt.Sprintf("%d", utility.GenID()), order.TenantId, order.PackageId, commerceDefaultStartTime, newExpireAt, ctxUserId(ctx), now); err != nil {
			return err
		}
		result.Status = commerceOrderStatusPaid
		result.ExpireAt = newExpireAt.Format(time.RFC3339)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *sCommerce) completeOrderPaymentByOrderNo(ctx context.Context, provider, orderNo, providerTradeNo string, amountCents int64) (*v1.CommerceOrderPayRes, error) {
	var order struct {
		Id          string `json:"id"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT id, amount_cents
		  FROM public.tenant_order
		 WHERE order_no = $1 AND deleted_at IS NULL
	`, strings.TrimSpace(orderNo)).Scan(&order); err != nil {
		return nil, err
	}
	if order.Id == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "订单不存在")
	}
	if order.AmountCents != amountCents {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "支付金额与订单金额不一致")
	}
	return s.completeOrderPayment(ctx, order.Id, provider, providerTradeNo)
}

func (s *sCommerce) PaymentChannelList(ctx context.Context, req *v1.CommercePaymentChannelListReq) (*v1.CommercePaymentChannelListRes, error) {
	providers := enabledPaymentProviderConfigs(ctx)
	items := make([]v1.CommercePaymentChannelItem, 0, len(providers))
	for _, provider := range providers {
		items = append(items, v1.CommercePaymentChannelItem{
			Code:          provider.Code,
			Name:          provider.Name,
			ManualConfirm: provider.ManualConfirm,
		})
	}
	return &v1.CommercePaymentChannelListRes{Items: items}, nil
}

func (s *sCommerce) PaymentList(ctx context.Context, req *v1.CommercePaymentListReq) (*v1.CommercePaymentListRes, error) {
	where := "1=1"
	args := []interface{}{}
	argIdx := 1
	if req.TenantId != "" {
		where += fmt.Sprintf(" AND p.tenant_id = $%d", argIdx)
		args = append(args, req.TenantId)
		argIdx++
	}
	if req.OrderId != "" {
		where += fmt.Sprintf(" AND p.order_id = $%d", argIdx)
		args = append(args, req.OrderId)
		argIdx++
	}
	if req.Provider != "" {
		where += fmt.Sprintf(" AND p.provider = $%d", argIdx)
		args = append(args, strings.ToLower(req.Provider))
		argIdx++
	}

	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM public.tenant_payment p WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT p.id, p.tenant_id, p.order_id, COALESCE(o.order_no, '') AS order_no,
		       p.provider, p.provider_trade_no, p.amount_cents, p.status,
		       COALESCE(to_char(p.paid_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS paid_at,
		       COALESCE(to_char(p.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at
		  FROM public.tenant_payment p
		  LEFT JOIN public.tenant_order o ON o.id = p.order_id
		 WHERE %s
		 ORDER BY p.created_at DESC
		 LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var items []v1.CommercePaymentItem
	if err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.CommercePaymentItem{}
	}
	return &v1.CommercePaymentListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sCommerce) RefundList(ctx context.Context, req *v1.CommerceRefundListReq) (*v1.CommerceRefundListRes, error) {
	where := "1=1"
	args := []interface{}{}
	argIdx := 1
	if req.TenantId != "" {
		where += fmt.Sprintf(" AND r.tenant_id = $%d", argIdx)
		args = append(args, req.TenantId)
		argIdx++
	}
	if req.OrderId != "" {
		where += fmt.Sprintf(" AND r.order_id = $%d", argIdx)
		args = append(args, req.OrderId)
		argIdx++
	}
	if req.Status != "" {
		where += fmt.Sprintf(" AND r.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}

	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM public.tenant_refund r WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT r.id, r.tenant_id, r.order_id, COALESCE(o.order_no, '') AS order_no,
		       r.amount_cents, r.status, r.reason,
		       COALESCE(to_char(r.refunded_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS refunded_at,
		       COALESCE(to_char(r.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at
		  FROM public.tenant_refund r
		  LEFT JOIN public.tenant_order o ON o.id = r.order_id
		 WHERE %s
		 ORDER BY r.created_at DESC
		 LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var items []v1.CommerceRefundItem
	if err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.CommerceRefundItem{}
	}
	return &v1.CommerceRefundListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sCommerce) RefundCreate(ctx context.Context, req *v1.CommerceRefundCreateReq) (*v1.CommerceRefundCreateRes, error) {
	id := fmt.Sprintf("%d", utility.GenID())
	status := "success"
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var order struct {
			Id          string `json:"id"`
			OrderNo     string `json:"order_no"`
			TenantId    string `json:"tenant_id"`
			Currency    string `json:"currency"`
			AmountCents int64  `json:"amount_cents"`
			Status      int    `json:"status"`
		}
		if err := tx.Ctx(ctx).Raw(`
			SELECT id, order_no, tenant_id, currency, amount_cents, status
			  FROM public.tenant_order
			 WHERE id = $1 AND deleted_at IS NULL
			 FOR UPDATE
		`, req.OrderId).Scan(&order); err != nil {
			return err
		}
		if order.Id == "" || order.Status != commerceOrderStatusPaid {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "只能退款已支付订单")
		}
		refundedVal, err := tx.Ctx(ctx).Raw(`
			SELECT COALESCE(SUM(amount_cents), 0)
			  FROM public.tenant_refund
			 WHERE order_id = $1 AND status = 'success'
		`, order.Id).Value()
		if err != nil {
			return err
		}
		if err = validateRefundAmountCents(req.AmountCents, order.AmountCents, refundedVal.Int64()); err != nil {
			return err
		}
		var payment struct {
			Provider        string `json:"provider"`
			ProviderTradeNo string `json:"provider_trade_no"`
		}
		if err := tx.Ctx(ctx).Raw(`
			SELECT provider, provider_trade_no
			  FROM public.tenant_payment
			 WHERE order_id = $1 AND status = 'success'
			 ORDER BY paid_at DESC NULLS LAST, created_at DESC
			 LIMIT 1
		`, order.Id).Scan(&payment); err != nil {
			return err
		}
		if isOfficialPaymentProvider(payment.Provider) {
			providerCfg, err := paymentProviderConfigFromCtx(ctx, payment.Provider)
			if err != nil {
				return err
			}
			if !providerCfg.Enabled {
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "支付渠道未启用")
			}
			if err := refundPaymentProvider(ctx, providerCfg, paymentProviderRefundRequest{
				AmountCents:      req.AmountCents,
				OrderAmountCents: order.AmountCents,
				OrderNo:          order.OrderNo,
				ProviderTradeNo:  payment.ProviderTradeNo,
				RefundNo:         id,
				Reason:           req.Reason,
				Currency:         order.Currency,
			}); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO public.tenant_refund
				(id, tenant_id, order_id, amount_cents, status, reason, refunded_at, created_by, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $7)
		`, id, order.TenantId, order.Id, req.AmountCents, status, req.Reason, now, ctxUserId(ctx))
		return err
	})
	if err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "commerce_refund", "create", id, nil, req)
	return &v1.CommerceRefundCreateRes{Id: id, Status: status}, nil
}

func (s *sCommerce) PaymentReconcile(ctx context.Context, req *v1.CommercePaymentReconcileReq) (*v1.CommercePaymentReconcileRes, error) {
	where := "p.status = 'success'"
	args := []interface{}{}
	argIdx := 1
	if strings.TrimSpace(req.Provider) != "" {
		where += fmt.Sprintf(" AND p.provider = $%d", argIdx)
		args = append(args, strings.ToLower(strings.TrimSpace(req.Provider)))
		argIdx++
	}
	var rows []struct {
		Id            string `json:"id"`
		TenantId      string `json:"tenant_id"`
		OrderId       string `json:"order_id"`
		AmountCents   int64  `json:"amount_cents"`
		OrderAmount   int64  `json:"order_amount"`
		OrderStatus   int    `json:"order_status"`
		Provider      string `json:"provider"`
		ProviderTrade string `json:"provider_trade_no"`
		OrderNo       string `json:"order_no"`
	}
	if err := g.DB().Ctx(ctx).Raw(fmt.Sprintf(`
		SELECT p.id, p.tenant_id, p.order_id, p.amount_cents,
		       COALESCE(o.amount_cents, 0) AS order_amount,
		       COALESCE(o.status, 0) AS order_status,
		       p.provider, p.provider_trade_no,
		       COALESCE(o.order_no, '') AS order_no
		  FROM public.tenant_payment p
		  LEFT JOIN public.tenant_order o ON o.id = p.order_id
		 WHERE %s
	`, where), args...).Scan(&rows); err != nil {
		return nil, err
	}
	result := &v1.CommercePaymentReconcileRes{Checked: len(rows)}
	for _, row := range rows {
		status := reconcilePaymentStatus(row.OrderAmount, row.AmountCents, row.OrderStatus)
		diffCents := row.AmountCents - row.OrderAmount
		if isOfficialPaymentProvider(row.Provider) && row.OrderNo != "" {
			providerCfg, err := paymentProviderConfigFromCtx(ctx, row.Provider)
			if err != nil || !providerCfg.Enabled {
				status = "mismatch"
			} else if remote, err := queryPaymentProvider(ctx, providerCfg, row.OrderNo); err != nil || !remote.Paid {
				status = "mismatch"
			} else {
				diffCents = row.AmountCents - remote.AmountCents
				if diffCents != 0 || (row.ProviderTrade != "" && remote.ProviderTradeNo != "" && row.ProviderTrade != remote.ProviderTradeNo) {
					status = "mismatch"
				}
			}
		}
		if status == "mismatch" {
			result.Mismatch++
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			INSERT INTO public.tenant_payment_reconcile
				(id, tenant_id, payment_id, order_id, provider, provider_trade_no, status, diff_cents, checked_at, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW(), NOW())
		`, fmt.Sprintf("%d", utility.GenID()), row.TenantId, row.Id, row.OrderId, row.Provider, row.ProviderTrade,
			status, diffCents)
		if err != nil {
			return nil, err
		}
	}
	_ = Audit().RecordPlatform(ctx, "commerce_payment", "reconcile", "", nil, result)
	return result, nil
}

func (s *sCommerce) PaymentCallback(ctx context.Context, req *v1.CommercePaymentCallbackReq) (*v1.CommercePaymentCallbackRes, error) {
	providerCfg, err := paymentProviderConfigFromCtx(ctx, req.Provider)
	if err != nil {
		return nil, err
	}
	if !providerCfg.Enabled {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "支付渠道未启用")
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
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "支付回调签名无效")
	}
	var order struct {
		Id          string `json:"id"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := g.DB().Ctx(ctx).Raw(
		`SELECT id, amount_cents FROM public.tenant_order WHERE id = $1 AND deleted_at IS NULL`,
		req.OrderId,
	).Scan(&order); err != nil {
		return nil, err
	}
	if order.Id == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "订单不存在")
	}
	if order.AmountCents != req.AmountCents {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "支付金额与订单金额不一致")
	}

	payRes, err := s.completeOrderPayment(ctx, req.OrderId, providerCfg.Code, req.ProviderTradeNo)
	if err != nil {
		return nil, err
	}
	return &v1.CommercePaymentCallbackRes{
		OrderId:  payRes.OrderId,
		Status:   payRes.Status,
		ExpireAt: payRes.ExpireAt,
	}, nil
}

func (s *sCommerce) InvoiceList(ctx context.Context, req *v1.CommerceInvoiceListReq) (*v1.CommerceInvoiceListRes, error) {
	where, args, argIdx := commerceTenantStatusWhere("i", req.TenantId, req.Status)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM public.tenant_invoice i WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT i.id, i.tenant_id, COALESCE(t.name, '') AS tenant_name, i.order_id,
		       COALESCE(o.order_no, '') AS order_no, i.title, i.tax_no, i.invoice_no,
		       i.amount_cents, i.status, i.remark,
		       COALESCE(i.attachment_id, 0) AS attachment_id, COALESCE(i.file_url, '') AS file_url,
		       COALESCE(to_char(i.issued_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS issued_at,
		       COALESCE(to_char(i.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at
		  FROM public.tenant_invoice i
		  LEFT JOIN public.tenant t ON t.id = i.tenant_id
		  LEFT JOIN public.tenant_order o ON o.id = i.order_id
		 WHERE %s
		 ORDER BY i.created_at DESC
		 LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var items []v1.CommerceInvoiceItem
	if err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.CommerceInvoiceItem{}
	}
	return &v1.CommerceInvoiceListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sCommerce) InvoiceApply(ctx context.Context, req *v1.CommerceInvoiceApplyReq) (*v1.CommerceInvoiceApplyRes, error) {
	var order struct {
		Id          string `json:"id"`
		TenantId    string `json:"tenant_id"`
		AmountCents int64  `json:"amount_cents"`
		Status      int    `json:"status"`
	}
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT id, tenant_id, amount_cents, status
		  FROM public.tenant_order
		 WHERE id = $1 AND deleted_at IS NULL
	`, req.OrderId).Scan(&order); err != nil {
		return nil, err
	}
	if order.Id == "" || order.Status != commerceOrderStatusPaid {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "只能为已支付订单申请发票")
	}
	id := fmt.Sprintf("%d", utility.GenID())
	_, err := g.DB().Ctx(ctx).Exec(ctx, `
		INSERT INTO public.tenant_invoice
			(id, tenant_id, order_id, title, tax_no, amount_cents, status, remark, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'applied', $7, $8, NOW(), NOW())
	`, id, order.TenantId, order.Id, req.Title, req.TaxNo, order.AmountCents, req.Remark, ctxUserId(ctx))
	if err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "commerce_invoice", "apply", id, nil, req)
	return &v1.CommerceInvoiceApplyRes{Id: id}, nil
}

func (s *sCommerce) InvoiceStatus(ctx context.Context, req *v1.CommerceInvoiceStatusReq) (*v1.CommerceInvoiceStatusRes, error) {
	status, err := normalizeCommerceInvoiceStatus(req.Status)
	if err != nil {
		return nil, err
	}
	invoiceNo := strings.TrimSpace(req.InvoiceNo)
	if status == commerceInvoiceStatusIssued && invoiceNo == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "开具发票必须填写发票号码")
	}
	attachmentId, fileURL, err := normalizeCommerceInvoiceFile(req.AttachmentId, req.FileUrl)
	if err != nil {
		return nil, err
	}

	var result v1.CommerceInvoiceStatusRes
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var invoice struct {
			Id     string `json:"id"`
			Status string `json:"status"`
		}
		if err := tx.Ctx(ctx).Raw(`
			SELECT id, status
			  FROM public.tenant_invoice
			 WHERE id = $1 AND deleted_at IS NULL
			 FOR UPDATE
		`, req.Id).Scan(&invoice); err != nil {
			return err
		}
		if invoice.Id == "" {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "发票不存在")
		}
		if !canTransitCommerceInvoiceStatus(invoice.Status, status) {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "发票状态流转不合法")
		}

		now := time.Now().UTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE public.tenant_invoice
			   SET status = $1,
			       invoice_no = CASE WHEN $1 = 'issued' THEN $2 ELSE invoice_no END,
			       issued_at = CASE WHEN $1 = 'issued' THEN $3 ELSE issued_at END,
			       remark = $4,
			       updated_by = $5,
			       updated_at = $3,
			       attachment_id = CASE WHEN $1 = 'issued' THEN $7 ELSE attachment_id END,
			       file_url = CASE WHEN $1 = 'issued' THEN $8 ELSE file_url END
			 WHERE id = $6 AND deleted_at IS NULL
		`, status, invoiceNo, now, req.Remark, ctxUserId(ctx), invoice.Id, attachmentId, fileURL); err != nil {
			return err
		}
		result.Id = invoice.Id
		result.Status = status
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "commerce_invoice", "status", req.Id, nil, req)
	return &result, nil
}

func (s *sCommerce) ContractList(ctx context.Context, req *v1.CommerceContractListReq) (*v1.CommerceContractListRes, error) {
	where, args, argIdx := commerceTenantStatusWhere("c", req.TenantId, req.Status)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM public.tenant_contract c WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT c.id, c.tenant_id, COALESCE(t.name, '') AS tenant_name, c.order_id,
		       COALESCE(o.order_no, '') AS order_no, c.name, c.attachment_id,
		       c.attachment_url, c.status, c.remark,
		       COALESCE(to_char(c.reviewed_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS reviewed_at,
		       COALESCE(to_char(c.archived_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS archived_at,
		       COALESCE(to_char(c.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at
		  FROM public.tenant_contract c
		  LEFT JOIN public.tenant t ON t.id = c.tenant_id
		  LEFT JOIN public.tenant_order o ON o.id = c.order_id
		 WHERE %s
		 ORDER BY c.created_at DESC
		 LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var items []v1.CommerceContractItem
	if err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.CommerceContractItem{}
	}
	return &v1.CommerceContractListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sCommerce) ContractSave(ctx context.Context, req *v1.CommerceContractSaveReq) (*v1.CommerceContractSaveRes, error) {
	var order struct {
		Id       string `json:"id"`
		TenantId string `json:"tenant_id"`
	}
	if err := g.DB().Ctx(ctx).Raw(
		`SELECT id, tenant_id FROM public.tenant_order WHERE id = $1 AND deleted_at IS NULL`,
		req.OrderId,
	).Scan(&order); err != nil {
		return nil, err
	}
	if order.Id == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "订单不存在")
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
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "合同保存只能保存草稿，状态流转请使用审核接口")
	}
	attachmentId, err := normalizeCommerceAttachmentID(req.AttachmentId, "合同附件ID")
	if err != nil {
		return nil, err
	}
	if id == "" {
		id = fmt.Sprintf("%d", utility.GenID())
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			INSERT INTO public.tenant_contract
				(id, tenant_id, order_id, name, attachment_id, attachment_url, status, remark, created_by, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW(), NOW())
		`, id, order.TenantId, order.Id, req.Name, attachmentId, req.AttachmentUrl, status, req.Remark, ctxUserId(ctx))
		if err != nil {
			return nil, err
		}
	} else {
		var current struct {
			Id     string `json:"id"`
			Status string `json:"status"`
		}
		if err := g.DB().Ctx(ctx).Raw(
			`SELECT id, status FROM public.tenant_contract WHERE id = $1 AND deleted_at IS NULL`,
			id,
		).Scan(&current); err != nil {
			return nil, err
		}
		if current.Id == "" {
			return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "合同不存在")
		}
		if current.Status != commerceContractStatusDraft && current.Status != commerceContractStatusRejected {
			return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "只有草稿或已驳回合同可以编辑")
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE public.tenant_contract
			   SET name = $1, attachment_id = $2, attachment_url = $3, status = $4,
			       remark = $5, updated_by = $6, updated_at = NOW()
			 WHERE id = $7 AND deleted_at IS NULL
		`, req.Name, attachmentId, req.AttachmentUrl, status, req.Remark, ctxUserId(ctx), id)
		if err != nil {
			return nil, err
		}
	}
	_ = Audit().RecordPlatform(ctx, "commerce_contract", "save", id, nil, req)
	return &v1.CommerceContractSaveRes{Id: id}, nil
}

func (s *sCommerce) ContractStatus(ctx context.Context, req *v1.CommerceContractStatusReq) (*v1.CommerceContractStatusRes, error) {
	status, err := normalizeCommerceContractStatus(req.Status)
	if err != nil {
		return nil, err
	}
	if status == commerceContractStatusDraft {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "合同状态不能回退为草稿")
	}

	var result v1.CommerceContractStatusRes
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var contract struct {
			Id            string `json:"id"`
			Status        string `json:"status"`
			AttachmentId  int64  `json:"attachment_id"`
			AttachmentUrl string `json:"attachment_url"`
		}
		if err := tx.Ctx(ctx).Raw(`
			SELECT id, status, attachment_id, attachment_url
			  FROM public.tenant_contract
			 WHERE id = $1 AND deleted_at IS NULL
			 FOR UPDATE
		`, req.Id).Scan(&contract); err != nil {
			return err
		}
		if contract.Id == "" {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "合同不存在")
		}
		if status == commerceContractStatusReviewing && contract.AttachmentId == 0 && strings.TrimSpace(contract.AttachmentUrl) == "" {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "提交合同审核必须先上传附件")
		}
		if !canTransitCommerceContractStatus(contract.Status, status) {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "合同状态流转不合法")
		}

		now := time.Now().UTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE public.tenant_contract
			   SET status = $1,
			       remark = $2,
			       reviewed_by = CASE WHEN $1 IN ('approved', 'rejected') THEN $3 ELSE reviewed_by END,
			       reviewed_at = CASE WHEN $1 IN ('approved', 'rejected') THEN $4 ELSE reviewed_at END,
			       archived_at = CASE WHEN $1 = 'archived' THEN $4 ELSE archived_at END,
			       updated_by = $3,
			       updated_at = $4
			 WHERE id = $5 AND deleted_at IS NULL
		`, status, req.Remark, ctxUserId(ctx), now, contract.Id); err != nil {
			return err
		}
		result.Id = contract.Id
		result.Status = status
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "commerce_contract", "status", req.Id, nil, req)
	return &result, nil
}

func commerceTenantStatusWhere(alias, tenantId, status string) (string, []interface{}, int) {
	where := alias + ".deleted_at IS NULL"
	args := []interface{}{}
	argIdx := 1
	if tenantId != "" {
		where += fmt.Sprintf(" AND %s.tenant_id = $%d", alias, argIdx)
		args = append(args, tenantId)
		argIdx++
	}
	if status != "" {
		where += fmt.Sprintf(" AND %s.status = $%d", alias, argIdx)
		args = append(args, status)
		argIdx++
	}
	return where, args, argIdx
}
