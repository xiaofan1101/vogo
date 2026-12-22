// Package bot 放机器人配置表单和返回内容的公共类型。各模块（通知渠道、告警机器人、流程机器人）的接口都用它们，
// 页面用同一个配置表单组件。
package bot

// Group 是机器人应用要发往的一个群。
type Group struct {
	ID   string `json:"id" v:"required|max-length:512#bot.group_invalid|bot.group_invalid" dc:"平台的群编号"`
	Name string `json:"name" v:"max-length:100#bot.group_invalid"`
}

// WebhookForm 是群机器人地址。地址和密钥只写不回显，留空沿用已保存的值。
type WebhookForm struct {
	Enabled    bool   `json:"enabled"`
	WebhookURL string `json:"webhookUrl" v:"max-length:2000#bot.webhook_url_invalid" dc:"平台官方的群机器人地址，留空沿用"`
	Secret     string `json:"secret" v:"max-length:512#bot.secret_invalid" dc:"加签密钥，留空沿用；企业微信没有加签"`
}

// AppForm 是机器人应用。各平台用到的字段不同，用不到的留空。
type AppForm struct {
	Enabled          bool    `json:"enabled"`
	AppID            string  `json:"appId" v:"max-length:128#bot.app_id_invalid" dc:"飞书、Lark 的 App ID，钉钉的 App Key"`
	CorpID           string  `json:"corpId" v:"max-length:128#bot.app_id_invalid" dc:"企业微信的 Corp ID；钉钉关联身份源时填"`
	AgentID          string  `json:"agentId" v:"max-length:20#bot.agent_id_invalid" dc:"企业微信的 Agent ID"`
	RobotCode        string  `json:"robotCode" v:"max-length:128#bot.app_id_invalid" dc:"钉钉的 Robot Code"`
	Secret           string  `json:"secret" v:"max-length:512#bot.secret_invalid" dc:"应用密钥；Telegram 是 Bot Token。留空沿用"`
	IdentitySourceID int64   `json:"identitySourceId" v:"min:0#bot.identity_source_mismatch" dc:"关联的身份源，0 表示不关联"`
	PrivateMessage   bool    `json:"privateMessage" dc:"同时私信给收件人，只有通知渠道用"`
	Groups           []Group `json:"groups" v:"max-length:20#bot.groups_too_many" dc:"应用要发往的群"`
}

// ConfigForm 是一条机器人配置：群机器人地址和机器人应用各自启停，都启用就都发。
type ConfigForm struct {
	Platform string      `json:"platform" v:"required|in:feishu,lark,wecom,dingtalk,telegram#bot.platform_unsupported|bot.platform_unsupported"`
	Webhook  WebhookForm `json:"webhook"`
	App      AppForm     `json:"app"`
}

// WebhookView、AppView、ConfigView 是返回给页面的配置，密钥和地址只说明有没有填。
type WebhookView struct {
	Enabled   bool `json:"enabled"`
	HasURL    bool `json:"hasUrl"`
	HasSecret bool `json:"hasSecret"`
}

type AppView struct {
	Enabled          bool    `json:"enabled"`
	AppID            string  `json:"appId"`
	CorpID           string  `json:"corpId"`
	AgentID          string  `json:"agentId"`
	RobotCode        string  `json:"robotCode"`
	HasSecret        bool    `json:"hasSecret"`
	IdentitySourceID int64   `json:"identitySourceId,string"`
	PrivateMessage   bool    `json:"privateMessage"`
	Groups           []Group `json:"groups"`
}

type ConfigView struct {
	Platform string      `json:"platform"`
	Webhook  WebhookView `json:"webhook"`
	App      AppView     `json:"app"`
}
