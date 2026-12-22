package notification

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/bot"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// storedDelivery 是测试要看的投递列。
type storedDelivery struct {
	Status         string
	Attempts       int
	Error          string
	TextParams     string
	ReceiverMasked string
	Wait           float64
}

func readDelivery(t *testing.T, id int64) storedDelivery {
	t.Helper()
	row, err := g.DB().GetOne(context.Background(), `SELECT status,attempts,error,text_params,receiver_masked,
		EXTRACT(EPOCH FROM scheduled_at-NOW()) AS wait FROM shared.notification_delivery WHERE id=$1`, id)
	if err != nil {
		t.Fatal(err)
	}
	return storedDelivery{Status: row["status"].String(), Attempts: row["attempts"].Int(), Error: row["error"].String(),
		TextParams: row["text_params"].String(), ReceiverMasked: row["receiver_masked"].String(), Wait: row["wait"].Float64()}
}

func execDelivery(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := g.DB().Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// drainDue 把投递的计划时间改到现在再跑一轮，返回这一轮发出的次数编号和收件地址。
func drainDue(t *testing.T, tenant string, id int64, status string, sendErr error) (attempts []int, receivers []string) {
	t.Helper()
	execDelivery(t, "UPDATE shared.notification_delivery SET scheduled_at=NOW() WHERE id=$1 AND status='queued'", id)
	err := NewNotificationCenterService().drainTenantDeliveries(context.Background(), tenant,
		func(_ context.Context, row entity.NotificationDelivery, _ model.NotificationChannelInput, payload map[string]any) (string, error) {
			attempts, receivers = append(attempts, row.Attempts), append(receivers, gconv.String(payload["receiver"]))
			return status, sendErr
		})
	if err != nil {
		t.Fatal(err)
	}
	return attempts, receivers
}

// 确定没有发出的暂时性失败按 10、20、40、80 秒自动重试，一轮发满 5 次停下；人工重试后从第 6 次开始新的一轮，
// 次数一直累加，请求标识不会和以前的重复。
func TestTemporaryFailureIsRetriedUntilTheRoundEndsPostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	id := queueEmailDeliveries(t, ct, 1)[0]
	unreachable := notification.TemporaryDelivery(inputerror.Internal("notification.smtp_connect_failed"))
	for attempt, wait := range []float64{10, 20, 40, 80} {
		attempts, _ := drainDue(t, ct.ID, id, "failed", unreachable)
		if len(attempts) != 1 || attempts[0] != attempt+1 {
			t.Fatalf("one run sent attempts %v, want only attempt %d", attempts, attempt+1)
		}
		row := readDelivery(t, id)
		if row.Status != "queued" || row.Error != deliveryReasonRetryScheduled || row.Wait < wait-5 || row.Wait > wait {
			t.Fatalf("after attempt %d the delivery is %+v, want it queued for %v seconds later", attempt+1, row, wait)
		}
	}
	row := readDelivery(t, id)
	if text := deliveryErrorText(context.Background(), row.Error, gjson.New(row.TextParams)); text != "稍后自动重试（4/5）：连不上 SMTP 服务器" {
		t.Fatalf("reason shown while waiting = %q", text)
	}
	drainDue(t, ct.ID, id, "failed", unreachable)
	if row := readDelivery(t, id); row.Status != "failed" || row.Attempts != 5 || row.Error != "notification.smtp_connect_failed" {
		t.Fatalf("after the fifth attempt the delivery is %+v, want it failed with the original reason", row)
	}
	if attempts, _ := drainDue(t, ct.ID, id, "failed", unreachable); len(attempts) != 0 {
		t.Fatalf("an exhausted delivery was sent again: %v", attempts)
	}

	grantCodes(t, ct, "notification:delivery:retry")
	setContact(t, ct, "someone@example.invalid", "")
	if err := NewNotificationCenterService().Retry(ct.ActorContext(), id); err != nil {
		t.Fatal(err)
	}
	if attempts, _ := drainDue(t, ct.ID, id, "failed", unreachable); len(attempts) != 1 || attempts[0] != 6 {
		t.Fatalf("the manual retry sent attempts %v, want attempt 6", attempts)
	}
	if row := readDelivery(t, id); row.Status != "queued" || row.Wait < 5 || row.Wait > 10 {
		t.Fatalf("a manual retry must start a new round, got %+v", row)
	}
}

// grantCodes 给测试租户的操作人加上权限码。
func grantCodes(t *testing.T, ct bizfixture.CommittedTenant, codes ...string) {
	t.Helper()
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		for _, code := range codes {
			menu := snowflake.GenID()
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: menu, TenantId: ct.ID, Name: code, Title: code, Type: 3, AuthCode: code, Status: 1}).Insert(); err != nil {
				return err
			}
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: ct.ID, RoleId: ct.AdminRole, MenuId: menu}).Insert(); err != nil {
				return err
			}
		}
		return nil
	})
}

func setContact(t *testing.T, ct bizfixture.CommittedTenant, email, phone string) {
	t.Helper()
	execDelivery(t, "UPDATE shared.admin_user SET email=$1,phone=$2 WHERE tenant_id=$3 AND id=$4", email, phone, ct.ID, ct.Actor)
}

