package org

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
)

// DeptPageSize 是部门每批最多返回的条数：部门管理、部门选择框和角色授权都按上级分批取，一级很多时按它翻页。
const DeptPageSize = 100

// deptRow 是部门查询出的一行，部门管理和角色授权共用。
type deptRow struct {
	model.AuditInfo
	Id               int64  `json:"id"`
	Pid              int64  `json:"pid"`
	IdentitySourceId int64  `json:"identity_source_id"`
	Name             string `json:"name"`
	LeaderUserId     int64  `json:"leader_user_id"`
	LeaderUserName   string `json:"leader_user_name"`
	Status           int    `json:"status"`
	Sort             int    `json:"sort"`
	Remark           string `json:"remark"`
	TreePath         string `json:"tree_path"`
}

// deptQuery 是一次部门查询：条件、操作人的数据范围，以及关键字按哪些列搜。
type deptQuery struct {
	input   model.DeptListInput
	scope   systemaccess.DataScopeContext
	visible []int64
	filters listfilter.Filter
	keyword func(*gdb.Model, string) *gdb.Model
}

// DeptPage 是一批部门：Rows 按页面顺序排好，HasChildren 和 Paths 只含这一批里的部门。
type DeptPage struct {
	Rows        []deptRow
	Total       int
	HasChildren map[int64]bool
	Paths       map[int64][]model.DeptPathNode
}

func newDeptQuery(input model.DeptListInput, scope systemaccess.DataScopeContext) deptQuery {
	q := deptQuery{input: input, scope: scope}
	if scope.Scope != systemaccess.DataScopeAll {
		q.visible = ScopedVisibleDeptIds(scope)
	}
	if q.input.PageSize <= 0 || q.input.PageSize > DeptPageSize {
		q.input.PageSize = DeptPageSize
	}
	if q.input.Page <= 0 {
		q.input.Page = 1
	}
	q.input.Keyword = strings.TrimSpace(q.input.Keyword)
	return q
}

func (q deptQuery) limited() bool { return q.scope.Scope != systemaccess.DataScopeAll }

// flat 表示结果不是某个上级的直接下级：按编号回显和搜索都平铺返回，并带上各级上级的名称。
func (q deptQuery) flat() bool {
	return len(q.input.Ids) > 0 || q.input.Keyword != "" || q.input.Status != 0 || len(q.filters) > 0
}

// restrict 数据范围受限时只留下可见部门（ScopedVisibleDeptIds），与部门的单条检查一致。
func (q deptQuery) restrict(m *gdb.Model, alias string) *gdb.Model {
	if !q.limited() {
		return m
	}
	if len(q.visible) == 0 {
		return m.Where("1 = 0")
	}
	return m.Where(alias+".id = ANY(?::bigint[])", pgmodel.Int64ArrayLiteral(q.visible))
}

func (q deptQuery) model(ctx context.Context, tx gdb.TX, tenantID string) *gdb.Model {
	m := q.restrict(dao.AdminDept.Ctx(ctx).TX(tx).As("d").Where("d.tenant_id", tenantID), "d")
	if q.input.Within > 0 {
		m = m.Where("(d.id = ? OR d.tree_path LIKE ?)", q.input.Within, pgmodel.LikeContains(fmt.Sprintf("/%d/", q.input.Within)))
	}
	switch {
	case len(q.input.Ids) > 0:
		return m.Where("d.id = ANY(?::bigint[])", pgmodel.Int64ArrayLiteral(batchids.UniqueInt64s(q.input.Ids)))
	case q.flat():
		if q.input.Keyword != "" && q.keyword != nil {
			m = q.keyword(m, q.input.Keyword)
		}
		if q.input.Status != 0 {
			m = m.Where("d.status", q.input.Status)
		}
		return q.filters.Apply(m)
	case q.input.Pid > 0:
		return m.Where("d.pid", q.input.Pid)
	case q.input.Within > 0:
		return m.Where("d.id", q.input.Within)
	case q.limited():
		// 上级不可见的部门当作顶层，受限的管理员才能从自己的范围开始逐级展开。
		return m.Where("(d.pid = 0 OR NOT (d.pid = ANY(?::bigint[])))", pgmodel.Int64ArrayLiteral(q.visible))
	default:
		return m.Where("d.pid", 0)
	}
}

