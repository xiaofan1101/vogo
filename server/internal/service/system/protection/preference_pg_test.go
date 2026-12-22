package protection

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
)

const (
	// noticeWait 是等提交后的异步发送的最长时间；quietWait 是确认「没有发送」时等的时间。
	noticeWait = 2 * time.Second
	quietWait  = 200 * time.Millisecond
)

// 管理员关了「账户安全」：密码被重置、失去管理权限只写站内信，不发邮件和短信。联系方式变更不受开关影响，
// 照样通知旧邮箱和旧手机号：改完之后本人只剩旧地址能收到提醒；关闭提醒本身也要最后通知一次。站内信每种都写。
func TestSecurityNoticesFollowTheAccountSecuritySwitchPostgres(t *testing.T) {
	const tenant = consts.DefaultTenantId
	on := map[string]bool{"accountSecurity": true, "systemMessage": false, "todoTask": false}
	off := map[string]bool{"accountSecurity": false}
	for _, tc := range []struct {
		name, kind  string
		preferences map[string]bool
		wantSend    bool
	}{
		{"password reset, on", passwordReset, on, true},
		{"password reset, never set", passwordReset, map[string]bool{}, true},
		{"password reset, off", passwordReset, off, false},
		{"privilege removed, on", privilegeRemoved, on, true},
		{"privilege removed, off", privilegeRemoved, off, false},
		{"contact changed, on", contactChanged, on, true},
		{"contact changed, off", contactChanged, off, true},
		{"alerts turned off, on", alertsDisabled, on, true},
		{"alerts turned off, off", alertsDisabled, off, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				sent := make(chan delivery, 1)
				original := deliver
				defer func() { deliver = original }()
				deliver = func(_ context.Context, d delivery) { sent <- d }
				if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).
					Data(do.AdminUser{Email: "admin@example.org", NotificationPreferences: gjson.New(tc.preferences)}).Update(); err != nil {
					return err
				}

				ctx, commit := tenancy.WithAfterCommitHooks(ctx)
				if err := notifyTx(ctx, tx, tenant, []int64{f.User}, tc.kind, change{}); err != nil {
					return err
				}
				commit(ctx)

				wait := quietWait
				if tc.wantSend {
					wait = noticeWait
				}
				gotSend := false
				select {
				case d := <-sent:
					gotSend = d.Id == f.User && d.Email == "admin@example.org"
				case <-time.After(wait):
				}
				if gotSend != tc.wantSend {
					return fmt.Errorf("email and SMS sent = %t, want %t", gotSend, tc.wantSend)
				}
				inbox, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenant, UserId: f.User}).Count()
				if err != nil {
					return err
				}
				if inbox != 1 {
					return fmt.Errorf("inbox messages = %d, want 1", inbox)
				}
				return nil
			})
		})
	}
}
