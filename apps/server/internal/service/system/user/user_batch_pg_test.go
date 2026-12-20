package user

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	systemguard "vogo/internal/service/system/guard"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func createBatchUsers(ctx context.Context, f bizfixture.Fixture, count int) ([]int64, error) {
	ids := make([]int64, 0, count)
	for index := range count {
		name := fmt.Sprintf("batch_user_%d_%d", snowflake.GenID(), index)
		if err := Default().Create(ctx, &model.UserCreateInput{Username: name, Password: "BatchUser-9274!", RealName: "批量", Status: 1, RoleIds: []int64{f.Role}}); err != nil {
			return nil, err
		}
		id, err := dao.AdminUser.Ctx(ctx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Username: name}).Fields("id").Value()
		if err != nil {
			return nil, err
		}
		ids = append(ids, id.Int64())
	}
	return ids, nil
}

// 批量改部门与逐个编辑一样：账号与人员主部门同步，旧会话失效，并受字段权限约束。
func TestBatchDeptChangeFollowsUserEditRulesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ids, err := createBatchUsers(ctx, f, 2)
		if err != nil {
			return err
		}
		before, err := systemsession.EnsureSessionVersionTx(ctx, tx, consts.DefaultTenantId, systemsession.SessionPrincipalAdmin, ids[0])
		if err != nil {
			return err
		}
		if err := Default().SetDept(ctx, ids, 2); err != nil {
			return err
		}
		for _, id := range ids {
			var row struct {
				DeptId  int64 `json:"dept_id"`
				Primary int64 `json:"primary_dept_id"`
			}
			if err := tx.Ctx(ctx).GetScan(&row, `SELECT u.dept_id, e.primary_dept_id FROM admin_user u JOIN admin_employee e ON e.tenant_id=u.tenant_id AND e.user_id=u.id WHERE u.id=$1`, id); err != nil {
				return err
			}
			if row.DeptId != 2 || row.Primary != 2 {
				return fmt.Errorf("user %d must move to the department in both places, got %+v", id, row)
			}
		}
		after, err := systemsession.EnsureSessionVersionTx(ctx, tx, consts.DefaultTenantId, systemsession.SessionPrincipalAdmin, ids[0])
		if err != nil || after == before {
			return fmt.Errorf("moving accounts must expire their sessions: %v", err)
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:user:list", "system:user:edit"}); err != nil {
			return err
		}
		role, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Fields("role_id").Value()
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: role.Int64()}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"system:user.deptId:readonly"})}).Update(); err != nil {
			return err
		}
		if err := Default().SetDept(ctx, ids, 3); err == nil || !strings.Contains(err.Error(), "deptId") {
			return fmt.Errorf("a manager who cannot edit the department must not move accounts in bulk, got %v", err)
		}
		return nil
	})
}

// 批量重置密码对每个账号都按单个重置的规则处理。
func TestBatchPasswordResetPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 「重置后强制改密」默认关闭（新装系统偏宽松），这里打开，验证重置后必须修改。
		if err := systemconfig.New().UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{TenantId: consts.DefaultTenantId, Key: "security.password.forceChangeOnReset", Value: "true", Name: "重置后强制改密", Group: "security", Type: "boolean"}); err != nil {
			return err
		}
		ids, err := createBatchUsers(ctx, f, 2)
		if err != nil {
			return err
		}
		hashes, err := dao.AdminUser.Ctx(ctx).TX(tx).WhereIn("id", ids).Fields("password").Array()
		if err != nil {
			return err
		}
		if err := Default().ResetPassword(ctx, ids, "BatchReset-8642!", ""); err != nil {
			return err
		}
		rows, err := dao.AdminUser.Ctx(ctx).TX(tx).WhereIn("id", ids).Fields("password,must_change_password").All()
		if err != nil {
			return err
		}
		for index, row := range rows {
			if row["password"].String() == hashes[index].String() || !row["must_change_password"].Bool() {
				return fmt.Errorf("every selected account must get the new password and change it at next sign-in, got %v", row)
			}
		}
		if err := Default().ResetPassword(ctx, ids, "short", ""); err == nil {
			return fmt.Errorf("the password policy must still apply")
		}
		return nil
	})
}

const (
	// lockQueueTimeout 是等另一方排到锁后面的最长时间。
	lockQueueTimeout = 10 * time.Second
	// lockQueuePollInterval 是查询锁等待情况的间隔。
	lockQueuePollInterval = 20 * time.Millisecond
	// seededPlatformAdminId 是初始化脚本建的平台超级管理员账号。
	seededPlatformAdminId = 1
	// seededTechnologyDeptId 是初始化脚本在平台建的「技术部」。
	seededTechnologyDeptId = 2
)

