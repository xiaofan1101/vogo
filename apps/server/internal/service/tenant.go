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

	"golang.org/x/crypto/bcrypt"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/grand"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sTenant struct{}

var tenantService = &sTenant{}

var tenantIdPattern = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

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
func (s *sTenant) List(ctx context.Context, req *v1.TenantListReq) (*v1.TenantListRes, error) {
	where := "t.deleted_at IS NULL"
	args := []interface{}{}
	argIdx := 1

	if req.Name != "" {
		where += fmt.Sprintf(" AND t.name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Id != "" {
		where += fmt.Sprintf(" AND t.id ILIKE $%d", argIdx)
		args = append(args, "%"+req.Id+"%")
		argIdx++
	}
	if req.PackageId != "" {
		where += fmt.Sprintf(" AND t.package_id = $%d", argIdx)
		args = append(args, req.PackageId)
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND t.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	if req.SchemaMode != "" {
		where += fmt.Sprintf(" AND t.schema_mode = $%d", argIdx)
		args = append(args, req.SchemaMode)
		argIdx++
	}
	if req.ContactName != "" {
		where += fmt.Sprintf(" AND t.contact_name ILIKE $%d", argIdx)
		args = append(args, "%"+req.ContactName+"%")
		argIdx++
	}

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw(
		"SELECT COUNT(*) FROM public.tenant t WHERE "+where, countArgs...,
	).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT t.id, t.name, COALESCE(t.system_name, '') AS system_name,
		       t.package_id, COALESCE(tp.name, '') AS package_name,
		       t.schema_mode, t.contact_name, t.contact_phone, t.domain,
		       t.expire_at, t.status, t.created_at
		FROM public.tenant t
		LEFT JOIN public.tenant_package tp ON tp.id = t.package_id AND tp.deleted_at IS NULL
		WHERE %s
		ORDER BY t.sort ASC, t.created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.TenantItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.TenantItem{}
	}

	return &v1.TenantListRes{Items: result, Total: total}, nil
}

// Detail 获取租户详情
func (s *sTenant) Detail(ctx context.Context, id string) (*v1.TenantDetailRes, error) {
	var result v1.TenantDetailRes
	err := g.DB().Ctx(ctx).Raw(`
		SELECT t.id, t.name, t.package_id, COALESCE(tp.name, '') AS package_name,
		       t.schema_mode, t.schema_name, t.contact_name, t.contact_phone,
		       t.contact_email, t.domain, t.logo, t.theme, t.expire_at,
		       t.grace_days, t.status, t.sort, t.remark, t.created_at,
		       COALESCE(t.system_name, '') AS system_name
		FROM public.tenant t
		LEFT JOIN public.tenant_package tp ON tp.id = t.package_id AND tp.deleted_at IS NULL
		WHERE t.id = $1 AND t.deleted_at IS NULL
	`, id).Scan(&result)
	if err != nil {
		return nil, err
	}

	// 查询配额信息
	result.Quotas, err = s.getQuotas(ctx, id, result.PackageId)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

// getQuotas 获取租户配额信息（含套餐默认值、覆盖值、当前用量）
func (s *sTenant) getQuotas(ctx context.Context, tenantId, packageId string) ([]v1.TenantQuotaInfo, error) {
	// 查询套餐默认值
	var pkg struct {
		MaxUsers   int64 `json:"maxUsers"`
		MaxStorage int64 `json:"maxStorage"`
	}
	if packageId != "" {
		pkgCols := dao.TenantPackage.Columns()
		_ = dao.TenantPackage.Ctx(ctx).
			Fields(pkgCols.MaxUsers, pkgCols.MaxStorage).
			Where(do.TenantPackage{Id: packageId}).
			Scan(&pkg)
	}

	// 查询覆盖值
	type quotaRow struct {
		QuotaKey   string `json:"quotaKey"`
		QuotaValue int64  `json:"quotaValue"`
	}
	var overrides []quotaRow
	quotaCols := dao.TenantQuota.Columns()
	_ = dao.TenantQuota.Ctx(ctx).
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

	quotas := []v1.TenantQuotaInfo{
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

func calculateRenewExpireAt(currentExpireAt string, months int, now time.Time) (time.Time, error) {
	if months <= 0 {
		return time.Time{}, fmt.Errorf("续费月数必须大于0")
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

	overrideVal, err := dao.TenantQuota.Ctx(ctx).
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
func (s *sTenant) PublicConfig(ctx context.Context, req *v1.TenantPublicConfigReq) (*v1.TenantPublicConfigRes, error) {
	host := normalizeTenantHost(req.Host)
	if host == "" {
		if r := ghttp.RequestFromCtx(ctx); r != nil {
			host = normalizeTenantHost(r.Host)
		}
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
		v1.TenantPublicConfigRes
		Status int `json:"status"`
	}
	err := g.DB().Ctx(ctx).Raw(buildTenantPublicConfigQuery(where), args...).Scan(&row)
	if shouldFallbackTenantPublicConfigToDefault(req.TenantId, host, err) {
		where = "deleted_at IS NULL AND id = 'default'"
		args = nil
		err = g.DB().Ctx(ctx).Raw(buildTenantPublicConfigQuery(where), args...).Scan(&row)
	}
	if err != nil {
		return nil, err
	}
	result := row.TenantPublicConfigRes
	if result.TenantId == "" {
		return nil, fmt.Errorf("未找到租户公开配置")
	}
	if row.Status != consts.TenantStatusEnabled && result.TenantId != "default" {
		return nil, fmt.Errorf("租户未启用")
	}
	if result.Theme == nil {
		result.Theme = map[string]interface{}{}
	}
	if err := s.applyPublicSystemConfig(ctx, &result); err != nil {
		g.Log().Warningf(ctx, "加载租户公开系统配置失败: %v", err)
	}
	return &result, nil
}

func (s *sTenant) applyPublicSystemConfig(ctx context.Context, result *v1.TenantPublicConfigRes) error {
	return s.WithTenantContext(ctx, result.TenantId, func(ctx context.Context) error {
		siteName := strings.TrimSpace(Config().RuntimeStringForTenant(ctx, result.TenantId, "site.name", "", result.SystemName))
		if siteName != "" {
			result.SystemName = siteName
		}
		result.AdminEntryEnabled = Config().RuntimeBoolForTenant(ctx, result.TenantId, "site.adminEntryEnabled", "", true)
		result.DefaultHomePath = Config().RuntimeStringForTenant(ctx, result.TenantId, "tenant.defaultHomePath", "", "/analytics")
		result.RememberAccountEnabled = Config().RuntimeBoolForTenant(ctx, result.TenantId, "auth.rememberAccountEnabled", "", true)
		result.MaintenanceEnabled = Config().RuntimeBoolForTenant(ctx, result.TenantId, "system.maintenance.enabled", "", false)
		result.MaintenanceMessage = Config().RuntimeStringForTenant(ctx, result.TenantId, "system.maintenance.message", "", "系统维护中，请稍后再试")
		return nil
	})
}

func shouldFallbackTenantPublicConfigToDefault(tenantId, host string, err error) bool {
	return tenantId == "" && host != "" && isNoRowsError(err)
}

func isNoRowsError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, sql.ErrNoRows) || strings.Contains(err.Error(), sql.ErrNoRows.Error())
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
	count, err := dao.AdminNotice.Ctx(ctx).
		Where(do.AdminNotice{TenantId: tenantId, Remark: remark}).
		Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	title := fmt.Sprintf("配额使用已达到 %s%%", level)
	content := fmt.Sprintf("租户 %s 的 %s 配额使用量已达到 %s%%（%d/%d），请及时处理。", tenantId, quotaDisplayName(key), level, usage, limit)
	_, err = dao.AdminNotice.Ctx(ctx).Data(do.AdminNotice{
		Id: utility.GenID(), TenantId: tenantId, Title: title, Content: content,
		Type: 2, Status: 1, Sort: 0, Remark: remark,
	}).Insert()
	return err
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
func (s *sTenant) Edit(ctx context.Context, req *v1.TenantEditReq) (*v1.TenantEditRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	themeJson, _ := gjson.New(req.Theme).ToJsonString()

	// 判断是创建还是更新：查询数据库看 Id 是否已存在
	isUpdate := false
	if req.Id != "" {
		existCount, _ := dao.Tenant.Ctx(ctx).Where(do.Tenant{Id: req.Id}).Count()
		isUpdate = existCount > 0
	}

	if isUpdate {
		// 更新（不允许修改 schema_mode）
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE public.tenant
			 SET name=$1, package_id=$2, contact_name=$3, contact_phone=$4, contact_email=$5,
			     domain=$6, logo=$7, theme=$8, expire_at=$9, grace_days=$10,
			     status=$11, sort=$12, remark=$13, system_name=$14, updated_by=$15, updated_at=$16
			 WHERE id=$17 AND deleted_at IS NULL`,
			req.Name, req.PackageId, req.ContactName, req.ContactPhone, req.ContactEmail,
			req.Domain, req.Logo, themeJson, req.ExpireAt, req.GraceDays,
			req.Status, req.Sort, req.Remark, req.SystemName, userId, now, req.Id,
		)
		if err != nil {
			return nil, err
		}
		_ = Audit().RecordPlatform(ctx, "tenant", "edit", req.Id, nil, req)
		return &v1.TenantEditRes{}, nil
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

	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO public.tenant (id, name, schema_mode, schema_name, package_id, contact_name, contact_phone, contact_email,
			 domain, logo, theme, expire_at, grace_days, status, sort, remark, system_name, created_by, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)`,
			tenantId, req.Name, req.SchemaMode, schemaName, req.PackageId,
			req.ContactName, req.ContactPhone, req.ContactEmail,
			req.Domain, req.Logo, themeJson, req.ExpireAt, req.GraceDays,
			req.Status, req.Sort, req.Remark, req.SystemName, userId, now,
		)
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
		if err = s.initTenantAgentRuntime(ctx, tx, tenantId, userId, now); err != nil {
			return err
		}

		if _, err = tx.ExecContext(ctx,
			`INSERT INTO admin_user (id, tenant_id, username, password, real_name, status, must_change_password, created_by, created_at)
			 VALUES ($1, $2, $3, $4, $5, 1, $6, $7, $8)`,
			adminId, tenantId, "admin", hashedPwd, req.ContactName, Config().RuntimeBool(ctx, "security.password.forceChangeOnReset", "", true), userId, now,
		); err != nil {
			return fmt.Errorf("创建租户管理员失败: %v", err)
		}

		return s.initTenantAccess(ctx, tx, tenantId, packageMenuIds, defaultMenus, adminId, userId, now)
	})
	if err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "tenant", "create", tenantId, nil, req)

	return &v1.TenantEditRes{Id: tenantId, AdminPassword: adminPassword}, nil
}

func (s *sTenant) initTenantAgentRuntime(
	ctx context.Context,
	tx gdb.TX,
	tenantId string,
	userId int64,
	now string,
) error {
	environmentId := utility.GenID()
	if _, err := tx.Model(dao.AgentRuntimeEnvironment.Table()).Ctx(ctx).Data(do.AgentRuntimeEnvironment{
		Id: environmentId, TenantId: tenantId, Code: "default", Name: "Default Runtime",
		Description: "Default Agent runtime environment", IsDefault: true, Status: "enabled",
		CreatedBy: userId, UpdatedBy: userId, CreatedAt: gtime.NewFromStr(now), UpdatedAt: gtime.NewFromStr(now),
	}).Insert(); err != nil {
		return fmt.Errorf("创建默认 Agent 运行环境失败: %w", err)
	}
	if _, err := tx.Model(dao.AgentConfiguration.Table()).Ctx(ctx).Data(do.AgentConfiguration{
		Id: utility.GenID(), TenantId: tenantId, RuntimeEnvironmentId: environmentId,
		AgentType: "task", RouteStrategy: "round_robin", BlockStrategy: "serial",
		MaxConcurrency: 100, TrustedExecution: false,
		Settings: gjson.New(map[string]any{"diagnosticIntervalSeconds": 30, "diagnosticRetentionDays": 30}),
		Revision: 1, Status: "enabled", CreatedBy: userId, UpdatedBy: userId,
		CreatedAt: gtime.NewFromStr(now), UpdatedAt: gtime.NewFromStr(now),
	}).Insert(); err != nil {
		return fmt.Errorf("创建默认 Task Agent 配置失败: %w", err)
	}
	return nil
}

func (s *sTenant) initIsolatedSchemaTx(ctx context.Context, tx gdb.TX, schemaName string) error {
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", schemaName)); err != nil {
		return err
	}

	for _, table := range tenantScopedTableNames() {
		if _, err := tx.ExecContext(ctx,
			fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s.%s (LIKE shared.%s INCLUDING ALL)", schemaName, table, table),
		); err != nil {
			return fmt.Errorf("复制表 %s 失败: %v", table, err)
		}
	}
	for _, table := range tenantJobCenterTables {
		if err := ensureTenantTableRLSTx(ctx, tx, schemaName, table); err != nil {
			return fmt.Errorf("初始化任务表 %s 的租户隔离策略失败: %w", table, err)
		}
	}
	return nil
}

func validateTenantId(tenantId string) error {
	if !tenantIdPattern.MatchString(tenantId) {
		return fmt.Errorf("租户ID只能包含小写字母、数字和下划线，长度 1-32 位")
	}
	return nil
}

func (s *sTenant) getPackageMenuIds(ctx context.Context, packageId string) ([]int64, error) {
	if packageId == "" {
		return []int64{}, nil
	}
	val, err := g.DB().Ctx(ctx).Raw(
		`SELECT COALESCE(menu_ids::text, '[]') FROM public.tenant_package WHERE id = $1 AND deleted_at IS NULL`,
		packageId,
	).Value()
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
	err := g.DB().Ctx(ctx).Raw(
		`SELECT id, pid, level, tree_path, name, title, path, component, icon, type, auth_code,
		        redirect, hide_in_menu, affix_tab, status, sort, remark
		   FROM shared.admin_menu
		  WHERE tenant_id = 'default' AND deleted_at IS NULL
		  ORDER BY level ASC, sort ASC, id ASC`,
	).Scan(&rows)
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
	return allowed
}

func (s *sTenant) initTenantAccess(ctx context.Context, tx gdb.TX, tenantId string, packageMenuIds []int64, defaultMenus []tenantMenuSeedRow, adminUserId, actorUserId int64, now string) error {
	roleId := utility.GenID()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO admin_role (id, tenant_id, name, code, is_builtin, data_scope, status, sort, remark, created_by, created_at)
			 VALUES ($1, $2, $3, $4, TRUE, 1, 1, 1, $5, $6, $7)`,
		roleId, tenantId, "租户管理员", consts.RoleCodeTenantAdmin, "租户初始化默认管理员角色", actorUserId, now,
	); err != nil {
		return fmt.Errorf("创建租户管理员角色失败: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO admin_user_role (id, tenant_id, user_id, role_id, created_at)
		 VALUES ($1, $2, $3, $4, $5)`,
		utility.GenID(), tenantId, adminUserId, roleId, now,
	); err != nil {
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

		if _, err := tx.ExecContext(ctx,
			`INSERT INTO admin_menu
			 (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code,
			  redirect, hide_in_menu, affix_tab, status, sort, remark, created_by, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)`,
			newId, tenantId, newPid, row.Level, treePath, row.Name, row.Title, row.Path, row.Component, row.Icon,
			row.Type, row.AuthCode, row.Redirect, row.HideInMenu, row.AffixTab, row.Status, row.Sort,
			row.Remark, actorUserId, now,
		); err != nil {
			return fmt.Errorf("初始化租户菜单失败: %w", err)
		}

		if _, err := tx.ExecContext(ctx,
			`INSERT INTO admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
			 VALUES ($1, $2, $3, $4, $5)`,
			utility.GenID(), tenantId, roleId, newId, now,
		); err != nil {
			return fmt.Errorf("绑定租户菜单权限失败: %w", err)
		}

		idMap[row.Id] = newId
		treePathMap[row.Id] = treePath
	}

	return nil
}

