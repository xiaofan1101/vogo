package jobcenter

const (
	StatusDisabled = "disabled"
	StatusEnabled  = "enabled"

	ScheduleTypeCron          = "cron"
	ScheduleTypeFixedInterval = "fixed_interval"
	ScheduleTypeFixedDelay    = "fixed_delay"
	ScheduleTypeNone          = "none"

	MisfirePolicyIgnore   = "ignore"
	MisfirePolicyFireOnce = "fire_once"
	MisfirePolicyCatchUp  = "catch_up"

	ExecutionStatusQueued      = "queued"
	ExecutionStatusDispatching = "dispatching"
	ExecutionStatusRunning     = "running"
	ExecutionStatusSucceeded   = "succeeded"
	ExecutionStatusFailed      = "failed"
	ExecutionStatusTimedOut    = "timed_out"
	ExecutionStatusCancelling  = "cancelling"
	ExecutionStatusCancelled   = "cancelled"
	ExecutionStatusSkipped     = "skipped"
)
