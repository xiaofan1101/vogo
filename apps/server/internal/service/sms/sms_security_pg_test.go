package sms

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/model"
	"vogo/internal/security/jobpayload"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

const smsTestPhone = "13800138000"

type smsSecurityFixture struct {
	ctx        context.Context
	tenantID   string
	templateID int64
	phoneHash  string
}

// newSmsSecurityFixture 建一个租户，登记启用的变量 name 和引用它的启用模板；不配置短信渠道，发送在调用网关前就会停下。
func newSmsSecurityFixture(t *testing.T) smsSecurityFixture {
	t.Helper()
	tenantID := pgtest.NewTenant(t)
	t.Cleanup(func() {
		for _, table := range []string{"shared.sms_send_log", "shared.sms_template", "shared.sms_variable"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM "+table+" WHERE tenant_id=$1", tenantID); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID, UserID: utility.GenID()})
	if _, err := SMS().VariableSave(ctx, &model.SmsVariableSaveInput{Code: "name", Name: "姓名", Example: "张三", Status: 1}); err != nil {
		t.Fatal(err)
	}
	templateID, err := SMS().TemplateSave(ctx, &model.SmsTemplateSaveInput{Code: "notice", Name: "通知", Content: "您好 {{name}}", Signature: "测试", Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return smsSecurityFixture{ctx: ctx, tenantID: tenantID, templateID: templateID, phoneHash: HashSMSPhone(key, smsTestPhone)}
}

// insertSendLogs 直接写入 count 条发给同一号码的发送记录。
func (fx smsSecurityFixture) insertSendLogs(t *testing.T, count int, requestPrefix string, createdBy int64) {
	t.Helper()
	for index := range count {
		if _, err := g.DB().Exec(fx.ctx, `INSERT INTO shared.sms_send_log (id, tenant_id, request_id, template_id, template_code, phone_masked, phone_hash, variables, status, created_by)
			VALUES ($1, $2, $3, $4, 'notice', $5, $6, '{"name":"张三"}'::jsonb, 'sent', $7)`,
			utility.GenID(), fx.tenantID, fmt.Sprintf("%s%d", requestPrefix, index), fx.templateID, MaskSMSPhone(smsTestPhone), fx.phoneHash, createdBy); err != nil {
			t.Fatal(err)
		}
	}
}

func (fx smsSecurityFixture) send(requestID string) error {
	_, err := SMS().Send(fx.ctx, &model.SmsSendInput{TemplateId: fx.templateID, RequestId: requestID, Phone: smsTestPhone, Variables: map[string]string{"name": "张三"}})
	return err
}

// 后台手动发送按号码和租户计额度：同一号码每小时 5 条以内，系统发送（通知、会员验证码）不占手动发送的额度。
func TestManualSmsSendEnforcesPhoneQuotaPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	fx.insertSendLogs(t, manualSmsPhoneHourLimit, "manual-request-", 0)
	if err := fx.send("manual-request-next1"); err == nil || !strings.Contains(err.Error(), "发送过于频繁") {
		t.Fatalf("the manual send beyond the hourly phone quota got %v, want a quota error", err)
	}

	other := newSmsSecurityFixture(t)
	if _, err := g.DB().Exec(other.ctx, `INSERT INTO shared.sms_send_log (id, tenant_id, request_id, template_id, template_code, phone_masked, phone_hash, variables, status)
		SELECT $1::bigint + n, $2, 'sys:notification:' || n || ':1', $3, 'notice', $4, $5, '{}'::jsonb, 'sent' FROM generate_series(1, 20) n`,
		utility.GenID(), other.tenantID, other.templateID, MaskSMSPhone(smsTestPhone), other.phoneHash); err != nil {
		t.Fatal(err)
	}
	if err := other.send("manual-request-first"); err == nil || strings.Contains(err.Error(), "发送过于频繁") {
		t.Fatalf("system sends must not use the manual quota, got %v (want the missing-channel error)", err)
	}
}

// 幂等键只认自己的请求：别人用过的请求标识一律拒绝，不能借“号码对上就复用”判断某号码是否收过短信。
func TestSmsRequestIDsOnlyReuseTheCallersOwnSendsPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	fx.insertSendLogs(t, 1, "someone-elses-key-", utility.GenID())
	if err := fx.send("someone-elses-key-0"); err == nil || !strings.Contains(err.Error(), "幂等键已被其他请求使用") {
		t.Fatalf("reusing another operator's request id with the same payload got %v, want rejection", err)
	}
}

// 按号码查询按脱敏后的号码比对：查询能匹配到的不超过列表里本来就看得到的信息，不能借精确匹配还原完整号码。
func TestSmsLogPhoneFilterMatchesTheMaskedNumberPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	fx.insertSendLogs(t, 1, "first-phone-key-", 0)
	key, err := jobpayload.Key(fx.ctx)
	if err != nil {
		t.Fatal(err)
	}
	const sameMask = "13899998000"
	if _, err := g.DB().Exec(fx.ctx, `INSERT INTO shared.sms_send_log (id, tenant_id, request_id, template_id, template_code, phone_masked, phone_hash, variables, status)
		VALUES ($1, $2, 'second-phone-key-0', $3, 'notice', $4, $5, '{}'::jsonb, 'sent')`, utility.GenID(), fx.tenantID, fx.templateID, MaskSMSPhone(sameMask), HashSMSPhone(key, sameMask)); err != nil {
		t.Fatal(err)
	}
	list, err := SMS().LogList(fx.ctx, &model.SmsLogListInput{Page: 1, PageSize: 10, Phone: smsTestPhone})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 2 {
		t.Fatalf("phone filter matched %d records, want every record with the same masked number", list.Total)
	}
}

// 模板和变量的 ID 只能由服务端生成：负数 ID 新建的记录之后任何接口都改不了、停不了、删不了。
func TestSmsSaveRejectsNegativeIDsPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	if _, err := SMS().TemplateSave(fx.ctx, &model.SmsTemplateSaveInput{Id: -1, Code: "negative", Name: "负数", Content: "固定内容", Signature: "测试", Status: 1}); err == nil {
		t.Fatal("a template was created with a negative id")
	}
	if _, err := SMS().VariableSave(fx.ctx, &model.SmsVariableSaveInput{Id: -1, Code: "negative", Name: "负数", Status: 1}); err == nil {
		t.Fatal("a variable was created with a negative id")
	}
}

// 启停接口和保存接口一样：被模板引用的变量不能停用，否则引用它的模板和排队中的通知短信都会失败。
func TestSmsVariableStatusRejectsDisablingReferencedVariablesPostgres(t *testing.T) {
	fx := newSmsSecurityFixture(t)
	list, err := SMS().VariableList(fx.ctx, &model.SmsVariableListInput{Page: 1, PageSize: 10})
	if err != nil || len(list.Items) != 1 {
		t.Fatalf("variables = %+v, err = %v", list, err)
	}
	if err := SMS().VariableStatus(fx.ctx, []int64{list.Items[0].Id}, 2); err == nil {
		t.Fatal("a variable referenced by a template was disabled")
	}
}
