package config

import (
	"context"
	"strings"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
)

const (
	// PlatformMaintenanceEnabledKey 是平台全局维护开关：开启后平台租户以外的所有租户都进入维护。
	PlatformMaintenanceEnabledKey = "platform.maintenance.enabled"
	PlatformMaintenanceMessageKey = "platform.maintenance.message"
	// TenantMaintenanceEnabledKey 是租户自己的维护开关，只影响该租户。
	TenantMaintenanceEnabledKey = "system.maintenance.enabled"
	TenantMaintenanceMessageKey = "system.maintenance.message"

	defaultMaintenanceMessage = "系统维护中，请稍后再试"
)

// Maintenance 是租户当前生效的维护状态；Global 表示来自平台的全局维护。
type Maintenance struct {
	Enabled bool
	Global  bool
	Message string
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
	message, err := s.RuntimeStringForTenantStrict(ctx, tenantId, messageKey, defaultMaintenanceMessage)
	if err != nil {
		return Maintenance{}, err
	}
	if message = strings.TrimSpace(message); message == "" {
		message = defaultMaintenanceMessage
	}
	return Maintenance{Enabled: true, Message: message}, nil
}
