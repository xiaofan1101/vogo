package member

import (
	"github.com/gogf/gf/v2/frame/g"
)

type OAuthConfigBody struct {
	PrimaryAppID      string `json:"primaryAppId" v:"max-length:256#member.oauth_primary_app_id_too_long"`
	ID                int64  `json:"id"`
	Provider          string `json:"provider" v:"required|in:wechat_open,wechat_mp,qq,douyin,alipay,github,google,apple#member.oauth_provider_required|member.oauth_provider_invalid"`
	Name              string `json:"name" v:"max-length:100#member.oauth_name_too_long"`
	Mode              string `json:"mode" v:"in:platform,custom,disabled#member.oauth_mode_invalid"`
	PlatformAppID     int64  `json:"platformAppId" v:"min:0#member.oauth_platform_app_invalid"`
	ClientID          string `json:"clientId" v:"max-length:256#member.oauth_client_id_too_long"`
	ClientSecret      string `json:"clientSecret" v:"max-length:16384#member.oauth_client_secret_too_long"`
	TeamID            string `json:"teamId" v:"max-length:128#member.oauth_team_id_too_long"`
	KeyID             string `json:"keyId" v:"max-length:128#member.oauth_key_id_too_long"`
	PrivateKey        string `json:"privateKey" v:"max-length:16384#member.oauth_private_key_too_long"`
	PublicKey         string `json:"publicKey" v:"max-length:16384#member.oauth_public_key_too_long"`
	SubjectType       string `json:"subjectType" v:"in:openid,open_id,user_id,sub,id#member.oauth_subject_type_invalid"`
	Status            int    `json:"status" v:"required|in:1,2#common.status_required|common.status_invalid"`
	AllowRegistration bool   `json:"allowRegistration"`
	MigrationDays     int    `json:"migrationDays" v:"min:0|max:30#member.oauth_migration_days_invalid|member.oauth_migration_days_invalid"`
	Version           int64  `json:"version" v:"min:0#member.oauth_version_invalid"`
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
	AppID    int64  `json:"appId" v:"required|min:1#member.oauth_app_required|member.oauth_app_required"`
	TenantID string `json:"tenantId" v:"required|max-length:100#common.tenant_id_required|member.oauth_tenant_id_too_long"`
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
	AllowedPrefixes       []string `json:"allowedPrefixes" v:"max-length:50|foreach|length:0,5#member.sms_prefixes_too_many||member.sms_prefix_invalid"`
	HourLimit             int      `json:"hourLimit"`
	DayLimit              int      `json:"dayLimit"`
	TenantDayLimit        int      `json:"tenantDayLimit"`
	CodeExpireMinutes     int      `json:"codeExpireMinutes" v:"required|min:1|max:30#member.sms_code_expire_required|member.sms_code_expire_invalid|member.sms_code_expire_invalid" dc:"验证码有效期（分钟），1–30，默认5"`
	MaxAttempts           int      `json:"maxAttempts" v:"required|min:1|max:10#member.sms_max_attempts_required|member.sms_max_attempts_invalid|member.sms_max_attempts_invalid" dc:"每条验证码最多验证次数，1–10，默认5"`
	ResendIntervalSeconds int      `json:"resendIntervalSeconds" v:"required|min:30|max:300#member.sms_resend_interval_required|member.sms_resend_interval_invalid|member.sms_resend_interval_invalid" dc:"同一手机号重发间隔（秒），30–300，默认60"`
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
	ID     int64 `json:"id" v:"required|min:1#member.oauth_revocation_required|member.oauth_revocation_required"`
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
	ID       int64 `json:"id,string"`
	Attempts int   `json:"attempts"`
	// ErrorCode 是失败分类编码，Error 是按请求语言翻译的失败说明。
	ErrorCode string `json:"errorCode"`
	Error     string `json:"error"`
}
