package pgmodel

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/inputerror"
	"vogo/internal/test/pgtest"
)

// 页面上的大表列表总数只数到 ListTotalCap：超过时返回上限和「超过」，筛选后不到上限时照常是准确的数；
// 导出等不带标记的读取照旧数全。总数在调用方的事务里数，看得到事务里还没提交的行。
func TestListTotalCountsUpToTheCapPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	rows := ListTotalCap + 5
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		// 和业务代码一样先进入租户的数据范围（app.tenant_id 和指向本租户分区的 search_path）。
		if _, err := tx.Exec("SELECT set_config('app.tenant_id', $1, true)", tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(`SELECT set_config('search_path', quote_ident('t_' || left(encode(sha256(convert_to($1, 'UTF8')), 'hex'), 16)) || ', shared, public, pg_temp', true)`, tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO sys_log (id, tenant_id, title, username)
			SELECT n, $1, 'cap', CASE WHEN n <= 5 THEN 'needle' ELSE 'other' END FROM generate_series(1, $2::int) n`, tenantID, rows); err != nil {
			return err
		}
		all := func() *gdb.Model { return tx.Model("sys_log").Ctx(ctx).Where("tenant_id", tenantID) }

		total, capped, err := ListTotal(ctx, all())
		if err != nil || total != rows || capped {
			t.Errorf("without the page flag the total must be exact, got %d capped=%v err=%v", total, capped, err)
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
