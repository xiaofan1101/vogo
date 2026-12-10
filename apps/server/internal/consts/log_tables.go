package consts

// LogTables 是日志和按日志对待的记录、流水：凡是记下「已经发生的事」、只往里追加、事后拿来追查的数据，不管名字叫不叫日志。
// 它们谁都删不掉：没有删除、清空接口，不进回收站，备份恢复不改动（流水见 LedgerTables）；只由系统按保留天数清理，
// 保留天数不能调到默认值以下。
var LogTables = []string{
	// 日志
	"sys_log", "sys_login_log", "tenant_member_login_log", "sys_cron_log", "sms_send_log", "job_log_chunk",
	// 按日志对待的记录：任务执行记录及其分片和尝试、任务告警事件、监控告警投递、通知投递、流程事件、配置变更记录、
	// 会员身份事件、身份源同步记录及明细、监控告警事件
	"job_execution", "job_execution_shard", "job_execution_attempt", "job_alert_event", "monitor_alert_delivery",
	"notification_delivery", "flow_event", "sys_config_change", "tenant_member_identity_event", "admin_identity_sync_run",
	"admin_identity_sync_item", "monitor_alert_incident",
	// 流水
	"tenant_member_points_log", "tenant_member_balance_log", "tenant_member_checkin",
}

// LedgerTables 是 LogTables 里的流水：积分流水、资金流水、签到记录。它们和会员表上的积分、余额要对得上：同租户恢复时流水和
// 会员当前的积分、余额都不回滚；恢复成新租户时连同会员一起复制过去，新租户的积分、余额和流水照样对得上。
var LedgerTables = []string{"tenant_member_points_log", "tenant_member_balance_log", "tenant_member_checkin"}
