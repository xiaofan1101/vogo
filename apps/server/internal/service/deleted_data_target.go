package service

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
)

type deletedTargetKey struct{}
type deletedTargetAuthorization struct {
	tenant, resource, action string
	actor                    int64
}

// Only the existing platform runtime-environment page supports selecting
// another tenant. This is an in-process authorization result, never client data.
func deletedTargetContext(ctx context.Context, key, action, target string) (context.Context, error) {
	if target == "" || target == bizctx.TenantID(ctx) {
		return ctx, nil
	}
	if key != "agent-manager:environment" || bizctx.TenantID(ctx) != consts.DefaultTenantId || len(target) > 32 {
		return ctx, newProtectedPlatformPermissionError()
	}
	err := Tenant().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := authorizeDeletedData(ctx, key, action); err != nil {
			return err
		}
		scope, err := currentDeletedDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		if scope.Scope != DataScopeAll {
			return newProtectedPlatformPermissionError()
		}
		allowed, err := Menu().HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{"agent-manager:environment:list"})
		if err != nil {
			return err
		}
		if !allowed {
			return newProtectedPlatformPermissionError()
		}
		return nil
	})
	if err != nil {
		return ctx, err
	}
	grant := deletedTargetAuthorization{tenant: target, resource: key, action: action, actor: bizctx.UserID(ctx)}
	ctx = context.WithValue(ctx, deletedTargetKey{}, grant)
	return bizctx.WithValues(ctx, bizctx.Values{TenantID: target}), nil
}

func deletedTargetGrant(ctx context.Context, key, action string) bool {
	grant, ok := ctx.Value(deletedTargetKey{}).(deletedTargetAuthorization)
	return ok && grant.resource == key && grant.action == action && grant.tenant == bizctx.TenantID(ctx) && grant.actor == bizctx.UserID(ctx)
}

func withDeletedDataTenant(ctx context.Context, fn func(context.Context, gdb.TX) error) error {
	return Tenant().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if _, ok := ctx.Value(deletedTargetKey{}).(deletedTargetAuthorization); !ok {
			return fn(ctx, tx)
		}
		err := tx.Transaction(ctx, fn)
		// Restore the platform context even when nested inside another transaction.
		if resetErr := setTenantScopeTx(ctx, tx, consts.DefaultTenantId, "shared"); resetErr != nil {
			return resetErr
		}
		return err
	})
}
