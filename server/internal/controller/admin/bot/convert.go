// Package bot 放机器人配置在接口类型和内部类型之间的转换，供通知渠道、告警机器人、流程机器人的控制器共用。
package bot

import (
	api "vogo/api/admin/bot"
	"vogo/internal/library/botplatform"
)

// ConfigFromForm 把页面提交的表单转成机器人配置。
func ConfigFromForm(form api.ConfigForm) botplatform.Config {
	groups := make([]botplatform.Group, 0, len(form.App.Groups))
	for _, group := range form.App.Groups {
		groups = append(groups, botplatform.Group(group))
	}
	return botplatform.Config{
		Platform: form.Platform,
		Webhook:  botplatform.WebhookConfig{Enabled: form.Webhook.Enabled, URL: form.Webhook.WebhookURL, Secret: form.Webhook.Secret},
		App: botplatform.AppConfig{Enabled: form.App.Enabled, AppID: form.App.AppID, CorpID: form.App.CorpID, AgentID: form.App.AgentID,
			RobotCode: form.App.RobotCode, Secret: form.App.Secret, IdentitySourceID: form.App.IdentitySourceID, PrivateMessage: form.App.PrivateMessage, Groups: groups},
	}
}

// ViewFromConfig 把机器人配置转成返回给页面的内容，不含密钥和地址。
func ViewFromConfig(config botplatform.PublicConfig) api.ConfigView {
	return api.ConfigView{
		Platform: config.Platform,
		Webhook:  api.WebhookView(config.Webhook),
		App: api.AppView{Enabled: config.App.Enabled, AppID: config.App.AppID, CorpID: config.App.CorpID, AgentID: config.App.AgentID,
			RobotCode: config.App.RobotCode, HasSecret: config.App.HasSecret, IdentitySourceID: config.App.IdentitySourceID, PrivateMessage: config.App.PrivateMessage, Groups: GroupItems(config.App.Groups)},
	}
}

// GroupItems 转换群列表，没有时返回空列表。
func GroupItems(groups []botplatform.Group) []api.Group {
	items := make([]api.Group, 0, len(groups))
	for _, group := range groups {
		items = append(items, api.Group(group))
	}
	return items
}
