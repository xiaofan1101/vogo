package openapi

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/ipallowlist"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

// lastUsedWriteInterval 是「最后调用时间」的最小写入间隔：这个时间只用来判断凭据还有没有人在用，精确到分钟就够了；
// 同一个 Token 通常被一个服务的全部实例共用，每次调用都写会让并发调用在同一行上排队等锁。
const lastUsedWriteInterval = 60 * time.Second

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
		return false, denied(ReasonTenantUnavailable)
	}
	return row.InMaintenance, nil
}

// AuthorizeManagedOpenAPI resolves only random locators. Tenant headers and admin
// session cookies cannot choose the scope or bypass publication.
// 返回的 identity 在被拒时也带上已经查到的租户、应用和 Token，调用日志按它记。
func AuthorizeManagedOpenAPI(ctx context.Context, code, token, publicKey string) (model.OpenAPIAccess, error) {
	identity := model.OpenAPIAccess{Code: code, ClientIP: bizctx.ClientIP(ctx)}
	if err := ValidateOpenAPIPermissions([]string{code}); err != nil {
		return identity, denied(ReasonAPINotRegistered)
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
		return identity, denied(ReasonCredentialNotFound)
	}
	identity.TenantId = locator.TenantId
	identity.Key = key
	if identity.Public {
		identity.RegistrationId = locator.RecordId
	} else {
		identity.TokenId = locator.RecordId
	}
	err = tenancy.WithTenantContext(ctx, identity.TenantId, func(ctx context.Context, tx gdb.TX) error {
		current, err := refreshManagedOpenAPIAccessTx(ctx, tx, identity, code, token)
		identity = current
		if err != nil {
			return err
		}
		// 租户维护期间不写最近使用时间：维护期间可能正在恢复，恢复事务锁着令牌表的行，写它要等恢复提交，读配置的请求也跟着卡住。
		if identity.Public || identity.TenantInMaintenance {
			return nil
		}
		return touchManagedAPILastUsedTx(ctx, tx, identity)
	})
	if err != nil || identity.Public {
		return identity, err
	}
	return identity, enforceAppLimits(ctx, identity)
}

// RefreshManagedOpenAPIAccessTx runs inside the same tenant transaction as the
// business read/write. It re-resolves grants and scope, never trusts a snapshot.
func RefreshManagedOpenAPIAccessTx(ctx context.Context, tx gdb.TX, identity model.OpenAPIAccess, code string) (model.OpenAPIAccess, error) {
	return refreshManagedOpenAPIAccessTx(ctx, tx, identity, code, "")
}

// refreshManagedOpenAPIAccessTx 按 4.3 节的顺序判定一次调用；secret 不为空时还比对 Token 的摘要（门禁第一次判定时）。
func refreshManagedOpenAPIAccessTx(ctx context.Context, tx gdb.TX, identity model.OpenAPIAccess, code, secret string) (model.OpenAPIAccess, error) {
	if identity.TenantId == "" || identity.Key == "" || identity.Code != code {
		return identity, denied(ReasonCredentialInvalid)
	}
	inMaintenance, err := activeManagedAPITenantTx(ctx, tx, identity.TenantId)
	if err != nil {
		return identity, err
	}
	identity.TenantInMaintenance = inMaintenance
	if identity.Public {
		return refreshPublicAccessTx(ctx, tx, identity, code)
	}
	return refreshTokenAccessTx(ctx, tx, identity, code, secret)
}

func refreshPublicAccessTx(ctx context.Context, tx gdb.TX, identity model.OpenAPIAccess, code string) (model.OpenAPIAccess, error) {
	registration, err := managedAPIRegistrationTx(ctx, tx, identity.TenantId, code, identity.RegistrationId)
	if err != nil {
		return identity, err
	}
	if err := registrationGate(registration, "public"); err != nil {
		return identity, err
	}
	if registration.PublicKey != identity.Key {
		return identity, denied(ReasonCredentialNotFound)
	}
	identity.OpenAPIScope = apiScope(registration.ConfigAppId, registration.ConfigEnvironmentId, registration.JobId, registration.NamespaceScopes)
	if err := validateAPIScopeTx(ctx, tx, identity.TenantId, identity.OpenAPIScope, code, true, false); err != nil {
		return identity, denied(ReasonScopeUnavailable)
	}
	identity.RegistrationId = registration.Id
	return identity, nil
}

