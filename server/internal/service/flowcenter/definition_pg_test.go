package flowcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
)

// editDefinition 读出流程定义，按 change 改完再保存。
func editDefinition(ctx context.Context, id int64, change func(*fm.DefinitionUpdateInput)) error {
	d, _, e := New().Definition(ctx, id, false)
	if e != nil {
		return e
	}
	in := fm.DefinitionUpdateInput{ID: id, DefinitionCreateInput: fm.DefinitionCreateInput{Revision: d.Revision, Code: d.Code, Name: d.Name,
		Category: d.Category, Description: d.Description, Enabled: d.Enabled, Config: d.Config, RoleIDs: d.RoleIDs}}
	change(&in)
	_, e = New().UpdateDefinition(ctx, in)
	return e
}

// 审批人离职（账号停用）后：能把流程停掉，但不能原样重新启用；把处理人来源改成「角色成员」后能保存，页面上已经看不到的旧用户不再拦着。
func TestFlowDefinitionStaysEditableAfterAnApproverLeavesPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		id, e := makeDefinition(ctx, f, "any")
		if e != nil {
			return e
		}
		if e = setUserStatusTx(ctx, tx, f.second, userDisabled); e != nil {
			return e
		}
		if e = editDefinition(ctx, id, func(in *fm.DefinitionUpdateInput) { in.Enabled = false }); e != nil {
			return fmt.Errorf("disable the flow: %w", e)
		}
		enable := func(in *fm.DefinitionUpdateInput) { in.Enabled = true }
		key, e := refusedKey(tx, func() error { return editDefinition(ctx, id, enable) })
		if e != nil {
			return e
		}
		if key != "flow.targets_inactive" {
			return fmt.Errorf("enabling a flow whose approver left = %q, want flow.targets_inactive", key)
		}
		if e = editDefinition(ctx, id, func(in *fm.DefinitionUpdateInput) {
			enable(in)
			in.Config.Steps[0].AssigneeType, in.Config.Steps[0].RoleIDs = "roles", []string{fmt.Sprint(f.role)}
		}); e != nil {
			return fmt.Errorf("switch the assignees to a role: %w", e)
		}
		return nil
	})
}

// 把流程编码改成别的流程已用的编码，提示「流程编码已存在」，和新建时一样，不抛数据库原始报错。
func TestFlowDefinitionRenameToAnExistingCodePostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		first, e := makeDefinition(ctx, f, "any")
		if e != nil {
			return e
		}
		second, e := makeDefinition(ctx, f, "any")
		if e != nil {
			return e
		}
		taken, _, e := New().Definition(ctx, first, false)
		if e != nil {
			return e
		}
		key, e := refusedKey(tx, func() error {
			return editDefinition(ctx, second, func(in *fm.DefinitionUpdateInput) { in.Code = taken.Code })
		})
		if e != nil {
			return e
		}
		if key != "flow.definition_code_exists" {
			return fmt.Errorf("renaming to an existing code = %q, want flow.definition_code_exists", key)
		}
		return nil
	})
}

// 按编号回显已选的用户和角色：已失效的也返回并标出来，设计页才能显示名字、看出该换掉谁；搜索仍只列有效的。
func TestFlowOptionsShowSelectedNamesIncludingInactivePostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		role, e := newRoleTx(ctx, tx)
		if e != nil {
			return e
		}
		if e = setUserStatusTx(ctx, tx, f.second, userDisabled); e != nil {
			return e
		}
		if e = one(dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: "default", Id: role}).Data(do.AdminRole{Status: userDisabled}).Update()); e != nil {
			return e
		}
		check := func(kind string, inactive map[int64]bool) error {
			ids := []string{}
			for id := range inactive {
				ids = append(ids, fmt.Sprint(id))
			}
			items, e := New().Options(ctx, fm.OptionQuery{Kind: kind, IDs: ids})
			if e != nil {
				return e
			}
			if len(items) != len(inactive) {
				return fmt.Errorf("%s options by id returned %d items, want %d", kind, len(items), len(inactive))
			}
			for _, item := range items {
				if item.Name == "" || item.Inactive != inactive[item.ID] {
					return fmt.Errorf("%s option = %+v, want a name and inactive=%v", kind, item, inactive[item.ID])
				}
			}
			return nil
		}
		if e = check("users", map[int64]bool{f.reviewer: false, f.second: true}); e != nil {
			return e
		}
		if e = check("roles", map[int64]bool{f.role: false, role: true}); e != nil {
			return e
		}
		items, e := New().Options(ctx, fm.OptionQuery{Kind: "users", Keyword: fmt.Sprintf("flow_fixture_%d", f.second)})
		if e != nil {
			return e
		}
		if len(items) != 0 {
			return fmt.Errorf("searching for a disabled user returned %+v", items)
		}
		return nil
	})
}

