package v1

type AuthCompleteBody struct {
	Ticket         string `json:"ticket" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Verifier       string `json:"verifier" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Confirm        bool   `json:"confirm" dc:"确认首次注册时为 true，表示已勾选同意《用户协议》《隐私政策》"`
	TermsVersion   string `json:"termsVersion" v:"max-length:32#member.terms_version_too_long" dc:"确认注册时必填：页面展示的用户协议版本"`
	PrivacyVersion string `json:"privacyVersion" v:"max-length:32#member.privacy_version_too_long" dc:"确认注册时必填：页面展示的隐私政策版本"`
}

type AuthGrantRes struct {
	Grant string `json:"grant"`
}

type AuthEmptyRes struct{}

type PhoneChangeBody struct {
	Grant       string `json:"grant" v:"required|length:43,43#member_auth.reauthentication_required|member_auth.reauthentication_required"`
	NewGrant    string `json:"newGrant" v:"max-length:43#member_auth.reauthentication_required"`
	ChallengeID int64  `json:"challengeId"`
}

type QRRes struct {
	ID          int64  `json:"id,string"`
	ScanURL     string `json:"scanUrl,omitempty"`
	DisplayCode string `json:"displayCode,omitempty"`
	Status      string `json:"status"`
	Origin      string `json:"origin,omitempty"`
	DeviceHint  string `json:"deviceHint,omitempty"`
	ExpiresIn   int    `json:"expiresIn"`
}

type QRCompleteBody struct {
	ID             int64  `json:"id" v:"required|min:1#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Verifier       string `json:"verifier" v:"required|length:43,43#member_auth.invalid_auth_request|member_auth.invalid_auth_request"`
	Ticket         string `json:"ticket" v:"max-length:43#member_auth.invalid_auth_request"`
	Confirm        bool   `json:"confirm" dc:"确认首次注册时为 true，表示已勾选同意《用户协议》《隐私政策》"`
	TermsVersion   string `json:"termsVersion" v:"max-length:32#member.terms_version_too_long" dc:"确认注册时必填：页面展示的用户协议版本"`
	PrivacyVersion string `json:"privacyVersion" v:"max-length:32#member.privacy_version_too_long" dc:"确认注册时必填：页面展示的隐私政策版本"`
}

type AuthProvider struct {
	ID                int64    `json:"id,string"`
	Provider          string   `json:"provider"`
	Mode              string   `json:"mode"`
	Scenes            []string `json:"scenes"`
	AllowRegistration bool     `json:"allowRegistration"`
	MigrationUntil    string   `json:"migrationUntil,omitempty"`
}

type AuthIdentity struct {
	ID         int64  `json:"id,string"`
	Provider   string `json:"provider"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	ProviderID int64  `json:"providerId,string"`
	Available  bool   `json:"available"`
}

type PageParams struct {
	Page     int `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

type PointsLogItem struct {
	Id         int64  `json:"id,string"`
	ChangeType string `json:"changeType"`
	Points     int64  `json:"points"`
	Balance    int64  `json:"balance"`
	Reason     string `json:"reason"`
	CreatedAt  string `json:"createdAt"`
}

type BalanceLogItem struct {
	Id            int64  `json:"id,string"`
	ChangeType    string `json:"changeType"`
	Amount        int64  `json:"amount"`
	BeforeBalance int64  `json:"beforeBalance"`
	AfterBalance  int64  `json:"afterBalance"`
	BizNo         string `json:"bizNo"`
	Reason        string `json:"reason"`
	CreatedAt     string `json:"createdAt"`
}

type NoticeItem struct {
	Id          int64  `json:"id,string"`
	Title       string `json:"title"`
	Content     string `json:"content"`
	IsRead      bool   `json:"isRead"`
	ReadAt      string `json:"readAt"`
	PublishedAt string `json:"publishedAt"`
}

type MenuItem struct {
	Id       int64  `json:"id,string"`
	Pid      int64  `json:"pid,string"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Icon     string `json:"icon"`
	MenuType string `json:"menuType"`
	External bool   `json:"external"`
	Sort     int    `json:"sort"`
}
