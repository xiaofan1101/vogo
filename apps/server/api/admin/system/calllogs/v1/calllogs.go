package v1

type Item struct {
	Id         int64  `json:"id,string"`
	AppId      int64  `json:"appId,string"`
	AppName    string `json:"appName"`
	TokenKey   string `json:"tokenKey"`
	ApiCode    string `json:"apiCode"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	ClientIp   string `json:"clientIp"`
	UserAgent  string `json:"userAgent"`
	HttpStatus int    `json:"httpStatus"`
	Result     string `json:"result"`
	Reason     string `json:"reason"`
	DurationMs int    `json:"durationMs"`
	TraceId    string `json:"traceId"`
	CreatedAt  string `json:"createdAt"`
}

type UsageItem struct {
	StatDate      string `json:"statDate"`
	AppId         int64  `json:"appId,string"`
	ApiCode       string `json:"apiCode"`
	Total         int64  `json:"total"`
	Ok            int64  `json:"ok"`
	Denied        int64  `json:"denied"`
	Limited       int64  `json:"limited"`
	Error         int64  `json:"error"`
	AvgDurationMs int64  `json:"avgDurationMs"`
}
