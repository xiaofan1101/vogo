package notification

import (
	"context"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
)

// PublishPreview 返回现在发布会发给多少人、各渠道发到哪些地方和多少条，不写任何数据。
// 能不能发布的检查与真正发布相同，渠道没启用、接收人失效等问题在确认之前就报出来。
func (s *NoticeService) PublishPreview(ctx context.Context, input *model.NoticePublishPreviewInput) (*model.NoticeSendPreview, error) {
	if err := systemaccess.RequireAccessCode(ctx, "system:notice:status", "notification.notice_status_forbidden"); err != nil {
		return nil, err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	var preview *model.NoticeSendPreview
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		notice, err := previewedNoticeTx(ctx, tx, tenant, input)
		if err != nil {
			return err
		}
		users, err := noticeAudienceTx(ctx, tx, tenant, notice)
		if err != nil {
			return err
		}
		preview = &model.NoticeSendPreview{RecipientCount: len(users), Channels: []model.NoticeChannelSendPreview{}}
		// 发布过的公告重新启用不再群发。
		if notice.PublishedAt != nil {
			return nil
		}
		outbox, err := newNoticeOutboxTx(ctx, tx, tenant, notice)
		if err != nil || outbox == nil {
			return err
		}
		deliveries, err := outbox.deliveriesTx(ctx, tx, users)
		if err != nil {
			return err
		}
		preview = summarizeNoticeDeliveries(outbox.settings.Channels, deliveries)
		preview.RecipientCount = len(users)
		return nil
	})
	return preview, err
}

// previewedNoticeTx 返回要预览的公告：已保存的取库里的内容，表单里改过的接收范围和渠道以表单为准。
func previewedNoticeTx(ctx context.Context, tx gdb.TX, tenant string, input *model.NoticePublishPreviewInput) (entity.AdminNotice, error) {
	var notice entity.AdminNotice
	if input.Id > 0 {
		var err error
		if notice, err = lockNoticeTx(ctx, tx, tenant, input.Id); err != nil {
			return notice, err
		}
	}
	if input.Id == 0 || input.TargetType != "" {
		targetType, targetIds, err := normalizeNoticeTargets(input.TargetType, input.TargetIds)
		if err != nil {
			return notice, err
		}
		notice.TargetType, notice.TargetIds = targetType, gjson.New(targetIds)
	}
	if input.DeliverySettings != nil {
		settings, err := normalizeNoticeSMSSettings(input.DeliverySettings)
		if err != nil {
			return notice, err
		}
		if settings.Channels, err = normalizeNotificationChannels(settings.Channels); err != nil {
			return notice, err
		}
		notice.DeliverySettings = gjson.New(settings)
	}
	return notice, nil
}

// summarizeNoticeDeliveries 按渠道汇总要发的地方，顺序与渠道设置一致，不含站内消息。
func summarizeNoticeDeliveries(channels []string, deliveries []noticeDelivery) *model.NoticeSendPreview {
	preview := &model.NoticeSendPreview{Channels: make([]model.NoticeChannelSendPreview, 0, len(channels))}
	for _, channel := range channels {
		if channel == "inbox" {
			continue
		}
		item := model.NoticeChannelSendPreview{Channel: channel, Targets: []string{}}
		for _, d := range deliveries {
			switch {
			case d.Channel != channel:
			case d.Problem != "":
				item.UnreachableCount++
			default:
				item.SendCount++
				if d.UserID == 0 {
					item.Targets = append(item.Targets, d.Name)
				}
			}
		}
		slices.Sort(item.Targets)
		preview.Channels = append(preview.Channels, item)
	}
	return preview
}