// 改了名称、分类只保存没发布时，发起目录仍显示发布版的，按名称、分类也只搜得到发布版的；发布后才换成新的。
func TestFlowLaunchCatalogShowsThePublishedNamePostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		oldName, newName := fmt.Sprintf("旧名称%d", snowflake.GenID()), fmt.Sprintf("新名称%d", snowflake.GenID())
		id, e := New().CreateDefinition(ctx, fm.DefinitionCreateInput{Code: fmt.Sprintf("test.%d", snowflake.GenID()), Name: oldName, Category: "旧分类", Enabled: true,
			Config: fm.Config{Steps: []fm.Step{approvalBy("review", f.reviewer)}}, RoleIDs: []string{fmt.Sprint(f.role)}})
		if e != nil {
			return e
		}
		if e = New().Publish(ctx, id, 1); e != nil {
			return e
		}
		if e = editDefinition(ctx, id, func(in *fm.DefinitionUpdateInput) { in.Name, in.Category = newName, "新分类" }); e != nil {
			return e
		}
		expect := func(name, category, hidden string) error {
			items, total, e := New().Definitions(ctx, fm.Query{View: "start", Keyword: name, Category: category})
			if e != nil {
				return e
			}
			if total != 1 || len(items) != 1 || items[0].ID != id || items[0].Name != name || items[0].Category != category {
				return fmt.Errorf("launch catalog for %q: total=%d items=%+v", name, total, items)
			}
			if _, total, e = New().Definitions(ctx, fm.Query{View: "start", Keyword: hidden}); e != nil || total != 0 {
				return fmt.Errorf("launch catalog matched the name that is not in use %q: %d %v", hidden, total, e)
			}
			return nil
		}
		if e = expect(oldName, "旧分类", newName); e != nil {
			return e
		}
		d, _, e := New().Definition(ctx, id, false)
		if e != nil {
			return e
		}
		if e = New().Publish(ctx, id, d.Revision); e != nil {
			return e
		}
		return expect(newName, "新分类", oldName)
	})
}

// 角色成员超过 100 人的节点发布不了：审批会停住，抄送一个人也发不出去。审批只数能办理的成员，抄送只数能查看流程的成员；
// 发布之后角色里又加了人时，流程体检要报出来。
func TestFlowCrowdedRoleStepIsReportedPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		// 100 个成员分在两个角色里，各有 60 个，20 个两边都有：人数按去重后的算。
		members := []int64{}
		for range maxStepRecipients {
			id := snowflake.GenID()
			members = append(members, id)
			if _, e := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: "default", Username: fmt.Sprintf("flow_member_%d", id), Password: "unusable-test-hash", Status: userEnabled}).Insert(); e != nil {
				return e
			}
		}
		roles := [2]int64{}
		for index, group := range [][]int64{members[:60], members[40:]} {
			role, e := permissionRoleTx(ctx, tx, systemaccess.DataScopeSelf, "flow:task:list")
			if e != nil {
				return e
			}
			if e = addRoleTx(ctx, tx, role, group...); e != nil {
				return e
			}
			roles[index] = role
		}
		first, second := roles[0], roles[1]
		cc := named("抄送全员", approvalByRole("copy", first))
		cc.Kind, cc.RoleIDs = "cc", []string{fmt.Sprint(first), fmt.Sprint(second)}
		definition, e := publishSteps(ctx, f, nil, []fm.Step{approvalBy("review", f.reviewer), cc})
		if e != nil {
			return fmt.Errorf("publishing with exactly 100 distinct members: %w", e)
		}
		health := func() (string, error) {
			issues, _, e := New().Health(ctx, fm.Query{View: "definitions", Keyword: "安全回归"})
			if e != nil || len(issues) == 0 {
				return "", e
			}
			return issues[0].Message, nil
		}
		if got, e := health(); e != nil || got != "" {
			return fmt.Errorf("100 members: health = %q %v, want no issue", got, e)
		}

		if e = addRoleTx(ctx, tx, first, f.outsider); e != nil {
			return e
		}
		if got, e := health(); e != nil || got != "当前发布版：「抄送全员」的处理人超过100人，请缩小角色范围" {
			return fmt.Errorf("101 members: health = %q %v", got, e)
		}
		d, _, e := New().Definition(ctx, definition, false)
		if e != nil {
			return e
		}
		if got, e := refusedKey(tx, func() error { return New().Publish(ctx, definition, d.Revision) }); e != nil || got != "flow.step_too_many_people" {
			return fmt.Errorf("publishing a cc step with 101 members: %q %v", got, e)
		}

		// 同样这些人没有办理权限，作审批节点时不算人数（改报没有能办理的人）；有了权限才超。
		if e = editDefinition(ctx, definition, func(in *fm.DefinitionUpdateInput) {
			in.Config.Steps = []fm.Step{approvalBy("review", f.reviewer), named("复审", approvalByRole("second", first))}
			in.Config.Steps[1].RoleIDs = append(in.Config.Steps[1].RoleIDs, fmt.Sprint(second))
		}); e != nil {
			return e
		}
		revision := d.Revision + 1
		if got, e := refusedKey(tx, func() error { return New().Publish(ctx, definition, revision) }); e != nil || got != "" {
			return fmt.Errorf("publishing an approval step whose members cannot handle: %q %v", got, e)
		}
		if e = addRoleTx(ctx, tx, f.role, append(members, f.outsider)...); e != nil {
			return e
		}
		if got, e := refusedKey(tx, func() error { return New().Publish(ctx, definition, revision+1) }); e != nil || got != "flow.step_too_many_people" {
			return fmt.Errorf("publishing an approval step with 101 handlers: %q %v", got, e)
		}
		return nil
	})
}
