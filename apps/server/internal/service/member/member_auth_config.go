package member

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"vogo/internal/library/inputerror"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationchannel "vogo/internal/service/notification/channel"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/snowflake"
)

func (s *MemberAuthService) ConfigList(ctx context.Context, platform bool) ([]model.MemberAuthConfigItem, error) {
	code := "member:oauth-provider:list"
	if platform {
		code = "platform:member-oauth-app:list"
	}
	if err := memberAuthPermission(ctx, code, platform); err != nil {
		return nil, err
	}
	tenant := bizctx.TenantID(ctx)
	out := []model.MemberAuthConfigItem{}
	err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if platform {
			var apps []entity.PlatformMemberOauthApp
			if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Fields(memberAppFields).Order("provider,id").Limit(100).Scan(&apps); err != nil {
				return err
			}
			for _, a := range apps {
				var cfg memberoauth.Config
				if err := memberOpen(ctx, "platform", a.Id, "app", a.CredentialsCipher, &cfg); err != nil {
					return err
				}
				item := memberConfigItem(entity.TenantMemberOauthProvider{Id: a.Id, Provider: a.Provider, Mode: "platform", Status: a.Status, Version: a.Version, IsPrimary: true}, cfg)
				item.Name = a.Name
				if a.Provider == "apple" || a.Provider == "alipay" {
					item.EventURL = memberEventURL(cfg, a.Id, "platform")
				}
				out = append(out, item)
			}
			return nil
		}
		var rows []entity.TenantMemberOauthProvider
		if err := dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: tenant}).Fields(memberProviderFields).Order("provider,is_primary DESC,id").Limit(100).Scan(&rows); err != nil {
			return err
		}
		for _, r := range rows {
			p, err := memberProviderTx(ctx, tx, tenant, r.Id, false, false)
			if err != nil {
				out = append(out, memberConfigItem(r, memberoauth.Config{}))
				continue
			}
			item := memberConfigItem(r, p.Config)
			if r.Provider == "apple" || r.Provider == "alipay" {
				if r.Mode == "platform" {
					item.EventURL = memberEventURL(p.Config, p.App.Id, "platform")
				} else {
					item.EventURL = memberEventURL(p.Config, r.Id, tenant)
				}
			}
			out = append(out, item)
		}
		return nil
	})
	return out, err
}

