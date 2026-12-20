package model

type MemberAuthProvider struct {
	ID                int64    `json:"id,string"`
	Provider          string   `json:"provider"`
	Mode              string   `json:"mode"`
	Scenes            []string `json:"scenes"`
	AllowRegistration bool     `json:"allowRegistration"`
	MigrationUntil    string   `json:"migrationUntil,omitempty"`
}
type MemberAuthOptions struct {
	Providers       []MemberAuthProvider `json:"providers"`
	SMS             bool                 `json:"sms"`
	SMSRegistration bool                 `json:"smsRegistration"`
	AllowedPrefixes []string             `json:"allowedPrefixes"`
}
type MemberAuthConfigCreateInput struct {
	PrimaryAppID      string
	Provider          string
	Name              string
	Mode              string
	PlatformAppID     int64
	ClientID          string
	ClientSecret      string
	TeamID            string
	KeyID             string
	PrivateKey        string
	PublicKey         string
	SubjectType       string
	Status            int
	AllowRegistration bool
	MigrationDays     int
	Version           int64
}

type MemberAuthConfigUpdateInput struct {
	ID int64
	MemberAuthConfigCreateInput
}
type MemberAuthConfigItem struct {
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
type MemberSMSConfig struct {
	Enabled               bool     `json:"enabled"`
	AllowRegistration     bool     `json:"allowRegistration"`
	TemplateID            int64    `json:"templateId,string"`
	Version               int64    `json:"version"`
	AllowedPrefixes       []string `json:"allowedPrefixes"`
	HourLimit             int      `json:"hourLimit"`
	DayLimit              int      `json:"dayLimit"`
	TenantDayLimit        int      `json:"tenantDayLimit"`
	CodeExpireMinutes     int      `json:"codeExpireMinutes"`
	MaxAttempts           int      `json:"maxAttempts"`
	ResendIntervalSeconds int      `json:"resendIntervalSeconds"`
}
type MemberAuthStartInput struct {
	Action      string
	ProviderID  int64
	Purpose     string
	Scene       string
	Challenge   string
	Origin      string
	QRSessionID int64
	Auth        MemberPortalAuthenticatedInput
}
type MemberAuthStartOutput struct {
	EntryURL  string `json:"entryUrl"`
	FlowID    int64  `json:"flowId,string"`
	ExpiresIn int    `json:"expiresIn"`
}
type MemberAuthResult struct {
	Status      string `json:"status"`
	AccessToken string `json:"accessToken,omitempty"`
	TenantID    string `json:"tenantId,omitempty"`
	MemberID    int64  `json:"memberId,string,omitempty"`
	Username    string `json:"username,omitempty"`
	Nickname    string `json:"nickname,omitempty"`
	Grant       string `json:"grant,omitempty"`
	FlowID      int64  `json:"flowId,string,omitempty"`
	// Restored 表示这次登录恢复了本人注销的账号。
	Restored bool `json:"restored,omitempty"`
	// MfaTicket 在 Status 为 mfa_required 时返回：会员开启了二次验证，凭它和动态码完成登录。
	MfaTicket string `json:"mfaTicket,omitempty"`
}

// MemberMfaStatus 是会员自己的二次验证状态。
type MemberMfaStatus struct {
	Required          bool
	Enabled           bool
	RecoveryCodesLeft int
}

// MemberMfaSetup 是开始绑定时返回给会员的验证器信息；密钥只在这次响应里出现。
type MemberMfaSetup struct {
	OtpauthURI string
	Secret     string
	Issuer     string
	Account    string
}

// MemberMfaVerifyInput 是会员登录第二步：第一步返回的票据，加 6 位动态码或一个恢复码。
type MemberMfaVerifyInput struct {
	Ticket string
	Code   string
}
type MemberAuthCompleteInput struct {
	Ticket   string
	Verifier string
	Origin   string
	// Confirm 为 true 表示确认首次注册，并已勾选同意《用户协议》《隐私政策》；两个版本是页面展示协议时取得的版本。
	Confirm        bool
	TermsVersion   string
	PrivacyVersion string
	Auth           MemberPortalAuthenticatedInput
}
type MemberIdentityItem struct {
	ID         int64  `json:"id,string"`
	Provider   string `json:"provider"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	ProviderID int64  `json:"providerId,string"`
	Available  bool   `json:"available"`
}
type MemberSecurityInfo struct {
	HasLocalPassword bool                 `json:"hasLocalPassword"`
	PhoneID          int64                `json:"phoneId,string"`
	Phone            string               `json:"phone"`
	Identities       []MemberIdentityItem `json:"identities"`
}
type MemberSMSSendInput struct {
	Action    string
	Phone     string
	Purpose   string
	RequestID string
	Challenge string
	Auth      MemberPortalAuthenticatedInput
}
type MemberSMSSendOutput struct {
	ChallengeID    int64  `json:"challengeId,string"`
	DeliveryStatus string `json:"deliveryStatus"`
	RetryAfter     int    `json:"retryAfter"`
	ExpiresIn      int    `json:"expiresIn"`
}
type MemberSMSVerifyInput struct {
	ChallengeID int64
	Code        string
	Verifier    string
	Auth        MemberPortalAuthenticatedInput
}
type MemberSMSConfirmInput struct {
	ChallengeID int64
	Grant       string
	Verifier    string
	// Confirm 为 true 表示确认首次注册，并已勾选同意《用户协议》《隐私政策》；两个版本是页面展示协议时取得的版本。
	Confirm        bool
	TermsVersion   string
	PrivacyVersion string
	Auth           MemberPortalAuthenticatedInput
}
type MemberCredentialInput struct {
	Verifier         string
	Auth             MemberPortalAuthenticatedInput
	Action           string
	Password         string
	Grant            string
	NewGrant         string
	IdentityID       int64
	PhoneChallengeID int64
	NewPassword      string
	Target           string
}
type MemberQRStartInput struct {
	ProviderID          int64
	PollChallenge       string
	CompletionChallenge string
	Origin              string
	DeviceHint          string
}
type MemberQROutput struct {
	ID          int64  `json:"id,string"`
	ScanURL     string `json:"scanUrl,omitempty"`
	DisplayCode string `json:"displayCode,omitempty"`
	Status      string `json:"status"`
	Origin      string `json:"origin,omitempty"`
	DeviceHint  string `json:"deviceHint,omitempty"`
	ExpiresIn   int    `json:"expiresIn"`
}

type MemberRevokeItem struct {
	ID        int64  `json:"id,string"`
	Attempts  int    `json:"attempts"`
	ErrorCode string `json:"errorCode"`
	// Error 是按请求语言翻译的失败说明。
	Error string `json:"error"`
}
type MemberAuthHealth struct {
	FailedRevocations []MemberRevokeItem `json:"failedRevocations"`
}
