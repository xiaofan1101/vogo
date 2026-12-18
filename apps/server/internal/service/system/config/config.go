package config

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
)

type sConfig struct{}

var configService = &sConfig{}

func Config() *sConfig {
	return configService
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
	// 密文配置库里存的是密文，不经通用读取返回；各自的读取方解密（见 ObservabilitySettings）。
	if def, ok := DefinitionFor(key); ok && def.Kind == KindSecret {
		return "", false, nil
	}
	// 套餐不允许自定义品牌时，租户自己的品牌设置不生效，使用平台的品牌。
	if def, ok := DefinitionFor(key); ok && def.Group == BrandGroup && tenantId != consts.DefaultTenantId {
		allowed, err := s.customBrandAllowed(ctx, tenantId)
		if err != nil {
			return "", false, err
		}
		if !allowed {
			return s.platformRuntimeValue(ctx, key)
		}
	}
	var row struct {
		Id    int64  `json:"id"`
		Value string `json:"value"`
	}
	if err := dao.SysConfig.Ctx(ctx).TX(tx).
		Fields("id", "value").
		Where(do.SysConfig{TenantId: tenantId, Key: key, Status: 1}).
		Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return "", false, err
	}
	if row.Id > 0 {
		return s.limitedTenantValue(ctx, tenantId, key, row.Value)
	}
	def, defined := DefinitionFor(key)
	if !defined {
		return "", false, nil
	}
	// 租户没有设置的可继承配置使用平台的值。
	if def.Inherit && tenantId != consts.DefaultTenantId {
		return s.platformRuntimeValue(ctx, key)
	}
	// 没有保存过的配置使用定义里的默认值，与系统配置页显示的一致；受平台约束的配置同样不能比平台宽松。
	// 调用方传入的兜底值只用于没有定义的配置项。
	return s.limitedTenantValue(ctx, tenantId, key, def.Default)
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
	return ParseRuntimeBool(s.RuntimeStringForTenant(ctx, tenantId, key, strconv.FormatBool(fallback)), fallback)
}

func (s *sConfig) RuntimeBoolStrict(ctx context.Context, key string, fallback bool) (bool, error) {
	value, err := s.RuntimeStringStrict(ctx, key, strconv.FormatBool(fallback))
	if err != nil {
		return false, err
	}
	return ParseRuntimeBool(value, fallback), nil
}

// ParseRuntimeBool 供配置读取和同一事务内合并读取配置的查询共用。
func ParseRuntimeBool(value string, fallback bool) bool {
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
	return ParseRuntimeBool(s.RuntimeStringForTenantTx(ctx, tx, tenantId, key, strconv.FormatBool(fallback)), fallback)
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

// runtimeRefreshInterval 决定平台修改时区、日志模块、指标与链路追踪等进程级配置后，其他节点最迟多久生效（保存的节点立即生效）。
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

// ApplyRuntime 应用进程级配置：系统时区、指标端点和链路追踪，以及平台运行参数快照（见 platform_runtime.go）。
// 启动时和每次定时刷新时调用。
func (s *sConfig) ApplyRuntime(ctx context.Context) error {
	return errors.Join(s.applySystemTimezone(ctx), s.applyObservability(ctx), s.refreshPlatformRuntime(ctx))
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
	case RequestMaxBodyMbKey, UploadMaxSizeMbKey:
		refreshBodyLimits()
		return nil
	case IPBlocklistKey:
		refreshIPBlocklist()
		return nil
	case MetricsEnabledKey, MetricsAddressKey, MetricsTokenKey, TracingEnabledKey, TracingEndpointKey, TracingSamplePercentKey, TracingServiceNameKey:
		return s.applyObservability(ctx)
	default:
		if isPlatformRuntimeKey(key) {
			return s.refreshPlatformRuntime(ctx)
		}
		return nil
	}
}