// pageTx 查一批部门，连同是否有可见下级和（平铺时）各级上级。
func (q deptQuery) pageTx(ctx context.Context, tx gdb.TX, tenantID string) (DeptPage, error) {
	page := DeptPage{}
	m := q.model(ctx, tx, tenantID)
	order := "d.sort ASC, d.id ASC"
	if q.flat() {
		order = "d.level ASC, d.sort ASC, d.id ASC"
	}
	if len(q.input.Ids) == 0 {
		total, err := m.Clone().Count()
		if err != nil || total == 0 {
			return page, err
		}
		page.Total = total
		m = m.Page(q.input.Page, q.input.PageSize)
	}
	// 负责人已删除时不再显示姓名，但保留 ID，方便管理员看出需要更换负责人。
	if err := m.LeftJoin("admin_user u", "u.tenant_id=d.tenant_id AND u.id=d.leader_user_id AND u.deleted_at IS NULL").
		Fields("d.identity_source_id, d.id, d.pid, d.name, d.leader_user_id, COALESCE(NULLIF(u.real_name, ''), u.username, '') AS leader_user_name, d.status, d.sort, d.remark, d.tree_path, d.created_by, d.updated_by, d.created_at, d.updated_at").
		Order(order).Scan(&page.Rows); err != nil {
		return page, err
	}
	if len(q.input.Ids) > 0 {
		page.Total = len(page.Rows)
	}
	var err error
	if page.HasChildren, err = q.childParentsTx(ctx, tx, tenantID, page.Rows); err != nil {
		return page, err
	}
	if q.flat() {
		page.Paths, err = q.pathsTx(ctx, tx, tenantID, page.Rows)
	}
	return page, err
}

// childParentsTx 返回这一批里有可见下级的部门：只按 (tenant_id, pid) 索引查这一批的下级。
func (q deptQuery) childParentsTx(ctx context.Context, tx gdb.TX, tenantID string, rows []deptRow) (map[int64]bool, error) {
	result := map[int64]bool{}
	if len(rows) == 0 {
		return result, nil
	}
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.Id
	}
	m := q.restrict(dao.AdminDept.Ctx(ctx).TX(tx).As("c").Where("c.tenant_id", tenantID), "c").
		Where("c.pid = ANY(?::bigint[])", pgmodel.Int64ArrayLiteral(ids))
	values, err := m.Fields("DISTINCT c.pid").Array()
	if err != nil {
		return nil, err
	}
	for _, value := range values {
		result[value.Int64()] = true
	}
	return result, nil
}

// pathsTx 按 tree_path 取这一批部门的各级上级名称；数据范围受限时跳过看不到的上级。
func (q deptQuery) pathsTx(ctx context.Context, tx gdb.TX, tenantID string, rows []deptRow) (map[int64][]model.DeptPathNode, error) {
	ancestors := map[int64][]int64{}
	var all []int64
	for _, row := range rows {
		for _, part := range strings.Split(row.TreePath, "/") {
			id, err := strconv.ParseInt(part, 10, 64)
			if err != nil || id <= 0 {
				continue
			}
			ancestors[row.Id] = append(ancestors[row.Id], id)
			all = append(all, id)
		}
	}
	result := map[int64][]model.DeptPathNode{}
	if len(all) == 0 {
		return result, nil
	}
	var named []struct {
		Id   int64
		Name string
	}
	m := q.restrict(dao.AdminDept.Ctx(ctx).TX(tx).As("p").Where("p.tenant_id", tenantID), "p").
		Where("p.id = ANY(?::bigint[])", pgmodel.Int64ArrayLiteral(batchids.UniqueInt64s(all)))
	if err := m.Fields("p.id, p.name").Scan(&named); err != nil {
		return nil, err
	}
	names := make(map[int64]string, len(named))
	for _, item := range named {
		names[item.Id] = item.Name
	}
	for id, chain := range ancestors {
		for _, ancestor := range chain {
			if name, ok := names[ancestor]; ok {
				result[id] = append(result[id], model.DeptPathNode{Id: ancestor, Name: name})
			}
		}
	}
	return result, nil
}

// deptManagementKeyword 部门管理按部门名称（内置部门按译文）或负责人姓名搜索；负责人只匹配操作人数据范围内的账号，
// 与列表只显示范围内负责人姓名一致。字段被隐藏时不参与搜索。
func deptManagementKeyword(ctx context.Context, tx gdb.TX, tenantID string, scope systemaccess.DataScopeContext) func(*gdb.Model, string) *gdb.Model {
	return func(m *gdb.Model, keyword string) *gdb.Model {
		condition, args := fieldpolicy.TranslatedKeywordSQL(ctx, "d.name", i18n.SeedKeys("dept"), keyword)
		builder := m.Builder().Where(condition, args...)
		if deptFieldVisible(ctx, "leaderUserName") {
			builder = builder.WhereOrIn("d.leader_user_id", visibleLeadersByName(ctx, tx, tenantID, scope, keyword))
		}
		return m.Where(builder)
	}
}

// visibleLeadersByName 是姓名（没有姓名时为用户名）包含关键字、并且在操作人数据范围内的账号。
func visibleLeadersByName(ctx context.Context, tx gdb.TX, tenantID string, scope systemaccess.DataScopeContext, keyword string) *gdb.Model {
	m := dao.AdminUser.Ctx(ctx).TX(tx).As("lu").Where("lu.tenant_id", tenantID).
		Where("COALESCE(NULLIF(lu.real_name, ''), lu.username) ILIKE ?", pgmodel.LikeContains(keyword))
	return systemaccess.ApplyDataScopeModelCondition(m, systemaccess.DataScopeColumns{Alias: "lu", UserIdColumn: "id", DeptIdColumn: "dept_id"}, scope).Fields("lu.id")
}

