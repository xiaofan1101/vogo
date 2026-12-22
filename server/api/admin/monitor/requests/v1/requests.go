package v1

type MonitorRequestTrendItem struct {
	At           string  `json:"at"`
	RequestCount int64   `json:"requestCount"`
	ErrorCount   int64   `json:"errorCount"`
	ErrorRate    float64 `json:"errorRate"`
	AverageMs    float64 `json:"averageMs"`
	P95Ms        float64 `json:"p95Ms"`
}

type MonitorModuleItem struct {
	Module       string  `json:"module"`
	RequestCount int64   `json:"requestCount"`
	ErrorCount   int64   `json:"errorCount"`
	ErrorRate    float64 `json:"errorRate"`
	AverageMs    float64 `json:"averageMs"`
	P95Ms        float64 `json:"p95Ms"`
}

type MonitorSlowRouteItem struct {
	Method       string  `json:"method"`
	Route        string  `json:"route"`
	RequestCount int64   `json:"requestCount"`
	SlowCount    int64   `json:"slowCount"`
	AverageMs    float64 `json:"averageMs"`
	MaximumMs    int64   `json:"maximumMs"`
	P95Ms        float64 `json:"p95Ms"`
}
