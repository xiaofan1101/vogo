package member

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/runmode"
	"vogo/utility/viewtime"
)

type MemberAuthService struct {
	configSvc *systemconfig.Service
	memberSvc *MemberService
	// cleanupCursors 是各租户清除过期删除会员时接着上一轮往后取的位置（租户 → memberCleanupCursor），见 cleanupExpiredDeletedMembers。
	cleanupCursors sync.Map
}

func NewMemberAuthService() *MemberAuthService {
	return &MemberAuthService{
		configSvc: systemconfig.New(),
		memberSvc: NewMemberService(),
	}
}

// memberAuthError 创建会员认证流程的报错；key 是翻译表里的编码（member_auth.*），官网按返回的 reason 分支处理。
func memberAuthError(key string) error {
	return inputerror.Invalid(key)
}

func memberAuthPermission(ctx context.Context, code string, platform bool) error {
	if bizctx.TenantID(ctx) == "" || bizctx.UserID(ctx) <= 0 || (platform && bizctx.TenantID(ctx) != consts.DefaultTenantId) {
		return systemaccess.NewProtectedPlatformPermissionError()
	}
	allowed, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{code})
	if err != nil {
		return err
	}
	if !allowed {
		return systemaccess.NewProtectedPlatformPermissionError()
	}
	return nil
}

// Only the actual HTTP Host is accepted. Forwarded host headers and request tenantId are not routing authority.
func memberRequestHost(ctx context.Context) string { return bizctx.Host(ctx) }

func memberHost(host string) (string, error) {
	if strings.ContainsAny(host, "/\\@\r\n\x00") || strings.TrimSpace(host) != host {
		return "", memberAuthError("member_auth.unknown_member_site")
	}
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" || strings.Contains(host, ":") {
		return "", memberAuthError("member_auth.unknown_member_site")
	}
	return host, nil
}

// memberDevTenant 返回本机开发站点映射到的租户：开发模式下 localhost、127.0.0.1（任意端口）都算平台租户，
// 本地跑会员门户不用登记域名，也允许 http 来源。生产模式不认本机地址，会员站点只按租户登记的域名识别。
func memberDevTenant(host string) string {
	if runmode.IsProduct(gmode.Mode()) {
		return ""
	}
	name, err := memberHost(host)
	if err != nil || (name != "localhost" && name != "127.0.0.1") {
		return ""
	}
	return consts.DefaultTenantId
}
func memberTenantForHost(ctx context.Context, rawHost string) (string, error) {
	host, err := memberHost(rawHost)
	if err != nil {
		return "", err
	}
	var row entity.Tenant
	q := pgmodel.Public(ctx, dao.Tenant).Fields("id,status,expire_at").WhereNull("deleted_at")
	if dev := memberDevTenant(rawHost); dev != "" {
		q = q.Where(do.Tenant{Id: dev})
	} else {
		q = q.Where(consts.TenantDomainCondition, host)
	}
	if err := q.Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return "", memberAuthError("member_auth.member_auth_unavailable")
	}
	if !memberTenantUsable(row) {
		return "", memberAuthError("member_auth.unknown_member_site")
	}
	return row.Id, nil
}
func memberPublicTenant(ctx context.Context) (string, error) {
	return memberTenantForHost(ctx, memberRequestHost(ctx))
}
func memberValidateOrigin(ctx context.Context, origin, tenant string) error {
	u, err := url.Parse(origin)
	if err != nil || u.User != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || (u.Scheme != "https" && !(u.Scheme == "http" && memberDevTenant(u.Host) != "")) {
		return memberAuthError("member_auth.invalid_member_origin")
	}
	id, err := memberTenantForHost(ctx, u.Host)
	if err != nil || id != tenant {
		return memberAuthError("member_auth.invalid_member_origin")
	}
	if !strings.EqualFold(u.Host, memberRequestHost(ctx)) && !(memberDevTenant(u.Host) == tenant && memberDevTenant(memberRequestHost(ctx)) == tenant) {
		return memberAuthError("member_auth.invalid_member_origin")
	}
	return nil
}

// memberLoginOrigin 读平台系统配置里的会员登录站点地址（系统配置 → 会员 → 会员登录站点地址）。
func memberLoginOrigin(ctx context.Context) (string, error) {
	values, err := configSvc.PlatformValues(ctx, []string{systemconfig.MemberLoginOriginKey})
	if err != nil {
		return "", memberAuthError("member_auth.member_auth_unavailable")
	}
	origin, err := systemconfig.MemberLoginOriginFromValue(values[systemconfig.MemberLoginOriginKey])
	if err != nil {
		return "", memberAuthError("member_auth.login_origin_not_configured")
	}
	return origin, nil
}