// Delete 删除租户（软删除）
func (s *sTenant) Delete(ctx context.Context, ids []string) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now()
	nowText := now.Format("2006-01-02 15:04:05")
	purgeAfter := tenantArchivePurgeAfter(now)

	for _, id := range ids {
		if id == "default" {
			return fmt.Errorf("默认租户不允许删除")
		}
		if _, err := TenantBackup().Export(ctx, &v1.TenantBackupExportReq{
			TenantId: id,
			Remark:   "删除前自动归档",
		}); err != nil {
			return fmt.Errorf("删除前归档失败: %w", err)
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE public.tenant
			    SET deleted_by=$1, deleted_at=$2, archive_status='pending', purge_after=$3
			  WHERE id=$4 AND deleted_at IS NULL`,
			userId, nowText, purgeAfter, id,
		)
		if err != nil {
			return err
		}
		_ = Audit().RecordPlatform(ctx, "tenant", "delete", id, nil, map[string]interface{}{
			"archiveStatus": "pending",
			"purgeAfter":    purgeAfter,
		})
	}
	return nil
}

// SetStatus 修改租户状态
func (s *sTenant) SetStatus(ctx context.Context, id string, status int) error {
	if id == "default" {
		return fmt.Errorf("默认租户状态不允许修改")
	}
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()

	_, err := dao.Tenant.Ctx(ctx).
		Where(do.Tenant{Id: id}).
		Data(do.Tenant{Status: status, UpdatedBy: userId}).
		Update()
	if err == nil {
		_ = Audit().RecordPlatform(ctx, "tenant", "status", id, nil, map[string]interface{}{"status": status})
	}
	return err
}

// Renew 租户续费，并把已过期/停用租户恢复为启用。
func (s *sTenant) Renew(ctx context.Context, req *v1.TenantRenewReq) (*v1.TenantRenewRes, error) {
	if req.Id == "default" {
		return nil, fmt.Errorf("默认租户不需要续费")
	}

	r := ghttp.RequestFromCtx(ctx)
	userId := int64(0)
	if r != nil {
		userId = r.GetCtxVar(consts.CtxKeyUserId).Int64()
	}

	var row struct {
		Id       string `json:"id"`
		ExpireAt string `json:"expire_at"`
	}
	err := g.DB().Ctx(ctx).Raw(
		`SELECT id, COALESCE(to_char(expire_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS expire_at
		   FROM public.tenant
		  WHERE id = $1 AND deleted_at IS NULL`,
		req.Id,
	).Scan(&row)
	if err != nil {
		return nil, err
	}
	if row.Id == "" {
		return nil, fmt.Errorf("租户不存在")
	}

	now := time.Now().UTC()
	newExpireAt, err := calculateRenewExpireAt(row.ExpireAt, req.Months, now)
	if err != nil {
		return nil, err
	}

	var oldExpireAt interface{}
	if row.ExpireAt != "" {
		parsed, err := parseTenantTime(row.ExpireAt)
		if err != nil {
			return nil, err
		}
		oldExpireAt = parsed
	}

	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx,
			`UPDATE public.tenant
			    SET expire_at=$1, status=$2, archive_status='active', purge_after=NULL,
			        updated_by=$3, updated_at=$4
			  WHERE id=$5 AND deleted_at IS NULL`,
			newExpireAt, consts.TenantStatusEnabled, userId, now, req.Id,
		); err != nil {
			return err
		}

		_, err := tx.ExecContext(ctx,
			`INSERT INTO public.tenant_renewal_record
				(id, tenant_id, months, old_expire_at, new_expire_at, operator_id, remark, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			fmt.Sprintf("%d", utility.GenID()), req.Id, req.Months, oldExpireAt, newExpireAt, userId, req.Remark, now,
		)
		return err
	})
	if err != nil {
		return nil, err
	}
	_ = Audit().RecordPlatform(ctx, "tenant", "renew", req.Id, map[string]interface{}{"expireAt": row.ExpireAt}, map[string]interface{}{
		"expireAt": newExpireAt.Format(time.RFC3339),
		"months":   req.Months,
	})

	return &v1.TenantRenewRes{ExpireAt: newExpireAt.Format(time.RFC3339)}, nil
}

// RenewRecords 获取租户续费记录。
func (s *sTenant) RenewRecords(ctx context.Context, req *v1.TenantRenewRecordListReq) (*v1.TenantRenewRecordListRes, error) {
	total, err := dao.TenantRenewalRecord.Ctx(ctx).
		Where(do.TenantRenewalRecord{TenantId: req.TenantId}).
		Count()
	if err != nil {
		return nil, err
	}

	args := []interface{}{req.TenantId}

	offset := (req.Page - 1) * req.PageSize
	args = append(args, req.PageSize, offset)
	var items []v1.TenantRenewRecordItem
	err = g.DB().Ctx(ctx).Raw(`
		SELECT id, tenant_id, months,
		       COALESCE(to_char(old_expire_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS old_expire_at,
		       to_char(new_expire_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') AS new_expire_at,
		       operator_id, remark,
		       to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') AS created_at
		  FROM public.tenant_renewal_record
		 WHERE tenant_id = $1
		 ORDER BY created_at DESC
		 LIMIT $2 OFFSET $3
	`, args...).Scan(&items)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.TenantRenewRecordItem{}
	}
	return &v1.TenantRenewRecordListRes{Items: items, Total: total}, nil
}