func deptFieldVisible(ctx context.Context, field string) bool {
	policy, _, ok := fieldpolicy.Current(ctx)
	return !ok || policy.CanView("system:dept", field)
}

// List 按上级分批查询部门（部门管理、部门选择框）：默认取上级的直接下级，搜索和按编号回显时平铺返回。
func (s *DeptService) List(ctx context.Context, input model.DeptListInput) (model.DeptListOutput, error) {
	output := model.DeptListOutput{Items: []model.DeptItem{}}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		q := newDeptQuery(input, scope)
		q.keyword = deptManagementKeyword(ctx, tx, tenantID, scope)
		if q.filters, err = listfilter.PrepareWith(ctx, tx, tenantID, "dept", input.Filters, nil, func(schema listfilter.Schema) {
			rule := schema["leaderUserName"]
			rule.Apply = func(m *gdb.Model, value any) *gdb.Model {
				return m.WhereIn("d.leader_user_id", visibleLeadersByName(ctx, tx, tenantID, scope, value.(string)))
			}
			schema["leaderUserName"] = rule
		}); err != nil {
			return err
		}
		page, err := q.pageTx(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		output.Total = page.Total
		output.Items, err = deptItemsTx(ctx, tx, tenantID, scope, page)
		return err
	})
	return output, err
}

func deptItemsTx(ctx context.Context, tx gdb.TX, tenantID string, scope systemaccess.DataScopeContext, page DeptPage) ([]model.DeptItem, error) {
	leaderIds := make([]int64, 0, len(page.Rows))
	for _, row := range page.Rows {
		if row.LeaderUserId > 0 && row.LeaderUserName != "" {
			leaderIds = append(leaderIds, row.LeaderUserId)
		}
	}
	visibleLeaders, err := visibleDeptLeadersTx(ctx, tx, tenantID, scope, leaderIds)
	if err != nil {
		return nil, err
	}
	items := make([]model.DeptItem, 0, len(page.Rows))
	for _, row := range page.Rows {
		// 负责人不在操作人数据范围内时只保留 ID：编辑部门时负责人不变，不显示范围外账号的姓名。
		if !visibleLeaders[row.LeaderUserId] {
			row.LeaderUserName = ""
		}
		items = append(items, model.DeptItem{
			CanReorder:       scope.Scope == systemaccess.DataScopeAll && row.IdentitySourceId == 0,
			AuditInfo:        row.AuditInfo,
			IdentitySourceId: row.IdentitySourceId,
			Id:               row.Id,
			Pid:              row.Pid,
			Name:             row.Name,
			LeaderUserId:     row.LeaderUserId,
			LeaderUserName:   row.LeaderUserName,
			Status:           row.Status,
			Sort:             row.Sort,
			Remark:           row.Remark,
			HasChildren:      page.HasChildren[row.Id],
			TreePath:         page.Paths[row.Id],
		})
	}
	err = audituser.FillTx(ctx, tx, tenantID, items, func(item *model.DeptItem) *model.AuditInfo {
		return &item.AuditInfo
	})
	return items, err
}

// DeptNode 是角色授权里的一个部门：只有名称和能否授出，不带负责人等部门管理的字段。
type DeptNode struct {
	Id, Pid     int64
	Name        string
	HasChildren bool
	TreePath    []model.DeptPathNode
}

// DeptNodesTx 供角色授权按上级分批选部门：可见范围与部门管理相同，关键字只按部门名称（内置部门按译文）搜索。
func DeptNodesTx(ctx context.Context, tx gdb.TX, tenantID string, scope systemaccess.DataScopeContext, input model.DeptListInput) ([]DeptNode, int, error) {
	q := newDeptQuery(model.DeptListInput{Pid: input.Pid, Ids: input.Ids, Keyword: input.Keyword, Page: input.Page, PageSize: input.PageSize}, scope)
	q.keyword = func(m *gdb.Model, keyword string) *gdb.Model {
		condition, args := i18n.SearchCondition(ctx, "d.name", "", i18n.SeedKeys("dept"), keyword)
		return m.Where(condition, args...)
	}
	page, err := q.pageTx(ctx, tx, tenantID)
	if err != nil {
		return nil, 0, err
	}
	nodes := make([]DeptNode, len(page.Rows))
	for i, row := range page.Rows {
		nodes[i] = DeptNode{Id: row.Id, Pid: row.Pid, Name: row.Name, HasChildren: page.HasChildren[row.Id], TreePath: page.Paths[row.Id]}
	}
	return nodes, page.Total, nil
}
