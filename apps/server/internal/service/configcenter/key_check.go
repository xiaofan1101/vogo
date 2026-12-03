package configcenter

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
)

// ValidateEncryptionKey 在启动时检查配置中心的 AES Key：长度不对或生产模式用了仓库默认值时拒绝启动。
func ValidateEncryptionKey(ctx context.Context, mode string) error {
	_, err := configCenterKeyForMode(mode, g.Cfg().MustGet(ctx, "configCenter.configAesKey", "").String())
	return err
}
