package sms

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/utility/snowflake"
)

const (
	// fakeSmsProviderMessageID 是假服务商发送成功时返回的消息 ID。
	fakeSmsProviderMessageID = "fake-provider-message"
	// smsOtherTestPhone 是与 smsTestPhone 不同的另一个合法测试号码。
	smsOtherTestPhone = "13800138001"
)

// fakeSmsProvider 替换服务商调用：记下调用次数，在返回结果之前执行一次 beforeResult
// （相当于服务商结果还没回来时发生的事），然后返回发送成功。
type fakeSmsProvider struct {
	calls        int
	beforeResult func()
}

func installFakeSmsProvider(t *testing.T) *fakeSmsProvider {
	t.Helper()
	fake := &fakeSmsProvider{}
	previous := sendSMSToProvider
	sendSMSToProvider = func(context.Context, SmsPreparedSend, string, model.NotificationChannelInput, time.Duration) (string, error) {
		fake.calls++
		if hook := fake.beforeResult; hook != nil {
			fake.beforeResult = nil
			hook()
		}
		return fakeSmsProviderMessageID, nil
	}
	t.Cleanup(func() { sendSMSToProvider = previous })
	return fake
}

// notify 用 HTTP 网关渠道给测试号码发一条通知短信；服务商调用由 installFakeSmsProvider 替换，渠道配置只用来通过校验。
func (fx smsSecurityFixture) notify(requestID string) (*model.SmsSendOutput, error) {
	return fx.notifyWith(requestID, smsTestPhone, "张三")
}

func (fx smsSecurityFixture) notifyWith(requestID, phone, name string) (*model.SmsSendOutput, error) {
	channel := model.NotificationChannelInput{Channel: "sms", Status: 1, Provider: "http",
		Endpoint: "https://sms.example.test/send", Token: "fixture-token"}
	return SMS().SendForNotification(fx.ctx, &model.SmsSendInput{TemplateId: fx.templateID, RequestId: requestID,
		Phone: phone, Variables: map[string]string{"name": name}}, &channel)
}

// sendLogState 读出请求号对应发送记录的状态和报错编码，并返回这个请求号的记录条数。
func (fx smsSecurityFixture) sendLogState(t *testing.T, requestID string) (status, errorKey string, rows int) {
	t.Helper()
	records, err := g.DB().GetAll(fx.ctx, "SELECT status, error FROM shared.sms_send_log WHERE tenant_id=$1 AND request_id=$2", fx.tenantID, requestID)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) == 0 {
		return "", "", 0
	}
	return records[0]["status"].String(), records[0]["error"].String(), len(records)
}

func smsErrorKey(err error) string {
	message, _ := inputerror.Message(err)
	return message.Key
}

// 发送结果只在记录仍是“发送中”时写入。服务商调用还没返回时，同一请求号在 15 分钟后重放，已把记录改判为“结果未确认”；
// 之后迟到的服务商成功结果不能覆盖这个终态，这次发送报“发送状态已变化”。
func TestSmsLateProviderResultDoesNotOverwriteFinalStatusPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	provider := installFakeSmsProvider(t)
	requestID := SystemSmsRequestID("notification", snowflake.GenID(), 1)
	var replay *model.SmsSendOutput
	var replayErr error
	provider.beforeResult = func() {
		if _, replayErr = g.DB().Exec(fx.ctx, "UPDATE shared.sms_send_log SET created_at = now() - interval '16 minutes' WHERE tenant_id=$1 AND request_id=$2",
			fx.tenantID, requestID); replayErr == nil {
			replay, replayErr = fx.notify(requestID)
		}
	}

	_, err := fx.notify(requestID)

	if replayErr != nil || replay == nil || replay.Status != "unknown" {
		t.Fatalf("replay after 15 minutes = %+v, %v; want the record marked unknown", replay, replayErr)
	}
	if status, errorKey, _ := fx.sendLogState(t, requestID); status != "unknown" || errorKey != "sms.send_result_timeout_unconfirmed" {
		t.Fatalf("late provider result overwrote the final record: status=%q error=%q", status, errorKey)
	}
	if key := smsErrorKey(err); key != "sms.send_status_changed" {
		t.Fatalf("late provider result returned %v, want sms.send_status_changed", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider called %d times, want 1 (the replay must not call it)", provider.calls)
	}
}

// 同一操作人用同一请求号重放：不再调用服务商，原样返回第一次的发送记录和状态。
// 别的操作人拿同一请求号来发不算重放，直接拒绝，也不调用服务商。
func TestSmsReplayWithSameRequestIDSkipsProviderPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	provider := installFakeSmsProvider(t)
	requestID := SystemSmsRequestID("notification", snowflake.GenID(), 1)

	first, err := fx.notify(requestID)
	if err != nil || first == nil || first.Status != "sent" || first.LogId == 0 {
		t.Fatalf("first send = %+v, %v; want it sent", first, err)
	}
	second, err := fx.notify(requestID)
	if provider.calls != 1 {
		t.Fatalf("provider called %d times for one request id, want 1", provider.calls)
	}
	if err != nil || second == nil || second.LogId != first.LogId || second.Status != "sent" {
		t.Fatalf("replay = %+v, %v; want the first result %+v", second, err, first)
	}

	other := fx
	other.ctx = bizctx.WithValues(context.Background(), bizctx.Values{TenantID: fx.tenantID, UserID: snowflake.GenID()})
	if _, err := other.notify(requestID); smsErrorKey(err) != "sms.request_id_used" {
		t.Fatalf("another operator reusing the request id got %v, want sms.request_id_used", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider called %d times after another operator reused the request id, want 1", provider.calls)
	}
	if _, _, rows := fx.sendLogState(t, requestID); rows != 1 {
		t.Fatalf("request id has %d send records, want 1", rows)
	}
}

// 同一操作人复用请求号只能原样重放：换了号码或模板变量就不是同一个请求，报请求号已被使用，不调用服务商，
// 也不改第一次的发送记录。
func TestSmsRequestIDReuseWithDifferentContentIsRejectedPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	provider := installFakeSmsProvider(t)
	requestID := SystemSmsRequestID("notification", snowflake.GenID(), 1)
	if _, err := fx.notify(requestID); err != nil {
		t.Fatal(err)
	}
	for _, changed := range []struct{ name, phone, variable string }{
		{"another phone", smsOtherTestPhone, "张三"},
		{"other variables", smsTestPhone, "李四"},
	} {
		if _, err := fx.notifyWith(requestID, changed.phone, changed.variable); smsErrorKey(err) != "sms.request_id_used" {
			t.Fatalf("reusing the request id with %s got %v, want sms.request_id_used", changed.name, err)
		}
	}
	if provider.calls != 1 {
		t.Fatalf("provider called %d times, want 1 (changed content must not be sent)", provider.calls)
	}
	if status, _, rows := fx.sendLogState(t, requestID); rows != 1 || status != "sent" {
		t.Fatalf("request id has %d records with status %q, want the first send untouched", rows, status)
	}
}
