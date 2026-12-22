package pgmodel

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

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
	// 导出复用列表服务，调用方已经给出了独立的行数限制，不能再套页面的翻页上限。
	if limit, ok := ctx.Value(listTotalLimitKey{}).(int); ok && limit >= 0 {
		return ctx
	}
	return context.WithValue(ctx, cappedListTotalKey{}, true)
}

func listTotalCapped(ctx context.Context) bool {
	capped, _ := ctx.Value(cappedListTotalKey{}).(bool)
	return capped
}

// ExactListTotalTimeout 是页面要真实总数时最多数多久。数不完就停下，按封顶返回（页面仍显示「10000+」）。
const ExactListTotalTimeout = 10 * time.Second

// exactListTotalTimeout 是实际用的超时，测试里改短。
var exactListTotalTimeout = ExactListTotalTimeout

type exactListTotalKey struct{}

// WithExactListTotal 标记这次列表请求要真实总数：页面拿到封顶的列表（totalCapped）后，带 exactTotal=true 再请求一次
// 同样的条件，总数数全，最多数 ExactListTotalTimeout。只对带 WithCappedListTotal 的列表起作用；翻页限制不变。
// 列表接口在控制器里按请求的 exactTotal 调用。
func WithExactListTotal(ctx context.Context, exact bool) context.Context {
	if !exact {
		return ctx
	}
	return context.WithValue(ctx, exactListTotalKey{}, true)
}

func exactListTotalRequested(ctx context.Context) bool {
	exact, _ := ctx.Value(exactListTotalKey{}).(bool)
	return exact
}

type listTotalLimitKey struct{}

// WithListTotalLimit 标记这次读取只需要知道总数是否超过 limit（例如导出不超过 5 万行）：总数最多数到 limit+1 条，
// 超过时返回 (limit+1, true)，调用方照旧按「总数 > limit」判断超限，不用把这个租户的行全数一遍。
func WithListTotalLimit(ctx context.Context, limit int) context.Context {
	return context.WithValue(ctx, listTotalLimitKey{}, limit)
}

// ListTotal 数列表的总数。上下文带 WithCappedListTotal 时最多数到 ListTotalCap 条：超过时返回 (ListTotalCap, true)，
// 只读到第 ListTotalCap+1 条就停，不把这个租户的行全数一遍；带 WithListTotalLimit 时最多数到 limit+1 条（见它的说明）；
// 都不带时数全。model 是列表的查询条件（不带排序和分页）。
func ListTotal(ctx context.Context, model *gdb.Model) (int, bool, error) {
	return ListTotalInOrder(ctx, model, "")
}

// ListTotalInOrder 和 ListTotal 一样，只是数到上限就停的计数（页面封顶、WithListTotalLimit）按 order 取前几条；数全时不排序。
// 只给命中集中在 order 前头的筛选用，例如按上传时间倒序数「最近 7 天」的文件：不带顺序时数据库常选顺序扫描，从最旧的
// 数据扫起，扫过几百万行才凑够 10001 条（1000 万档附件 7 天内常见词 1622 毫秒，按时间倒序 43 毫秒）。命中分散时
// 按顺序走索引反而要把整个租户走一遍（同一列表不带时间范围、中频词从 38 毫秒变成 4 秒），所以不给所有列表默认加。
func ListTotalInOrder(ctx context.Context, model *gdb.Model, order string) (int, bool, error) {
	if listTotalCapped(ctx) && exactListTotalRequested(ctx) {
		return exactListTotal(ctx, model)
	}
	if listTotalCapped(ctx) {
		total, err := countUpTo(ctx, model, ListTotalCap+1, order)
		if err != nil {
			return 0, false, err
		}
		if total > ListTotalCap {
			return ListTotalCap, true, nil
		}
		return total, false, nil
	}
	if limit, ok := ctx.Value(listTotalLimitKey{}).(int); ok && limit >= 0 {
		total, err := countUpTo(ctx, model, limit+1, order)
		return total, err == nil && total > limit, err
	}
	total, err := model.Count()
	return total, false, err
}

