package commerce

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

type paymentCallbackSignPayload struct {
	Provider        string
	OrderId         string
	ProviderTradeNo string
	AmountCents     int64
	Timestamp       string
	Nonce           string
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
	order := listfilter.Order(ctx, "tenantPayment", "p.", "p.created_at DESC, p.id DESC")
	var items []model.CommercePaymentItem
	if err = pgmodel.OrderedPage(query, "p.id", order, req.Page, req.PageSize).
		LeftJoin("public.tenant_order", "o", "o.id = p.order_id").
		Fields(`p.id, p.tenant_id, p.order_id, COALESCE(o.order_no, '') AS order_no,
			p.provider, p.provider_trade_no, p.amount_cents, p.status,
			COALESCE(to_char(p.paid_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS paid_at,
			COALESCE(to_char(p.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at,
			COALESCE(p.raw_payload->>'remark', '') AS remark,
			COALESCE(p.raw_payload->>'confirmedByName', '') AS confirmed_by_name,
			COALESCE(p.raw_payload->>'confirmedAt', '') AS confirmed_at`).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.CommercePaymentItem{}
	}
	return &model.CommercePaymentListOutput{Items: items, Total: total}, nil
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
