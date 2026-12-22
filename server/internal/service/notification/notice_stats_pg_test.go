package notification

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 列表带每条公告的发布时间、接收和已读人数、外部渠道各状态的条数；草稿没有统计，没有投递记录权限的人看不到投递结果。
func TestNoticeListShowsReadersAndDeliveryResultsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		title := fmt.Sprintf("统计-%d", f.User)
		id, dept, users, err := publishEmailNotice(ctx, tx, title, 3)
		if err != nil {
			return err
		}
		draft := emailNoticeInput(title+"-草稿", "内容", dept)
		draft.Status = noticeDisabled
		if err := NewNoticeService().Create(ctx, draft); err != nil {
			return err
		}
		deliveries, err := noticeDeliveriesByUser(ctx, tx, id, "email")
		if err != nil {
			return err
		}
		if err := setDeliveryStatus(ctx, tx, deliveries[users[0]].Id, "sent"); err != nil {
			return err
		}
		if err := NewNoticeService().MarkAllInboxRead(bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: users[0]})); err != nil {
			return err
		}
		list := func() (published, draft model.NoticeItem, err error) {
			output, err := NewNoticeService().ListWithStats(ctx, &model.NoticeListInput{Page: 1, PageSize: 10, Title: title})
			if err != nil {
				return
			}
			if len(output.Items) != 2 {
				return published, draft, fmt.Errorf("the list has %d notices", len(output.Items))
			}
			return output.Items[1], output.Items[0], nil
		}
		published, unpublished, err := list()
		if err != nil {
			return err
		}
		if published.PublishedAt == nil || published.RecipientCount != 3 || published.ReadCount != 1 ||
			!maps.Equal(published.DeliveryCounts, map[string]int{"sent": 1, "queued": 2}) {
			return fmt.Errorf("published notice = %+v", published)
		}
		if unpublished.PublishedAt != nil || unpublished.RecipientCount != 0 || unpublished.DeliveryCounts != nil {
			return fmt.Errorf("draft = %+v", unpublished)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:notice:list"}); err != nil {
			return err
		}
		if published, _, err = list(); err != nil {
			return err
		}
		if published.RecipientCount != 3 || published.DeliveryCounts != nil {
			return fmt.Errorf("without the delivery permission the notice shows %+v", published)
		}
		return nil
	})
}

// 没有渠道设置的公告（初始化或导入的数据）按只发站内消息返回，页面不用处理空值。
func TestNoticeListFillsMissingDeliverySettingsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		title := fmt.Sprintf("没有渠道设置-%d", f.User)
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, SourceKind: noticeSourceAnnouncement, Title: title, Status: noticeDisabled}).Insert(); err != nil {
			return err
		}
		output, err := NewNoticeService().List(ctx, &model.NoticeListInput{Page: 1, PageSize: 10, Title: title})
		if err != nil {
			return err
		}
		if len(output.Items) != 1 || !slices.Equal(output.Items[0].DeliverySettings.Channels, []string{"inbox"}) || output.Items[0].DeliverySettings.SMSVariables == nil {
			return fmt.Errorf("the list returned %+v", output.Items)
		}
		return nil
	})
}
