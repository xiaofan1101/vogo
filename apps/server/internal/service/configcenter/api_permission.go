package configcenter

import (
	"context"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	coreservice "vogo/internal/service"
)

func (s *Service) refreshClientPermissionTx(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, code string) (model.ConfigCenterClientIdentity, error) {
	if identity.ManagedAccess != nil {
		access, err := coreservice.RefreshManagedOpenAPIAccessTx(ctx, tx, *identity.ManagedAccess, code)
		if err != nil {
			return identity, err
		}
		if access.ConfigAppId != identity.AppId || access.ConfigEnvironmentId != identity.EnvironmentId {
			return identity, configCenterPermissionError("配置授权范围已变化，请重新发起请求")
		}
		identity.ManagedAccess = &access
		identity.Scopes = access.NamespaceScopes
		identity.AppId = access.ConfigAppId
		identity.EnvironmentId = access.ConfigEnvironmentId
		return identity, nil
	}

	var key entity.ConfigAccessKey
	err := dao.ConfigAccessKey.Ctx(ctx).TX(tx).
		Fields("id,status,expires_at,api_role_id,namespace_scopes").
		Where(do.ConfigAccessKey{TenantId: identity.TenantId, KeyId: identity.KeyId, AppId: identity.AppId, EnvironmentId: identity.EnvironmentId}).Scan(&key)
	if err != nil && !isConfigCenterNoRows(err) {
		return identity, err
	}
	if key.Id == 0 || key.Status != 1 || (key.ExpiresAt != nil && !key.ExpiresAt.After(gtime.Now())) {
		return identity, configCenterPermissionError("接入令牌已撤销或失效")
	}
	count, err := dao.ConfigEnvironment.Ctx(ctx).TX(tx).As("e").
		InnerJoin("config_app a", "a.id=e.app_id AND a.tenant_id=e.tenant_id AND a.deleted_at IS NULL").
		Where("e.tenant_id", identity.TenantId).Where("e.id", identity.EnvironmentId).Where("e.app_id", identity.AppId).
		Where("e.status", 1).Where("a.status", 1).Count()
	if err != nil {
		return identity, err
	}
	if count != 1 {
		return identity, configCenterPermissionError("令牌绑定的应用或环境已停用")
	}
	if err := coreservice.CheckOpenAPIRoleTx(ctx, tx, identity.TenantId, key.ApiRoleId, code); err != nil {
		return identity, err
	}
	identity.APIRoleId = key.ApiRoleId
	identity.Scopes = []string{}
	if key.NamespaceScopes != nil {
		if err := key.NamespaceScopes.Scan(&identity.Scopes); err != nil {
			return identity, err
		}
	}
	return identity, nil
}

func (s *Service) AccessKeyBindRole(ctx context.Context, id, roleID int64) error {
	tenantID := tenantIDFromContext(ctx)
	return coreservice.Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := coreservice.EnsureOpenAPIRoleBindingTx(ctx, tx, tenantID, roleID); err != nil {
			return err
		}
		var key entity.ConfigAccessKey
		if err := dao.ConfigAccessKey.Ctx(ctx).TX(tx).Fields("id").Where(do.ConfigAccessKey{Id: id, TenantId: tenantID}).LockUpdate().Scan(&key); err != nil && !isConfigCenterNoRows(err) {
			return err
		}
		if key.Id == 0 {
			return configCenterPermissionError("接入令牌不存在或无权管理")
		}
		_, err := dao.ConfigAccessKey.Ctx(ctx).TX(tx).Where(do.ConfigAccessKey{Id: id, TenantId: tenantID}).Data(do.ConfigAccessKey{ApiRoleId: roleID, UpdatedBy: userIDFromContext(ctx)}).Update()
		return err
	})
}

// ManagedClient is used only after the unified HTTP gate establishes identity.
func (s *Service) ManagedClient(ctx context.Context) (model.ConfigCenterClientIdentity, error) {
	access, err := coreservice.CurrentOpenAPIAccess(ctx)
	if err != nil {
		return model.ConfigCenterClientIdentity{}, err
	}
	identity := model.ConfigCenterClientIdentity{TenantId: access.TenantId, AppId: access.ConfigAppId, EnvironmentId: access.ConfigEnvironmentId, KeyId: access.Key, Scopes: access.NamespaceScopes, ManagedAccess: &access}
	err = coreservice.Tenant().WithTenantContext(ctx, access.TenantId, func(ctx context.Context, tx gdb.TX) error {
		var app entity.ConfigApp
		if err := dao.ConfigApp.Ctx(ctx).TX(tx).Fields("app_id").Where(do.ConfigApp{TenantId: access.TenantId, Id: access.ConfigAppId, Status: 1}).Scan(&app); err != nil {
			return err
		}
		identity.AppCode = app.AppId
		return nil
	})
	return identity, err
}
