package dashboard

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
)

// 后台登录日志按天计数（sys_login_daily）：「统计汇总刷新」任务每小时把已结束超过 1 小时的日子（数据库时区，和工作台的
// 日界线一致）数一遍，工作台的 30 天活跃趋势读它，没汇总的日子（今天、刚结束的一天）照旧逐天数登录日志。
// 1000 万档大租户 30 天的登录日志约 290 万行，逐天数一遍约 300 毫秒。
const (
	// loginDailyWindowDays 是往回汇总的天数：活跃趋势从 29 天前画到今天，再多留一天给应用和数据库的日期不一致。
	loginDailyWindowDays = 31
	// LoginDailyRetentionDays 是按天计数的保留天数（运维历史数据清理按它删）：比汇总的天数多一天，不会删了又补算。
	LoginDailyRetentionDays = loginDailyWindowDays + 1
)

// RefreshLoginDailyTx 补算这个租户最近 loginDailyWindowDays 天里已结束超过 1 小时、还没计数的日子；没有登录的日子也写一行 0，
// 读取时按有没有这一行认出这一天已经汇总。已汇总的日子不再重算。
func RefreshLoginDailyTx(ctx context.Context, tx gdb.TX, tenantID string) error {
	_, err := tx.Ctx(ctx).Exec(`
		WITH days AS (
			SELECT ((now() - INTERVAL '1 hour')::date - 1 - n) AS stat_date FROM generate_series(0, $2::int - 1) AS n
		)
		INSERT INTO sys_login_daily (tenant_id, stat_date, login_count)
		SELECT $1::varchar, d.stat_date, (
			SELECT COUNT(*) FROM sys_login_log
			 WHERE tenant_id = $1 AND login_time >= d.stat_date::timestamptz AND login_time < (d.stat_date + 1)::timestamptz
		)
		  FROM days d
		 WHERE NOT EXISTS (SELECT 1 FROM sys_login_daily s WHERE s.tenant_id = $1 AND s.stat_date = d.stat_date)
		ON CONFLICT (tenant_id, stat_date) DO NOTHING`, tenantID, loginDailyWindowDays)
	return err
}
