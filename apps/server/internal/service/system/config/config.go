package config

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	"vogo/internal/service/audituser"
	"vogo/internal/service/monitor/logconfig"
	"vogo/internal/tenancy"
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
		SiteTemplateKey:                        "官网模板",
		SiteBrandColorKey:                      "官网品牌色",
		"tenant.defaultHomePath":               "后台用户默认首页",
		"system.maintenance.enabled":           "后台维护模式阻断",
		"system.maintenance.message":           "后台维护模式提示",
		"system.timezone":                      "服务本地时区",
		"auth.accessTokenExpireMinutes":        "后台 AccessToken 有效期",
		"auth.refreshTokenExpireDays":          "后台 RefreshToken 和在线会话有效期",
		"auth.singleSessionOnly":               "后台账号单会话控制",
		"auth.rememberAccountEnabled":          "后台登录页记住账号显示控制",
		"security.password.minLength":          "密码最小长度",
		"security.password.requireUppercase":   "密码必须包含大写字母",
		"security.password.requireLowercase":   "密码必须包含小写字母",
		"security.password.requireNumber":      "密码必须包含数字",
		"security.password.requireSpecial":     "密码必须包含特殊字符",
		"security.login.maxFailedAttempts":     "登录失败自动锁定阈值",
		"security.login.lockMinutes":           "登录失败自动锁定时长",
		"security.password.forceChangeOnReset": "重置密码后强制改密",
		"monitor.slowRequestThresholdMs":       "服务监控慢请求阈值",
		"upload.driver":                        "附件上传存储驱动",
		"upload.maxSizeMb":                     "附件上传大小上限",
		"upload.allowedExt":                    "附件上传允许后缀",
		"upload.signUrlExpireSeconds":          "附件签名链接有效期",
		"upload.localPath":                     "本地附件存储目录",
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
		"audit.cronLog.retentionDays":          "任务日志清理保留天数",
		"audit.memberLoginLog.retentionDays":   "会员登录日志清理保留天数",
		"audit.smsSendLog.retentionDays":       "短信发送日志清理保留天数",
		"audit.queue.retentionDays":            "终态队列清理保留天数",
		"audit.configInstance.retentionDays":   "离线配置实例清理保留天数",
		"audit.packageSync.retentionDays":      "套餐同步历史清理保留天数",
	}
}

