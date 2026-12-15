package role

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 角色编号不存在（传错或刚被别人删掉）时，启用停用要提示「角色不存在」。
// 修复前这条提示用了通用错误码，接口把它当内部错误，返回 500「系统内部错误」。
func TestRoleStatusReportsMissingRolePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		err := Role().SetStatus(ctx, []int64{snowflake.GenID()}, consts.StatusDisabled)
		return bizfixture.ExpectClientError(err, "role.not_found")
	})
}

// 删除不存在的角色同样提示「角色不存在」，不报 500。
func TestRoleDeleteReportsMissingRolePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		err := Role().Delete(ctx, []int64{snowflake.GenID()})
		return bizfixture.ExpectClientError(err, "role.not_found")
	})
}

// 预览数据范围时选的账号不存在，按「账号不可用」拒绝，不报 500。
func TestRoleScopePreviewReportsMissingUserPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		_, err := Role().ScopePreview(ctx, model.RoleScopePreviewInput{UserId: snowflake.GenID(), DataScope: systemaccess.DataScopeAll})
		return bizfixture.ExpectClientError(err, "role.preview_user_unavailable")
	})
}
