package flowcenter

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/pgmodel"
	fm "vogo/internal/model/flowcenter"
)

// 流程实例列表按创建时间倒序，同一时间的按编号倒序。修复前写成 OrderDesc("i.created_at,i.id")，
// 只有编号是倒序、创建时间成了正序：最早的实例排在最前，也用不上 flow_instance_list_idx，只能取出全部命中的实例排序。
func TestFlowInstancesListNewestFirstPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := makeDefinition(ctx, f, "all")
		if e != nil {
			return e
		}
		base := time.Now().UTC().Truncate(time.Second)
		// 依次发起三个实例：第 1 个最晚创建，第 3 个和它同一时间、编号更大；第 2 个最早。
		offsets := []time.Duration{time.Hour, -time.Hour, time.Hour}
		ids := make([]int64, len(offsets))
		for index, offset := range offsets {
			if ids[index], e = startFixture(ctx, definition); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "UPDATE flow_instance SET created_at=$3 WHERE tenant_id=$1 AND id=$2", "default", ids[index], base.Add(offset)); e != nil {
				return e
			}
		}
		items, total, _, e := FlowCenter().Instances(ctx, fm.Query{View: "mine", DefinitionID: definition, Page: 1, PageSize: 20})
		if e != nil {
			return e
		}
		listed := make([]int64, 0, len(items))
		for _, item := range items {
			listed = append(listed, item.ID)
		}
		if want := []int64{ids[2], ids[0], ids[1]}; total != len(ids) || !slices.Equal(listed, want) {
			return fmt.Errorf("listed %v (total %d), want %v", listed, total, want)
		}
		return nil
	})
}

// 带关键字且命中不到列表上限时，先取出全部命中的编号再在其中按时间倒序取一页：结果、顺序、总数和不带这条捷径时一样，
// 没有命中时返回空页。
func TestFlowInstancesKeywordSearchListsMatchesNewestFirstPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := makeDefinition(ctx, f, "all")
		if e != nil {
			return e
		}
		base := time.Now().UTC().Truncate(time.Second)
		titles := []string{"差旅报销 甲", "采购申请", "差旅报销 乙"}
		ids := make([]int64, len(titles))
		for index, title := range titles {
			if ids[index], e = startFixture(ctx, definition); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "UPDATE flow_instance SET title=$3, created_at=$4 WHERE tenant_id=$1 AND id=$2",
				"default", ids[index], title, base.Add(time.Duration(index)*time.Minute)); e != nil {
				return e
			}
		}
		query := func(keyword string, page, pageSize int) ([]int64, int, error) {
			items, total, _, e := FlowCenter().Instances(pgmodel.WithCappedListTotal(ctx),
				fm.Query{View: "mine", DefinitionID: definition, Keyword: keyword, Page: page, PageSize: pageSize})
			listed := make([]int64, 0, len(items))
			for _, item := range items {
				listed = append(listed, item.ID)
			}
			return listed, total, e
		}
		first, total, e := query("差旅报销", 1, 1)
		if e != nil {
			return e
		}
		second, _, e := query("差旅报销", 2, 1)
		if e != nil {
			return e
		}
		if listed := append(first, second...); total != 2 || !slices.Equal(listed, []int64{ids[2], ids[0]}) {
			return fmt.Errorf("keyword pages listed %v (total %d), want %v", listed, total, []int64{ids[2], ids[0]})
		}
		none, total, e := query("没有这个词", 1, 20)
		if e != nil {
			return e
		}
		if total != 0 || len(none) != 0 {
			return fmt.Errorf("a keyword without matches listed %v (total %d)", none, total)
		}
		return nil
	})
}
