package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/utility"
)

const (
	DataScopeAll             = 1
	DataScopeDept            = 2
	DataScopeDeptAndChildren = 3
	DataScopeSelf            = 4
)

type dataScopeContext struct {
	Scope       int
	UserId      int64
	Username    string
	DeptId      int64
	DeptTreeIds []int64
}

type dataScopeColumns struct {
	Alias          string
	UserIdColumn   string
	UsernameColumn string
	DeptIdColumn   string
}

func (s *sRole) CurrentDataScope(ctx context.Context) (dataScopeContext, error) {
	r := g.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	username := r.GetCtxVar(consts.CtxKeyUsername).String()

	scope := dataScopeContext{
		Scope:    DataScopeSelf,
		UserId:   userId,
		Username: username,
	}

	var user struct {
		DeptId int64 `json:"dept_id"`
	}
	if err := g.DB().Ctx(ctx).Raw(
		"SELECT dept_id FROM admin_user WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL",
		userId, tenantId,
	).Scan(&user); err != nil {
		return scope, err
	}
	scope.DeptId = user.DeptId

	var roleRows []struct {
		RoleId    int64 `json:"role_id"`
		DataScope int   `json:"data_scope"`
	}
	if err := g.DB().Ctx(ctx).Raw(
		`SELECT r.id AS role_id, r.data_scope
		   FROM admin_role r
		   INNER JOIN admin_user_role ur ON ur.role_id = r.id
		  WHERE ur.user_id = $1
		    AND ur.tenant_id = $2
		    AND r.status = 1
		    AND r.deleted_at IS NULL`,
		userId, tenantId,
	).Scan(&roleRows); err != nil {
		return scope, err
	}

	roleScopes := make([]int, 0, len(roleRows))
	roleIds := make([]int64, 0, len(roleRows))
	for _, row := range roleRows {
		roleScopes = append(roleScopes, row.DataScope)
		roleIds = append(roleIds, row.RoleId)
	}
	scope.Scope = reduceDataScope(roleScopes)

	deptIds := []int64{}
	var err error
	switch scope.Scope {
	case DataScopeAll:
		return scope, nil
	case DataScopeDeptAndChildren:
		if scope.DeptId > 0 {
			deptIds, err = s.deptAndChildrenIds(ctx, tenantId, scope.DeptId)
			if err != nil {
				return scope, err
			}
		}
	case DataScopeDept:
		if scope.DeptId > 0 {
			deptIds = []int64{scope.DeptId}
		}
	}

	extraDeptIds, err := s.extraDeptScopeIds(ctx, tenantId, userId, roleIds)
	if err != nil {
		return scope, err
	}
	if len(extraDeptIds) > 0 {
		expandedExtraDeptIds, err := s.expandDeptIdsWithChildren(ctx, tenantId, extraDeptIds)
		if err != nil {
			return scope, err
		}
		deptIds = mergeDataScopeDeptIds(deptIds, expandedExtraDeptIds)
	}
	scope.DeptTreeIds = deptIds
	return scope, nil
}

func reduceDataScope(scopes []int) int {
	result := DataScopeSelf
	for _, scope := range scopes {
		switch scope {
		case DataScopeAll:
			return DataScopeAll
		case DataScopeDeptAndChildren:
			result = DataScopeDeptAndChildren
		case DataScopeDept:
			if result != DataScopeDeptAndChildren {
				result = DataScopeDept
			}
		}
	}
	return result
}

func (s *sRole) deptAndChildrenIds(ctx context.Context, tenantId string, deptId int64) ([]int64, error) {
	deptVals, err := g.DB().Ctx(ctx).Raw(
		`SELECT id
		   FROM admin_dept
		  WHERE tenant_id = $1
		    AND deleted_at IS NULL
		    AND (id = $2 OR tree_path LIKE $3)
		  ORDER BY id ASC`,
		tenantId, deptId, fmt.Sprintf("%%/%d/%%", deptId),
	).Array()
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(deptVals))
	for _, value := range deptVals {
		ids = append(ids, value.Int64())
	}
	if len(ids) == 0 {
		ids = append(ids, deptId)
	}
	return ids, nil
}

