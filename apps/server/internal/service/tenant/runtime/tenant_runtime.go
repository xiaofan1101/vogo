package runtime

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/ratelimit"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	tenantvalidation "vogo/internal/library/tenancy/validation"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationinbox "vogo/internal/service/notification/inbox"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/snowflake"
)

// GetQuotas 获取租户配额信息（含套餐默认值、覆盖值、当前用量）
func (s *sTenantRuntime) GetQuotas(ctx context.Context, tenantId, packageId string) ([]model.TenantQuotaInfo, error) {
	// 查询套餐默认值
	var pkg struct {
		MaxUsers   int64 `json:"maxUsers"`
		MaxStorage int64 `json:"maxStorage"`
	}
	if packageId != "" {
		pkgCols := dao.TenantPackage.Columns()
		if err := pgmodel.Public(ctx, dao.TenantPackage).
			Fields(pkgCols.MaxUsers, pkgCols.MaxStorage).
			Where(do.TenantPackage{Id: packageId}).
			Scan(&pkg); err != nil && !pgmodel.IsNoRows(err) {
			return nil, err
		}
	}

	overrideMap, err := LoadQuotaOverrides(ctx, pgmodel.Public(ctx, dao.Tenant), tenantId)
	if err != nil {
		return nil, err
	}

	// 查询当前用量
	stats, _ := s.Stats(ctx, tenantId)
	var userCount, storageUsage int64
	if stats != nil {
		userCount = stats.UserCount
		storageUsage = stats.StorageUsage
	}

	quotas := []model.TenantQuotaInfo{
		{Key: "max_users", PackageValue: pkg.MaxUsers, CurrentUsage: userCount},
		{Key: "max_storage", PackageValue: pkg.MaxStorage, CurrentUsage: storageUsage},
		// 后台限流倍率不来自套餐，默认值固定；它是倍率而不是用量上限，没有当前用量和阈值提醒。
		{Key: RateLimitScaleQuotaKey, PackageValue: ratelimit.DefaultTenantScale},
	}

	for i, q := range quotas {
		if v, ok := overrideMap[q.Key]; ok {
			quotas[i].OverrideVal = &v
		}
		limit := effectiveQuotaLimit(q.PackageValue, quotas[i].OverrideVal)
		if q.Key == RateLimitScaleQuotaKey {
			limit = int64(ratelimit.NormalizeTenantScale(limit))
		}
		quotas[i].Limit = limit
		quotas[i].Percent = quotaUsagePercent(limit, q.CurrentUsage)
		quotas[i].WarnLevel = quotaUsageLevel(limit, q.CurrentUsage)
	}

	return quotas, nil
}

func effectiveQuotaLimit(packageValue int64, overrideVal *int64) int64 {
	if overrideVal != nil {
		return *overrideVal
	}
	return packageValue
}

func quotaExceeded(limit, currentUsage, delta int64) bool {
	return limit > 0 && currentUsage+delta > limit
}

func quotaUsagePercent(limit, usage int64) int {
	if limit <= 0 {
		return 0
	}
	percent := int((usage * 100) / limit)
	if percent > 100 {
		return 100
	}
	return percent
}

func quotaUsageLevel(limit, usage int64) string {
	percent := quotaUsagePercent(limit, usage)
	switch {
	case percent >= 100:
		return "100"
	case percent >= 90:
		return "90"
	case percent >= 80:
		return "80"
	default:
		return ""
	}
}

// ValidateQuotaKey 校验配额项：只接受用户数、存储和后台限流倍率。清除覆盖值时只需要这一项校验。
func ValidateQuotaKey(key string) error {
	switch key {
	case "max_users", "max_storage", RateLimitScaleQuotaKey:
		return nil
	default:
		return inputerror.Invalid("tenant.quota_key_invalid")
	}
}

