package member

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OAuthConfigBody struct {
	PrimaryAppID      string `json:"primaryAppId" v:"max-length:256"`
	ID                int64  `json:"id"`
	Provider          string `json:"provider" v:"required|in:wechat_open,wechat_mp,qq,douyin,alipay,github,google,apple"`
	Name              string `json:"name" v:"max-length:100"`
	Mode              string `json:"mode" v:"in:platform,custom,disabled"`
	PlatformAppID     int64  `json:"platformAppId" v:"min:0"`
	ClientID          string `json:"clientId" v:"max-length:256"`
	ClientSecret      string `json:"clientSecret" v:"max-length:16384"`
	TeamID            string `json:"teamId" v:"max-length:128"`
	KeyID             string `json:"keyId" v:"max-length:128"`
	PrivateKey        string `json:"privateKey" v:"max-length:16384"`
	PublicKey         string `json:"publicKey" v:"max-length:16384"`
	SubjectType       string `json:"subjectType" v:"in:openid,open_id,user_id,sub,id"`
	Status            int    `json:"status" v:"required|in:1,2"`
	AllowRegistration bool   `json:"allowRegistration"`
	MigrationDays     int    `json:"migrationDays" v:"min:0|max:30"`
	Version           int64  `json:"version" v:"min:0"`
}
type OAuthListRes struct {
	Items []OAuthConfigItem `json:"items"`
}
type OAuthSaveRes struct {
	ID int64 `json:"id,string"`
}
type OAuthEmptyRes struct{}
type OAuthListReq struct {
	g.Meta `path:"/oauth/providers" method:"get" tags:"会员登录配置"`
}
type OAuthSaveReq struct {
	g.Meta `path:"/oauth/providers/save" method:"post" tags:"会员登录配置"`
	OAuthConfigBody
}
type OAuthPlatformListReq struct {
	g.Meta `path:"/oauth/platform/apps" method:"get" tags:"会员登录配置"`
}
type OAuthPlatformSaveReq struct {
	g.Meta `path:"/oauth/platform/apps/save" method:"post" tags:"会员登录配置"`
	OAuthConfigBody
}
type OAuthAvailableReq struct {
	g.Meta `path:"/oauth/platform/available" method:"get" tags:"会员登录配置"`
}
type OAuthGrantReq struct {
	g.Meta   `path:"/oauth/platform/grant" method:"post" tags:"会员登录配置"`
	AppID    int64  `json:"appId" v:"required|min:1"`
	TenantID string `json:"tenantId" v:"required|max-length:100"`
	Enabled  bool   `json:"enabled"`
}
type OAuthSMSConfigReq struct {
	g.Meta `path:"/sms-login/config" method:"get" tags:"会员登录配置"`
}
type OAuthSMSConfig struct {
	Enabled               bool     `json:"enabled"`
	AllowRegistration     bool     `json:"allowRegistration"`
	TemplateID            int64    `json:"templateId,string"`
	Version               int64    `json:"version"`
	AllowedPrefixes       []string `json:"allowedPrefixes" v:"max-length:50|foreach|length:0,5#手机号国家区号最多50个||手机号国家区号格式无效"`
	HourLimit             int      `json:"hourLimit"`
	DayLimit              int      `json:"dayLimit"`
	TenantDayLimit        int      `json:"tenantDayLimit"`
	CodeExpireMinutes     int      `json:"codeExpireMinutes" v:"required|min:1|max:30" dc:"验证码有效期（分钟），1–30，默认5"`
	MaxAttempts           int      `json:"maxAttempts" v:"required|min:1|max:10" dc:"每条验证码最多验证次数，1–10，默认5"`
	ResendIntervalSeconds int      `json:"resendIntervalSeconds" v:"required|min:30|max:300" dc:"同一手机号重发间隔（秒），30–300，默认60"`
}
type OAuthSMSSaveReq struct {
	g.Meta `path:"/sms-login/config/save" method:"post" tags:"会员登录配置"`
	OAuthSMSConfig
}
type OAuthSMSConfigRes = OAuthSMSConfig

type OAuthHealthReq struct {
	g.Meta `path:"/oauth/health" method:"get" tags:"会员登录配置"`
}
type OAuthHealthRes struct {
	OrphanCredentials int               `json:"orphanCredentials"`
	FailedRevocations []OAuthRevokeItem `json:"failedRevocations"`
}

type OAuthRetryRevokeReq struct {
	g.Meta `path:"/oauth/revoke/retry" method:"post" tags:"会员登录配置"`
	ID     int64 `json:"id" v:"required|min:1"`
}

type OAuthConfigItem struct {
	EventURL          string   `json:"eventUrl"`
	PrimaryAppID      string   `json:"primaryAppId"`
	ID                int64    `json:"id,string"`
	Provider          string   `json:"provider"`
	Name              string   `json:"name"`
	Mode              string   `json:"mode"`
	PlatformAppID     int64    `json:"platformAppId,string"`
	ClientID          string   `json:"clientId"`
	CallbackURL       string   `json:"callbackUrl"`
	TeamID            string   `json:"teamId"`
	KeyID             string   `json:"keyId"`
	SubjectType       string   `json:"subjectType"`
	Status            int      `json:"status"`
	Version           int64    `json:"version"`
	Configured        bool     `json:"configured"`
	AllowRegistration bool     `json:"allowRegistration"`
	Primary           bool     `json:"primary"`
	MigrationUntil    string   `json:"migrationUntil"`
	Scenes            []string `json:"scenes"`
}

type OAuthRevokeItem struct {
	ID        int64  `json:"id,string"`
	Attempts  int    `json:"attempts"`
	ErrorCode string `json:"errorCode"`
}
