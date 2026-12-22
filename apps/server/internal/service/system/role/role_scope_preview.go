package role

import (
	"context"
	"slices"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
)

// ScopePreview evaluates real department membership without returning records
// outside the operator's data scope. Proposed is the current role only; Current
// is the subject's effective merged role/user policy, calculated independently.
func (s *Service) ScopePreview(ctx context.Context, input model.RoleScopePreviewInput) (*model.RoleScopePreview, error) {
	if input.UserId == 0 {
		input.UserId = bizctx.UserID(ctx)
	}
	if input.DataScope < systemaccess.DataScopeAll || input.DataScope > systemaccess.DataScopeSelf {
		return nil, systemaccess.FieldPermissionInputError("role.data_scope_invalid")
	}
	if err := systemaccess.EnsureRoleDeptIdsWithinLimit(input.DeptIds); err != nil {
		return nil, err
	}
	if input.UserId != bizctx.UserID(ctx) {
		if err := systemaccess.CheckUserDataScopeAccess(ctx, input.UserId); err != nil {
			return nil, err
		}
	}
	output := &model.RoleScopePreview{UserId: strconv.FormatInt(input.UserId, 10), ProposedScope: input.DataScope, SelfIncluded: input.DataScope == systemaccess.DataScopeSelf, Departments: []model.RoleScopePreviewDept{}}
	err := tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		// 预览只用于展示，不按授予规则拒绝；但只返回操作人自己数据范围内的部门。
		operator, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		var user struct {
			Id, DeptId int64
			Username   string
		}
		if err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id,dept_id,username").Where(do.AdminUser{Id: input.UserId, TenantId: bizctx.TenantID(ctx)}).Scan(&user); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if user.Id == 0 {
			return systemaccess.FieldPermissionInputError("role.preview_user_unavailable")
		}
		// 账号名、所属部门与用户列表一样受操作人对账号字段的权限控制：部门隐藏时不返回账号部门，也不按它展开「本部门」；
		// 账号当前的部门范围由所属部门和补充部门算出，两者都能看时才返回。
		fields, err := systemaccess.CurrentFieldPermissionsTx(ctx, tx, bizctx.TenantID(ctx), bizctx.UserID(ctx))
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
		current, err := systemaccess.CurrentDataScopeTx(bizctx.WithValues(ctx, values), tx)
		if err != nil {
			return err
		}
		output.CurrentScope = current.Scope
		proposed, extra := []int64{}, []int64{}
		if input.DataScope == systemaccess.DataScopeDept && deptVisible && user.DeptId > 0 {
			proposed = append(proposed, user.DeptId)
		}
		if input.DataScope == systemaccess.DataScopeDeptAndChildren && deptVisible && user.DeptId > 0 {
			proposed, err = systemaccess.DeptAndChildrenIds(ctx, tx, bizctx.TenantID(ctx), user.DeptId)
			if err != nil {
				return err
			}
		}
		if input.DataScope != systemaccess.DataScopeAll {
			extra, err = systemaccess.ExpandDeptIdsWithChildren(ctx, tx, bizctx.TenantID(ctx), input.DeptIds)
			if err != nil {
				return err
			}
		}
		preview := scopePreviewDepts{operator: operator, all: input.DataScope == systemaccess.DataScopeAll,
			proposed: visibleDeptIds(operator, batchids.UniqueInt64s(append(proposed, extra...))), extra: visibleDeptIds(operator, extra)}
		if deptVisible && user.DeptId > 0 {
			names, err := preview.namesTx(ctx, tx, []int64{user.DeptId})
			if err != nil {
				return err
			}
			output.DeptName = names[user.DeptId]
		}
		return preview.fillTx(ctx, tx, output, input.IncludeOutside)
	})
	return output, err
}

// RoleScopePreviewDeptLimit 是范围预览最多列出的部门数，其余只给总数。
const RoleScopePreviewDeptLimit = 100

// scopePreviewDepts 是预览里要列的部门：proposed 是角色生效后能看到的（已按操作人范围过滤），extra 是其中由补充部门带来的。
type scopePreviewDepts struct {
	operator        systemaccess.DataScopeContext
	all             bool
	proposed, extra []int64
}

// visibleModel 是操作人能看到的部门；ids 不为 nil 时只取其中的部门。
func (p scopePreviewDepts) visibleModel(ctx context.Context, tx gdb.TX, ids []int64) *gdb.Model {
	m := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: bizctx.TenantID(ctx)})
	if p.operator.Scope != systemaccess.DataScopeAll {
		m = m.Where("id = ANY(?::bigint[])", pgmodel.Int64ArrayLiteral(p.operator.DeptTreeIds))
	}
	if ids != nil {
		m = m.Where("id = ANY(?::bigint[])", pgmodel.Int64ArrayLiteral(ids))
	}
	return m
}

func (p scopePreviewDepts) namesTx(ctx context.Context, tx gdb.TX, ids []int64) (map[int64]string, error) {
	var rows []struct {
		Id   int64
		Name string
	}
	if err := p.visibleModel(ctx, tx, ids).Fields("id,name").Scan(&rows); err != nil {
		return nil, err
	}
	names := make(map[int64]string, len(rows))
	for _, row := range rows {
		names[row.Id] = row.Name
	}
	return names, nil
}

// fillTx 填部门数和按排序的前 RoleScopePreviewDeptLimit 个部门；includeOutside 时列出操作人能看到的全部部门。
func (p scopePreviewDepts) fillTx(ctx context.Context, tx gdb.TX, output *model.RoleScopePreview, includeOutside bool) error {
	listed := p.proposed
	if p.all || includeOutside {
		listed = nil
	}
	m := p.visibleModel(ctx, tx, listed)
	total, err := m.Clone().Count()
	if err != nil {
		return err
	}
	output.DepartmentTotal, output.ProposedDeptTotal = total, len(p.proposed)
	if p.all {
		output.ProposedDeptTotal = total
	}
	var rows []struct {
		Id   int64
		Name string
	}
	if err := m.Fields("id,name").Order("sort ASC, id ASC").Limit(RoleScopePreviewDeptLimit).Scan(&rows); err != nil {
		return err
	}
	proposed, extra := setOf(p.proposed), setOf(p.extra)
	output.Departments = make([]model.RoleScopePreviewDept, len(rows))
	for i, row := range rows {
		reason := "outside"
		switch {
		case p.all:
			reason = "tenant"
		case extra[row.Id]:
			reason = "extra"
		case proposed[row.Id]:
			reason = "base"
		}
		output.Departments[i] = model.RoleScopePreviewDept{Id: strconv.FormatInt(row.Id, 10), Name: row.Name, Reason: reason}
	}
	return nil
}

func setOf(ids []int64) map[int64]bool {
	set := make(map[int64]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

// visibleDeptIds 只保留操作人数据范围内的部门；全部数据范围不过滤。
func visibleDeptIds(operator systemaccess.DataScopeContext, ids []int64) []int64 {
	if operator.Scope == systemaccess.DataScopeAll {
		return ids
	}
	visible := make(map[int64]bool, len(operator.DeptTreeIds))
	for _, id := range operator.DeptTreeIds {
		visible[id] = true
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { return !visible[id] })
}
