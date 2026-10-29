package runtime

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	notificationinbox "vogo/internal/service/notification/inbox"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/tenancy"
	"vogo/utility"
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
		if err := dbmodel.Public(ctx, dao.TenantPackage).
			Fields(pkgCols.MaxUsers, pkgCols.MaxStorage).
			Where(do.TenantPackage{Id: packageId}).
			Scan(&pkg); err != nil && !dbmodel.IsNoRows(err) {
			return nil, err
		}
	}

	// 查询覆盖值
	type quotaRow struct {
		QuotaKey   string `json:"quotaKey"`
		QuotaValue int64  `json:"quotaValue"`
	}
	var overrides []quotaRow
	quotaCols := dao.TenantQuota.Columns()
	_ = dbmodel.Public(ctx, dao.TenantQuota).
		Fields(quotaCols.QuotaKey, quotaCols.QuotaValue).
		Where(do.TenantQuota{TenantId: tenantId}).
		Scan(&overrides)

	overrideMap := make(map[string]int64)
	for _, o := range overrides {
		overrideMap[o.QuotaKey] = o.QuotaValue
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
	}

	for i, q := range quotas {
		if v, ok := overrideMap[q.Key]; ok {
			quotas[i].OverrideVal = &v
		}
		limit := effectiveQuotaLimit(q.PackageValue, quotas[i].OverrideVal)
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

func QuotaColumn(key string) (string, error) {
	switch key {
	case "max_users":
		return "max_users", nil
	case "max_storage":
		return "max_storage", nil
	default:
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "无效的配额项")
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

	overrideVal, err := dbmodel.Public(ctx, dao.TenantQuota).
		Where(do.TenantQuota{TenantId: tenantId, QuotaKey: key}).
		Value(dao.TenantQuota.Columns().QuotaValue)
	if err != nil {
		return 0, err
	}
	if !overrideVal.IsNil() {
		return overrideVal.Int64(), nil
	}

	column, _ := QuotaColumn(key)
	packageVal, err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf(`SELECT COALESCE(tp.%s, 0)
			FROM public.tenant t
			LEFT JOIN public.tenant_package tp ON tp.id = t.package_id AND tp.deleted_at IS NULL
			WHERE t.id = $1 AND t.deleted_at IS NULL`, column),
		tenantId,
	).Value()
	if err != nil {
		return 0, err
	}
	return packageVal.Int64(), nil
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
		val, err := g.DB().Ctx(ctx).Raw(
			fmt.Sprintf(`SELECT COALESCE(SUM(size), 0) / 1048576 FROM %s WHERE tenant_id = $1 AND deleted_at IS NULL`, table),
			tenantId,
		).Value()
		if err != nil {
			return 0, err
		}
		return val.Int64(), nil
	default:
		return 0, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "无效的配额项")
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
		return gerror.NewCode(gcode.New(consts.CodeQuotaExceeded, "", nil), "租户配额已达上限")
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
		where += " AND id = $1"
		args = append(args, req.TenantId)
	} else if host != "" {
		where += " AND LOWER(domain) = $1"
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
	if err != nil && !dbmodel.IsNoRows(err) {
		return nil, err
	}
	result := row.TenantPublicConfigOutput
	if result.TenantId == "" {
		return nil, inputerror.Invalid("未找到租户公开配置")
	}
	if row.Status != consts.TenantStatusEnabled && result.TenantId != "default" {
		return nil, inputerror.Invalid("租户未启用")
	}
	if err := Service().applyPublicSystemConfig(ctx, &result); err != nil {
		g.Log().Warningf(ctx, "加载租户公开系统配置失败 error=%s", safelog.DiagnosticError(err))
	}
	applyBrand(ctx, &result)
	if result.CopyrightOwner == "" {
		result.CopyrightOwner = result.SystemName
	}
	// 维护状态取生效值：平台租户以外先看平台的全局维护，再看租户自己的维护。
	if maintenance, err := systemconfig.Config().MaintenanceStrict(ctx, result.TenantId); err != nil {
		g.Log().Warningf(ctx, "加载租户维护状态失败 error=%s", safelog.DiagnosticError(err))
	} else {
		result.MaintenanceEnabled, result.MaintenanceMessage = maintenance.Enabled, maintenance.Message
	}
	return &result, nil
}

