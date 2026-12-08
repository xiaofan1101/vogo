package channel

import (
	"regexp"
	"strings"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
	smsprovider "vogo/internal/library/sms"
	"vogo/internal/model"
)

// 阿里云短信默认接入地址、腾讯云短信默认地域。保存时把留空的值补成默认值，发送时只用保存的值。
const (
	AliyunSMSDefaultHost    = "dysmsapi.aliyuncs.com"
	TencentSMSDefaultRegion = "ap-guangzhou"
)

var (
	// AccessKey ID（阿里云）和 SecretId（腾讯云）都只含字母和数字。
	cloudAccessKeyIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{8,128}$`)
	// 阿里云短信接入地址只能是 aliyuncs.com 下的域名：请求带着 AccessKey ID 和签名，不发往其他服务器。
	aliyunSMSHostPattern   = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+aliyuncs\.com$`)
	tencentSDKAppIDPattern = regexp.MustCompile(`^[0-9]{1,32}$`)
	tencentRegionPattern   = regexp.MustCompile(`^[a-z]{2,}(-[a-z0-9]+){1,3}$`)
)

// NormalizeSMSProviderFields 整理服务商相关字段：非短信渠道清空；短信渠道去掉首尾空白、补默认值，
// 并清空所选服务商用不到的字段，避免切换服务商后旧服务商的凭据继续留在配置里。
func NormalizeSMSProviderFields(in model.NotificationChannelInput) model.NotificationChannelInput {
	if in.Channel != "sms" {
		in.Provider, in.AccessKeyId, in.AccessKeySecret, in.ApiHost, in.SdkAppId, in.Region = "", "", "", "", "", ""
		return in
	}
	in.Provider = strings.TrimSpace(in.Provider)
	in.AccessKeyId = strings.TrimSpace(in.AccessKeyId)
	in.ApiHost = strings.ToLower(strings.TrimSpace(in.ApiHost))
	in.SdkAppId = strings.TrimSpace(in.SdkAppId)
	in.Region = strings.ToLower(strings.TrimSpace(in.Region))
	switch in.Provider {
	case smsprovider.ProviderHTTP:
		in.AccessKeyId, in.AccessKeySecret, in.ApiHost, in.SdkAppId, in.Region = "", "", "", "", ""
	case smsprovider.ProviderAliyun:
		in.Endpoint, in.Token, in.SdkAppId, in.Region = "", "", "", ""
		if in.ApiHost == "" {
			in.ApiHost = AliyunSMSDefaultHost
		}
	case smsprovider.ProviderTencent:
		in.Endpoint, in.Token, in.ApiHost = "", "", ""
		if in.Region == "" {
			in.Region = TencentSMSDefaultRegion
		}
	}
	return in
}

// SMSCredentialsComplete 判断启用短信渠道所需的密钥是否已填写。
func SMSCredentialsComplete(in model.NotificationChannelInput) bool {
	switch in.Provider {
	case smsprovider.ProviderHTTP:
		return in.Token != ""
	case smsprovider.ProviderAliyun, smsprovider.ProviderTencent:
		return in.AccessKeySecret != ""
	}
	return false
}

// validateSMSChannel 校验短信渠道配置；发送前也会对已保存的配置再校验一次。报错是按编码创建的输入错误，可原样返回。
func validateSMSChannel(in model.NotificationChannelInput) error {
	if strings.ContainsAny(in.AccessKeySecret, "\r\n\t ") {
		return inputerror.Invalid("notification.sms_secret_invalid")
	}
	switch in.Provider {
	case smsprovider.ProviderHTTP:
		return notification.ValidateHTTPSAddress(in.Endpoint)
	case smsprovider.ProviderAliyun:
		if !cloudAccessKeyIDPattern.MatchString(in.AccessKeyId) {
			return inputerror.Invalid("notification.aliyun_access_key_invalid")
		}
		if len(in.ApiHost) > 255 || !aliyunSMSHostPattern.MatchString(in.ApiHost) {
			return inputerror.Invalid("notification.aliyun_host_invalid", i18n.Params{"example": AliyunSMSDefaultHost})
		}
	case smsprovider.ProviderTencent:
		if !cloudAccessKeyIDPattern.MatchString(in.AccessKeyId) {
			return inputerror.Invalid("notification.tencent_secret_id_invalid")
		}
		if !tencentSDKAppIDPattern.MatchString(in.SdkAppId) {
			return inputerror.Invalid("notification.tencent_sdk_app_id_invalid")
		}
		if !tencentRegionPattern.MatchString(in.Region) {
			return inputerror.Invalid("notification.tencent_region_invalid", i18n.Params{"example": TencentSMSDefaultRegion})
		}
	default:
		return inputerror.Invalid("notification.sms_provider_required")
	}
	return nil
}
