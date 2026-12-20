package commerce

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationservice "vogo/internal/service/notification"
	"vogo/internal/service/notification/inbox"
	"vogo/utility/snowflake"
)

// 租户自助续费：租户在「我的套餐」查看本租户订单、申请续费、取消自己待支付的续费申请。
//   - 租户 ID 一律取登录上下文，不接受前端传入；平台租户没有套餐，调用时明确拒绝。
//   - 金额按当前套餐的单月价格乘月数在服务端计算，前端只传月数。
//   - 续费申请是待支付订单，支付方式为线下收款，与平台手工建单的待支付订单状态一致；平台核实到账后在商业化页面
//     登记收款凭证（OrderPay），走现有流程延长到期。
//   - 同一租户同时只能有一笔待支付的续费申请：事务内先查给出友好提示，并发提交由唯一索引 uk_tenant_order_pending_renewal 兜底。

// RenewalMonthOptions 是租户可选的续费时长（月）。
var RenewalMonthOptions = []int{1, 3, 6, 12}

// pendingRenewalUniqueIndex 是同一租户待支付续费申请的唯一索引。
const pendingRenewalUniqueIndex = "uk_tenant_order_pending_renewal"

// RenewalOptions 按套餐单月价格计算每个可选时长的金额。
func RenewalOptions(monthlyPriceCents int64) []model.TenantRenewalOption {
	options := make([]model.TenantRenewalOption, 0, len(RenewalMonthOptions))
	for _, months := range RenewalMonthOptions {
		amount, err := calculateOrderAmountCents(monthlyPriceCents, months)
		if err != nil {
			continue
		}
		options = append(options, model.TenantRenewalOption{Months: months, AmountCents: amount})
	}
	return options
}

// currentRenewalTenant 返回当前登录租户；平台租户和缺少租户上下文时拒绝。platformKey 是平台租户被拒绝时的提示编码。
func currentRenewalTenant(ctx context.Context, platformKey string) (string, error) {
	tenantId := bizctx.TenantID(ctx)
	if tenantId == "" {
		return "", inputerror.Invalid("tenant.context_missing")
	}
	if err := tenantvalidation.RejectPlatformTenant(tenantId, platformKey); err != nil {
		return "", err
	}
	return tenantId, nil
}

// TenantOrderList 返回当前租户自己的订单。
func (s *Service) TenantOrderList(ctx context.Context, req *model.TenantOwnOrderListInput) (*model.CommerceOrderListOutput, error) {
	tenantId, err := currentRenewalTenant(ctx, "tenant.platform_tenant_cannot_view_orders")
	if err != nil {
		return nil, err
	}
	return s.OrderList(ctx, &model.CommerceOrderListInput{Page: req.Page, PageSize: req.PageSize, TenantId: tenantId, Status: req.Status})
}

// TenantPendingRenewal 返回租户当前待支付的续费申请，没有时返回 nil。
func (s *Service) TenantPendingRenewal(ctx context.Context, tenantId string) (*model.TenantPendingRenewal, error) {
	var pending model.TenantPendingRenewal
	if err := pgmodel.Public(ctx, dao.TenantOrder).
		Fields(`id, order_no, amount_cents, currency, months,
			COALESCE(to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS created_at`).
		Where(do.TenantOrder{TenantId: tenantId, OrderType: consts.TenantOrderTypeRenewal, Status: commerceOrderStatusPending}).
		WhereNull("deleted_at").
		Scan(&pending); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if pending.OrderId == "" {
		return nil, nil
	}
	return &pending, nil
}

// TenantRenewalCreate 为当前租户创建待支付的续费申请，金额按当前套餐单月价格乘月数计算。
func (s *Service) TenantRenewalCreate(ctx context.Context, months int) (*model.TenantRenewalCreateOutput, error) {
	tenantId, err := currentRenewalTenant(ctx, "tenant.platform_tenant_cannot_request_renewal")
	if err != nil {
		return nil, err
	}
	if !slices.Contains(RenewalMonthOptions, months) {
		return nil, inputerror.Invalid("commerce.renewal_months_invalid")
	}
	now := time.Now().UTC()
	output := &model.TenantRenewalCreateOutput{
		OrderId: strconv.FormatInt(snowflake.GenID(), 10),
		OrderNo: buildCommerceOrderNo(tenantId, now, snowflake.GenID()%1000000),
		Months:  months,
	}
	var tenantName string
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		// 租户行和套餐行加共享锁直到订单写入提交：删除租户、删除套餐都会先加排他锁再检查待支付订单（与平台建单一致）。
		var tenant struct {
			Id        string `json:"id"`
			Name      string `json:"name"`
			PackageId string `json:"package_id"`
		}
		if err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id, name, COALESCE(package_id, '') AS package_id").
			Where(do.Tenant{Id: tenantId}).WhereNull("deleted_at").LockShared().Scan(&tenant); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if tenant.Id == "" {
			return inputerror.Invalid("tenant.not_found")
		}
		if tenant.PackageId == "" {
			return inputerror.Invalid("commerce.renewal_no_package")
		}
		var tenantPackage struct {
			Id                string `json:"id"`
			Name              string `json:"name"`
			MonthlyPriceCents int64  `json:"monthly_price_cents"`
		}
		if err := tx.Ctx(ctx).Raw(`SELECT id, name, COALESCE(monthly_price_cents, 0) AS monthly_price_cents
			FROM public.tenant_package WHERE id=$1 AND deleted_at IS NULL FOR SHARE`, tenant.PackageId).Scan(&tenantPackage); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if tenantPackage.Id == "" {
			return inputerror.Invalid("commerce.renewal_package_missing")
		}
		existing, err := pgmodel.PublicTX(ctx, tx, dao.TenantOrder).Fields("order_no").
			Where(do.TenantOrder{TenantId: tenantId, OrderType: consts.TenantOrderTypeRenewal, Status: commerceOrderStatusPending}).
			WhereNull("deleted_at").Value()
		if err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if !existing.IsEmpty() {
			return pendingRenewalExistsError(existing.String())
		}
		if output.AmountCents, err = calculateOrderAmountCents(tenantPackage.MonthlyPriceCents, months); err != nil {
			return err
		}
		tenantName = tenant.Name
		_, err = pgmodel.PublicTX(ctx, tx, dao.TenantOrder).Data(do.TenantOrder{
			Id: output.OrderId, OrderNo: output.OrderNo, TenantId: tenantId, PackageId: tenantPackage.Id,
			Subject:     normalizeCommerceSubject(ctx, "", tenant.Name, tenantPackage.Name, months),
			AmountCents: output.AmountCents, Currency: normalizeCommerceCurrency(""), Months: months,
			Status: commerceOrderStatusPending, PayMethod: offlinePaymentProviderCode,
			OrderType: consts.TenantOrderTypeRenewal, CreatedBy: bizctx.UserID(ctx),
		}).Insert()
		return err
	})
	if isPendingRenewalConflict(err) {
		return nil, pendingRenewalExistsError("")
	}
	if err != nil {
		return nil, err
	}
	// 请求事务提交后再通知平台管理员：申请回滚时不能留下站内信，平台租户的写入也不能混进租户的请求事务。
	tenancy.AfterCommit(ctx, func(ctx context.Context) {
		notifyPlatformRenewalRequested(ctx, tenantId, tenantName, *output)
	})
	return output, nil
}

