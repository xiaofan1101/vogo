package commerce

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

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
	value, err := onlyReservingRefunds(pgmodel.PublicTX(ctx, tx, dao.TenantRefund)).Where(do.TenantRefund{TenantId: tenantId, OrderId: orderId}).
		Fields("COALESCE(SUM(amount_cents),0)").Value()
	return value.Int64(), err
}

// onlyReservingRefunds 只留占用订单金额的退款。
func onlyReservingRefunds(query *gdb.Model) *gdb.Model {
	return query.WhereIn("status", commerceReservingRefundStatuses)
}

func validateRefundRequestID(requestID string) error {
	if !refundRequestIDPattern.MatchString(strings.TrimSpace(requestID)) {
		return inputerror.New(consts.CodeParamInvalid, "commerce.refund_request_id_invalid")
	}
	return nil
}

func (s *Service) RefundList(ctx context.Context, req *model.CommerceRefundListInput) (*model.CommerceRefundListOutput, error) {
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
	order := listfilter.Order(ctx, "tenantRefund", "r.", "r.created_at DESC, r.id DESC")
	var items []model.CommerceRefundItem
	if err = pgmodel.OrderedPage(query, "r.id", order, req.Page, req.PageSize).
		LeftJoin("public.tenant_order", "o", "o.id = r.order_id").
		Fields(`r.id, r.tenant_id, r.order_id, COALESCE(o.order_no, '') AS order_no,
			r.amount_cents, r.status, r.reason, r.provider, r.provider_refund_no, r.last_error_code,
			COALESCE(to_char(r.refunded_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS refunded_at,
			COALESCE(to_char(r.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at`).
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

func (s *Service) RefundCreate(ctx context.Context, req *model.CommerceRefundCreateInput) (*model.CommerceRefundCreateOutput, error) {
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
