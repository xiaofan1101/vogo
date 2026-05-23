package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sConfig struct{}

var configService = &sConfig{}

func Config() *sConfig {
	return configService
}

func systemRuntimeConfigKeys() map[string]string {
	return map[string]string{
		"site.name":                            "租户公开配置和登录页标题",
		"site.adminEntryEnabled":               "官网后台入口显示控制",
		"tenant.defaultHomePath":               "后台用户默认首页",
		"system.maintenance.enabled":           "后台维护模式阻断",
		"system.maintenance.message":           "后台维护模式提示",
		"system.timezone":                      "服务本地时区",
		"auth.accessTokenExpireMinutes":        "后台 AccessToken 有效期",
		"auth.refreshTokenExpireDays":          "后台 RefreshToken 和在线会话有效期",
		"auth.singleSessionOnly":               "后台账号单会话控制",
		"auth.loginCaptchaEnabled":             "后台登录页滑块验证显示控制",
		"auth.rememberAccountEnabled":          "后台登录页记住账号显示控制",
		"security.login.maxFailedAttempts":     "登录失败自动锁定阈值",
		"security.login.lockMinutes":           "登录失败自动锁定时长",
		"security.request.blockHighRisk":       "高风险安全探测自动阻断",
		"security.password.forceChangeOnReset": "重置密码后强制改密",
		"security.ipBlock.defaultMinutes":      "安全封禁默认时长",
		"security.rateLimit.perMinute":         "后台接口按来源限流阈值",
		"upload.driver":                        "附件上传存储驱动",
		"upload.maxSizeMb":                     "附件上传大小上限",
		"upload.allowedExt":                    "附件上传允许后缀",
		"upload.signUrlExpireSeconds":          "附件签名链接有效期",
		"upload.localPath":                     "本地附件存储目录",
		"upload.publicPrefix":                  "本地附件访问前缀",
		"upload.s3.endpoint":                   "S3 Endpoint",
		"upload.s3.bucket":                     "S3 Bucket",
		"upload.s3.region":                     "S3 Region",
		"upload.s3.publicBaseUrl":              "S3 公开访问域名",
		"upload.oss.endpoint":                  "OSS Endpoint",
		"upload.oss.bucket":                    "OSS Bucket",
		"upload.oss.publicBaseUrl":             "OSS 公开访问域名",
		"sys.log.module":                       "操作日志模块过滤",
		"audit.loginLog.retentionDays":         "登录日志清理保留天数",
		"audit.operLog.retentionDays":          "操作日志清理保留天数",
		"audit.securityEvent.retentionDays":    "安全事件清理保留天数",
		"audit.cronLog.retentionDays":          "任务日志清理保留天数",
	}
}

func buildSystemConfigValueQuery(tableName string) string {
	return fmt.Sprintf(`
		SELECT id, value
		  FROM %s
		 WHERE tenant_id = $1
		   AND key = $2
		   AND status = 1
		   AND deleted_at IS NULL`, tableName)
}

// List 获取系统配置分页列表
func (s *sConfig) List(ctx context.Context, req *v1.ConfigListReq) (*v1.ConfigListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	where := "tenant_id = $1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Name != "" {
		where += fmt.Sprintf(" AND name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Key != "" {
		where += fmt.Sprintf(" AND key ILIKE $%d", argIdx)
		args = append(args, "%"+req.Key+"%")
		argIdx++
	}
	if req.GroupName != "" {
		where += fmt.Sprintf(" AND group_name = $%d", argIdx)
		args = append(args, req.GroupName)
		argIdx++
	}

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_config WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, group_name, name, key, value, type, status, sort, remark, created_at FROM sys_config WHERE %s ORDER BY sort ASC, id ASC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.ConfigItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.ConfigItem{}
	}

	return &v1.ConfigListRes{Items: result, Total: total}, nil
}