func (s *sRole) extraDeptScopeIds(ctx context.Context, tenantId string, userId int64, roleIds []int64) ([]int64, error) {
	deptIds := []int64{}
	if len(roleIds) > 0 {
		roleIds = uniqueInt64s(roleIds)
		roleVals, err := g.DB().Ctx(ctx).Raw(
			fmt.Sprintf("SELECT DISTINCT dept_id FROM admin_role_dept WHERE tenant_id = $1 AND role_id IN (%s)", buildInPlaceholders(roleIds, 2)),
			buildInArgs(tenantId, roleIds)...,
		).Array()
		if err != nil {
			return nil, err
		}
		for _, value := range roleVals {
			deptIds = append(deptIds, value.Int64())
		}
	}
	userVals, err := g.DB().Ctx(ctx).Raw(
		"SELECT DISTINCT dept_id FROM admin_user_data_scope WHERE tenant_id = $1 AND user_id = $2",
		tenantId, userId,
	).Array()
	if err != nil {
		return nil, err
	}
	for _, value := range userVals {
		deptIds = append(deptIds, value.Int64())
	}
	return uniqueInt64s(deptIds), nil
}

func (s *sRole) expandDeptIdsWithChildren(ctx context.Context, tenantId string, deptIds []int64) ([]int64, error) {
	expanded := []int64{}
	for _, deptId := range uniqueInt64s(deptIds) {
		if deptId <= 0 {
			continue
		}
		ids, err := s.deptAndChildrenIds(ctx, tenantId, deptId)
		if err != nil {
			return nil, err
		}
		expanded = mergeDataScopeDeptIds(expanded, ids)
	}
	return expanded, nil
}

func buildDataScopeCondition(alias string, scope dataScopeContext, startIdx int) (string, []interface{}, int) {
	return buildDataScopeConditionWithColumns(dataScopeColumns{
		Alias:        alias,
		UserIdColumn: "user_id",
		DeptIdColumn: "dept_id",
	}, scope, startIdx)
}

func buildCreatorDataScopeJoin(recordAlias, creatorAlias string) string {
	return fmt.Sprintf(
		" LEFT JOIN admin_user %s ON %s.id = %s AND %s.tenant_id = %s AND %s.deleted_at IS NULL",
		creatorAlias,
		creatorAlias,
		qualifyColumn(recordAlias, "created_by"),
		creatorAlias,
		qualifyColumn(recordAlias, "tenant_id"),
		creatorAlias,
	)
}

func buildCreatorDataScopeCondition(creatorAlias string, scope dataScopeContext, startIdx int) (string, []interface{}, int) {
	return buildDataScopeConditionWithColumns(dataScopeColumns{
		Alias:        creatorAlias,
		UserIdColumn: "id",
		DeptIdColumn: "dept_id",
	}, scope, startIdx)
}

func buildPlatformAwareCreatorDataScopeCondition(recordAlias, creatorAlias string, scope dataScopeContext, startIdx int) (string, []interface{}, int) {
	condition, args, nextIdx := buildCreatorDataScopeCondition(creatorAlias, scope, startIdx)
	if condition == "" {
		return "", args, nextIdx
	}
	return fmt.Sprintf(
		" AND ((%s.scope = 'platform' AND %s.tenant_id = 'default') OR (%s))",
		recordAlias,
		recordAlias,
		strings.TrimPrefix(condition, " AND "),
	), args, nextIdx
}

func checkCreatorDataScopeAccess(ctx context.Context, tableName, recordAlias string, id int64) error {
	scope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if scope.Scope == DataScopeAll {
		return nil
	}
	tenantId := tenantIdFromContext(ctx)
	creatorAlias := "creator"
	creatorJoin := buildCreatorDataScopeJoin(recordAlias, creatorAlias)
	dataScopeCondition, dataScopeArgs, _ := buildCreatorDataScopeCondition(creatorAlias, scope, 3)
	args := append([]interface{}{id, tenantId}, dataScopeArgs...)
	value, err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf(
			"SELECT COUNT(*) FROM %s %s%s WHERE %s.id = $1 AND %s.tenant_id = $2 AND %s.deleted_at IS NULL%s",
			tableName,
			recordAlias,
			creatorJoin,
			recordAlias,
			recordAlias,
			recordAlias,
			dataScopeCondition,
		),
		args...,
	).Value()
	if err != nil {
		return err
	}
	if value.Int() == 0 {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无数据权限")
	}
	return nil
}

