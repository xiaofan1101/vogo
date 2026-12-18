package credential

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	systemconfig "vogo/internal/service/system/config"
)

// PasswordMaxAgeDaysTx 返回后台账号本地密码的有效天数（security.password.maxAgeDays）；0 表示不过期。
func PasswordMaxAgeDaysTx(ctx context.Context, tx gdb.TX, tenantId string) int {
	return max(0, systemconfig.Config().RuntimeIntForTenantTx(ctx, tx, tenantId, systemconfig.PasswordMaxAgeDaysKey, 0))
}

// AdminPasswordExpired 判断后台账号的本地密码是否超过有效天数：只对本地密码账号生效，企业身份源账号没有本地密码；
// 有效天数为 0 或没有设置时间时不过期。过期的账号与首次改密一样，登录后只能先修改密码。
func AdminPasswordExpired(changedAt *gtime.Time, localLoginEnabled bool, identitySourceId int64, maxAgeDays int, now time.Time) bool {
	if maxAgeDays <= 0 || changedAt == nil || !localLoginEnabled || identitySourceId != 0 {
		return false
	}
	return !now.Before(changedAt.Time.Add(time.Duration(maxAgeDays) * 24 * time.Hour))
}

// AdminPasswordExpiredTx 读取租户的有效天数后判断后台账号的本地密码是否过期。
func AdminPasswordExpiredTx(ctx context.Context, tx gdb.TX, tenantId string, changedAt *gtime.Time, localLoginEnabled bool, identitySourceId int64) bool {
	return AdminPasswordExpired(changedAt, localLoginEnabled, identitySourceId, PasswordMaxAgeDaysTx(ctx, tx, tenantId), time.Now())
}

// HasLocalPassword 判断后台账号是否用本地密码登录：企业身份源账号和关闭本地登录的账号没有可复核的本地密码。
func HasLocalPassword(identitySourceId int64, localLoginEnabled bool) bool {
	return identitySourceId == 0 && localLoginEnabled
}
