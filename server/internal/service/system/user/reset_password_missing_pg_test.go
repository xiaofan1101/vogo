package user

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 账号编号不存在（传错或刚被别人删掉）时，重置密码要提示「用户不存在」。
// 修复前检查本地密码的查询把数据库的「没有行」原样返回，接口报 500「系统内部错误」。
func TestUserResetPasswordReportsMissingUserPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		err := Default().ResetPassword(ctx, []int64{snowflake.GenID()}, "Missing-Target-9274!", "")
		return bizfixture.ExpectClientError(err, "user.not_found")
	})
}
