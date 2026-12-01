package model

type LoginInput struct {
	// ExternalIdentityID is set only after server-side enterprise authentication.
	ExternalIdentityID int64 `json:"-"`
	Username           string
	Password           string
	TenantID           string
}

type LoginOutput struct {
	UserID             int64
	TenantID           string
	Username           string
	RealName           string
	Avatar             string
	Roles              []string
	AccessToken        string
	SessionMaxAge      int // 访问令牌与服务端在线会话共用的有效秒数
	SingleSessionOnly  bool
	MustChangePassword bool
	SessionID          string
	SessionVersion     int64
}
