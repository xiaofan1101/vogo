package tenancy

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
	"vogo/utility/batchids"
)

// Batch 对同一租户内的记录去重并按 ID 顺序处理，任一操作失败时回滚整批。
// apply 只能使用传入上下文中的事务，不能在事务提交前发送通知或调用外部服务。
func (s *sTenantScope) Batch(ctx context.Context, ids []int64, apply func(context.Context, int64) error) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return s.WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, _ gdb.TX) error {
		for _, id := range ids {
			if err := apply(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
}
