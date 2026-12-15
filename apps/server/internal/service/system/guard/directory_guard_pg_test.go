package guard

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 编辑账号时账号已不存在（传错或刚被别人删掉），检查目录资料要提示「用户不存在」，不能把数据库的「没有行」交给接口报 500。
func TestDirectoryProfileGuardReportsMissingUserPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		err := EnsureDirectoryProfileTx(ctx, tx, consts.DefaultTenantId, snowflake.GenID(), "姓名", "", "", nil)
		return bizfixture.ExpectClientError(err, "user.not_found")
	})
}
