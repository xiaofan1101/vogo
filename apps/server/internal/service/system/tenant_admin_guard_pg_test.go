package system

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
	"vogo/internal/service/system/protection"
	systemrole "vogo/internal/service/system/role"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

const (
	adminLockWaitTimeout = 5 * time.Second
	adminLockPollEvery   = 20 * time.Millisecond
	tenantAdminRealName  = "租户管理员回归"
)

// adminTenantSeed 是一个已提交的独立租户：两个账号都持有内置租户管理员角色。
// 并发用例需要多条连接看到同一份数据，不能放在会回滚的夹具事务里，结束时按租户清理。
type adminTenantSeed struct {
	tenant        string
	role          int64
	first, second int64
}

func (s adminTenantSeed) as(userId int64) context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{TenantID: s.tenant, UserID: userId, Username: s.username(userId)})
}

func (s adminTenantSeed) username(userId int64) string {
	return fmt.Sprintf("tenant_admin_%d", userId)
}

// dropRolesInput 编辑账号时只把角色清空，其余资料保持不变。
func (s adminTenantSeed) dropRolesInput(userId int64) *model.UserUpdateInput {
	return &model.UserUpdateInput{Id: userId, UserCreateInput: model.UserCreateInput{Username: s.username(userId), RealName: tenantAdminRealName, Status: consts.StatusEnabled, RoleIds: []int64{}}}
}

func seedTwoTenantAdmins(t *testing.T) adminTenantSeed {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	seed := adminTenantSeed{tenant: fmt.Sprintf("adm_%d", snowflake.GenID()%1e9), role: snowflake.GenID(), first: snowflake.GenID(), second: snowflake.GenID()}
	t.Cleanup(func() { deleteTenantRows(t, seed.tenant) })
	err := g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		if err := pgtest.CreateTenantTx(ctx, tx, seed.tenant); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, seed.tenant); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: seed.role, TenantId: seed.tenant, Name: "租户管理员", Code: consts.RoleCodeTenantAdmin, IsBuiltin: true, DataScope: systemaccess.DataScopeAll, Status: 1}).Insert(); err != nil {
			return err
		}
		for _, userId := range []int64{seed.first, seed.second} {
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: userId, TenantId: seed.tenant, Username: seed.username(userId), Password: "unusable-test-hash", RealName: tenantAdminRealName, Status: consts.StatusEnabled}).Insert(); err != nil {
				return err
			}
			if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: seed.tenant, UserId: userId, RoleId: seed.role}).Insert(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed tenant administrators: %v", err)
	}
	return seed
}

// deleteTenantRows 清理测试租户在各表留下的行；租户 ID 是随机生成的，不会删到其他数据。
func deleteTenantRows(t *testing.T, tenant string) {
	t.Helper()
	ctx := context.Background()
	tables, err := g.DB().GetArray(ctx, `SELECT quote_ident(c.table_schema) || '.' || quote_ident(c.table_name)
		FROM information_schema.columns c
		JOIN information_schema.tables tb ON tb.table_schema = c.table_schema AND tb.table_name = c.table_name AND tb.table_type = 'BASE TABLE'
		WHERE c.column_name = 'tenant_id' AND c.table_schema IN ('public', 'shared')`)
	if err != nil {
		t.Errorf("list tenant tables: %v", err)
		return
	}
	for _, table := range tables {
		if _, err := g.DB().Exec(ctx, "DELETE FROM "+table.String()+" WHERE tenant_id = $1", tenant); err != nil {
			t.Logf("cleanup %s: %v", table.String(), err)
		}
	}
	if _, err := g.DB().Exec(ctx, "DELETE FROM public.tenant WHERE id = $1", tenant); err != nil {
		t.Errorf("cleanup tenant: %v", err)
	}
}

// countSeedAdmins 数测试租户里仍然有效（启用、在有效期内、未锁定、未删除）且持有管理员角色的账号。
func countSeedAdmins(t *testing.T, seed adminTenantSeed) int {
	t.Helper()
	count, err := g.DB().GetValue(context.Background(), `SELECT count(DISTINCT u.id) FROM shared.admin_user u
		JOIN shared.admin_user_role ur ON ur.tenant_id = u.tenant_id AND ur.user_id = u.id AND ur.deleted_at IS NULL
		WHERE u.tenant_id = $1 AND u.deleted_at IS NULL AND ur.role_id = $2 AND u.status = 1
		AND (u.valid_from IS NULL OR u.valid_from <= NOW()) AND (u.valid_until IS NULL OR u.valid_until >= NOW())
		AND (u.locked_until IS NULL OR u.locked_until <= NOW())`, seed.tenant, seed.role)
	if err != nil {
		t.Fatalf("count tenant administrators: %v", err)
	}
	return count.Int()
}

// waitForAdvisoryLockWaiters 等到当前测试库里有 want 个会话在排队等待 advisory 锁。
func waitForAdvisoryLockWaiters(want int) bool {
	deadline := time.Now().Add(adminLockWaitTimeout)
	for time.Now().Before(deadline) {
		count, err := g.DB().GetValue(context.Background(), `SELECT count(*) FROM pg_locks l
			JOIN pg_database d ON d.oid = l.database
			WHERE d.datname = current_database() AND l.locktype = 'advisory' AND NOT l.granted`)
		if err == nil && count.Int() >= want {
			return true
		}
		time.Sleep(adminLockPollEvery)
	}
	return false
}