// List 获取系统配置分页列表
func (s *sConfig) List(ctx context.Context, req *model.ConfigListInput) (*model.ConfigListOutput, error) {
	buildModel := func() *gdb.Model {
		model := dao.SysConfig.Ctx(ctx).Where(do.SysConfig{TenantId: bizctx.TenantIDOrDefault(ctx)})
		if req.Name != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "name ILIKE ?"), "%"+req.Name+"%")
		}
		if req.Key != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "key ILIKE ?"), "%"+req.Key+"%")
		}
		if req.GroupName != "" {
			model = model.Where("group_name", req.GroupName)
		}
		return model
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize

	var result []model.ConfigItem
	if err := buildModel().
		Fields("id,group_name,name,key,value,type,status,sort,remark,created_by,updated_by,created_at,updated_at").
		Order("sort ASC, id ASC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.ConfigItem{}
	}
	if err := audituser.Fill(ctx, bizctx.TenantIDOrDefault(ctx), result, func(item *model.ConfigItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return &model.ConfigListOutput{Items: result, Total: total}, nil
}

// Edit 创建或更新系统配置
func (s *sConfig) Edit(ctx context.Context, req *model.ConfigEditInput) error {
	if bizctx.TenantIDOrDefault(ctx) != consts.DefaultTenantId && IsPlatformConfigKey(req.Key) {
		return newPlatformConfigError()
	}
	if err := ValidateRuntimeValue(req.Key, req.Value); err != nil {
		return err
	}
	if req.Id > 0 {
		_, err := dao.SysConfig.Ctx(ctx).
			Where(do.SysConfig{TenantId: bizctx.TenantIDOrDefault(ctx)}).
			Where("id", req.Id).
			Data(do.SysConfig{
				GroupName: req.GroupName,
				Name:      req.Name,
				Key:       req.Key,
				Value:     req.Value,
				Type:      req.Type,
				Status:    req.Status,
				Sort:      req.Sort,
				Remark:    req.Remark,
				UpdatedBy: bizctx.UserID(ctx),
			}).
			Update()
		if err != nil {
			return err
		}
		return s.ApplyRuntimeChange(ctx, req.Key)
	}

	_, err := dao.SysConfig.Ctx(ctx).Data(do.SysConfig{
		Id:        utility.GenID(),
		TenantId:  bizctx.TenantIDOrDefault(ctx),
		GroupName: req.GroupName,
		Name:      req.Name,
		Key:       req.Key,
		Value:     req.Value,
		Type:      req.Type,
		Status:    req.Status,
		Sort:      req.Sort,
		Remark:    req.Remark,
		CreatedBy: bizctx.UserID(ctx),
	}).Insert()
	if err != nil {
		return err
	}
	return s.ApplyRuntimeChange(ctx, req.Key)
}

// Delete 删除系统配置
func (s *sConfig) Delete(ctx context.Context, ids []int64) error {
	for _, id := range ids {
		if _, err := dao.SysConfig.Ctx(ctx).
			Where(do.SysConfig{TenantId: bizctx.TenantIDOrDefault(ctx)}).
			Where("id", id).
			Data(do.SysConfig{DeletedBy: bizctx.UserID(ctx)}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysConfig.Ctx(ctx).
			Where(do.SysConfig{TenantId: bizctx.TenantIDOrDefault(ctx)}).
			Where("id", id).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

// GetByKey 根据键获取配置值
func (s *sConfig) GetByKey(ctx context.Context, key string) (string, error) {
	val, err := dao.SysConfig.Ctx(ctx).
		Fields("value").
		Where(do.SysConfig{TenantId: bizctx.TenantIDOrDefault(ctx)}).
		Where("key", key).
		Where("status", 1).
		Value()
	if err != nil {
		return "", err
	}
	return val.String(), nil
}

func (s *sConfig) runtimeValue(ctx context.Context, key string) (string, bool, error) {
	return s.runtimeValueForTenant(ctx, bizctx.TenantIDOrDefault(ctx), key)
}

func (s *sConfig) runtimeValueForTenant(ctx context.Context, tenantId, key string) (string, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", false, nil
	}
	if IsPlatformConfigKey(key) {
		return s.platformRuntimeValue(ctx, key)
	}
	tenantId = bizctx.NormalizeTenantID(tenantId)

	var value string
	var ok bool
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		value, ok, err = s.RuntimeValueForTenantTx(ctx, tx, tenantId, key)
		return err
	})
	return value, ok, err
}

func (s *sConfig) RuntimeValueForTenantTx(ctx context.Context, tx gdb.TX, tenantId, key string) (string, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", false, nil
	}
	tenantId = bizctx.NormalizeTenantID(tenantId)
	if tenantId != consts.DefaultTenantId && IsPlatformConfigKey(key) {
		return s.platformRuntimeValue(ctx, key)
	}
	var row struct {
		Id    int64  `json:"id"`
		Value string `json:"value"`
	}
	if err := dao.SysConfig.Ctx(ctx).TX(tx).
		Fields("id", "value").
		Where(do.SysConfig{TenantId: tenantId, Key: key, Status: 1}).
		Scan(&row); err != nil {
		if dbmodel.IsNoRows(err) {
			return "", false, nil
		}
		return "", false, err
	}
	return row.Value, row.Id > 0, nil
}

// platformRuntimeValue 在独立的平台事务中读取平台级配置，不改变调用方事务的租户上下文。
func (s *sConfig) platformRuntimeValue(ctx context.Context, key string) (string, bool, error) {
	scope, err := tenancy.Service().GetTenantScope(ctx, consts.DefaultTenantId)
	if err != nil {
		return "", false, err
	}
	var value string
	var ok bool
	err = tenancy.Service().WithResolvedTenantContext(ctx, scope, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		value, ok, err = s.RuntimeValueForTenantTx(ctx, tx, consts.DefaultTenantId, key)
		return err
	})
	return value, ok, err
}

func (s *sConfig) RuntimeString(ctx context.Context, key, fallback string) string {
	return s.RuntimeStringForTenant(ctx, bizctx.TenantIDOrDefault(ctx), key, fallback)
}

func (s *sConfig) RuntimeStringForTenant(ctx context.Context, tenantId, key, fallback string) string {
	value, err := s.RuntimeStringForTenantStrict(ctx, tenantId, key, fallback)
	if err == nil {
		return value
	}
	if err != nil {
		g.Log().Warningf(ctx, "读取系统配置失败 key=%s error=%s", key, safelog.DiagnosticError(err))
	}
	return fallback
}

func (s *sConfig) RuntimeStringStrict(ctx context.Context, key, fallback string) (string, error) {
	return s.RuntimeStringForTenantStrict(ctx, bizctx.TenantIDOrDefault(ctx), key, fallback)
}

func (s *sConfig) RuntimeStringForTenantStrict(ctx context.Context, tenantId, key, fallback string) (string, error) {
	if value, ok, err := s.runtimeValueForTenant(ctx, tenantId, key); err != nil {
		return "", err
	} else if ok {
		return value, nil
	}
	return fallback, nil
}

