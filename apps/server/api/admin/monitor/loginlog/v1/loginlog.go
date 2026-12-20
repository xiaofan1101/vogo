package v1

// Item 登录日志项
type Item struct {
	AlertReason string `json:"alertReason"`
	Id          int64  `json:"id,string"`
	Username    string `json:"username"`
	Ip          string `json:"ip"`
	Location    string `json:"location"`
	Browser     string `json:"browser"`
	Os          string `json:"os"`
	Status      int    `json:"status"`
	Msg         string `json:"msg"`
	LoginTime   string `json:"loginTime"`
}
