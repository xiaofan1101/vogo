package openapi

import (
	"context"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/ipallowlist"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

const (
	AppOwnerTenant    = "tenant"
	AppOwnerDeveloper = "developer"

	AppStatusPending  = "pending"
	AppStatusActive   = "active"
	AppStatusDisabled = "disabled"
	AppStatusRejected = "rejected"

	// AppRateLimitMax 是按应用每分钟额度的上限（用户 2026-12-21 定）；默认值等于上限，要限制时管理员调小。
	AppRateLimitMax = 6000
	// AppDailyQuotaMax 是每日配额的上限：每分钟最多 AppRateLimitMax 次 × 1440 分钟，再大也用不到。
	AppDailyQuotaMax = AppRateLimitMax * 1440
	// appIPAllowlistMax 是每个应用 IP 白名单的条数上限：合作方出口一般不超过十几个。
	appIPAllowlistMax = 50
	// appActiveTokensMax 是一个应用同时有效（启用且未过期）的 Token 上限：轮换需要新旧并存，2 把够用。
	appActiveTokensMax = 2
	// appListPageSizeMax 是应用列表每页最多的条数。
	appListPageSizeMax = 100
	appNameMaxLength   = 100
	appTextMaxLength   = 500
)

const appFields = "id,tenant_id,name,description,owner_type,developer_id,status,api_codes,config_app_id,config_environment_id,namespace_scopes,job_id,ip_allowlist,ip_allowlist_required,rate_limit_per_minute,daily_quota,pending_api_codes,pending_reason,pending_at,review_remark,reviewed_by,reviewed_at,contact_email,last_used_at,remark,created_by,updated_by,created_at,updated_at"

func appScope(app entity.OpenApiApp) model.OpenAPIScope {
	return apiScope(app.ConfigAppId, app.ConfigEnvironmentId, app.JobId, app.NamespaceScopes)
}

func uniqueStrings(values []string) []string {
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !slices.Contains(out, value) {
			out = append(out, value)
		}
	}
	return out
}

// normalizeAppGrant 校验并整理授权和限制：接口在代码目录里，IP 白名单格式正确，限流、配额在范围内。限流不填（0）按上限。
func normalizeAppGrant(in model.OpenAPIAppGrant) (model.OpenAPIAppGrant, error) {
	out := in
	out.ApiCodes = uniqueStrings(in.ApiCodes)
	if err := ValidateOpenAPIPermissions(out.ApiCodes); err != nil {
		return out, err
	}
	allowlist, err := normalizeIPAllowlist(in.IpAllowlist)
	if err != nil {
		return out, err
	}
	out.IpAllowlist = allowlist
	if out.IpAllowlistRequired && len(out.IpAllowlist) == 0 {
		return out, managedAPIInvalid("openapi.ip_allowlist_required")
	}
	if out.RateLimitPerMinute == 0 {
		out.RateLimitPerMinute = AppRateLimitMax
	}
	if out.RateLimitPerMinute < 1 || out.RateLimitPerMinute > AppRateLimitMax {
		return out, managedAPIInvalid("openapi.rate_limit_invalid")
	}
	if out.DailyQuota < 0 || out.DailyQuota > AppDailyQuotaMax {
		return out, managedAPIInvalid("openapi.daily_quota_invalid")
	}
	if out.NamespaceScopes == nil {
		out.NamespaceScopes = []string{}
	}
	return out, nil
}