func (s *MemberAuthService) ConfigCreate(ctx context.Context, in model.MemberAuthConfigCreateInput, platform bool) (int64, error) {
	code := "member:oauth-provider:manage"
	if platform {
		code = "platform:member-oauth-app:manage"
	}
	if err := memberAuthPermission(ctx, code, platform); err != nil {
		return 0, err
	}
	if in.Status != 1 && in.Status != 2 {
		return 0, memberAuthError("member_auth.invalid_provider_config")
	}
	if len(memberScenes(in.Provider)) == 0 {
		return 0, memberAuthError("member_auth.invalid_provider_config")
	}
	tenant := bizctx.TenantID(ctx)
	id := snowflake.GenID()

	err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if platform {
			return s.createPlatformAppTx(ctx, tx, id, in)
		}
		if in.Mode != "disabled" && in.Mode != "custom" && in.Mode != "platform" {
			return memberAuthError("member_auth.invalid_provider_config")
		}
		var current entity.TenantMemberOauthProvider
		var previous memberoauth.Config

		cfg := memberConfigInput(in, previous)
		var cipher, namespace string
		if in.Mode == "custom" {
			var err error
			cfg.CallbackURL, err = memberCallbackURL(ctx, in.Provider, id)
			if err != nil {
				return err
			}
			if err = memberValidateCredentials(cfg); err != nil {
				return err
			}
			namespace = memberIdentityNamespace(cfg)
			if current.IdentityNamespace != "" && (current.IdentityNamespace != namespace || (in.Provider == "apple" && previous.PrimaryAppID != cfg.PrimaryAppID)) {
				return memberAuthError("member_auth.application_migration_required")
			}
			// 平台公共应用的通知按平台范围分发：租户用同一应用自建配置会与它混淆，应改用平台公共应用。
			shared, err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Provider: in.Provider, IdentityNamespace: namespace}).Count()
			if err != nil {
				return err
			}
			if shared > 0 {
				return memberAuthError("member_auth.platform_application_conflict")
			}
			cipher, err = memberSeal(ctx, tenant, id, "provider", cfg)
			if err != nil {
				return err
			}
		} else if in.Mode == "platform" {
			var app entity.PlatformMemberOauthApp
			if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: in.PlatformAppID, Provider: in.Provider, Status: 1}).Fields(memberAppFields).LockUpdate().Scan(&app); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			var grant entity.PlatformMemberOauthAppTenant
			if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{TenantId: tenant, AppId: in.PlatformAppID, Status: 1}).Fields("id").LockUpdate().Scan(&grant); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if app.Id == 0 || grant.Id == 0 {
				return memberAuthError("member_auth.provider_unavailable")
			}
			namespace = app.IdentityNamespace
			cfg.ClientID = app.ClientId
			if current.IdentityNamespace != "" && current.IdentityNamespace != namespace {
				return memberAuthError("member_auth.application_migration_required")
			}
		} else {
			cipher = current.CredentialsCipher
			namespace = current.IdentityNamespace
			cfg.ClientID = current.ClientId
		}
		primary := current.IsPrimary
		if in.Status == 1 && !current.IsPrimary {
			var old entity.TenantMemberOauthProvider
			if err := dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: tenant, Provider: in.Provider, IsPrimary: true}).Fields("id,version").LockUpdate().Scan(&old); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if old.Id > 0 && old.Id != id {
				if err := memberAuthPermission(ctx, "member:oauth-provider:switch", false); err != nil {
					return err
				}
				if in.MigrationDays < 1 || in.MigrationDays > 30 {
					return memberAuthError("member_auth.application_migration_required")
				}
				if err := pgmodel.RequireOne(dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: tenant, Id: old.Id, Version: old.Version}).Data(do.TenantMemberOauthProvider{IsPrimary: false, MigrationUntil: gtime.New(time.Now().Add(time.Duration(in.MigrationDays) * 24 * time.Hour)), Version: old.Version + 1, AllowRegistration: false}).Update()); err != nil {
					return err
				}
			}
			primary = true
		}

		return pgmodel.RequireOne(dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthProvider{Id: id, TenantId: tenant, Provider: in.Provider, Mode: in.Mode, PlatformAppId: in.PlatformAppID, ClientId: cfg.ClientID, IdentityNamespace: namespace, CredentialsCipher: cipher, Status: in.Status, Version: 1, SecurityVersion: 1, AllowRegistration: in.AllowRegistration, IsPrimary: primary}).Insert())
	})
	return id, err
}

