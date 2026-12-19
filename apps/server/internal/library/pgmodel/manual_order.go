package pgmodel

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/inputerror"
)

// ManualOrder 的 group 必须已限定租户和业务分组。未传排序值时，编辑不写该列，新建放到末尾。
// 同时新增允许同值，读取时再用唯一键确定次序。不会为追加一行重写整组记录。
func ManualOrder(group *gdb.Model, value *int, create bool, limit int) (any, error) {
	if limit == 0 {
		limit = math.MaxInt32
	}
	if value != nil {
		if *value < 0 || *value > limit {
			return nil, inputerror.Invalid("list_filter.order_invalid")
		}
		return *value, nil
	}
	if !create {
		return nil, nil
	}
	last, err := group.Fields("sort").OrderDesc("sort").Limit(1).Value()
	if err != nil && !IsNoRows(err) {
		return nil, err
	}
	if last.Int() >= limit {
		return nil, inputerror.Invalid("list_filter.order_full")
	}
	return last.Int() + 1, nil
}

// 同一租户同一棵树的结构变更先取得独占锁（包括根节点、换上级、同步和恢复）。
// 拖动持有树共享锁和同级独占锁，不同父级仍可并行。锁在读行之前单独取得，等锁后重新读取当前顺序。
func LockTreeChange(ctx context.Context, tx gdb.TX, tenant, table string) error {
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "tree:"+tenant+":"+table)
	return err
}

const MaxOrderGroup = 1000

// Reorder 验证完整的同级集合和读取时的原顺序。调用方提供限定租户、父级的查询和业务校验。
func Reorder(ctx context.Context, tx gdb.TX, tenant, table string, pid int64, original, ids []int64,
	group *gdb.Model, check func(gdb.Record) error, save func(id int64, position int) error) error {
	changed := func() error { return inputerror.Invalid("data.changed") }
	if pid < 0 || len(ids) == 0 || len(ids) > MaxOrderGroup || len(original) != len(ids) {
		return changed()
	}
	key := "tree:" + tenant + ":" + table
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock_shared(hashtextextended($1,0))", key); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprintf("%s:%d", key, pid)); err != nil {
		return err
	}
	rows, err := group.Order("sort ASC,id ASC").Limit(MaxOrderGroup + 1).LockUpdate().All()
	if err != nil {
		return err
	}
	if len(rows) != len(ids) {
		return changed()
	}
	before := make([]int64, len(rows))
	positions := make(map[int64]int, len(ids))
	for i, id := range ids {
		if id <= 0 || positions[id] != 0 {
			return changed()
		}
		positions[id] = i + 1
	}
	for i, row := range rows {
		before[i] = row["id"].Int64()
		if positions[before[i]] == 0 {
			return changed()
		}
		if check != nil {
			if err := check(row); err != nil {
				return err
			}
		}
	}
	if !slices.Equal(before, original) {
		return changed()
	}
	for i, row := range rows {
		position := positions[before[i]]
		if row["sort"].Int() != position {
			if err := save(before[i], position); err != nil {
				return err
			}
		}
	}
	return nil
}
