package openapi

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/snowflake"
)

const (
	// developerAppsMax 是每个开发者最多的应用数（含待审批、已驳回）：防止垃圾申请，正常合作方 1–3 个够用。
	developerAppsMax     = 10
	developerTextMax     = 100
	developerWebsiteMax  = 255
	developerTokenMaxCap = 3650
)

var developerConfigSvc = systemconfig.New()

func developerDenied(key string) error {
	return inputerror.New(consts.CodeNoPermission, key)
}

// developerTx 在会员所属租户的事务里运行：租户没有开启开发者门户时拒绝。developer 是会员的开发者资料，没有时为零值。
func developerTx(ctx context.Context, caller model.OpenAPIDeveloperCaller, fn func(context.Context, gdb.TX, entity.OpenApiDeveloper) error) error {
	if caller.TenantId == "" || caller.MemberId <= 0 {
		return developerDenied("openapi.developer_portal_disabled")
	}
	return tenancy.WithTenantContext(ctx, caller.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if !developerConfigSvc.RuntimeBoolForTenantTx(ctx, tx, caller.TenantId, systemconfig.OpenAPIDeveloperPortalEnabledKey, false) {
			return developerDenied("openapi.developer_portal_disabled")
		}
		var developer entity.OpenApiDeveloper
		if err := dao.OpenApiDeveloper.Ctx(ctx).TX(tx).Where(do.OpenApiDeveloper{TenantId: caller.TenantId, MemberId: caller.MemberId}).Scan(&developer); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		return fn(ctx, tx, developer)
	})
}

// activeDeveloperTx 同 developerTx，但要求已经是启用的开发者。
func activeDeveloperTx(ctx context.Context, caller model.OpenAPIDeveloperCaller, fn func(context.Context, gdb.TX, entity.OpenApiDeveloper) error) error {
	return developerTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		switch {
		case developer.Id == 0:
			return developerDenied("openapi.developer_profile_required")
		case developer.Status != consts.StatusEnabled:
			return developerDenied("openapi.developer_suspended")
		}
		return fn(ctx, tx, developer)
	})
}

func currentDeveloperAgreementTx(ctx context.Context, tx gdb.TX, tenant string) (string, error) {
	docs, err := developerConfigSvc.LegalDocumentsForTenantTx(ctx, tx, tenant)
	if err != nil {
		return "", err
	}
	return docs.DeveloperAgreement.Version, nil
}

func developerTokenMaxDaysTx(ctx context.Context, tx gdb.TX, tenant string) int {
	days := developerConfigSvc.RuntimeIntForTenantTx(ctx, tx, tenant, systemconfig.OpenAPIDeveloperTokenMaxDaysKey, developerTokenMaxCap)
	if days < 1 || days > developerTokenMaxCap {
		return developerTokenMaxCap
	}
	return days
}

// DeveloperProfile 返回会员的开发者资料和成为开发者需要的信息（当前协议版本、邮箱是否已验证、Token 最长有效期）。
func (s *Service) DeveloperProfile(ctx context.Context, caller model.OpenAPIDeveloperCaller) (*model.OpenAPIDeveloperProfile, error) {
	out := &model.OpenAPIDeveloperProfile{Email: caller.Email, EmailVerified: caller.EmailVerified}
	err := developerTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		version, err := currentDeveloperAgreementTx(ctx, tx, caller.TenantId)
		if err != nil {
			return err
		}
		out.CurrentAgreementVersion, out.MaxTokenDays = version, developerTokenMaxDaysTx(ctx, tx, caller.TenantId)
		if developer.Id > 0 {
			out.Exists, out.DisplayName, out.ContactName, out.Website = true, developer.DisplayName, developer.ContactName, developer.Website
			out.Status, out.AgreementVersion = developer.Status, developer.AgreementVersion
		}
		return nil
	})
	return out, err
}

