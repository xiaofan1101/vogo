package consts

// LogTables 是各类日志的表：操作日志、后台登录日志、会员登录日志、系统任务日志、短信发送日志、任务中心执行日志。
// 日志谁都删不掉：没有删除、清空接口，不进回收站，备份恢复不改动；只由系统按保留天数清理，保留天数不能调到默认值以下。
var LogTables = []string{"sys_log", "sys_login_log", "tenant_member_login_log", "sys_cron_log", "sms_send_log", "job_log_chunk"}
