package configcenter

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemopenapi "vogo/internal/service/system/openapi"
)

// ManagedClient is used only after the unified HTTP gate establishes identity.
func (s *Service) ManagedClient(ctx context.Context) (model.ConfigCenterClientIdentity, error) {
	access, err := systemopenapi.CurrentOpenAPIAccess(ctx)
	if err != nil {
		return model.ConfigCenterClientIdentity{}, err
	}
	identity := model.ConfigCenterClientIdentity{TenantId: access.TenantId, AppId: access.ConfigAppId, EnvironmentId: access.ConfigEnvironmentId, KeyId: access.Key, Scopes: access.NamespaceScopes, ManagedAccess: &access}
	err = tenancy.Service().WithTenantContext(ctx, access.TenantId, func(ctx context.Context, tx gdb.TX) error {
		var app entity.ConfigApp
		if err := dao.ConfigApp.Ctx(ctx).TX(tx).Fields("app_id").Where(do.ConfigApp{TenantId: access.TenantId, Id: access.ConfigAppId, Status: 1}).Scan(&app); err != nil {
			if isConfigCenterNoRows(err) {
				// 凭证绑定的配置应用已删除或停用。
				return configCenterError("config_center.app_not_found")
			}
			return err
		}
		identity.AppCode = app.AppId
		return nil
	})
	return identity, err
}

func (s *Service) refreshClientPermissionTx(ctx context.Context, tx gdb.TX, identity model.ConfigCenterClientIdentity, code string) (model.ConfigCenterClientIdentity, error) {
	if identity.ManagedAccess == nil {
		return identity, configCenterPermissionError("config_center.managed_access_missing")
	}
	access, err := systemopenapi.RefreshManagedOpenAPIAccessTx(ctx, tx, *identity.ManagedAccess, code)
	if err != nil {
		return identity, err
	}
	return applyRefreshedClientAccess(identity, access)
}

// applyRefreshedClientAccess 用复核后的授权更新客户端身份；租户、应用或环境变化时要求客户端重新发起请求。
func applyRefreshedClientAccess(identity model.ConfigCenterClientIdentity, access model.OpenAPIAccess) (model.ConfigCenterClientIdentity, error) {
	if access.TenantId != identity.TenantId || access.ConfigAppId != identity.AppId || access.ConfigEnvironmentId != identity.EnvironmentId {
		return identity, configCenterPermissionError("config_center.access_scope_changed")
	}
	identity.ManagedAccess = &access
	identity.Scopes = access.NamespaceScopes
	return identity, nil
}
