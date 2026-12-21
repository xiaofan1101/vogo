package protection

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/securityevent"
	"vogo/internal/test/bizfixture"
)

func TestNotificationsUseOldContactsOnlyAfterCommitPostgres(t *testing.T) {
	bizfixture.WithMfaOperator(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		const tenant = consts.DefaultTenantId
		const oldMail, oldPhone, newMail = "old@example.org", "13900000001", "new-mail@example.org"
		ctx, err := Confirm(ctx, f.OperatorCode)
		if err != nil {
			return err
		}
		target := do.AdminUser{TenantId: tenant, Id: f.Actor}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(target).Data(do.AdminUser{Email: oldMail, Phone: oldPhone, Preferences: gjson.New(g.Map{"app": g.Map{"locale": "en-US"}})}).Update(); err != nil {
			return err
		}
		sent := make(chan delivery, 2)
		orig := deliver
		defer func() { deliver = orig }()
		deliver = func(_ context.Context, d delivery) { sent <- d }
		rollback := errors.New("failure after notice")
		// 每次调用模拟一个请求，和请求中间件一样各用一份提交后动作列表：列表执行过后就算已提交，再登记的动作会立即执行。
		apply := func(failure error) (commit func(), err error) {
			ctx, runAfterCommit := tenancy.WithAfterCommitHooks(ctx)
			commit = func() { runAfterCommit(ctx) }
			return commit, tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
				return Write(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
					if err := ProtectContactsTx(ctx, tx, tenant, f.Actor, oldMail, oldPhone, newMail, oldPhone); err != nil {
						return err
					}
					if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(target).Data(do.AdminUser{Email: newMail}).Update(); err != nil {
						return err
					}
					return failure
				})
			})
		}
		// 写入回滚而请求照常提交：回滚的那次写入登记的通知不能发出去。
		commit, err := apply(rollback)
		if !errors.Is(err, rollback) {
			return fmt.Errorf("rollback: %v", err)
		}
		if n, e := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenant, UserId: f.Actor}).Count(); e != nil || n != 0 {
			return fmt.Errorf("rolled back notice: %d, %v", n, e)
		}
		commit()
		if commit, err = apply(nil); err != nil {
			return err
		}
		select {
		case <-sent:
			return errors.New("delivery of a rolled back change or before commit")
		default:
		}
		commit()
		select {
		case d := <-sent:
			if d.kind != contactChanged || d.Email != oldMail || d.Phone != oldPhone || d.language() != i18n.EnUS {
				return errors.New("wrong contact or language")
			}
			body := i18n.Text(d.language(), d.text.ContentKey, d.text.Params)
			if !strings.Contains(body, "by you") || !strings.Contains(body, "n***@example.org") || strings.Contains(body, newMail) || strings.Contains(body, "New phone") || strings.Contains(body, "{time}") {
				return fmt.Errorf("unexpected contact notice %q", body)
			}
			if (recipient{Locale: "unsupported"}).language() != i18n.ZhCN {
				return errors.New("invalid language must use zh-CN")
			}
			d.send(ctx, "email-notice", d.Email, func(attempt context.Context, to string) error {
				if _, ok := attempt.Deadline(); !ok || to != oldMail {
					t.Fatal("missing timeout or wrong email")
				}
				return errors.New("mail unavailable")
			})
			d.send(ctx, "sms-notice", "", func(context.Context, string) error { t.Fatal("must skip absent phone"); return nil })
			events := securityevent.List(ctx, "system:user", tenant, f.Actor, true, true)
			if len(events) != 2 || events[0].Action != "sms-notice" || events[1].Result != "failed" || events[1].Destination != "o***@example.org" {
				return fmt.Errorf("missing masked failures: %v", events)
			}
		case <-time.After(2 * time.Second):
			return errors.New("no delivery after commit")
		}
		return nil
	})
}
