package commerce

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 修复前支付配置的网关地址只限长度，保存后审计只记 enabled 和 manualConfirm 两个开关：
// 改网关、换验签公钥都看不出来。现在地址只能是官方 https 地址，操作日志记非密钥字段的改前改后和被替换的密钥名。
func TestPaymentConfigSaveValidatesAddressesAndAuditsChangesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		save := func(gateway string) error {
			_, err := New().PaymentConfigUpdate(ctx, &model.CommercePaymentConfigUpdateInput{Code: "alipay", AppId: "app-audit",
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

// 没配齐密钥就启用渠道，客户付不了款，关闭订单也会因为没法先关渠道交易而失败；已保存的密钥留空时算已配置。
// 读已保存的配置用独立事务，所以这里每次保存都提交，结束后删掉。
func TestPaymentConfigCannotEnableIncompleteChannelsPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	operator := snowflake.GenID()
	base := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: operator})
	base, _ = operlog.WithRecorder(base, snowflake.GenID())
	inPlatform := func(fn func(ctx context.Context, tx gdb.TX) error) error {
		return tenancy.WithNewTenantContext(base, consts.DefaultTenantId, fn)
	}
	save := func(input model.CommercePaymentConfigUpdateInput) error {
		return inPlatform(func(ctx context.Context, _ gdb.TX) error {
			_, err := New().PaymentConfigUpdate(ctx, &input)
			return err
		})
	}
	t.Cleanup(func() {
		if err := inPlatform(func(ctx context.Context, tx gdb.TX) error {
			_, err := tx.Exec("DELETE FROM sys_config WHERE tenant_id = $1 AND type = 'payment' AND updated_by = $2", consts.DefaultTenantId, operator)
			return err
		}); err != nil {
			t.Errorf("remove the saved payment config: %v", err)
		}
	})
	for _, tc := range []struct {
		complete model.CommercePaymentConfigUpdateInput
		want     string
	}{
		{model.CommercePaymentConfigUpdateInput{Code: "alipay", AppId: "app", PrivateKey: "private", AlipayPublicKey: "public"}, "commerce.alipay_config_incomplete"},
		{model.CommercePaymentConfigUpdateInput{Code: "generic_hmac", CallbackSecret: "callback"}, "commerce.hmac_config_incomplete"},
		{model.CommercePaymentConfigUpdateInput{Code: "wechat_pay", MchId: "mch", MerchantSerialNo: "serial", MerchantPrivateKey: "private", ApiV3Key: "key", PlatformPublicKey: "public"}, "commerce.wechat_pay_config_incomplete"},
	} {
		code := tc.complete.Code
		err := save(model.CommercePaymentConfigUpdateInput{Code: code, Enabled: true})
		if message, _ := inputerror.Message(err); message.Key != tc.want {
			t.Fatalf("%s without credentials: got %v, want %s", code, err, tc.want)
		}
		if err := save(tc.complete); err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		// 页面不回显密钥：再次保存时密钥留空，表示沿用已保存的值。
		again := model.CommercePaymentConfigUpdateInput{Code: code, Enabled: true, AppId: tc.complete.AppId, MchId: tc.complete.MchId, MerchantSerialNo: tc.complete.MerchantSerialNo}
		if err := save(again); err != nil {
			t.Fatalf("%s with saved credentials: %v", code, err)
		}
	}
	if err := save(model.CommercePaymentConfigUpdateInput{Code: "offline", Enabled: true, ManualConfirm: true}); err != nil {
		t.Fatalf("the offline channel needs no credentials: %v", err)
	}
}