// QuotaEdit 更新租户配额覆盖
func (s *sTenant) QuotaEdit(ctx context.Context, req *v1.TenantQuotaEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, q := range req.Quotas {
		if q.Value == nil {
			// 删除覆盖（软删除）
			_, err := g.DB().Ctx(ctx).Exec(ctx,
				`UPDATE public.tenant_quota SET deleted_by=$1, deleted_at=$2
				 WHERE tenant_id=$3 AND quota_key=$4 AND deleted_at IS NULL`,
				userId, now, req.TenantId, q.Key,
			)
			if err != nil {
				return err
			}
		} else {
			// 尝试更新，如果不存在则插入
			result, err := dao.TenantQuota.Ctx(ctx).
				Where(do.TenantQuota{TenantId: req.TenantId, QuotaKey: q.Key}).
				Data(do.TenantQuota{QuotaValue: *q.Value, UpdatedBy: userId}).
				Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected == 0 {
				id := fmt.Sprintf("%d", utility.GenID())
				_, err = dao.TenantQuota.Ctx(ctx).Data(do.TenantQuota{
					Id: id, TenantId: req.TenantId, QuotaKey: q.Key, QuotaValue: *q.Value, CreatedBy: userId,
				}).Insert()
				if err != nil {
					return err
				}
			}
		}
	}
	_ = Audit().RecordPlatform(ctx, "tenant", "quota", req.TenantId, nil, req.Quotas)
	return nil
}

// Stats 获取租户统计
func (s *sTenant) Stats(ctx context.Context, tenantId string) (*v1.TenantStatsRes, error) {
	var result v1.TenantStatsRes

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