// 两个租户管理员同时移除对方的管理员角色：编辑账号和移出角色成员都先取同一把租户级授权锁，
// 排队执行；后执行的一方读到对方已提交的结果而被拒绝，租户至少留下一个管理员。
func TestConcurrentAdminRemovalsQueueOnTheTenantAdminLockPostgres(t *testing.T) {
	seed := seedTwoTenantAdmins(t)
	ctx := context.Background()
	hold, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hold.Exec("SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", systemguard.TenantGrantLockKey(seed.tenant)); err != nil {
		_ = hold.Rollback()
		t.Fatal(err)
	}
	verified := func(id int64) context.Context {
		var code string
		if err := tenancy.Service().WithTenantContext(seed.as(id), seed.tenant, func(ctx context.Context, tx gdb.TX) error {
			var err error
			code, err = bizfixture.EnableOperatorMfa(ctx, tx, seed.tenant, id)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		ctx, err := protection.Confirm(seed.as(id), code)
		if err != nil {
			t.Fatal(err)
		}
		ctx, _ = tenancy.WithAfterCommitHooks(ctx)
		return ctx
	}
	firstCtx, secondCtx := verified(seed.first), verified(seed.second)
	results := make(chan error, 2)
	go func() { results <- systemuser.Default().Update(firstCtx, seed.dropRolesInput(seed.second)) }()
	go func() {
		results <- systemrole.New().RemoveMembers(secondCtx, seed.role, []int64{seed.first})
	}()
	queued := waitForAdvisoryLockWaiters(2)
	if err := hold.Rollback(); err != nil {
		t.Errorf("release the held lock: %v", err)
	}
	first, second := <-results, <-results
	if !queued {
		t.Fatalf("editing an account and removing a role member must both wait on the tenant administrator lock; got %v and %v", first, second)
	}
	if (first == nil) == (second == nil) {
		t.Fatalf("exactly one of two mutual administrator removals may succeed, got %v and %v", first, second)
	}
	if remaining := countSeedAdmins(t, seed); remaining != 1 {
		t.Fatalf("the tenant must keep one effective administrator, got %d", remaining)
	}
}

// 已被停用的管理员仍在处理中的请求依然持有管理员角色：它移除最后一个有效管理员的每条路径都要在锁内重新数过并回滚。
func TestTheLastEffectiveTenantAdminCannotBeRemovedPostgres(t *testing.T) {
	seed := seedTwoTenantAdmins(t)
	if err := systemuser.Default().SetStatus(seed.as(seed.first), []int64{seed.second}, consts.StatusDisabled); err != nil {
		t.Fatalf("disabling another administrator while one remains must be allowed, got %v", err)
	}
	stale := seed.as(seed.second)
	attempts := []struct {
		name string
		run  func() error
	}{
		{name: "remove role member", run: func() error { return systemrole.New().RemoveMembers(stale, seed.role, []int64{seed.first}) }},
		{name: "edit roles", run: func() error { return systemuser.Default().Update(stale, seed.dropRolesInput(seed.first)) }},
		{name: "disable", run: func() error { return systemuser.Default().SetStatus(stale, []int64{seed.first}, consts.StatusDisabled) }},
		{name: "lock", run: func() error {
			return systemuser.Default().Lock(stale, seed.first, gtime.New(time.Now().Add(time.Hour)))
		}},
		{name: "delete", run: func() error { return systemuser.Default().Delete(stale, []int64{seed.first}) }},
	}
	for _, attempt := range attempts {
		if err := attempt.run(); err == nil || !strings.Contains(err.Error(), "至少保留一个") {
			t.Errorf("%s of the last effective administrator must be rejected, got %v", attempt.name, err)
		}
	}
	if remaining := countSeedAdmins(t, seed); remaining != 1 {
		t.Fatalf("the last effective administrator must be kept, got %d", remaining)
	}
}

// 管理员此刻有效、但有效期已设成稍后到期，到期后租户同样没有管理员：最后一个长期有效的管理员不能被设成会到期。
func TestTheLastLastingTenantAdminCannotBeGivenAnExpiryPostgres(t *testing.T) {
	seed := seedTwoTenantAdmins(t)
	expiring := func(userId int64) *model.UserUpdateInput {
		return &model.UserUpdateInput{Id: userId, UserCreateInput: model.UserCreateInput{Username: seed.username(userId), RealName: tenantAdminRealName, Status: consts.StatusEnabled, RoleIds: []int64{seed.role}, ValidUntil: gtime.New(time.Now().Add(time.Hour))}}
	}
	if err := systemuser.Default().Update(seed.as(seed.first), expiring(seed.second)); err != nil {
		t.Fatalf("giving another administrator an expiry while a lasting one remains must be allowed, got %v", err)
	}
	if err := systemuser.Default().Update(seed.as(seed.second), expiring(seed.first)); err == nil || !strings.Contains(err.Error(), "至少保留一个") {
		t.Fatalf("the last lasting administrator must not be given an expiry, got %v", err)
	}
}
