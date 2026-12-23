package pgmodel

import (
	"context"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
)

const largePageTestRows = 37

// 从列表开头、末尾、当前页三处取同一页，结果都和按页码从头数的一样：正序、倒序、时间全部相同（只靠编号区分）时也是。
func TestLargePageReturnsTheSameRowsFromEveryOriginPostgres(t *testing.T) {
	withPagedLogs(t, func(ctx context.Context, tx gdb.TX, tenantID string) {
		const size = 5
		for _, order := range []string{"l.created_at DESC, l.id DESC", "l.created_at ASC, l.id ASC", "l.id DESC", "l.title ASC, l.id DESC"} {
			all := pagedLogIDs(t, ctx, tx, tenantID, order, 1, largePageTestRows)
			if len(all) != largePageTestRows {
				t.Fatalf("%s: listed %d rows", order, len(all))
			}
			for page := 1; page <= largePageTestRows/size+2; page++ {
				start := min((page-1)*size, len(all))
				want := all[start:min(start+size, len(all))]
				positions := map[string]ListPosition{"开头": {}, "末尾": {KnownTotal: len(all)}}
				if start > 0 {
					positions["上一页末行"] = ListPosition{AnchorId: all[start-1], AnchorIndex: start - 1}
				}
				if start+size < len(all) {
					positions["下一页首行"] = ListPosition{AnchorId: all[start+size], AnchorIndex: start + size}
				}
				if start+size+7 < len(all) {
					positions["后面隔几行"] = ListPosition{AnchorId: all[start+size+7], AnchorIndex: start + size + 7}
				}
				for origin, position := range positions {
					if got := pagedLogIDs(t, WithListPosition(ctx, position), tx, tenantID, order, page, size); !slices.Equal(got, want) {
						t.Errorf("%s 第 %d 页从%s取 = %v, want %v", order, page, origin, got, want)
					}
				}
			}
		}
	})
}

// 看第 2 页时来了新记录：接着翻到第 3 页，拿到的是第 2 页后面那几条，不会把第 2 页的记录再列一遍。
func TestLargePageContinuesAfterTheCurrentRowWhenNewRowsArrivePostgres(t *testing.T) {
	withPagedLogs(t, func(ctx context.Context, tx gdb.TX, tenantID string) {
		const size, order = 5, "l.created_at DESC, l.id DESC"
		second := pagedLogIDs(t, ctx, tx, tenantID, order, 2, size)
		third := pagedLogIDs(t, ctx, tx, tenantID, order, 3, size)
		if _, err := tx.Exec(`INSERT INTO sys_log (id, tenant_id, title, username, created_at)
			SELECT 1000 + n, $1, 'new', 'other', now() + interval '1 day' FROM generate_series(1, 3) n`, tenantID); err != nil {
			t.Fatal(err)
		}

		got := pagedLogIDs(t, WithListPosition(ctx, ListPosition{AnchorId: second[size-1], AnchorIndex: 2*size - 1}), tx, tenantID, order, 3, size)

		if !slices.Equal(got, third) {
			t.Fatalf("the next page must continue after the current one, got %v, want %v", got, third)
		}
	})
}

// 当前页的那一行已被删除、或不在本次筛选范围里时，不能从它数，改从开头数；不能因此返回空页，也不能借它的位置探出范围外的记录。
func TestLargePageIgnoresAnAnchorOutsideTheListPostgres(t *testing.T) {
	withPagedLogs(t, func(ctx context.Context, tx gdb.TX, tenantID string) {
		const size, order = 5, "l.created_at DESC, l.id DESC"
		want := pagedLogIDs(t, ctx, tx, tenantID, order, 3, size)
		for name, anchor := range map[string]int64{"已删除": 999_999, "不在筛选范围": 2} {
			query := pagedLogs(ctx, tx, tenantID)
			if name == "不在筛选范围" {
				query = query.WhereNot("l.id", anchor)
				want = pagedLogIDsOf(t, query, order, 3, size)
			}
			positioned := query.Clone().Ctx(WithListPosition(ctx, ListPosition{AnchorId: anchor, AnchorIndex: 2*size - 1}))
			if got := pagedLogIDsOf(t, positioned, order, 3, size); !slices.Equal(got, want) {
				t.Errorf("%s：got %v, want %v", name, got, want)
			}
		}
	})
}

// 总数已经数准、不超过上限时先取出命中的行再排序：结果和按页码从头数的一样，不会顺着时间索引去找冷门条件的命中。
func TestLargePageSortsTheMatchedRowsWhenTheTotalIsExactPostgres(t *testing.T) {
	withPagedLogs(t, func(ctx context.Context, tx gdb.TX, tenantID string) {
		const size = 3
		for _, order := range []string{"l.created_at DESC, l.id DESC", "l.duration ASC NULLS FIRST, l.id ASC"} {
			for _, keyword := range []string{"needle", "missing"} {
				query := pagedLogs(ctx, tx, tenantID).Where("l.username", keyword)
				total, capped, err := ListTotal(ctx, query.Clone())
				if err != nil {
					t.Fatal(err)
				}
				for page := 1; page <= 3; page++ {
					matched, err := LargePage(query, "l.id", order, ListPage{Page: page, Size: size, Total: total, TotalCapped: capped})
					if err != nil {
						t.Fatal(err)
					}
					want := pagedLogIDsOf(t, query, order, page, size)
					if got := modelIDs(t, matched.Fields("l.id")); !slices.Equal(got, want) {
						t.Errorf("%s %s 第 %d 页 = %v, want %v", order, keyword, page, got, want)
					}
				}
			}
		}
	})
}

// withPagedLogs 在回滚的事务里准备 largePageTestRows 条操作日志，时间全部相同。
func withPagedLogs(t *testing.T, run func(ctx context.Context, tx gdb.TX, tenantID string)) {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	err := g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		if err := enterTenantWithLogsTx(tx, tenantID, largePageTestRows); err != nil {
			return err
		}
		run(ctx, tx, tenantID)
		return errRollbackListTotal
	})
	if err != errRollbackListTotal {
		t.Fatal(err)
	}
}

func pagedLogs(ctx context.Context, tx gdb.TX, tenantID string) *gdb.Model {
	return tx.Model("sys_log").Ctx(ctx).As("l").Where("l.tenant_id", tenantID)
}

func pagedLogIDs(t *testing.T, ctx context.Context, tx gdb.TX, tenantID, order string, page, size int) []int64 {
	t.Helper()
	return pagedLogIDsOf(t, pagedLogs(ctx, tx, tenantID), order, page, size)
}

func pagedLogIDsOf(t *testing.T, query *gdb.Model, order string, page, size int) []int64 {
	t.Helper()
	model, err := LargePage(query, "l.id", order, ListPage{Page: page, Size: size, TotalCapped: true})
	if err != nil {
		t.Fatal(err)
	}
	return modelIDs(t, model.Fields("l.id"))
}

func modelIDs(t *testing.T, model *gdb.Model) []int64 {
	t.Helper()
	values, err := model.Array()
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		ids = append(ids, value.Int64())
	}
	return ids
}
