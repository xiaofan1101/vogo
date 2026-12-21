package pgmodel

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/inputerror"
	"vogo/internal/test/pgtest"
)

// 页面上的大表列表总数只数到 ListTotalCap：超过时返回上限和「超过」，筛选后不到上限时照常是准确的数；
// 导出这类只要知道是否超限的读取数到上限加一条；不带标记的读取照旧数全。总数在调用方的事务里数，看得到事务里还没提交的行。
func TestListTotalCountsUpToTheCapPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	rows := ListTotalCap + 5
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := enterTenantWithLogsTx(tx, tenantID, rows); err != nil {
			return err
		}
		all := func() *gdb.Model { return tx.Model("sys_log").Ctx(ctx).Where("tenant_id", tenantID) }

		total, capped, err := ListTotal(ctx, all())
		if err != nil || total != rows || capped {
			t.Errorf("without the page flag the total must be exact, got %d capped=%v err=%v", total, capped, err)
		}
		// 导出只要知道是否超过上限：数到上限加一条就停。
		limitCtx := WithListTotalLimit(ctx, 100)
		total, capped, err = ListTotal(limitCtx, all())
		if err != nil || total != 101 || !capped {
			t.Errorf("a limited read must stop one row past the limit, got %d capped=%v err=%v", total, capped, err)
		}
		total, capped, err = ListTotal(limitCtx, all().Where("username", "needle"))
		if err != nil || total != 5 || capped {
			t.Errorf("a limited read under the limit must be exact, got %d capped=%v err=%v", total, capped, err)
		}
		// 列表服务可能再次声明页面上限。导出应能读取一万条后的下一页，并按导出阈值计数。
		exportCtx := WithCappedListTotal(WithListTotalLimit(ctx, 50_000))
		total, capped, err = ListTotal(exportCtx, all())
		if err != nil || total != rows || capped {
			t.Errorf("an export must include rows past the page cap, got %d capped=%v err=%v", total, capped, err)
		}
		if err := CheckListPage(exportCtx, ListTotalCap/100+1, 100); err != nil {
			t.Errorf("page past the UI cap should be available to exports: %v", err)
		}
		pageCtx := WithCappedListTotal(ctx)
		total, capped, err = ListTotal(pageCtx, all())
		if err != nil || total != ListTotalCap || !capped {
			t.Errorf("a page list must stop at the cap, got %d capped=%v err=%v", total, capped, err)
		}
		total, capped, err = ListTotal(pageCtx, all().Where("username", "needle"))
		if err != nil || total != 5 || capped {
			t.Errorf("a filtered page list under the cap must be exact, got %d capped=%v err=%v", total, capped, err)
		}
		// 连了带软删除的表时，GoFrame 给连表补的「未删除」条件只能出现在子查询里。
		joined := tx.Model("sys_log").As("l").Ctx(ctx).LeftJoin("admin_user u", "u.id = l.user_id AND u.tenant_id = l.tenant_id").
			Where("l.tenant_id", tenantID).Where("l.username", "needle")
		total, capped, err = ListTotal(pageCtx, joined)
		if err != nil || total != 5 || capped {
			t.Errorf("a joined page list must count inside the subquery, got %d capped=%v err=%v", total, capped, err)
		}
		return errRollbackListTotal
	})
	if err != errRollbackListTotal {
		t.Fatal(err)
	}
}

var errRollbackListTotal = inputerror.Internal("rollback")

// 封顶计数可以按给定的顺序取前 ListTotalCap+1 条（带时间下限时按时间倒序，命中都在最新数据里的筛选很快就数够）：
// 总数和不带顺序时一样。
func TestListTotalInOrderCountsTheSameAndOrdersOnlyTheCappedCountPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	rows := ListTotalCap + 5
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := enterTenantWithLogsTx(tx, tenantID, rows); err != nil {
			return err
		}
		all := func() *gdb.Model { return tx.Model("sys_log").Ctx(ctx).Where("tenant_id", tenantID) }
		pageCtx := WithCappedListTotal(ctx)
		var (
			total  int
			capped bool
		)
		statements, err := gdb.CatchSQL(pageCtx, func(ctx context.Context) error {
			var countErr error
			total, capped, countErr = ListTotalInOrder(ctx, all(), "created_at DESC")
			return countErr
		})
		if err != nil || total != ListTotalCap || !capped {
			t.Errorf("an ordered page count must stop at the cap, got %d capped=%v err=%v", total, capped, err)
		}
		if len(statements) != 1 || !strings.Contains(statements[0], `ORDER BY "created_at" DESC LIMIT 10001`) {
			t.Errorf("the capped count must take the first rows in the given order, got %q", statements)
		}
		total, capped, err = ListTotalInOrder(pageCtx, all().Where("username", "needle"), "created_at DESC")
		if err != nil || total != 5 || capped {
			t.Errorf("an ordered page count under the cap must be exact, got %d capped=%v err=%v", total, capped, err)
		}
		total, capped, err = ListTotalInOrder(ctx, all(), "created_at DESC")
		if err != nil || total != rows || capped {
			t.Errorf("without the page flag the ordered total must be exact, got %d capped=%v err=%v", total, capped, err)
		}
		return errRollbackListTotal
	})
	if err != errRollbackListTotal {
		t.Fatal(err)
	}
}