func (s *sConfig) RuntimeStringForTenantTx(ctx context.Context, tx gdb.TX, tenantId, key, fallback string) string {
	if value, ok, err := s.RuntimeValueForTenantTx(ctx, tx, tenantId, key); err == nil && ok {
		return value
	} else if err != nil {
		g.Log().Warningf(ctx, "读取系统配置失败 key=%s error=%s", key, safelog.DiagnosticError(err))
	}
	return fallback
}

func (s *sConfig) RuntimeBool(ctx context.Context, key string, fallback bool) bool {
	return s.RuntimeBoolForTenant(ctx, bizctx.TenantIDOrDefault(ctx), key, fallback)
}

func (s *sConfig) RuntimeBoolForTenant(ctx context.Context, tenantId, key string, fallback bool) bool {
	return parseRuntimeBool(s.RuntimeStringForTenant(ctx, tenantId, key, strconv.FormatBool(fallback)), fallback)
}

func (s *sConfig) RuntimeBoolStrict(ctx context.Context, key string, fallback bool) (bool, error) {
	value, err := s.RuntimeStringStrict(ctx, key, strconv.FormatBool(fallback))
	if err != nil {
		return false, err
	}
	return parseRuntimeBool(value, fallback), nil
}

func parseRuntimeBool(value string, fallback bool) bool {
	value = strings.TrimSpace(strings.ToLower(value))
	switch value {
	case "1", "true", "yes", "y", "on", "启用":
		return true
	case "0", "false", "no", "n", "off", "停用":
		return false
	default:
		return fallback
	}
}

func (s *sConfig) RuntimeBoolForTenantTx(ctx context.Context, tx gdb.TX, tenantId, key string, fallback bool) bool {
	return parseRuntimeBool(s.RuntimeStringForTenantTx(ctx, tx, tenantId, key, strconv.FormatBool(fallback)), fallback)
}

func (s *sConfig) RuntimeInt(ctx context.Context, key string, fallback int) int {
	return s.RuntimeIntForTenant(ctx, bizctx.TenantIDOrDefault(ctx), key, fallback)
}

func (s *sConfig) RuntimeIntForTenant(ctx context.Context, tenantId, key string, fallback int) int {
	value := strings.TrimSpace(s.RuntimeStringForTenant(ctx, tenantId, key, strconv.Itoa(fallback)))
	if parsed, err := strconv.Atoi(value); err == nil {
		return parsed
	}
	return fallback
}

func (s *sConfig) RuntimeIntForTenantTx(ctx context.Context, tx gdb.TX, tenantId, key string, fallback int) int {
	value := strings.TrimSpace(s.RuntimeStringForTenantTx(ctx, tx, tenantId, key, strconv.Itoa(fallback)))
	if parsed, err := strconv.Atoi(value); err == nil {
		return parsed
	}
	return fallback
}

func (s *sConfig) RuntimeInt64(ctx context.Context, key string, fallback int64) int64 {
	return s.RuntimeInt64ForTenant(ctx, bizctx.TenantIDOrDefault(ctx), key, fallback)
}

func (s *sConfig) RuntimeInt64ForTenant(ctx context.Context, tenantId, key string, fallback int64) int64 {
	value := strings.TrimSpace(s.RuntimeStringForTenant(ctx, tenantId, key, strconv.FormatInt(fallback, 10)))
	if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
		return parsed
	}
	return fallback
}

// runtimeRefreshInterval 决定平台修改时区、日志模块等进程级配置后，其他节点最迟多久生效。
const runtimeRefreshInterval = time.Minute

// StartRuntimeRefresh 在当前节点后台周期性重新应用进程级配置，ctx 结束时停止。
func (s *sConfig) StartRuntimeRefresh(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(runtimeRefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := s.ApplyRuntime(ctx); err != nil {
					g.Log().Warningf(ctx, "刷新系统运行配置失败 error=%s", safelog.DiagnosticError(err))
				}
			}
		}
	}()
}

func (s *sConfig) ApplyRuntime(ctx context.Context) error {
	if err := s.applySystemTimezone(ctx); err != nil {
		return err
	}
	return logconfig.LogConfig().Refresh(ctx)
}

func (s *sConfig) applySystemTimezone(ctx context.Context) error {
	name := strings.TrimSpace(s.RuntimeString(ctx, "system.timezone", "Asia/Shanghai"))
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

func (s *sConfig) ApplyRuntimeChange(ctx context.Context, key string) error {
	switch key {
	case "system.timezone":
		return s.applySystemTimezone(ctx)
	case "sys.log.module":
		return logconfig.LogConfig().Refresh(ctx)
	default:
		return nil
	}
}
