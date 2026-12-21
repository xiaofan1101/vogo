package v1

type Item struct {
	Id             int64  `json:"id,string"`
	AppId          int64  `json:"appId,string"`
	Name           string `json:"name"`
	TokenKey       string `json:"tokenKey"`
	Status         int    `json:"status"`
	State          string `json:"state"`
	ExpiresAt      string `json:"expiresAt"`
	LastUsedAt     string `json:"lastUsedAt"`
	CreatedAt      string `json:"createdAt"`
	IssuedByMember bool   `json:"issuedByMember"`
	Remark         string `json:"remark"`
}