func checkDeptDataScopeAccess(ctx context.Context, deptId int64) error {
	scope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if scope.Scope == DataScopeAll {
		return nil
	}
	if dataScopeAllowsDept(scope, deptId) {
		return nil
	}
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无数据权限")
}

func checkUserDataScopeAccess(ctx context.Context, targetUserId int64) error {
	scope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if scope.Scope == DataScopeAll {
		return nil
	}
	tenantId := tenantIdFromContext(ctx)
	condition, args, _ := buildDataScopeConditionWithColumns(dataScopeColumns{
		Alias:        "u",
		UserIdColumn: "id",
		DeptIdColumn: "dept_id",
	}, scope, 3)
	queryArgs := append([]interface{}{targetUserId, tenantId}, args...)
	value, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM admin_user u WHERE u.id = $1 AND u.tenant_id = $2 AND u.deleted_at IS NULL"+condition,
		queryArgs...,
	).Value()
	if err != nil {
		return err
	}
	if value.Int() == 0 {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无数据权限")
	}
	return nil
}

func buildDataScopeConditionWithColumns(columns dataScopeColumns, scope dataScopeContext, startIdx int) (string, []interface{}, int) {
	if scope.Scope == DataScopeAll {
		return "", nil, startIdx
	}

	deptIds := scope.DeptTreeIds
	if len(deptIds) == 0 && scope.Scope != DataScopeSelf && scope.DeptId > 0 {
		deptIds = []int64{scope.DeptId}
	}
	if len(deptIds) > 0 && columns.DeptIdColumn != "" {
		deptColumn := qualifyColumn(columns.Alias, columns.DeptIdColumn)
		if scope.Scope == DataScopeSelf {
			userCondition, userArgs, userNextIdx := buildSelfDataScopeCondition(columns, scope, startIdx)
			if userCondition != "" {
				return fmt.Sprintf(" AND (%s OR %s IN (%s))", userCondition, deptColumn, buildCompactPlaceholders(len(deptIds), userNextIdx)), append(userArgs, int64Args(deptIds)...), userNextIdx + len(deptIds)
			}
		}
		return fmt.Sprintf(" AND %s IN (%s)", deptColumn, buildCompactPlaceholders(len(deptIds), startIdx)), int64Args(deptIds), startIdx + len(deptIds)
	}

	userCondition, args, nextIdx := buildSelfDataScopeCondition(columns, scope, startIdx)
	if userCondition != "" {
		return " AND " + userCondition, args, nextIdx
	}

	return " AND 1 = 0", nil, startIdx
}

func buildSelfDataScopeCondition(columns dataScopeColumns, scope dataScopeContext, startIdx int) (string, []interface{}, int) {
	if columns.UserIdColumn != "" {
		return fmt.Sprintf("%s = $%d", qualifyColumn(columns.Alias, columns.UserIdColumn), startIdx), []interface{}{scope.UserId}, startIdx + 1
	}
	if columns.UsernameColumn != "" {
		return fmt.Sprintf("%s = $%d", qualifyColumn(columns.Alias, columns.UsernameColumn), startIdx), []interface{}{scope.Username}, startIdx + 1
	}
	return "", nil, startIdx
}

func qualifyColumn(alias, column string) string {
	if strings.TrimSpace(alias) == "" {
		return column
	}
	return alias + "." + column
}

func buildCompactPlaceholders(count int, startIdx int) string {
	parts := make([]string, 0, count)
	for i := 0; i < count; i++ {
		parts = append(parts, fmt.Sprintf("$%d", startIdx+i))
	}
	return strings.Join(parts, ",")
}

func int64Args(values []int64) []interface{} {
	args := make([]interface{}, 0, len(values))
	for _, value := range values {
		args = append(args, value)
	}
	return args
}