// normalizeIPAllowlist 去掉空行和重复，按 IP 白名单的写法校验每一条。
func normalizeIPAllowlist(entries []string) ([]string, error) {
	out := uniqueStrings(entries)
	if len(out) > appIPAllowlistMax {
		return nil, managedAPIInvalid("openapi.ip_allowlist_too_many")
	}
	if len(out) > 0 {
		if _, err := ipallowlist.Parse(strings.Join(out, "\n")); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// validateAppScopeTx 授权了配置接口就要有配置应用，授权了触发任务就要有任务；范围里的对象必须有效。
func validateAppScopeTx(ctx context.Context, tx gdb.TX, tenant string, codes []string, scope model.OpenAPIScope) error {
	for _, code := range codes {
		if strings.HasPrefix(code, "openapi:config:") && scope.ConfigAppId <= 0 || code == OpenAPIJobTrigger && scope.JobId <= 0 {
			return managedAPIInvalid("openapi.scope_required")
		}
	}
	return validateAPIScopeTx(ctx, tx, tenant, scope, "", false, true)
}

// authorizeAppGrantTx 给应用授权等同于交出这些业务能力：新加的接口必须已注册并启用，操作人自己要有对应的后台业务权限，
// 绑定任务时按任务中心的触发授权检查。before 是授权前的接口，新建时为空。
func authorizeAppGrantTx(ctx context.Context, tx gdb.TX, tenant string, codes, before []string, scope model.OpenAPIScope) error {
	rows, err := registeredAPIsTx(ctx, tx, tenant)
	if err != nil {
		return err
	}
	for _, code := range codes {
		if slices.Contains(before, code) {
			continue
		}
		if !slices.ContainsFunc(rows, func(r model.OpenAPIRegistrationItem) bool { return r.Code == code && r.Registered && r.Enabled }) {
			return managedAPIInvalid("openapi.register_before_grant")
		}
	}
	if err := ensureOpenAPIAppGrantable(ctx, codes, scope); err != nil {
		return err
	}
	return authorizeOpenAPIJobScopeTx(ctx, tx, tenant, scope, false)
}

func appGrantChanged(app entity.OpenApiApp, codes []string, scope model.OpenAPIScope) bool {
	before := apiJSONStrings(app.ApiCodes)
	slices.Sort(before)
	after := slices.Clone(codes)
	slices.Sort(after)
	return !slices.Equal(before, after) || !sameAPIScope(appScope(app), scope)
}

func lockAppTx(ctx context.Context, tx gdb.TX, tenant string, id int64) (entity.OpenApiApp, error) {
	var app entity.OpenApiApp
	if err := dao.OpenApiApp.Ctx(ctx).TX(tx).Fields(appFields).Where(do.OpenApiApp{TenantId: tenant, Id: id}).LockUpdate().Scan(&app); err != nil && !pgmodel.IsNoRows(err) {
		return app, err
	}
	if app.Id == 0 {
		return app, managedAPIInvalid("openapi.app_not_found")
	}
	return app, nil
}

func validateAppText(name, description, remark string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return managedAPIInvalid("openapi.app_name_required")
	case len([]rune(strings.TrimSpace(name))) > appNameMaxLength:
		return managedAPIInvalid("openapi.app_name_too_long")
	case len([]rune(description)) > appTextMaxLength || len([]rune(remark)) > appTextMaxLength:
		return managedAPIInvalid("openapi.app_text_too_long")
	}
	return nil
}

func appGrantData(grant model.OpenAPIAppGrant) do.OpenApiApp {
	return do.OpenApiApp{
		ApiCodes: gjson.New(grant.ApiCodes), ConfigAppId: grant.ConfigAppId, ConfigEnvironmentId: grant.ConfigEnvironmentId,
		NamespaceScopes: gjson.New(grant.NamespaceScopes), JobId: grant.JobId, IpAllowlist: gjson.New(grant.IpAllowlist),
		IpAllowlistRequired: grant.IpAllowlistRequired, RateLimitPerMinute: grant.RateLimitPerMinute, DailyQuota: grant.DailyQuota,
	}
}

// CreateApp 新建自有应用（租户自己的系统用）；开发者应用只能由开发者在门户申请。
func (s *Service) CreateApp(ctx context.Context, in model.OpenAPIAppCreateInput) (int64, error) {
	if err := requireManagedAPIPermission(ctx, "open-api:app:manage"); err != nil {
		return 0, err
	}
	if err := validateAppText(in.Name, in.Description, in.Remark); err != nil {
		return 0, err
	}
	status := in.Status
	if status == "" {
		status = AppStatusActive
	}
	if status != AppStatusActive && status != AppStatusDisabled {
		return 0, managedAPIInvalid("openapi.app_status_invalid")
	}
	grant, err := normalizeAppGrant(in.OpenAPIAppGrant)
	if err != nil {
		return 0, err
	}
	id := snowflake.GenID()
	err = ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		if err := validateAppScopeTx(ctx, tx, tenant, grant.ApiCodes, grant.OpenAPIScope); err != nil {
			return err
		}
		// 新建一律按操作人的业务权限检查：停用状态新建的应用，别人启用后同样能用。
		if err := authorizeAppGrantTx(ctx, tx, tenant, grant.ApiCodes, nil, grant.OpenAPIScope); err != nil {
			return err
		}
		data := appGrantData(grant)
		data.Id, data.TenantId, data.Name, data.Description = id, tenant, strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
		data.OwnerType, data.DeveloperId, data.Status = AppOwnerTenant, 0, status
		data.ContactEmail, data.Remark = strings.TrimSpace(in.ContactEmail), in.Remark
		data.PendingApiCodes = gjson.New([]string{})
		data.CreatedBy, data.UpdatedBy = bizctx.UserID(ctx), bizctx.UserID(ctx)
		_, err := dao.OpenApiApp.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
	return id, err
}

// UpdateApp 修改应用的名称、说明和授权；改了授权的接口或业务范围时按授出业务能力检查，只改名称、说明、限制时不检查。
func (s *Service) UpdateApp(ctx context.Context, in model.OpenAPIAppUpdateInput) error {
	if err := requireManagedAPIPermission(ctx, "open-api:app:manage"); err != nil {
		return err
	}
	if err := validateAppText(in.Name, in.Description, in.Remark); err != nil {
		return err
	}
	grant, err := normalizeAppGrant(in.OpenAPIAppGrant)
	if err != nil {
		return err
	}
	return ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		app, err := lockAppTx(ctx, tx, tenant, in.Id)
		if err != nil {
			return err
		}
		if appGrantChanged(app, grant.ApiCodes, grant.OpenAPIScope) {
			if err := validateAppScopeTx(ctx, tx, tenant, grant.ApiCodes, grant.OpenAPIScope); err != nil {
				return err
			}
			if err := authorizeAppGrantTx(ctx, tx, tenant, grant.ApiCodes, apiJSONStrings(app.ApiCodes), grant.OpenAPIScope); err != nil {
				return err
			}
		}
		data := appGrantData(grant)
		data.Name, data.Description, data.ContactEmail, data.Remark = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description), strings.TrimSpace(in.ContactEmail), in.Remark
		data.UpdatedBy = bizctx.UserID(ctx)
		return apiAffected(dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: tenant, Id: app.Id}).Data(data).Update())
	})
}

