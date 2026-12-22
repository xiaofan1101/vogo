package member

type OAuthConfigBody struct {
	PrimaryAppID string `json:"primaryAppId" v:"max-length:256#member.oauth_primary_app_id_too_long"`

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
