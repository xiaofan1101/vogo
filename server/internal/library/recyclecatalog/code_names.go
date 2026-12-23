package recyclecatalog

import "strings"

// 存代码的展示列里每个代码对应的名称编码，用词与各自列表页一致。
var (
	agentTypeNames           = codeNames("recycle.agent_type_", "task")
	routeStrategyNames       = codeNames("recycle.route_strategy_", "first", "last", "round_robin", "random", "consistent_hash", "lfu", "lru", "failover", "busyover", "sharding_broadcast")
	dependencyConditionNames = codeNames("recycle.dependency_condition_", "success", "failure", "completed")
	alertChannelNames        = codeNames("queue_ops.channel_", "inbox", "email", "webhook", "bot")
	alertMetricNames         = codeNames("monitor.metric_name_", "request.error_rate", "request.p95_ms", "host.cpu_percent", "host.memory_percent", "host.disk_percent",
		"database.available", "redis.available", "telemetry.dropped", "cron.failed_count", "queue.backlog_seconds", "agent.offline_seconds", "job.queue_wait_seconds")
	storageDriverNames = codeNames("export_value.storage_driver.", "local", "s3", "minio", "oss", "cos", "us3")
)

// codeNames 按前缀拼出每个代码的名称编码；编码里的点是分段符，代码里的点换成下划线。
func codeNames(prefix string, codes ...string) map[string]string {
	names := make(map[string]string, len(codes))
	for _, code := range codes {
		names[code] = prefix + strings.ReplaceAll(code, ".", "_")
	}
	return names
}