func mergeDataScopeDeptIds(values ...[]int64) []int64 {
	seen := map[int64]bool{}
	result := []int64{}
	for _, group := range values {
		for _, value := range group {
			if value <= 0 || seen[value] {
				continue
			}
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func loadRoleDeptIds(ctx context.Context, tenantId string, roleId int64) ([]int64, error) {
	vals, err := g.DB().Ctx(ctx).Raw(
		"SELECT dept_id FROM admin_role_dept WHERE tenant_id = $1 AND role_id = $2 ORDER BY dept_id ASC",
		tenantId, roleId,
	).Array()
	if err != nil {
		return nil, err
	}
	deptIds := make([]int64, 0, len(vals))
	for _, value := range vals {
		deptIds = append(deptIds, value.Int64())
	}
	return deptIds, nil
}

func loadUserDeptScopeIds(ctx context.Context, tenantId string, userId int64) ([]int64, error) {
	vals, err := g.DB().Ctx(ctx).Raw(
		"SELECT dept_id FROM admin_user_data_scope WHERE tenant_id = $1 AND user_id = $2 ORDER BY dept_id ASC",
		tenantId, userId,
	).Array()
	if err != nil {
		return nil, err
	}
	deptIds := make([]int64, 0, len(vals))
	for _, value := range vals {
		deptIds = append(deptIds, value.Int64())
	}
	return deptIds, nil
}

func replaceRoleDeptIds(ctx context.Context, tenantId string, roleId int64, deptIds []int64, createdBy int64, now string) error {
	if _, err := g.DB().Ctx(ctx).Exec(ctx, "DELETE FROM admin_role_dept WHERE role_id = $1 AND tenant_id = $2", roleId, tenantId); err != nil {
		return err
	}
	for _, deptId := range uniqueInt64s(deptIds) {
		if deptId <= 0 {
			continue
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			`INSERT INTO admin_role_dept (id, tenant_id, role_id, dept_id, created_by, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			utility.GenID(), tenantId, roleId, deptId, createdBy, now,
		); err != nil {
			return err
		}
	}
	return nil
}

func replaceUserDeptScopeIds(ctx context.Context, tenantId string, userId int64, deptIds []int64, createdBy int64, now string) error {
	if _, err := g.DB().Ctx(ctx).Exec(ctx, "DELETE FROM admin_user_data_scope WHERE user_id = $1 AND tenant_id = $2", userId, tenantId); err != nil {
		return err
	}
	for _, deptId := range uniqueInt64s(deptIds) {
		if deptId <= 0 {
			continue
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			`INSERT INTO admin_user_data_scope (id, tenant_id, user_id, dept_id, created_by, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			utility.GenID(), tenantId, userId, deptId, createdBy, now,
		); err != nil {
			return err
		}
	}
	return nil
}

func ensureTenantDeptIdsAssignable(ctx context.Context, tenantId string, deptIds []int64) error {
	deptIds = uniqueInt64s(deptIds)
	if len(deptIds) == 0 {
		return nil
	}
	value, err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf("SELECT COUNT(*) FROM admin_dept WHERE tenant_id = $1 AND id IN (%s) AND deleted_at IS NULL", buildInPlaceholders(deptIds, 2)),
		buildInArgs(tenantId, deptIds)...,
	).Value()
	if err != nil {
		return err
	}
	if value.Int() != len(deptIds) {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无部门数据权限")
	}
	return nil
}

func ensureDeptScopeGrantAssignable(ctx context.Context, deptIds []int64) error {
	deptIds = uniqueInt64s(deptIds)
	if len(deptIds) == 0 {
		return nil
	}
	scope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if scope.Scope == DataScopeAll {
		return nil
	}
	for _, deptId := range deptIds {
		if !dataScopeAllowsDept(scope, deptId) {
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无部门数据权限")
		}
	}
	return nil
}

func ensureRoleDataScopeAssignable(ctx context.Context, dataScope int, deptIds []int64) error {
	currentScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if currentScope.Scope == DataScopeAll {
		return nil
	}
	if dataScope == DataScopeAll {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无权授予全部数据权限")
	}
	for _, deptId := range uniqueInt64s(deptIds) {
		if !dataScopeAllowsDept(currentScope, deptId) {
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无部门数据权限")
		}
	}
	return nil
}

func dataScopeAllowsDept(scope dataScopeContext, deptId int64) bool {
	deptIds := scope.DeptTreeIds
	if len(deptIds) == 0 && scope.Scope != DataScopeSelf && scope.DeptId > 0 {
		deptIds = []int64{scope.DeptId}
	}
	for _, id := range deptIds {
		if id == deptId {
			return true
		}
	}
	return false
}