func (s *MemberAuthService) ConfigUpdate(ctx context.Context, in model.MemberAuthConfigUpdateInput, platform bool) (int64, error) {
	if in.ID <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	code := "member:oauth-provider:manage"
	if platform {
		code = "platform:member-oauth-app:manage"
	}
	if err := memberAuthPermission(ctx, code, platform); err != nil {
		return 0, err
	}
	if in.Status != 1 && in.Status != 2 {
		return 0, memberAuthError("member_auth.invalid_provider_config")
	}
	if len(memberScenes(in.Provider)) == 0 {
		return 0, memberAuthError("member_auth.invalid_provider_config")
	}
	tenant := bizctx.TenantID(ctx)
	id := in.ID

	err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if platform {
			return s.updatePlatformAppTx(ctx, tx, id, in)
		}
		if in.Mode != "disabled" && in.Mode != "custom" && in.Mode != "platform" {
			return memberAuthError("member_auth.invalid_provider_config")
		}
		var current entity.TenantMemberOauthProvider
		var previous memberoauth.Config

		p, err := memberProviderTx(ctx, tx, tenant, id, false, true)
		if err != nil {
			return err
		}
		current = p.Row
		previous = p.Config
		if current.Version != in.Version || current.Provider != in.Provider {
			return memberAuthError("member_auth.config_changed")
		}
		if current.Mode != in.Mode && current.Mode != "disabled" && in.Mode != "disabled" {
			return memberAuthError("member_auth.application_migration_required")
		}

		cfg := memberConfigInput(in.MemberAuthConfigCreateInput, previous)
		var cipher, namespace string
		if in.Mode == "custom" {
			var err error
			cfg.CallbackURL, err = memberCallbackURL(ctx, in.Provider, id)
			if err != nil {
				return err
			}
			if err = memberValidateCredentials(cfg); err != nil {
				return err
			}
			namespace = memberIdentityNamespace(cfg)
			if current.IdentityNamespace != "" && (current.IdentityNamespace != namespace || (in.Provider == "apple" && previous.PrimaryAppID != cfg.PrimaryAppID)) {
				return memberAuthError("member_auth.application_migration_required")
			}
			// 平台公共应用的通知按平台范围分发：租户用同一应用自建配置会与它混淆，应改用平台公共应用。
			shared, err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Provider: in.Provider, IdentityNamespace: namespace}).Count()
			if err != nil {
				return err
			}
			if shared > 0 {
				return memberAuthError("member_auth.platform_application_conflict")
			}
			cipher, err = memberSeal(ctx, tenant, id, "provider", cfg)
			if err != nil {
				return err
			}
		} else if in.Mode == "platform" {
			var app entity.PlatformMemberOauthApp
			if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: in.PlatformAppID, Provider: in.Provider, Status: 1}).Fields(memberAppFields).LockUpdate().Scan(&app); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			var grant entity.PlatformMemberOauthAppTenant
			if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{TenantId: tenant, AppId: in.PlatformAppID, Status: 1}).Fields("id").LockUpdate().Scan(&grant); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if app.Id == 0 || grant.Id == 0 {
				return memberAuthError("member_auth.provider_unavailable")
			}
			namespace = app.IdentityNamespace
			cfg.ClientID = app.ClientId
			if current.IdentityNamespace != "" && current.IdentityNamespace != namespace {
				return memberAuthError("member_auth.application_migration_required")
			}
		} else {
			cipher = current.CredentialsCipher
			namespace = current.IdentityNamespace
			cfg.ClientID = current.ClientId
		}
		primary := current.IsPrimary
		if in.Status == 1 && !current.IsPrimary {
			var old entity.TenantMemberOauthProvider
			if err := dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: tenant, Provider: in.Provider, IsPrimary: true}).Fields("id,version").LockUpdate().Scan(&old); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if old.Id > 0 && old.Id != id {
				if err := memberAuthPermission(ctx, "member:oauth-provider:switch", false); err != nil {
					return err
				}
				if in.MigrationDays < 1 || in.MigrationDays > 30 {
					return memberAuthError("member_auth.application_migration_required")
				}
				if err := pgmodel.RequireOne(dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: tenant, Id: old.Id, Version: old.Version}).Data(do.TenantMemberOauthProvider{IsPrimary: false, MigrationUntil: gtime.New(time.Now().Add(time.Duration(in.MigrationDays) * 24 * time.Hour)), Version: old.Version + 1, AllowRegistration: false}).Update()); err != nil {
					return err
				}
			}
			primary = true
		}

		security := current.SecurityVersion
		if in.Status != current.Status || in.Mode != current.Mode {
			if err := memberAuthPermission(ctx, "member:oauth-provider:switch", false); err != nil {
				return err
			}
			security++
		}
		return pgmodel.RequireOne(dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{Id: id, TenantId: tenant, Version: current.Version}).Data(do.TenantMemberOauthProvider{IsPrimary: primary, Mode: in.Mode, PlatformAppId: in.PlatformAppID, ClientId: cfg.ClientID, IdentityNamespace: namespace, CredentialsCipher: cipher, Status: in.Status, Version: current.Version + 1, SecurityVersion: security, AllowRegistration: in.AllowRegistration}).Update())
	})
	return id, err
}

