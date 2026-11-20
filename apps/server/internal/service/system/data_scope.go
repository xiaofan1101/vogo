package system

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/security/identityaccess"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

const (
	DataScopeAll             = 1
	DataScopeDept            = 2
	DataScopeDeptAndChildren = 3
	DataScopeSelf            = 4
)

// maxRoleDeptIds 角色自定义部门和范围预览一次最多提交的部门数（与接口校验 max-length 一致）。补充部门包含全部下级，
// 前端只提交选中子树的根部门；上千个互不包含的子树已不是正常配置，应改选上级部门。
const maxRoleDeptIds = 1000

type DataScopeContext struct {
	Scope       int
	UserId      int64
	Username    string
	DeptId      int64
	DeptTreeIds []int64
}

type DataScopeColumns struct {
	Alias          string
	UserIdColumn   string
	UsernameColumn string
	DeptIdColumn   string
}

// CurrentDataScope 读取操作人的数据范围；加入调用方的租户事务，没有时开启一个。
func (s *sRole) CurrentDataScope(ctx context.Context) (DataScopeContext, error) {
	var scope DataScopeContext
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		var err error
		scope, err = s.currentDataScope(ctx, tx)
		return err
	})
	return scope, err
}

func (s *sRole) CurrentDataScopeTx(ctx context.Context, tx gdb.TX) (DataScopeContext, error) {
	return s.currentDataScope(ctx, tx)
}

func (s *sRole) currentDataScope(ctx context.Context, tx gdb.TX) (DataScopeContext, error) {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	scope := DataScopeContext{
		Scope:  DataScopeSelf,
		UserId: userId,
	}

	var user struct {
		DeptId   int64  `json:"dept_id"`
		Username string `json:"username"`
	}
	if err := bindDataScopeTransaction(dao.AdminUser.Ctx(ctx), tx).
		Fields("dept_id, username").
		Where(do.AdminUser{Id: userId, TenantId: tenantId}).
		Scan(&user); err != nil {
		if dbmodel.IsNoRows(err) {
			return scope, AuthSessionExpiredError()
		}
		return scope, err
	}
	scope.DeptId = user.DeptId
	// 异步导出等后台任务没有登录时的用户名，按账号当前的用户名过滤“仅本人”的记录。
	scope.Username = user.Username

	var roleRows []struct {
		RoleId    int64 `json:"role_id"`
		DataScope int   `json:"data_scope"`
	}
	if err := bindDataScopeTransaction(dao.AdminRole.Ctx(ctx), tx).
		As("r").
		Unscoped().InnerJoin(identityaccess.Roles+" ur", "ur.role_id = r.id AND ur.tenant_id = r.tenant_id").Where("r.deleted_at IS NULL").
		Fields("r.id AS role_id, r.data_scope").
		Where("ur.user_id", userId).
		Where("ur.tenant_id", tenantId).
		Where("r.tenant_id", tenantId).
		Where("r.status", 1).
		Where("(r.valid_from IS NULL OR r.valid_from <= NOW())").
		Where("(r.valid_until IS NULL OR r.valid_until >= NOW())").
		Scan(&roleRows); err != nil {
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
			deptIds, err = s.deptAndChildrenIds(ctx, tx, tenantId, scope.DeptId)
			if err != nil {
				return scope, err
			}
		}
	case DataScopeDept:
		if scope.DeptId > 0 {
			deptIds = []int64{scope.DeptId}
		}
	}

	extraDeptIds, err := s.ExtraDeptScopeIds(ctx, tx, tenantId, userId, roleIds)
	if err != nil {
		return scope, err
	}
	if len(extraDeptIds) > 0 {
		expandedExtraDeptIds, err := s.expandDeptIdsWithChildren(ctx, tx, tenantId, extraDeptIds)
		if err != nil {
			return scope, err
		}
		deptIds = MergeDataScopeDeptIds(deptIds, expandedExtraDeptIds)
	}
	scope.DeptTreeIds = deptIds
	return scope, nil
}

