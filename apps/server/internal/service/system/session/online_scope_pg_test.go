package session

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
)

// 在线用户列表按操作人的数据范围只留能管的账号的会话：仅本人只看到自己；本部门看不到下级部门的人；本部门及以下
// 连下级部门一起看到；部门外的人一律看不到。同一账号的多个会话都保留。防的是数据范围受限的管理员借在线列表看到
// （进而踢出）范围外账号的会话。
func TestOnlineListFollowsTheActorDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, parent); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{DeptId: child}).Update(); err != nil {
			return err
		}
		outsider, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0)
		if err != nil {
			return err
		}
		items := []model.OnlineItem{{UserId: f.Actor, UserAgent: "desktop"}, {UserId: f.Actor, UserAgent: "phone"}, {UserId: f.User}, {UserId: outsider}}
		for _, tc := range []struct {
			name  string
			scope int
			want  []int64
		}{
			{"self", systemaccess.DataScopeSelf, []int64{f.Actor, f.Actor}},
			{"dept", systemaccess.DataScopeDept, []int64{f.Actor, f.Actor}},
			{"dept and children", systemaccess.DataScopeDeptAndChildren, []int64{f.Actor, f.Actor, f.User}},
			{"all", systemaccess.DataScopeAll, []int64{f.Actor, f.Actor, f.User, outsider}},
		} {
			if err := bizfixture.SetActorPermissions(ctx, tx, f, tc.scope, nil); err != nil {
				return err
			}
			visible, err := visibleOnlineItems(ctx, consts.DefaultTenantId, items)
			if err != nil {
				return fmt.Errorf("%s: %w", tc.name, err)
			}
			got := make([]int64, 0, len(visible))
			for _, item := range visible {
				got = append(got, item.UserId)
			}
			if !slices.Equal(got, tc.want) {
				return fmt.Errorf("data scope %s shows sessions of %v, want %v", tc.name, got, tc.want)
			}
		}
		return nil
	})
}
