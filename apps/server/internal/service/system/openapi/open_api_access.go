package openapi

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

func ActiveManagedAPITenantTx(ctx context.Context, tx gdb.TX, tenant string) error {
	_, err := activeManagedAPITenantTx(ctx, tx, tenant)
	return err
}

// activeManagedAPITenantTx 同 ActiveManagedAPITenantTx，另外返回租户是否在维护中（和租户状态在同一条查询里带出）。
// 维护中的写请求在开租户事务时已被拒绝（tenancy.GetTenantScope），这里只用它让读请求不写附带的记录（见 AuthorizeManagedOpenAPI）。
func activeManagedAPITenantTx(ctx context.Context, tx gdb.TX, tenant string) (bool, error) {
	var row struct {
		Id            string
		Status        int
		ExpireAt      *gtime.Time
		InMaintenance bool
	}
	if err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id,status,expire_at," + tenancy.MaintenanceColumn("tenant.id")).Where(do.Tenant{Id: tenant}).Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return false, err
	}
	if row.Id == "" || row.Status != consts.TenantStatusEnabled || tenant != consts.DefaultTenantId && row.ExpireAt != nil && !row.ExpireAt.After(gtime.Now()) {
		return false, managedAPIDenied()
	}
	return row.InMaintenance, nil
}

// AuthorizeManagedOpenAPI resolves only random locators. Tenant headers and admin
// session cookies cannot choose the scope or bypass publication.
func AuthorizeManagedOpenAPI(ctx context.Context, code, token, publicKey string) (model.OpenAPIAccess, error) {
	identity := model.OpenAPIAccess{Code: code}
	if err := ValidateOpenAPIPermissions([]string{code}); err != nil {
		return identity, managedAPIDenied()
	}
	// 先在进程内验签：伪造或改动过的凭据不查库直接拒绝。
	public, key, err := managedAPICredential(ctx, token, publicKey)
	if err != nil {
		return identity, err
	}
	kind := "token"
	if public {
		kind = "public"
		identity.Public = true
	}
	var locator entity.OpenApiAccessLocator
	if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		return ManagedAPILocatorTX(ctx, tx).Fields("key_id,kind,tenant_id,record_id").Where(do.OpenApiAccessLocator{KeyId: key, Kind: kind}).Scan(&locator)
	}); err != nil && !pgmodel.IsNoRows(err) {
		return identity, err
	}
	if locator.RecordId <= 0 || locator.TenantId == "" {
		return identity, managedAPIDenied()
	}
	identity.TenantId = locator.TenantId
	identity.Key = key
	if identity.Public {
		identity.RegistrationId = locator.RecordId
	} else {
		identity.TokenId = locator.RecordId
	}
	err = tenancy.Service().WithTenantContext(ctx, identity.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if !identity.Public {
			var row entity.OpenApiToken
			if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields("id,secret_hash,token_key").Where(do.OpenApiToken{TenantId: identity.TenantId, Id: identity.TokenId, TokenKey: key}).Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if row.Id == 0 || !verifyManagedAPIToken(token, row.SecretHash) {
				return managedAPIDenied()
			}
		}
		current, err := RefreshManagedOpenAPIAccessTx(ctx, tx, identity, code)
		if err != nil {
			return err
		}
		identity = current
		// 租户维护期间不写令牌的最近使用时间：维护期间可能正在恢复，恢复事务锁着令牌表的行，写它要等恢复提交，读配置的请求也跟着卡住。
		if !identity.Public && !identity.TenantInMaintenance {
			_, err = dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: identity.TenantId, Id: identity.TokenId, TokenKey: key}).Data(do.OpenApiToken{LastUsedAt: gtime.Now()}).Update()
		}
		return err
	})
	return identity, err
}

// RefreshManagedOpenAPIAccessTx runs inside the same tenant transaction as the
// business read/write. It re-resolves grants and scope, never trusts a snapshot.
func RefreshManagedOpenAPIAccessTx(ctx context.Context, tx gdb.TX, identity model.OpenAPIAccess, code string) (model.OpenAPIAccess, error) {
	if identity.TenantId == "" || identity.Key == "" || identity.Code != code {
		return identity, managedAPIDenied()
	}
	inMaintenance, err := activeManagedAPITenantTx(ctx, tx, identity.TenantId)
	if err != nil {
		return identity, err
	}
	identity.TenantInMaintenance = inMaintenance
	var registration entity.OpenApiRegistration
	q := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Fields(apiRegistrationFields).Where(do.OpenApiRegistration{TenantId: identity.TenantId, Code: code})
	if identity.RegistrationId > 0 {
		q = q.Where("id", identity.RegistrationId)
	}
	if err := q.Scan(&registration); err != nil && !pgmodel.IsNoRows(err) {
		return identity, err
	}
	if registration.Id == 0 {
		return identity, managedAPIDenied()
	}
	gate := managedAPIGate{Registered: true, EndpointActive: registration.Status == 1, Mode: registration.AuthMode}
	if identity.Public {
		if registration.AuthMode != "public" || registration.PublicKey != identity.Key {
			return identity, managedAPIDenied()
		}
		identity.OpenAPIScope = apiScope(registration.ConfigAppId, registration.ConfigEnvironmentId, registration.JobId, registration.NamespaceScopes)
	} else {
		// Token callers use Token policy; a public publication never broadens their scope.
		if registration.AuthMode != "token" {
			return identity, managedAPIDenied()
		}
		var token entity.OpenApiToken
		if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields(apiTokenFields).Where(do.OpenApiToken{TenantId: identity.TenantId, Id: identity.TokenId, TokenKey: identity.Key}).Scan(&token); err != nil && !pgmodel.IsNoRows(err) {
			return identity, err
		}
		gate.TokenActive = token.Id > 0 && token.Status == 1
		if token.ExpiresAt != nil {
			expiry := token.ExpiresAt.Time
			gate.ExpiresAt = &expiry
		}
		if token.RoleId > 0 {
			var role openAPIRoleState
			if err := dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,status,valid_from,valid_until,api_permissions").Where(do.AdminRole{TenantId: identity.TenantId, Id: token.RoleId}).Scan(&role); err != nil && !pgmodel.IsNoRows(err) {
				return identity, err
			}
			gate.RoleAllowed = openAPIRoleAllows(role, code, time.Now())
		}
		identity.OpenAPIScope = apiScope(token.ConfigAppId, token.ConfigEnvironmentId, token.JobId, token.NamespaceScopes)
	}
	if !gate.allows(time.Now()) {
		return identity, managedAPIDenied()
	}
	if err := validateAPIScopeTx(ctx, tx, identity.TenantId, identity.OpenAPIScope, code, identity.Public, false); err != nil {
		return identity, managedAPIDenied()
	}
	identity.RegistrationId = registration.Id
	return identity, nil
}

func ManagedAPILocatorTX(ctx context.Context, tx gdb.TX) *gdb.Model {
	// Locators have no soft-delete column. Avoid soft-delete metadata discovery
	// on schema-qualified names while retaining the explicit public namespace.
	return pgmodel.PublicTX(ctx, tx, dao.OpenApiAccessLocator).Unscoped()
}
