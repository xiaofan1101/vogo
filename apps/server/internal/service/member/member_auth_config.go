package member

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/memberoauth"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/utility"
)

func (s *sMemberAuth) ConfigList(ctx context.Context, platform bool) ([]model.MemberAuthConfigItem, error) {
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
			if err := dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Fields(memberAppFields).Order("provider,id").Limit(100).Scan(&apps); err != nil {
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

func (s *sMemberAuth) ConfigSave(ctx context.Context, in model.MemberAuthConfigInput, platform bool) (int64, error) {
	code := "member:oauth-provider:manage"
	if platform {
		code = "platform:member-oauth-app:manage"
	}
	if err := memberAuthPermission(ctx, code, platform); err != nil {
		return 0, err
	}
	if in.Status != 1 && in.Status != 2 {
		return 0, memberAuthError("invalid_provider_config")
	}
	if len(memberScenes(in.Provider)) == 0 {
		return 0, memberAuthError("invalid_provider_config")
	}
	tenant := bizctx.TenantID(ctx)
	id := in.ID
	if id == 0 {
		id = utility.GenID()
	}
	err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if platform {
			return s.savePlatformAppTx(ctx, tx, id, in)
		}
		if in.Mode != "disabled" && in.Mode != "custom" && in.Mode != "platform" {
			return memberAuthError("invalid_provider_config")
		}
		var current entity.TenantMemberOauthProvider
		var previous memberoauth.Config
		if in.ID > 0 {
			p, err := memberProviderTx(ctx, tx, tenant, id, false, true)
			if err != nil {
				return err
			}
			current = p.Row
			previous = p.Config
			if current.Version != in.Version || current.Provider != in.Provider {
				return memberAuthError("config_changed")
			}
			if current.Mode != in.Mode && current.Mode != "disabled" && in.Mode != "disabled" {
				return memberAuthError("application_migration_required")
			}
		}
		cfg := memberConfigInput(in, previous)
		var cipher, namespace string
		if in.Mode == "custom" {
			var err error
			cfg.CallbackURL, err = memberCallbackURL(in.Provider, id)
			if err != nil {
				return err
			}
			if err = memberValidateCredentials(cfg); err != nil {
				return err
			}
			namespace = memberIdentityNamespace(cfg)
			if current.IdentityNamespace != "" && (current.IdentityNamespace != namespace || (in.Provider == "apple" && previous.PrimaryAppID != cfg.PrimaryAppID)) {
				return memberAuthError("application_migration_required")
			}
			// 平台公共应用的通知按平台范围分发：租户用同一应用自建配置会与它混淆，应改用平台公共应用。
			shared, err := dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Provider: in.Provider, IdentityNamespace: namespace}).Count()
			if err != nil {
				return err
			}
			if shared > 0 {
				return memberAuthError("platform_application_conflict")
			}
			cipher, err = memberSeal(ctx, tenant, id, "provider", cfg)
			if err != nil {
				return err
			}
		} else if in.Mode == "platform" {
			var app entity.PlatformMemberOauthApp
			if err := dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: in.PlatformAppID, Provider: in.Provider, Status: 1}).Fields(memberAppFields).LockUpdate().Scan(&app); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			var grant entity.PlatformMemberOauthAppTenant
			if err := dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{TenantId: tenant, AppId: in.PlatformAppID, Status: 1}).Fields("id").LockUpdate().Scan(&grant); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			if app.Id == 0 || grant.Id == 0 {
				return memberAuthError("provider_unavailable")
			}
			namespace = app.IdentityNamespace
			cfg.ClientID = app.ClientId
			if current.IdentityNamespace != "" && current.IdentityNamespace != namespace {
				return memberAuthError("application_migration_required")
			}
		} else {
			cipher = current.CredentialsCipher
			namespace = current.IdentityNamespace
			cfg.ClientID = current.ClientId
		}
		primary := current.IsPrimary
		if in.Status == 1 && !current.IsPrimary {
			var old entity.TenantMemberOauthProvider
			if err := dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: tenant, Provider: in.Provider, IsPrimary: true}).Fields("id,version").LockUpdate().Scan(&old); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			if old.Id > 0 && old.Id != id {
				if err := memberAuthPermission(ctx, "member:oauth-provider:switch", false); err != nil {
					return err
				}
				if in.MigrationDays < 1 || in.MigrationDays > 30 {
					return memberAuthError("application_migration_required")
				}
				if err := dbmodel.RequireOne(dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: tenant, Id: old.Id, Version: old.Version}).Data(do.TenantMemberOauthProvider{IsPrimary: false, MigrationUntil: gtime.New(time.Now().Add(time.Duration(in.MigrationDays) * 24 * time.Hour)), Version: old.Version + 1, AllowRegistration: false}).Update()); err != nil {
					return err
				}
			}
			primary = true
		}
		if in.ID == 0 {
			return dbmodel.RequireOne(dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthProvider{Id: id, TenantId: tenant, Provider: in.Provider, Mode: in.Mode, PlatformAppId: in.PlatformAppID, ClientId: cfg.ClientID, IdentityNamespace: namespace, CredentialsCipher: cipher, Status: in.Status, Version: 1, SecurityVersion: 1, AllowRegistration: in.AllowRegistration, IsPrimary: primary}).Insert())
		}

		security := current.SecurityVersion
		if in.Status != current.Status || in.Mode != current.Mode {
			if err := memberAuthPermission(ctx, "member:oauth-provider:switch", false); err != nil {
				return err
			}
			security++
		}
		return dbmodel.RequireOne(dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{Id: id, TenantId: tenant, Version: current.Version}).Data(do.TenantMemberOauthProvider{IsPrimary: primary, Mode: in.Mode, PlatformAppId: in.PlatformAppID, ClientId: cfg.ClientID, IdentityNamespace: namespace, CredentialsCipher: cipher, Status: in.Status, Version: current.Version + 1, SecurityVersion: security, AllowRegistration: in.AllowRegistration}).Update())
	})
	return id, err
}

