package agentmanager

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	agentmodel "vogo/internal/model/agentmanager"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
)

// 在线连接列表能看到本租户所有 Agent 的连接地址和证书指纹，只给「全部数据」范围的操作人：按部门范围的操作人被拒绝、
// 拿不到任何连接；换成全部数据范围后能列出连接。防的是只按菜单权限放行，部门管理员也能看到全租户的连接。
func TestConnectionSnapshotsRequireAllDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		service := New()
		identity := agentmodel.Identity{TenantId: consts.DefaultTenantId, AgentType: agentmodel.AgentTypeTask, AgentId: "scope-agent"}
		service.registry.Put(newConnection(nil, identity, agentmodel.ChannelControl, "scope-connection", "10.0.0.9:1", 1))

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, nil); err != nil {
			return err
		}
		snapshots, err := service.ConnectionSnapshots(ctx, consts.DefaultTenantId)
		if gerror.Code(err).Code() != consts.CodeNoPermission || len(snapshots) != 0 {
			t.Errorf("a department-scoped operator got %d connections (err=%v), want a no-permission error", len(snapshots), err)
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		snapshots, err = service.ConnectionSnapshots(ctx, consts.DefaultTenantId)
		if err != nil {
			return fmt.Errorf("an all-data operator was rejected: %w", err)
		}
		if len(snapshots) != 1 || snapshots[0].AgentId != identity.AgentId {
			t.Errorf("an all-data operator must see the live connection, got %+v", snapshots)
		}
		return nil
	})
}
