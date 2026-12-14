package pgmodel

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// ListTotalCap 是页面上的大表列表精确数到的条数，也是能翻到的范围：日志、会员、文件这类一个租户就能有几百万行的表，
// 每次打开列表都把总数数完、或者翻到很深的页，耗时和这个租户的行数（或跳过的行数）成正比。超过时页面显示「10000+」，
// 只能翻看前 10000 条，更早的用时间等条件筛选。导出等要全量的读取不受限制（见 WithCappedListTotal）。
const ListTotalCap = 10000

type cappedListTotalKey struct{}

// WithCappedListTotal 标记这是给页面用的列表查询：总数只数到 ListTotalCap，翻页不超过 ListTotalCap 条。
// 列表接口在进入查询前调用；导出、后台任务复用同一个列表查询时不带这个标记，总数照旧数全。
func WithCappedListTotal(ctx context.Context) context.Context {
	return context.WithValue(ctx, cappedListTotalKey{}, true)
}

func listTotalCapped(ctx context.Context) bool {
	capped, _ := ctx.Value(cappedListTotalKey{}).(bool)
	return capped
}

// ListTotal 数列表的总数。上下文带 WithCappedListTotal 时最多数到 ListTotalCap 条：超过时返回 (ListTotalCap, true)，
// 只读到第 ListTotalCap+1 条就停，不把这个租户的行全数一遍。model 是列表的查询条件（不带排序和分页）。
func ListTotal(ctx context.Context, model *gdb.Model) (int, bool, error) {
	if !listTotalCapped(ctx) {
		total, err := model.Count()
		return total, false, err
	}
	// 子查询带上调用方的事务（ctx 里的事务）执行，和列表查询看到的是同一份数据。先复制一份再改字段和条数：
	// GoFrame 的模型默认会被修改，调用方数完总数还要用同一个模型查这一页。外层要 Unscoped：GoFrame 会从子查询文字里
	// 认出连表的别名，在外层再补一遍「未删除」条件，外层看不到这些表，语句就错了（子查询里自己的条件不受影响）。
	total, err := g.DB().Ctx(ctx).Model("(?) AS capped_list", model.Clone().Fields(gdb.Raw("1")).Limit(ListTotalCap+1)).Unscoped().Count()
	if err != nil {
		return 0, false, err
	}
	if total > ListTotalCap {
		return ListTotalCap, true, nil
	}
	return total, false, nil
}

// CheckListPage 拒绝翻到 ListTotalCap 条以后的页（只对带 WithCappedListTotal 的页面列表）：跳过的行越多越慢，
// 页面也只显示前 ListTotalCap 条。
func CheckListPage(ctx context.Context, page, pageSize int) error {
	if !listTotalCapped(ctx) || page < 1 || pageSize < 1 {
		return nil
	}
	if (page-1)*pageSize >= ListTotalCap {
		return inputerror.Invalid("common.list_page_beyond_cap", i18n.Params{"cap": ListTotalCap})
	}
	return nil
}
