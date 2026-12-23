package commerce

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	tenantrenewal "vogo/internal/service/tenant/renewal"
	"vogo/utility/snowflake"
)

func (s *Service) OrderList(ctx context.Context, req *model.CommerceOrderListInput) (*model.CommerceOrderListOutput, error) {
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
	order := listfilter.Order(ctx, "tenantOrder", "o.", "o.created_at DESC, o.id DESC")
	var items []model.CommerceOrderItem
	if err = pgmodel.OrderedPage(query, "o.id", order, req.Page, req.PageSize).
		LeftJoin("public.tenant", "t", "t.id = o.tenant_id").
		LeftJoin("public.tenant_package", "tp", "tp.id = o.package_id").
		Fields(`o.id, o.order_no, o.tenant_id, COALESCE(t.name, '') AS tenant_name,
			o.package_id, COALESCE(tp.name, '') AS package_name, o.subject,
			o.amount_cents, o.currency, o.months, o.status, o.pay_method, o.order_type,
			COALESCE(to_char(o.paid_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS paid_at,
			COALESCE(to_char(o.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at`).
		Scan(&items); err != nil {
		return nil, err
	}
	if items, err = withOrderActions(ctx, items); err != nil {
		return nil, err
	}
	return &model.CommerceOrderListOutput{Items: items, Total: total}, nil
}

// withOrderActions 标出每张订单还能不能开票、退款，列表据此显示按钮。只看金额是否还有剩余；提交时仍在订单行锁内重新核对。
func withOrderActions(ctx context.Context, items []model.CommerceOrderItem) ([]model.CommerceOrderItem, error) {
	marked := append([]model.CommerceOrderItem{}, items...)
	var paidIds []string
	for _, item := range marked {
		if item.Status == commerceOrderStatusPaid {
			paidIds = append(paidIds, item.Id)
		}
	}
	if len(paidIds) == 0 {
		return marked, nil
	}
	invoiced, err := sumCentsByOrder(onlyValidInvoices(pgmodel.Public(ctx, dao.TenantInvoice)), paidIds)
	if err != nil {
		return nil, err
	}
	refunded, err := sumCentsByOrder(onlyReservingRefunds(pgmodel.Public(ctx, dao.TenantRefund)), paidIds)
	if err != nil {
		return nil, err
	}
	for i, item := range marked {
		if item.Status != commerceOrderStatusPaid {
			continue
		}
		unrefunded := item.AmountCents - refunded[item.Id]
		marked[i].CanInvoice = unrefunded-invoiced[item.Id] > 0
		// 不扣发票：已开票的订单点退款时，要让用户看到「先驳回或作废发票」的提示。
		marked[i].CanRefund = unrefunded > 0
	}
	return marked, nil
}

func sumCentsByOrder(query *gdb.Model, orderIds []string) (map[string]int64, error) {
	var rows []struct {
		OrderId string `json:"order_id"`
		Cents   int64  `json:"cents"`
	}
	if err := query.WhereIn("order_id", orderIds).Fields("order_id, SUM(amount_cents) AS cents").Group("order_id").Scan(&rows); err != nil {
		return nil, err
	}
	totals := make(map[string]int64, len(rows))
	for _, row := range rows {
		totals[row.OrderId] = row.Cents
	}
	return totals, nil
}

func (s *Service) OrderCreate(ctx context.Context, req *model.CommerceOrderCreateInput) (*model.CommerceOrderCreateOutput, error) {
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

	id := fmt.Sprintf("%d", snowflake.GenID())
	orderNo := buildCommerceOrderNo(req.TenantId, time.Now(), snowflake.GenID()%1000000)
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
func (s *Service) OrderPay(ctx context.Context, req *model.CommerceOrderPayInput) (*model.CommerceOrderPayOutput, error) {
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
func (s *Service) completeOrderPayment(ctx context.Context, orderId, provider, providerTradeNo string, manual *manualPaymentConfirmation) (*model.CommerceOrderPayOutput, error) {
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
				(id, tenant_id, source, order_no, old_expire_at, new_expire_at, operator_id, remark, created_at)
			VALUES ($1, $2, $3, $4, NULLIF($5, '')::timestamptz, $6, $7, '', $8)
		`, fmt.Sprintf("%d", snowflake.GenID()), order.TenantId, consts.TenantRenewalSourceOrder, order.OrderNo,
			tenantRow.ExpireAt, newExpireAt, bizctx.UserID(ctx), now); err != nil {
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
		tenancy.AfterCommit(ctx, func(ctx context.Context) { s.configSvc.InvalidatePublicProfile(ctx, paidTenantId) })
	}
	return &result, nil
}

func (s *Service) completeOrderPaymentByOrderNo(ctx context.Context, provider, orderNo, providerTradeNo string, amountCents int64) (*model.CommerceOrderPayOutput, error) {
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