func TestOrderedPageKeepsScopeAndBreaksTiesPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := enterTenantWithLogsTx(tx, tenantID, 37); err != nil {
			return err
		}
		// 同一事务写入的 37 行时间相同。按用户过滤掉前五行，反复跨页取宽列。
		for _, direction := range []string{"ASC", "DESC"} {
			for _, page := range []int{4, 1, 2, 3, 4} {
				query := tx.Model("sys_log").Ctx(ctx).As("l").Where("l.tenant_id", tenantID).Where("l.username", "other")
				var rows []struct {
					Id    int
					Title string
				}
				if err := OrderedPage(query, "l.id", "l.created_at "+direction+", l.id "+direction, page, 10).
					Fields("l.id, l.title").Scan(&rows); err != nil {
					return err
				}
				offset := (page - 1) * 10
				if len(rows) != min(10, 32-offset) {
					t.Fatalf("page %d returned %d rows", page, len(rows))
				}
				for i, row := range rows {
					want := 6 + offset + i
					if direction == "DESC" {
						want = 37 - offset - i
					}
					if row.Id != want || row.Title != "cap" {
						t.Fatalf("%s page %d row %d = %+v, want id %d", direction, page, i, row, want)
					}
				}
			}
		}
		return errRollbackListTotal
	})
	if err != errRollbackListTotal {
		t.Fatal(err)
	}
}

// enterTenantWithLogsTx 和业务代码一样先进入租户的数据范围（app.tenant_id 和指向本租户分区的 search_path），
// 再写 rows 条操作日志，前 5 条的账号是 needle。
func enterTenantWithLogsTx(tx gdb.TX, tenantID string, rows int) error {
	if _, err := tx.Exec("SELECT set_config('app.tenant_id', $1, true)", tenantID); err != nil {
		return err
	}
	if _, err := tx.Exec(`SELECT set_config('search_path', quote_ident('t_' || left(encode(sha256(convert_to($1, 'UTF8')), 'hex'), 16)) || ', shared, public, pg_temp', true)`, tenantID); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO sys_log (id, tenant_id, title, username)
		SELECT n, $1, 'cap', CASE WHEN n <= 5 THEN 'needle' ELSE 'other' END FROM generate_series(1, $2::int) n`, tenantID, rows)
	return err
}

// 页面拿到封顶的列表后带 exactTotal 再请求一次：总数数全；数不完（超过 exactListTotalTimeout）停下，按封顶返回。
// 超时不能弄坏调用方的事务，超时设置也不能留给事务里后面的语句。
func TestExactListTotalCountsEverythingAndGivesUpAfterTheTimeoutPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	rows := ListTotalCap + 5
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := enterTenantWithLogsTx(tx, tenantID, rows); err != nil {
			return err
		}
		all := func() *gdb.Model { return tx.Model("sys_log").Ctx(ctx).Where("tenant_id", tenantID) }
		exactCtx := WithExactListTotal(WithCappedListTotal(ctx), true)

		total, capped, err := ListTotal(exactCtx, all())
		if err != nil || total != rows || capped {
			t.Errorf("an exact total must count every row, got %d capped=%v err=%v", total, capped, err)
		}
		total, capped, err = ListTotal(WithExactListTotal(ctx, true), all())
		if err != nil || total != rows || capped {
			t.Errorf("a list without the page flag counts everything anyway, got %d capped=%v err=%v", total, capped, err)
		}

		previous := exactListTotalTimeout
		exactListTotalTimeout = 50 * time.Millisecond
		defer func() { exactListTotalTimeout = previous }()
		// 每行睡 1 毫秒（pg_sleep 是易变函数，每行都执行），1 万多行要十几秒，远超 50 毫秒。
		slow := all().Where("pg_sleep(0.001)::text = ''")
		total, capped, err = ListTotal(exactCtx, slow)
		if err != nil || total != ListTotalCap || !capped {
			t.Errorf("an exact total past the timeout must fall back to the cap, got %d capped=%v err=%v", total, capped, err)
		}
		after, err := tx.GetValue("SELECT count(*) FROM sys_log WHERE tenant_id = $1 AND username = 'needle'", tenantID)
		if err != nil || after.Int() != 5 {
			t.Errorf("the transaction must stay usable after the timeout, got %v err=%v", after, err)
		}
		setting, err := tx.GetValue("SHOW statement_timeout")
		if err != nil || setting.String() != "0" {
			t.Errorf("the timeout must not stay on the transaction, got %q err=%v", setting.String(), err)
		}
		return errRollbackListTotal
	})
	if err != errRollbackListTotal {
		t.Fatal(err)
	}
}

// 页面列表只能翻到前 ListTotalCap 条：第一条落在上限之内的页可以翻，再往后的页拒绝并提示用条件缩小范围；导出等不受限制。
func TestCheckListPageStopsAtTheCap(t *testing.T) {
	pageCtx := WithCappedListTotal(context.Background())
	if err := CheckListPage(pageCtx, ListTotalCap/20, 20); err != nil {
		t.Fatalf("the last page inside the cap must be allowed: %v", err)
	}
	err := CheckListPage(pageCtx, ListTotalCap/20+1, 20)
	if message, ok := inputerror.Message(err); !ok || message.Key != "common.list_page_beyond_cap" {
		t.Fatalf("a page beyond the cap must be rejected with common.list_page_beyond_cap, got %v", err)
	}
	if err := CheckListPage(context.Background(), ListTotalCap, 100); err != nil {
		t.Fatalf("reads without the page flag must not be limited: %v", err)
	}
}
