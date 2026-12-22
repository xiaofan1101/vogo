package flowcenter

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
)

// newUserTx 建一个有效账号，放进给定部门和角色。
func newUserTx(ctx context.Context, tx gdb.TX, dept int64, roles ...int64) (int64, error) {
	id := snowflake.GenID()
	if _, e := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: "default", Username: fmt.Sprintf("flow_member_%d", id), Password: "unusable-test-hash", Status: userEnabled, DeptId: dept}).Insert(); e != nil {
		return 0, e
	}
	for _, role := range roles {
		if e := addRoleTx(ctx, tx, role, id); e != nil {
			return 0, e
		}
	}
	return id, nil
}

// permissionRoleTx 建一个给定数据范围的角色，授予给定按钮权限。
func permissionRoleTx(ctx context.Context, tx gdb.TX, scope int, codes ...string) (int64, error) {
	role, e := newRoleTx(ctx, tx)
	if e != nil {
		return 0, e
	}
	if e = one(dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: "default", Id: role}).Data(do.AdminRole{DataScope: scope}).Update()); e != nil {
		return 0, e
	}
	menus, e := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: "default", Type: 3}).WhereIn("auth_code", codes).Fields("id").Array()
	if e != nil || len(menus) != len(codes) {
		return 0, fmt.Errorf("permission menus for %v: %d %v", codes, len(menus), e)
	}
	for _, menu := range menus {
		if _, e = dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: "default", RoleId: role, MenuId: menu.Int64()}).Insert(); e != nil {
			return 0, e
		}
	}
	return role, nil
}

// newDeptTx 建一个部门，parents 是从上到下的全部上级。
func newDeptTx(ctx context.Context, tx gdb.TX, leader int64, parents ...int64) (int64, error) {
	id, path, pid := snowflake.GenID(), "0/", int64(0)
	for _, parent := range parents {
		path, pid = path+fmt.Sprint(parent)+"/", parent
	}
	_, e := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: "default", Name: fmt.Sprint("流程部门", id), Pid: pid, TreePath: path, LeaderUserId: leader, Status: 1}).Insert()
	return id, e
}

// allowViewTx 让用户能查看流程：抄送只发给看得了流程的人。
func allowViewTx(ctx context.Context, tx gdb.TX, user int64) error {
	role, e := permissionRoleTx(ctx, tx, systemaccess.DataScopeSelf, "flow:task:list")
	if e != nil {
		return e
	}
	return addRoleTx(ctx, tx, role, user)
}

func setDeptTx(ctx context.Context, tx gdb.TX, user, dept int64) error {
	return one(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: user}).Data(do.AdminUser{DeptId: dept}).Update())
}

// notifiedTx 返回实例的某种站内信发给了谁，按编号排序；only 限定只看这些人。
func notifiedTx(ctx context.Context, tx gdb.TX, instance int64, title string, only ...int64) ([]int64, error) {
	var notices []entity.AdminNotice
	if e := optional(dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: "default", Title: title}).WhereLike("source_key", fmt.Sprintf("flow:%d:%%", instance)).Fields("target_ids").Scan(&notices)); e != nil {
		return nil, e
	}
	users := []int64{}
	for _, notice := range notices {
		for _, user := range gconv.Int64s(notice.TargetIds.Array()) {
			if slices.Contains(only, user) {
				users = append(users, user)
			}
		}
	}
	slices.Sort(users)
	return users, nil
}

