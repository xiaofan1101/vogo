package tenancy

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/test/pgtest"
)

// errRollback 让测试事务回滚。
var errRollback = errors.New("rollback")

// 运行账号在租户事务里搜索时要能用上索引。以前分区也启用并强制了行级安全：PostgreSQL 只把 leakproof 的条件当索引条件，
// 关键字搜索的 ILIKE（三元组索引）、按对象查操作日志的 jsonb @>（GIN 索引）都用不上，
// 大租户只能全表扫（会员 500 万行时关键字搜索要几秒，操作日志按对象查超过 60 秒）。分区不启用行级安全以后，这些条件
// 照常走索引；经父表 shared.<表> 的查询仍受行级安全约束，看不到别的租户。
func TestTenantPartitionsLetTheAppRoleUseSearchIndexesPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	other := pgtest.NewTenant(t)
	ctx := context.Background()
	err := Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.Exec("SET LOCAL ROLE vogo_app"); err != nil {
			return err
		}
		// 测试库里几乎没有数据，规划器本来就会选顺序扫描；关掉它，看索引是不是「能用」。
		if _, err := tx.Exec("SET LOCAL enable_seqscan = off"); err != nil {
			return err
		}
		// 查询不带租户号：分区里只有本租户的行。分区启用行级安全时，数据库会自动加一条按租户号的过滤，规划器只会用租户号
		// 的普通索引、把搜索条件当过滤；分区不启用以后，能用的只剩搜索条件自己的索引。
		for _, c := range []struct{ index, query string }{
			{"idx_tenant_member_username_trgm", "SELECT id FROM tenant_member WHERE username ILIKE '%sweep%'"},
			{"idx_sys_log_target_ids", `SELECT id FROM sys_log WHERE target_ids @> '["1"]'::jsonb`},
		} {
			rows, err := tx.GetAll("EXPLAIN (FORMAT TEXT) " + c.query)
			if err != nil {
				return err
			}
			text := ""
			for _, row := range rows {
				text += row["QUERY PLAN"].String() + "\n"
			}
			if !strings.Contains(text, c.index) {
				t.Errorf("运行账号的查询要用上 %s：%s\n%s", c.index, c.query, text)
			}
		}
		visible, err := tx.GetValue("SELECT count(*) FROM shared.tenant_member WHERE tenant_id = $1", other)
		if err != nil {
			return err
		}
		if visible.Int() != 0 {
			t.Errorf("经父表查别的租户应该看不到任何行，看到了 %d 行", visible.Int())
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
}
