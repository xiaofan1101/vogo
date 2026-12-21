package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	smsservice "vogo/internal/service/sms"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 会员短信登录用着的模板不能删除、不能停用（模板编号存在配置的 JSON 里，表上的引用检查看不到）；没被用的模板照常删除。
func TestSMSTemplateUsedByMemberLoginCannotBeDeletedOrDisabledPostgres(t *testing.T) {
	memberAuthTestEnvironment(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		used, unused := snowflake.GenID(), snowflake.GenID()
		for _, id := range []int64{used, unused} {
			if err := pgmodel.RequireOne(dao.SmsTemplate.Ctx(ctx).TX(tx).Data(do.SmsTemplate{Id: id, TenantId: consts.DefaultTenantId, Name: "模板占用测试", Code: fmt.Sprint(id), Content: "验证码 {{code}}", Status: 1}).Insert()); err != nil {
				return err
			}
		}
		settings := defaultMemberSMSSettings()
		settings.TemplateId, settings.ConfigVersion, settings.SecurityVersion = used, 1, 1
		if err := saveMemberSMSConfigTx(ctx, tx, consts.DefaultTenantId, settings); err != nil {
			return err
		}
		inUse := func(err error) bool {
			message, _ := inputerror.Message(err)
			return message.Key == "sms.template_in_use"
		}
		if err := smsservice.New().TemplateDelete(ctx, []int64{used}); !inUse(err) {
			return fmt.Errorf("deleting the member sign-in template = %v, want sms.template_in_use", err)
		}
		if err := smsservice.New().TemplateStatus(ctx, []int64{used}, consts.StatusDisabled); !inUse(err) {
			return fmt.Errorf("disabling the member sign-in template = %v, want sms.template_in_use", err)
		}
		if err := smsservice.New().TemplateDelete(ctx, []int64{unused}); err != nil {
			return fmt.Errorf("an unused template must be deletable: %w", err)
		}
		return nil
	})
}
