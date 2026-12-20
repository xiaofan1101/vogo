package notification

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 超过总数上限时必须对完整结果集排序，不能先取任意一万行再调整方向。
func TestDeliveryOrderingAcrossCappedMatchesPostgres(t *testing.T) {
	// 大批数据使用独立分区，不改变默认租户的索引统计。
	ct := bizfixture.NewCommittedTenant(t)
	cleanupNotificationRows(t, ct.ID)
	base := snowflake.GenID()
	keyword := fmt.Sprintf("deliver%d", base)
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO admin_menu (id,tenant_id,name,title,type,auth_code)
			VALUES ($1,$2,'DeliveryList','Delivery',3,'notification:delivery:list')`, base, ct.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO admin_role_menu (id,tenant_id,role_id,menu_id)
			VALUES ($1,$2,$3,$4)`, snowflake.GenID(), ct.ID, ct.AdminRole, base); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO notification_delivery
			(id,tenant_id,notice_id,user_id,title,channel,payload,status,created_at)
			SELECT $1::bigint+n,$2,$1::bigint+n,$3,$4,'email','{}'::jsonb,'failed',NOW()
			FROM generate_series(1,$5::int) n`, base, ct.ID, ct.Actor, keyword, pgmodel.ListTotalCap+1); err != nil {
			return err
		}
		return nil
	})
	for _, direction := range []string{"asc", "desc"} {
		ordered, err := listfilter.WithSort(ct.ActorContext(), "delivery", "createdAt", direction)
		if err != nil {
			t.Fatal(err)
		}
		rows, total, capped, err := NewNotificationCenterService().Deliveries(ordered, model.NotificationDeliveryInput{
			Page: 1, PageSize: 10, Keyword: keyword, Channel: "email", Status: "failed",
		})
		if err != nil {
			t.Fatal(err)
		}
		want := base + 1
		if direction == "desc" {
			want += pgmodel.ListTotalCap
		}
		if !capped || total != pgmodel.ListTotalCap || len(rows) != 10 || rows[0].Id != want {
			t.Fatalf("delivery order %s: expected first id %d and capped total, got %d rows, total %d capped %v", direction, want, len(rows), total, capped)
		}
	}
}

// 投递记录列表按关键字、渠道、状态筛选，按创建时间从新到旧分页；一条都不命中时返回空列表。
// 命中不到总数上限时列表先取出命中的行再排序（deliveryPageModel），防的是这样取数后漏掉筛选条件、排错顺序或翻页错位。
func TestNotificationDeliveryListFiltersOrdersAndPagesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		marker := fmt.Sprintf("dl%d", snowflake.GenID())
		base := time.Now().Add(-time.Hour)
		rows := []struct {
			title, channel, status string
			minutes                int
		}{
			{marker + " alpha 1", "email", "failed", 1},
			{marker + " alpha 2", "sms", "failed", 2},
			{marker + " alpha 3", "email", "sent", 3},
			{marker + " beta 4", "email", "failed", 4},
			{marker + " alpha 5", "email", "failed", 5},
		}
		for index, row := range rows {
			if _, err := tx.ExecContext(ctx, `INSERT INTO notification_delivery
				(id, tenant_id, notice_id, user_id, title, channel, payload, status, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, '{}'::jsonb, $7, $8)`,
				snowflake.GenID(), consts.DefaultTenantId, snowflake.GenID(), f.User, row.title, row.channel, row.status,
				base.Add(time.Duration(row.minutes)*time.Minute)); err != nil {
				return fmt.Errorf("insert delivery %d: %w", index, err)
			}
		}
		titles := func(items []model.NotificationDeliveryItem) string {
			names := make([]string, 0, len(items))
			for _, item := range items {
				names = append(names, strings.TrimPrefix(item.Title, marker+" "))
			}
			return strings.Join(names, ",")
		}

		filter := model.NotificationDeliveryInput{Page: 1, PageSize: 20, Keyword: marker + " alpha", Channel: "email", Status: "failed"}
		items, total, capped, err := NewNotificationCenterService().Deliveries(ctx, filter)
		if err != nil {
			return err
		}
		if total != 2 || capped || titles(items) != "alpha 5,alpha 1" {
			return fmt.Errorf("filtered deliveries = %q (total %d, capped %v), want alpha 5,alpha 1", titles(items), total, capped)
		}
		filter.PageSize, filter.Page = 1, 2
		if items, total, _, err = NewNotificationCenterService().Deliveries(ctx, filter); err != nil {
			return err
		}
		if total != 2 || titles(items) != "alpha 1" {
			return fmt.Errorf("second page = %q (total %d), want alpha 1", titles(items), total)
		}

		all := model.NotificationDeliveryInput{Page: 1, PageSize: 20, Keyword: marker}
		if items, total, _, err = NewNotificationCenterService().Deliveries(ctx, all); err != nil {
			return err
		}
		if total != 5 || titles(items) != "alpha 5,beta 4,alpha 3,alpha 2,alpha 1" {
			return fmt.Errorf("keyword-only deliveries = %q (total %d), want all five newest first", titles(items), total)
		}

		none := model.NotificationDeliveryInput{Page: 1, PageSize: 20, Keyword: marker + " beta", Channel: "sms"}
		if items, total, _, err = NewNotificationCenterService().Deliveries(ctx, none); err != nil {
			return err
		}
		if total != 0 || len(items) != 0 {
			return fmt.Errorf("a filter that matches nothing returned %q (total %d), want nothing", titles(items), total)
		}
		return nil
	})
}
