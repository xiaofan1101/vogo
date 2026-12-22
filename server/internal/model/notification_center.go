package model

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/library/botplatform"
	"vogo/internal/library/i18n"
)

type NoticeDeliverySettings struct {
	Channels      []string          `json:"channels"`
	SMSTemplateId int64             `json:"smsTemplateId,string"`
	SMSVariables  map[string]string `json:"smsVariables"`
}

type NotificationChannelInput struct {
	Channel     string
	Status      int
	Host        string
	Port        int
	Username    string
	Password    string
	From        string
	TLSMode     string
	Endpoint    string
	Token       string
	Secret      string
	TargetName  string
	ClearSecret bool
	// ClearToken 明确清除 Webhook 可选的 Bearer Token。
	ClearToken bool
	// 以下仅短信渠道使用：Provider 选择服务商（http 通用 HTTP 网关、aliyun 阿里云、tencent 腾讯云）。
	// AccessKeyId 是阿里云 AccessKey ID 或腾讯云 SecretId；AccessKeySecret 是对应的密钥，只写不回显；
	// ApiHost 是阿里云短信接入地址；SdkAppId、Region 是腾讯云短信应用 ID 和地域。
	Provider        string
	AccessKeyId     string
	AccessKeySecret string
	ApiHost         string
	SdkAppId        string
	Region          string
}

// NotificationTestResult 是一次真实测试发送的结果。Receiver 已脱敏，Reason 是没有送达的原因。
type NotificationTestResult struct {
	Status   string
	Reason   i18n.Message
	Receiver string
}

type NotificationChannelItem struct {
	// Id 是渠道编号，还没配置时为 0；Bot 只有企业聊天软件渠道才有。
	Id               int64
	Bot              *botplatform.PublicConfig
	Channel          string
	Status           int
	Host             string
	Port             int
	Username         string
	From             string
	TLSMode          string
	Endpoint         string
	HasSecret        bool
	HasEndpoint      bool
	HasSigningSecret bool
	TargetName       string
	Provider         string
	AccessKeyId      string
	ApiHost          string
	SdkAppId         string
	Region           string
}

type NotificationDeliveryInput struct {
	Page        int
	PageSize    int
	Keyword     string
	Channel     string
	Status      string
	CreatedFrom string
	CreatedTo   string
	NoticeId    int64
}

type NotificationDeliveryItem struct {
	Id             int64
	NoticeId       int64
	Title          string
	UserName       string
	ReceiverMasked string
	Channel        string
	Status         string
	Attempts       int
	Error          string
	TextParams     *gjson.Json
	CreatedAt      *gtime.Time
	SentAt         *gtime.Time
}

type NotificationTemplateItem struct {
	Id        int64
	Name      string
	Content   string
	Variables []string
}

type NotificationMessageTemplate struct {
	Id        int64
	Code      string
	Name      string
	Title     string
	Content   string
	Channels  []string
	Variables []string
	Status    int
	Remark    string
	UpdatedAt string
}

type NotificationMessageTemplateCreateInput struct {
	Code      string
	Name      string
	Title     string
	Content   string
	Channels  []string
	Variables []string
	Status    int
	Remark    string
	UpdatedAt string
}

type NotificationMessageTemplateUpdateInput struct {
	Id int64
	NotificationMessageTemplateCreateInput
}

type NotificationChannelOption struct {
	Channel    string
	Status     int
	TargetName string
	// Targets 是企业聊天软件渠道会发到的地方，PrivateMessage 表示还会私信给公告的接收人。
	Targets        []string
	PrivateMessage bool
}
