package cmd

import (
	"context"

	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/library/token"
)

// validateStartupSecurity 校验 JWT 签名密钥、Redis 密码与数据库角色的启动配置。
// 跨域白名单等部署级安全设置在后台「系统配置」里改，保存时校验，不在启动时检查。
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
