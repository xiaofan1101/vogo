package auditlog

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/operlog"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 租户详情的「最近操作」来自操作日志：操作对象含这个租户、类型是租户或租户备份的记录，按编号精确匹配，
// 最新的在前，最多 10 条。编号只是包含这个租户编号的对象、别的类型的对象都不算；一次操作多个租户时取对这个租户的动作。
func TestTenantActivitiesListsLatestOperationsOnTheTenantPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		suffix := strconv.FormatInt(snowflake.GenID(), 36)
		tenantId := "act" + suffix
		base := time.Now().Add(-time.Hour)
		record := func(minute int, changes ...operlog.Change) (int64, error) {
			id := snowflake.GenID()
			// Unscoped：按给定时间写 created_at，不用框架自动填的当前时间，才能检验排序。
			_, err := dao.SysLog.Ctx(ctx).TX(tx).Unscoped().Data(do.SysLog{
				Id: id, TenantId: consts.DefaultTenantId, UserId: f.Actor, Username: "auditor", Method: "POST", Url: "/api/v1/admin/platform/tenant/x", Status: 1,
				ChangeDetail: gjson.New(changes), TargetType: changes[0].Type, TargetIds: gjson.New(operlog.TargetIds(changes)),
				CreatedAt: gtime.New(base.Add(time.Duration(minute) * time.Minute)),
			}).Insert()
			return id, err
		}
		change := func(typ, action, id string) operlog.Change { return operlog.Change{Type: typ, Id: id, Action: action} }

		// 写入顺序故意与时间顺序相反：最新的一条最先写，排序必须看操作时间而不是写入先后。
		batch, err := record(20, change("tenant", "status", "other"+suffix), change("tenant", "delete", tenantId))
		if err != nil {
			return err
		}
		want := []int64{batch}
		for minute := 11; minute >= 1; minute-- {
			id, err := record(minute, change("tenant_backup", "export", tenantId))
			if err != nil {
				return err
			}
			want = append(want, id)
		}
		want = want[:10]
		for _, other := range []operlog.Change{change("tenant", "update", tenantId+"x"), change("commerce_order", "create", tenantId)} {
			if _, err := record(30, other); err != nil {
				return err
			}
		}

		items, err := NewOperLogService().TenantActivities(ctx, tenantId)
		if err != nil {
			return err
		}
		got := make([]int64, 0, len(items))
		for _, item := range items {
			got = append(got, item.Id)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			return fmt.Errorf("activities = %v, want the 10 newest operations on the tenant %v", got, want)
		}
		if first := items[0]; first.TargetType != "tenant" || first.Action != "delete" || first.Username != "auditor" || first.CreatedAt == "" {
			return fmt.Errorf("first activity = %+v, want the delete done to this tenant in the batch", first)
		}
		return nil
	})
}
