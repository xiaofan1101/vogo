package identity

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 同步预览编号不存在（传错或已被应用、清理）时，应用预览要提示「预览不存在」。
// 修复前查询预览把数据库的「没有行」原样返回，接口报 500「系统内部错误」。
func TestIdentityApplyReportsMissingPreviewPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		err := IdentitySource().Apply(ctx, snowflake.GenID())
		return bizfixture.ExpectClientError(err, "identity.preview_not_found")
	})
}

// 撤销不存在的身份绑定同样提示「身份记录不存在」，不报 500。
func TestIdentityRevokeReportsMissingIdentityPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		err := IdentitySource().Revoke(ctx, snowflake.GenID())
		return bizfixture.ExpectClientError(err, "identity.record_not_found")
	})
}