// SaveDeveloperProfile 填写或修改开发者资料：会员邮箱必须已验证，必须同意当前版本的开发者协议。
func (s *Service) SaveDeveloperProfile(ctx context.Context, caller model.OpenAPIDeveloperCaller, in model.OpenAPIDeveloperProfileInput) error {
	name, contact, website := strings.TrimSpace(in.DisplayName), strings.TrimSpace(in.ContactName), strings.TrimSpace(in.Website)
	switch {
	case !caller.EmailVerified:
		return managedAPIInvalid("openapi.developer_email_unverified")
	case name == "":
		return managedAPIInvalid("openapi.developer_name_required")
	case len([]rune(name)) > developerTextMax || len([]rune(contact)) > developerTextMax || len([]rune(website)) > developerWebsiteMax:
		return managedAPIInvalid("openapi.developer_text_too_long")
	case website != "" && !strings.HasPrefix(website, "https://") && !strings.HasPrefix(website, "http://"):
		return managedAPIInvalid("openapi.developer_website_invalid")
	case !in.Agreed:
		return managedAPIInvalid("openapi.developer_agreement_required")
	}
	return developerTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		version, err := currentDeveloperAgreementTx(ctx, tx, caller.TenantId)
		if err != nil {
			return err
		}
		if in.AgreementVersion != version {
			return managedAPIInvalid("openapi.developer_agreement_outdated")
		}
		data := do.OpenApiDeveloper{DisplayName: name, ContactName: contact, Website: website, AgreementVersion: version, AgreementAcceptedAt: gtime.Now()}
		if developer.Id > 0 {
			return apiAffected(dao.OpenApiDeveloper.Ctx(ctx).TX(tx).Where(do.OpenApiDeveloper{TenantId: caller.TenantId, Id: developer.Id}).Data(data).Update())
		}
		data.Id, data.TenantId, data.MemberId, data.Status = snowflake.GenID(), caller.TenantId, caller.MemberId, consts.StatusEnabled
		_, err = dao.OpenApiDeveloper.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
}

// developerVisibleCodesTx 是开发者可以申请的接口：已注册、启用、Token 模式、开放给开发者申请。
func developerVisibleCodesTx(ctx context.Context, tx gdb.TX, tenant string) ([]model.OpenAPIRegistrationItem, error) {
	rows, err := registeredAPIsTx(ctx, tx, tenant)
	if err != nil {
		return nil, err
	}
	visible := []model.OpenAPIRegistrationItem{}
	for _, row := range rows {
		if row.Registered && row.Enabled && row.AuthMode == "token" && row.DeveloperVisible {
			visible = append(visible, row)
		}
	}
	return visible, nil
}

func checkDeveloperCodesTx(ctx context.Context, tx gdb.TX, tenant string, codes []string) error {
	if len(codes) == 0 {
		return managedAPIInvalid("openapi.developer_api_required")
	}
	if err := ValidateOpenAPIPermissions(codes); err != nil {
		return err
	}
	visible, err := developerVisibleCodesTx(ctx, tx, tenant)
	if err != nil {
		return err
	}
	for _, code := range codes {
		if !slices.ContainsFunc(visible, func(row model.OpenAPIRegistrationItem) bool { return row.Code == code }) {
			return managedAPIInvalid("openapi.developer_api_unavailable")
		}
	}
	return nil
}

func validateDeveloperReason(reason string) error {
	if len([]rune(reason)) > appTextMaxLength {
		return managedAPIInvalid("openapi.app_text_too_long")
	}
	return nil
}

// DeveloperApps 列出开发者自己的应用。
func (s *Service) DeveloperApps(ctx context.Context, caller model.OpenAPIDeveloperCaller) ([]model.OpenAPIAppItem, error) {
	out := []model.OpenAPIAppItem{}
	err := developerTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		if developer.Id == 0 {
			return nil
		}
		rows := []entity.OpenApiApp{}
		if err := dao.OpenApiApp.Ctx(ctx).TX(tx).Fields(appFields).Where(do.OpenApiApp{TenantId: caller.TenantId, DeveloperId: developer.Id}).OrderDesc("id").Limit(developerAppsMax * 2).Scan(&rows); err != nil {
			return err
		}
		var err error
		out, err = appItemsTx(ctx, tx, caller.TenantId, rows)
		return err
	})
	return out, err
}

func lockDeveloperAppTx(ctx context.Context, tx gdb.TX, tenant string, developerID, appID int64) (entity.OpenApiApp, error) {
	var app entity.OpenApiApp
	if err := dao.OpenApiApp.Ctx(ctx).TX(tx).Fields(appFields).Where(do.OpenApiApp{TenantId: tenant, Id: appID, DeveloperId: developerID}).LockUpdate().Scan(&app); err != nil && !pgmodel.IsNoRows(err) {
		return app, err
	}
	if app.Id == 0 {
		return app, managedAPIInvalid("openapi.app_not_found")
	}
	return app, nil
}

