package v1

type Item struct {
	Id           int64  `json:"id,string"`
	RuleId       int64  `json:"ruleId,string"`
	RuleName     string `json:"ruleName"`
	JobId        int64  `json:"jobId,string"`
	JobCode      string `json:"jobCode"`
	JobName      string `json:"jobName"`
	ExecutionId  int64  `json:"executionId,string"`
	EventType    string `json:"eventType"`
	Channel      string `json:"channel"`
	Receiver     string `json:"receiver"`
	Status       string `json:"status"`
	RetryCount   int    `json:"retryCount"`
	ScheduledAt  string `json:"scheduledAt"`
	SentAt       string `json:"sentAt"`
	ErrorMessage string `json:"errorMessage"`
	CreatedAt    string `json:"createdAt"`
}
