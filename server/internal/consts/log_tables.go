package consts

// LogTables 是日志和按日志对待的记录、流水：凡是记下「已经发生的事」、只往里追加、事后拿来追查的数据，不管名字叫不叫日志。
// 它们谁都删不掉：没有删除、清空接口，不进回收站，备份恢复不改动（不删现有的行，备份里的不再写一遍）；只由系统按保留天数清理，
// 保留天数不能调到默认值以下。
var LogTables = []string{
	// 日志
	"sys_log", "sys_login_log", "tenant_member_login_log", "sys_cron_log", "sms_send_log", "job_log_chunk", "open_api_call_log",
	// 按日志对待的记录：任务执行记录及其分片和尝试、任务告警事件、监控告警投递、通知投递、流程事件、配置变更记录、
	// 会员身份事件、身份源同步记录及明细、监控告警事件
	"job_execution", "job_execution_shard", "job_execution_attempt", "job_alert_event", "monitor_alert_delivery",
	"notification_delivery", "bot_message", "flow_event", "sys_config_change", "tenant_member_identity_event", "admin_identity_sync_run",
	"admin_identity_sync_item", "monitor_alert_incident",
	// 流水
	"tenant_member_points_log", "tenant_member_balance_log", "tenant_member_checkin",
}

// MemberTables 是会员数据：备份恢复回原租户时整体不回滚，保持恢复前的现状（2026-12-15 维护人定）。不删现有的行，备份里的也不写回，
// 会员资料、积分余额、登录方式和流水都和恢复前一样，互相对得上。共用表里属于会员的行（会员的会话版本、会员短信登录配置、
// 会员头像附件）同样保持现状，见恢复的写回逻辑。shared 下 tenant_member 开头的表都要列在这里，或在仓库规则检查里写明不列的理由。
var MemberTables = []string{
	// 会员本身、等级、分组、会员菜单和分组授权
	"tenant_member", "tenant_member_level", "tenant_member_group", "tenant_member_menu", "tenant_member_group_menu",
	// 会员公告和收件记录
	"tenant_member_notice", "tenant_member_notice_recipient",
	// 流水（也在 LogTables 里）
	"tenant_member_points_log", "tenant_member_balance_log", "tenant_member_checkin",
	// 日志（也在 LogTables 里）
	"tenant_member_login_log", "tenant_member_identity_event",
	// 登录方式：第三方登录配置、第三方绑定、登录手机号、第三方授权撤销任务
	"tenant_member_oauth_provider", "tenant_member_identity", "tenant_member_phone_identity", "tenant_member_oauth_revoke_task",
	// 一次性的登录挑战和许可：第三方登录流程、扫码会话、短信验证码、敏感操作许可
	"tenant_member_oauth_flow", "tenant_member_qr_session", "tenant_member_sms_challenge", "tenant_member_operation_grant",
}
