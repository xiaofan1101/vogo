package dashboard

import (
	"context"
	"reflect"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 活跃趋势读汇总过的日子的按天计数，其余日子（今天、刚结束的一天）照旧数登录日志：汇总前后结果一样。没有登录的日子也写一行 0，
// 已汇总的日子不重算。日期都由数据库按自己的时区算，和趋势的日界线一致。
func TestLoginDailyCountMatchesTheLoginLogPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	ctx := context.Background()
	t.Cleanup(func() {
		for _, table := range []string{"shared.sys_login_log", "shared.sys_login_daily"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM "+table+" WHERE tenant_id=$1", tenant); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	for _, daysAgo := range []int{0, 0, 3, 3, 3, 5, 40} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_login_log (id, tenant_id, username, login_time)
			VALUES ($1, $2, 'daily', (CURRENT_DATE - $3::int)::timestamptz + INTERVAL '10 minutes')`, snowflake.GenID(), tenant, daysAgo); err != nil {
			t.Fatal(err)
		}
	}
	trend := func() []model.DashboardTrend {
		t.Helper()
		var result []model.DashboardTrend
		if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			var err error
			result, err = New().getTrendTx(ctx, tx, tenant, "sys_login_log", 29)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return result
	}
	refresh := func() {
		t.Helper()
		if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			return RefreshLoginDailyTx(ctx, tx, tenant)
		}); err != nil {
			t.Fatal(err)
		}
	}
	before := trend()
	if len(before) != 3 {
		t.Fatalf("the trend must have today, 3 and 5 days ago, got %+v", before)
	}
	refresh()
	rows, err := g.DB().GetAll(ctx, `SELECT stat_date, login_count, CURRENT_DATE - stat_date AS days_ago FROM shared.sys_login_daily WHERE tenant_id = $1 ORDER BY stat_date`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[int]int64{}
	for _, row := range rows {
		counts[row["days_ago"].Int()] = row["login_count"].Int64()
	}
	if len(rows) != loginDailyWindowDays || counts[3] != 3 || counts[4] != 0 || counts[5] != 1 {
		t.Fatalf("every finished day of the window needs a count (zero included), got %d rows %v", len(rows), counts)
	}
	if after := trend(); !reflect.DeepEqual(before, after) {
		t.Fatalf("the summarized trend must match the login log: before %+v after %+v", before, after)
	}
	if _, err := g.DB().Exec(ctx, `UPDATE shared.sys_login_daily SET login_count = 9 WHERE tenant_id = $1 AND stat_date = CURRENT_DATE - 3`, tenant); err != nil {
		t.Fatal(err)
	}
	refresh()
	if value, err := g.DB().GetValue(ctx, `SELECT login_count FROM shared.sys_login_daily WHERE tenant_id = $1 AND stat_date = CURRENT_DATE - 3`, tenant); err != nil || value.Int64() != 9 {
		t.Fatalf("a summarized day must not be recomputed, got %v err=%v", value, err)
	}
}
