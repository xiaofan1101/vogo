package notification

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationchannel "vogo/internal/service/notification/channel"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

// noticeDeliveryRecord 是一条投递记录和解开的内容。
type noticeDeliveryRecord struct {
	entity.NotificationDelivery
	content map[string]any
}

// noticeDeliveriesByUser 读一条公告在一个渠道的投递，按收件账号索引。
func noticeDeliveriesByUser(ctx context.Context, tx gdb.TX, noticeID int64, channel string) (map[int64]noticeDeliveryRecord, error) {
	var rows []entity.NotificationDelivery
	if err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, NoticeId: noticeID, Channel: channel}).Scan(&rows); err != nil {
		return nil, err
	}
	result := make(map[int64]noticeDeliveryRecord, len(rows))
	for _, row := range rows {
		content, err := envelope.DecryptJSONObject(ctx, row.TenantId, row.Id, notificationchannel.NotificationPayloadPurpose, row.Payload.Map())
		if err != nil {
			return nil, err
		}
		result[row.UserId] = noticeDeliveryRecord{row, content}
	}
	return result, nil
}

func setDeliveryStatus(ctx context.Context, tx gdb.TX, id int64, status string) error {
	_, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: consts.DefaultTenantId, Id: id}).
		Data(do.NotificationDelivery{Status: status, Attempts: 1}).Update()
	return err
}

func setUserEmail(ctx context.Context, tx gdb.TX, userID int64, email string) error {
	_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: userID}).Data(do.AdminUser{Email: email}).Update()
	return err
}

// publishEmailNotice 启用邮件渠道，在一个新部门里建 count 个有邮箱的账号，给这个部门发一条公告，返回公告编号、部门和账号。
func publishEmailNotice(ctx context.Context, tx gdb.TX, title string, count int) (noticeID, deptID int64, users []int64, err error) {
	if err = NewNotificationCenterService().UpdateChannel(ctx, noticeTestEmailChannel(consts.StatusEnabled)); err != nil {
		return
	}
	if deptID, _, err = bizfixture.InsertDeptTree(ctx, tx); err != nil {
		return
	}
	for range count {
		var id int64
		if id, err = insertDeptUser(ctx, tx, deptID, consts.StatusEnabled); err != nil {
			return
		}
		if err = setUserEmail(ctx, tx, id, fmt.Sprintf("old%d@example.invalid", id)); err != nil {
			return
		}
		users = append(users, id)
	}
	if err = NewNoticeService().Create(ctx, emailNoticeInput(title, "原文", deptID)); err != nil {
		return
	}
	noticeID, err = noticeIDByTitle(ctx, tx, title)
	return
}

func emailNoticeInput(title, content string, deptID int64) *model.NoticeCreateInput {
	return &model.NoticeCreateInput{Title: title, Content: content, Type: 1, TargetType: "depts", TargetIds: []int64{deptID}, Status: consts.StatusEnabled,
		DeliverySettings: &model.NoticeDeliverySettings{Channels: []string{"inbox", "email"}}}
}

