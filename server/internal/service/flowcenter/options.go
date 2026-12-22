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

// definitionCatalogCodes 是能看到全部流程的权限；其他人只能选到自己参与过的流程，看不到公司里还有哪些流程。
var definitionCatalogCodes = []string{"flow:definition:list", "flow:definition:manage", manageCode}

// Options 供页面选择用户、角色、流程定义或部门，按关键字返回前 100 个有效的。传 ids 时改为按编号回显已选的（最多 100 个），
// 不看关键字；用户、角色已失效的也返回并标出来，好让人知道该换掉谁。purpose 只用于选用户：只列能办理流程任务或能查看流程的人。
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
		m, id, e := optionModel(ctx, tx, in)
		if e != nil {
			return e
		}
		return m.Order(id).Limit(100).Scan(&items)
	})
	return
}

// optionModel 返回按关键字查选项的查询，和它的编号列。
func optionModel(ctx context.Context, tx gdb.TX, in fm.OptionQuery) (m *gdb.Model, id string, err error) {
	keyword := pgmodel.LikeContains(in.Keyword)
	switch in.Kind {
	case "users":
		m = userQuery(ctx, tx)
		switch in.Purpose {
		case "handle":
			m = withHandlePermission(ctx, tx, m)
		case "view":
			m = withPermission(ctx, tx, m, viewCodes...)
		}
		return m.Fields("id,"+userNameColumn).Where("(username ILIKE ? OR real_name ILIKE ?)", keyword, keyword), "id", nil
	case "roles":
		return roleQuery(ctx, tx).Fields("id,name").Where("name ILIKE ?", keyword), "id", nil
	case "definitions":
		if m, err = definitionOptions(ctx, tx); err != nil {
			return nil, "", err
		}
		return m.Where("(v.name ILIKE ? OR d.code ILIKE ?)", keyword, keyword), "d.id", nil
	}
	if m, err = deptOptions(ctx, tx); err != nil {
		return nil, "", err
	}
	return m.Where("name ILIKE ?", keyword), "id", nil
}

// definitionOptions 查用来筛选实例的流程：发布过的才有实例，名称用发布版的（草稿改了名没发布时不外露），可以重复，带上编码区分；
// 停用的也列，以前发起的实例还要查。没有查看流程定义、管理实例权限的人只列自己发起、收到过待办或抄送、转交过的。
func definitionOptions(ctx context.Context, tx gdb.TX) (*gdb.Model, error) {
	tenant, user := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	m := dao.FlowDefinition.Ctx(ctx).TX(tx).As("d").InnerJoin(dao.FlowVersion.Table()+" v", "v.tenant_id=d.tenant_id AND v.id=d.published_version_id").
		Where("d.tenant_id", tenant).Fields("d.id,v.name||' ('||d.code||')' AS name")
	all, e := systemaccess.HasAnyAccessCode(ctx, user, definitionCatalogCodes)
	if e != nil || all {
		return m, e
	}
	return m.Where(`d.id IN (SELECT i.definition_id FROM flow_instance i WHERE i.tenant_id=? AND i.initiator_id=?
 UNION SELECT i.definition_id FROM flow_instance i WHERE i.tenant_id=? AND i.id IN (SELECT ft.instance_id FROM flow_task ft WHERE ft.tenant_id=? AND ft.assignee_id=?
 UNION ALL SELECT fe.instance_id FROM flow_event fe WHERE fe.tenant_id=? AND fe.actor_id=? AND fe.action='transfer'))`, tenant, user, tenant, tenant, user, tenant, user), nil
}

// deptOptions 只查数据范围内的部门：选别的部门也查不到流程，按编号回显时也不能探出看不到的部门名称。
func deptOptions(ctx context.Context, tx gdb.TX) (*gdb.Model, error) {
	scope, e := systemaccess.CurrentDataScope(ctx)
	if e != nil {
		return nil, e
	}
	m := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: bizctx.TenantID(ctx)}).Fields("id,name")
	coverage := systemaccess.DataScopeCoverageFor(scope, systemaccess.DataScopeColumns{UserIdColumn: "initiator_id", DeptIdColumn: "dept_id"})
	if !coverage.All {
		m = m.WhereIn("id", coverage.DeptIds)
	}
	return m, nil
}

func selectedOptionsTx(ctx context.Context, tx gdb.TX, kind string, ids []string, items *[]fm.Option) error {
	selected, e := positiveIDs(ids)
	if e != nil {
		return e
	}
	const inactiveColumn = "NOT (status=1 AND " + inValidPeriod + ") AS inactive"
	var m *gdb.Model
	id := "id"
	switch kind {
	case "users":
		m = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: bizctx.TenantID(ctx)}).Fields("id," + userNameColumn + "," + inactiveColumn)
	case "roles":
		m = dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: bizctx.TenantID(ctx)}).Fields("id,name," + inactiveColumn)
	case "definitions":
		id = "d.id"
		m, e = definitionOptions(ctx, tx)
	default:
		m, e = deptOptions(ctx, tx)
	}
	if e != nil {
		return e
	}
	return m.WhereIn(id, selected).Order(id).Scan(items)
}
