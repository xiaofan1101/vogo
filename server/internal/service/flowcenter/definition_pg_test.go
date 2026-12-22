package flowcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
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
			items, e := New().Options(ctx, kind, "", ids)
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
		items, e := New().Options(ctx, "users", fmt.Sprintf("flow_fixture_%d", f.second), nil)
		if e != nil {
			return e
		}
		if len(items) != 0 {
			return fmt.Errorf("searching for a disabled user returned %+v", items)
		}
		return nil
	})
}