// ValidateQuotaValue 校验租户配额覆盖值：用户数和存储为非负数（0 表示不限），后台限流倍率在
// [ratelimit.MinTenantScale, ratelimit.MaxTenantScale] 内。保存配额和从回收站恢复配额都要校验。
func ValidateQuotaValue(key string, value int64) error {
	if err := ValidateQuotaKey(key); err != nil {
		return err
	}
	if key == RateLimitScaleQuotaKey {
		if value < ratelimit.MinTenantScale || value > ratelimit.MaxTenantScale {
			return inputerror.Invalid("tenant.rate_limit_scale_out_of_range",
				i18n.Params{"min": ratelimit.MinTenantScale, "max": ratelimit.MaxTenantScale})
		}
		return nil
	}
	if value < 0 {
		return inputerror.Invalid("tenant.quota_negative")
	}
	return nil
}

// quotaOverrideColumns 是配额项在 tenant 表上的覆盖值列；列为空表示没有覆盖，用套餐的值或默认倍率。
var quotaOverrideColumns = map[string]string{
	"max_users":            "quota_max_users",
	"max_storage":          "quota_max_storage",
	RateLimitScaleQuotaKey: "quota_rate_limit_scale",
}

// QuotaOverrideData 返回把一个配额项的覆盖值写进 tenant 表的数据；value 为空表示清除覆盖。
func QuotaOverrideData(key string, value *int64) (do.Tenant, error) {
	var stored any = gdb.Raw("NULL")
	if value != nil {
		stored = *value
	}
	switch key {
	case "max_users":
		return do.Tenant{QuotaMaxUsers: stored}, nil
	case "max_storage":
		return do.Tenant{QuotaMaxStorage: stored}, nil
	case RateLimitScaleQuotaKey:
		return do.Tenant{QuotaRateLimitScale: stored}, nil
	}
	return do.Tenant{}, inputerror.Invalid("tenant.quota_key_invalid")
}

// LoadQuotaOverrides 读租户的配额覆盖值，只返回设置了覆盖的配额项。tenants 是 tenant 表的查询（可带事务和行锁）。
func LoadQuotaOverrides(ctx context.Context, tenants *gdb.Model, tenantId string) (map[string]int64, error) {
	row, err := tenants.Where(do.Tenant{Id: tenantId}).Fields("quota_max_users, quota_max_storage, quota_rate_limit_scale").One()
	if err != nil {
		return nil, err
	}
	overrides := map[string]int64{}
	for key, column := range quotaOverrideColumns {
		if value, ok := row[column]; ok && !value.IsNil() {
			overrides[key] = value.Int64()
		}
	}
	return overrides, nil
}

// QuotaColumn 返回配额项在套餐表里对应的默认值列；只有来自套餐的配额项（用户数、存储）有对应的列。
func QuotaColumn(key string) (string, error) {
	switch key {
	case "max_users":
		return "max_users", nil
	case "max_storage":
		return "max_storage", nil
	default:
		return "", inputerror.New(consts.CodeParamInvalid, "tenant.quota_item_invalid")
	}
}

func normalizeTenantHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if idx := strings.Index(host, ":"); idx >= 0 {
		host = host[:idx]
	}
	return host
}

// QuotaLimit 返回租户配额上限（租户覆盖值优先，否则取套餐值），0 表示不限。
func (s *sTenantRuntime) QuotaLimit(ctx context.Context, tenantId, key string) (int64, error) {
	return s.getEffectiveQuotaLimit(ctx, tenantId, key)
}

func (s *sTenantRuntime) getEffectiveQuotaLimit(ctx context.Context, tenantId, key string) (int64, error) {
	if _, err := QuotaColumn(key); err != nil {
		return 0, err
	}

	overrides, err := LoadQuotaOverrides(ctx, pgmodel.Public(ctx, dao.Tenant), tenantId)
	if err != nil {
		return 0, err
	}
	if value, ok := overrides[key]; ok {
		return value, nil
	}

	// 平台租户没有套餐，用户数和存储不限（覆盖值仍然生效）。
	if tenantvalidation.IsPlatformTenant(tenantId) {
		return 0, nil
	}
	column, _ := QuotaColumn(key)
	var row struct {
		HasPackage bool  `json:"has_package"`
		Limit      int64 `json:"quota_limit"`
	}
	if err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf(`SELECT tp.id IS NOT NULL AS has_package, COALESCE(tp.%s, 0) AS quota_limit
			FROM public.tenant t
			LEFT JOIN public.tenant_package tp ON tp.id = t.package_id AND tp.deleted_at IS NULL
			WHERE t.id = $1 AND t.deleted_at IS NULL`, column),
		tenantId,
	).Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return 0, err
	}
	// 套餐缺失时 0 不能当作“不限”：按拒绝处理，等平台为租户重新指定套餐。
	if !row.HasPackage {
		return 0, inputerror.New(consts.CodeQuotaExceeded, "tenant.package_missing_contact_admin")
	}
	return row.Limit, nil
}