// 流程停住时通知能处理它的管理员：有实例管理权限、数据范围包含发起部门；管别的部门的、只有办理权限的不通知，发起人只收自己那条。
// 处理人中途办不了、流程还在等他时，后台超时提醒改发给管理员。
func TestFlowProblemsReachTheManagersInScopePostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		parent, e := newDeptTx(ctx, tx, 0)
		if e != nil {
			return e
		}
		dept, e := newDeptTx(ctx, tx, 0, parent)
		if e != nil {
			return e
		}
		other, e := newDeptTx(ctx, tx, 0)
		if e != nil {
			return e
		}
		ownDept, e := permissionRoleTx(ctx, tx, systemaccess.DataScopeDept, manageCode)
		if e != nil {
			return e
		}
		withChildren, e := permissionRoleTx(ctx, tx, systemaccess.DataScopeDeptAndChildren, manageCode)
		if e != nil {
			return e
		}
		handler, e := permissionRoleTx(ctx, tx, systemaccess.DataScopeAll, handleTaskCode)
		if e != nil {
			return e
		}
		people := map[string]int64{}
		for name, c := range map[string]struct{ dept, role int64 }{
			"本部门管理员": {dept, ownDept}, "上级部门管理员": {parent, withChildren}, "上级部门但只看本部门": {parent, ownDept}, "别的部门管理员": {other, withChildren}, "只能办理": {dept, handler},
		} {
			if people[name], e = newUserTx(ctx, tx, c.dept, c.role); e != nil {
				return e
			}
		}
		if e = setDeptTx(ctx, tx, f.actor, dept); e != nil {
			return e
		}
		definition, e := publishSteps(ctx, f, nil, []fm.Step{named("初审", approvalBy("first", f.reviewer)), named("复审", approvalBy("last", f.second))})
		if e != nil {
			return e
		}
		all := []int64{f.actor}
		for _, user := range people {
			all = append(all, user)
		}
		want := []int64{people["本部门管理员"], people["上级部门管理员"]}
		slices.Sort(want)
		expect := func(step string, instance int64) error {
			if got, e := notifiedTx(ctx, tx, instance, "flow.inbox_manage_title", all...); e != nil || !slices.Equal(got, want) {
				return fmt.Errorf("%s: managers notified = %v %v, want %v (people %v)", step, got, e, want, people)
			}
			return nil
		}

		stuck, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		if e = setUserStatusTx(ctx, tx, f.second, userDisabled); e != nil {
			return e
		}
		blocked, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		if _, e = actAs(ctx, blocked, f.reviewer, "approve"); e != nil {
			return e
		}
		if e = expect("blocked", blocked); e != nil {
			return e
		}
		if got, e := notifiedTx(ctx, tx, blocked, "flow.inbox_blocked_title", all...); e != nil || !slices.Equal(got, []int64{f.actor}) {
			return fmt.Errorf("initiator notice = %v %v", got, e)
		}

		if e = setUserStatusTx(ctx, tx, f.reviewer, userDisabled); e != nil {
			return e
		}
		if e = makeOverdueTx(ctx, tx, stuck); e != nil {
			return e
		}
		if e = maintenanceTx(asSystem(ctx, f), tx); e != nil {
			return e
		}
		return expect("overdue with an unavailable assignee", stuck)
	})
}

// 拒绝、终止的结果通知带上原因；发起人自己撤回算「已撤回」，不再给他自己发通知。
func TestFlowResultNoticesCarryTheReasonPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := publishSteps(ctx, f, nil, []fm.Step{approvalBy("review", f.reviewer)})
		if e != nil {
			return e
		}
		for _, c := range []struct {
			action, status string
			user           int64
			notices        int
		}{{"reject", "rejected", f.reviewer, 1}, {"terminate", "cancelled", f.second, 1}, {"cancel", "withdrawn", f.actor, 0}} {
			instance, e := startWith(ctx, definition, map[string]any{})
			if e != nil {
				return e
			}
			if _, e = actAs(ctx, instance, c.user, c.action); e != nil {
				return fmt.Errorf("%s: %w", c.action, e)
			}
			d, e := New().Detail(ctx, instance)
			if e != nil {
				return e
			}
			if d.Instance.Status != c.status || d.Instance.EndedAt == "" {
				return fmt.Errorf("%s: status %s ended %q, want %s", c.action, d.Instance.Status, d.Instance.EndedAt, c.status)
			}
			var notices []entity.AdminNotice
			if e = optional(dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: "default", Title: "flow.inbox_result_title"}).WhereLike("source_key", fmt.Sprintf("flow:%d:%%", instance)).Fields("content,text_params").Scan(&notices)); e != nil {
				return e
			}
			if len(notices) != c.notices {
				return fmt.Errorf("%s: %d result notices, want %d", c.action, len(notices), c.notices)
			}
			for _, notice := range notices {
				if notice.Content != "flow.inbox_result_reason_content" || notice.TextParams.Get("reason").String() != "回归操作" {
					return fmt.Errorf("%s: notice %s %s", c.action, notice.Content, notice.TextParams.MustToJsonString())
				}
			}
		}
		return nil
	})
}