// TenantRenewalCancel 取消当前租户自己待支付的续费申请；其他租户的订单和平台建的订单一律按不存在处理。
func (s *Service) TenantRenewalCancel(ctx context.Context, orderId string) (*model.CommerceOrderPayOutput, error) {
	tenantId, err := currentRenewalTenant(ctx, "tenant.platform_tenant_cannot_cancel_renewal")
	if err != nil {
		return nil, err
	}
	var order struct {
		Id        string `json:"id"`
		Status    int    `json:"status"`
		OrderType string `json:"order_type"`
	}
	if err := pgmodel.Public(ctx, dao.TenantOrder).Fields("id, status, order_type").
		Where(do.TenantOrder{Id: orderId, TenantId: tenantId}).WhereNull("deleted_at").
		Scan(&order); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	switch {
	case order.Id == "" || order.OrderType != consts.TenantOrderTypeRenewal:
		return nil, inputerror.Invalid("commerce.renewal_order_not_found")
	case order.Status != commerceOrderStatusPending:
		return nil, inputerror.Invalid("commerce.renewal_cancel_pending_only")
	}
	// 与平台关单相同：官方渠道上可能已有这笔订单的交易，先关闭并确认渠道状态，渠道已付款时按付款确认。
	configs := make([]paymentProviderConfig, 0, len(officialPaymentProviderCodes))
	for _, code := range officialPaymentProviderCodes {
		cfg, err := paymentProviderConfigFromCtx(ctx, code)
		if err != nil {
			return nil, err
		}
		configs = append(configs, cfg)
	}
	return s.closeOrder(ctx, order.Id, configs)
}

func pendingRenewalExistsError(orderNo string) error {
	if orderNo == "" {
		return inputerror.Invalid("commerce.renewal_pending_exists")
	}
	return inputerror.Invalid("commerce.renewal_pending_exists_with_order", i18n.Params{"orderNo": orderNo})
}

func isPendingRenewalConflict(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == pendingRenewalUniqueIndex
}

// renewalNoticeRoleCodes 是接收续费申请站内信的平台内置角色。
var renewalNoticeRoleCodes = []string{consts.RoleCodePlatformSuperAdmin, consts.RoleCodePlatformAdmin}

// notifyPlatformRenewalRequested 给平台管理员发站内信，提醒核实线下到账后确认收款。失败只记日志：续费申请已经提交，
// 平台在商业化订单列表里仍能看到它。
func notifyPlatformRenewalRequested(ctx context.Context, tenantId, tenantName string, order model.TenantRenewalCreateOutput) {
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId})
	text := renewalRequestedNotice(tenantId, tenantName, order)
	err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		users, err := inbox.ActiveBuiltinRoleUsers(ctx, tx, consts.DefaultTenantId, renewalNoticeRoleCodes, time.Now().UTC()).Fields("u.id").Array()
		if err != nil {
			return err
		}
		for _, user := range users {
			key := fmt.Sprintf("tenant-renewal-order:%s:%d", order.OrderId, user.Int64())
			if err := noticeSvc.RecordSystemInbox(ctx, consts.DefaultTenantId, "system", key, user.Int64(), text); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		g.Log().Warningf(ctx, "租户续费申请通知平台失败 tenant=%s order=%s error=%s", tenantId, order.OrderId, safelog.DiagnosticError(err))
	}
}

// renewalRequestedNotice 是续费申请的站内信。申请人和接收人不是同一人：存编码和参数，读出时按查看人的语言渲染。
func renewalRequestedNotice(tenantId, tenantName string, order model.TenantRenewalCreateOutput) inbox.SystemText {
	return inbox.SystemText{TitleKey: "commerce.inbox_renewal_requested_title", ContentKey: "commerce.inbox_renewal_requested_content", Params: i18n.Params{
		"tenantName": tenantName, "tenantId": tenantId, "months": order.Months, "orderNo": order.OrderNo, "amount": formatCentsAsYuan(order.AmountCents),
	}}
}

func formatCentsAsYuan(cents int64) string {
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

var noticeSvc = notificationservice.NewNoticeService()
