package sms

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/utility/snowflake"
)

// smsProviderProbeKey 是短信服务商实现（library/sms）每次真正发起调用前都要读的出站地址白名单配置。
const smsProviderProbeKey = "security.outboundHttp.allowedPrivateOrigins"

// smsProviderProbe 给全局配置包一层：读到 smsProviderProbeKey 就记一次服务商调用，并在第一次调用时执行 beforeCall，
// 相当于在“已写入发送中记录、还没拿到服务商结果”的位置插桩，不用改业务代码。
type smsProviderProbe struct {
	gcfg.Adapter
	calls      int
	beforeCall func()
}

func (p *smsProviderProbe) Get(ctx context.Context, pattern string) (any, error) {
	if pattern == smsProviderProbeKey {
		p.calls++
		if hook := p.beforeCall; hook != nil {
			p.beforeCall = nil
			hook()
		}
	}
	return p.Adapter.Get(ctx, pattern)
}

func installSmsProviderProbe(t *testing.T) *smsProviderProbe {
	t.Helper()
	previous := g.Cfg().GetAdapter()
	probe := &smsProviderProbe{Adapter: previous}
	g.Cfg().SetAdapter(probe)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
	return probe
}

// notify 用 HTTP 网关渠道发一条通知短信。网关地址是本机地址，出站策略一律拒绝，服务商调用明确失败、不发出网络请求。
func (fx smsSecurityFixture) notify(requestID string) (*model.SmsSendOutput, error) {
	channel := model.NotificationChannelInput{Channel: "sms", Status: 1, Provider: "http",
		Endpoint: "https://127.0.0.1:9/send", Token: "fixture-token"}
	return SMS().SendForNotification(fx.ctx, &model.SmsSendInput{TemplateId: fx.templateID, RequestId: requestID,
		Phone: smsTestPhone, Variables: map[string]string{"name": "张三"}}, &channel)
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
// 之后迟到的服务商结果不能覆盖这个终态，这次发送报“发送状态已变化”。
func TestSmsLateProviderResultDoesNotOverwriteFinalStatusPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	probe := installSmsProviderProbe(t)
	requestID := SystemSmsRequestID("notification", snowflake.GenID(), 1)
	var replay *model.SmsSendOutput
	var replayErr error
	probe.beforeCall = func() {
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
	if probe.calls != 1 {
		t.Fatalf("provider called %d times, want 1 (the replay must not call it)", probe.calls)
	}
}

// 同一操作人用同一请求号重放：不再调用服务商，原样返回第一次的发送记录和状态。
// 别的操作人拿同一请求号来发不算重放，直接拒绝，也不调用服务商。
func TestSmsReplayWithSameRequestIDSkipsProviderPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	probe := installSmsProviderProbe(t)
	requestID := SystemSmsRequestID("notification", snowflake.GenID(), 1)

	first, err := fx.notify(requestID)
	if smsErrorKey(err) != "sms.send_failed" || first == nil || first.Status != "failed" || first.LogId == 0 {
		t.Fatalf("first send = %+v, %v; want a definite provider failure", first, err)
	}
	second, err := fx.notify(requestID)
	if probe.calls != 1 {
		t.Fatalf("provider called %d times for one request id, want 1", probe.calls)
	}
	if err != nil || second == nil || second.LogId != first.LogId || second.Status != "failed" {
		t.Fatalf("replay = %+v, %v; want the first result %+v", second, err, first)
	}

	other := fx
	other.ctx = bizctx.WithValues(context.Background(), bizctx.Values{TenantID: fx.tenantID, UserID: snowflake.GenID()})
	if _, err := other.notify(requestID); smsErrorKey(err) != "sms.request_id_used" {
		t.Fatalf("another operator reusing the request id got %v, want sms.request_id_used", err)
	}
	if probe.calls != 1 {
		t.Fatalf("provider called %d times after another operator reused the request id, want 1", probe.calls)
	}
	if _, _, rows := fx.sendLogState(t, requestID); rows != 1 {
		t.Fatalf("request id has %d send records, want 1", rows)
	}
}
