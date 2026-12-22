package commerce

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 微信退款通知对不上本地的退款单（编号不存在或订单号不符）时，按「通知与本地记录不符」拒绝并记日志，
// 不能把数据库的「没有行」当成结果。这条报错按设计不返回给调用方，只断言编码。
func TestWechatRefundNotificationRejectsUnknownRefundPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		missing := fmt.Sprint(snowflake.GenID())
		err := acceptWechatRefundNotification(ctx, paymentProviderRefundResult{RefundNo: missing, ProviderTradeNo: "trade-" + missing, OrderNo: "order-" + missing})
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("an unknown refund must not surface the database no-rows error: %v", err)
		}
		if key := commerceErrorKey(err); key != "commerce.wechat_refund_notify_local_mismatch" {
			return fmt.Errorf("want commerce.wechat_refund_notify_local_mismatch, got %v", err)
		}
		return nil
	})
}