// 明确失败和「结果待确认」都不自动重发，原因写进记录。
func TestPermanentAndUnconfirmedFailuresAreNotRetriedPostgres(t *testing.T) {
	for name, test := range map[string]struct{ status, key string }{
		"认证失败":  {"failed", "notification.smtp_auth_failed"},
		"结果待确认": {"unknown", "notification.webhook_timeout"},
	} {
		t.Run(name, func(t *testing.T) {
			ct := bizfixture.NewCommittedTenant(t)
			id := queueEmailDeliveries(t, ct, 1)[0]
			drainDue(t, ct.ID, id, test.status, inputerror.Internal(test.key))
			if row := readDelivery(t, id); row.Status != test.status || row.Error != test.key || row.Attempts != 1 {
				t.Fatalf("the delivery is %+v, want %s with %s", row, test.status, test.key)
			}
			if attempts, _ := drainDue(t, ct.ID, id, "sent", nil); len(attempts) != 0 {
				t.Fatal("the delivery was sent again")
			}
		})
	}
}

// 「结果待确认」的投递即使带着暂时性标记也不重发：可能已经送达。
func TestUnconfirmedDeliveryNeverReturnsToTheQueue(t *testing.T) {
	data := deliveryOutcome(entity.NotificationDelivery{Attempts: 1}, "unknown", notification.TemporaryDelivery(inputerror.Internal("notification.webhook_timeout")))
	if data.Status != "unknown" {
		t.Fatalf("status = %v", data.Status)
	}
}

// 没有编码的报错是程序内部或第三方的原文，可能带地址和密钥，不写进记录。
func TestUncodedFailureKeepsOnlyTheGenericReason(t *testing.T) {
	raw := errors.New("dial smtp.secret.example: password=hunter2")
	for status, want := range map[string]string{"failed": deliveryReasonChannelFailed, "unknown": deliveryReasonUnconfirmed} {
		data := deliveryOutcome(entity.NotificationDelivery{Attempts: 1}, status, raw)
		if data.Error != want || strings.Contains(data.TextParams.String(), "secret") {
			t.Fatalf("%s: %+v", status, data)
		}
	}
}

// 机器人平台连不上时消息没有发出，也按间隔自动重试，计入次数。
func TestUnreachableBotPlatformIsRetried(t *testing.T) {
	result := bot.Result{Status: bot.StatusFailed, Reason: i18n.M("bot.reason_platform_unavailable"), Temporary: true}
	data := deliveryOutcome(entity.NotificationDelivery{Attempts: 2}, result.Status, &botDeliveryError{result: result})
	if data.Status != "queued" || data.Attempts != nil || data.ScheduledAt == nil || data.Error != deliveryReasonRetryScheduled {
		t.Fatalf("%+v", data)
	}
}

// 真实的发送入口把失败的具体原因写进记录：测试夹具的邮件服务器是本机地址，被出站策略拦下，改配置前重发没有用。
func TestDeliveryRecordsTheSenderReasonPostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	id := queueEmailDeliveries(t, ct, 1)[0]
	if err := NewNotificationCenterService().drainTenantDeliveries(context.Background(), ct.ID, sendNotificationDelivery); err != nil {
		t.Fatal(err)
	}
	if row := readDelivery(t, id); row.Status != "failed" || row.Error != "notification.smtp_address_blocked" {
		t.Fatalf("the delivery is %+v", row)
	}
}

// 重试一律发到账号当前的邮箱、手机号，发过几次都一样；格式不对时直接报清楚，投递仍是失败。
func TestRetryUsesTheCurrentAddressPostgres(t *testing.T) {
	for name, test := range map[string]struct{ channel, email, phone, want, masked, errorKey string }{
		"改了邮箱":   {"email", " new@example.invalid ", "", "new@example.invalid", "***@example.invalid", ""},
		"改了手机号":  {"sms", "", "13900001234", "13900001234", "", ""},
		"邮箱清空了":  {"email", "", "", "", "", "notification.recipient_address_missing"},
		"邮箱格式错":  {"email", "not-an-email", "", "", "", deliveryReasonEmailInvalid},
		"手机号格式错": {"sms", "", "12ab", "", "", deliveryReasonPhoneInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			ct := bizfixture.NewCommittedTenant(t)
			id := queueEmailDeliveries(t, ct, 1)[0]
			grantCodes(t, ct, "notification:delivery:retry")
			setContact(t, ct, test.email, test.phone)
			execDelivery(t, "UPDATE shared.notification_channel SET channel=$1 WHERE tenant_id=$2", test.channel, ct.ID)
			execDelivery(t, "UPDATE shared.notification_delivery SET channel=$1,status='failed',attempts=3 WHERE id=$2", test.channel, id)

			err := NewNotificationCenterService().Retry(ct.ActorContext(), id)

			if test.errorKey != "" {
				if expected := bizfixture.ExpectClientError(err, test.errorKey); expected != nil {
					t.Fatal(expected)
				}
				if row := readDelivery(t, id); row.Status != "failed" {
					t.Fatalf("a refused retry changed the delivery: %+v", row)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			attempts, receivers := drainDue(t, ct.ID, id, "sent", nil)
			if len(attempts) != 1 || attempts[0] != 4 || receivers[0] != test.want {
				t.Fatalf("attempt %v was sent to %v, want attempt 4 to %s", attempts, receivers, test.want)
			}
			if row := readDelivery(t, id); row.ReceiverMasked == "" || strings.Contains(row.ReceiverMasked, test.want) || (test.masked != "" && row.ReceiverMasked != test.masked) {
				t.Fatalf("masked receiver = %q", row.ReceiverMasked)
			}
		})
	}
}
