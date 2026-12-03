package sms

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/model"
)

// 通知投递用 sys: 开头的系统请求标识；模板缺少服务商要求的模板编号时在写发送记录前明确失败，不调用服务商。
func TestNotificationSmsChecksProviderTemplateBeforeLoggingPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	channel := model.NotificationChannelInput{Channel: "sms", Status: 1, Provider: "aliyun", AccessKeyId: "LTAIfixtureAccessKey",
		AccessKeySecret: "fixture-secret", ApiHost: "dysmsapi.aliyuncs.com"}
	requestID := SystemSmsRequestID("notification", 42, 1)
	result, err := SMS().SendForNotification(fx.ctx, &model.SmsSendInput{TemplateId: fx.templateID, RequestId: requestID,
		Phone: smsTestPhone, Variables: map[string]string{"name": "张三"}}, &channel)
	if err == nil || !strings.Contains(err.Error(), "模板 CODE") {
		t.Fatalf("send with a template lacking the provider template code = %v, want the template error", err)
	}
	if result == nil || result.Status != "failed" {
		t.Fatalf("result = %+v, want a definite failure", result)
	}
	count, err := g.DB().GetValue(fx.ctx, "SELECT count(*) FROM shared.sms_send_log WHERE tenant_id=$1 AND request_id=$2", fx.tenantID, requestID)
	if err != nil || count.Int() != 0 {
		t.Fatalf("send log rows = %v (err %v), want none", count, err)
	}

	// 手动请求标识不能冒充系统发送，系统请求标识也不能用于后台手动发送。
	if _, err := SMS().SendForNotification(fx.ctx, &model.SmsSendInput{TemplateId: fx.templateID, RequestId: "manual-request-0001",
		Phone: smsTestPhone, Variables: map[string]string{"name": "张三"}}, &channel); err == nil || !strings.Contains(err.Error(), "幂等键格式无效") {
		t.Fatalf("notification send with a manual request id = %v, want rejection", err)
	}
	if err := fx.send(requestID); err == nil || !strings.Contains(err.Error(), "幂等键格式无效") {
		t.Fatalf("manual send with a system request id = %v, want rejection", err)
	}
}