// 补发只发该发的：后来加入的人新建投递，失败和已取消的用当前正文、当前地址重新排队；
// 已发送、发送中、排队中、结果待确认的一律不动。确认框里的条数与实际补发的一致，再补发一次没有可发的。
func TestResendOnlyCoversMissingFailedAndCancelledDeliveriesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		title := fmt.Sprintf("补发-%d", f.User)
		statuses := []string{"sent", "sending", "queued", "unknown", "failed", "cancelled"}
		id, dept, users, err := publishEmailNotice(ctx, tx, title, len(statuses))
		if err != nil {
			return err
		}
		before, err := noticeDeliveriesByUser(ctx, tx, id, "email")
		if err != nil {
			return err
		}
		if err := NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id, NoticeCreateInput: *emailNoticeInput(title, "新正文", dept)}); err != nil {
			return err
		}
		for index, status := range statuses {
			if err := setDeliveryStatus(ctx, tx, before[users[index]].Id, status); err != nil {
				return err
			}
			if err := setUserEmail(ctx, tx, users[index], fmt.Sprintf("new%d@example.invalid", users[index])); err != nil {
				return err
			}
		}
		joined, err := insertDeptUser(ctx, tx, dept, consts.StatusEnabled)
		if err != nil {
			return err
		}
		if err := setUserEmail(ctx, tx, joined, "joined@example.invalid"); err != nil {
			return err
		}
		withoutEmail, err := insertDeptUser(ctx, tx, dept, consts.StatusEnabled)
		if err != nil {
			return err
		}
		if before, err = noticeDeliveriesByUser(ctx, tx, id, "email"); err != nil {
			return err
		}

		preview, err := NewNoticeService().ResendPreview(ctx, id)
		if err != nil {
			return err
		}
		const wantSent = 3 // 失败、已取消、后来加入的各一条
		if preview.RecipientCount != 8 || len(preview.Channels) != 1 || preview.Channels[0].SendCount != wantSent ||
			preview.Channels[0].SkippedCount != 4 || preview.Channels[0].UnreachableCount != 1 {
			return fmt.Errorf("resend preview = %+v", *preview)
		}
		if unchanged, err := noticeDeliveriesByUser(ctx, tx, id, "email"); err != nil || len(unchanged) != len(statuses) {
			return fmt.Errorf("the preview wrote deliveries: %d (%v)", len(unchanged), err)
		}
		sent, err := NewNoticeService().Resend(ctx, id)
		if err != nil {
			return err
		}
		if sent != wantSent {
			return fmt.Errorf("resent %d deliveries, want %d", sent, wantSent)
		}

		after, err := noticeDeliveriesByUser(ctx, tx, id, "email")
		if err != nil {
			return err
		}
		if len(after) != len(statuses)+2 {
			return fmt.Errorf("%d deliveries after the resend", len(after))
		}
		for index, status := range statuses {
			old, now := before[users[index]], after[users[index]]
			if status == "failed" || status == "cancelled" {
				if now.Id != old.Id || now.Status != "queued" || now.Error != "" || now.Attempts != old.Attempts ||
					gconv.String(now.content["content"]) != "新正文" || gconv.String(now.content["receiver"]) != fmt.Sprintf("new%d@example.invalid", users[index]) {
					return fmt.Errorf("the %s delivery became %s %q %v", status, now.Status, now.Error, now.content)
				}
				continue
			}
			if now.Status != status || now.Payload.MustToJsonString() != old.Payload.MustToJsonString() {
				return fmt.Errorf("the %s delivery was touched: now %s", status, now.Status)
			}
		}
		if after[joined].Status != "queued" || gconv.String(after[joined].content["receiver"]) != "joined@example.invalid" {
			return fmt.Errorf("the new colleague got %s %v", after[joined].Status, after[joined].content)
		}
		if after[withoutEmail].Status != "failed" || after[withoutEmail].Error != deliveryReasonAddressMissing {
			return fmt.Errorf("the account without an email got %s %q", after[withoutEmail].Status, after[withoutEmail].Error)
		}
		_, err = NewNoticeService().Resend(ctx, id)
		return bizfixture.ExpectClientError(err, "notification.resend_nothing")
	})
}

// 停用会取消排队的投递，重新启用不重新群发；要再发就补发。
func TestReenabledNoticeIsSentAgainOnlyByResendingPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, _, users, err := publishEmailNotice(ctx, tx, fmt.Sprintf("停用再启用-%d", f.User), 1)
		if err != nil {
			return err
		}
		expect := func(step, want string) error {
			rows, err := noticeDeliveriesByUser(ctx, tx, id, "email")
			if err == nil && rows[users[0]].Status != want {
				err = fmt.Errorf("after %s the delivery is %s, want %s", step, rows[users[0]].Status, want)
			}
			return err
		}
		if err := NewNoticeService().SetStatus(ctx, []int64{id}, noticeDisabled); err != nil {
			return err
		}
		_, err = NewNoticeService().Resend(ctx, id)
		if err := bizfixture.ExpectClientError(err, "notification.resend_published_only"); err != nil {
			return fmt.Errorf("resending a disabled notice: %w", err)
		}
		if err := NewNoticeService().SetStatus(ctx, []int64{id}, noticeActive); err != nil {
			return err
		}
		if err := expect("re-enabling", "cancelled"); err != nil {
			return err
		}
		if _, err := NewNoticeService().Resend(ctx, id); err != nil {
			return err
		}
		return expect("resending", "queued")
	})
}