func (s *sTenantRuntime) getQuotaUsage(ctx context.Context, tenantId, key string) (int64, error) {
	switch key {
	case "max_users":
		table, err := tenancy.Service().QualifiedTable(ctx, tenantId, "admin_user")
		if err != nil {
			return 0, err
		}
		val, err := g.DB().Ctx(ctx).Raw(
			fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE tenant_id = $1 AND deleted_at IS NULL`, table),
			tenantId,
		).Value()
		if err != nil {
			return 0, err
		}
		return val.Int64(), nil
	case "max_storage":
		table, err := tenancy.Service().QualifiedTable(ctx, tenantId, "sys_attachment")
		if err != nil {
			return 0, err
		}
		// 回收站里的文件仍占用存储，一起计入；永久删除后才释放。
		val, err := g.DB().Ctx(ctx).Raw(
			fmt.Sprintf(`SELECT COALESCE(SUM(size), 0) / 1048576 FROM %s WHERE tenant_id = $1`, table),
			tenantId,
		).Value()
		if err != nil {
			return 0, err
		}
		return val.Int64(), nil
	default:
		return 0, inputerror.New(consts.CodeParamInvalid, "tenant.quota_item_invalid")
	}
}

// EnsureQuotaAvailable 校验租户配额，delta 使用配额单位：用户/应用为数量，存储为 MB。
func (s *sTenantRuntime) EnsureQuotaAvailable(ctx context.Context, tenantId, key string, delta int64) error {
	if delta <= 0 {
		return nil
	}

	limit, err := Service().getEffectiveQuotaLimit(ctx, tenantId, key)
	if err != nil {
		return err
	}
	usage, err := Service().getQuotaUsage(ctx, tenantId, key)
	if err != nil {
		return err
	}
	if quotaExceeded(limit, usage, delta) {
		return inputerror.New(consts.CodeQuotaExceeded, "tenant.quota_exceeded")
	}
	return nil
}

// PublicConfig 获取登录页可公开读取的租户品牌配置。
func (s *sTenantRuntime) PublicConfig(ctx context.Context, req *model.TenantPublicConfigInput) (*model.TenantPublicConfigOutput, error) {
	host := normalizeTenantHost(req.Host)
	if host == "" {
		host = normalizeTenantHost(bizctx.Host(ctx))
	}

	where := "deleted_at IS NULL"
	args := []interface{}{}
	if req.TenantId != "" {
		where += " AND id = ?"
		args = append(args, req.TenantId)
	} else if host != "" {
		where += " AND " + consts.TenantDomainCondition
		args = append(args, host)
	} else {
		where += " AND id = 'default'"
	}

	var row struct {
		model.TenantPublicConfigOutput
		Status int `json:"status"`
	}
	err := g.DB().Ctx(ctx).Raw(buildTenantPublicConfigQuery(where), args...).Scan(&row)
	if shouldFallbackTenantPublicConfigToDefault(req.TenantId, host, err) {
		where = "deleted_at IS NULL AND id = 'default'"
		args = nil
		err = g.DB().Ctx(ctx).Raw(buildTenantPublicConfigQuery(where), args...).Scan(&row)
	}
	if err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	result := row.TenantPublicConfigOutput
	if result.TenantId == "" {
		return nil, inputerror.Invalid("tenant.public_config_not_found")
	}
	// 过期和宽限期的租户仍可只读登录，登录页要能识别；只拒绝停用的租户。
	if row.Status == consts.TenantStatusDisabled && result.TenantId != consts.DefaultTenantId {
		return nil, inputerror.Invalid("tenant.disabled")
	}
	if err := Service().applyPublicSystemConfig(ctx, &result); err != nil {
		g.Log().Warningf(ctx, "加载租户公开系统配置失败 error=%s", safelog.DiagnosticError(err))
	}
	applyPublicProfile(ctx, &result)
	// 维护状态取生效值：平台租户以外先看平台的全局维护，再看租户自己的维护。
	if maintenance, err := systemconfig.Config().MaintenanceStrict(ctx, result.TenantId); err != nil {
		g.Log().Warningf(ctx, "加载租户维护状态失败 error=%s", safelog.DiagnosticError(err))
	} else {
		// 管理员填写的维护提示原样返回，没有填写时按请求语言返回默认提示。
		result.MaintenanceEnabled, result.MaintenanceMessage = maintenance.Enabled, maintenance.DisplayMessage(ctx)
	}
	return &result, nil
}

func (s *sTenantRuntime) applyPublicSystemConfig(ctx context.Context, result *model.TenantPublicConfigOutput) error {
	return tenancy.Service().WithTenantContext(ctx, result.TenantId, func(ctx context.Context, tx gdb.TX) error {
		result.AdminEntryEnabled = systemconfig.Config().RuntimeBoolForTenantTx(ctx, tx, result.TenantId, "site.adminEntryEnabled", true)
		result.DefaultHomePath = systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, result.TenantId, "tenant.defaultHomePath", "/analytics")
		result.RememberAccountEnabled = systemconfig.Config().RuntimeBoolForTenantTx(ctx, tx, result.TenantId, "auth.rememberAccountEnabled", true)
		result.LoginCaptchaRequired = systemconfig.AdminLoginCaptchaModeTx(ctx, tx, result.TenantId) == systemconfig.LoginCaptchaAlways
		// 备份恢复等路径可能绕过写入校验，读取时把非法模板回退为默认模板。
		result.Template = systemconfig.NormalizeSiteTemplate(systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, result.TenantId, systemconfig.SiteTemplateKey, systemconfig.DefaultSiteTemplate))
		return nil
	})
}

// applyPublicProfile 写入租户生效的品牌与页脚信息。备案号跟着域名走：没有绑定自有域名的租户在平台域名下访问，
// 未填写时使用平台的备案号。版权所有方为空时使用系统名称；读取失败时只保留默认的系统名称。
func applyPublicProfile(ctx context.Context, result *model.TenantPublicConfigOutput) {
	profile, err := systemconfig.Config().PublicProfileForTenant(ctx, result.TenantId)
	if err != nil {
		g.Log().Warningf(ctx, "加载租户品牌与页脚失败 error=%s", safelog.DiagnosticError(err))
		systemName, _ := systemconfig.DefinitionFor(systemconfig.BrandSystemNameKey)
		profile.Brand.SystemName = systemName.Default
	}
	brand, footer := profile.Brand, profile.Footer
	result.SystemName, result.Logo, result.LogoDark, result.Favicon = brand.SystemName, brand.Logo, brand.LogoDark, brand.Favicon
	result.PrimaryColor, result.DefaultAppearance = brand.PrimaryColor, brand.DefaultAppearance
	result.LoginSlogan, result.LoginImage = brand.LoginSlogan, brand.LoginImage
	result.CopyrightOwner, result.ICP = footer.CopyrightOwner, footer.ICP
	result.ServicePhone, result.ServiceEmail = footer.ServicePhone, footer.ServiceEmail
	if result.ICP == "" && strings.TrimSpace(result.Domain) == "" {
		result.ICP = profile.PlatformICP
	}
	if result.CopyrightOwner == "" {
		result.CopyrightOwner = result.SystemName
	}
}

func shouldFallbackTenantPublicConfigToDefault(tenantId, host string, err error) bool {
	return tenantId == "" && host != "" && pgmodel.IsNoRows(err)
}

func buildTenantPublicConfigQuery(where string) string {
	return fmt.Sprintf(`
		SELECT t.id AS tenant_id, t.name, t.domain, t.status
		  FROM public.tenant t
		 WHERE %s
	`, where)
}

// NotifyQuotaThreshold 在租户达到 80/90/100 配额阈值时生成一次通知。
func (s *sTenantRuntime) NotifyQuotaThreshold(ctx context.Context, tenantId, key string) error {
	limit, err := Service().getEffectiveQuotaLimit(ctx, tenantId, key)
	if err != nil {
		return err
	}
	usage, err := Service().getQuotaUsage(ctx, tenantId, key)
	if err != nil {
		return err
	}
	level := quotaUsageLevel(limit, usage)
	if level == "" {
		return nil
	}

	remark := fmt.Sprintf("quota:%s:%s", key, level)
	params := quotaNoticeParams(tenantId, key, level, usage, limit)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		count, err := dao.AdminNotice.Ctx(ctx).TX(tx).
			Where(do.AdminNotice{TenantId: tenantId, Remark: remark}).
			Count()
		if err != nil || count > 0 {
			return err
		}
		noticeId := snowflake.GenID()
		// 系统站内信（source_kind=system）：标题和正文存编码，参数存 text_params，收件箱按查看人的语言渲染。
		result, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: noticeId, TenantId: tenantId, Title: quotaNoticeTitleKey, Content: quotaNoticeContentKey, TextParams: i18n.ParamsJSON(params), SourceKind: "system", SourceKey: remark, Type: 2, Status: 1, Sort: 0, Remark: remark, PublishedAt: gtime.Now()}).InsertIgnore()
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil || affected == 0 {
			return err
		}
		_, err = notificationinbox.SyncNoticeRecipients(ctx, tx, tenantId, noticeId, "all", nil)
		return err
	})
}

// 配额提醒站内信的标题和正文编码。
const (
	quotaNoticeTitleKey   = "tenant.inbox_quota_title"
	quotaNoticeContentKey = "tenant.inbox_quota_content"
)

// quotaNoticeParams 是配额提醒标题和正文共用的参数：配额名称是待翻译的编码，用量和上限原样代入。
func quotaNoticeParams(tenantId, key, level string, usage, limit int64) i18n.Params {
	return i18n.Params{"tenant": tenantId, "quota": quotaDisplayName(key), "level": level, "usage": usage, "limit": limit}
}

// quotaDisplayName 返回配额名称：登记过的配额是待翻译的编码，其余原样显示配额键。
func quotaDisplayName(key string) any {
	switch key {
	case "max_users":
		return i18n.M("tenant.quota_name_users")
	case "max_storage":
		return i18n.M("tenant.quota_name_storage")
	default:
		return key
	}
}

type sTenantRuntime struct{}

func Service() *sTenantRuntime { return &sTenantRuntime{} }

// Stats 获取租户统计
func (s *sTenantRuntime) Stats(ctx context.Context, tenantId string) (*model.TenantStatsOutput, error) {
	var result model.TenantStatsOutput

	// 用户数
	userTable, err := tenancy.Service().QualifiedTable(ctx, tenantId, "admin_user")
	if err != nil {
		return nil, err
	}
	userCount, err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE tenant_id = $1 AND deleted_at IS NULL`, userTable), tenantId,
	).Value()
	if err != nil {
		return nil, err
	}
	result.UserCount = userCount.Int64()

	// 存储用量（附件大小之和，MB，含回收站）
	attachmentTable, err := tenancy.Service().QualifiedTable(ctx, tenantId, "sys_attachment")
	if err != nil {
		return nil, err
	}
	storageVal, err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf(`SELECT COALESCE(SUM(size), 0) / 1048576 FROM %s WHERE tenant_id = $1`, attachmentTable), tenantId,
	).Value()
	if err != nil {
		return nil, err
	}
	result.StorageUsage = storageVal.Int64()

	return &result, nil
}
