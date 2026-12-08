package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/testutil/bizfixture"
	"vogo/internal/testutil/sourcecheck"
	"vogo/utility"
)

func createBatchUsers(ctx context.Context, f bizfixture.Fixture, count int) ([]int64, error) {
	ids := make([]int64, 0, count)
	for index := range count {
		name := fmt.Sprintf("batch_user_%d_%d", utility.GenID(), index)
		if err := systemuser.User().Edit(ctx, &model.UserEditInput{Username: name, Password: "BatchUser-9274!", RealName: "批量", Status: 1, RoleIds: []int64{f.Role}}); err != nil {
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
		if err := systemuser.User().SetDept(ctx, ids, 2); err != nil {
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
		if err := systemuser.User().SetDept(ctx, ids, 3); err == nil || !strings.Contains(err.Error(), "deptId") {
			return fmt.Errorf("a manager who cannot edit the department must not move accounts in bulk, got %v", err)
		}
		return nil
	})
}

// 批量重置密码对每个账号都按单个重置的规则处理。
func TestBatchPasswordResetPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 「重置后强制改密」默认关闭（新装系统偏宽松），这里打开，验证重置后必须修改。
		if err := systemconfig.Config().UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{TenantId: consts.DefaultTenantId, Key: "security.password.forceChangeOnReset", Value: "true", Name: "重置后强制改密", Group: "security", Type: "boolean"}); err != nil {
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
		if err := systemuser.User().ResetPassword(ctx, ids, "BatchReset-8642!"); err != nil {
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
		if err := systemuser.User().ResetPassword(ctx, ids, "short"); err == nil {
			return fmt.Errorf("the password policy must still apply")
		}
		return nil
	})
}

// 批量改部门与删除、停用、重置密码一样先锁平台超级管理员角色再改账号，锁顺序一致才不会互相死锁。
func TestBatchDeptChangeLocksTheSuperAdminRoleFirst(t *testing.T) {
	body := sourcecheck.MethodBody(t, sourcecheck.Read(t, "user/user.go"), "SetDept")
	lock, change := strings.Index(body, "LockPlatformSuperAdminRole("), strings.Index(body, "setUserDeptTx(")
	if lock < 0 || change < 0 || lock > change {
		t.Fatal("SetDept must lock the platform super administrator role before touching accounts")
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
		edit := &model.UserEditInput{Id: ids[0], Username: "", Password: "Changed-Pass-8642!", RealName: "批量", Status: 1, RoleIds: []int64{f.Role}}
		name, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: ids[0]}).Fields("username").Value()
		if err != nil {
			return err
		}
		edit.Username = name.String()
		if err := systemuser.User().Edit(ctx, edit); err == nil || !strings.Contains(err.Error(), "重置密码") {
			return fmt.Errorf("editing an account must not change its password, got %v", err)
		}
		after, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: ids[0]}).Fields("password").Value()
		if err != nil || after.String() != before.String() {
			return fmt.Errorf("the password must stay unchanged, err=%v", err)
		}
		return nil
	})
}
