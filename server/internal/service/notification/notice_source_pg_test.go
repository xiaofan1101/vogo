package notification

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationinbox "vogo/internal/service/notification/inbox"
	"vogo/internal/test/bizfixture"
)

// 系统提醒和任务告警与公告存在同一张表：公告管理只能查看和操作公告，系统消息只由收件人在自己的收件箱处理。
func TestNoticeManagementOnlyTouchesAnnouncementsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 系统站内信存编码和参数；用独一无二的 IP 作参数，既能按参数搜到，也能核对按查看人语言渲染。
		ip := fmt.Sprintf("198.51.%d.%d", f.User%200, f.User%250)
		text := notificationinbox.SystemText{TitleKey: "inbox.login_alert_title", ContentKey: "inbox.login_alert_content", Params: i18n.Params{
			"reason": i18n.M("inbox.login_alert_new_device"), "time": "2026-12-05 09:30", "ip": ip,
			"location": i18n.M("inbox.login_alert_location_unknown"), "browser": "Chrome", "os": "macOS",
		}}
		title := text.TitleKey
		key := fmt.Sprintf("notice-source-%d", f.User)
		if err := NewNoticeService().RecordSystemInbox(ctx, consts.DefaultTenantId, "system", key, f.User, text); err != nil {
			return err
		}
		value, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, SourceKind: "system", SourceKey: key}).Fields("id").Value()
		if err != nil {
			return err
		}
		systemID := value.Int64()
		if systemID == 0 {
			return fmt.Errorf("system message fixture was not recorded")
		}

		list, err := NewNoticeService().List(ctx, &model.NoticeListInput{Page: 1, PageSize: 20, Title: title})
		if err != nil {
			return err
		}
		if list.Total != 0 || len(list.Items) != 0 {
			return fmt.Errorf("announcement list exposed a personal system message: total=%d", list.Total)
		}
		for name, run := range map[string]func() error{
			"edit": func() error {
				return NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: systemID, NoticeCreateInput: model.NoticeCreateInput{Title: "篡改后的标题", Content: "篡改", Type: 1, Status: 2, TargetType: "users", TargetIds: []int64{f.Actor}}})
			},
			"status": func() error { return NewNoticeService().SetStatus(ctx, []int64{systemID}, 2) },
			"delete": func() error { return NewNoticeService().Delete(ctx, []int64{systemID}) },
		} {
			if err := run(); err == nil || !strings.Contains(err.Error(), "公告不存在") {
				return fmt.Errorf("%s on a system message must answer 公告不存在, got %v", name, err)
			}
		}
		stored, err := dao.AdminNotice.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminNotice{TenantId: consts.DefaultTenantId, Id: systemID}).
			Fields("title,status,target_type,deleted_at").One()
		if err != nil {
			return err
		}
		if stored["title"].String() != title || stored["status"].Int() != 1 || stored["target_type"].String() != "users" || !stored["deleted_at"].IsNil() {
			return fmt.Errorf("rejected management operations changed the system message: %v", stored.Map())
		}

		recipientCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		inbox, err := NewNoticeService().InboxList(recipientCtx, model.NoticeInboxListInput{Page: 1, PageSize: 20, Keyword: ip})
		if err != nil {
			return err
		}
		if inbox.Total != 1 || len(inbox.Items) != 1 || inbox.Items[0].NoticeId != systemID {
			return fmt.Errorf("the recipient must still see the system message, total=%d", inbox.Total)
		}
		if inbox.Items[0].Title != "账号在新设备登录" || !strings.Contains(inbox.Items[0].Content, ip) {
			return fmt.Errorf("system message must render in Chinese by default: %q / %q", inbox.Items[0].Title, inbox.Items[0].Content)
		}
		englishCtx := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User, Language: string(i18n.EnUS)})
		english, err := NewNoticeService().InboxList(englishCtx, model.NoticeInboxListInput{Page: 1, PageSize: 20, Keyword: "new device"})
		if err != nil {
			return err
		}
		if english.Total != 1 || english.Items[0].Title != "New sign-in from a new device" || !strings.Contains(english.Items[0].Content, "location Unknown") {
			return fmt.Errorf("system message must render and search in English for an English viewer: %+v", english.Items)
		}
		if err := NewNoticeService().MarkInboxRead(recipientCtx, inbox.Items[0].Id); err != nil {
			return err
		}
		if err := NewNoticeService().DismissInboxItem(ctx, []int64{inbox.Items[0].Id}); err == nil {
			return fmt.Errorf("cannot dismiss a different user's message")
		}
		if err := NewNoticeService().DismissInboxItem(recipientCtx, []int64{inbox.Items[0].Id, systemID}); err == nil {
			return fmt.Errorf("invalid recipient id accepted")
		}
		if err := NewNoticeService().DismissInboxItem(recipientCtx, []int64{inbox.Items[0].Id}); err != nil {
			return err
		}

		announcement := fmt.Sprintf("公告-%d", f.User)
		if err := NewNoticeService().Create(ctx, &model.NoticeCreateInput{Title: announcement, Content: "公告正文", Type: 2, Status: 2, TargetType: "users", TargetIds: []int64{f.User}}); err != nil {
			return err
		}
		announcements, err := NewNoticeService().List(ctx, &model.NoticeListInput{Page: 1, PageSize: 20, Title: announcement})
		if err != nil {
			return err
		}
		if announcements.Total != 1 || len(announcements.Items) != 1 {
			return fmt.Errorf("announcements must stay manageable, total=%d", announcements.Total)
		}
		announcementID := announcements.Items[0].Id
		if err := NewNoticeService().SetStatus(ctx, []int64{announcementID, systemID}, 1); err == nil {
			return fmt.Errorf("cannot bulk publish notices")
		}
		if err := NewNoticeService().SetStatus(ctx, []int64{announcementID}, 1); err != nil {
			return err
		}
		return NewNoticeService().Delete(ctx, []int64{announcementID})
	})
}

func TestBatchNoticeDisableAndDismissPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		title := fmt.Sprintf("批量通知_%d", f.User)
		for i := 0; i < 2; i++ {
			if err := NewNoticeService().Create(ctx, &model.NoticeCreateInput{Title: fmt.Sprintf("%s_%d", title, i), Content: "公告正文", Type: 2, Status: 2, TargetType: "users", TargetIds: []int64{f.User}}); err != nil {
				return err
			}
		}
		list, err := NewNoticeService().List(ctx, &model.NoticeListInput{Page: 1, PageSize: 20, Title: title})
		if err != nil || len(list.Items) != 2 {
			return fmt.Errorf("expected two notices: %v", err)
		}
		ids := []int64{list.Items[0].Id, list.Items[1].Id}
		if NewNoticeService().SetStatus(ctx, ids, 1) == nil {
			return fmt.Errorf("multiple announcements published together")
		}
		for _, id := range ids {
			if err := NewNoticeService().SetStatus(ctx, []int64{id}, 1); err != nil {
				return err
			}
		}
		recipient := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		filter := model.NoticeInboxListInput{Page: 1, PageSize: 20, Keyword: title}
		inbox, err := NewNoticeService().InboxList(recipient, filter)
		if err != nil || len(inbox.Items) != 2 {
			return fmt.Errorf("expected two inbox items: %v", err)
		}
		if err := NewNoticeService().DismissInboxItem(recipient, []int64{inbox.Items[0].Id, inbox.Items[1].Id}); err != nil {
			return err
		}
		inbox, err = NewNoticeService().InboxList(recipient, filter)
		if err != nil || inbox.Total != 0 {
			return fmt.Errorf("dismissed notices are still visible: %v", err)
		}
		if err := NewNoticeService().SetStatus(ctx, ids, 2); err != nil {
			return err
		}
		count, err := dao.AdminNotice.Ctx(ctx).TX(tx).WhereIn("id", ids).Where("status", 2).Count()
		if err != nil || count != 2 {
			return fmt.Errorf("expected both notices disabled: %v", err)
		}
		return nil
	})
}
