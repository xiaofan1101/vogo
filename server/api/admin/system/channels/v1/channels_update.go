package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateReq struct {
	Secret      string `json:"secret" v:"max-length:4000#notification.secret_too_long" dc:"加签密钥，留空保留"`
	ClearSecret bool   `json:"clearSecret" dc:"明确清除可选加签密钥"`
	ChatID      string `json:"chatId" v:"max-length:100#notification.chat_id_too_long"`
	TargetName  string `json:"targetName" v:"max-length:100#notification.target_name_too_long" dc:"共享目标的可读名称"`
	g.Meta      `path:"/channels/update" method:"post" tags:"通知中心" summary:"加密修改通知渠道配置"`
	Channel     string `json:"channel" v:"required|in:email,sms,telegram,lark,wecom,dingtalk,webhook#notification.channel_required|notification.channel_unsupported"`
	Status      int    `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	Host        string `json:"host" v:"max-length:255#notification.host_too_long"`
	Port        int    `json:"port" v:"between:0,65535#notification.port_invalid"`
	Username    string `json:"username" v:"max-length:200#notification.username_too_long"`
	Password    string `json:"password" v:"max-length:2000#notification.password_too_long" dc:"留空保留现有密码，不回显"`
	From        string `json:"from" v:"max-length:200#notification.from_too_long"`
	TLSMode     string `json:"tlsMode" v:"max-length:20#notification.tls_mode_invalid"`
	Endpoint    string `json:"endpoint" v:"max-length:2000#notification.endpoint_too_long"`
	Token       string `json:"token" v:"max-length:4000#notification.token_too_long" dc:"留空保留现有网关密钥，不回显"`
	// 以下仅短信渠道使用，按服务商填写；切换服务商后须重新填写全部凭据。
	Provider        string `json:"provider" v:"in:http,aliyun,tencent#notification.sms_provider_invalid" dc:"短信服务商：http 通用 HTTP 网关、aliyun 阿里云、tencent 腾讯云"`
	AccessKeyId     string `json:"accessKeyId" v:"max-length:128#notification.access_key_id_too_long" dc:"阿里云 AccessKey ID 或腾讯云 SecretId"`
	AccessKeySecret string `json:"accessKeySecret" v:"max-length:256#notification.access_key_secret_too_long" dc:"阿里云 AccessKey Secret 或腾讯云 SecretKey；留空保留现有密钥，不回显"`
	ApiHost         string `json:"apiHost" v:"max-length:255#notification.api_host_too_long" dc:"阿里云短信接入地址，留空使用 dysmsapi.aliyuncs.com"`
	SdkAppId        string `json:"sdkAppId" v:"max-length:32#notification.sdk_app_id_too_long" dc:"腾讯云短信应用 SdkAppId"`
	Region          string `json:"region" v:"max-length:32#notification.region_too_long" dc:"腾讯云地域，留空使用 ap-guangzhou"`
}

type UpdateRes struct{}
