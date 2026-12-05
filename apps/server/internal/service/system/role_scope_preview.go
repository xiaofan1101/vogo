package system

import (
	"context"
	"slices"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
)

// ScopePreview evaluates real department membership without returning records
// outside the operator's data scope. Proposed is the current role only; Current
// is the subject's effective merged role/user policy, calculated independently.
func (s *sRole) ScopePreview(ctx context.Context, input model.RoleScopePreviewInput) (*model.RoleScopePreview, error) {
	if input.UserId == 0 {
		input.UserId = bizctx.UserID(ctx)
	}
	if input.DataScope < DataScopeAll || input.DataScope > DataScopeSelf {
		return nil, fieldPermissionInputError("role.data_scope_invalid")
	}
	if err := ensureRoleDeptIdsWithinLimit(input.DeptIds); err != nil {
		return nil, err
	}
	if input.UserId != bizctx.UserID(ctx) {
		if err := checkUserDataScopeAccess(ctx, input.UserId); err != nil {
			return nil, err
		}
	}
	output := &model.RoleScopePreview{UserId: strconv.FormatInt(input.UserId, 10), ProposedScope: input.DataScope, SelfIncluded: input.DataScope == DataScopeSelf}
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		// 预览只用于展示，不按授予规则拒绝；但只返回操作人自己数据范围内的部门。
		operator, err := s.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		var user struct {
			Id, DeptId int64
			Username   string
		}
		if err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id,dept_id,username").Where(do.AdminUser{Id: input.UserId, TenantId: bizctx.TenantID(ctx)}).Scan(&user); err != nil {
			return err
		}
		if user.Id == 0 {
			return fieldPermissionInputError("role.preview_user_unavailable")
		}
		// 账号名、所属部门与用户列表一样受操作人对账号字段的权限控制：部门隐藏时不返回账号部门，也不按它展开「本部门」；
		// 账号当前的部门范围由所属部门和补充部门算出，两者都能看时才返回。
		fields, err := currentFieldPermissionsTx(ctx, tx, bizctx.TenantID(ctx), bizctx.UserID(ctx))
		if err != nil {
			return err
		}
		if fields.CanView("system:user", "username") {
			output.Account = user.Username
		}
		deptVisible := fields.CanView("system:user", "deptId")
		if deptVisible {
			output.DeptId = strconv.FormatInt(user.DeptId, 10)
		}
		values := bizctx.Current(ctx)
		values.UserID, values.Username = input.UserId, user.Username
		current, err := s.CurrentDataScopeTx(bizctx.WithValues(ctx, values), tx)
		if err != nil {
			return err
		}
		output.CurrentScope, output.CurrentDeptIds = current.Scope, []string{}
		if deptVisible && fields.CanView("system:user", "deptScopeIds") {
			output.CurrentDeptIds = stringifyInt64Slice(visibleDeptIds(operator, current.DeptTreeIds))
		}
		ids := []int64{}
		if input.DataScope == DataScopeDept && deptVisible && user.DeptId > 0 {
			ids = append(ids, user.DeptId)
		}
		if input.DataScope == DataScopeDeptAndChildren && deptVisible && user.DeptId > 0 {
			ids, err = s.deptAndChildrenIds(ctx, tx, bizctx.TenantID(ctx), user.DeptId)
			if err != nil {
				return err
			}
		}
		if input.DataScope != DataScopeAll {
			extra, err := s.expandDeptIdsWithChildren(ctx, tx, bizctx.TenantID(ctx), input.DeptIds)
			if err != nil {
				return err
			}
			ids = append(ids, extra...)
		}
		output.ProposedDeptIds = stringifyInt64Slice(visibleDeptIds(operator, batchids.UniqueInt64s(ids)))
		return nil
	})
	return output, err
}

// visibleDeptIds 只保留操作人数据范围内的部门；全部数据范围不过滤。
func visibleDeptIds(operator DataScopeContext, ids []int64) []int64 {
	if operator.Scope == DataScopeAll {
		return ids
	}
	visible := make(map[int64]bool, len(operator.DeptTreeIds))
	for _, id := range operator.DeptTreeIds {
		visible[id] = true
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { return !visible[id] })
}
