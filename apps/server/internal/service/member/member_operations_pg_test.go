package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// lockTestGroupCode 是并发测试里分组的编码，改分组时要原样提交。
func lockTestGroupCode(id int64) string {
	return fmt.Sprintf("lock_%d", id)
}

// insertGroup 提交一个启用、没有授权菜单的会员分组。
func (f committedMemberTenant) insertGroup(t *testing.T) int64 {
	t.Helper()
	id := snowflake.GenID()
	f.commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Data(do.TenantMemberGroup{Id: id, TenantId: f.tenant, Name: "并发分组",
			Code: lockTestGroupCode(id), Status: consts.StatusEnabled, CreatedBy: f.actor}).Insert()
		return err
	})
	return id
}

// insertMenu 提交一个启用的会员菜单，pid 为 0 时是顶级菜单。
func (f committedMemberTenant) insertMenu(t *testing.T, pid int64) int64 {
	t.Helper()
	id := snowflake.GenID()
	f.commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Data(do.TenantMemberMenu{Id: id, TenantId: f.tenant, Pid: pid, Name: "并发菜单",
			Path: fmt.Sprintf("/lock/%d", id), MenuType: "menu", Status: consts.StatusEnabled, CreatedBy: f.actor}).Insert()
		return err
	})
	return id
}

// 给会员设分组只能设到本租户存在且启用的分组：停用或不存在的分组报 member.group_unavailable，会员的分组不变。
func TestSetGroupRejectsUnavailableGroupsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		disabled, member := snowflake.GenID(), snowflake.GenID()
		if _, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Data(do.TenantMemberGroup{Id: disabled, TenantId: consts.DefaultTenantId,
			Name: "停用分组", Code: lockTestGroupCode(disabled), Status: consts.StatusDisabled, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		userID, err := generateMemberUserID()
		if err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: member, TenantId: consts.DefaultTenantId, UserId: userID,
			Username: lockTestMemberUsername(member), Password: "unused", Status: consts.StatusEnabled, CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}

		for _, group := range []int64{disabled, snowflake.GenID()} {
			if err := Member().SetGroup(ctx, []int64{member}, group); !hasErrorKey(err, "member.group_unavailable") {
				return fmt.Errorf("moving a member to unavailable group %d got %v, want member.group_unavailable", group, err)
			}
		}
		value, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: member}).Fields("COALESCE(group_id, 0)").Value()
		if err != nil {
			return err
		}
		if value.Int64() != 0 {
			return fmt.Errorf("a rejected group change must leave the member ungrouped, group_id=%d", value.Int64())
		}
		return nil
	})
}