// DeveloperApp 返回开发者自己的一个应用。
func (s *Service) DeveloperApp(ctx context.Context, caller model.OpenAPIDeveloperCaller, id int64) (*model.OpenAPIAppItem, error) {
	var out *model.OpenAPIAppItem
	err := activeDeveloperTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		app, err := lockDeveloperAppTx(ctx, tx, caller.TenantId, developer.Id, id)
		if err != nil {
			return err
		}
		items, err := appItemsTx(ctx, tx, caller.TenantId, []entity.OpenApiApp{app})
		if err == nil {
			out = &items[0]
		}
		return err
	})
	return out, err
}

// lockDeveloperTx 锁住开发者这一行：同一个开发者同时新建应用时逐个数、逐个插，不会超过 developerAppsMax。
func lockDeveloperTx(ctx context.Context, tx gdb.TX, tenant string, developerID int64) error {
	_, err := dao.OpenApiDeveloper.Ctx(ctx).TX(tx).Fields("id").Where(do.OpenApiDeveloper{TenantId: tenant, Id: developerID}).LockUpdate().Value()
	return err
}

// CreateDeveloperApp 开发者创建应用并申请接口，应用状态为待审批；每个开发者最多 developerAppsMax 个应用。
func (s *Service) CreateDeveloperApp(ctx context.Context, caller model.OpenAPIDeveloperCaller, in model.OpenAPIDeveloperAppInput) (int64, error) {
	if err := validateAppText(in.Name, in.Description, ""); err != nil {
		return 0, err
	}
	if err := validateDeveloperReason(in.Reason); err != nil {
		return 0, err
	}
	codes := uniqueStrings(in.ApiCodes)
	id := snowflake.GenID()
	err := activeDeveloperTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		if err := lockDeveloperTx(ctx, tx, caller.TenantId, developer.Id); err != nil {
			return err
		}
		count, err := dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: caller.TenantId, DeveloperId: developer.Id}).Count()
		if err != nil {
			return err
		}
		if count >= developerAppsMax {
			return managedAPIInvalid("openapi.developer_apps_limit")
		}
		if err := checkDeveloperCodesTx(ctx, tx, caller.TenantId, codes); err != nil {
			return err
		}
		now := gtime.Now()
		if _, err = dao.OpenApiApp.Ctx(ctx).TX(tx).Data(do.OpenApiApp{
			Id: id, TenantId: caller.TenantId, Name: strings.TrimSpace(in.Name), Description: strings.TrimSpace(in.Description),
			OwnerType: AppOwnerDeveloper, DeveloperId: developer.Id, Status: AppStatusPending, ApiCodes: gjson.New([]string{}),
			IpAllowlist: gjson.New([]string{}), RateLimitPerMinute: AppRateLimitMax,
			PendingApiCodes: gjson.New(codes), PendingReason: strings.TrimSpace(in.Reason), PendingAt: now,
		}).Insert(); err != nil {
			return err
		}
		return notifyReviewersTx(ctx, tx, caller.TenantId, entity.OpenApiApp{Id: id, Name: strings.TrimSpace(in.Name)}, now.Time)
	})
	return id, err
}

// UpdateDeveloperApp 开发者修改自己应用的名称、说明和 IP 白名单；管理员要求必填白名单时不能清空。
func (s *Service) UpdateDeveloperApp(ctx context.Context, caller model.OpenAPIDeveloperCaller, in model.OpenAPIDeveloperAppUpdateInput) error {
	if err := validateAppText(in.Name, in.Description, ""); err != nil {
		return err
	}
	allowlist, err := normalizeIPAllowlist(in.IpAllowlist)
	if err != nil {
		return err
	}
	return activeDeveloperTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		app, err := lockDeveloperAppTx(ctx, tx, caller.TenantId, developer.Id, in.Id)
		if err != nil {
			return err
		}
		if app.IpAllowlistRequired && len(allowlist) == 0 {
			return managedAPIInvalid("openapi.ip_allowlist_required")
		}
		return apiAffected(dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: caller.TenantId, Id: app.Id}).
			Data(do.OpenApiApp{Name: strings.TrimSpace(in.Name), Description: strings.TrimSpace(in.Description), IpAllowlist: gjson.New(allowlist)}).Update())
	})
}

