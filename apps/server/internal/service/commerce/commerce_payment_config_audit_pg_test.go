package commerce

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
)

// 修复前支付配置的网关地址只限长度，保存后平台审计只记 enabled 和 manualConfirm 两个开关：
// 改网关、换验签公钥都看不出来。现在地址只能是官方 https 地址，审计记非密钥字段的改前改后和被替换的密钥名。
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
		row, err := dao.PlatformAuditLog.Ctx(ctx).TX(tx).Where(do.PlatformAuditLog{Module: "commerce_payment_config", TargetId: "alipay"}).
			OrderDesc("created_at").OrderDesc("id").One()
		if err != nil {
			return err
		}
		after := row["after_data"].String()
		for _, want := range []string{"openapi-sandbox.dl.alipaydev.com", "app-audit", "callbackSecret"} {
			if !strings.Contains(after, want) {
				return fmt.Errorf("the platform audit must record %s, got %s", want, after)
			}
		}
		if strings.Contains(after+row["before_data"].String(), "callback-secret-value") {
			return errors.New("the platform audit must not contain secret values")
		}
		return nil
	})
}
