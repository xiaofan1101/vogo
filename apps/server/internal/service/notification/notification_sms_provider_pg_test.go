package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
)

// 云短信渠道：AccessKey Secret（SecretKey）加密保存、不回显，列表只返回是否已配置；切换服务商后必须重新填写密钥。
func TestSMSCloudProviderChannelSecretsAreWriteOnlyPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		const aliyunSecret = "fixture-aliyun-secret-never-return"
		if err := NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "sms", Status: 1, Provider: "aliyun",
			AccessKeyId: "LTAIfixtureAccessKey", AccessKeySecret: aliyunSecret}); err != nil {
			return err
		}
		sms, err := smsChannelItem(ctx)
		if err != nil {
			return err
		}
		if sms.Provider != "aliyun" || sms.AccessKeyId != "LTAIfixtureAccessKey" || sms.ApiHost != "dysmsapi.aliyuncs.com" || !sms.HasSecret {
			return fmt.Errorf("aliyun channel item = %+v", sms)
		}
		if err := assertSecretNotDisclosed(ctx, tx, aliyunSecret); err != nil {
			return err
		}

		// 只改状态、不填密钥时沿用已保存的密钥。
		if err := NewNotificationCenterService().UpdateChannel(ctx, model.NotificationChannelInput{Channel: "sms", Status: 2, Provider: "aliyun",
			AccessKeyId: "LTAIfixtureAccessKey"}); err != nil {
			return err
		}
		if sms, err = smsChannelItem(ctx); err != nil || !sms.HasSecret || sms.Status != 2 {
			return fmt.Errorf("status-only save lost the secret: %+v err=%v", sms, err)
		}

		// 切换到腾讯云不沿用阿里云的密钥：启用时未填 SecretKey 被拒绝。
		tencent := model.NotificationChannelInput{Channel: "sms", Status: 1, Provider: "tencent", AccessKeyId: "AKIDfixtureSecretId", SdkAppId: "1400006666"}
		if err := NewNotificationCenterService().UpdateChannel(ctx, tencent); err == nil || !strings.Contains(err.Error(), "认证信息不完整") {
			return fmt.Errorf("switching provider without a secret = %v, want rejection", err)
		}
		const tencentSecret = "fixture-tencent-secret-never-return"
		tencent.AccessKeySecret = tencentSecret
		if err := NewNotificationCenterService().UpdateChannel(ctx, tencent); err != nil {
			return err
		}
		if sms, err = smsChannelItem(ctx); err != nil {
			return err
		}
		if sms.Provider != "tencent" || sms.SdkAppId != "1400006666" || sms.Region != "ap-guangzhou" || sms.ApiHost != "" || !sms.HasSecret {
			return fmt.Errorf("tencent channel item = %+v", sms)
		}
		return assertSecretNotDisclosed(ctx, tx, tencentSecret)
	})
}

func smsChannelItem(ctx context.Context) (model.NotificationChannelItem, error) {
	items, err := NewNotificationCenterService().Channels(ctx)
	if err != nil {
		return model.NotificationChannelItem{}, err
	}
	for _, item := range items {
		if item.Channel == "sms" {
			return item, nil
		}
	}
	return model.NotificationChannelItem{}, errors.New("sms channel missing from the channel list")
}

// assertSecretNotDisclosed 确认密钥既不出现在渠道列表里，也没有明文存进数据库。
func assertSecretNotDisclosed(ctx context.Context, tx gdb.TX, secret string) error {
	items, err := NewNotificationCenterService().Channels(ctx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return err
	}
	if strings.Contains(string(raw), secret) {
		return errors.New("channel list disclosed the SMS provider secret")
	}
	stored, err := dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: consts.DefaultTenantId, Channel: "sms"}).Fields("settings").Value()
	if err != nil {
		return err
	}
	if strings.Contains(stored.String(), secret) {
		return errors.New("SMS provider secret stored in plaintext")
	}
	return nil
}