// 给会员设分组的事务锁住分组、还没提交时删除这个分组：删除要等它提交，然后发现分组已被占用，报 member.group_in_use。
// 设分组时不锁分组、或删除时不锁分组，删除都会读到旧数据把分组删掉，会员指向已删除的分组。
func TestGroupDeleteWaitsForInFlightGroupAssignmentPostgres(t *testing.T) {
	f := newCommittedMemberTenant(t)
	group := f.insertGroup(t)
	member := f.insertMember(t, 0)

	deleteErr, err := pgtest.ContendWithHeldLocks(f.ctx, func(txCtx context.Context, _ gdb.TX) error {
		return Member().SetGroup(txCtx, []int64{member}, group)
	}, func() error {
		return Member().GroupDelete(f.ctx, []int64{group})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !hasErrorKey(deleteErr, "member.group_in_use") {
		t.Fatalf("deleting a group while a member is being moved into it got %v, want member.group_in_use", deleteErr)
	}
	if committedInt(t, "SELECT count(*) FROM shared.tenant_member_group WHERE id=$1 AND deleted_at IS NULL", group) != 1 {
		t.Fatal("the group a member was just moved into must not be deleted")
	}
}

// 给分组授权菜单的事务锁住菜单、还没提交时删除这个菜单：删除要等它提交，再把新授权一起撤销，不留下指向已删除菜单的授权。
// 授权时不锁菜单、或删除时不锁菜单，删除看不到还没提交的授权，授权提交后指向已删除的菜单。
func TestMenuDeleteWaitsForInFlightGroupGrantPostgres(t *testing.T) {
	f := newCommittedMemberTenant(t)
	menu := f.insertMenu(t, 0)
	group := f.insertGroup(t)

	deleteErr, err := pgtest.ContendWithHeldLocks(f.ctx, func(txCtx context.Context, _ gdb.TX) error {
		_, err := Member().GroupSave(txCtx, &model.MemberGroupSaveInput{Id: group, Name: "并发分组", Code: lockTestGroupCode(group),
			Status: consts.StatusEnabled, MenuIds: []int64{menu}})
		return err
	}, func() error {
		return Member().MenuDelete(f.ctx, []int64{menu})
	})
	if err != nil {
		t.Fatal(err)
	}
	if deleteErr != nil {
		t.Fatalf("delete menu: %v", deleteErr)
	}
	if grants := committedInt(t, "SELECT count(*) FROM shared.tenant_member_group_menu WHERE menu_id=$1 AND deleted_at IS NULL", menu); grants != 0 {
		t.Fatalf("a deleted menu must not keep active group grants, got %d", grants)
	}
}

// 在菜单下新建子菜单的事务锁住上级菜单、还没提交时删除上级菜单：删除要等它提交，然后发现有子菜单，报 member.menu_has_children。
// 新建时不锁上级、或删除时不锁菜单，删除看不到还没提交的子菜单，子菜单提交后挂在已删除的菜单下。
func TestMenuDeleteWaitsForInFlightChildMenuPostgres(t *testing.T) {
	f := newCommittedMemberTenant(t)
	parent := f.insertMenu(t, 0)

	deleteErr, err := pgtest.ContendWithHeldLocks(f.ctx, func(txCtx context.Context, _ gdb.TX) error {
		_, err := Member().MenuSave(txCtx, &model.MemberMenuSaveInput{Pid: parent, Name: "子菜单", Path: "/lock/child",
			MenuType: "menu", Status: consts.StatusEnabled})
		return err
	}, func() error {
		return Member().MenuDelete(f.ctx, []int64{parent})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !hasErrorKey(deleteErr, "member.menu_has_children") {
		t.Fatalf("deleting a menu while a child is being created under it got %v, want member.menu_has_children", deleteErr)
	}
	if committedInt(t, "SELECT count(*) FROM shared.tenant_member_menu WHERE id=$1 AND deleted_at IS NULL", parent) != 1 {
		t.Fatal("a menu that just got a child must not be deleted")
	}
}

// 两次余额调整并发：后到的一方要等先到的一方提交，在它的结果上再加减，余额是两次之和，流水前后余额首尾相接。
// 不锁会员行时后到的一方读到旧余额，提交时覆盖掉先到的一次（丢失更新）。
func TestAdjustBalanceWaitsForInFlightAdjustmentPostgres(t *testing.T) {
	f := newCommittedMemberTenant(t)
	member := f.insertMember(t, 0)
	adjust := func(ctx context.Context, amount int64) error {
		return Member().AdjustBalance(ctx, &model.MemberBalanceAdjustInput{MemberId: member, Amount: amount,
			BizNo: fmt.Sprintf("lock-%d", snowflake.GenID()), Reason: "并发调整"})
	}

	secondErr, err := pgtest.ContendWithHeldLocks(f.ctx, func(txCtx context.Context, _ gdb.TX) error {
		return adjust(txCtx, 100)
	}, func() error {
		return adjust(f.ctx, 50)
	})
	if err != nil {
		t.Fatal(err)
	}
	if secondErr != nil {
		t.Fatalf("second adjustment: %v", secondErr)
	}
	if balance := committedInt(t, "SELECT balance FROM shared.tenant_member WHERE id=$1", member); balance != 150 {
		t.Fatalf("two concurrent adjustments of +100 and +50 left balance %d, want 150", balance)
	}
	if second := committedInt(t, "SELECT before_balance FROM shared.tenant_member_balance_log WHERE member_id=$1 AND amount=50", member); second != 100 {
		t.Fatalf("the later adjustment must start from the committed balance 100, got %d", second)
	}
}
