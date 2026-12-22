// Package botplatform 对接飞书、Lark、企业微信、钉钉和 Telegram 的机器人：校验机器人配置、取应用令牌、查用户和群、
// 发送文字消息，并把各家的返回归成同一套结果。它不读数据库，也不知道配置属于哪个模块。
package botplatform

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
	"strings"

	"vogo/internal/library/inputerror"
)

// 支持的平台。飞书和 Lark 的应用、接口域名互相独立。
const (
	Feishu   = "feishu"
	Lark     = "lark"
	WeCom    = "wecom"
	DingTalk = "dingtalk"
	Telegram = "telegram"
)

// Platforms 是全部平台，顺序与页面一致。
var Platforms = []string{Feishu, Lark, WeCom, DingTalk, Telegram}

const (
	// MaxGroups 是一条机器人配置里应用最多发往的群数。
	MaxGroups = 20
	// maxFieldLength 是应用标识、密钥这类字段的长度上限，maxURLLength 是群机器人地址的长度上限。
	maxFieldLength = 512
	maxURLLength   = 2000
	maxNameLength  = 100
)

// WebhookConfig 是群机器人地址：群主在群设置里加自定义机器人得到，只能往这一个群发。
type WebhookConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	Secret  string `json:"secret"`
}

// Group 是机器人应用要发往的一个群。ID 是平台的群编号，Name 只用于显示。
type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AppConfig 是机器人应用：企业在开放平台建的自建应用。各平台用到的字段见 validateApp；Telegram 的 Bot Token 存在 Secret。
type AppConfig struct {
	Enabled   bool   `json:"enabled"`
	AppID     string `json:"appId"`
	CorpID    string `json:"corpId"`
	AgentID   string `json:"agentId"`
	RobotCode string `json:"robotCode"`
	Secret    string `json:"secret"`
	// 编号按文字存：配置加密前后要经过 JSON 对象，大整数会丢精度。
	IdentitySourceID int64 `json:"identitySourceId,string"`
	// PrivateMessage 表示同时私信给这条消息的收件人；有没有收件人由使用配置的模块决定，用不到的模块不看它。
	PrivateMessage bool    `json:"privateMessage"`
	Groups         []Group `json:"groups"`
}

// Config 是一条机器人配置。两种方式各自启停，都启用时都发。
type Config struct {
	Platform string        `json:"platform"`
	Webhook  WebhookConfig `json:"webhook"`
	App      AppConfig     `json:"app"`
}

// PublicWebhook、PublicApp、PublicConfig 是返回给页面的配置：密钥和完整地址只说明有没有填。
type PublicWebhook struct {
	Enabled   bool
	HasURL    bool
	HasSecret bool
}

type PublicApp struct {
	Enabled          bool
	AppID            string
	CorpID           string
	AgentID          string
	RobotCode        string
	HasSecret        bool
	IdentitySourceID int64
	PrivateMessage   bool
	Groups           []Group
}

type PublicConfig struct {
	Platform string
	Webhook  PublicWebhook
	App      PublicApp
}

// 目的地的种类：群机器人地址、应用所在的群、应用私信的人。
const (
	TargetWebhook = "webhook"
	TargetGroup   = "group"
	TargetUser    = "user"
)

// Target 是一条消息最终发到的一处。ID 是平台的群编号或用户编号，群机器人地址没有 ID。
type Target struct {
	Kind string
	ID   string
	Name string
}

// webhookEndpoints 是各平台群机器人地址的域名和路径。只接受官方地址，消息不会被发到别的服务器。
var webhookEndpoints = map[string]struct{ host, path, query string }{
	Feishu:   {host: "open.feishu.cn", path: "/open-apis/bot/v2/hook/"},
	Lark:     {host: "open.larksuite.com", path: "/open-apis/bot/v2/hook/"},
	WeCom:    {host: "qyapi.weixin.qq.com", path: "/cgi-bin/webhook/send", query: "key"},
	DingTalk: {host: "oapi.dingtalk.com", path: "/robot/send", query: "access_token"},
}