// countUpTo 数列表的行数，最多数到 n 条，order 不为空时按它取前 n 条。子查询带上调用方的事务（ctx 里的事务）执行，
// 和列表查询看到的是同一份数据。先复制一份再改字段和条数：GoFrame 的模型默认会被修改，调用方数完总数还要用同一个模型
// 查这一页。外层要 Unscoped：GoFrame 会从子查询文字里认出连表的别名，在外层再补一遍「未删除」条件，外层看不到这些表，
// 语句就错了（子查询里自己的条件不受影响）。
func countUpTo(ctx context.Context, model *gdb.Model, n int, order string) (int, error) {
	capped := model.Clone().Fields(gdb.Raw("1"))
	if order != "" {
		capped = capped.Order(order)
	}
	return g.DB().Ctx(ctx).Model("(?) AS capped_list", capped.Limit(n)).Unscoped().Count()
}

// exactListTotalSavePoint 是数真实总数前建的保存点：语句超时会让事务进入出错状态，回滚到这里事务就能接着用。
const exactListTotalSavePoint = "vogo_exact_list_total"

// sqlStateQueryCanceled 是 statement_timeout 到点时数据库报的错误码。
const sqlStateQueryCanceled = "57014"

// exactListTotal 数全列表的总数，最多数 exactListTotalTimeout；超时返回 (ListTotalCap, true)，和封顶时一样。
// 超时用数据库的 statement_timeout，不用 context：lib/pq 取消查询后会把连接标成坏的，事务就没法接着用了。
// 在保存点里 SET LOCAL，数完不管成没成功都回滚到保存点，超时设置不留给事务里后面的语句。调用方的事务在 ctx 里；
// 没有事务时自己开一个（SET LOCAL 只在事务里有效）。
func exactListTotal(ctx context.Context, model *gdb.Model) (int, bool, error) {
	if tx := gdb.TXFromCtx(ctx, g.DB().GetGroup()); tx != nil {
		return exactListTotalTx(ctx, tx, model)
	}
	var (
		total    int
		timedOut bool
		countErr error
	)
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		total, timedOut, countErr = exactListTotalTx(ctx, tx, model)
		return countErr
	})
	return total, timedOut, err
}

func exactListTotalTx(ctx context.Context, tx gdb.TX, model *gdb.Model) (int, bool, error) {
	if err := tx.SavePoint(exactListTotalSavePoint); err != nil {
		return 0, false, err
	}
	total, countErr := func() (int, error) {
		timeout := fmt.Sprintf("SET LOCAL statement_timeout = %d", exactListTotalTimeout.Milliseconds())
		if _, err := tx.Exec(timeout); err != nil {
			return 0, err
		}
		return tx.Ctx(ctx).Model("(?) AS exact_list", model.Clone().Fields(gdb.Raw("1"))).Unscoped().Count()
	}()
	if err := tx.RollbackTo(exactListTotalSavePoint); err != nil {
		return 0, false, errors.Join(countErr, err)
	}
	if countErr == nil {
		return total, false, nil
	}
	var pqErr *pq.Error
	if errors.As(countErr, &pqErr) && string(pqErr.Code) == sqlStateQueryCanceled && ctx.Err() == nil {
		return ListTotalCap, true, nil
	}
	return 0, false, countErr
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

// OrderedPage 在一条 SQL 内先对主键和排序键分页，只取本页的详情列，避免把大段文本、JSON 等一起排序写入临时文件。
// 传入已限定租户和数据范围、每个主键只有一行的查询。字段投影放在返回值上，内外层按相同的唯一顺序取数。
func OrderedPage(query *gdb.Model, key, order string, page, size int) *gdb.Model {
	ids := query.Clone().Fields(key).Order(order).Page(page, size)
	return query.WhereIn(key, ids).Order(order)
}
