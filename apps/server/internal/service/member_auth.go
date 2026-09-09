package service

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"
	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/jobpayload"
	"vogo/internal/security/memberoauth"
)

type sMemberAuth struct{}

var memberAuthService = &sMemberAuth{}

func MemberAuth() *sMemberAuth { return memberAuthService }
func memberAuthError(code string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), code)
}

func memberAuthPermission(ctx context.Context, code string, platform bool) error {
	if bizctx.TenantID(ctx) == "" || bizctx.UserID(ctx) <= 0 || (platform && bizctx.TenantID(ctx) != consts.DefaultTenantId) {
		return newProtectedPlatformPermissionError()
	}
	allowed, err := Menu().HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{code})
	if err != nil {
		return err
	}
	if !allowed {
		return newProtectedPlatformPermissionError()
	}
	return nil
}

// Only the actual HTTP Host is accepted. Forwarded host headers and request tenantId are not routing authority.
func memberRequestHost(ctx context.Context) string { return bizctx.Host(ctx) }

func memberHost(host string) (string, error) {
	if strings.ContainsAny(host, "/\\@\r\n\x00") || strings.TrimSpace(host) != host {
		return "", memberAuthError("unknown_member_site")
	}
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" || strings.Contains(host, ":") {
		return "", memberAuthError("unknown_member_site")
	}
	return host, nil
}
func memberDevTenant(host string) string {
	// Explicit startup-only mappings, e.g. {"localhost:5667":"default","localhost:8000":"default"}.
	var mappings map[string]string
	if json.Unmarshal([]byte(os.Getenv("VOGO_MEMBER_DEV_HOSTS")), &mappings) != nil {
		return ""
	}
	name, err := memberHost(host)
	if err != nil || (name != "localhost" && name != "127.0.0.1") {
		return ""
	}
	return mappings[strings.ToLower(host)]
}
func memberTenantForHost(ctx context.Context, rawHost string) (string, error) {
	host, err := memberHost(rawHost)
	if err != nil {
		return "", err
	}
	var row entity.Tenant
	q := dbmodel.Public(ctx, dao.Tenant).Fields("id,status,expire_at")
	if dev := memberDevTenant(rawHost); dev != "" {
		q = q.Where(do.Tenant{Id: dev})
	} else {
		q = q.Where("LOWER(domain)", host)
	}
	if err := q.Scan(&row); err != nil && !isNoRowsError(err) {
		return "", memberAuthError("member_auth_unavailable")
	}
	if row.Id == "" || row.Status != consts.StatusEnabled || (row.ExpireAt != nil && row.ExpireAt.Before(gtime.Now())) {
		return "", memberAuthError("unknown_member_site")
	}
	return row.Id, nil
}
func memberPublicTenant(ctx context.Context) (string, error) {
	return memberTenantForHost(ctx, memberRequestHost(ctx))
}
func memberValidateOrigin(ctx context.Context, origin, tenant string) error {
	u, err := url.Parse(origin)
	if err != nil || u.User != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || (u.Scheme != "https" && !(u.Scheme == "http" && memberDevTenant(u.Host) != "")) {
		return memberAuthError("invalid_member_origin")
	}
	id, err := memberTenantForHost(ctx, u.Host)
	if err != nil || id != tenant {
		return memberAuthError("invalid_member_origin")
	}
	if !strings.EqualFold(u.Host, memberRequestHost(ctx)) && !(memberDevTenant(u.Host) == tenant && memberDevTenant(memberRequestHost(ctx)) == tenant) {
		return memberAuthError("invalid_member_origin")
	}
	return nil
}
func memberLoginOrigin() (string, error) {
	raw := strings.TrimRight(strings.TrimSpace(os.Getenv("VOGO_MEMBER_LOGIN_ORIGIN")), "/")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", memberAuthError("login_origin_not_configured")
	}
	return raw, nil
}
func memberCallbackURL(provider string, id int64) (string, error) {
	origin, err := memberLoginOrigin()
	if err != nil {
		return "", err
	}
	return origin + "/api/v1/member/oauth/callback/" + provider + "/" + strconv.FormatInt(id, 10), nil
}
func memberScenes(provider string) []string {
	out := []string{}
	for _, scene := range []string{"web", "provider_qr", "in_app", "jsapi", "broker_qr"} {
		if memberoauth.Supports(provider, scene) {
			out = append(out, scene)
		}
	}
	return out
}