func (s *MemberAuthService) createPlatformAppTx(ctx context.Context, tx gdb.TX, id int64, in model.MemberAuthConfigCreateInput) error {
	var app entity.PlatformMemberOauthApp
	var previous memberoauth.Config

	if strings.TrimSpace(in.Name) == "" || len([]rune(in.Name)) > 100 {
		return memberAuthError("member_auth.invalid_provider_config")
	}
	cfg := memberConfigInput(in, previous)
	var err error
	cfg.CallbackURL, err = memberCallbackURL(ctx, in.Provider, id)
	if err != nil {
		return err
	}
	if err = memberValidateCredentials(cfg); err != nil {
		return err
	}
	namespace := memberIdentityNamespace(cfg)
	if app.Id > 0 && (app.IdentityNamespace != namespace || (cfg.Provider == "apple" && previous.PrimaryAppID != cfg.PrimaryAppID)) {
		return memberAuthError("member_auth.application_migration_required")
	}
	cipher, err := memberSeal(ctx, "platform", id, "app", cfg)
	if err != nil {
		return err
	}
	if app.Id == 0 {
		return pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Data(do.PlatformMemberOauthApp{Id: id, Provider: in.Provider, Name: in.Name, ClientId: cfg.ClientID, IdentityNamespace: namespace, CredentialsCipher: cipher, Status: in.Status, Version: 1, SecurityVersion: 1}).Insert())
	}
	security := app.SecurityVersion
	if in.Status != app.Status {
		if err := memberAuthPermission(ctx, "platform:member-oauth-app:disable", true); err != nil {
			return err
		}
		security++
	}
	return pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: id, Version: app.Version}).Data(do.PlatformMemberOauthApp{Name: in.Name, CredentialsCipher: cipher, Status: in.Status, Version: app.Version + 1, SecurityVersion: security}).Update())
}

func (s *MemberAuthService) updatePlatformAppTx(ctx context.Context, tx gdb.TX, id int64, in model.MemberAuthConfigUpdateInput) error {
	var app entity.PlatformMemberOauthApp
	var previous memberoauth.Config

	if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: id}).Fields(memberAppFields).LockUpdate().Scan(&app); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if app.Id == 0 || app.Version != in.Version || app.Provider != in.Provider {
		return memberAuthError("member_auth.config_changed")
	}
	if err := memberOpen(ctx, "platform", id, "app", app.CredentialsCipher, &previous); err != nil {
		return err
	}

	if strings.TrimSpace(in.Name) == "" || len([]rune(in.Name)) > 100 {
		return memberAuthError("member_auth.invalid_provider_config")
	}
	cfg := memberConfigInput(in.MemberAuthConfigCreateInput, previous)
	var err error
	cfg.CallbackURL, err = memberCallbackURL(ctx, in.Provider, id)
	if err != nil {
		return err
	}
	if err = memberValidateCredentials(cfg); err != nil {
		return err
	}
	namespace := memberIdentityNamespace(cfg)
	if app.Id > 0 && (app.IdentityNamespace != namespace || (cfg.Provider == "apple" && previous.PrimaryAppID != cfg.PrimaryAppID)) {
		return memberAuthError("member_auth.application_migration_required")
	}
	cipher, err := memberSeal(ctx, "platform", id, "app", cfg)
	if err != nil {
		return err
	}
	if app.Id == 0 {
		return pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Data(do.PlatformMemberOauthApp{Id: id, Provider: in.Provider, Name: in.Name, ClientId: cfg.ClientID, IdentityNamespace: namespace, CredentialsCipher: cipher, Status: in.Status, Version: 1, SecurityVersion: 1}).Insert())
	}
	security := app.SecurityVersion
	if in.Status != app.Status {
		if err := memberAuthPermission(ctx, "platform:member-oauth-app:disable", true); err != nil {
			return err
		}
		security++
	}
	return pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: id, Version: app.Version}).Data(do.PlatformMemberOauthApp{Name: in.Name, CredentialsCipher: cipher, Status: in.Status, Version: app.Version + 1, SecurityVersion: security}).Update())
}

func (s *MemberAuthService) GrantApp(ctx context.Context, appID int64, tenant string, enabled bool) error {
	if err := memberAuthPermission(ctx, "platform:member-oauth-app:grant", true); err != nil {
		return err
	}
	return withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var app entity.PlatformMemberOauthApp
		var target entity.Tenant
		if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: appID}).Fields("id,status").LockUpdate().Scan(&app); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenant, Status: 1}).Fields("id").LockUpdate().Scan(&target); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if app.Id == 0 || target.Id == "" {
			return memberAuthError("member_auth.provider_unavailable")
		}
		var grant entity.PlatformMemberOauthAppTenant
		if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{TenantId: tenant, AppId: appID}).Fields("id,version,status").LockUpdate().Scan(&grant); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		status := 2
		if enabled {
			status = 1
		}
		if grant.Id == 0 {
			return pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Data(do.PlatformMemberOauthAppTenant{Id: snowflake.GenID(), AppId: appID, TenantId: tenant, Status: status, Version: 1}).Insert())
		}
		if grant.Status == status {
			return nil
		}
		if err := pgmodel.RequireOne(pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{Id: grant.Id, TenantId: tenant, Version: grant.Version}).Data(do.PlatformMemberOauthAppTenant{Status: status, Version: grant.Version + 1}).Update()); err != nil {
			return err
		}
		_, err := dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: tenant, Mode: "platform", PlatformAppId: appID}).Data(do.TenantMemberOauthProvider{Version: gdb.Raw("version+1"), SecurityVersion: gdb.Raw("security_version+1")}).Update()
		return err
	})
}

