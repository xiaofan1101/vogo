package notification

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/bizfixture"
)

// 公告的接收人、短信变量随每次编辑和列表反复读写，必须有上限；超限时在写库前直接拒绝。
func TestNoticeEditRejectsOversizedRecipientsAndSMSVariablesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tooManyUsers := make([]int64, noticeMaxTargetUsers+1)
		for i := range tooManyUsers {
			tooManyUsers[i] = int64(i + 1)
		}
		smsVariables := func(count, keyLength, valueLength int) map[string]string {
			result := make(map[string]string, count)
			for i := range count {
				key := fmt.Sprintf("v%d", i)
				key += strings.Repeat("k", max(keyLength-len(key), 0))
				result[key] = strings.Repeat("值", valueLength)
			}
			return result
		}
		sms := func(variables map[string]string) *model.NoticeDeliverySettings {
			return &model.NoticeDeliverySettings{Channels: []string{"inbox", "sms"}, SMSTemplateId: 1, SMSVariables: variables}
		}
		cases := map[string]struct {
			input *model.NoticeCreateInput
			want  string
		}{
			"too many recipients": {
				input: &model.NoticeCreateInput{Title: "超限", Content: "内容", Type: 1, Status: 2, TargetType: "users", TargetIds: tooManyUsers},
				want:  fmt.Sprintf("最多 %d 人", noticeMaxTargetUsers),
			},
			"too many sms variables": {
				input: &model.NoticeCreateInput{Title: "超限", Content: "内容", Type: 1, Status: 2, TargetType: "all", DeliverySettings: sms(smsVariables(noticeSMSVariablesMaxKeys+1, 2, 1))},
				want:  fmt.Sprintf("最多 %d 个", noticeSMSVariablesMaxKeys),
			},
			"sms variable name too long": {
				input: &model.NoticeCreateInput{Title: "超限", Content: "内容", Type: 1, Status: 2, TargetType: "all", DeliverySettings: sms(smsVariables(1, noticeSMSVariableKeyMaxLength+1, 1))},
				want:  "短信变量名",
			},
			"sms variable value too long": {
				input: &model.NoticeCreateInput{Title: "超限", Content: "内容", Type: 1, Status: 2, TargetType: "all", DeliverySettings: sms(smsVariables(1, 2, noticeSMSVariableValueMaxLength+1))},
				want:  "短信变量值",
			},
		}
		for name, tc := range cases {
			if err := NewNoticeService().Create(ctx, tc.input); err == nil || !strings.Contains(err.Error(), tc.want) {
				return fmt.Errorf("%s must be rejected with %q, got %v", name, tc.want, err)
			}
		}
		return nil
	})
}

// 全部用户的公告不保存接收人；没选短信渠道时不保存短信模板和变量。
func TestNoticeEditKeepsOnlySettingsThatApplyPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		title := fmt.Sprintf("全员草稿-%d", f.User)
		if err := NewNoticeService().Create(ctx, &model.NoticeCreateInput{
			Title: title, Content: "内容", Type: 1, Status: 2, TargetType: "all", TargetIds: []int64{f.User, f.Actor},
			DeliverySettings: &model.NoticeDeliverySettings{Channels: []string{"inbox"}, SMSTemplateId: 42, SMSVariables: map[string]string{"code": "123456"}},
		}); err != nil {
			return err
		}
		var stored entity.AdminNotice
		if err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: consts.DefaultTenantId, Title: title}).
			Fields("id,target_type,target_ids,delivery_settings").Scan(&stored); err != nil {
			return err
		}
		if stored.Id == 0 {
			return fmt.Errorf("the draft was not saved")
		}
		if stored.TargetType != "all" || len(stored.TargetIds.Array()) != 0 {
			return fmt.Errorf("a notice for all users must not keep recipients, got %s %s", stored.TargetType, stored.TargetIds.MustToJsonString())
		}
		settings := noticeDeliverySettings(stored.DeliverySettings)
		if settings.SMSTemplateId != 0 || len(settings.SMSVariables) != 0 {
			return fmt.Errorf("an inbox-only notice must not keep SMS settings, got %s", stored.DeliverySettings.MustToJsonString())
		}
		return nil
	})
}