func memberSeal(ctx context.Context, tenant string, id int64, purpose string, value any) (string, error) {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return "", memberAuthError("member_auth_unavailable")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return jobpayload.EncryptText(key, tenant, id, "member_auth."+purpose, string(raw))
}
func memberOpen(ctx context.Context, tenant string, id int64, purpose, raw string, out any) error {
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return memberAuthError("member_auth_unavailable")
	}
	plain, _, err := jobpayload.DecryptText(key, tenant, id, "member_auth."+purpose, raw)
	if err != nil || json.Unmarshal([]byte(plain), out) != nil {
		return memberAuthError("member_auth_unavailable")
	}
	return nil
}

const memberProviderFields = "id,tenant_id,provider,mode,platform_app_id,client_id,identity_namespace,credentials_cipher,status,version,security_version,allow_registration,is_primary,migration_until"
const memberAppFields = "id,provider,name,client_id,identity_namespace,credentials_cipher,status,version,security_version"

type memberResolvedProvider struct {
	Row    entity.TenantMemberOauthProvider
	App    entity.PlatformMemberOauthApp
	Config memberoauth.Config
}

func memberProviderTx(ctx context.Context, tx gdb.TX, tenant string, id int64, active, lock bool) (memberResolvedProvider, error) {
	var out memberResolvedProvider
	q := dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{Id: id, TenantId: tenant}).Fields(memberProviderFields)
	if lock {
		q = q.LockUpdate()
	}
	if err := q.Scan(&out.Row); err != nil && !isNoRowsError(err) {
		return out, err
	}
	r := out.Row
	if r.Id == 0 || (active && (r.Mode == "disabled" || r.Status != 1 || (!r.IsPrimary && (r.MigrationUntil == nil || r.MigrationUntil.Before(gtime.Now()))))) {
		return out, memberAuthError("provider_unavailable")
	}
	if r.Mode == "platform" {
		q := dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: r.PlatformAppId}).Fields(memberAppFields)
		if lock {
			q = q.LockUpdate()
		}
		if err := q.Scan(&out.App); err != nil && !isNoRowsError(err) {
			return out, err
		}
		var grant entity.PlatformMemberOauthAppTenant
		q = dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{TenantId: tenant, AppId: r.PlatformAppId}).Fields("id,status,version")
		if lock {
			q = q.LockUpdate()
		}
		if err := q.Scan(&grant); err != nil && !isNoRowsError(err) {
			return out, err
		}
		if out.App.Id == 0 || grant.Id == 0 || out.App.Provider != r.Provider || (active && (out.App.Status != 1 || grant.Status != 1)) {
			return out, memberAuthError("provider_unavailable")
		}
		if err := memberOpen(ctx, "platform", out.App.Id, "app", out.App.CredentialsCipher, &out.Config); err != nil {
			return out, err
		}
		out.Row.IdentityNamespace = out.App.IdentityNamespace
	} else if r.Mode == "custom" {
		if err := memberOpen(ctx, tenant, r.Id, "provider", r.CredentialsCipher, &out.Config); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s *sMemberAuth) Options(ctx context.Context) (*model.MemberAuthOptions, error) {
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return nil, err
	}
	out := &model.MemberAuthOptions{Providers: []model.MemberAuthProvider{}, AllowedPrefixes: []string{}}
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var rows []entity.TenantMemberOauthProvider
		if err := dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: tenant, Status: 1}).Fields(memberProviderFields).Order("provider,is_primary DESC,id").Limit(50).Scan(&rows); err != nil {
			return err
		}
		for _, r := range rows {
			resolved, err := memberProviderTx(ctx, tx, tenant, r.Id, true, false)
			if err != nil {
				continue
			}
			if resolved.Config.Validate() != nil {
				continue
			}
			out.Providers = append(out.Providers, model.MemberAuthProvider{ID: r.Id, Provider: r.Provider, Mode: r.Mode, Scenes: memberScenes(r.Provider), AllowRegistration: r.AllowRegistration, MigrationUntil: formatGTime(r.MigrationUntil)})
		}
		var sms entity.TenantMemberSmsConfig
		if err := dao.TenantMemberSmsConfig.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsConfig{TenantId: tenant}).Fields("enabled,allow_registration,allowed_prefixes").Scan(&sms); err != nil && !isNoRowsError(err) {
			return err
		}
		out.SMS = sms.Enabled
		out.SMSRegistration = sms.AllowRegistration
		if sms.AllowedPrefixes != nil {
			out.AllowedPrefixes = gconv.Strings(sms.AllowedPrefixes.Array())
		}
		return nil
	})
	return out, err
}

func memberIdentityNamespace(cfg memberoauth.Config) string {
	scope := cfg.Provider + ":" + cfg.ClientID
	if cfg.Provider == "apple" {
		scope += "/" + cfg.TeamID
	}
	if cfg.Provider == "alipay" {
		kind := cfg.SubjectType
		if kind == "" {
			kind = "open_id"
		}
		scope += "/" + kind
	}
	return memberoauth.Hash(scope)
}

