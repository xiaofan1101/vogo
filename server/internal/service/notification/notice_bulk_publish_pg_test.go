package notification

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// noticeTestEmailChannel 是启用的邮件渠道配置；测试不连它。
func noticeTestEmailChannel(status int) model.NotificationChannelInput {
	return model.NotificationChannelInput{Channel: "email", Status: status, Host: "smtp.example.invalid", Port: 587,
		From: "notice@example.invalid", TLSMode: "starttls", Username: "fixture", Password: "fixture-secret"}
}

// insertNoticeTestUsers 在默认租户批量建 count 个启用的账号，邮箱按编号生成。
func insertNoticeTestUsers(ctx context.Context, tx gdb.TX, count int) error {
	first := snowflake.GenID()
	_, err := tx.Exec(`INSERT INTO admin_user (id, tenant_id, username, password, status, email)
		SELECT ?::bigint + n, ?, 'bulk_' || ?::text || '_' || n, 'unusable-test-hash', 1, 'bulk' || n || '@example.invalid' FROM generate_series(1, ?::int) n`,
		first, consts.DefaultTenantId, first, count)
	return err
}

func noticeIDByTitle(ctx context.Context, tx gdb.TX, title string) (int64, error) {
	value, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, Title: title}).Fields("id").Value()
	if err == nil && value.Int64() == 0 {
		err = fmt.Errorf("notice %q was not saved", title)
	}
	return value.Int64(), err
}

// PostgreSQL 一条语句最多 65535 个参数：账号比这多的租户，发布全员公告、再保存（重新同步收件人）都要成功。
func TestAllStaffNoticeReachesMoreUsersThanOneStatementCanBindPostgres(t *testing.T) {
	const accounts = 66_000
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := insertNoticeTestUsers(ctx, tx, accounts); err != nil {
			return err
		}
		active, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Status: consts.StatusEnabled}).Count()
		if err != nil {
			return err
		}
		title := fmt.Sprintf("全员公告-%d", f.User)
		input := model.NoticeCreateInput{Title: title, Content: "内容", Type: 1, TargetType: "all", Status: consts.StatusEnabled}
		if err := NewNoticeService().Create(ctx, &input); err != nil {
			return fmt.Errorf("publishing to %d accounts: %w", active, err)
		}
		id, err := noticeIDByTitle(ctx, tx, title)
		if err != nil {
			return err
		}
		if err := NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id, NoticeCreateInput: input}); err != nil {
			return fmt.Errorf("saving the published notice again: %w", err)
		}
		recipients, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: consts.DefaultTenantId, NoticeId: id}).Count()
		if err == nil && recipients != active {
			err = fmt.Errorf("the notice has %d recipients, want every one of the %d active accounts", recipients, active)
		}
		return err
	})
}

// 已经发布过、渠道没改的公告，渠道后来停用也能改错字；还没发布的草稿、改了渠道的仍要核对渠道。
func TestPublishedNoticeCanBeCorrectedAfterItsChannelIsDisabledPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		channels := NewNotificationCenterService()
		if err := channels.UpdateChannel(ctx, noticeTestEmailChannel(consts.StatusEnabled)); err != nil {
			return err
		}
		title := fmt.Sprintf("有错字的公告-%d", f.User)
		input := model.NoticeCreateInput{Title: title, Content: "原文", Type: 1, TargetType: "users", TargetIds: []int64{f.User}, Status: consts.StatusEnabled,
			DeliverySettings: &model.NoticeDeliverySettings{Channels: []string{"inbox", "email"}}}
		if err := NewNoticeService().Create(ctx, &input); err != nil {
			return err
		}
		id, err := noticeIDByTitle(ctx, tx, title)
		if err != nil {
			return err
		}
		if err := channels.UpdateChannel(ctx, noticeTestEmailChannel(consts.StatusDisabled)); err != nil {
			return err
		}

		input.Content = "改好的内容"
		if err := NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id, NoticeCreateInput: input}); err != nil {
			return fmt.Errorf("correcting a published notice after its channel was disabled: %w", err)
		}

		changed := input
		changed.DeliverySettings = &model.NoticeDeliverySettings{Channels: []string{"inbox", "email", "webhook"}}
		if err := bizfixture.ExpectClientError(NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id, NoticeCreateInput: changed}), "notification.channel_setup_required"); err != nil {
			return fmt.Errorf("changing the channels of a published notice: %w", err)
		}
		input.Title, input.Status = title+"-草稿", consts.StatusDisabled
		if err := bizfixture.ExpectClientError(NewNoticeService().Create(ctx, &input), "notification.channel_setup_required"); err != nil {
			return fmt.Errorf("saving a draft with a disabled channel: %w", err)
		}
		return nil
	})
}

// 请求事务提交之前不推送：收到推送的页面立刻查收件箱时要看得到这条公告，事务回滚时也不能推送。
func TestNoticeIsPushedOnlyAfterTheRequestCommitsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		signals, unsubscribe, err := inboxNoticeHub.subscribe(consts.DefaultTenantId, f.User)
		if err != nil {
			return err
		}
		defer unsubscribe()
		expectPush := func(action string, run func(context.Context) error) error {
			requestCtx, committed := tenancy.WithAfterCommitHooks(ctx)
			if err := run(requestCtx); err != nil {
				return fmt.Errorf("%s: %w", action, err)
			}
			select {
			case <-signals:
				return fmt.Errorf("%s pushed to the recipient before the request transaction committed", action)
			default:
			}
			committed(ctx)
			select {
			case <-signals:
				return nil
			default:
				return fmt.Errorf("%s did not push after the commit", action)
			}
		}
		title := fmt.Sprintf("实时推送-%d", f.User)
		input := model.NoticeCreateInput{Title: title, Content: "内容", Type: 1, TargetType: "users", TargetIds: []int64{f.User}, Status: consts.StatusEnabled}
		if err := expectPush("creating a published notice", func(ctx context.Context) error { return NewNoticeService().Create(ctx, &input) }); err != nil {
			return err
		}
		id, err := noticeIDByTitle(ctx, tx, title)
		if err != nil {
			return err
		}
		return expectPush("saving a published notice", func(ctx context.Context) error {
			return NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id, NoticeCreateInput: input})
		})
	})
}
