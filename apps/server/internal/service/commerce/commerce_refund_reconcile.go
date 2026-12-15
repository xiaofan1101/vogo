package commerce

import (
	"context"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

func refundQueryDelay(createdAt, now time.Time) time.Duration {
	if now.Sub(createdAt) < 5*time.Minute {
		return time.Minute
	}
	if now.Sub(createdAt) < 30*time.Minute {
		return 5 * time.Minute
	}
	if now.Sub(createdAt) < 2*time.Hour {
		return 10 * time.Minute
	}
	return 30 * time.Minute
}

func applyCommerceRefundResult(ctx context.Context, plan commerceRefundPlan, remote paymentProviderRefundResult) (string, error) {
	if err := validateRefundResult(plan, remote); err != nil {
		return "", err
	}
	var status string
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var row entity.TenantRefund
		query := pgmodel.PublicTX(ctx, tx, dao.TenantRefund).Where(do.TenantRefund{TenantId: plan.TenantId, Id: plan.Id})
		if err := query.Fields("id,order_id,amount_cents,status,provider,provider_trade_no,provider_refund_no,refunded_at,created_at").LockUpdate().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == "" || row.OrderId != plan.OrderId || row.AmountCents != plan.AmountCents || row.Provider != plan.Provider || row.ProviderTradeNo != remote.ProviderTradeNo || (row.ProviderRefundNo != "" && row.ProviderRefundNo != remote.ProviderRefundNo) {
			return paymentProviderRemoteError("commerce.refund_record_mismatch")
		}
		var err error
		status, err = nextCommerceRefundStatus(row.Status, remote.Status)
		if err != nil {
			return err
		}
		// Do not rewrite a terminal timestamp or other metadata on duplicates.
		if row.Status == commerceRefundSuccess || row.Status == commerceRefundClosed {
			return nil
		}
		now := time.Now().UTC()
		data := do.TenantRefund{Status: status, ProviderRefundNo: remote.ProviderRefundNo, LastQueryAt: gtime.New(now), LastErrorCode: "", NextQueryAt: gtime.New(now.Add(refundQueryDelay(plan.CreatedAt, now)))}
		if status == commerceRefundSuccess {
			data.RefundedAt = gtime.New(remote.SuccessAt)
		}
		result, err := pgmodel.PublicTX(ctx, tx, dao.TenantRefund).Where(do.TenantRefund{TenantId: plan.TenantId, Id: plan.Id, Status: row.Status}).Data(data).Update()
		if err != nil {
			return err
		}
		return requireSingleCommerceRow(result, "退款状态已变化，请重新查询")
	})
	return status, err
}

func loadCommerceRefundPlan(ctx context.Context, tx gdb.TX, tenantID, refundID string) (commerceRefundPlan, error) {
	var plan commerceRefundPlan
	query := pgmodel.Public(ctx, dao.TenantRefund)
	if tx != nil {
		query = pgmodel.PublicTX(ctx, tx, dao.TenantRefund)
	}
	err := query.As("r").
		InnerJoin("public.tenant_order o", "o.id=r.order_id AND o.tenant_id=r.tenant_id").
		Where("r.tenant_id", tenantID).Where("r.id", refundID).
		Fields("r.id,r.tenant_id,r.order_id,r.amount_cents,r.reason,r.status,r.provider,r.provider_trade_no,r.provider_refund_no,r.created_at,o.order_no,o.currency,o.amount_cents AS order_amount_cents").Scan(&plan)
	if err != nil && !pgmodel.IsNoRows(err) {
		return plan, err
	}
	if plan.Id == "" {
		return plan, paymentProviderRemoteError("commerce.refund_or_order_not_found")
	}
	return plan, nil
}

func acceptWechatRefundNotification(ctx context.Context, remote paymentProviderRefundResult) error {
	// Only a verified and decrypted platform notification reaches this lookup.
	// Resolve the owning tenant from the immutable refund + order identifiers;
	// every subsequent read/write explicitly includes that tenant.
	var locator struct{ TenantId string }
	err := pgmodel.Public(ctx, dao.TenantRefund).As("r").
		InnerJoin("public.tenant_order o", "o.id=r.order_id AND o.tenant_id=r.tenant_id").
		Where("r.id", remote.RefundNo).Where("r.provider", "wechat_pay").
		Where("r.provider_trade_no", remote.ProviderTradeNo).Where("o.order_no", remote.OrderNo).
		Fields("r.tenant_id").Scan(&locator)
	if err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if locator.TenantId == "" {
		return paymentProviderRemoteError("commerce.wechat_refund_notify_local_mismatch")
	}
	plan, err := loadCommerceRefundPlan(ctx, nil, locator.TenantId, remote.RefundNo)
	if err != nil {
		return err
	}
	_, err = applyCommerceRefundResult(ctx, plan, remote)
	return err
}

