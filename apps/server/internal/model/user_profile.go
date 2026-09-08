package model

type CurrentUserProfile struct {
	IdentitySourceId int64
	UserId           int64
	Username         string
	RealName         string
	Avatar           string
	Email            string
	Phone            string
	Gender           int
}

type UpdateCurrentUserProfileInput struct {
	RealName string
	Avatar   string
	Email    string
	Phone    string
	Gender   int
}

type NotificationPreferences struct {
	AccountSecurity bool `json:"accountSecurity"`
	SystemMessage   bool `json:"systemMessage"`
	TodoTask        bool `json:"todoTask"`
}
