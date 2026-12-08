package auditlog

import (
	"math"

	"github.com/gogf/gf/v2/database/gdb"
)

// deleteLogsInIDBatches 按主键从小到大分批删除日志。candidates 返回本次可能删除的记录（已限定租户和主键集合），
// deleteRange 在给定主键区间内删除真正要删除的记录并返回删除行数。
func deleteLogsInIDBatches(candidates func() *gdb.Model, deleteRange func(logIDRange) (int64, error)) (int64, error) {
	var deleted int64
	span := logIDRange{After: math.MinInt64}
	for {
		ids, err := candidates().Where("id > ?", span.After).OrderAsc("id").Limit(logDeleteBatchSize).Array("id")
		if err != nil {
			return deleted, err
		}
		if len(ids) == 0 {
			return deleted, nil
		}
		span.Through = ids[len(ids)-1].Int64()
		affected, err := deleteRange(span)
		if err != nil {
			return deleted, err
		}
		deleted += affected
		if len(ids) < logDeleteBatchSize {
			return deleted, nil
		}
		span.After = span.Through
	}
}

// logDeleteBatchSize 是清空、删除登录日志和操作日志时每批覆盖的记录数。每批先按主键顺序取出这么多条候选记录定出主键区间，
// 再只在区间内删除，单条语句扫描和删除的行数与租户日志总量无关，大租户清空时每条语句也能在请求语句超时内完成。
const logDeleteBatchSize = 5000

// logIDRange 是一批日志的主键区间 (After, Through]。
type logIDRange struct {
	After   int64
	Through int64
}
