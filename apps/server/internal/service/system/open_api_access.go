package system

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/tenancy"
)

func ActiveManagedAPITenantTx(ctx context.Context, tx gdb.TX, tenant string) error {
	var row struct {
		Id       string
		Status   int
		ExpireAt *gtime.Time
	}
	if err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Fields("id,status,expire_at").Where(do.Tenant{Id: tenant}).Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
		return err
	}
	if row.Id == "" || row.Status != consts.TenantStatusEnabled || tenant != consts.DefaultTenantId && row.ExpireAt != nil && !row.ExpireAt.After(gtime.Now()) {
		return managedAPIDenied()
	}
	return nil
}

// AuthorizeManagedOpenAPI resolves only random locators. Tenant headers and admin
// session cookies cannot choose the scope or bypass publication.
func AuthorizeManagedOpenAPI(ctx context.Context, code, token, publicKey string) (model.OpenAPIAccess, error) {
	identity := model.OpenAPIAccess{Code: code}
	if err := validateOpenAPIPermissions([]string{code}); err != nil {
		return identity, managedAPIDenied()
	}
	kind := "token"
	key := ""
	if publicKey != "" {
		if token != "" || !managedPublicPattern.MatchString(publicKey) {
			return identity, managedAPIDenied()
		}
		kind = "public"
		key = publicKey
		identity.Public = true
	} else {
		var err error
		key, err = managedAPITokenKey(token)
		if err != nil {
			return identity, err
		}
	}
	var locator entity.OpenApiAccessLocator
	if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		return ManagedAPILocatorTX(ctx, tx).Fields("key_id,kind,tenant_id,record_id").Where(do.OpenApiAccessLocator{KeyId: key, Kind: kind}).Scan(&locator)
	}); err != nil && !dbmodel.IsNoRows(err) {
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
	err := tenancy.Service().WithTenantContext(ctx, identity.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if !identity.Public {
			var row entity.OpenApiToken
			if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields("id,secret_hash,token_key").Where(do.OpenApiToken{TenantId: identity.TenantId, Id: identity.TokenId, TokenKey: key}).Scan(&row); err != nil && !dbmodel.IsNoRows(err) {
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
		if !identity.Public {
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
	if err := ActiveManagedAPITenantTx(ctx, tx, identity.TenantId); err != nil {
		return identity, err
	}
	var registration entity.OpenApiRegistration
	q := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Fields(apiRegistrationFields).Where(do.OpenApiRegistration{TenantId: identity.TenantId, Code: code})
	if identity.RegistrationId > 0 {
		q = q.Where("id", identity.RegistrationId)
	}
	if err := q.Scan(&registration); err != nil && !dbmodel.IsNoRows(err) {
		return identity, err
	}
	if registration.Id == 0 {
		return identity, managedAPIDenied()
	}
	var group entity.OpenApiGroup
	if err := dao.OpenApiGroup.Ctx(ctx).TX(tx).Fields("id,status").Where(do.OpenApiGroup{TenantId: identity.TenantId, Id: registration.GroupId}).Scan(&group); err != nil && !dbmodel.IsNoRows(err) {
		return identity, err
	}
	gate := managedAPIGate{Registered: true, GroupActive: group.Id > 0 && group.Status == 1, EndpointActive: registration.Status == 1, Mode: registration.AuthMode}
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
		if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields(apiTokenFields).Where(do.OpenApiToken{TenantId: identity.TenantId, Id: identity.TokenId, TokenKey: identity.Key}).Scan(&token); err != nil && !dbmodel.IsNoRows(err) {
			return identity, err
		}
		gate.TokenActive = token.Id > 0 && token.Status == 1
		if token.ExpiresAt != nil {
			expiry := token.ExpiresAt.Time
			gate.ExpiresAt = &expiry
		}
		if token.RoleId > 0 {
			var role openAPIRoleState
			if err := dao.AdminRole.Ctx(ctx).TX(tx).Fields("id,status,valid_from,valid_until,api_permissions").Where(do.AdminRole{TenantId: identity.TenantId, Id: token.RoleId}).Scan(&role); err != nil && !dbmodel.IsNoRows(err) {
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
	return dbmodel.PublicTX(ctx, tx, dao.OpenApiAccessLocator).Unscoped()
}
