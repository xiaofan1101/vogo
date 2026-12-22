package flowcenter

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
	"vogo/utility/snowflake"
)

// 节点按角色指定处理人时，发起流程那一刻按角色的当前成员派待办：停用的成员不派、也不挡住流程（按用户指定时缺人会阻塞）；
// 角色过了有效期就没有处理人，新实例转为阻塞，不会没人审批就通过。防的是待办派给停用的账号，或失效角色的节点被跳过。
func TestRoleAssignedStepUsesTheRolesCurrentMembersPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		role, disabled := snowflake.GenID(), snowflake.GenID()
		if _, e := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: role, TenantId: "default", Name: "流程审批角色", Code: fmt.Sprintf("flow_role_%d", role), DataScope: 1, Status: 1}).Insert(); e != nil {
			return e
		}
		if _, e := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: disabled, TenantId: "default", Username: fmt.Sprintf("flow_disabled_%d", disabled), Password: "unusable-test-hash", RealName: "停用成员", Status: 2}).Insert(); e != nil {
			return e
		}
		for _, user := range []int64{f.reviewer, f.second, disabled} {
			if _, e := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: "default", UserId: user, RoleId: role}).Insert(); e != nil {
				return e
			}
		}
		c := validConfig()
		c.Steps[0].AssigneeType = "roles"
		c.Steps[0].UserIDs = nil
		c.Steps[0].RoleIDs = []string{fmt.Sprint(role)}
		id, e := New().CreateDefinition(ctx, fm.DefinitionCreateInput{Code: fmt.Sprintf("test.%d", snowflake.GenID()), Name: "角色审批", Enabled: true, Config: c, RoleIDs: []string{fmt.Sprint(f.role)}})
		if e != nil {
			return e
		}
		if e = New().Publish(ctx, id, 1); e != nil {
			return e
		}

		instance, e := startFixture(ctx, id)
		if e != nil {
			return e
		}
		d, e := New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		assignees := []int64{}
		for _, task := range d.Tasks {
			if task.Status == "pending" {
				assignees = append(assignees, task.AssigneeID)
			}
		}
		slices.Sort(assignees)
		want := []int64{f.reviewer, f.second}
		slices.Sort(want)
		if d.Instance.Status != "running" || !slices.Equal(assignees, want) {
			return fmt.Errorf("role step status=%s assignees=%v, want running with the active members %v", d.Instance.Status, assignees, want)
		}

		if _, e = dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: "default", Id: role}).Data(do.AdminRole{ValidUntil: gtime.New(time.Now().Add(-time.Hour))}).Update(); e != nil {
			return e
		}
		expired, e := startFixture(ctx, id)
		if e != nil {
			return e
		}
		d, e = New().Detail(ctx, expired)
		if e != nil {
			return e
		}
		if d.Instance.Status != "blocked" || len(d.Tasks) != 0 {
			return fmt.Errorf("a step whose role expired = status %s with %d tasks, want blocked without tasks", d.Instance.Status, len(d.Tasks))
		}
		return nil
	})
}

// 流程定义里选处理角色时，搜索不区分大小写，和选用户一致。
func TestRoleOptionsSearchIgnoresCasePostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		role := snowflake.GenID()
		name := fmt.Sprintf("OA审批%d", role)
		if _, e := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: role, TenantId: "default", Name: name, Code: fmt.Sprintf("flow_role_%d", role), DataScope: 1, Status: 1}).Insert(); e != nil {
			return e
		}
		items, e := New().Options(ctx, fm.OptionQuery{Kind: "roles", Keyword: strings.ToLower(name)})
		if e != nil {
			return e
		}
		if len(items) != 1 || items[0].Name != name {
			return fmt.Errorf("role options = %+v, want only %s", items, name)
		}
		return nil
	})
}