// Identity lookup hashes must stay stable while the envelope encryption key rotates.
// Rotating this separate key requires an explicit identity reindexing migration.
func memberIdentityHashKey() ([]byte, error) {
	key := []byte(os.Getenv("VOGO_MEMBER_IDENTITY_HASH_KEY"))
	if len(key) < 32 || len(key) > 128 {
		return nil, memberAuthError("identity_hash_key_not_configured")
	}
	return key, nil
}
func memberConfigInput(in model.MemberAuthConfigInput, old memberoauth.Config) memberoauth.Config {
	cfg := memberoauth.Config{PrimaryAppID: strings.TrimSpace(in.PrimaryAppID), Provider: in.Provider, ClientID: strings.TrimSpace(in.ClientID), TeamID: strings.TrimSpace(in.TeamID), KeyID: strings.TrimSpace(in.KeyID), SubjectType: in.SubjectType, ClientSecret: in.ClientSecret, PrivateKey: in.PrivateKey, PublicKey: in.PublicKey}
	if cfg.ClientSecret == "" {
		cfg.ClientSecret = old.ClientSecret
	}
	if cfg.PrivateKey == "" {
		cfg.PrivateKey = old.PrivateKey
	}
	if cfg.PublicKey == "" {
		cfg.PublicKey = old.PublicKey
	}
	return cfg
}
func memberValidateCredentials(cfg memberoauth.Config) error {
	if cfg.ValidateCredentials() != nil {
		return memberAuthError("invalid_provider_config")
	}
	if cfg.Provider == "apple" {
		if cfg.PrimaryAppID == "" || cfg.TeamID == "" || cfg.KeyID == "" || cfg.PrivateKey == "" {
			return memberAuthError("invalid_provider_config")
		}
	} else if cfg.Provider == "alipay" {
		if cfg.PrivateKey == "" || cfg.PublicKey == "" || (cfg.SubjectType != "open_id" && cfg.SubjectType != "user_id") {
			return memberAuthError("invalid_provider_config")
		}
	} else if cfg.ClientSecret == "" {
		return memberAuthError("invalid_provider_config")
	}
	return nil
}
func memberConfigItem(r entity.TenantMemberOauthProvider, cfg memberoauth.Config) model.MemberAuthConfigItem {
	return model.MemberAuthConfigItem{PrimaryAppID: cfg.PrimaryAppID, ID: r.Id, Provider: r.Provider, Mode: r.Mode, PlatformAppID: r.PlatformAppId, ClientID: cfg.ClientID, CallbackURL: cfg.CallbackURL, TeamID: cfg.TeamID, KeyID: cfg.KeyID, SubjectType: cfg.SubjectType, Status: r.Status, Version: r.Version, Configured: cfg.ClientID != "", AllowRegistration: r.AllowRegistration, Primary: r.IsPrimary, MigrationUntil: formatGTime(r.MigrationUntil), Scenes: memberScenes(r.Provider)}
}

func memberSafeExpiry(now time.Time, seconds int) *gtime.Time {
	return gtime.New(now.Add(time.Duration(seconds) * time.Second))
}

// withMemberAuthTenant gives short state transitions a consistent lock order across OAuth, QR and SMS.
// Network exchanges and SMS delivery run after this transaction has committed.
func withMemberAuthTenant(ctx context.Context, tenant string, fn func(context.Context, gdb.TX) error) error {
	return Tenant().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := memberAuthLockTx(ctx, tx, tenant); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

// Prime the exact metadata aliases used by GoFrame 2.10's cross-schema INSERT
// converter. Its quoted-name trimming otherwise produces public"."table, which
// PostgreSQL rejects and aborts the transaction. Read real metadata on this tx;
// never synthesize columns or fall back after a database error.
func memberAuthPublicMetadata(ctx context.Context, tx gdb.TX) error {
	for _, table := range []string{"platform_member_oauth_app", "platform_member_oauth_app_tenant", "platform_member_oauth_grant"} {
		fields, err := tx.GetDB().TableFields(ctx, "public."+table)
		if err != nil {
			return err
		}
		if err = tx.GetDB().GetCore().SetTableFields(ctx, `public"."`+table, fields); err != nil {
			return err
		}
	}
	return nil
}
func memberAuthLockTx(ctx context.Context, tx gdb.TX, tenant string) error {
	if err := memberAuthPublicMetadata(ctx, tx); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "member-auth:"+tenant)
	return err
}
