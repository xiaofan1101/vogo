package cmd

import (
	"context"

	"vogo/internal/security/accountmfa"
	"vogo/internal/security/requestorigin"
	commerceservice "vogo/internal/service/commerce"
	configcenterservice "vogo/internal/service/configcenter"
)

// validateServiceStartupConfig 检查业务模块的启动配置：支付、配置中心和二次验证的 AES Key、跨域白名单。
// 签名密钥、Redis 密码和数据库角色由 utility.ValidateStartupSecurity 检查。
func validateServiceStartupConfig(ctx context.Context, mode string) error {
	if err := commerceservice.ValidatePaymentConfigKey(ctx, mode); err != nil {
		return err
	}
	if err := configcenterservice.ValidateEncryptionKey(ctx, mode); err != nil {
		return err
	}
	if err := accountmfa.ValidateStartup(ctx, mode); err != nil {
		return err
	}
	return requestorigin.ValidateConfiguredOrigins(ctx, mode)
}
