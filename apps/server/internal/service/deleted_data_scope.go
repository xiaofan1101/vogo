package service

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
)

func currentDeletedDataScopeTx(ctx context.Context, tx gdb.TX) (dataScopeContext, error) {
	if grant, ok := ctx.Value(deletedTargetKey{}).(deletedTargetAuthorization); ok && deletedTargetGrant(ctx, grant.resource, grant.action) {
		return dataScopeContext{Scope: DataScopeAll, UserId: grant.actor}, nil
	}
	scope, err := Role().currentDataScopeTx(ctx, tx)
	if err != nil || scope.Scope == DataScopeAll {
		return scope, err
	}
	roles, err := roleIdsForUserTx(ctx, tx, bizctx.TenantID(ctx), bizctx.UserID(ctx))
	if err != nil {
		return scope, err
	}
	roots, err := Role().extraDeptScopeIds(ctx, tx, bizctx.TenantID(ctx), bizctx.UserID(ctx), roles)
	if err != nil {
		return scope, err
	}
	if scope.Scope == DataScopeDeptAndChildren && scope.DeptId > 0 {
		roots = append(roots, scope.DeptId)
	}
	roots = uniqueInt64s(roots)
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
	) SELECT id FROM visible`, buildQuestionPlaceholders(len(roots)))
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
	scope.DeptTreeIds = uniqueInt64s(scope.DeptTreeIds)
	return scope, nil
}
