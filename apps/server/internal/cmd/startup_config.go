package cmd

import (
	"context"

	"vogo/internal/security/requestorigin"
)

// validateServiceStartupConfig 检查业务模块的启动配置：跨域白名单。
// 签名密钥、Redis 密码和数据库角色由 utility.ValidateStartupSecurity 检查；存储加密的主密钥在后台「加密主密钥」配置，不阻止启动。
func validateServiceStartupConfig(ctx context.Context, mode string) error {
	return requestorigin.ValidateConfiguredOrigins(ctx, mode)
}