func (s *sMemberAuth) savePlatformAppTx(ctx context.Context, tx gdb.TX, id int64, in model.MemberAuthConfigInput) error {
	var app entity.PlatformMemberOauthApp
	var previous memberoauth.Config
	if in.ID > 0 {
		if err := dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: id}).Fields(memberAppFields).LockUpdate().Scan(&app); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if app.Id == 0 || app.Version != in.Version || app.Provider != in.Provider {
			return memberAuthError("config_changed")
		}
		if err := memberOpen(ctx, "platform", id, "app", app.CredentialsCipher, &previous); err != nil {
			return err
		}
	}
	if strings.TrimSpace(in.Name) == "" || len([]rune(in.Name)) > 100 {
		return memberAuthError("invalid_provider_config")
	}
	cfg := memberConfigInput(in, previous)
	var err error
	cfg.CallbackURL, err = memberCallbackURL(in.Provider, id)
	if err != nil {
		return err
	}
	if err = memberValidateCredentials(cfg); err != nil {
		return err
	}
	namespace := memberIdentityNamespace(cfg)
	if app.Id > 0 && (app.IdentityNamespace != namespace || (cfg.Provider == "apple" && previous.PrimaryAppID != cfg.PrimaryAppID)) {
		return memberAuthError("application_migration_required")
	}
	cipher, err := memberSeal(ctx, "platform", id, "app", cfg)
	if err != nil {
		return err
	}
	if app.Id == 0 {
		return dbmodel.RequireOne(dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Data(do.PlatformMemberOauthApp{Id: id, Provider: in.Provider, Name: in.Name, ClientId: cfg.ClientID, IdentityNamespace: namespace, CredentialsCipher: cipher, Status: in.Status, Version: 1, SecurityVersion: 1}).Insert())
	}
	security := app.SecurityVersion
	if in.Status != app.Status {
		if err := memberAuthPermission(ctx, "platform:member-oauth-app:disable", true); err != nil {
			return err
		}
		security++
	}
	return dbmodel.RequireOne(dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: id, Version: app.Version}).Data(do.PlatformMemberOauthApp{Name: in.Name, CredentialsCipher: cipher, Status: in.Status, Version: app.Version + 1, SecurityVersion: security}).Update())
}

