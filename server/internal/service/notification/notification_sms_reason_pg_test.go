package notification

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// queueSMSDelivery 把夹具的邮件投递换成发往 endpoint 的短信投递，返回投递编号。
func queueSMSDelivery(t *testing.T, ct bizfixture.CommittedTenant, endpoint string) int64 {
	t.Helper()
	id, templateID := queueEmailDeliveries(t, ct, 1)[0], snowflake.GenID()
	t.Cleanup(func() {
		for _, table := range []string{"shared.sms_send_log", "shared.sms_template"} {
			execDelivery(t, "DELETE FROM "+table+" WHERE tenant_id=$1", ct.ID)
		}
	})
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Data(do.SmsTemplate{Id: templateID, TenantId: ct.ID, Code: "notice", Name: "公告短信", Content: "有一条新公告", Signature: "测试", Status: 1}).Insert(); err != nil {
			return err
		}
		channelID, err := dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: ct.ID}).Value("id")
		if err != nil {
			return err
		}
		settings, err := envelope.EncryptJSONObject(ctx, ct.ID, channelID.Int64(), notificationchannel.NotificationChannelPurpose, gconv.Map(model.NotificationChannelInput{
			Channel: "sms", Status: 1, Provider: "http", Endpoint: endpoint, Token: "fixture-token"}))
		if err != nil {
			return err
		}
		if _, err = dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: ct.ID, Id: channelID.Int64()}).Data(do.NotificationChannel{Channel: "sms", Settings: gjson.New(settings)}).Update(); err != nil {
			return err
		}
		payload, err := envelope.EncryptJSONObject(ctx, ct.ID, id, notificationchannel.NotificationPayloadPurpose, map[string]any{"receiver": noticeSMSPhone, "content": "正文", "smsTemplateId": templateID, "smsVariables": map[string]string{}})
		if err != nil {
			return err
		}
		_, err = dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: ct.ID, Id: id}).Data(do.NotificationDelivery{Channel: "sms", Payload: gjson.New(payload)}).Update()
		return err
	})
	return id
}

// 短信投递把服务商那一层的具体原因写进投递记录：地址被拦下的直接失败；连不上网关时短信没有发出，自动重试，
// 每次发送各有一条发送记录（请求标识不同）。
func TestSMSDeliveryRecordsTheProviderReasonPostgres(t *testing.T) {
	previous := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("dns unavailable") }}
	t.Cleanup(func() { net.DefaultResolver = previous })
	svc := NewNotificationCenterService()

	blocked := bizfixture.NewCommittedTenant(t)
	blockedID := queueSMSDelivery(t, blocked, "https://127.0.0.1/send")
	if err := svc.drainTenantDeliveries(context.Background(), blocked.ID, sendNotificationDelivery); err != nil {
		t.Fatal(err)
	}
	if row := readDelivery(t, blockedID); row.Status != "failed" || row.Error != "sms.endpoint_unsafe" {
		t.Fatalf("the blocked delivery is %+v", row)
	}

	offline := bizfixture.NewCommittedTenant(t)
	offlineID := queueSMSDelivery(t, offline, "https://gateway.example/send")
	for range 2 {
		execDelivery(t, "UPDATE shared.notification_delivery SET scheduled_at=NOW() WHERE id=$1", offlineID)
		if err := svc.drainTenantDeliveries(context.Background(), offline.ID, sendNotificationDelivery); err != nil {
			t.Fatal(err)
		}
	}
	row := readDelivery(t, offlineID)
	text := deliveryErrorText(context.Background(), row.Error, gjson.New(row.TextParams))
	if row.Status != "queued" || text != "稍后自动重试（2/5）：连不上短信 HTTP 网关，短信没有发出" {
		t.Fatalf("the unreachable gateway left %+v (%s)", row, text)
	}
	logs, err := g.DB().GetValue(context.Background(), "SELECT COUNT(DISTINCT request_id) FROM shared.sms_send_log WHERE tenant_id=$1 AND status='failed'", offline.ID)
	if err != nil || logs.Int() != 2 {
		t.Fatalf("two attempts left %d separate failed send logs (%v)", logs.Int(), err)
	}
}
