package dbmodel

import (
	"context"
	"time"
)

// DeleteInBatchesWithinBudget 反复执行 deleteBatch，直到某一批删除的行数少于 batchSize（已删完）、上下文取消或用完 budget；
// 上下文未取消时至少执行一批。每批由 deleteBatch 自己开一个独立的短事务，批与批之间不持有事务和行锁。
// 返回删除的总行数，以及是否已删完；没删完时由调用方记录告警，剩余数据留到下一轮。写法与任务中心历史数据清理相同。
func DeleteInBatchesWithinBudget(ctx context.Context, batchSize int, budget time.Duration, deleteBatch func() (int64, error)) (int64, bool, error) {
	deadline := time.Now().Add(budget)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, false, err
		}
		deleted, err := deleteBatch()
		if err != nil {
			return total, false, err
		}
		total += deleted
		if deleted < int64(batchSize) {
			return total, true, nil
		}
		if !time.Now().Before(deadline) {
			return total, false, nil
		}
	}
}