// 发布太久的公告，投递记录已经开始清理，补发会把收到过的人再发一遍，所以拒绝；只发站内信的没有可补发的。
func TestResendRefusesNoticesItCannotCompareWithTheirRecordsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, _, _, err := publishEmailNotice(ctx, tx, fmt.Sprintf("很久以前-%d", f.User), 1)
		if err != nil {
			return err
		}
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, Id: id}).
			Data(do.AdminNotice{PublishedAt: gtime.Now().AddDate(0, 0, -deliveryRetentionDays-1)}).Update(); err != nil {
			return err
		}
		_, err = NewNoticeService().Resend(ctx, id)
		if err := bizfixture.ExpectClientError(err, "notification.resend_expired"); err != nil {
			return err
		}
		title := fmt.Sprintf("只发站内-%d", f.User)
		if err := NewNoticeService().Create(ctx, noticeFor(title, []string{"inbox"}, f.User)); err != nil {
			return err
		}
		if id, err = noticeIDByTitle(ctx, tx, title); err != nil {
			return err
		}
		_, err = NewNoticeService().Resend(ctx, id)
		return bizfixture.ExpectClientError(err, "notification.resend_no_channel")
	})
}

// 补发要「启停通知公告」和「发送外部通知」两个权限，缺一个都不行；别的租户的公告按不存在处理。
func TestResendRequiresBothPermissionsInTheNoticeTenantPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, _, _, err := publishEmailNotice(ctx, tx, fmt.Sprintf("补发权限-%d", f.User), 1)
		if err != nil {
			return err
		}
		if err := NewNoticeService().SetStatus(ctx, []int64{id}, noticeDisabled); err != nil {
			return err
		}
		if err := NewNoticeService().SetStatus(ctx, []int64{id}, noticeActive); err != nil {
			return err
		}
		other := fmt.Sprintf("resend_o_%d", f.User)
		if err := pgtest.CreateTenantTx(ctx, tx, other); err != nil {
			return err
		}
		if err := inTenantScope(ctx, tx, other, func() error {
			_, err := lockNoticeTx(ctx, tx, other, id)
			return bizfixture.ExpectClientError(err, "notification.notice_not_found")
		}); err != nil {
			return fmt.Errorf("another tenant: %w", err)
		}
		for _, tc := range []struct {
			codes []string
			want  string
		}{
			{[]string{"system:notice:status"}, "notification.permission_denied"},
			{[]string{"notification:send"}, "notification.notice_status_forbidden"},
		} {
			if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, tc.codes); err != nil {
				return err
			}
			_, resendErr := NewNoticeService().Resend(ctx, id)
			_, previewErr := NewNoticeService().ResendPreview(ctx, id)
			for _, err := range []error{resendErr, previewErr} {
				if err := bizfixture.ExpectClientError(err, tc.want); err != nil {
					return fmt.Errorf("with only %v: %w", tc.codes, err)
				}
			}
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:notice:status", "notification:send"}); err != nil {
			return err
		}
		_, err = NewNoticeService().Resend(ctx, id)
		return err
	})
}

// 改已发布公告的标题和正文时，还在排队的投递一并更新，收件地址不变；已经领取和发出的不动。
func TestEditingAPublishedNoticeUpdatesOnlyQueuedDeliveriesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		title := fmt.Sprintf("改正文-%d", f.User)
		id, dept, users, err := publishEmailNotice(ctx, tx, title, 3)
		if err != nil {
			return err
		}
		before, err := noticeDeliveriesByUser(ctx, tx, id, "email")
		if err != nil {
			return err
		}
		untouched := map[int64]string{users[1]: "sending", users[2]: "failed"}
		for user, status := range untouched {
			if err := setDeliveryStatus(ctx, tx, before[user].Id, status); err != nil {
				return err
			}
		}
		if err := NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id, NoticeCreateInput: *emailNoticeInput(title+"（更正）", "更正后的正文", dept)}); err != nil {
			return err
		}
		after, err := noticeDeliveriesByUser(ctx, tx, id, "email")
		if err != nil {
			return err
		}
		queued := after[users[0]]
		if queued.Status != "queued" || queued.Title != title+"（更正）" || gconv.String(queued.content["content"]) != "更正后的正文" ||
			gconv.String(queued.content["receiver"]) != fmt.Sprintf("old%d@example.invalid", users[0]) {
			return fmt.Errorf("the queued delivery is %s %q %v", queued.Status, queued.Title, queued.content)
		}
		for user, status := range untouched {
			if after[user].Status != status || after[user].Title != title || gconv.String(after[user].content["content"]) != "原文" {
				return fmt.Errorf("the %s delivery became %s %q %v", status, after[user].Status, after[user].Title, after[user].content)
			}
		}
		return nil
	})
}
