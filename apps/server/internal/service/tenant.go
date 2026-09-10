package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"vogo/internal/fieldpolicy"

	"golang.org/x/crypto/bcrypt"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/grand"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/safelog"
	"vogo/internal/service/audituser"
	"vogo/utility"
)

type sTenant struct{}

var tenantService = &sTenant{}

var tenantIdPattern = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

func tenantParamError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

type tenantMenuSeedRow struct {
	Id         int64  `json:"id"`
	Pid        int64  `json:"pid"`
	Level      int    `json:"level"`
	TreePath   string `json:"tree_path"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Path       string `json:"path"`
	Component  string `json:"component"`
	Icon       string `json:"icon"`
	Type       int    `json:"type"`
	AuthCode   string `json:"auth_code"`
	Redirect   string `json:"redirect"`
	HideInMenu bool   `json:"hide_in_menu"`
	AffixTab   bool   `json:"affix_tab"`
	Status     int    `json:"status"`
	Sort       int    `json:"sort"`
	Remark     string `json:"remark"`
}

func Tenant() *sTenant {
	return tenantService
}

// List 获取租户分页列表
func (s *sTenant) List(ctx context.Context, req *model.TenantListInput) (*model.TenantListOutput, error) {
	buildModel := func() *gdb.Model {
		query := dbmodel.Public(ctx, dao.Tenant).As("t").
			LeftJoin("public."+dao.TenantPackage.Table()+" tp", "tp.id=t.package_id AND tp.deleted_at IS NULL")
		if req.Name != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "t.name ILIKE ?"), "%"+req.Name+"%")
		}
		if req.Id != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "t.id ILIKE ?"), "%"+req.Id+"%")
		}
		if req.PackageId != "" {
			query = query.Where("t.package_id", req.PackageId)
		}
		if req.Status > 0 {
			query = query.Where("t.status", req.Status)
		}
		if req.SchemaMode != "" {
			query = query.Where("t.schema_mode", req.SchemaMode)
		}
		if req.ContactName != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "t.contact_name ILIKE ?"), "%"+req.ContactName+"%")
		}
		return query
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	var result []model.TenantItem
	if err = buildModel().
		Fields(`t.id,t.name,COALESCE(t.system_name,'') AS system_name,t.package_id,
			COALESCE(tp.name,'') AS package_name,t.schema_mode,t.contact_name,t.contact_phone,
			t.domain,t.expire_at,t.status,t.sort,t.created_by,t.updated_by,t.created_at,t.updated_at`).
		Order("t.sort ASC,t.created_at DESC").
		Page(req.Page, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.TenantItem{}
	}
	if err := audituser.Fill(ctx, consts.DefaultTenantId, result, func(item *model.TenantItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return &model.TenantListOutput{Items: result, Total: total}, nil
}

// Detail 获取租户详情
func (s *sTenant) Detail(ctx context.Context, id string) (*model.TenantDetailOutput, error) {
	var result model.TenantDetailOutput
	err := dbmodel.Public(ctx, dao.Tenant).As("t").
		LeftJoin("public."+dao.TenantPackage.Table()+" tp", "tp.id=t.package_id AND tp.deleted_at IS NULL").
		Fields(`t.id,t.name,t.package_id,COALESCE(tp.name,'') AS package_name,t.schema_mode,t.schema_name,
			t.contact_name,t.contact_phone,t.contact_email,t.domain,t.logo,t.theme,t.expire_at,
			t.grace_days,t.status,t.sort,t.remark,t.created_at,COALESCE(t.system_name,'') AS system_name`).
		Where("t.id", id).
		Scan(&result)
	if err != nil && !isNoRowsError(err) {
		return nil, err
	}
	if result.Id == "" {
		return nil, tenantParamError("租户不存在")
	}

	// 查询配额信息
	result.Quotas, err = s.getQuotas(ctx, id, result.PackageId)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

// getQuotas 获取租户配额信息（含套餐默认值、覆盖值、当前用量）
func (s *sTenant) getQuotas(ctx context.Context, tenantId, packageId string) ([]model.TenantQuotaInfo, error) {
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
			Scan(&pkg); err != nil && !isNoRowsError(err) {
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

func quotaColumn(key string) (string, error) {
	switch key {
	case "max_users":
		return "max_users", nil
	case "max_storage":
		return "max_storage", nil
	default:
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "无效的配额项")
	}
}

func parseTenantTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	formats := []string{
		time.RFC3339,
		"2006-01-02 15:04:05-07",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, format := range formats {
		if parsed, err := time.Parse(format, value); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("无效的时间格式: %s", value)
}

func parseTenantGTime(value string) (*gtime.Time, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parsed, err := parseTenantTime(value)
	if err != nil {
		return nil, err
	}
	return gtime.New(parsed), nil
}

func formatTenantGTime(value *gtime.Time) string {
	if value == nil {
		return ""
	}
	return value.Time.UTC().Format(time.RFC3339)
}

func calculateRenewExpireAt(currentExpireAt string, months int, now time.Time) (time.Time, error) {
	if months <= 0 {
		return time.Time{}, tenantParamError("续费月数必须大于0")
	}
	base := now
	current, err := parseTenantTime(currentExpireAt)
	if err != nil {
		return time.Time{}, err
	}
	if !current.IsZero() && current.After(now) {
		base = current
	}
	return base.AddDate(0, months, 0), nil
}

func tenantArchivePurgeAfter(now time.Time) time.Time {
	return now.AddDate(0, 0, 30)
}

func normalizeTenantHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if idx := strings.Index(host, ":"); idx >= 0 {
		host = host[:idx]
	}
	return host
}

func (s *sTenant) getEffectiveQuotaLimit(ctx context.Context, tenantId, key string) (int64, error) {
	if _, err := quotaColumn(key); err != nil {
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

	column, _ := quotaColumn(key)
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

func (s *sTenant) getQuotaUsage(ctx context.Context, tenantId, key string) (int64, error) {
	switch key {
	case "max_users":
		table, err := s.QualifiedTable(ctx, tenantId, "admin_user")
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
		table, err := s.QualifiedTable(ctx, tenantId, "sys_attachment")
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
func (s *sTenant) EnsureQuotaAvailable(ctx context.Context, tenantId, key string, delta int64) error {
	if delta <= 0 {
		return nil
	}

	limit, err := s.getEffectiveQuotaLimit(ctx, tenantId, key)
	if err != nil {
		return err
	}
	usage, err := s.getQuotaUsage(ctx, tenantId, key)
	if err != nil {
		return err
	}
	if quotaExceeded(limit, usage, delta) {
		return gerror.NewCode(gcode.New(consts.CodeQuotaExceeded, "", nil), "租户配额已达上限")
	}
	return nil
}

// PublicConfig 获取登录页可公开读取的租户品牌配置。
func (s *sTenant) PublicConfig(ctx context.Context, req *model.TenantPublicConfigInput) (*model.TenantPublicConfigOutput, error) {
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
	if err != nil && !isNoRowsError(err) {
		return nil, err
	}
	result := row.TenantPublicConfigOutput
	if result.TenantId == "" {
		return nil, tenantParamError("未找到租户公开配置")
	}
	if row.Status != consts.TenantStatusEnabled && result.TenantId != "default" {
		return nil, tenantParamError("租户未启用")
	}
	if result.Theme == nil {
		result.Theme = map[string]interface{}{}
	}
	if err := s.applyPublicSystemConfig(ctx, &result); err != nil {
		g.Log().Warningf(ctx, "加载租户公开系统配置失败 error=%s", safelog.DiagnosticError(err))
	}
	return &result, nil
}

func (s *sTenant) applyPublicSystemConfig(ctx context.Context, result *model.TenantPublicConfigOutput) error {
	return s.WithTenantContext(ctx, result.TenantId, func(ctx context.Context, tx gdb.TX) error {
		siteName := strings.TrimSpace(Config().RuntimeStringForTenantTx(ctx, tx, result.TenantId, "site.name", result.SystemName))
		if siteName != "" {
			result.SystemName = siteName
		}
		result.AdminEntryEnabled = Config().RuntimeBoolForTenantTx(ctx, tx, result.TenantId, "site.adminEntryEnabled", true)
		result.DefaultHomePath = Config().RuntimeStringForTenantTx(ctx, tx, result.TenantId, "tenant.defaultHomePath", "/analytics")
		result.RememberAccountEnabled = Config().RuntimeBoolForTenantTx(ctx, tx, result.TenantId, "auth.rememberAccountEnabled", true)
		result.MaintenanceEnabled = Config().RuntimeBoolForTenantTx(ctx, tx, result.TenantId, "system.maintenance.enabled", false)
		result.MaintenanceMessage = Config().RuntimeStringForTenantTx(ctx, tx, result.TenantId, "system.maintenance.message", "系统维护中，请稍后再试")
		return nil
	})
}

func shouldFallbackTenantPublicConfigToDefault(tenantId, host string, err error) bool {
	return tenantId == "" && host != "" && isNoRowsError(err)
}

func isNoRowsError(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

func buildTenantPublicConfigQuery(where string) string {
	return fmt.Sprintf(`
		SELECT t.id AS tenant_id, t.name, COALESCE(NULLIF(to_jsonb(t)->>'system_name', ''), t.name) AS system_name,
		       t.domain, t.logo, t.theme, t.status
		  FROM public.tenant t
		 WHERE %s
	`, where)
}

// NotifyQuotaThreshold 在租户达到 80/90/100 配额阈值时生成一次通知。
func (s *sTenant) NotifyQuotaThreshold(ctx context.Context, tenantId, key string) error {
	limit, err := s.getEffectiveQuotaLimit(ctx, tenantId, key)
	if err != nil {
		return err
	}
	usage, err := s.getQuotaUsage(ctx, tenantId, key)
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
	return s.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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
		_, err = syncNoticeRecipients(ctx, tx, tenantId, noticeId, "all", nil)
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

// Edit 创建或更新租户
func (s *sTenant) Edit(ctx context.Context, req *model.TenantEditInput) (*model.TenantEditOutput, error) {
	userId := bizctx.UserID(ctx)
	expireAt, err := parseTenantGTime(req.ExpireAt)
	if err != nil {
		return nil, gerror.WrapCode(gcode.New(consts.CodeParamInvalid, "", nil), err, "租户到期时间格式无效")
	}

	// 判断是创建还是更新：查询数据库看 Id 是否已存在
	isUpdate := false
	if req.Id != "" {
		existCount, _ := dbmodel.Public(ctx, dao.Tenant).Where(do.Tenant{Id: req.Id}).Count()
		isUpdate = existCount > 0
	}

	if isUpdate {
		// 更新（不允许修改 schema_mode）
		_, err := dbmodel.Public(ctx, dao.Tenant).
			Where(do.Tenant{Id: req.Id}).
			Data(do.Tenant{
				Name: req.Name, PackageId: req.PackageId, ContactName: req.ContactName,
				ContactPhone: req.ContactPhone, ContactEmail: req.ContactEmail, Domain: req.Domain,
				Logo: req.Logo, Theme: gjson.New(req.Theme), ExpireAt: expireAt, GraceDays: req.GraceDays,
				Status: req.Status, Sort: req.Sort, Remark: req.Remark, SystemName: req.SystemName,
				UpdatedBy: userId,
			}).Update()
		if err != nil {
			return nil, err
		}
		_ = Audit().RecordPlatform(ctx, "tenant", "edit", req.Id, nil, req)
		return &model.TenantEditOutput{}, nil
	}

	// 创建新租户
	tenantId := req.Id
	if tenantId == "" {
		tenantId = fmt.Sprintf("t_%s", strings.ToLower(grand.S(8)))
	}
	if err := validateTenantId(tenantId); err != nil {
		return nil, err
	}
	req.SchemaMode = normalizeTenantSchemaMode(req.SchemaMode)
	if _, err := resolveTenantDataSchema(req.SchemaMode, "tenant_"+tenantId); err != nil && req.SchemaMode != "shared" {
		return nil, err
	}

	schemaName := "shared"
	if req.SchemaMode == "isolated" {
		schemaName = fmt.Sprintf("tenant_%s", tenantId)
	}

	packageMenuIds, err := s.getPackageMenuIds(ctx, req.PackageId)
	if err != nil {
		return nil, err
	}
	defaultMenus, err := s.getDefaultMenuSeedRows(ctx)
	if err != nil {
		return nil, err
	}

	adminPassword := grand.S(12)
	hashedPwdBytes, _ := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	hashedPwd := string(hashedPwdBytes)
	adminId := utility.GenID()
	forcePasswordChange := Config().RuntimeBool(ctx, "security.password.forceChangeOnReset", true)

	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		_, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Data(do.Tenant{
			Id: tenantId, Name: req.Name, SchemaMode: req.SchemaMode, SchemaName: schemaName,
			PackageId: req.PackageId, ContactName: req.ContactName, ContactPhone: req.ContactPhone,
			ContactEmail: req.ContactEmail, Domain: req.Domain, Logo: req.Logo, Theme: gjson.New(req.Theme),
			ExpireAt: expireAt, GraceDays: req.GraceDays, Status: req.Status, Sort: req.Sort,
			Remark: req.Remark, SystemName: req.SystemName, CreatedBy: userId,
		}).Insert()
		if err != nil {
			return err
		}

		if req.SchemaMode == "isolated" {
			if err := s.initIsolatedSchemaTx(ctx, tx, schemaName); err != nil {
				return fmt.Errorf("创建租户 schema 失败: %v", err)
			}
			if err := TenantMigration().RecordInitialVersionTx(ctx, tx, tenantId, schemaName); err != nil {
				return fmt.Errorf("记录租户 schema 版本失败: %v", err)
			}
		}

		if err = setTenantScopeTx(ctx, tx, tenantId, schemaName); err != nil {
			return err
		}
		if err = s.initTenantAgentRuntime(ctx, tx, tenantId, userId); err != nil {
			return err
		}

		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{
			Id: adminId, TenantId: tenantId, Username: "admin", Password: hashedPwd,
			RealName: req.ContactName, Status: 1, MustChangePassword: forcePasswordChange, CreatedBy: userId,
		}).Insert(); err != nil {
			return fmt.Errorf("创建租户管理员失败: %v", err)
		}

		if err := createLocalEmployeeTx(ctx, tx, tenantId, adminId); err != nil {
			return err
		}
		return s.initTenantAccess(ctx, tx, tenantId, packageMenuIds, defaultMenus, adminId, userId)
	})
	if err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "tenant", "create", tenantId, nil, req)

	return &model.TenantEditOutput{Id: tenantId, AdminPassword: adminPassword}, nil
}

func (s *sTenant) initTenantAgentRuntime(
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	userId int64,
) error {
	environmentId := utility.GenID()
	if _, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{
		Id: environmentId, TenantId: tenantId, Code: "default", Name: "Default Runtime",
		Description: "Default Agent runtime environment", IsDefault: true, Status: "enabled",
		CreatedBy: userId, UpdatedBy: userId,
	}).Insert(); err != nil {
		return fmt.Errorf("创建默认 Agent 运行环境失败: %w", err)
	}
	if _, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Data(do.AgentConfiguration{
		Id: utility.GenID(), TenantId: tenantId, RuntimeEnvironmentId: environmentId,
		AgentType: "task", RouteStrategy: "round_robin", BlockStrategy: "serial",
		MaxConcurrency: 100, TrustedExecution: false,
		Settings: gjson.New(map[string]any{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}),
		Revision: 1, Status: "enabled", CreatedBy: userId, UpdatedBy: userId,
	}).Insert(); err != nil {
		return fmt.Errorf("创建默认 Task Agent 配置失败: %w", err)
	}
	return nil
}

func (s *sTenant) initIsolatedSchemaTx(ctx context.Context, tx gdb.TX, schemaName string) error {
	if _, err := tx.ExecContext(ctx, "SELECT public.vogo_provision_tenant_schema($1)", schemaName); err != nil {
		return fmt.Errorf("受控创建租户 schema 失败: %w", err)
	}
	for _, table := range tenantJobCenterTables {
		if err := verifyTenantTableRLSTx(ctx, tx, schemaName, table); err != nil {
			return fmt.Errorf("校验任务表 %s 的租户隔离策略失败: %w", table, err)
		}
	}
	return nil
}

func validateTenantId(tenantId string) error {
	if !tenantIdPattern.MatchString(tenantId) {
		return tenantParamError("租户ID只能包含小写字母、数字和下划线，长度 1-32 位")
	}
	return nil
}

func (s *sTenant) getPackageMenuIds(ctx context.Context, packageId string) ([]int64, error) {
	if packageId == "" {
		return []int64{}, nil
	}
	val, err := dbmodel.Public(ctx, dao.TenantPackage).
		Where(do.TenantPackage{Id: packageId}).
		Value(dao.TenantPackage.Columns().MenuIds)
	if err != nil {
		return nil, err
	}
	if val.IsNil() || strings.TrimSpace(val.String()) == "" {
		return []int64{}, nil
	}
	var ids []int64
	if err := json.Unmarshal([]byte(val.String()), &ids); err != nil {
		return nil, fmt.Errorf("解析套餐菜单权限失败: %w", err)
	}
	return ids, nil
}

func (s *sTenant) getDefaultMenuSeedRows(ctx context.Context) ([]tenantMenuSeedRow, error) {
	var rows []tenantMenuSeedRow
	columns := dao.AdminMenu.Columns()
	err := dbmodel.Shared(ctx, dao.AdminMenu).
		Fields(columns.Id, columns.Pid, columns.Level, columns.TreePath, columns.Name, columns.Title,
			columns.Path, columns.Component, columns.Icon, columns.Type, columns.AuthCode, columns.Redirect,
			columns.HideInMenu, columns.AffixTab, columns.Status, columns.Sort, columns.Remark).
		Where(do.AdminMenu{TenantId: consts.DefaultTenantId}).
		Order(columns.Level + " ASC," + columns.Sort + " ASC," + columns.Id + " ASC").
		Scan(&rows)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []tenantMenuSeedRow{}
	}
	return rows, nil
}

func buildTenantSeedMenuAllowSet(rows []tenantMenuSeedRow, packageMenuIds []int64) map[int64]bool {
	allowed := make(map[int64]bool)
	if len(packageMenuIds) == 0 {
		return allowed
	}

	rowById := make(map[int64]tenantMenuSeedRow, len(rows))
	for _, row := range rows {
		rowById[row.Id] = row
	}

	for _, menuId := range packageMenuIds {
		for menuId != 0 {
			if allowed[menuId] {
				break
			}
			row, ok := rowById[menuId]
			if !ok {
				break
			}
			allowed[menuId] = true
			menuId = row.Pid
		}
	}
	// The feature is available only for business resources already included in
	// the package. Availability does not grant it to the tenant administrator.
	for _, row := range rows {
		if !isDeletedDataPermission(row.AuthCode) {
			continue
		}
		resource, _, _ := strings.Cut(row.AuthCode, ":deleted:")
		for _, ordinary := range rows {
			if ordinary.AuthCode == deletedDataSeedCode(resource) && allowed[ordinary.Id] {
				allowed[row.Id] = true
				break
			}
		}
	}
	return allowed
}

func (s *sTenant) initTenantAccess(ctx context.Context, tx gdb.TX, tenantId string, packageMenuIds []int64, defaultMenus []tenantMenuSeedRow, adminUserId, actorUserId int64) error {
	roleId := utility.GenID()
	if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{
		Id: roleId, TenantId: tenantId, Name: "租户管理员", Code: consts.RoleCodeTenantAdmin,
		IsBuiltin: true, DataScope: 1, Status: 1, Sort: 1,
		Remark: "租户初始化默认管理员角色", CreatedBy: actorUserId,
	}).Insert(); err != nil {
		return fmt.Errorf("创建租户管理员角色失败: %w", err)
	}

	if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{
		Id: utility.GenID(), TenantId: tenantId, UserId: adminUserId, RoleId: roleId,
	}).Insert(); err != nil {
		return fmt.Errorf("绑定租户管理员角色失败: %w", err)
	}

	allowed := buildTenantSeedMenuAllowSet(defaultMenus, packageMenuIds)
	if len(allowed) == 0 {
		return nil
	}

	idMap := map[int64]int64{0: 0}
	treePathMap := map[int64]string{0: "0/"}

	for _, row := range defaultMenus {
		if !allowed[row.Id] {
			continue
		}

		newId := utility.GenID()
		newPid := int64(0)
		treePath := "0/"
		if row.Pid > 0 {
			parentNewId, ok := idMap[row.Pid]
			if !ok {
				continue
			}
			newPid = parentNewId
			treePath = fmt.Sprintf("%s%d/", treePathMap[row.Pid], parentNewId)
		}

		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{
			Id: newId, TenantId: tenantId, Pid: newPid, Level: row.Level, TreePath: treePath,
			Name: row.Name, Title: row.Title, Path: row.Path, Component: row.Component, Icon: row.Icon,
			Type: row.Type, AuthCode: row.AuthCode, Redirect: row.Redirect, HideInMenu: row.HideInMenu,
			AffixTab: row.AffixTab, Status: row.Status, Sort: row.Sort, Remark: row.Remark, CreatedBy: actorUserId,
		}).Insert(); err != nil {
			return fmt.Errorf("初始化租户菜单失败: %w", err)
		}

		if !isDeletedDataPermission(row.AuthCode) {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{
				Id: utility.GenID(), TenantId: tenantId, RoleId: roleId, MenuId: newId,
			}).Insert(); err != nil {
				return fmt.Errorf("绑定租户菜单权限失败: %w", err)
			}
		}

		idMap[row.Id] = newId
		treePathMap[row.Id] = treePath
	}

	return nil
}

// Delete 删除租户（软删除）
func (s *sTenant) Delete(ctx context.Context, ids []string) error {
	userId := bizctx.UserID(ctx)
	now := time.Now()
	purgeAfter := tenantArchivePurgeAfter(now)

	for _, id := range ids {
		if id == "default" {
			return tenantParamError("默认租户不允许删除")
		}
		if _, err := TenantBackup().ExportArchive(ctx, id, "删除前自动归档"); err != nil {
			return fmt.Errorf("删除前归档失败: %w", err)
		}
		err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			tenantModel := dbmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: id})
			result, err := tenantModel.Data(do.Tenant{
				DeletedBy: userId, ArchiveStatus: "archived", ArchivedAt: gtime.New(now), PurgeAfter: gtime.New(purgeAfter),
			}).Update()
			if err != nil {
				return err
			}
			rowsAffected, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if rowsAffected != 1 {
				return tenantParamError("租户不存在或已删除")
			}
			result, err = tenantModel.Delete()
			if err != nil {
				return err
			}
			rowsAffected, err = result.RowsAffected()
			if err != nil {
				return err
			}
			if rowsAffected != 1 {
				return tenantParamError("租户删除状态已变化")
			}
			return nil
		})
		if err != nil {
			return err
		}
		_ = Audit().RecordPlatform(ctx, "tenant", "delete", id, nil, map[string]interface{}{
			"archiveStatus": "archived",
			"purgeAfter":    purgeAfter,
		})
	}
	return nil
}

// SetStatus 修改租户状态
func (s *sTenant) SetStatus(ctx context.Context, id string, status int) error {
	if id == "default" {
		return tenantParamError("默认租户状态不允许修改")
	}
	userId := bizctx.UserID(ctx)

	_, err := dbmodel.Public(ctx, dao.Tenant).
		Where(do.Tenant{Id: id}).
		Data(do.Tenant{Status: status, UpdatedBy: userId}).
		Update()
	if err == nil {
		_ = Audit().RecordPlatform(ctx, "tenant", "status", id, nil, map[string]interface{}{"status": status})
	}
	return err
}

// Renew 租户续费，并把已过期/停用租户恢复为启用。
func (s *sTenant) Renew(ctx context.Context, req *model.TenantRenewInput) (*model.TenantRenewOutput, error) {
	if req.Id == "default" {
		return nil, tenantParamError("默认租户不需要续费")
	}

	userId := bizctx.UserID(ctx)

	var row struct {
		Id       string      `json:"id"`
		ExpireAt *gtime.Time `json:"expire_at"`
	}
	tenantColumns := dao.Tenant.Columns()
	err := dbmodel.Public(ctx, dao.Tenant).
		Fields(tenantColumns.Id, tenantColumns.ExpireAt).
		Where(do.Tenant{Id: req.Id}).
		Scan(&row)
	if err != nil && !isNoRowsError(err) {
		return nil, err
	}
	if row.Id == "" {
		return nil, tenantParamError("租户不存在")
	}

	now := time.Now().UTC()
	oldExpireAtText := formatTenantGTime(row.ExpireAt)
	newExpireAt, err := calculateRenewExpireAt(oldExpireAtText, req.Months, now)
	if err != nil {
		return nil, err
	}

	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		type renewTenantData struct {
			ExpireAt      *gtime.Time `json:"expire_at"`
			Status        int         `json:"status"`
			ArchiveStatus string      `json:"archive_status"`
			PurgeAfter    any         `json:"purge_after"`
			UpdatedBy     int64       `json:"updated_by"`
		}
		if _, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).
			Where(do.Tenant{Id: req.Id}).
			Data(renewTenantData{
				ExpireAt: gtime.New(newExpireAt), Status: consts.TenantStatusEnabled,
				ArchiveStatus: "active", PurgeAfter: nil, UpdatedBy: userId,
			}).Update(); err != nil {
			return err
		}

		_, err := dbmodel.PublicTX(ctx, tx, dao.TenantRenewalRecord).Data(do.TenantRenewalRecord{
			Id: fmt.Sprintf("%d", utility.GenID()), TenantId: req.Id, Months: req.Months,
			OldExpireAt: row.ExpireAt, NewExpireAt: gtime.New(newExpireAt), OperatorId: userId, Remark: req.Remark,
		}).Insert()
		return err
	})
	if err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "tenant", "renew", req.Id, map[string]interface{}{"expireAt": oldExpireAtText}, map[string]interface{}{
		"expireAt": newExpireAt.Format(time.RFC3339),
		"months":   req.Months,
	})

	return &model.TenantRenewOutput{ExpireAt: newExpireAt.Format(time.RFC3339)}, nil
}

// RenewRecords 获取租户续费记录。
func (s *sTenant) RenewRecords(ctx context.Context, req *model.TenantRenewRecordListInput) (*model.TenantRenewRecordListOutput, error) {
	query := dbmodel.Public(ctx, dao.TenantRenewalRecord).
		Where(do.TenantRenewalRecord{TenantId: req.TenantId}).
		Order(dao.TenantRenewalRecord.Columns().CreatedAt + " DESC")
	total, err := query.Clone().Count()
	if err != nil {
		return nil, err
	}

	var rows []entity.TenantRenewalRecord
	if err = query.Page(req.Page, req.PageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]model.TenantRenewRecordItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.TenantRenewRecordItem{
			Id: row.Id, TenantId: row.TenantId, Months: row.Months,
			OldExpireAt: formatTenantGTime(row.OldExpireAt), NewExpireAt: formatTenantGTime(row.NewExpireAt),
			OperatorId: row.OperatorId, Remark: row.Remark, CreatedAt: formatTenantGTime(row.CreatedAt),
		})
	}
	return &model.TenantRenewRecordListOutput{Items: items, Total: total}, nil
}

// QuotaEdit 更新租户配额覆盖
func (s *sTenant) QuotaEdit(ctx context.Context, req *model.TenantQuotaEditInput) error {
	return s.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		policy, err := Role().CurrentFieldPolicy(ctx)
		if err != nil {
			return err
		}
		var existing []entity.TenantQuota
		if err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Where(do.TenantQuota{TenantId: req.TenantId}).Order("id ASC").LockUpdate().Scan(&existing); err != nil && !isNoRowsError(err) {
			return err
		}
		previous := map[string]*int64{}
		for i := range existing {
			previous[existing[i].QuotaKey] = &existing[i].QuotaValue
		}
		for _, quota := range req.Quotas {
			if err := fieldpolicy.ValidateChanged(policy, "tenant:quota.quotaValue", quota.Value, previous[quota.Key]); err != nil {
				return err
			}
		}
		userID := bizctx.UserID(ctx)
		for _, quota := range req.Quotas {
			query := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Where(do.TenantQuota{TenantId: req.TenantId, QuotaKey: quota.Key})
			if quota.Value == nil {
				if _, err := query.Clone().Data(do.TenantQuota{DeletedBy: userID}).Update(); err != nil {
					return err
				}
				if _, err := query.Delete(); err != nil {
					return err
				}
			} else if previous[quota.Key] != nil {
				if _, err := query.Data(do.TenantQuota{QuotaValue: *quota.Value, UpdatedBy: userID}).Update(); err != nil {
					return err
				}
			} else {
				if _, err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Data(do.TenantQuota{
					Id: fmt.Sprint(utility.GenID()), TenantId: req.TenantId, QuotaKey: quota.Key,
					QuotaValue: *quota.Value, CreatedBy: userID,
				}).Insert(); err != nil {
					return err
				}
				previous[quota.Key] = quota.Value
			}
		}
		return Audit().RecordPlatform(ctx, "tenant", "quota", req.TenantId, nil, req.Quotas)
	})
}

// Stats 获取租户统计
func (s *sTenant) Stats(ctx context.Context, tenantId string) (*model.TenantStatsOutput, error) {
	var result model.TenantStatsOutput

	// 用户数
	userTable, err := s.QualifiedTable(ctx, tenantId, "admin_user")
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
	attachmentTable, err := s.QualifiedTable(ctx, tenantId, "sys_attachment")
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
