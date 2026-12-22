package member

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	smsservice "vogo/internal/service/sms"
)

// 会员短信登录的模板编号存在系统配置的 JSON 里：登记给短信模板的删除、停用检查，模板用着时不能删、不能停，
// 否则会员的短信登录、绑定手机、短信再验证全部发不出验证码。
func init() {
	smsservice.RegisterTemplateUsage(func(ctx context.Context, tx gdb.TX, tenantID string, templateID int64) (string, error) {
		settings, err := memberSMSConfigTx(ctx, tx, tenantID)
		if err != nil {
			return "", err
		}
		if settings.TemplateId == templateID {
			return "member_auth.sms_login_feature", nil
		}
		return "", nil
	})
}
