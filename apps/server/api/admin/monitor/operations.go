package monitor

type MonitorRangeParams struct {
	Range string `json:"range" d:"24h" v:"in:1h,24h,7d,30d#monitor.range_invalid"`
}
