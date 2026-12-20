package notification

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestNotificationTemplatesQueryCurrentSchemaAndPermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		prefix := fmt.Sprintf("notification_template_%d", f.User)
		activeID := snowflake.GenID()
		for i := range 3 {
			id := snowflake.GenID()
			if i == 0 {
				id = activeID
			}
			row := do.SmsTemplate{Id: id, TenantId: consts.DefaultTenantId, Code: fmt.Sprintf("%s_%d", prefix, i), Name: prefix, Content: "通知 ${name}", Status: 1, CreatedBy: f.Actor}
			if i == 1 {
				row.Status = 2
			}
			if i == 2 {
				row.DeletedAt = gtime.Now()
			}
			if _, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return err
			}
		}
		items, err := NewNotificationCenterService().Templates(ctx, prefix)
		if err != nil {
			return err
		}
		if len(items) != 1 || items[0].Id != activeID {
			return fmt.Errorf("template lookup must return only matching active records: %+v", items)
		}
		otherCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		if _, err := NewNotificationCenterService().Templates(otherCtx, prefix); err == nil {
			return fmt.Errorf("template lookup bypassed notification send permission")
		}
		return nil
	})
}
