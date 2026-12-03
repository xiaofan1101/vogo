package commerce

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
)

// ValidatePaymentConfigKey 在启动时检查支付渠道配置的 AES Key：长度不对或生产模式用了仓库默认值时拒绝启动。
func ValidatePaymentConfigKey(ctx context.Context, mode string) error {
	_, err := paymentConfigKeyForMode(mode, g.Cfg().MustGet(ctx, "payment.configAesKey", "").String())
	return err
}