const tokenGateFields = "id,app_id,token_key,secret_hash,status,expires_at"
const appGateFields = "id,owner_type,developer_id,status,api_codes,config_app_id,config_environment_id,namespace_scopes,job_id,ip_allowlist,rate_limit_per_minute,daily_quota"

func refreshTokenAccessTx(ctx context.Context, tx gdb.TX, identity model.OpenAPIAccess, code, secret string) (model.OpenAPIAccess, error) {
	var token entity.OpenApiToken
	if err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields(tokenGateFields).Where(do.OpenApiToken{TenantId: identity.TenantId, Id: identity.TokenId, TokenKey: identity.Key}).Scan(&token); err != nil && !pgmodel.IsNoRows(err) {
		return identity, err
	}
	if token.Id == 0 {
		return identity, denied(ReasonCredentialNotFound)
	}
	if secret != "" && !verifyManagedAPIToken(secret, token.SecretHash) {
		return identity, denied(ReasonCredentialInvalid)
	}
	identity.AppId = token.AppId
	if token.Status != 1 {
		return identity, denied(ReasonTokenDisabled)
	}
	if token.ExpiresAt != nil && !time.Now().Before(token.ExpiresAt.Time) {
		return identity, denied(ReasonTokenExpired)
	}
	var app entity.OpenApiApp
	if err := dao.OpenApiApp.Ctx(ctx).TX(tx).Fields(appGateFields).Where(do.OpenApiApp{TenantId: identity.TenantId, Id: token.AppId}).Scan(&app); err != nil && !pgmodel.IsNoRows(err) {
		return identity, err
	}
	if err := appGate(ctx, tx, identity.TenantId, app, identity.ClientIP); err != nil {
		return identity, err
	}
	identity.RateLimitPerMinute, identity.DailyQuota = app.RateLimitPerMinute, app.DailyQuota
	registration, err := managedAPIRegistrationTx(ctx, tx, identity.TenantId, code, 0)
	if err != nil {
		return identity, err
	}
	// Token callers use Token policy; a public publication never broadens their scope.
	if err := registrationGate(registration, "token"); err != nil {
		return identity, err
	}
	if !slices.Contains(apiJSONStrings(app.ApiCodes), code) {
		return identity, denied(ReasonAPINotGranted)
	}
	identity.OpenAPIScope = apiScope(app.ConfigAppId, app.ConfigEnvironmentId, app.JobId, app.NamespaceScopes)
	if err := validateAPIScopeTx(ctx, tx, identity.TenantId, identity.OpenAPIScope, code, false, false); err != nil {
		return identity, denied(ReasonScopeUnavailable)
	}
	identity.RegistrationId = registration.Id
	return identity, nil
}

// appGate 判定应用本身：存在、已启用；开发者应用的开发者资料启用、会员有效；来源 IP 在白名单里。
func appGate(ctx context.Context, tx gdb.TX, tenant string, app entity.OpenApiApp, clientIP string) error {
	switch {
	case app.Id == 0:
		return denied(ReasonAppDisabled)
	case app.Status == AppStatusPending:
		return denied(ReasonAppPending)
	case app.Status != AppStatusActive:
		return denied(ReasonAppDisabled)
	}
	if app.OwnerType == AppOwnerDeveloper {
		active, err := developerActiveTx(ctx, tx, tenant, app.DeveloperId)
		if err != nil {
			return err
		}
		if !active {
			return denied(ReasonDeveloperDisabled)
		}
	}
	if !appAllowsIP(apiJSONStrings(app.IpAllowlist), clientIP) {
		return denied(ReasonIPNotAllowed)
	}
	return nil
}