func bindDataScopeTransaction(model *gdb.Model, tx gdb.TX) *gdb.Model {
	if tx != nil {
		return model.TX(tx)
	}
	return model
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

func (s *sRole) deptAndChildrenIds(ctx context.Context, tx gdb.TX, tenantId string, deptId int64) ([]int64, error) {
	deptVals, err := bindDataScopeTransaction(dao.AdminDept.Ctx(ctx), tx).
		Fields("id").
		Where(do.AdminDept{TenantId: tenantId}).
		Where("(id = ? OR tree_path LIKE ?)", deptId, fmt.Sprintf("%%/%d/%%", deptId)).
		Order("id ASC").
		Array()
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

func (s *sRole) ExtraDeptScopeIds(ctx context.Context, tx gdb.TX, tenantId string, userId int64, roleIds []int64) ([]int64, error) {
	deptIds := []int64{}
	if len(roleIds) > 0 {
		roleIds = batchids.UniqueInt64s(roleIds)
		roleVals, err := bindDataScopeTransaction(dao.AdminRoleDept.Ctx(ctx), tx).
			Fields("DISTINCT dept_id").
			Where(do.AdminRoleDept{TenantId: tenantId}).
			WhereIn("role_id", roleIds).
			Array()
		if err != nil {
			return nil, err
		}
		for _, value := range roleVals {
			deptIds = append(deptIds, value.Int64())
		}
	}
	userVals, err := bindDataScopeTransaction(dao.AdminUserDataScope.Ctx(ctx), tx).
		Fields("DISTINCT dept_id").
		Where(do.AdminUserDataScope{TenantId: tenantId, UserId: userId}).
		Array()
	if err != nil {
		return nil, err
	}
	for _, value := range userVals {
		deptIds = append(deptIds, value.Int64())
	}
	return batchids.UniqueInt64s(deptIds), nil
}

// expandDeptIdsWithChildren 返回部门连同全部下级：提交的部门本身（不存在的也保留）加上 tree_path 经过它们的部门。
// 一条查询完成、按集合合并，查询次数与部门数无关。
func (s *sRole) expandDeptIdsWithChildren(ctx context.Context, tx gdb.TX, tenantId string, deptIds []int64) ([]int64, error) {
	roots := MergeDataScopeDeptIds(deptIds)
	if len(roots) == 0 {
		return roots, nil
	}
	ancestors := make([]string, len(roots))
	for i, id := range roots {
		ancestors[i] = strconv.FormatInt(id, 10)
	}
	// tree_path 形如 0/12/34/，按 / 切开就是全部上级；整组部门作为一个数组参数传入，参数个数也与部门数无关。
	values, err := bindDataScopeTransaction(dao.AdminDept.Ctx(ctx), tx).
		Fields("id").
		Where(do.AdminDept{TenantId: tenantId}).
		Where("string_to_array(tree_path, '/') && ?::text[]", "{"+strings.Join(ancestors, ",")+"}").
		Order("id ASC").
		Array()
	if err != nil {
		return nil, err
	}
	return MergeDataScopeDeptIds(roots, gconv.Int64s(values)), nil
}

func buildDataScopeCondition(alias string, scope DataScopeContext, startIdx int) (string, []interface{}, int) {
	return buildDataScopeConditionWithColumns(DataScopeColumns{
		Alias:        alias,
		UserIdColumn: "user_id",
		DeptIdColumn: "dept_id",
	}, scope, startIdx)
}

func ApplyDataScopeModelCondition(model *gdb.Model, columns DataScopeColumns, scope DataScopeContext) *gdb.Model {
	if scope.Scope == DataScopeAll {
		return model
	}

	deptIds := scope.DeptTreeIds
	if len(deptIds) == 0 && scope.Scope != DataScopeSelf && scope.DeptId > 0 {
		deptIds = []int64{scope.DeptId}
	}
	if len(deptIds) > 0 && columns.DeptIdColumn != "" {
		deptColumn := qualifyColumn(columns.Alias, columns.DeptIdColumn)
		if scope.Scope == DataScopeSelf {
			userCondition, userArgs := buildSelfDataScopeModelCondition(columns, scope)
			if userCondition != "" {
				args := append(userArgs, int64Args(deptIds)...)
				return model.Where(fmt.Sprintf("(%s OR %s IN (%s))", userCondition, deptColumn, BuildQuestionPlaceholders(len(deptIds))), args...)
			}
		}
		return model.Where(fmt.Sprintf("%s IN (%s)", deptColumn, BuildQuestionPlaceholders(len(deptIds))), int64Args(deptIds)...)
	}

	userCondition, args := buildSelfDataScopeModelCondition(columns, scope)
	if userCondition != "" {
		return model.Where(userCondition, args...)
	}
	return model.Where("1 = 0")
}

func buildSelfDataScopeModelCondition(columns DataScopeColumns, scope DataScopeContext) (string, []interface{}) {
	if columns.UserIdColumn != "" {
		return fmt.Sprintf("%s = ?", qualifyColumn(columns.Alias, columns.UserIdColumn)), []interface{}{scope.UserId}
	}
	if columns.UsernameColumn != "" {
		return fmt.Sprintf("%s = ?", qualifyColumn(columns.Alias, columns.UsernameColumn)), []interface{}{scope.Username}
	}
	return "", nil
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

func buildCreatorDataScopeCondition(creatorAlias string, scope DataScopeContext, startIdx int) (string, []interface{}, int) {
	return buildDataScopeConditionWithColumns(DataScopeColumns{
		Alias:        creatorAlias,
		UserIdColumn: "id",
		DeptIdColumn: "dept_id",
	}, scope, startIdx)
}

func buildPlatformAwareCreatorDataScopeCondition(recordAlias, creatorAlias string, scope DataScopeContext, startIdx int) (string, []interface{}, int) {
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

func CheckCreatorDataScopeAccess(ctx context.Context, tableName, recordAlias string, id int64) error {
	scope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if scope.Scope == DataScopeAll {
		return nil
	}
	query, args := creatorDataScopeAccessQuery(scope, bizctx.TenantIDOrDefault(ctx), tableName, recordAlias, id)
	value, err := g.DB().Ctx(ctx).Raw(query, args...).Value()
	if err != nil {
		return err
	}
	if value.Int() == 0 {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无数据权限")
	}
	return nil
}

func CheckCreatorDataScopeAccessTx(ctx context.Context, tx gdb.TX, tableName, recordAlias string, id int64) error {
	scope, err := Role().CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	if scope.Scope == DataScopeAll {
		return nil
	}
	query, args := creatorDataScopeAccessQuery(scope, bizctx.TenantIDOrDefault(ctx), tableName, recordAlias, id)
	value, err := tx.Raw(query, args...).Value()
	if err != nil {
		return err
	}
	if value.Int() == 0 {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无数据权限")
	}
	return nil
}

func creatorDataScopeAccessQuery(scope DataScopeContext, tenantId, tableName, recordAlias string, id int64) (string, []interface{}) {
	creatorAlias := "creator"
	creatorJoin := buildCreatorDataScopeJoin(recordAlias, creatorAlias)
	dataScopeCondition, dataScopeArgs, _ := buildCreatorDataScopeCondition(creatorAlias, scope, 3)
	args := append([]interface{}{id, tenantId}, dataScopeArgs...)
	query := fmt.Sprintf(
		"SELECT COUNT(*) FROM %s %s%s WHERE %s.id = $1 AND %s.tenant_id = $2 AND %s.deleted_at IS NULL%s",
		tableName,
		recordAlias,
		creatorJoin,
		recordAlias,
		recordAlias,
		recordAlias,
		dataScopeCondition,
	)
	return query, args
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
	return checkUserDataScopeAccessWithScope(ctx, nil, scope, err, targetUserId)
}

func checkUserDataScopeAccessTx(ctx context.Context, tx gdb.TX, targetUserId int64) error {
	scope, err := Role().CurrentDataScopeTx(ctx, tx)
	return checkUserDataScopeAccessWithScope(ctx, tx, scope, err, targetUserId)
}

func checkUserDataScopeAccessWithScope(
	ctx context.Context,
	tx gdb.TX,
	scope DataScopeContext,
	scopeErr error,
	targetUserId int64,
) error {
	if scopeErr != nil {
		return scopeErr
	}
	if scope.Scope == DataScopeAll {
		return nil
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	model := bindDataScopeTransaction(dao.AdminUser.Ctx(ctx), tx).
		As("u").
		Where("u.id", targetUserId).
		Where("u.tenant_id", tenantId)
	model = ApplyDataScopeModelCondition(model, DataScopeColumns{
		Alias:        "u",
		UserIdColumn: "id",
		DeptIdColumn: "dept_id",
	}, scope)
	count, err := model.Count()
	if err != nil {
		return err
	}
	if count == 0 {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无数据权限")
	}
	return nil
}

func buildDataScopeConditionWithColumns(columns DataScopeColumns, scope DataScopeContext, startIdx int) (string, []interface{}, int) {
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

func buildSelfDataScopeCondition(columns DataScopeColumns, scope DataScopeContext, startIdx int) (string, []interface{}, int) {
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

func BuildQuestionPlaceholders(count int) string {
	parts := make([]string, 0, count)
	for i := 0; i < count; i++ {
		parts = append(parts, "?")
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

func MergeDataScopeDeptIds(values ...[]int64) []int64 {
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
	vals, err := dao.AdminRoleDept.Ctx(ctx).
		Fields("dept_id").
		Where(do.AdminRoleDept{TenantId: tenantId, RoleId: roleId}).
		Order("dept_id ASC").
		Array()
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
	vals, err := dao.AdminUserDataScope.Ctx(ctx).
		Fields("dept_id").
		Where(do.AdminUserDataScope{TenantId: tenantId, UserId: userId}).
		Order("dept_id ASC").
		Array()
	if err != nil {
		return nil, err
	}
	deptIds := make([]int64, 0, len(vals))
	for _, value := range vals {
		deptIds = append(deptIds, value.Int64())
	}
	return deptIds, nil
}

func replaceRoleDeptIds(ctx context.Context, tenantId string, roleId int64, deptIds []int64, createdBy int64) error {
	return replaceRoleDeptIdsModel(dao.AdminRoleDept.Ctx(ctx), tenantId, roleId, deptIds, createdBy)
}

func replaceRoleDeptIdsTx(ctx context.Context, tx gdb.TX, tenantId string, roleId int64, deptIds []int64, createdBy int64) error {
	return replaceRoleDeptIdsModel(dao.AdminRoleDept.Ctx(ctx).TX(tx), tenantId, roleId, deptIds, createdBy)
}

func replaceRoleDeptIdsModel(roleDeptModel *gdb.Model, tenantId string, roleId int64, deptIds []int64, createdBy int64) error {
	if _, err := roleDeptModel.Where(do.AdminRoleDept{RoleId: roleId, TenantId: tenantId}).Delete(); err != nil {
		return err
	}
	for _, deptId := range batchids.UniqueInt64s(deptIds) {
		if deptId <= 0 {
			continue
		}
		if _, err := roleDeptModel.Data(do.AdminRoleDept{
			Id:        utility.GenID(),
			TenantId:  tenantId,
			RoleId:    roleId,
			DeptId:    deptId,
			CreatedBy: createdBy,
		}).Insert(); err != nil {
			return err
		}
	}
	return nil
}

func replaceUserDeptScopeIds(ctx context.Context, tenantId string, userId int64, deptIds []int64, createdBy int64) error {
	if _, err := dao.AdminUserDataScope.Ctx(ctx).Where(do.AdminUserDataScope{UserId: userId, TenantId: tenantId}).Delete(); err != nil {
		return err
	}
	for _, deptId := range batchids.UniqueInt64s(deptIds) {
		if deptId <= 0 {
			continue
		}
		if _, err := dao.AdminUserDataScope.Ctx(ctx).Data(do.AdminUserDataScope{
			Id:        utility.GenID(),
			TenantId:  tenantId,
			UserId:    userId,
			DeptId:    deptId,
			CreatedBy: createdBy,
		}).Insert(); err != nil {
			return err
		}
	}
	return nil
}

func ensureTenantDeptIdsAssignable(ctx context.Context, tenantId string, deptIds []int64) error {
	return ensureTenantDeptIdsAssignableModel(dao.AdminDept.Ctx(ctx), tenantId, deptIds, false)
}

func ensureTenantDeptIdsAssignableTx(ctx context.Context, tx gdb.TX, tenantId string, deptIds []int64) error {
	return ensureTenantDeptIdsAssignableModel(dao.AdminDept.Ctx(ctx).TX(tx), tenantId, deptIds, true)
}

func ensureTenantDeptIdsAssignableModel(deptModel *gdb.Model, tenantId string, deptIds []int64, lock bool) error {
	deptIds = batchids.UniqueInt64s(deptIds)
	if len(deptIds) == 0 {
		return nil
	}
	query := deptModel.
		Fields("id").
		Where(do.AdminDept{TenantId: tenantId}).
		WhereIn("id", deptIds)
	if lock {
		query = query.LockUpdate()
	}
	var rows []struct {
		Id int64 `json:"id"`
	}
	if err := query.Scan(&rows); err != nil {
		return err
	}
	if len(rows) != len(deptIds) {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无部门数据权限")
	}
	return nil
}

// EnsureDeptScopeGrantAssignable 补充部门生效时包含全部下级部门，所以部门和它的下级都要在操作人范围内。
func EnsureDeptScopeGrantAssignable(ctx context.Context, deptIds []int64) error {
	deptIds = batchids.UniqueInt64s(deptIds)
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
	return ensureDeptTreesInScope(ctx, scope, deptIds)
}

// EnsureRoleDataScopeAssignable 授出的数据范围不能比操作人自己的宽：“本部门”“本部门及以下”是相对范围，
// 同样按宽窄比较；自定义部门连同下级部门都要在操作人范围内。
func EnsureRoleDataScopeAssignable(ctx context.Context, dataScope int, deptIds []int64) error {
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
	if dataScopeRank(dataScope) > dataScopeRank(currentScope.Scope) {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无权授予超出自己范围的数据权限")
	}
	return ensureDeptTreesInScope(ctx, currentScope, batchids.UniqueInt64s(deptIds))
}

// dataScopeRank 数据范围的宽窄：全部数据 > 本部门及以下 > 本部门 > 仅本人。
func dataScopeRank(scope int) int {
	switch scope {
	case DataScopeAll:
		return 4
	case DataScopeDeptAndChildren:
		return 3
	case DataScopeDept:
		return 2
	default:
		return 1
	}
}

func ensureDeptTreesInScope(ctx context.Context, scope DataScopeContext, deptIds []int64) error {
	if len(deptIds) == 0 {
		return nil
	}
	// 展开结果已包含提交的部门本身。
	expanded, err := Role().expandDeptIdsWithChildren(ctx, nil, bizctx.TenantIDOrDefault(ctx), deptIds)
	if err != nil {
		return err
	}
	allowed := dataScopeDeptSet(scope)
	for _, deptId := range expanded {
		if !allowed[deptId] {
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "无部门数据权限")
		}
	}
	return nil
}

// dataScopeDeptSet 返回数据范围内的部门集合，规则与 dataScopeAllowsDept 相同；批量判断时避免逐个线性查找。
func dataScopeDeptSet(scope DataScopeContext) map[int64]bool {
	deptIds := scope.DeptTreeIds
	if len(deptIds) == 0 && scope.Scope != DataScopeSelf && scope.DeptId > 0 {
		deptIds = []int64{scope.DeptId}
	}
	allowed := make(map[int64]bool, len(deptIds))
	for _, id := range deptIds {
		allowed[id] = true
	}
	return allowed
}

// ensureRoleDeptIdsWithinLimit 角色自定义部门和范围预览的部门数不能超过上限，在查库前拒绝。
func ensureRoleDeptIdsWithinLimit(deptIds []int64) error {
	if len(deptIds) > maxRoleDeptIds {
		return inputerror.Invalid(fmt.Sprintf("自定义部门最多选择 %d 个，请改选上级部门", maxRoleDeptIds))
	}
	return nil
}

// deptTreesInScope 补充部门生效时包含全部下级，部门连同全部下级都在操作人范围内才能授出，与保存时的校验一致。
// parents 是部门到上级的映射。
func deptTreesInScope(scope DataScopeContext, parents map[int64]int64) map[int64]bool {
	children := make(map[int64][]int64, len(parents))
	for id, pid := range parents {
		children[pid] = append(children[pid], id)
	}
	result := make(map[int64]bool, len(parents))
	var visit func(id int64) bool
	visit = func(id int64) bool {
		if inScope, ok := result[id]; ok {
			return inScope
		}
		inScope := scope.Scope == DataScopeAll || dataScopeAllowsDept(scope, id)
		for _, child := range children[id] {
			if !visit(child) {
				inScope = false
			}
		}
		result[id] = inScope
		return inScope
	}
	for id := range parents {
		visit(id)
	}
	return result
}

func dataScopeAllowsDept(scope DataScopeContext, deptId int64) bool {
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
