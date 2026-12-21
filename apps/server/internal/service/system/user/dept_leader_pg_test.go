package user

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestDeptLeaderLinksTenantUserPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		name := fmt.Sprintf("负责人部门_%d", snowflake.GenID())
		if err := systemorg.NewDeptService().Create(ctx, &model.DeptCreateInput{Name: name, LeaderUserId: f.User, Status: 1}); err != nil {
			return err
		}
		tree, err := systemorg.NewDeptService().List(ctx, model.DeptListInput{Keyword: name})
		if err != nil {
			return err
		}
		dept := bizfixture.FindDeptByName(tree.Items, name)
		if dept == nil || dept.LeaderUserId != f.User || dept.LeaderUserName != "删除回归用户" {
			t.Fatalf("department must show its leader user, got %#v", dept)
		}

		err = systemorg.NewDeptService().Create(ctx, &model.DeptCreateInput{Name: name + "_x", LeaderUserId: snowflake.GenID(), Status: 1})
		if err == nil || !strings.Contains(err.Error(), "负责人不存在") {
			t.Fatalf("a leader outside the tenant must be rejected, got %v", err)
		}
		err = Default().Delete(ctx, []int64{f.User})
		if err == nil || !strings.Contains(err.Error(), "部门负责人") {
			t.Fatalf("deleting a department leader must ask to change the leader first, got %v", err)
		}
		return nil
	})
}

// committedTenantAccount 在已提交的测试租户里建一个账号；部门、会话版本在测试结束按租户删除。
func committedTenantAccount(t *testing.T, ct bizfixture.CommittedTenant) int64 {
	t.Helper()
	t.Cleanup(func() {
		for _, table := range []string{"admin_dept", "auth_session_version"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared."+table+" WHERE tenant_id = $1", ct.ID); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	id := snowflake.GenID()
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: ct.ID, Username: fmt.Sprintf("dept_leader_%d", id),
			Password: "unusable-test-hash", RealName: "负责人并发", Status: consts.StatusEnabled}).Insert()
		return err
	})
	return id
}

func userErrorKey(err error) string {
	message, _ := inputerror.Message(err)
	return message.Key
}

// 设置部门负责人对该用户加共享锁直到提交，删除用户先锁住用户行再查他是否担任负责人：设置负责人还没提交时，
// 删除要等它提交，再按「仍是部门负责人」拒绝。防的情形：删除读到提交前的数据，删掉了刚被设为负责人的用户，部门指向已删除的账号。
func TestUserDeleteWaitsForAnUncommittedDeptLeaderPostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	ctx := ct.ActorContext()
	leader := committedTenantAccount(t, ct)

	deleteErr, err := pgtest.ContendWithHeldLocks(ctx, func(txCtx context.Context, _ gdb.TX) error {
		return systemorg.NewDeptService().Create(txCtx, &model.DeptCreateInput{Name: "并发负责人部门", LeaderUserId: leader, Status: consts.StatusEnabled})
	}, func() error {
		return Default().Delete(ctx, []int64{leader})
	})
	if err != nil {
		t.Fatal(err)
	}
	if key := userErrorKey(deleteErr); key != "dept.user_is_leader" {
		t.Errorf("deleting must wait for the leader assignment and refuse the department leader, got %v", deleteErr)
	}
	count, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.admin_user WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL", ct.ID, leader)
	if err != nil || count.Int() != 1 {
		t.Errorf("the department leader must not be deleted, got %v err=%v", count, err)
	}
}

// 删除用户还没提交时设置他为部门负责人：共享锁要等删除提交，再按「负责人不存在」拒绝。
// 防的情形：设置负责人读到提交前还在的用户，部门指向随后被删除的账号。
func TestDeptLeaderWaitsForAnUncommittedUserDeletePostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	ctx := ct.ActorContext()
	leader := committedTenantAccount(t, ct)

	editErr, err := pgtest.ContendWithHeldLocks(ctx, func(txCtx context.Context, _ gdb.TX) error {
		return Default().Delete(txCtx, []int64{leader})
	}, func() error {
		return systemorg.NewDeptService().Create(ctx, &model.DeptCreateInput{Name: "并发负责人部门", LeaderUserId: leader, Status: consts.StatusEnabled})
	})
	if err != nil {
		t.Fatal(err)
	}
	if key := userErrorKey(editErr); key != "dept.leader_not_found" {
		t.Errorf("setting the leader must wait for the delete and refuse the deleted user, got %v", editErr)
	}
	count, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.admin_dept WHERE tenant_id = $1 AND leader_user_id = $2", ct.ID, leader)
	if err != nil || count.Int() != 0 {
		t.Errorf("no department may be led by the deleted user, got %v err=%v", count, err)
	}
}