// waitUntilQueuedBehind 等到有会话排在 holder 会话持有的锁后面（返回 true），或者 done 先结束（返回 false）。
// 轮询走事务外的连接：在持锁的事务里查 pg_stat_activity 只会反复读到事务开始时的快照。
func waitUntilQueuedBehind(ctx context.Context, holder int, done <-chan struct{}) (bool, error) {
	deadline := time.Now().Add(lockQueueTimeout)
	for time.Now().Before(deadline) {
		select {
		case <-done:
			return false, nil
		default:
		}
		waiters, err := g.DB().GetValue(ctx, "SELECT count(*) FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))", holder)
		if err != nil {
			return false, err
		}
		if waiters.Int() > 0 {
			return true, nil
		}
		time.Sleep(lockQueuePollInterval)
	}
	return false, errors.New("the contender neither queued behind the held lock nor finished")
}

// holdSuperAdminRoleThenLockAccount 按删除、停用、重置密码的顺序加锁：在一个平台事务里先锁平台超级管理员角色，
// 等 contender 排到这把锁后面（或者它没等就做完了），再立即（NOWAIT）锁账号行，然后提交。contender 若先锁了账号
// 再去等角色锁，NOWAIT 会报错，现实中就是两个事务各拿一把锁互相等待的死锁。
// 返回 contender 是否排队等过角色锁、contender 的结果和持锁事务的错误。
func holdSuperAdminRoleThenLockAccount(ctx context.Context, userId int64, contender func() error) (queued bool, contenderErr, err error) {
	done := make(chan struct{})
	started := false
	err = tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(txCtx context.Context, tx gdb.TX) error {
		if _, err := systemguard.LockPlatformSuperAdminRoleTx(txCtx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		holder, err := tx.GetValue("SELECT pg_backend_pid()")
		if err != nil {
			return err
		}
		started = true
		go func() {
			defer close(done)
			contenderErr = contender()
		}()
		if queued, err = waitUntilQueuedBehind(ctx, holder.Int(), done); err != nil {
			return err
		}
		_, err = tx.GetValue("SELECT id FROM admin_user WHERE id = $1 FOR UPDATE NOWAIT", userId)
		return err
	})
	if started {
		<-done
	}
	return queued, contenderErr, err
}

// committedPlatformAccount 在平台租户建一个已提交的账号，测试结束删除。
func committedPlatformAccount(t *testing.T) int64 {
	t.Helper()
	id := snowflake.GenID()
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM shared.auth_session_version WHERE tenant_id = $1 AND principal_id = $2",
			"DELETE FROM shared.admin_user WHERE tenant_id = $1 AND id = $2",
		} {
			if _, err := g.DB().Exec(context.Background(), query, consts.DefaultTenantId, id); err != nil {
				t.Errorf("cleanup platform account: %v", err)
			}
		}
	})
	err := tenancy.Service().WithTenantContext(context.Background(), consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("lock_order_%d", id),
			Password: "unusable-test-hash", RealName: "锁顺序回归", Status: consts.StatusEnabled}).Insert()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// 批量改部门与删除、停用、重置密码一样，先锁平台超级管理员角色再锁账号。删除等操作拿着角色锁正要锁账号时，
// 批量改部门必须排在角色锁后面、还没碰账号；若先锁了账号再等角色锁，两个事务各拿一把锁互相等待，就会死锁。
func TestBatchDeptChangeQueuesBehindTheSuperAdminRoleBeforeLockingAccountsPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: seededPlatformAdminId})
	account := committedPlatformAccount(t)

	queued, setDeptErr, err := holdSuperAdminRoleThenLockAccount(ctx, account, func() error {
		return Default().SetDept(ctx, []int64{account}, seededTechnologyDeptId)
	})
	if err != nil {
		t.Errorf("the account must still be free while the batch dept change waits for the super admin role, got %v", err)
	}
	if !queued {
		t.Errorf("the batch dept change must queue behind the super admin role lock")
	}
	if setDeptErr != nil {
		t.Errorf("the batch dept change must go on once the role lock is released, got %v", setDeptErr)
	}
	dept, err := g.DB().GetValue(context.Background(), "SELECT dept_id FROM shared.admin_user WHERE id = $1", account)
	if err != nil || dept.Int64() != seededTechnologyDeptId {
		t.Errorf("the account must end up in the new department, got %v err=%v", dept, err)
	}
}

// 修改已有账号的密码只能走「重置密码」（单独的权限码），编辑接口带密码时拒绝且不改密码。
func TestUserEditCannotChangeAnExistingPasswordPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ids, err := createBatchUsers(ctx, f, 1)
		if err != nil {
			return err
		}
		before, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: ids[0]}).Fields("password").Value()
		if err != nil {
			return err
		}
		edit := &model.UserUpdateInput{Id: ids[0], UserCreateInput: model.UserCreateInput{Username: "", Password: "Changed-Pass-8642!", RealName: "批量", Status: 1, RoleIds: []int64{f.Role}}}
		name, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: ids[0]}).Fields("username").Value()
		if err != nil {
			return err
		}
		edit.Username = name.String()
		if err := Default().Update(ctx, edit); err == nil || !strings.Contains(err.Error(), "重置密码") {
			return fmt.Errorf("editing an account must not change its password, got %v", err)
		}
		after, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: ids[0]}).Fields("password").Value()
		if err != nil || after.String() != before.String() {
			return fmt.Errorf("the password must stay unchanged, err=%v", err)
		}
		return nil
	})
}