func (s *sTenantRuntime) applyPublicSystemConfig(ctx context.Context, result *model.TenantPublicConfigOutput) error {
	return tenancy.Service().WithTenantContext(ctx, result.TenantId, func(ctx context.Context, tx gdb.TX) error {
		result.AdminEntryEnabled = systemconfig.Config().RuntimeBoolForTenantTx(ctx, tx, result.TenantId, "site.adminEntryEnabled", true)
		result.DefaultHomePath = systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, result.TenantId, "tenant.defaultHomePath", "/analytics")
		result.RememberAccountEnabled = systemconfig.Config().RuntimeBoolForTenantTx(ctx, tx, result.TenantId, "auth.rememberAccountEnabled", true)
		result.CopyrightOwner = strings.TrimSpace(systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, result.TenantId, systemconfig.FooterCopyrightOwnerKey, ""))
		result.ICP = strings.TrimSpace(systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, result.TenantId, systemconfig.FooterICPKey, ""))
		result.ServicePhone = strings.TrimSpace(systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, result.TenantId, systemconfig.FooterServicePhoneKey, ""))
		result.ServiceEmail = strings.TrimSpace(systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, result.TenantId, systemconfig.FooterServiceEmailKey, ""))
		// 备份恢复等路径可能绕过写入校验，读取时把非法模板回退为默认模板。
		result.Template = systemconfig.NormalizeSiteTemplate(systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, result.TenantId, systemconfig.SiteTemplateKey, systemconfig.DefaultSiteTemplate))
		return nil
	})
}

// applyBrand 写入租户生效的品牌：套餐允许时用租户自己的设置，没设置的项继承平台；读取失败时只保留默认的系统名称。
func applyBrand(ctx context.Context, result *model.TenantPublicConfigOutput) {
	brand, err := systemconfig.Config().BrandForTenant(ctx, result.TenantId)
	if err != nil {
		g.Log().Warningf(ctx, "加载租户品牌失败 error=%s", safelog.DiagnosticError(err))
		systemName, _ := systemconfig.DefinitionFor(systemconfig.BrandSystemNameKey)
		result.SystemName = systemName.Default
		return
	}
	result.SystemName, result.Logo, result.LogoDark, result.Favicon = brand.SystemName, brand.Logo, brand.LogoDark, brand.Favicon
	result.PrimaryColor, result.DefaultAppearance = brand.PrimaryColor, brand.DefaultAppearance
	result.LoginSlogan, result.LoginImage = brand.LoginSlogan, brand.LoginImage
}

func shouldFallbackTenantPublicConfigToDefault(tenantId, host string, err error) bool {
	return tenantId == "" && host != "" && dbmodel.IsNoRows(err)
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
	title := fmt.Sprintf("配额使用已达到 %s%%", level)
	content := fmt.Sprintf("租户 %s 的 %s 配额使用量已达到 %s%%（%d/%d），请及时处理。", tenantId, quotaDisplayName(key), level, usage, limit)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		count, err := dao.AdminNotice.Ctx(ctx).TX(tx).
			Where(do.AdminNotice{TenantId: tenantId, Remark: remark}).
			Count()
		if err != nil || count > 0 {
			return err
		}
		noticeId := utility.GenID()
		result, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: noticeId, TenantId: tenantId, Title: title, Content: content, SourceKind: "system", SourceKey: remark, Type: 2, Status: 1, Sort: 0, Remark: remark, PublishedAt: gtime.Now()}).InsertIgnore()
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

func quotaDisplayName(key string) string {
	switch key {
	case "max_users":
		return "用户数"
	case "max_storage":
		return "存储空间"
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

	// 存储用量（附件大小之和，MB）
	attachmentTable, err := tenancy.Service().QualifiedTable(ctx, tenantId, "sys_attachment")
	if err != nil {
		return nil, err
	}
	storageVal, err := g.DB().Ctx(ctx).Raw(
		fmt.Sprintf(`SELECT COALESCE(SUM(size), 0) / 1048576 FROM %s WHERE tenant_id = $1 AND deleted_at IS NULL`, attachmentTable), tenantId,
	).Value()
	if err != nil {
		return nil, err
	}
	result.StorageUsage = storageVal.Int64()

	return &result, nil
}