// SetAppsStatus 启用或停用一批应用。待审批、已驳回的应用只能经审批改状态；启用停用过的应用等同于交出它的能力，按授出业务能力检查。
func (s *Service) SetAppsStatus(ctx context.Context, ids []int64, status string) error {
	if err := requireManagedAPIPermission(ctx, "open-api:app:manage"); err != nil {
		return err
	}
	if status != AppStatusActive && status != AppStatusDisabled {
		return managedAPIInvalid("openapi.app_status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		for _, id := range ids {
			app, err := lockAppTx(ctx, tx, tenant, id)
			if err != nil {
				return err
			}
			if app.Status == AppStatusPending || app.Status == AppStatusRejected {
				return managedAPIInvalid("openapi.app_needs_review")
			}
			if status == AppStatusActive && app.Status != AppStatusActive {
				codes, scope := apiJSONStrings(app.ApiCodes), appScope(app)
				if err := validateAppScopeTx(ctx, tx, tenant, codes, scope); err != nil {
					return err
				}
				if err := authorizeAppGrantTx(ctx, tx, tenant, codes, codes, scope); err != nil {
					return err
				}
			}
			if err := apiAffected(dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: tenant, Id: id}).Data(do.OpenApiApp{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteApps 删除一批应用，同时撤销并删除它们的 Token；任一条已不存在时整批不变。调用日志保留。
func (s *Service) DeleteApps(ctx context.Context, ids []int64) error {
	if err := requireManagedAPIPermission(ctx, "open-api:app:manage"); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		for _, id := range ids {
			if _, err := lockAppTx(ctx, tx, tenant, id); err != nil {
				return err
			}
		}
		return deleteAppsTx(ctx, tx, tenant, ids)
	})
}

// deleteAppsTx 先删应用的 Token 和定位记录，再做引用检查、删应用；调用方已锁住这些应用。
func deleteAppsTx(ctx context.Context, tx gdb.TX, tenant string, ids []int64) error {
	rows, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Fields("id").Where(do.OpenApiToken{TenantId: tenant}).WhereIn("app_id", ids).Array()
	if err != nil {
		return err
	}
	tokenIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		tokenIDs = append(tokenIDs, row.Int64())
	}
	if err := deleteTokensTx(ctx, tx, tenant, tokenIDs); err != nil {
		return err
	}
	for _, id := range ids {
		if err := relations.ValidateDeletedDataReferences(ctx, tx, "open_api_app", id, false); err != nil {
			return err
		}
	}
	result, err := dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: tenant}).WhereIn("id", ids).Delete()
	return pgmodel.RequireAffected(result, err, len(ids), "openapi.record_changed")
}

