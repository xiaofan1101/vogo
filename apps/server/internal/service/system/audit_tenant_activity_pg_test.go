package system

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 租户详情的「最近操作」只列平台对这个租户做过的事：租户本身和它的备份两类审计记录，按目标编号精确匹配，
// 最新的在前，最多 10 条。编号只是包含这个租户编号的对象、别的模块里碰巧同名的对象都不算。
func TestTenantActivitiesListsLatestRecordsOfThisTenantPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		suffix := strconv.FormatInt(utility.GenID(), 36)
		tenantId := "act" + suffix
		base := time.Now().Add(-time.Hour)
		record := func(module, action, targetId string, minute int) (string, error) {
			id := strconv.FormatInt(utility.GenID(), 10)
			// Unscoped：按给定时间写 created_at，不用框架自动填的当前时间，才能检验排序。
			_, err := dbmodel.Public(ctx, dao.PlatformAuditLog).Unscoped().Data(do.PlatformAuditLog{
				Id: id, Module: module, Action: action, TargetId: targetId, ActorName: "auditor",
				CreatedAt: gtime.New(base.Add(time.Duration(minute) * time.Minute)),
			}).Insert()
			return id, err
		}

		// 写入顺序故意与时间顺序相反：最新的一条最先写，其余按时间倒着写，排序必须看操作时间而不是写入先后。
		backup, err := record("tenant_backup", "export", tenantId, 20)
		if err != nil {
			return err
		}
		want := []string{backup}
		for minute := 11; minute >= 1; minute-- {
			id, err := record("tenant", "edit", tenantId, minute)
			if err != nil {
				return err
			}
			want = append(want, id)
		}
		want = want[:10]
		for _, other := range []struct{ module, target string }{
			{"tenant", tenantId + "x"},
			{"tenant", "other" + suffix},
			{"commerce_order", tenantId},
		} {
			if _, err := record(other.module, "edit", other.target, 30); err != nil {
				return err
			}
		}

		items, err := Audit().TenantActivities(ctx, tenantId)
		if err != nil {
			return err
		}
		got := make([]string, 0, len(items))
		for _, item := range items {
			got = append(got, item.Id)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			return fmt.Errorf("activities = %v, want the 10 newest records of the tenant %v", got, want)
		}
		first := items[0]
		if first.Module != "tenant_backup" || first.Action != "export" || first.ActorName != "auditor" || first.CreatedAt == "" {
			return fmt.Errorf("activity fields = %+v", first)
		}
		return nil
	})
}
