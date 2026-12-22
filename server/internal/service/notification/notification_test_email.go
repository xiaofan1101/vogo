package notification

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
	"vogo/internal/library/ratelimit"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationchannel "vogo/internal/service/notification/channel"
	notificationreceiver "vogo/internal/service/notification/receiver"
)

// testEmailLimit、testEmailWindow：每个账号每分钟最多发 5 封测试邮件。够连续改几次配置来试，又不能当成刷信或扫端口的入口。
const (
	testEmailLimit  = 5
	testEmailWindow = time.Minute
)

// sendTestEmail 是测试邮件的发送入口；测试换成假的，不连真实服务器。
var sendTestEmail = notification.SendEmailWithConfig

// TestEmail 用表单当前填写的邮件配置给当前账号自己的邮箱发一封真实邮件，不保存配置、不写投递记录。留空的密码按保存时的规则补成
// 已保存的值：改了邮件服务器要重新填写，否则不知道密码的管理员可以让它发往自己的服务器。
func (s *NotificationCenterService) TestEmail(ctx context.Context, input model.NotificationChannelInput) (*model.NotificationTestResult, error) {
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return nil, gerror.New("测试邮件不能在数据库事务里发送")
	}
	if err := requireNotificationPermission(ctx, "notification:channel:manage"); err != nil {
		return nil, err
	}
	// 不看表单里的启用状态：先测通再启用，配置要按启用的标准检查完整。
	input.Channel, input.Status = "email", consts.StatusEnabled
	receiver := ""
	tenant, userID := bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx)
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		_, previous, err := notificationchannel.NotificationChannelTx(ctx, tx, tenant, input.Channel)
		if err != nil {
			return err
		}
		if input, err = completeNotificationChannelInput(input, previous); err != nil {
			return err
		}
		email, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID, Status: consts.StatusEnabled}).Value("email")
		receiver = strings.TrimSpace(email.String())
		return err
	})
	if err != nil {
		return nil, err
	}
	if receiver == "" {
		return nil, inputerror.Invalid("notification.test_email_address_missing")
	}
	if err = notification.ValidateReceiver(input.Channel, receiver); err != nil {
		return nil, inputerror.Invalid(deliveryReasonEmailInvalid)
	}
	if !ratelimit.Default().AllowKey(ctx, "notification-test-email", tenant+":"+strconv.FormatInt(userID, 10), testEmailLimit, testEmailWindow).Allowed {
		return nil, inputerror.New(consts.CodeTooManyRequests, "notification.test_email_too_frequent")
	}
	result := &model.NotificationTestResult{Status: "sent", Receiver: notificationreceiver.MaskMonitorReceiver(receiver)}
	sendErr := sendTestEmail(ctx, smtpConfig(input), receiver, i18n.T(ctx, "notification.test_email_title", nil), i18n.T(ctx, "notification.test_email_content", nil))
	if sendErr == nil {
		return result, nil
	}
	result.Status = emailFailureStatus(sendErr)
	result.Reason, _ = deliveryFailureReason(result.Status, sendErr)
	g.Log().Warningf(ctx, "测试邮件没有送达 status=%s reason=%s", result.Status, result.Reason.Key)
	return result, nil
}

// smtpConfig 取出邮件渠道的发信参数。
func smtpConfig(in model.NotificationChannelInput) notification.SMTPConfig {
	return notification.SMTPConfig{Host: in.Host, Port: in.Port, Username: in.Username, Password: in.Password, From: in.From, TLSMode: in.TLSMode}
}

// emailFailureStatus 区分邮件明确没有送出（failed）和提交后没等到确认（unknown）。
func emailFailureStatus(err error) string {
	if notification.IsUncertainDelivery(err) {
		return "unknown"
	}
	return "failed"
}