// memberCallbackURL 是后台保存登录应用时登记的回调地址。还没填登录站点地址时告诉管理员去哪里填
// （会员登录时看到的是「请联系商家」）。
func memberCallbackURL(ctx context.Context, provider string, id int64) (string, error) {
	origin, err := memberLoginOrigin(ctx)
	if err != nil {
		if message, _ := inputerror.Message(err); message.Key == "member_auth.login_origin_not_configured" {
			return "", memberAuthError("member_auth.admin_login_origin_required")
		}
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

// memberSeal 把 value 编码成 JSON 后加密成信封，绑定租户、记录编号和用途（member_auth.<purpose>）。
func memberSeal(ctx context.Context, tenant string, id int64, purpose string, value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sealed, err := envelope.EncryptText(ctx, tenant, id, "member_auth."+purpose, string(raw))
	if err != nil {
		return "", memberEnvelopeError(ctx, err)
	}
	return sealed, nil
}

// memberOpen 解开 memberSeal 的信封并解码到 out；租户、记录编号或用途不符时解不开。
func memberOpen(ctx context.Context, tenant string, id int64, purpose, raw string, out any) error {
	plain, err := envelope.DecryptText(ctx, tenant, id, "member_auth."+purpose, raw)
	if err != nil {
		return memberEnvelopeError(ctx, err)
	}
	if json.Unmarshal([]byte(plain), out) != nil {
		return memberAuthError("member_auth.member_auth_unavailable")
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
	var lockRows func(*gdb.Model) *gdb.Model
	if lock {
		lockRows = (*gdb.Model).LockUpdate
	}
	return memberReadProviderTx(ctx, tx, tenant, id, active, lockRows)
}

// 配置写入与登录收尾都按租户配置、平台应用、租户授权的顺序锁行。登录只需共享锁，
// 同一应用的不同租户能并发完成登录，平台停用或收回授权则必须与登录事务依次提交。
func memberReadProviderTx(ctx context.Context, tx gdb.TX, tenant string, id int64, active bool, lockRows func(*gdb.Model) *gdb.Model) (memberResolvedProvider, error) {
	var out memberResolvedProvider
	q := dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{Id: id, TenantId: tenant}).Fields(memberProviderFields)
	if lockRows != nil {
		q = lockRows(q)
	}
	if err := q.Scan(&out.Row); err != nil && !pgmodel.IsNoRows(err) {
		return out, err
	}
	r := out.Row
	if r.Id == 0 || (active && (r.Mode == "disabled" || r.Status != 1 || (!r.IsPrimary && (r.MigrationUntil == nil || r.MigrationUntil.Before(gtime.Now()))))) {
		return out, memberAuthError("member_auth.provider_unavailable")
	}
	if r.Mode == "platform" {
		q := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: r.PlatformAppId}).Fields(memberAppFields)
		if lockRows != nil {
			q = lockRows(q)
		}
		if err := q.Scan(&out.App); err != nil && !pgmodel.IsNoRows(err) {
			return out, err
		}
		var grant entity.PlatformMemberOauthAppTenant
		q = pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{TenantId: tenant, AppId: r.PlatformAppId}).Fields("id,status,version")
		if lockRows != nil {
			q = lockRows(q)
		}
		if err := q.Scan(&grant); err != nil && !pgmodel.IsNoRows(err) {
			return out, err
		}
		if out.App.Id == 0 || grant.Id == 0 || out.App.Provider != r.Provider || (active && (out.App.Status != 1 || grant.Status != 1)) {
			return out, memberAuthError("member_auth.provider_unavailable")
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

func (s *MemberAuthService) Options(ctx context.Context) (*model.MemberAuthOptions, error) {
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
			out.Providers = append(out.Providers, model.MemberAuthProvider{ID: r.Id, Provider: r.Provider, Mode: r.Mode, Scenes: memberScenes(r.Provider), AllowRegistration: r.AllowRegistration, MigrationUntil: viewtime.Format(r.MigrationUntil)})
		}
		sms, err := memberSMSConfigTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		out.SMS = sms.Enabled
		out.SMSRegistration = sms.AllowRegistration
		if sms.Configured {
			out.AllowedPrefixes = sms.AllowedPrefixes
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

func memberConfigInput(in model.MemberAuthConfigCreateInput, old memberoauth.Config) memberoauth.Config {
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
		return memberAuthError("member_auth.invalid_provider_config")
	}
	if cfg.Provider == "apple" {
		if cfg.PrimaryAppID == "" || cfg.TeamID == "" || cfg.KeyID == "" || cfg.PrivateKey == "" {
			return memberAuthError("member_auth.invalid_provider_config")
		}
	} else if cfg.Provider == "alipay" {
		if cfg.PrivateKey == "" || cfg.PublicKey == "" || (cfg.SubjectType != "open_id" && cfg.SubjectType != "user_id") {
			return memberAuthError("member_auth.invalid_provider_config")
		}
	} else if cfg.ClientSecret == "" {
		return memberAuthError("member_auth.invalid_provider_config")
	}
	return nil
}
func memberConfigItem(r entity.TenantMemberOauthProvider, cfg memberoauth.Config) model.MemberAuthConfigItem {
	return model.MemberAuthConfigItem{PrimaryAppID: cfg.PrimaryAppID, ID: r.Id, Provider: r.Provider, Mode: r.Mode, PlatformAppID: r.PlatformAppId, ClientID: cfg.ClientID, CallbackURL: cfg.CallbackURL, TeamID: cfg.TeamID, KeyID: cfg.KeyID, SubjectType: cfg.SubjectType, Status: r.Status, Version: r.Version, Configured: cfg.ClientID != "", AllowRegistration: r.AllowRegistration, Primary: r.IsPrimary, MigrationUntil: viewtime.Format(r.MigrationUntil), Scenes: memberScenes(r.Provider)}
}

func memberSafeExpiry(now time.Time, seconds int) *gtime.Time {
	return gtime.New(now.Add(time.Duration(seconds) * time.Second))
}

// withMemberAuthTenant gives short state transitions a consistent lock order across OAuth, QR and SMS.
// Network exchanges and SMS delivery run after this transaction has committed.
func withMemberAuthTenant(ctx context.Context, tenant string, fn func(context.Context, gdb.TX) error) error {
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := memberAuthLockTx(ctx, tx, tenant); err != nil {
			return err
		}
		return fn(ctx, tx)
	})
}

func memberAuthLockTx(ctx context.Context, tx gdb.TX, tenant string) error {
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "member-auth:"+tenant)
	return err
}

var configSvc = systemconfig.New()
