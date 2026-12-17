package commerce

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/batchids"
)

func platformBatchIDs(ctx context.Context, ids []string) ([]string, error) {
	if bizctx.TenantID(ctx) != consts.DefaultTenantId {
		return nil, inputerror.New(consts.CodeNoPermission, "tenancy.platform_only")
	}
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	return batchids.NormalizeStrings(ids)
}

// OrderBatchClose 在同一批次内使用同一份渠道配置。每笔订单复用单笔关单的验签、核款和并发保护。
func (s *sCommerce) OrderBatchClose(ctx context.Context, ids []string) ([]model.CommerceOrderBatchCloseItem, error) {
	ids, err := platformBatchIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return nil, gerror.New("批量关单不能在外层事务中调用支付渠道")
	}
	configs, err := orderCloseConfigs(ctx)
	if err != nil {
		return nil, err
	}
	return s.closeBatchOrders(ctx, ids, configs), nil
}

// 渠道请求无法随数据库事务回滚。只在两笔之间检查时间预算，留出最后一笔查单和履约的时间。
const batchCloseStartBudget = 90 * time.Second

func (s *sCommerce) closeBatchOrders(ctx context.Context, ids []string, configs []paymentProviderConfig) []model.CommerceOrderBatchCloseItem {
	deadline := time.Now().Add(batchCloseStartBudget)
	items := make([]model.CommerceOrderBatchCloseItem, 0, len(ids))
	for _, id := range ids {
		item := model.CommerceOrderBatchCloseItem{OrderId: id}
		var reason string
		if ctx.Err() != nil || time.Now().After(deadline) {
			reason = "commerce.batch_close_not_started"
		} else {
			result, err := s.closeOrder(ctx, id, configs)
			switch {
			case err != nil:
				msg, _ := inputerror.Message(err)
				switch msg.Key {
				case "commerce.order_paid_cannot_close":
					// 勾选后已收款，不再发起关单或重复履约。
					item.Status = commerceOrderStatusPaid
				case "commerce.order_not_found", "commerce.order_close_remote_open", "commerce.order_close_remote_failed", "commerce.order_close_amount_mismatch":
					reason = msg.Key
				default:
					reason = "common.internal_error"
					g.Log().Errorf(ctx, "批量关单失败 order=%s error=%s", id, safelog.DiagnosticError(err))
				}
			case result.Status == commerceOrderStatusClosed || result.Status == commerceOrderStatusPaid:
				item.Status = result.Status
			default:
				reason = "data.changed"
			}
		}
		if reason != "" {
			item.Reason = i18n.T(ctx, reason, nil)
		}
		operlog.Record(ctx, "commerce_order", "batch-close", id, nil, map[string]any{"status": item.Status, "reason": reason})
		items = append(items, item)
	}
	return items
}

// ContractBatchReview 仅提交审核。按 ID 顺序锁定并检查全批，避免覆盖并发审核、合同备注和历史审批信息。
func (s *sCommerce) ContractBatchReview(ctx context.Context, ids []string) error {
	ids, err := platformBatchIDs(ctx, ids)
	if err != nil {
		return err
	}
	var contracts []entity.TenantContract
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := pgmodel.PublicTX(ctx, tx, dao.TenantContract).Fields("id,status,attachment_id,attachment_url").
			WhereIn("id", ids).WhereNull("deleted_at").OrderAsc("id").LockUpdate().Scan(&contracts); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if len(contracts) != len(ids) {
			return inputerror.Invalid("commerce.contract_not_found")
		}
		for _, contract := range contracts {
			if contract.Status == commerceContractStatusReviewing || !canTransitCommerceContractStatus(contract.Status, commerceContractStatusReviewing) {
				return inputerror.Invalid("commerce.contract_transition_invalid")
			}
			if contract.AttachmentId == 0 && strings.TrimSpace(contract.AttachmentUrl) == "" {
				return inputerror.Invalid("commerce.contract_attachment_required")
			}
		}
		result, err := pgmodel.PublicTX(ctx, tx, dao.TenantContract).WhereIn("id", ids).WhereNull("deleted_at").
			Data(do.TenantContract{Status: commerceContractStatusReviewing, UpdatedBy: bizctx.UserID(ctx)}).Update()
		return pgmodel.RequireAffected(result, err, len(ids), "data.changed")
	})
	if err != nil {
		return err
	}
	for _, contract := range contracts {
		operlog.Record(ctx, "commerce_contract", "batch-review", contract.Id, map[string]any{"status": contract.Status}, map[string]any{"status": commerceContractStatusReviewing})
	}
	return nil
}