func (s *sMemberAuth) GrantApp(ctx context.Context, appID int64, tenant string, enabled bool) error {
	if err := memberAuthPermission(ctx, "platform:member-oauth-app:grant", true); err != nil {
		return err
	}
	return withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var app entity.PlatformMemberOauthApp
		var target entity.Tenant
		if err := dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: appID}).Fields("id,status").LockUpdate().Scan(&app); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenant, Status: 1}).Fields("id").LockUpdate().Scan(&target); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if app.Id == 0 || target.Id == "" {
			return memberAuthError("provider_unavailable")
		}
		var grant entity.PlatformMemberOauthAppTenant
		if err := dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{TenantId: tenant, AppId: appID}).Fields("id,version,status").LockUpdate().Scan(&grant); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		status := 2
		if enabled {
			status = 1
		}
		if grant.Id == 0 {
			return dbmodel.RequireOne(dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Data(do.PlatformMemberOauthAppTenant{Id: utility.GenID(), AppId: appID, TenantId: tenant, Status: status, Version: 1}).Insert())
		}
		if grant.Status == status {
			return nil
		}
		if err := dbmodel.RequireOne(dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{Id: grant.Id, TenantId: tenant, Version: grant.Version}).Data(do.PlatformMemberOauthAppTenant{Status: status, Version: grant.Version + 1}).Update()); err != nil {
			return err
		}
		_, err := dao.TenantMemberOauthProvider.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthProvider{TenantId: tenant, Mode: "platform", PlatformAppId: appID}).Data(do.TenantMemberOauthProvider{Version: gdb.Raw("version+1"), SecurityVersion: gdb.Raw("security_version+1")}).Update()
		return err
	})
}

