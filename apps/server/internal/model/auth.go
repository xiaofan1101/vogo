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
	RefreshToken       string
	RefreshMaxAge      int
	SingleSessionOnly  bool
	MustChangePassword bool
	SessionID          string
	SessionVersion     int64
}