var (
	identifierPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{4,128}$`)
	agentIDPattern       = regexp.MustCompile(`^[0-9]{1,20}$`)
	telegramTokenPattern = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)
	telegramChatPattern  = regexp.MustCompile(`^(-?[1-9][0-9]*|@[A-Za-z][A-Za-z0-9_]{4,})$`)
)

// SupportsWebhook 说明这个平台有没有群机器人地址；Telegram 没有。
func SupportsWebhook(platform string) bool {
	_, ok := webhookEndpoints[platform]
	return ok
}

// SupportsPrivate 说明这个平台的机器人应用能不能按后台账号私信；Telegram 查不到账号对应的用户。
func SupportsPrivate(platform string) bool {
	return IsPlatform(platform) && platform != Telegram
}

// IsPlatform 判断是不是支持的平台。
func IsPlatform(platform string) bool {
	for _, item := range Platforms {
		if item == platform {
			return true
		}
	}
	return false
}

// Normalize 去掉各字段首尾的空白，并清掉这个平台用不到的字段。
func Normalize(config Config) Config {
	trim := strings.TrimSpace
	config.Platform = trim(config.Platform)
	config.Webhook.URL, config.Webhook.Secret = trim(config.Webhook.URL), trim(config.Webhook.Secret)
	app := config.App
	app.AppID, app.CorpID, app.AgentID = trim(app.AppID), trim(app.CorpID), trim(app.AgentID)
	app.RobotCode, app.Secret = trim(app.RobotCode), trim(app.Secret)
	groups := make([]Group, 0, len(app.Groups))
	seen := map[string]bool{}
	for _, group := range app.Groups {
		group.ID, group.Name = trim(group.ID), trim(group.Name)
		if group.ID != "" && seen[group.ID] {
			continue
		}
		seen[group.ID] = true
		groups = append(groups, group)
	}
	app.Groups = groups
	switch config.Platform {
	case Feishu, Lark:
		app.CorpID, app.AgentID, app.RobotCode = "", "", ""
	case WeCom:
		app.AppID, app.RobotCode = "", ""
		config.Webhook.Secret = ""
	case DingTalk:
		app.AgentID = ""
	case Telegram:
		app.AppID, app.CorpID, app.AgentID, app.RobotCode, app.IdentitySourceID = "", "", "", "", 0
		app.PrivateMessage = false
		config.Webhook = WebhookConfig{}
	}
	config.App = app
	return config
}

// Validate 校验一条完整的配置（密钥已经补齐）。至少要启用一种方式；没启用的一种填了内容时也校验格式。
func Validate(config Config) error {
	if !IsPlatform(config.Platform) {
		return inputerror.Invalid("bot.platform_unsupported")
	}
	if !config.Webhook.Enabled && !config.App.Enabled {
		return inputerror.Invalid("bot.config_required")
	}
	if config.Webhook.Enabled || config.Webhook.URL != "" {
		if err := validateWebhook(config.Platform, config.Webhook); err != nil {
			return err
		}
	}
	return ValidateApp(config, config.App.Enabled)
}

func validateWebhook(platform string, webhook WebhookConfig) error {
	endpoint, ok := webhookEndpoints[platform]
	if !ok {
		return inputerror.Invalid("bot.webhook_unsupported")
	}
	if len(webhook.URL) > maxURLLength || strings.ContainsAny(webhook.URL, "\r\n\t ") {
		return inputerror.Invalid("bot.webhook_url_invalid")
	}
	parsed, err := url.Parse(webhook.URL)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Fragment != "" ||
		parsed.Hostname() != endpoint.host || (parsed.Port() != "" && parsed.Port() != "443") {
		return inputerror.Invalid("bot.webhook_url_invalid")
	}
	valid := parsed.Path == endpoint.path && parsed.Query().Get(endpoint.query) != ""
	if endpoint.query == "" {
		valid = strings.HasPrefix(parsed.Path, endpoint.path) && len(parsed.Path) > len(endpoint.path) && parsed.RawQuery == ""
	}
	if !valid {
		return inputerror.Invalid("bot.webhook_url_invalid")
	}
	return validateSecret(webhook.Secret)
}

func validateSecret(secret string) error {
	if len(secret) > maxFieldLength || strings.ContainsAny(secret, "\r\n\t ") {
		return inputerror.Invalid("bot.secret_invalid")
	}
	return nil
}

// ValidateApp 校验机器人应用。required 为 false 时允许整块不填，填了的字段仍校验格式。
func ValidateApp(config Config, required bool) error {
	app := config.App
	if err := validateSecret(app.Secret); err != nil {
		return err
	}
	identifiers := []string{app.AppID}
	switch config.Platform {
	case WeCom:
		identifiers = []string{app.CorpID}
		if (required || app.AgentID != "") && !agentIDPattern.MatchString(app.AgentID) {
			return inputerror.Invalid("bot.agent_id_invalid")
		}
	case DingTalk:
		identifiers = []string{app.AppID, app.RobotCode}
		if app.CorpID != "" {
			identifiers = append(identifiers, app.CorpID)
		}
	case Telegram:
		identifiers = nil
		if app.Secret != "" && !telegramTokenPattern.MatchString(app.Secret) {
			return inputerror.Invalid("bot.telegram_token_invalid")
		}
	}
	for _, identifier := range identifiers {
		if (required || identifier != "") && !identifierPattern.MatchString(identifier) {
			return inputerror.Invalid("bot.app_id_invalid")
		}
	}
	if required && app.Secret == "" {
		return inputerror.Invalid("bot.secret_required")
	}
	return validateGroups(config.Platform, app.Groups)
}

func validateGroups(platform string, groups []Group) error {
	if len(groups) > MaxGroups {
		return inputerror.Invalid("bot.groups_too_many")
	}
	for _, group := range groups {
		if group.ID == "" || len(group.ID) > maxFieldLength || strings.ContainsAny(group.ID, "\r\n\t ") || len([]rune(group.Name)) > maxNameLength {
			return inputerror.Invalid("bot.group_invalid")
		}
		if platform == Telegram && !telegramChatPattern.MatchString(group.ID) {
			return inputerror.Invalid("bot.group_invalid")
		}
	}
	return nil
}

// KeepSecrets 把页面留空的密钥和群机器人地址补成已保存的值。平台不能改；换了应用后必须重新填写密钥，
// 换了群机器人地址后不沿用旧的加签密钥。
func KeepSecrets(input, previous Config) (Config, error) {
	if previous.Platform != "" && input.Platform != previous.Platform {
		return input, inputerror.Invalid("bot.platform_immutable")
	}
	if input.Webhook.URL == "" {
		input.Webhook.URL = previous.Webhook.URL
	}
	if input.Webhook.Secret == "" && input.Webhook.URL == previous.Webhook.URL {
		input.Webhook.Secret = previous.Webhook.Secret
	}
	if input.App.Secret == "" && previous.App.Secret != "" {
		if appIdentity(input) != appIdentity(previous) {
			return input, inputerror.Invalid("bot.secret_reenter")
		}
		input.App.Secret = previous.App.Secret
	}
	return input, nil
}

// Public 返回可以给页面看的配置。
func Public(config Config) PublicConfig {
	app := config.App
	groups := app.Groups
	if groups == nil {
		groups = []Group{}
	}
	return PublicConfig{
		Platform: config.Platform,
		Webhook:  PublicWebhook{Enabled: config.Webhook.Enabled, HasURL: config.Webhook.URL != "", HasSecret: config.Webhook.Secret != ""},
		App: PublicApp{Enabled: app.Enabled, AppID: app.AppID, CorpID: app.CorpID, AgentID: app.AgentID, RobotCode: app.RobotCode,
			HasSecret: app.Secret != "", IdentitySourceID: app.IdentitySourceID, PrivateMessage: app.PrivateMessage, Groups: groups},
	}
}

// Targets 展开一条配置要发到的地方：启用了哪种就有哪种，都启用就都有。私信的人由调用方另外给出。
func Targets(config Config) []Target {
	targets := make([]Target, 0, len(config.App.Groups)+1)
	if config.Webhook.Enabled && config.Webhook.URL != "" {
		targets = append(targets, Target{Kind: TargetWebhook})
	}
	if config.App.Enabled {
		for _, group := range config.App.Groups {
			targets = append(targets, Target{Kind: TargetGroup, ID: group.ID, Name: group.Name})
		}
	}
	return targets
}

// appIdentity 是应用的标识：换了它就是另一个应用。
func appIdentity(config Config) string {
	return strings.Join([]string{config.Platform, config.App.AppID, config.App.CorpID, config.App.AgentID}, "\x00")
}

// UserScope 是平台用户编号的适用范围：飞书、Lark 的用户编号每个应用不同，企业微信、钉钉全企业相同。
// 同一范围内查到的用户编号可以共用。
func UserScope(config Config) string {
	switch config.Platform {
	case WeCom:
		return config.App.CorpID
	case DingTalk:
		if config.App.CorpID != "" {
			return config.App.CorpID
		}
	}
	return config.App.AppID
}

// TargetKey 是目的地的稳定标识，用来去重、限速和核对配置有没有换过目的地；不含地址和密钥原文，改群名不影响。
func TargetKey(config Config, target Target) string {
	identity := appIdentity(config)
	switch target.Kind {
	case TargetWebhook:
		identity = config.Webhook.URL
	case TargetUser:
		identity = config.Platform + "\x00" + UserScope(config)
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{target.Kind, identity, target.ID}, "\x00")))
	return target.Kind + ":" + hex.EncodeToString(sum[:20])
}

// IsGroupBotURL 判断一个地址是不是平台的群机器人地址。通用 Webhook 发的是本项目的 JSON，平台不认，不能填这类地址。
func IsGroupBotURL(address string) bool {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return false
	}
	for _, endpoint := range webhookEndpoints {
		if strings.EqualFold(parsed.Hostname(), endpoint.host) && strings.HasPrefix(parsed.Path, endpoint.path) {
			return true
		}
	}
	return false
}