func (s *sMemberAuth) AvailableApps(ctx context.Context) ([]model.MemberAuthConfigItem, error) {
	if err := memberAuthPermission(ctx, "member:oauth-provider:list", false); err != nil {
		return nil, err
	}
	out := []model.MemberAuthConfigItem{}
	tenant := bizctx.TenantID(ctx)
	err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var grants []entity.PlatformMemberOauthAppTenant
		if err := dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthAppTenant).Where(do.PlatformMemberOauthAppTenant{TenantId: tenant, Status: 1}).Fields("app_id").Limit(100).Scan(&grants); err != nil {
			return err
		}
		for _, grant := range grants {
			var app entity.PlatformMemberOauthApp
			if err := dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthApp).Where(do.PlatformMemberOauthApp{Id: grant.AppId, Status: 1}).Fields("id,provider,name,status,client_id").Scan(&app); err != nil && !dbmodel.IsNoRows(err) {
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

func memberSMSConfigTx(ctx context.Context, tx gdb.TX, tenant string, lock bool) (entity.TenantMemberSmsConfig, error) {
	var row entity.TenantMemberSmsConfig
	q := dao.TenantMemberSmsConfig.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsConfig{TenantId: tenant}).Fields("id,tenant_id,enabled,allow_registration,template_id,config_version,security_version,allowed_prefixes,hour_limit,day_limit,tenant_day_limit,code_expire_minutes,max_attempts,resend_interval_seconds")
	if lock {
		q = q.LockUpdate()
	}
	err := q.Scan(&row)
	if dbmodel.IsNoRows(err) {
		err = nil
	}
	return row, err
}
func (s *sMemberAuth) SMSConfig(ctx context.Context) (model.MemberSMSConfig, error) {
	var out model.MemberSMSConfig
	if err := memberAuthPermission(ctx, "member:sms-login:view", false); err != nil {
		return out, err
	}
	err := withMemberAuthTenant(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		r, err := memberSMSConfigTx(ctx, tx, bizctx.TenantID(ctx), false)
		if err != nil {
			return err
		}
		out = model.MemberSMSConfig{Enabled: r.Enabled, AllowRegistration: r.AllowRegistration, TemplateID: r.TemplateId, Version: r.ConfigVersion, HourLimit: r.HourLimit, DayLimit: r.DayLimit, TenantDayLimit: r.TenantDayLimit, CodeExpireMinutes: r.CodeExpireMinutes, MaxAttempts: r.MaxAttempts, ResendIntervalSeconds: r.ResendIntervalSeconds, AllowedPrefixes: []string{"+86"}}
		if r.Id == 0 {
			out.HourLimit = 5
			out.DayLimit = 10
			out.TenantDayLimit = 1000
			out.CodeExpireMinutes = 5
			out.MaxAttempts = 5
			out.ResendIntervalSeconds = 60
		} else if r.AllowedPrefixes != nil {
			out.AllowedPrefixes = gconv.Strings(r.AllowedPrefixes.Array())
		}
		return nil
	})
	return out, err
}
func (s *sMemberAuth) SMSSave(ctx context.Context, in model.MemberSMSConfig) error {
	if err := memberAuthPermission(ctx, "member:sms-login:manage", false); err != nil {
		return err
	}
	if in.HourLimit < 1 || in.HourLimit > 20 || in.DayLimit < 1 || in.DayLimit > 100 || in.TenantDayLimit < 1 || in.TenantDayLimit > 100000 || len(in.AllowedPrefixes) == 0 || len(in.AllowedPrefixes) > 50 {
		return memberAuthError("invalid_sms_config")
	}
	if in.CodeExpireMinutes < 1 || in.CodeExpireMinutes > 30 || in.MaxAttempts < 1 || in.MaxAttempts > 10 || in.ResendIntervalSeconds < 30 || in.ResendIntervalSeconds > 300 {
		return memberAuthError("invalid_sms_config")
	}
	for _, p := range in.AllowedPrefixes {
		if len(p) < 2 || len(p) > 5 || p[0] != '+' || strings.Trim(p[1:], "0123456789") != "" || p[1] == '0' {
			return memberAuthError("invalid_sms_config")
		}
	}
	tenant := bizctx.TenantID(ctx)
	return withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		r, err := memberSMSConfigTx(ctx, tx, tenant, true)
		if err != nil {
			return err
		}
		if r.Id > 0 && r.ConfigVersion != in.Version {
			return memberAuthError("config_changed")
		}
		if in.Enabled {
			var template entity.SmsTemplate
			if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenant, Id: in.TemplateID, Status: 1}).Fields("id,content").LockUpdate().Scan(&template); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			if template.Id == 0 || !memberSMSTemplate(template.Content) {
				return memberAuthError("invalid_sms_template")
			}
			_, channel, err := notificationchannel.NotificationChannelTx(ctx, tx, tenant, "sms")
			if err != nil {
				return err
			}
			if channel.Status != 1 || notificationchannel.ValidateNotificationChannel(channel) != nil {
				return memberAuthError("sms_channel_unavailable")
			}
		}
		if r.Id == 0 {
			return dbmodel.RequireOne(dao.TenantMemberSmsConfig.Ctx(ctx).TX(tx).Data(do.TenantMemberSmsConfig{Id: utility.GenID(), TenantId: tenant, Enabled: in.Enabled, AllowRegistration: in.AllowRegistration, TemplateId: in.TemplateID, AllowedPrefixes: gjson.New(in.AllowedPrefixes), HourLimit: in.HourLimit, DayLimit: in.DayLimit, TenantDayLimit: in.TenantDayLimit, CodeExpireMinutes: in.CodeExpireMinutes, MaxAttempts: in.MaxAttempts, ResendIntervalSeconds: in.ResendIntervalSeconds, ConfigVersion: 1, SecurityVersion: 1}).Insert())
		}
		security := r.SecurityVersion
		if r.Enabled != in.Enabled {
			if err := memberAuthPermission(ctx, "member:sms-login:status", false); err != nil {
				return err
			}
			security++
		}
		return dbmodel.RequireOne(dao.TenantMemberSmsConfig.Ctx(ctx).TX(tx).Where(do.TenantMemberSmsConfig{TenantId: tenant, Id: r.Id, ConfigVersion: r.ConfigVersion}).Data(do.TenantMemberSmsConfig{Enabled: in.Enabled, AllowRegistration: in.AllowRegistration, TemplateId: in.TemplateID, AllowedPrefixes: gjson.New(in.AllowedPrefixes), HourLimit: in.HourLimit, DayLimit: in.DayLimit, TenantDayLimit: in.TenantDayLimit, CodeExpireMinutes: in.CodeExpireMinutes, MaxAttempts: in.MaxAttempts, ResendIntervalSeconds: in.ResendIntervalSeconds, ConfigVersion: r.ConfigVersion + 1, SecurityVersion: security}).Update())
	})
}
