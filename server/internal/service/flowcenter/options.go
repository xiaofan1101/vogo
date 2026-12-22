package flowcenter

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
	systemaccess "vogo/internal/service/system/access"
)

const userNameColumn = "COALESCE(NULLIF(real_name,''),username) AS name"

// optionCodes 是各种选择器要的权限，有其中一个就行。
var optionCodes = map[string][]string{
	"users":       {"flow:definition:list", "flow:definition:manage", handleTaskCode, manageCode},
	"roles":       {"flow:definition:list", "flow:definition:manage"},
	"definitions": viewCodes,
	"depts":       {manageCode},
}

// Options 供页面选择用户、角色、流程定义或部门，按关键字返回前 100 个有效的。传 ids 时改为按编号回显已选的（最多 100 个），
// 不看关键字，已失效的也返回并标出来，好让人知道该换掉谁。purpose 只用于选用户：只列能办理流程任务或能查看流程的人。
func (s *Service) Options(ctx context.Context, in fm.OptionQuery) (items []fm.Option, err error) {
	items = []fm.Option{}
	codes, ok := optionCodes[in.Kind]
	if !ok {
		return nil, invalid("flow.option_kind_invalid")
	}
	if err = require(ctx, codes...); err != nil {
		return
	}
	err = transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if len(in.IDs) > 0 {
			return selectedOptionsTx(ctx, tx, in.Kind, in.IDs, &items)
		}
		m, e := optionModel(ctx, tx, in)
		if e != nil {
			return e
		}
		return m.Order("id").Limit(100).Scan(&items)
	})
	return
}

func optionModel(ctx context.Context, tx gdb.TX, in fm.OptionQuery) (*gdb.Model, error) {
	keyword := pgmodel.LikeContains(in.Keyword)
	switch in.Kind {
	case "users":
		m := userQuery(ctx, tx)
		switch in.Purpose {
		case "handle":
			m = withHandlePermission(ctx, tx, m)
		case "view":
			m = withPermission(ctx, tx, m, viewCodes...)
		}
		return m.Fields("id,"+userNameColumn).Where("(username ILIKE ? OR real_name ILIKE ?)", keyword, keyword), nil
	case "roles":
		return roleQuery(ctx, tx).Fields("id,name").Where("name ILIKE ?", keyword), nil
	case "definitions":
		return definitionOptions(ctx, tx).Where("(name ILIKE ? OR code ILIKE ?)", keyword, keyword), nil
	}
	// 部门只列数据范围内的：选别的部门也查不到流程。
	scope, e := systemaccess.CurrentDataScope(ctx)
	if e != nil {
		return nil, e
	}
	m := deptOptions(ctx, tx).Where("name ILIKE ?", keyword)
	coverage := systemaccess.DataScopeCoverageFor(scope, systemaccess.DataScopeColumns{UserIdColumn: "initiator_id", DeptIdColumn: "dept_id"})
	if !coverage.All {
		m = m.WhereIn("id", coverage.DeptIds)
	}
	return m, nil
}

// definitionOptions 不分启用停用：停用的流程也有以前发起的实例要查。名称可以重复，带上编码区分。
func definitionOptions(ctx context.Context, tx gdb.TX) *gdb.Model {
	return dao.FlowDefinition.Ctx(ctx).TX(tx).Where(do.FlowDefinition{TenantId: bizctx.TenantID(ctx)}).Fields("id,name||' ('||code||')' AS name")
}

func deptOptions(ctx context.Context, tx gdb.TX) *gdb.Model {
	return dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: bizctx.TenantID(ctx)}).Fields("id,name")
}

func selectedOptionsTx(ctx context.Context, tx gdb.TX, kind string, ids []string, items *[]fm.Option) error {
	selected, e := positiveIDs(ids)
	if e != nil {
		return e
	}
	const inactiveColumn = "NOT (status=1 AND " + inValidPeriod + ") AS inactive"
	var m *gdb.Model
	switch kind {
	case "users":
		m = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: bizctx.TenantID(ctx)}).Fields("id," + userNameColumn + "," + inactiveColumn)
	case "roles":
		m = dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: bizctx.TenantID(ctx)}).Fields("id,name," + inactiveColumn)
	case "definitions":
		m = definitionOptions(ctx, tx)
	default:
		m = deptOptions(ctx, tx)
	}
	return m.WhereIn("id", selected).Order("id").Scan(items)
}
