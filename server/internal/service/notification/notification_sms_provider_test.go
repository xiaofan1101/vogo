package notification

import (
	"testing"

	"vogo/internal/model"
	notificationchannel "vogo/internal/service/notification/channel"
)

// 保存时整理服务商字段：补默认接入地址和地域，清空所选服务商用不到的字段；其他渠道不保存这些字段。
func TestNormalizeSMSProviderFields(t *testing.T) {
	aliyun := notificationchannel.NormalizeSMSProviderFields(model.NotificationChannelInput{Channel: "sms", Provider: "aliyun",
		AccessKeyId: " LTAIfixtureAccessKey ", Endpoint: "https://old.example.com", Token: "old-token", SdkAppId: "1400", Region: "ap-beijing"})
	if aliyun.ApiHost != "dysmsapi.aliyuncs.com" || aliyun.AccessKeyId != "LTAIfixtureAccessKey" ||
		aliyun.Endpoint != "" || aliyun.Token != "" || aliyun.SdkAppId != "" || aliyun.Region != "" {
		t.Fatalf("aliyun fields = %+v", aliyun)
	}
	tencent := notificationchannel.NormalizeSMSProviderFields(model.NotificationChannelInput{Channel: "sms", Provider: "tencent",
		ApiHost: "dysmsapi.aliyuncs.com", Token: "old-token", Region: " AP-Shanghai "})
	if tencent.Region != "ap-shanghai" || tencent.ApiHost != "" || tencent.Token != "" {
		t.Fatalf("tencent fields = %+v", tencent)
	}
	if defaulted := notificationchannel.NormalizeSMSProviderFields(model.NotificationChannelInput{Channel: "sms", Provider: "tencent"}); defaulted.Region != "ap-guangzhou" {
		t.Fatalf("tencent default region = %q", defaulted.Region)
	}
	gateway := notificationchannel.NormalizeSMSProviderFields(model.NotificationChannelInput{Channel: "sms", Provider: "http",
		Endpoint: "https://sms.example.com/send", AccessKeyId: "LTAIfixtureAccessKey", AccessKeySecret: "old-secret"})
	if gateway.Endpoint == "" || gateway.AccessKeyId != "" || gateway.AccessKeySecret != "" || gateway.ApiHost != "" {
		t.Fatalf("http gateway fields = %+v", gateway)
	}
	webhook := notificationchannel.NormalizeSMSProviderFields(model.NotificationChannelInput{Channel: "webhook", Provider: "aliyun", AccessKeySecret: "x"})
	if webhook.Provider != "" || webhook.AccessKeySecret != "" {
		t.Fatalf("non-SMS channel kept SMS provider fields: %+v", webhook)
	}
}

