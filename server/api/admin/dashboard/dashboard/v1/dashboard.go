package v1

// Overview 概览统计
type Overview struct {
	Scope           string `json:"scope"`
	TenantTotal     *int   `json:"tenantTotal,omitempty"`
	UserTotal       int    `json:"userTotal"`
	OnlineCount     int    `json:"onlineCount"`
	TodayLoginCount int    `json:"todayLoginCount"`
}

// Trend 趋势数据
type Trend struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}
