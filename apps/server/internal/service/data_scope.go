package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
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

	roleVals, err := g.DB().Ctx(ctx).Raw(
		`SELECT r.data_scope
		   FROM admin_role r
		   INNER JOIN admin_user_role ur ON ur.role_id = r.id
		  WHERE ur.user_id = $1
		    AND ur.tenant_id = $2
		    AND r.status = 1
		    AND r.deleted_at IS NULL`,
		userId, tenantId,
	).Array()
	if err != nil {
		return scope, err
	}

	roleScopes := make([]int, 0, len(roleVals))
	for _, value := range roleVals {
		roleScopes = append(roleScopes, value.Int())
	}
	scope.Scope = reduceDataScope(roleScopes)
	if scope.Scope == DataScopeDeptAndChildren && scope.DeptId > 0 {
		scope.DeptTreeIds, err = s.deptAndChildrenIds(ctx, tenantId, scope.DeptId)
		if err != nil {
			return scope, err
		}
	}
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

func buildDataScopeCondition(alias string, scope dataScopeContext, startIdx int) (string, []interface{}, int) {
	return buildDataScopeConditionWithColumns(dataScopeColumns{
		Alias:        alias,
		UserIdColumn: "user_id",
		DeptIdColumn: "dept_id",
	}, scope, startIdx)
}

func buildDataScopeConditionWithColumns(columns dataScopeColumns, scope dataScopeContext, startIdx int) (string, []interface{}, int) {
	if scope.Scope == DataScopeAll {
		return "", nil, startIdx
	}

	if scope.Scope == DataScopeDeptAndChildren && columns.DeptIdColumn != "" {
		deptIds := scope.DeptTreeIds
		if len(deptIds) == 0 && scope.DeptId > 0 {
			deptIds = []int64{scope.DeptId}
		}
		if len(deptIds) > 0 {
			return fmt.Sprintf(" AND %s IN (%s)", qualifyColumn(columns.Alias, columns.DeptIdColumn), buildCompactPlaceholders(len(deptIds), startIdx)), int64Args(deptIds), startIdx + len(deptIds)
		}
	}

	if scope.Scope == DataScopeDept && columns.DeptIdColumn != "" && scope.DeptId > 0 {
		return fmt.Sprintf(" AND %s = $%d", qualifyColumn(columns.Alias, columns.DeptIdColumn), startIdx), []interface{}{scope.DeptId}, startIdx + 1
	}

	if columns.UserIdColumn != "" {
		return fmt.Sprintf(" AND %s = $%d", qualifyColumn(columns.Alias, columns.UserIdColumn), startIdx), []interface{}{scope.UserId}, startIdx + 1
	}
	if columns.UsernameColumn != "" {
		return fmt.Sprintf(" AND %s = $%d", qualifyColumn(columns.Alias, columns.UsernameColumn), startIdx), []interface{}{scope.Username}, startIdx + 1
	}
	return " AND 1 = 0", nil, startIdx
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