// 校验各服务商的必填项；阿里云接入地址只能是 aliyuncs.com 下的域名，请求不发往其他服务器。
func TestSMSProviderChannelValidation(t *testing.T) {
	valid := []model.NotificationChannelInput{
		{Channel: "sms", Status: 1, Provider: "http", Endpoint: "https://sms.example.com/send"},
		{Channel: "sms", Status: 1, Provider: "aliyun", AccessKeyId: "LTAIfixtureAccessKey", ApiHost: "dysmsapi.aliyuncs.com"},
		{Channel: "sms", Status: 1, Provider: "aliyun", AccessKeyId: "LTAIfixtureAccessKey", ApiHost: "dysmsapi.ap-southeast-1.aliyuncs.com"},
		{Channel: "sms", Status: 1, Provider: "tencent", AccessKeyId: "AKIDfixtureSecretId", SdkAppId: "1400006666", Region: "ap-guangzhou"},
	}
	for _, in := range valid {
		if err := notificationchannel.ValidateNotificationChannel(in); err != nil {
			t.Errorf("valid configuration %+v rejected: %v", in, err)
		}
	}
	invalid := map[string]model.NotificationChannelInput{
		"missing provider":        {Channel: "sms", Status: 1, Endpoint: "https://sms.example.com/send"},
		"unknown provider":        {Channel: "sms", Status: 1, Provider: "other"},
		"insecure gateway":        {Channel: "sms", Status: 1, Provider: "http", Endpoint: "http://sms.example.com/send"},
		"aliyun foreign host":     {Channel: "sms", Status: 1, Provider: "aliyun", AccessKeyId: "LTAIfixtureAccessKey", ApiHost: "sms.attacker.example"},
		"aliyun suffix trick":     {Channel: "sms", Status: 1, Provider: "aliyun", AccessKeyId: "LTAIfixtureAccessKey", ApiHost: "dysmsapi.aliyuncs.com.attacker.example"},
		"aliyun lookalike host":   {Channel: "sms", Status: 1, Provider: "aliyun", AccessKeyId: "LTAIfixtureAccessKey", ApiHost: "evilaliyuncs.com"},
		"aliyun host with path":   {Channel: "sms", Status: 1, Provider: "aliyun", AccessKeyId: "LTAIfixtureAccessKey", ApiHost: "dysmsapi.aliyuncs.com/x"},
		"aliyun missing key id":   {Channel: "sms", Status: 1, Provider: "aliyun", ApiHost: "dysmsapi.aliyuncs.com"},
		"aliyun key id spaces":    {Channel: "sms", Status: 1, Provider: "aliyun", AccessKeyId: "LTAI fixture", ApiHost: "dysmsapi.aliyuncs.com"},
		"secret with line break":  {Channel: "sms", Status: 1, Provider: "aliyun", AccessKeyId: "LTAIfixtureAccessKey", AccessKeySecret: "a\nb", ApiHost: "dysmsapi.aliyuncs.com"},
		"tencent missing app id":  {Channel: "sms", Status: 1, Provider: "tencent", AccessKeyId: "AKIDfixtureSecretId", Region: "ap-guangzhou"},
		"tencent non-numeric app": {Channel: "sms", Status: 1, Provider: "tencent", AccessKeyId: "AKIDfixtureSecretId", SdkAppId: "app-1", Region: "ap-guangzhou"},
		"tencent invalid region":  {Channel: "sms", Status: 1, Provider: "tencent", AccessKeyId: "AKIDfixtureSecretId", SdkAppId: "1400006666", Region: "guangzhou/../x"},
	}
	for name, in := range invalid {
		if err := notificationchannel.ValidateNotificationChannel(in); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// 换短信服务商时旧服务商的凭据一律不沿用；同一云服务商留空密钥时沿用，但改了 AccessKey ID 或接入地址必须重新填写。
func TestSMSProviderSecretsAreOnlyKeptForTheSameAccessKey(t *testing.T) {
	previous := model.NotificationChannelInput{Channel: "sms", Provider: "aliyun", AccessKeyId: "LTAIfixtureAccessKey",
		AccessKeySecret: "stored-secret", ApiHost: "dysmsapi.aliyuncs.com"}

	kept, err := inheritNotificationChannelSecrets(model.NotificationChannelInput{Channel: "sms", Provider: "aliyun",
		AccessKeyId: "LTAIfixtureAccessKey", ApiHost: "dysmsapi.aliyuncs.com"}, previous)
	if err != nil || kept.AccessKeySecret != "stored-secret" {
		t.Fatalf("unchanged access key must keep the secret, got %+v err=%v", kept, err)
	}
	for name, in := range map[string]model.NotificationChannelInput{
		"new key id": {Channel: "sms", Provider: "aliyun", AccessKeyId: "LTAIanotherAccessKey", ApiHost: "dysmsapi.aliyuncs.com"},
		"new host":   {Channel: "sms", Provider: "aliyun", AccessKeyId: "LTAIfixtureAccessKey", ApiHost: "dysmsapi.ap-southeast-1.aliyuncs.com"},
	} {
		if _, err := inheritNotificationChannelSecrets(in, previous); err == nil {
			t.Errorf("%s without a re-entered secret was accepted", name)
		}
	}
	replaced, err := inheritNotificationChannelSecrets(model.NotificationChannelInput{Channel: "sms", Provider: "aliyun",
		AccessKeyId: "LTAIanotherAccessKey", AccessKeySecret: "new-secret", ApiHost: "dysmsapi.aliyuncs.com"}, previous)
	if err != nil || replaced.AccessKeySecret != "new-secret" {
		t.Fatalf("re-entered secret must be accepted, got %+v err=%v", replaced, err)
	}

	switched, err := inheritNotificationChannelSecrets(model.NotificationChannelInput{Channel: "sms", Provider: "tencent",
		AccessKeyId: "LTAIfixtureAccessKey", SdkAppId: "1400006666", Region: "ap-guangzhou"}, previous)
	if err != nil || switched.AccessKeySecret != "" {
		t.Fatalf("switching provider must not keep the previous provider's secret, got %+v err=%v", switched, err)
	}
	if notificationchannel.SMSCredentialsComplete(switched) {
		t.Fatal("a provider without its secret must not count as complete")
	}
	gateway := model.NotificationChannelInput{Channel: "sms", Provider: "http", Endpoint: "https://sms.example.com/send", Token: "stored-token"}
	toGateway, err := inheritNotificationChannelSecrets(model.NotificationChannelInput{Channel: "sms", Provider: "http"}, previous)
	if err != nil || toGateway.Endpoint != "" || toGateway.Token != "" {
		t.Fatalf("switching to the gateway must not inherit anything, got %+v err=%v", toGateway, err)
	}
	sameGateway, err := inheritNotificationChannelSecrets(model.NotificationChannelInput{Channel: "sms", Provider: "http"}, gateway)
	if err != nil || sameGateway.Token != "stored-token" || !notificationchannel.SMSCredentialsComplete(sameGateway) {
		t.Fatalf("the same gateway must keep its token, got %+v err=%v", sameGateway, err)
	}
}
