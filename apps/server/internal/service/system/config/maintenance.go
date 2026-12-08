package config

import (
	"context"
	"strings"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
)

const (
	// PlatformMaintenanceEnabledKey 是平台全局维护开关：开启后平台租户以外的所有租户都进入维护。
	PlatformMaintenanceEnabledKey = "platform.maintenance.enabled"
	PlatformMaintenanceMessageKey = "platform.maintenance.message"
	// TenantMaintenanceEnabledKey 是租户自己的维护开关，只影响该租户。
	TenantMaintenanceEnabledKey = "system.maintenance.enabled"
	TenantMaintenanceMessageKey = "system.maintenance.message"

	// DefaultMaintenanceMessageKey 是管理员没有填写维护提示时给用户看的提示，按请求语言翻译。
	// 维护提示配置项的默认值留空，管理员填写的提示是数据，原样显示。
	DefaultMaintenanceMessageKey = "config.maintenance_default_message"
)

// Maintenance 是租户当前生效的维护状态；Global 表示来自平台的全局维护。
// Message 是管理员填写的维护提示（去掉首尾空白），没有填写时为空。
type Maintenance struct {
	Enabled bool
	Global  bool
	Message string
}

// DisplayMessage 返回给用户看的维护提示：管理员填写的原样返回，没有填写时按请求语言返回默认提示。
func (m Maintenance) DisplayMessage(ctx context.Context) string {
	if m.Message != "" {
		return m.Message
	}
	return i18n.T(ctx, DefaultMaintenanceMessageKey, nil)
}

// MaintenanceStrict 返回租户当前生效的维护状态：平台租户以外先看平台的全局维护，再看租户自己的维护。
// 读取失败时返回错误，由调用方拒绝请求。
func (s *sConfig) MaintenanceStrict(ctx context.Context, tenantId string) (Maintenance, error) {
	tenantId = bizctx.NormalizeTenantID(tenantId)
	if tenantId != consts.DefaultTenantId {
		global, err := s.maintenanceStrict(ctx, tenantId, PlatformMaintenanceEnabledKey, PlatformMaintenanceMessageKey)
		if err != nil || global.Enabled {
			global.Global = global.Enabled
			return global, err
		}
	}
	return s.maintenanceStrict(ctx, tenantId, TenantMaintenanceEnabledKey, TenantMaintenanceMessageKey)
}

func (s *sConfig) maintenanceStrict(ctx context.Context, tenantId, enabledKey, messageKey string) (Maintenance, error) {
	enabled, err := s.RuntimeStringForTenantStrict(ctx, tenantId, enabledKey, "false")
	if err != nil || !parseRuntimeBool(enabled, false) {
		return Maintenance{}, err
	}
	message, err := s.RuntimeStringForTenantStrict(ctx, tenantId, messageKey, "")
	if err != nil {
		return Maintenance{}, err
	}
	return Maintenance{Enabled: true, Message: strings.TrimSpace(message)}, nil
}