// The due time is also a short query lease. Querying is read-only at the provider;
// a crash is recovered when it expires, and duplicate results are idempotent.
func claimCommerceRefundQueries(ctx context.Context, limit int) ([]commerceRefundPlan, error) {
	var plans []commerceRefundPlan
	limit = min(max(limit, 1), 5)
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var rows []entity.TenantRefund
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantRefund).Where(do.TenantRefund{Provider: "wechat_pay"}).WhereIn("status", []string{commerceRefundPending, commerceRefundProcessing, commerceRefundAbnormal}).WhereLTE("next_query_at", gtime.Now()).Fields("id,tenant_id").Order("next_query_at,id").Limit(limit).Lock("FOR UPDATE SKIP LOCKED").Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			plan, err := loadCommerceRefundPlan(ctx, tx, row.TenantId, row.Id)
			if err != nil {
				return err
			}
			result, err := pgmodel.PublicTX(ctx, tx, dao.TenantRefund).Where(do.TenantRefund{TenantId: row.TenantId, Id: row.Id}).Data(do.TenantRefund{NextQueryAt: gtime.New(time.Now().Add(2 * time.Minute))}).Update()
			if err != nil {
				return err
			}
			if err = requireSingleCommerceRow(result, "退款查询领取失败"); err != nil {
				return err
			}
			plans = append(plans, plan)
		}
		return nil
	})
	return plans, err
}

func reconcileCommerceRefunds(ctx context.Context, limit int) (checked, failed int, err error) {
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return 0, 0, gerror.New("退款查询不能运行在数据库事务内")
	}
	plans, err := claimCommerceRefundQueries(ctx, limit)
	if err != nil {
		return 0, 0, err
	}
	for _, plan := range plans {
		checked++
		child, cancel := context.WithTimeout(ctx, 20*time.Second)
		queryErr := queryCommerceRefund(child, plan)
		cancel()
		if queryErr == nil {
			continue
		}
		failed++
		g.Log().Warningf(ctx, "查询微信退款失败 refund_id=%s error=%s", plan.Id, safelog.DiagnosticError(queryErr))
		finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		result, updateErr := pgmodel.Public(finishCtx, dao.TenantRefund).Where(do.TenantRefund{TenantId: plan.TenantId, Id: plan.Id}).WhereIn("status", []string{commerceRefundPending, commerceRefundProcessing, commerceRefundAbnormal}).Data(do.TenantRefund{LastQueryAt: gtime.Now(), LastErrorCode: "provider_query_failed", NextQueryAt: gtime.New(time.Now().Add(refundQueryDelay(plan.CreatedAt, time.Now())))}).Update()
		finishCancel()
		if updateErr != nil {
			return checked, failed, updateErr
		}
		affected, updateErr := result.RowsAffected()
		if updateErr != nil {
			return checked, failed, updateErr
		}
		// Zero rows is expected when a callback finalized the refund while the
		// query was in flight; the query failure must not overwrite that result.
		if affected < 0 || affected > 1 {
			return checked, failed, gerror.New("退款查询状态写入数量异常")
		}
	}
	return checked, failed, nil
}

func queryCommerceRefund(ctx context.Context, plan commerceRefundPlan) error {
	cfg, err := paymentProviderConfigFromCtx(ctx, plan.Provider)
	if err != nil {
		return err
	}
	// Disabling new payments must not prevent an already accepted refund from
	// reaching a known final state; query using the retained channel credentials.
	remote, err := queryWechatPayRefund(ctx, cfg, plan.Id)
	if err != nil {
		return err
	}
	_, err = applyCommerceRefundResult(ctx, plan, remote)
	return err
}

var commerceRefundWorkerOnce sync.Once

func (s *sCommerce) StartRefundReconciler(ctx context.Context) {
	commerceRefundWorkerOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if _, _, err := reconcileCommerceRefunds(ctx, 5); err != nil {
						g.Log().Warningf(ctx, "退款查询任务失败 error=%s", safelog.DiagnosticError(err))
					}
				}
			}
		}()
	})
}