// RequestDeveloperAppAPIs 开发者为应用申请接口：只记新增的接口，和还没审批的上一次申请合在一起；没有新增（都已授权或已在审批中）时拒绝，
// 也不再通知审批人。已驳回的应用重新提交后回到待审批；审批期间已有授权照常可用。
func (s *Service) RequestDeveloperAppAPIs(ctx context.Context, caller model.OpenAPIDeveloperCaller, in model.OpenAPIDeveloperRequestInput) error {
	if err := validateDeveloperReason(in.Reason); err != nil {
		return err
	}
	codes := uniqueStrings(in.ApiCodes)
	return activeDeveloperTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		app, err := lockDeveloperAppTx(ctx, tx, caller.TenantId, developer.Id, in.Id)
		if err != nil {
			return err
		}
		if err := checkDeveloperCodesTx(ctx, tx, caller.TenantId, codes); err != nil {
			return err
		}
		granted, pending := apiJSONStrings(app.ApiCodes), apiJSONStrings(app.PendingApiCodes)
		added := slices.DeleteFunc(slices.Clone(codes), func(code string) bool {
			return slices.Contains(granted, code) || slices.Contains(pending, code)
		})
		if len(added) == 0 {
			return managedAPIInvalid("openapi.developer_request_nothing_new")
		}
		now := gtime.Now()
		data := do.OpenApiApp{PendingApiCodes: gjson.New(slices.Concat(pending, added)), PendingReason: pendingReason(app.PendingReason, in.Reason), PendingAt: now}
		if app.Status == AppStatusRejected {
			data.Status = AppStatusPending
		}
		if err := apiAffected(dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: caller.TenantId, Id: app.Id}).Data(data).Update()); err != nil {
			return err
		}
		return notifyReviewersTx(ctx, tx, caller.TenantId, app, now.Time)
	})
}

// pendingReason 把这次的申请理由放在还没审批的上一次理由前面；超过列宽时截掉旧的部分。审批或驳回后旧理由已清空。
func pendingReason(previous, reason string) string {
	return clip(strings.TrimSpace(strings.TrimSpace(reason)+"\n"+previous), appTextMaxLength)
}

// DeleteDeveloperApp 开发者删除自己的应用，同时撤销它的 Token。
func (s *Service) DeleteDeveloperApp(ctx context.Context, caller model.OpenAPIDeveloperCaller, id int64) error {
	return activeDeveloperTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		if _, err := lockDeveloperAppTx(ctx, tx, caller.TenantId, developer.Id, id); err != nil {
			return err
		}
		return deleteAppsTx(ctx, tx, caller.TenantId, []int64{id})
	})
}

// DeveloperAppTokens 列出开发者自己一个应用的 Token。
func (s *Service) DeveloperAppTokens(ctx context.Context, caller model.OpenAPIDeveloperCaller, appID int64) ([]model.OpenAPITokenItem, error) {
	out := []model.OpenAPITokenItem{}
	err := activeDeveloperTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		if _, err := lockDeveloperAppTx(ctx, tx, caller.TenantId, developer.Id, appID); err != nil {
			return err
		}
		var err error
		out, err = appTokensTx(ctx, tx, caller.TenantId, appID)
		return err
	})
	return out, err
}

// developerTokenExpiry 开发者的 Token 必须设到期时间，最长为租户设置的天数。
func developerTokenExpiry(value string, maxDays int) (*gtime.Time, error) {
	if strings.TrimSpace(value) == "" {
		return nil, managedAPIInvalid("openapi.developer_token_expiry_required")
	}
	expiry, err := parseTokenExpiry(value)
	if err != nil {
		return nil, err
	}
	if expiry.Time.After(time.Now().AddDate(0, 0, maxDays)) {
		return nil, inputerror.Invalid("openapi.developer_token_expiry_too_long", i18n.Params{"days": maxDays})
	}
	return expiry, nil
}

// requireCurrentAgreementTx 开发者协议更新后，要重新同意才能签发、轮换 Token。
func requireCurrentAgreementTx(ctx context.Context, tx gdb.TX, tenant string, developer entity.OpenApiDeveloper) error {
	version, err := currentDeveloperAgreementTx(ctx, tx, tenant)
	if err != nil {
		return err
	}
	if developer.AgreementVersion != version {
		return managedAPIInvalid("openapi.developer_agreement_outdated")
	}
	return nil
}

