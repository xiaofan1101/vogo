package v1

// AppItem 是开发者自己的一个应用。
type AppItem struct {
	Id                    int64    `json:"id,string"`
	Name                  string   `json:"name"`
	Description           string   `json:"description"`
	Status                string   `json:"status"`
	ApiCodes              []string `json:"apiCodes"`
	ConfigAppName         string   `json:"configAppName"`
	ConfigEnvironmentName string   `json:"configEnvironmentName"`
	NamespaceScopes       []string `json:"namespaceScopes"`
	JobName               string   `json:"jobName"`
	IpAllowlist           []string `json:"ipAllowlist"`
	IpAllowlistRequired   bool     `json:"ipAllowlistRequired"`
	RateLimitPerMinute    int      `json:"rateLimitPerMinute"`
	DailyQuota            int64    `json:"dailyQuota"`
	PendingApiCodes       []string `json:"pendingApiCodes"`
	PendingReason         string   `json:"pendingReason"`
	PendingAt             string   `json:"pendingAt"`
	ReviewRemark          string   `json:"reviewRemark"`
	ReviewedAt            string   `json:"reviewedAt"`
	ActiveTokens          int      `json:"activeTokens"`
	LastUsedAt            string   `json:"lastUsedAt"`
	CreatedAt             string   `json:"createdAt"`
}

type TokenItem struct {
	Id         int64  `json:"id,string"`
	AppId      int64  `json:"appId,string"`
	Name       string `json:"name"`
	TokenKey   string `json:"tokenKey"`
	State      string `json:"state"`
	ExpiresAt  string `json:"expiresAt"`
	LastUsedAt string `json:"lastUsedAt"`
	CreatedAt  string `json:"createdAt"`
	Remark     string `json:"remark"`
}

type DocItem struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	ServiceName string `json:"serviceName"`
	Method      string `json:"method"`
	Path        string `json:"path"`
}

type LogItem struct {
	Id         int64  `json:"id,string"`
	AppId      int64  `json:"appId,string"`
	AppName    string `json:"appName"`
	TokenKey   string `json:"tokenKey"`
	ApiCode    string `json:"apiCode"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	ClientIp   string `json:"clientIp"`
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
