package notification

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
)

// 发布前的预览写明接收人数、每个渠道多少条、发到哪些群；没有邮箱的人单独计数。预览不写数据，条数与真正发布的一致。
func TestPublishPreviewMatchesWhatPublishingSendsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		svc := NewNotificationCenterService()
		if err := svc.UpdateChannel(ctx, noticeTestEmailChannel(consts.StatusEnabled)); err != nil {
			return err
		}
		if err := svc.UpdateBotChannel(ctx, consts.StatusEnabled, feishuBothWays()); err != nil {
			return err
		}
		if err := setUserEmail(ctx, tx, f.User, "recipient@example.invalid"); err != nil {
			return err
		}
		title := fmt.Sprintf("预览-%d", f.User)
		input := noticeFor(title, []string{"inbox", "email", "feishu"}, f.Actor, f.User)
		input.Status = consts.StatusDisabled
		if err := NewNoticeService().Create(ctx, input); err != nil {
			return err
		}
		id, err := noticeIDByTitle(ctx, tx, title)
		if err != nil {
			return err
		}
		want := &model.NoticeSendPreview{RecipientCount: 2, Channels: []model.NoticeChannelSendPreview{
			{Channel: "email", SendCount: 1, UnreachableCount: 1, Targets: []string{}},
			{Channel: "feishu", SendCount: 5, Targets: []string{"值班群", "群机器人地址", "运维群"}},
		}}
		for name, preview := range map[string]*model.NoticePublishPreviewInput{
			"saved draft": {Id: id},
			"new form":    {TargetType: "users", TargetIds: []int64{f.Actor, f.User}, DeliverySettings: input.DeliverySettings},
		} {
			got, err := NewNoticeService().PublishPreview(ctx, preview)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if !reflect.DeepEqual(got, want) {
				return fmt.Errorf("%s: preview = %+v, want %+v", name, *got, *want)
			}
		}
		// 表单里改过的接收范围以表单为准，没传的渠道取已保存的。
		one, err := NewNoticeService().PublishPreview(ctx, &model.NoticePublishPreviewInput{Id: id, TargetType: "users", TargetIds: []int64{f.User}})
		if err != nil {
			return err
		}
		if one.RecipientCount != 1 || one.Channels[0].SendCount != 1 || one.Channels[0].UnreachableCount != 0 {
			return fmt.Errorf("preview of the edited recipients = %+v", *one)
		}
		deliveries := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, NoticeId: id})
		if count, err := deliveries.Clone().Count(); err != nil || count != 0 {
			return fmt.Errorf("the preview wrote %d deliveries (%v)", count, err)
		}
		if err := NewNoticeService().SetStatus(ctx, []int64{id}, noticeActive); err != nil {
			return err
		}
		if count, err := deliveries.Clone().Where("status", "queued").Count(); err != nil || count != 6 {
			return fmt.Errorf("publishing queued %d deliveries, the preview promised 6 (%v)", count, err)
		}
		// 发布过的重新启用不再群发，预览也不列渠道。
		again, err := NewNoticeService().PublishPreview(ctx, &model.NoticePublishPreviewInput{Id: id})
		if err == nil && (again.RecipientCount != 2 || len(again.Channels) != 0) {
			err = fmt.Errorf("preview of a published notice = %+v", *again)
		}
		return err
	})
}

// 预览的权限和检查与发布一致：没有启停权限的看不到，渠道没启用、接收人失效在确认之前就报出来。
func TestPublishPreviewAppliesThePublishingChecksPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		preview := func(input *model.NoticePublishPreviewInput) error {
			_, err := NewNoticeService().PublishPreview(ctx, input)
			return err
		}
		toUser := &model.NoticePublishPreviewInput{TargetType: "users", TargetIds: []int64{f.User}, DeliverySettings: &model.NoticeDeliverySettings{Channels: []string{"inbox", "email"}}}
		if err := NewNotificationCenterService().UpdateChannel(ctx, noticeTestEmailChannel(consts.StatusDisabled)); err != nil {
			return err
		}
		if err := bizfixture.ExpectClientError(preview(toUser), "notification.channel_setup_required"); err != nil {
			return err
		}
		if err := bizfixture.ExpectClientError(preview(&model.NoticePublishPreviewInput{TargetType: "users", TargetIds: []int64{f.User, f.User + 1}}), "notification.recipient_unavailable"); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:notice:add", "notification:send"}); err != nil {
			return err
		}
		if err := bizfixture.ExpectClientError(preview(&model.NoticePublishPreviewInput{TargetType: "all"}), "notification.notice_status_forbidden"); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:notice:status"}); err != nil {
			return err
		}
		return bizfixture.ExpectClientError(preview(toUser), "notification.permission_denied")
	})
}