// CreateDeveloperToken 开发者给自己已启用的应用签发 Token，明文只返回这一次。
func (s *Service) CreateDeveloperToken(ctx context.Context, caller model.OpenAPIDeveloperCaller, in model.OpenAPITokenCreateInput) (int64, string, error) {
	if err := validateTokenText(in.Name, in.Remark); err != nil {
		return 0, "", err
	}
	var id int64
	var plain string
	err := activeDeveloperTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		if err := requireCurrentAgreementTx(ctx, tx, caller.TenantId, developer); err != nil {
			return err
		}
		expiry, err := developerTokenExpiry(in.ExpiresAt, developerTokenMaxDaysTx(ctx, tx, caller.TenantId))
		if err != nil {
			return err
		}
		if _, err := lockDeveloperAppTx(ctx, tx, caller.TenantId, developer.Id, in.AppId); err != nil {
			return err
		}
		app, err := lockTokenAppTx(ctx, tx, caller.TenantId, in.AppId, false)
		if err != nil {
			return err
		}
		active, err := activeTokenCountTx(ctx, tx, caller.TenantId, app.Id, 0)
		if err != nil {
			return err
		}
		if active >= appActiveTokensMax {
			return managedAPIInvalid("openapi.token_limit_reached")
		}
		id, plain, err = insertTokenTx(ctx, tx, caller.TenantId, tokenIssue{appID: app.Id, name: in.Name, remark: in.Remark, expiry: expiry, createdByMember: caller.MemberId})
		return err
	})
	if err != nil {
		return 0, "", err
	}
	return id, plain, nil
}

// RotateDeveloperToken 开发者轮换自己应用的 Token；新 Token 同样必须设到期时间。
func (s *Service) RotateDeveloperToken(ctx context.Context, caller model.OpenAPIDeveloperCaller, in model.OpenAPITokenRotateInput) (string, error) {
	var plain string
	err := activeDeveloperTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		if err := requireCurrentAgreementTx(ctx, tx, caller.TenantId, developer); err != nil {
			return err
		}
		if _, err := developerTokenExpiry(in.ExpiresAt, developerTokenMaxDaysTx(ctx, tx, caller.TenantId)); err != nil {
			return err
		}
		var err error
		plain, err = rotateTokenTx(ctx, tx, caller.TenantId, in, caller.MemberId, func(app entity.OpenApiApp) error {
			if app.DeveloperId != developer.Id {
				return managedAPIInvalid("openapi.token_not_found")
			}
			return nil
		})
		return err
	})
	return plain, err
}

// DeleteDeveloperToken 开发者撤销自己应用的一把 Token。
func (s *Service) DeleteDeveloperToken(ctx context.Context, caller model.OpenAPIDeveloperCaller, id int64) error {
	return activeDeveloperTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		appID, err := tokenAppIDTx(ctx, tx, caller.TenantId, id)
		if err != nil {
			return err
		}
		if _, err := lockDeveloperAppTx(ctx, tx, caller.TenantId, developer.Id, appID); err != nil {
			return managedAPIInvalid("openapi.token_not_found")
		}
		return deleteTokensTx(ctx, tx, caller.TenantId, []int64{id})
	})
}

func developerAppIDsTx(ctx context.Context, tx gdb.TX, tenant string, developerID int64) ([]int64, error) {
	rows, err := dao.OpenApiApp.Ctx(ctx).TX(tx).Fields("id").Where(do.OpenApiApp{TenantId: tenant, DeveloperId: developerID}).Array()
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.Int64())
	}
	return ids, nil
}

// DeveloperCallLogs 查询开发者自己应用的调用日志（门户不提供精确总数，总数封顶）。
func (s *Service) DeveloperCallLogs(ctx context.Context, caller model.OpenAPIDeveloperCaller, in model.OpenAPICallLogListInput) (*model.OpenAPICallLogListOutput, error) {
	var ids []int64
	if err := activeDeveloperTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		var err error
		ids, err = developerAppIDsTx(ctx, tx, caller.TenantId, developer.Id)
		return err
	}); err != nil {
		return nil, err
	}
	in.AppIds = ids
	if err := pgmodel.CheckPortalListPage(in.Page, in.PageSize); err != nil {
		return nil, err
	}
	return callLogs(pgmodel.WithCappedListTotal(ctx), caller.TenantId, in)
}

// DeveloperUsage 查询开发者自己一个应用的用量统计。
func (s *Service) DeveloperUsage(ctx context.Context, caller model.OpenAPIDeveloperCaller, appID int64, from, to string) ([]model.OpenAPIUsageItem, error) {
	var ids []int64
	if err := activeDeveloperTx(ctx, caller, func(ctx context.Context, tx gdb.TX, developer entity.OpenApiDeveloper) error {
		var err error
		ids, err = developerAppIDsTx(ctx, tx, caller.TenantId, developer.Id)
		return err
	}); err != nil {
		return nil, err
	}
	return usage(ctx, caller.TenantId, appID, ids, from, to)
}
