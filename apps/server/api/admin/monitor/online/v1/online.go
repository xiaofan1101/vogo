package v1

// Item 在线用户项
type Item struct {
	UserId    int64  `json:"userId,string"`
	Username  string `json:"username"`
	RealName  string `json:"realName"`
	Ip        string `json:"ip"`
	UserAgent string `json:"userAgent"`
	LoginTime string `json:"loginTime"`
}
