package logforward

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/utility/snowflake"
)

// 读取真实的平台加密渠道和内置短信模板，仅替换发送端。渠道、模板任一不可用时都不能发短信。
func TestPlatformNoticeRequiresEnabledSMSChannelAndTemplatePostgres(t *testing.T) {
	configureDB(t)
	const tenant = consts.DefaultTenantId
	const endpoint = "https://sms.example.invalid/notice"
	ctx := platformRequest()
	channelID := snowflake.GenID()
	var template entity.SmsTemplate
	err := tenancy.WithNewTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Fields("id,status").
			Where(do.SmsTemplate{TenantId: tenant, Code: NoticeSmsTemplateCode}).
			Scan(&template); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if template.Id == 0 {
			return gerror.Newf("初始化 SQL 缺少平台短信模板 %s", NoticeSmsTemplateCode)
		}
		settings, err := envelope.EncryptJSONObject(ctx, tenant, channelID, notificationchannel.NotificationChannelPurpose,
			map[string]any{"provider": "http", "endpoint": endpoint})
		if err != nil {
			return err
		}
		return pgmodel.RequireOne(dao.NotificationChannel.Ctx(ctx).TX(tx).Data(do.NotificationChannel{
			Id: channelID, TenantId: tenant, Channel: "sms", Status: consts.StatusEnabled, Settings: gjson.New(settings),
		}).Insert())
	})
	if err != nil {
		t.Fatal(err)
	}
	channelWhere := do.NotificationChannel{TenantId: tenant, Id: channelID}
	templateWhere := do.SmsTemplate{TenantId: tenant, Id: template.Id}
	t.Cleanup(func() {
		err := tenancy.WithNewTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			if err := pgmodel.RequireOne(dao.NotificationChannel.Ctx(ctx).TX(tx).Unscoped().Where(channelWhere).Delete()); err != nil {
				return err
			}
			return pgmodel.RequireOne(dao.SmsTemplate.Ctx(ctx).TX(tx).Where(templateWhere).
				Data(do.SmsTemplate{Code: NoticeSmsTemplateCode, Status: template.Status}).Update())
		})
		if err != nil {
			t.Errorf("恢复平台短信配置失败: %v", err)
		}
	})

	original := sendNoticeSMS
	t.Cleanup(func() { sendNoticeSMS = original })
	var sent []int64
	sendNoticeSMS = func(_ context.Context, input *model.SmsSendInput, channel *model.NotificationChannelInput) (*model.SmsSendOutput, error) {
		if channel.Endpoint != endpoint || channel.Provider != "http" || input.Phone != "13800138000" {
			t.Error("发送时应收到解密后的平台渠道和指定的管理员手机号")
		}
		sent = append(sent, input.TemplateId)
		return &model.SmsSendOutput{}, nil
	}
	target := entity.LogForwardTarget{Id: snowflake.GenID(), Revision: 1, Name: "测试外发", Kind: "http", LogTypes: gjson.New([]string{"operation"})}
	contacts := []noticeContact{{Id: snowflake.GenID(), Phone: "13800138000"}}
	for _, tc := range []struct {
		name, code                    string
		channelStatus, templateStatus int
		wantSend                      bool
	}{
		{"missing template", fmt.Sprintf("unused_%d", channelID), consts.StatusEnabled, consts.StatusEnabled, false},
		{"disabled template", NoticeSmsTemplateCode, consts.StatusEnabled, consts.StatusDisabled, false},
		{"disabled channel", NoticeSmsTemplateCode, consts.StatusDisabled, consts.StatusEnabled, false},
		{"enabled", NoticeSmsTemplateCode, consts.StatusEnabled, consts.StatusEnabled, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tenancy.WithNewTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
				if err := pgmodel.RequireOne(dao.NotificationChannel.Ctx(ctx).TX(tx).Where(channelWhere).
					Data(do.NotificationChannel{Status: tc.channelStatus}).Update()); err != nil {
					return err
				}
				return pgmodel.RequireOne(dao.SmsTemplate.Ctx(ctx).TX(tx).Where(templateWhere).
					Data(do.SmsTemplate{Code: tc.code, Status: tc.templateStatus}).Update())
			})
			if err != nil {
				t.Fatal(err)
			}
			sent = nil
			dispatchNoticeOutbound(ctx, target, "test-tenant", "测试租户", "disabled", contacts)
			if tc.wantSend {
				if len(sent) != 1 || sent[0] != template.Id {
					t.Fatal("启用后应使用平台日志外发模板发送一次")
				}
			} else if len(sent) != 0 {
				t.Fatal("缺少模板或渠道、模板禁用时不应发送短信")
			}
		})
	}
}
