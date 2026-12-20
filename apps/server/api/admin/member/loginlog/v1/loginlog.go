package v1

type Item struct {
	Id        int64  `json:"id,string"`
	MemberId  int64  `json:"memberId,string"`
	Username  string `json:"username"`
	Ip        string `json:"ip"`
	UserAgent string `json:"userAgent"`
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	CreatedAt string `json:"createdAt"`
}
