package commerce

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/testutil/bizfixture"
)

// 修复前支付配置的网关地址只限长度，保存后审计只记 enabled 和 manualConfirm 两个开关：
// 改网关、换验签公钥都看不出来。现在地址只能是官方 https 地址，操作日志记非密钥字段的改前改后和被替换的密钥名。
func TestPaymentConfigSaveValidatesAddressesAndAuditsChangesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		save := func(gateway string) error {
			_, err := Commerce().PaymentConfigSave(ctx, &model.CommercePaymentConfigSaveInput{Code: "alipay", AppId: "app-audit",
				GatewayUrl: gateway, CallbackSecret: "callback-secret-value"})
			return err
		}
		if err := save("https://evil.example.com/gateway.do"); err == nil {
			return errors.New("a non-official gateway must be rejected")
		}
		if err := save("https://openapi-sandbox.dl.alipaydev.com/gateway.do"); err != nil {
			return err
		}
		changes := f.OperationLog.Changes()
		if len(changes) != 1 || changes[0].Type != "commerce_payment_config" || changes[0].Id != "alipay" || changes[0].Action != "save" {
			return fmt.Errorf("changes = %+v, want the saved alipay config", changes)
		}
		after := string(changes[0].After)
		for _, want := range []string{"openapi-sandbox.dl.alipaydev.com", "app-audit", "callbackSecret"} {
			if !strings.Contains(after, want) {
				return fmt.Errorf("the operation log must record %s, got %s", want, after)
			}
		}
		if strings.Contains(after+string(changes[0].Before), "callback-secret-value") {
			return errors.New("the operation log must not contain secret values")
		}
		return nil
	})
}