func (s *MemberAuthService) AvailableApps(ctx context.Context) ([]model.MemberAuthConfigItem, error) {
	if err := memberAuthPermission(ctx, "member:oauth-provider:list", false); err != nil {
		return nil, err
	}
	out := []model.MemberAuthConfigItem{}
	tenant := bizctx.TenantID(ctx)
	err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var grants []entity.PlatformMemberOauthAppTenant
		if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{TenantId: tenant, Status: 1}).Fields("app_id").Limit(100).Scan(&grants); err != nil {
			return err
		}
		for _, grant := range grants {
			var app entity.PlatformMemberOauthApp
			if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: grant.AppId, Status: 1}).Fields("id,provider,name,status,client_id").Scan(&app); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if app.Id > 0 {
				out = append(out, model.MemberAuthConfigItem{ID: app.Id, Provider: app.Provider, Name: app.Name, Status: app.Status, Configured: true, Scenes: memberScenes(app.Provider)})
			}
		}
		return nil
	})
	return out, err
}

// memberSMSLoginKey 是会员短信登录配置在本租户系统配置里的内部键，值是 JSON。它不在配置定义里：系统配置页不显示，
// 只由「会员认证 → 短信登录」读写，查看、管理、启停三个权限照旧；备份恢复不回滚它（见 backup/member_restore.go）。
const memberSMSLoginKey = systemconfig.MemberSMSLoginKey

// memberSMSSettings 是会员短信登录配置。ConfigVersion 每次保存加 1：签发的验证码记下它，保存后没用完的验证码作废；
// SecurityVersion 在启停时加 1：短信登录会话记下它，停用再启用后旧会话不会恢复。Configured 表示保存过。
type memberSMSSettings struct {
	Configured            bool     `json:"-"`
	Enabled               bool     `json:"enabled"`
	AllowRegistration     bool     `json:"allowRegistration"`
	TemplateId            int64    `json:"templateId"`
	ConfigVersion         int64    `json:"configVersion"`
	SecurityVersion       int64    `json:"securityVersion"`
	AllowedPrefixes       []string `json:"allowedPrefixes"`
	HourLimit             int      `json:"hourLimit"`
	DayLimit              int      `json:"dayLimit"`
	TenantDayLimit        int      `json:"tenantDayLimit"`
	CodeExpireMinutes     int      `json:"codeExpireMinutes"`
	MaxAttempts           int      `json:"maxAttempts"`
	ResendIntervalSeconds int      `json:"resendIntervalSeconds"`
}

// defaultMemberSMSSettings 是没有保存过时的配置：不启用，额度和验证码规则用默认值。
func defaultMemberSMSSettings() memberSMSSettings {
	return memberSMSSettings{AllowedPrefixes: []string{"+86"}, HourLimit: 5, DayLimit: 10, TenantDayLimit: 1000, CodeExpireMinutes: 5, MaxAttempts: 5, ResendIntervalSeconds: 60}
}

// memberSMSConfigTx 在会员认证事务里读本租户的短信登录配置。调用方持有租户的会员认证锁，保存和使用按顺序进行。
func memberSMSConfigTx(ctx context.Context, tx gdb.TX, tenant string) (memberSMSSettings, error) {
	raw := configSvc.RuntimeStringForTenantTx(ctx, tx, tenant, memberSMSLoginKey, "")
	if strings.TrimSpace(raw) == "" {
		return defaultMemberSMSSettings(), nil
	}
	var settings memberSMSSettings
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return settings, gerror.Wrap(err, "会员短信登录配置格式无效")
	}
	settings.Configured = true
	return settings, nil
}

