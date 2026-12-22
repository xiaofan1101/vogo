package v1

import (
	"vogo/api/admin/bot"
)

type Item struct {
	Id               int64           `json:"id,string" dc:"渠道编号，还没配置时为 0"`
	Bot              *bot.ConfigView `json:"bot" dc:"企业聊天软件渠道的机器人配置，其他渠道为空"`
	Channel          string          `json:"channel"`
	Status           int             `json:"status"`
	Host             string          `json:"host"`
	Port             int             `json:"port"`
	Username         string          `json:"username"`
	From             string          `json:"from"`
	TLSMode          string          `json:"tlsMode"`
	Endpoint         string          `json:"endpoint"`
	HasSecret        bool            `json:"hasSecret"`
	HasEndpoint      bool            `json:"hasEndpoint"`
	HasSigningSecret bool            `json:"hasSigningSecret"`
	TargetName       string          `json:"targetName"`
	Provider         string          `json:"provider" dc:"短信服务商：http 通用 HTTP 网关、aliyun 阿里云、tencent 腾讯云；其他渠道为空"`
	AccessKeyId      string          `json:"accessKeyId" dc:"阿里云 AccessKey ID 或腾讯云 SecretId；对应密钥只返回是否已配置（hasSecret）"`
	ApiHost          string          `json:"apiHost" dc:"阿里云短信接入地址"`
	SdkAppId         string          `json:"sdkAppId" dc:"腾讯云短信应用 SdkAppId"`
	Region           string          `json:"region" dc:"腾讯云地域"`
}

type Option struct {
	Channel        string   `json:"channel"`
	Status         int      `json:"status"`
	TargetName     string   `json:"targetName"`
	Targets        []string `json:"targets" dc:"企业聊天软件渠道会发到的地方"`
	PrivateMessage bool     `json:"privateMessage" dc:"是否还会私信给公告的接收人"`
}
