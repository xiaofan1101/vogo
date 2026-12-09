package dashboard

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/container/gvar"
	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// onlineCountWaitTimeout 是等统计走到在线会话计数的最长时间。
const onlineCountWaitTimeout = 10 * time.Second

// insertDashboardActivity 给租户提交 users 个后台账号和 logins 条今天的登录日志，测试结束时删除。
// 登录时间是「今天」中午：和统计用同一个日期字符串、由数据库按同一时区解释，不受测试机和数据库时区不同的影响。
func insertDashboardActivity(t *testing.T, tenant string, users, logins int) {
	t.Helper()
	ctx := context.Background()
	t.Cleanup(func() {
		for _, table := range []string{"shared.sys_login_log", "shared.admin_user"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM "+table+" WHERE tenant_id=$1", tenant); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	for range users {
		id := snowflake.GenID()
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, status)
			VALUES ($1, $2, $3, 'unusable-test-hash', '看板统计', 1)`, id, tenant, fmt.Sprintf("dashboard_%d", id)); err != nil {
			t.Fatal(err)
		}
	}
	today := time.Now().Format("2006-01-02")
	for range logins {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_login_log (id, tenant_id, user_id, username, login_time)
			VALUES ($1, $2, 0, 'dashboard', $3::date + interval '12 hours')`, snowflake.GenID(), tenant, today); err != nil {
			t.Fatal(err)
		}
	}
}

func trendTotal(trend []model.DashboardTrend) int {
	total := 0
	for _, day := range trend {
		total += day.Count
	}
	return total
}

// 看板的用户总数、注册趋势、今日登录数和活跃趋势只统计本租户：另一个租户的账号和登录日志都不算进来。
// 统计查的是所有租户共用的表，防的是漏写租户条件后把别的租户的数据一起数进去。
func TestDashboardCountsOnlyTheTenantsOwnUsersAndLoginsPostgres(t *testing.T) {
	tenant, other := pgtest.NewTenant(t), pgtest.NewTenant(t)
	insertDashboardActivity(t, tenant, 2, 3)
	insertDashboardActivity(t, other, 4, 5)

	stats, err := Dashboard().GetStats(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant}))
	if err != nil {
		t.Fatal(err)
	}
	if stats.Overview.UserTotal != 2 {
		t.Errorf("user total = %d, want the tenant's 2 users", stats.Overview.UserTotal)
	}
	if total := trendTotal(stats.RegisterTrend); total != 2 {
		t.Errorf("registration trend counts %d users, want the tenant's 2 users", total)
	}
	if stats.Overview.TodayLoginCount != 3 {
		t.Errorf("today's login count = %d, want the tenant's 3 logins", stats.Overview.TodayLoginCount)
	}
	if total := trendTotal(stats.ActiveTrend); total != 3 {
		t.Errorf("activity trend counts %d logins, want the tenant's 3 logins", total)
	}
}

// blockingOnlineCount 让统计租户在线会话的 Redis 命令停住，直到 release 关闭；其他命令照常执行。
type blockingOnlineCount struct {
	gredis.Adapter
	tenant  string
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (a *blockingOnlineCount) Do(ctx context.Context, command string, args ...any) (*gvar.Var, error) {
	if strings.EqualFold(command, "EVAL") && strings.Contains(fmt.Sprint(args...), a.tenant) {
		a.once.Do(func() { close(a.entered) })
		<-a.release
	}
	return a.Adapter.Do(ctx, command, args...)
}

// 看板的数据库统计在一个短租户事务里做完、提交后，才去 Redis 统计在线会话：Redis 命令停住期间，本库没有停在事务中的会话。
// 防的是把 Redis 扫描放进数据库事务，Redis 慢的时候一直占着数据库连接和事务。
func TestDashboardCountsOnlineSessionsAfterTheDatabaseTransactionPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	redis := g.Redis()
	blocking := &blockingOnlineCount{Adapter: redis.GetAdapter(), tenant: tenant, entered: make(chan struct{}), release: make(chan struct{})}
	redis.SetAdapter(blocking)
	t.Cleanup(func() { redis.SetAdapter(blocking.Adapter) })

	done := make(chan error, 1)
	go func() {
		_, err := Dashboard().GetStats(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant}))
		done <- err
	}()
	select {
	case <-blocking.entered:
	case err := <-done:
		t.Fatalf("the dashboard finished without counting online sessions: %v", err)
	case <-time.After(onlineCountWaitTimeout):
		close(blocking.release)
		t.Fatal("the dashboard never counted online sessions")
	}
	sessions, err := g.DB().GetAll(context.Background(), `SELECT pid, left(query, 160) AS query FROM pg_stat_activity
		WHERE datname = current_database() AND pid <> pg_backend_pid() AND state LIKE 'idle in transaction%'`)
	close(blocking.release)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 0 {
		t.Errorf("no session may wait inside a transaction while Redis counts online sessions, got %v", sessions.List())
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
