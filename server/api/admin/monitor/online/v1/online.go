package v1

// Item 在线用户项
type Item struct {
	UserId    int64  `json:"userId,string"`
	Username  string `json:"username"`
	RealName  string `json:"realName"`
	Ip        string `json:"ip"`
	Location  string `json:"location"`
	Browser   string `json:"browser"`
	Os        string `json:"os"`
	LoginTime string `json:"loginTime"`
}
