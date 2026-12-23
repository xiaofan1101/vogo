package v1

type AlertIncidentActionParams struct {
	Id int64 `json:"id" v:"required#monitor.incident_id_required"`
}

type MonitorAlertIncidentItem struct {
	Id              int64                      `json:"id,string"`
	RuleId          int64                      `json:"ruleId,string"`
	RuleName        string                     `json:"ruleName"`
	Metric          string                     `json:"metric"`
	Status          string                     `json:"status"`
	CurrentValue    float64                    `json:"currentValue"`
	ThresholdValue  float64                    `json:"thresholdValue"`
	StartedAt       string                     `json:"startedAt"`
	LastSeenAt      string                     `json:"lastSeenAt"`
	AcknowledgedBy  int64                      `json:"acknowledgedBy,string"`
	AcknowledgedAt  string                     `json:"acknowledgedAt"`
	ResolvedBy      int64                      `json:"resolvedBy,string"`
	ResolvedAt      string                     `json:"resolvedAt"`
	OccurrenceCount int                        `json:"occurrenceCount"`
	Summary         string                     `json:"summary"`
	CreatedAt       string                     `json:"createdAt"`
	UpdatedAt       string                     `json:"updatedAt"`
	Deliveries      []MonitorAlertDeliveryItem `json:"deliveries"`
}

type MonitorAlertDeliveryItem struct {
	Id             int64  `json:"id,string"`
	Kind           string `json:"kind" dc:"firing 告警，resolved 恢复"`
	Channel        string `json:"channel"`
	ReceiverMasked string `json:"receiverMasked"`
	Status         string `json:"status"`
	RetryCount     int    `json:"retryCount"`
	ScheduledAt    string `json:"scheduledAt"`
	SentAt         string `json:"sentAt"`
	Error          string `json:"error"`
}
