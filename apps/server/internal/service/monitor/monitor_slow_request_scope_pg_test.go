package monitor

import (
	"context"
	"fmt"

	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 修复前服务监控的慢请求明细不套数据范围：只能看本人数据的角色，也能看到全租户其他用户的用户名和访问路径。
// 现在与操作日志列表使用同一个数据范围。
func TestSlowRequestsFollowTheOperationLogDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"monitor:server:view"}); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor, Username: "slow_scope"})
		const threshold = 900000000
		for _, row := range []do.SysLog{
			{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, Username: "slow_scope", Title: "own", Method: "POST", Url: "/own", Status: 1, Duration: threshold + 1},
			{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.User, Username: f.Username, Title: "other", Method: "POST", Url: "/other", Status: 1, Duration: threshold + 2},
		} {
			if _, err := dao.SysLog.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return err
			}
		}
		info, ok := buildSlowRequestInfoTx(ctx, tx, consts.DefaultTenantId, threshold)
		if !ok {
			return fmt.Errorf("slow requests unavailable: %s", info.Message)
		}
		if info.Count != 1 || len(info.Items) != 1 || info.Items[0].Url != "/own" {
			return fmt.Errorf("a self-scoped viewer must only see their own slow requests, got count=%d items=%+v", info.Count, info.Items)
		}
		return nil
	})
}
