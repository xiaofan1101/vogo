package boot

import (
	"context"

	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/security/requestorigin"
	"vogo/internal/security/token"
)

// validateStartupSecurity 校验签名密钥（JWT、开放接口凭据）、Redis 密码与数据库角色的启动配置。
func validateStartupSecurity(ctx context.Context) error {
	mode := gmode.Mode()
	if err := token.ValidateSigningSecrets(ctx, mode); err != nil {
		return err
	}
	if err := validateRedisPasswordForMode(ctx, mode); err != nil {
		return err
	}
	return validateCurrentDatabaseRole(ctx, mode)
}

// validateServiceStartupConfig 检查业务模块的启动配置：跨域白名单。
// 签名密钥、Redis 密码和数据库角色由 validateStartupSecurity 检查；存储加密的主密钥在后台「加密主密钥」配置，不阻止启动。
func validateServiceStartupConfig(ctx context.Context, mode string) error {
	return requestorigin.ValidateConfiguredOrigins(ctx, mode)
}