// appAllowsIP 空白名单不限来源；库里存的白名单解析不出来时（不应发生）按拒绝处理。
func appAllowsIP(entries []string, clientIP string) bool {
	if len(entries) == 0 {
		return true
	}
	list, err := ipallowlist.Parse(strings.Join(entries, "\n"))
	if err != nil {
		return false
	}
	return list.Allows(clientIP)
}

// developerActiveTx 开发者资料启用、会员账号存在（未删除）且状态正常。
func developerActiveTx(ctx context.Context, tx gdb.TX, tenant string, developerID int64) (bool, error) {
	var developer struct {
		Id, MemberId int64
		Status       int
	}
	if err := dao.OpenApiDeveloper.Ctx(ctx).TX(tx).Fields("id,member_id,status").Where(do.OpenApiDeveloper{TenantId: tenant, Id: developerID}).Scan(&developer); err != nil && !pgmodel.IsNoRows(err) {
		return false, err
	}
	if developer.Id == 0 || developer.Status != consts.StatusEnabled {
		return false, nil
	}
	var member struct {
		Id     int64
		Status int
	}
	if err := dao.TenantMember.Ctx(ctx).TX(tx).Fields("id,status").Where(do.TenantMember{TenantId: tenant, Id: developer.MemberId}).Scan(&member); err != nil && !pgmodel.IsNoRows(err) {
		return false, err
	}
	return member.Id > 0 && member.Status == consts.StatusEnabled, nil
}

func managedAPIRegistrationTx(ctx context.Context, tx gdb.TX, tenant, code string, id int64) (entity.OpenApiRegistration, error) {
	var registration entity.OpenApiRegistration
	q := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Fields(apiRegistrationFields).Where(do.OpenApiRegistration{TenantId: tenant, Code: code})
	if id > 0 {
		q = q.Where("id", id)
	}
	if err := q.Scan(&registration); err != nil && !pgmodel.IsNoRows(err) {
		return registration, err
	}
	return registration, nil
}

// registrationGate 接口已注册、已启用，授权方式与调用方式一致。
func registrationGate(registration entity.OpenApiRegistration, mode string) error {
	switch {
	case registration.Id == 0:
		return denied(ReasonAPINotRegistered)
	case registration.Status != consts.StatusEnabled:
		return denied(ReasonAPIDisabled)
	case registration.AuthMode != mode:
		return denied(ReasonAPIModeMismatch)
	}
	return nil
}

// touchManagedAPILastUsedTx 更新 Token 和应用的最后调用时间，lastUsedWriteInterval 内只写一次；不改 updated_at。
func touchManagedAPILastUsedTx(ctx context.Context, tx gdb.TX, identity model.OpenAPIAccess) error {
	now := gtime.Now()
	cutoff := now.Add(-lastUsedWriteInterval)
	stale := "(last_used_at IS NULL OR last_used_at < ?)"
	if _, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Unscoped().Where(do.OpenApiToken{TenantId: identity.TenantId, Id: identity.TokenId, TokenKey: identity.Key}).Where(stale, cutoff).Data(do.OpenApiToken{LastUsedAt: now}).Update(); err != nil {
		return err
	}
	_, err := dao.OpenApiApp.Ctx(ctx).TX(tx).Unscoped().Where(do.OpenApiApp{TenantId: identity.TenantId, Id: identity.AppId}).Where(stale, cutoff).Data(do.OpenApiApp{LastUsedAt: now}).Update()
	return err
}

func ManagedAPILocatorTX(ctx context.Context, tx gdb.TX) *gdb.Model {
	// Locators have no soft-delete column. Avoid soft-delete metadata discovery
	// on schema-qualified names while retaining the explicit public namespace.
	return pgmodel.PublicTX(ctx, tx, dao.OpenApiAccessLocator).Unscoped()
}