// saveMemberSMSConfigTx 把短信登录配置写进本租户的系统配置。
func saveMemberSMSConfigTx(ctx context.Context, tx gdb.TX, tenant string, settings memberSMSSettings) error {
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	return configSvc.UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{
		TenantId: tenant, Key: memberSMSLoginKey, Value: string(raw), Name: "会员短信登录", Group: "member", Type: "json",
		Remark: "会员认证页保存，系统配置页不显示", UserId: bizctx.UserID(ctx),
	})
}

func (s *MemberAuthService) SMSConfig(ctx context.Context) (model.MemberSMSConfig, error) {
	var out model.MemberSMSConfig
	if err := memberAuthPermission(ctx, "member:sms-login:view", false); err != nil {
		return out, err
	}
	err := withMemberAuthTenant(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		r, err := memberSMSConfigTx(ctx, tx, bizctx.TenantID(ctx))
		if err != nil {
			return err
		}
		out = model.MemberSMSConfig{Enabled: r.Enabled, AllowRegistration: r.AllowRegistration, TemplateID: r.TemplateId, Version: r.ConfigVersion, HourLimit: r.HourLimit, DayLimit: r.DayLimit, TenantDayLimit: r.TenantDayLimit, CodeExpireMinutes: r.CodeExpireMinutes, MaxAttempts: r.MaxAttempts, ResendIntervalSeconds: r.ResendIntervalSeconds, AllowedPrefixes: r.AllowedPrefixes}
		return nil
	})
	return out, err
}
func (s *MemberAuthService) SMSUpdate(ctx context.Context, in model.MemberSMSConfig) error {
	if err := memberAuthPermission(ctx, "member:sms-login:manage", false); err != nil {
		return err
	}
	if in.HourLimit < 1 || in.HourLimit > 20 || in.DayLimit < 1 || in.DayLimit > 100 || in.TenantDayLimit < 1 || in.TenantDayLimit > 100000 || len(in.AllowedPrefixes) == 0 || len(in.AllowedPrefixes) > 50 {
		return memberAuthError("member_auth.invalid_sms_config")
	}
	if in.CodeExpireMinutes < 1 || in.CodeExpireMinutes > 30 || in.MaxAttempts < 1 || in.MaxAttempts > 10 || in.ResendIntervalSeconds < 30 || in.ResendIntervalSeconds > 300 {
		return memberAuthError("member_auth.invalid_sms_config")
	}
	for _, p := range in.AllowedPrefixes {
		if len(p) < 2 || len(p) > 5 || p[0] != '+' || strings.Trim(p[1:], "0123456789") != "" || p[1] == '0' {
			return memberAuthError("member_auth.invalid_sms_config")
		}
	}
	tenant := bizctx.TenantID(ctx)
	return withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		r, err := memberSMSConfigTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if r.Configured && r.ConfigVersion != in.Version {
			return memberAuthError("member_auth.config_changed")
		}
		if in.Enabled {
			var template entity.SmsTemplate
			if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenant, Id: in.TemplateID, Status: 1}).Fields("id,content").LockUpdate().Scan(&template); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if template.Id == 0 || !memberSMSTemplate(template.Content) {
				return memberAuthError("member_auth.invalid_sms_template")
			}
			_, channel, err := notificationchannel.NotificationChannelTx(ctx, tx, tenant, "sms")
			if err != nil {
				return err
			}
			if channel.Status != 1 || notificationchannel.ValidateNotificationChannel(channel) != nil {
				return memberAuthError("member_auth.sms_channel_unavailable")
			}
		}
		security := r.SecurityVersion
		if !r.Configured {
			security = 1
		} else if r.Enabled != in.Enabled {
			if err := memberAuthPermission(ctx, "member:sms-login:status", false); err != nil {
				return err
			}
			security++
		}
		return saveMemberSMSConfigTx(ctx, tx, tenant, memberSMSSettings{Enabled: in.Enabled, AllowRegistration: in.AllowRegistration, TemplateId: in.TemplateID,
			ConfigVersion: r.ConfigVersion + 1, SecurityVersion: security, AllowedPrefixes: in.AllowedPrefixes, HourLimit: in.HourLimit, DayLimit: in.DayLimit,
			TenantDayLimit: in.TenantDayLimit, CodeExpireMinutes: in.CodeExpireMinutes, MaxAttempts: in.MaxAttempts, ResendIntervalSeconds: in.ResendIntervalSeconds})
	})
}
