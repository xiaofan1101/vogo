package recycle

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/utility/batchids"
)

func currentDeletedDataScopeTx(ctx context.Context, tx gdb.TX) (systemaccess.DataScopeContext, error) {
	if grant, ok := ctx.Value(deletedTargetKey{}).(deletedTargetAuthorization); ok && deletedTargetGrant(ctx, grant.resource, grant.action) {
		return systemaccess.DataScopeContext{Scope: systemaccess.DataScopeAll, UserId: grant.actor}, nil
	}
	scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil || scope.Scope == systemaccess.DataScopeAll {
		return scope, err
	}
	roles, err := systemaccess.RoleIdsForUserTx(ctx, tx, bizctx.TenantID(ctx), bizctx.UserID(ctx))
	if err != nil {
		return scope, err
	}
	roots, err := systemaccess.ExtraDeptScopeIds(ctx, tx, bizctx.TenantID(ctx), bizctx.UserID(ctx), roles)
	if err != nil {
		return scope, err
	}
	if scope.Scope == systemaccess.DataScopeDeptAndChildren && scope.DeptId > 0 {
		roots = append(roots, scope.DeptId)
	}
	roots = batchids.UniqueInt64s(roots)
	if len(roots) == 0 {
		return scope, nil
	}
	// Ordinary scope expansion excludes deleted departments. For this view,
	// follow current parent IDs from currently authorized active roots, including
	// deleted descendants. UNION deduplicates cycles without trusting old paths.
	query := fmt.Sprintf(`WITH RECURSIVE visible(id) AS (
		SELECT id FROM admin_dept WHERE tenant_id=? AND deleted_at IS NULL AND id IN (%s)
		UNION
		SELECT child.id FROM admin_dept child JOIN visible parent ON child.pid=parent.id WHERE child.tenant_id=?
	) SELECT id FROM visible`, systemaccess.BuildQuestionPlaceholders(len(roots)))
	args := []any{bizctx.TenantID(ctx)}
	for _, id := range roots {
		args = append(args, id)
	}
	args = append(args, bizctx.TenantID(ctx))
	rows, err := tx.GetAll(query, args...)
	if err != nil {
		return scope, err
	}
	for _, row := range rows {
		scope.DeptTreeIds = append(scope.DeptTreeIds, row["id"].Int64())
	}
	scope.DeptTreeIds = batchids.UniqueInt64s(scope.DeptTreeIds)
	return scope, nil
}