// Edit 创建或更新系统配置
func (s *sConfig) Edit(ctx context.Context, req *v1.ConfigEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	if req.Id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_config SET group_name=$1, name=$2, key=$3, value=$4, type=$5, status=$6, sort=$7, remark=$8, updated_by=$9, updated_at=$10 WHERE id=$11 AND tenant_id=$12 AND deleted_at IS NULL`,
			req.GroupName, req.Name, req.Key, req.Value, req.Type, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		if err != nil {
			return err
		}
		return s.applyRuntimeChange(ctx, req.Key)
	}

	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO sys_config (id, tenant_id, group_name, name, key, value, type, status, sort, remark, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		id, tenantId, req.GroupName, req.Name, req.Key, req.Value, req.Type, req.Status, req.Sort, req.Remark, userId, now,
	)
	if err != nil {
		return err
	}
	return s.applyRuntimeChange(ctx, req.Key)
}

// Delete 删除系统配置
func (s *sConfig) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE sys_config SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// GetByKey 根据键获取配置值
func (s *sConfig) GetByKey(ctx context.Context, key string) (string, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	val, err := g.DB().Ctx(ctx).Raw(
		"SELECT value FROM sys_config WHERE tenant_id = $1 AND key = $2 AND status = 1 AND deleted_at IS NULL",
		tenantId, key,
	).Value()
	if err != nil {
		return "", err
	}
	return val.String(), nil
}

func (s *sConfig) runtimeValue(ctx context.Context, key string) (string, bool, error) {
	return s.runtimeValueForTenant(ctx, tenantIdFromContext(ctx), key)
}

func (s *sConfig) runtimeValueForTenant(ctx context.Context, tenantId, key string) (string, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", false, nil
	}
	tenantId = normalizeTenantId(tenantId)

	var (
		value string
		ok    bool
	)
	tableName, err := Tenant().QualifiedTable(ctx, tenantId, "sys_config")
	if err != nil {
		return "", false, err
	}

	var row struct {
		Id    int64  `json:"id"`
		Value string `json:"value"`
	}
	if err := g.DB().Ctx(ctx).Raw(buildSystemConfigValueQuery(tableName), tenantId, key).Scan(&row); err != nil {
		if isNoRowsError(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if row.Id > 0 {
		value = row.Value
		ok = true
	}
	return value, ok, nil
}

func (s *sConfig) RuntimeString(ctx context.Context, key, cfgKey, fallback string) string {
	return s.RuntimeStringForTenant(ctx, tenantIdFromContext(ctx), key, cfgKey, fallback)
}

func (s *sConfig) RuntimeStringForTenant(ctx context.Context, tenantId, key, cfgKey, fallback string) string {
	if value, ok, err := s.runtimeValueForTenant(ctx, tenantId, key); err == nil && ok {
		return value
	} else if err != nil {
		g.Log().Warningf(ctx, "读取系统配置失败 key=%s: %v", key, err)
	}
	if cfgKey != "" {
		return g.Cfg().MustGet(ctx, cfgKey, fallback).String()
	}
	return fallback
}

func (s *sConfig) RuntimeBool(ctx context.Context, key, cfgKey string, fallback bool) bool {
	return s.RuntimeBoolForTenant(ctx, tenantIdFromContext(ctx), key, cfgKey, fallback)
}

func (s *sConfig) RuntimeBoolForTenant(ctx context.Context, tenantId, key, cfgKey string, fallback bool) bool {
	value := strings.TrimSpace(strings.ToLower(s.RuntimeStringForTenant(ctx, tenantId, key, cfgKey, strconv.FormatBool(fallback))))
	switch value {
	case "1", "true", "yes", "y", "on", "启用":
		return true
	case "0", "false", "no", "n", "off", "停用":
		return false
	default:
		return fallback
	}
}

func (s *sConfig) RuntimeInt(ctx context.Context, key, cfgKey string, fallback int) int {
	return s.RuntimeIntForTenant(ctx, tenantIdFromContext(ctx), key, cfgKey, fallback)
}

func (s *sConfig) RuntimeIntForTenant(ctx context.Context, tenantId, key, cfgKey string, fallback int) int {
	value := strings.TrimSpace(s.RuntimeStringForTenant(ctx, tenantId, key, cfgKey, strconv.Itoa(fallback)))
	if parsed, err := strconv.Atoi(value); err == nil {
		return parsed
	}
	return fallback
}

func (s *sConfig) RuntimeInt64(ctx context.Context, key, cfgKey string, fallback int64) int64 {
	return s.RuntimeInt64ForTenant(ctx, tenantIdFromContext(ctx), key, cfgKey, fallback)
}

func (s *sConfig) RuntimeInt64ForTenant(ctx context.Context, tenantId, key, cfgKey string, fallback int64) int64 {
	value := strings.TrimSpace(s.RuntimeStringForTenant(ctx, tenantId, key, cfgKey, strconv.FormatInt(fallback, 10)))
	if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
		return parsed
	}
	return fallback
}

func (s *sConfig) ApplyRuntime(ctx context.Context) error {
	if err := s.applySystemTimezone(ctx); err != nil {
		return err
	}
	return LogConfig().Refresh(ctx)
}

func (s *sConfig) applySystemTimezone(ctx context.Context) error {
	name := strings.TrimSpace(s.RuntimeString(ctx, "system.timezone", "database.default.timezone", "Asia/Shanghai"))
	if name == "" {
		return nil
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return err
	}
	time.Local = location
	return nil
}

func (s *sConfig) applyRuntimeChange(ctx context.Context, key string) error {
	switch key {
	case "system.timezone":
		return s.applySystemTimezone(ctx)
	case "sys.log.module":
		return LogConfig().Refresh(ctx)
	default:
		return nil
	}
}