// ReviewApp 审批开发者的应用申请或授权申请。批准的接口只能从申请的和已有的接口里选，新加的接口必须已注册、启用、
// 是 Token 模式并且开发者可申请；驳回必须写原因。
func (s *Service) ReviewApp(ctx context.Context, in model.OpenAPIAppReviewInput) error {
	if err := requireManagedAPIPermission(ctx, "open-api:app:review"); err != nil {
		return err
	}
	remark := strings.TrimSpace(in.ReviewRemark)
	if len([]rune(remark)) > appTextMaxLength {
		return managedAPIInvalid("openapi.app_text_too_long")
	}
	if !in.Approve && remark == "" {
		return managedAPIInvalid("openapi.review_remark_required")
	}
	grant, err := normalizeAppGrant(in.OpenAPIAppGrant)
	if err != nil {
		return err
	}
	return ownAPITx(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		app, err := lockAppTx(ctx, tx, tenant, in.Id)
		if err != nil {
			return err
		}
		requested := apiJSONStrings(app.PendingApiCodes)
		if app.OwnerType != AppOwnerDeveloper || len(requested) == 0 {
			return managedAPIInvalid("openapi.app_no_pending_request")
		}
		// pending_at 保留为最近一次申请的时间；有没有待审批的申请看 pending_api_codes 是否为空。
		data := do.OpenApiApp{PendingApiCodes: gjson.New([]string{}), PendingReason: "", ReviewRemark: remark, ReviewedBy: bizctx.UserID(ctx), ReviewedAt: gtime.Now(), UpdatedBy: bizctx.UserID(ctx)}
		email, err := developerEmailTx(ctx, tx, tenant, app.DeveloperId)
		if err != nil {
			return err
		}
		if !in.Approve {
			if app.Status == AppStatusPending {
				data.Status = AppStatusRejected
			}
			if err := apiAffected(dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: tenant, Id: app.Id}).Data(data).Update()); err != nil {
				return err
			}
			mailAfterCommit(ctx, email, "openapi.mail_rejected_subject", "openapi.mail_rejected_content", i18n.Params{"app": app.Name, "remark": remark})
			return nil
		}
		if err := checkReviewCodesTx(ctx, tx, tenant, app, requested, grant.ApiCodes); err != nil {
			return err
		}
		if err := validateAppScopeTx(ctx, tx, tenant, grant.ApiCodes, grant.OpenAPIScope); err != nil {
			return err
		}
		if err := authorizeAppGrantTx(ctx, tx, tenant, grant.ApiCodes, apiJSONStrings(app.ApiCodes), grant.OpenAPIScope); err != nil {
			return err
		}
		approved := appGrantData(grant)
		approved.PendingApiCodes, approved.PendingReason = data.PendingApiCodes, data.PendingReason
		approved.ReviewRemark, approved.ReviewedBy, approved.ReviewedAt, approved.UpdatedBy = data.ReviewRemark, data.ReviewedBy, data.ReviewedAt, data.UpdatedBy
		if app.Status == AppStatusPending {
			approved.Status = AppStatusActive
		}
		if err := apiAffected(dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: tenant, Id: app.Id}).Data(approved).Update()); err != nil {
			return err
		}
		mailAfterCommit(ctx, email, "openapi.mail_approved_subject", "openapi.mail_approved_content", i18n.Params{"app": app.Name, "remark": remark})
		return nil
	})
}

// checkReviewCodesTx 批准至少一个接口；只能从申请的和已有的接口里选；新加的接口要开发者可申请、已启用、是 Token 模式。
func checkReviewCodesTx(ctx context.Context, tx gdb.TX, tenant string, app entity.OpenApiApp, requested, approved []string) error {
	if len(approved) == 0 {
		return managedAPIInvalid("openapi.review_codes_required")
	}
	current := apiJSONStrings(app.ApiCodes)
	for _, code := range approved {
		if slices.Contains(current, code) {
			continue
		}
		if !slices.Contains(requested, code) {
			return managedAPIInvalid("openapi.review_codes_not_requested")
		}
		registration, err := managedAPIRegistrationTx(ctx, tx, tenant, code, 0)
		if err != nil {
			return err
		}
		if registration.Id == 0 || registration.Status != 1 || registration.AuthMode != "token" || !registration.DeveloperVisible {
			return managedAPIInvalid("openapi.review_api_unavailable")
		}
	}
	return nil
}
