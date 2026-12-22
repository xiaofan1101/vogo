package notification

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/cleanupcatalog"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/notification"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationchannel "vogo/internal/service/notification/channel"
	notificationreceiver "vogo/internal/service/notification/receiver"
	smsservice "vogo/internal/service/sms"
	systemopenapi "vogo/internal/service/system/openapi"
	phonevalidation "vogo/utility/phone"
)

// 写进 notification_delivery.error 的原因存编码（没有参数），读出时按查看人的语言渲染（见 deliveryErrorText）。
// 备份恢复等其他模块写进这一列的原因也是各自领域的编码。
const (
	deliveryReasonAddressMissing     = "notification.delivery_address_missing"
	deliveryReasonEmailInvalid       = "notification.delivery_email_invalid"
	deliveryReasonPhoneInvalid       = "notification.delivery_phone_invalid"
	deliveryReasonNoticeWithdrawn    = "notification.delivery_notice_withdrawn"
	deliveryReasonSendingInterrupted = "notification.delivery_sending_interrupted"
	deliveryReasonTargetInactive     = "notification.delivery_target_inactive"
	deliveryReasonChannelFailed      = "notification.delivery_channel_failed"
	deliveryReasonUnconfirmed        = "notification.delivery_unconfirmed"
	deliveryReasonPayloadUnreadable  = "notification.delivery_payload_unreadable"
)

// deliveryErrorText 按查看人的语言渲染投递记录的原因。
func deliveryErrorText(ctx context.Context, stored string, params *gjson.Json) string {
	return i18n.Stored(ctx, stored, params.String())
}

func lockNotificationTenantTx(ctx context.Context, tx gdb.TX, tenant string) error {
	row, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenant}).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return inputerror.Invalid("tenant.not_found")
	}
	return nil
}

func noticeDeliverySettings(value *gjson.Json) model.NoticeDeliverySettings {
	result := model.NoticeDeliverySettings{Channels: []string{"inbox"}, SMSVariables: map[string]string{}}
	if value != nil {
		_ = value.Scan(&result)
	}
	if len(result.Channels) == 0 {
		result.Channels = []string{"inbox"}
	}
	return result
}

// prepareNoticeDeliverySettingsTx 返回公告要保存的渠道设置，previous 是保存前的公告（新增时为空）。
// 已经发布过、渠道设置又没改的不再核对渠道：保存不会再发到外部，之后停用了渠道也要能改错字；补发时会重新核对。
func prepareNoticeDeliverySettingsTx(ctx context.Context, tx gdb.TX, tenant string, previous entity.AdminNotice, input *model.NoticeDeliverySettings) (model.NoticeDeliverySettings, error) {
	stored := noticeDeliverySettings(previous.DeliverySettings)
	if input == nil {
		return stored, nil
	}
	result := *input
	channels, err := normalizeNotificationChannels(result.Channels)
	if err != nil {
		return result, err
	}
	result.Channels = channels
	if len(channels) == 1 || previous.PublishedAt != nil && sameNoticeDeliverySettings(stored, result) {
		return result, nil
	}
	if err := requireNotificationPermission(ctx, "notification:send"); err != nil {
		return result, err
	}
	return result, validateNoticeExternalSettingsTx(ctx, tx, tenant, result)
}

func sameNoticeDeliverySettings(a, b model.NoticeDeliverySettings) bool {
	return slices.Equal(a.Channels, b.Channels) && a.SMSTemplateId == b.SMSTemplateId && maps.Equal(a.SMSVariables, b.SMSVariables)
}

func validateNoticeExternalSettingsTx(ctx context.Context, tx gdb.TX, tenant string, settings model.NoticeDeliverySettings) error {
	for _, channel := range settings.Channels {
		if channel == "inbox" {
			continue
		}
		row, err := channelRowTx(ctx, tx, tenant, channel)
		if err != nil {
			return err
		}
		if row.Id == 0 || row.Status != 1 {
			return inputerror.Invalid("notification.channel_setup_required", i18n.Params{"channel": channel})
		}
		if channel == "sms" {
			var template entity.SmsTemplate
			if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenant, Id: settings.SMSTemplateId, Status: 1}).Fields("id,content").LockUpdate().Scan(&template); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if template.Id == 0 {
				return inputerror.Invalid("notification.sms_template_required")
			}
			if _, _, err := smsservice.RenderSmsTemplate(template.Content, settings.SMSVariables); err != nil {
				return err
			}
		}
	}
	return nil
}

// channelRowTx 读渠道的编号和状态，不解密配置。
func channelRowTx(ctx context.Context, tx gdb.TX, tenant, channel string) (entity.NotificationChannel, error) {
	var row entity.NotificationChannel
	err := dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: tenant, Channel: channel}).Fields("id,channel,status").Scan(&row)
	if pgmodel.IsNoRows(err) {
		err = nil
	}
	return row, err
}

func cancelNoticeDeliveriesTx(ctx context.Context, tx gdb.TX, tenant string, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant}).WhereIn("notice_id", ids).WhereIn("status", []string{"queued", "failed"}).Data(do.NotificationDelivery{Status: "cancelled", Error: deliveryReasonNoticeWithdrawn}).Update()
	return err
}

// 返回投递记录、总数和总数是否到了上限（页面列表只数到 pgmodel.ListTotalCap 条）。
func (s *NotificationCenterService) Deliveries(ctx context.Context, input model.NotificationDeliveryInput) ([]model.NotificationDeliveryItem, int, bool, error) {
	if err := requireNotificationPermission(ctx, "notification:delivery:list"); err != nil {
		return nil, 0, false, err
	}
	if input.Page < 1 {
		input.Page = 1
	}
	if input.PageSize < 1 || input.PageSize > 100 {
		input.PageSize = 20
	}
	span, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, 0, false, err
	}
	// 页面列表：总数只数到上限，只能翻看前面这些。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err = pgmodel.CheckListPage(ctx, input.Page, input.PageSize); err != nil {
		return nil, 0, false, err
	}
	result := []model.NotificationDeliveryItem{}
	total, totalCapped := 0, false
	err = tenancy.WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		q := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: bizctx.TenantIDOrDefault(ctx)})
		if input.Keyword != "" {
			q = q.Where("(title ILIKE ? OR user_name ILIKE ?)", pgmodel.LikeContains(input.Keyword), pgmodel.LikeContains(input.Keyword))
		}
		if input.Channel != "" {
			q = q.Where("channel", input.Channel)
		}
		if input.Status != "" {
			q = q.Where("status", input.Status)
		}
		if input.NoticeId > 0 {
			q = q.Where("notice_id", input.NoticeId)
		}
		q = span.Apply(q, "created_at")
		var err error
		total, totalCapped, err = pgmodel.ListTotal(ctx, q)
		if err != nil {
			return err
		}
		return deliveryPageModel(ctx, tx, q, total, totalCapped).Order(listfilter.Order(ctx, "delivery", "", "created_at DESC, id DESC")).Page(input.Page, input.PageSize).Scan(&result)
	})
	for index := range result {
		result[index].Error = deliveryErrorText(ctx, result[index].Error, result[index].TextParams)
	}
	return result, total, totalCapped, err
}

// deliveryListFields 是投递记录列表返回的列。
const deliveryListFields = "id,notice_id,title,user_name,receiver_masked,channel,status,attempts,error,text_params,created_at,sent_at"

// deliveryPageModel 返回取一页投递记录的查询（调用方再加排序和分页）。总数没到上限时（命中不到 pgmodel.ListTotalCap 条），
// 先按筛选条件取出全部命中行，再按时间排序取这一页：子查询带 LIMIT，数据库不会把它并进外层，只能按条件取数。
// 不这样做时，数据库估计筛选条件（关键字、渠道、状态一起筛）能命中很多行，会按时间索引倒着扫、边扫边筛，想凑够一页就停；
// 实际只命中几条甚至一条没有时要把这个租户的投递记录全部扫完（1000 万条的租户超过 60 秒）。
// 总数到了上限说明命中的行足够多，按时间索引倒着扫很快凑够一页，用原来的查询。
func deliveryPageModel(ctx context.Context, tx gdb.TX, q *gdb.Model, total int, totalCapped bool) *gdb.Model {
	if totalCapped || total > pgmodel.ListTotalCap {
		return q.Fields(deliveryListFields)
	}
	matched := q.Clone().Fields(deliveryListFields).Limit(pgmodel.ListTotalCap + 1)
	// 外层要 Unscoped，理由同 pgmodel.ListTotal：不让 GoFrame 在外层补子查询里那些表的条件。外层也要写明列：
	// 从子查询取数时 GoFrame 认不出表的列，会按结果结构体的字段名（Id、NoticeId……）去取。
	return tx.Model("(?) AS matched", matched).Ctx(ctx).Unscoped().Fields(deliveryListFields)
}

func (s *NotificationCenterService) Retry(ctx context.Context, id int64) error {
	if err := requireNotificationPermission(ctx, "notification:delivery:retry"); err != nil {
		return err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var row entity.NotificationDelivery
		if err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant, Id: id}).Fields("id,tenant_id,notice_id,user_id,channel,status,payload,attempts").LockUpdate().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Id == 0 || !notificationRetryAllowed(row.Status) {
			return inputerror.Invalid("notification.retry_only_failed")
		}
		if err := validateNotificationDeliveryParentTx(ctx, tx, row); err != nil {
			return err
		}
		if row.Channel == "webhook" || isBotChannel(row.Channel) {
			result, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant, Id: id, Status: "failed"}).Data(do.NotificationDelivery{Status: "queued", Error: "", TextParams: i18n.ParamsJSON(nil), ScheduledAt: gtime.Now()}).Update()
			if err != nil {
				return err
			}
			return pgmodel.RequireSingleRow(result, "notification.delivery_changed")
		}
		user, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: row.UserId, Status: 1}).Fields("email,phone").One()
		if err != nil {
			return err
		}
		plain, err := envelope.DecryptJSONObject(ctx, tenant, row.Id, notificationchannel.NotificationPayloadPurpose, row.Payload.Map())
		if err != nil {
			return err
		}
		// 只有明确失败的投递能重试，以前的请求没有送达；每次发送的请求标识都带新的次数，换地址不会和以前的请求混淆。
		// 所以重试一律发到账号当前的邮箱、手机号。
		receiver, err := deliveryAddress(row.Channel, user["email"].String(), user["phone"].String())
		if err != nil {
			return err
		}
		plain["receiver"] = receiver
		encrypted, err := envelope.EncryptJSONObject(ctx, tenant, row.Id, notificationchannel.NotificationPayloadPurpose, plain)
		if err != nil {
			return err
		}
		masked := notificationreceiver.MaskMonitorReceiver(receiver)
		if row.Channel == "sms" {
			masked = smsservice.MaskSMSPhone(receiver)
		}
		result, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant, Id: id, Status: "failed"}).Data(do.NotificationDelivery{Status: "queued", Error: "", TextParams: i18n.ParamsJSON(nil), ScheduledAt: gtime.Now(), Payload: gjson.New(encrypted), ReceiverMasked: masked}).Update()
		if err != nil {
			return err
		}
		return pgmodel.RequireSingleRow(result, "notification.delivery_changed")
	})
}

// deliveryAddress 返回重试时要发到的地址，账号没有登记或格式不对时直接报清楚，不放回队列。
func deliveryAddress(channel, email, phone string) (string, error) {
	receiver := strings.TrimSpace(email)
	if channel == "sms" {
		receiver = strings.TrimSpace(phone)
	}
	if receiver == "" {
		return "", inputerror.Invalid("notification.recipient_address_missing")
	}
	if channel == "sms" {
		if phonevalidation.ValidateOptionalPhone(receiver) != nil {
			return "", inputerror.Invalid(deliveryReasonPhoneInvalid)
		}
		return receiver, nil
	}
	if notification.ValidateReceiver("email", receiver) != nil {
		return "", inputerror.Invalid(deliveryReasonEmailInvalid)
	}
	return receiver, nil
}

func validateNotificationDeliveryParentTx(ctx context.Context, tx gdb.TX, row entity.NotificationDelivery) error {
	if err := systemopenapi.ActiveManagedAPITenantTx(ctx, tx, row.TenantId); err != nil {
		if gerror.Code(err).Code() == consts.CodeNoPermission {
			return inputerror.Invalid("notification.tenant_unavailable")
		}
		return err
	}
	parents := []*gdb.Model{dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: row.TenantId, Id: row.NoticeId, Status: 1})}
	// 发到群或 Webhook 的投递没有收件账号，只看公告；发给个人的（邮件、短信、机器人私信）还要账号有效并且仍是接收人。
	if row.UserId != 0 {
		parents = append(parents, dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: row.TenantId, Id: row.UserId, Status: 1}), dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: row.TenantId, NoticeId: row.NoticeId, UserId: row.UserId}))
	}
	for _, q := range parents {
		count, err := q.Count()
		if err != nil {
			return err
		}
		if count == 0 {
			return inputerror.Invalid("notification.message_or_recipient_inactive")
		}
	}
	channel, err := channelRowTx(ctx, tx, row.TenantId, row.Channel)
	if err != nil {
		return err
	}
	if channel.Id == 0 || channel.Status != 1 {
		return inputerror.Invalid("notification.channel_not_enabled")
	}
	return nil
}

func init() {
	// 平时投递调度在租户队列空了时顺带清理（claimNotificationDeliveryTx），这里对每个启用的租户清理一批。
	cleanupcatalog.Register("notification:deliveries", func(ctx context.Context) error {
		tenants, err := activeNotificationTenants(ctx)
		if err != nil {
			return err
		}
		var errs []error
		for _, tenant := range tenants {
			errs = append(errs, tenancy.WithTenantContext(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant}), tenant, func(ctx context.Context, tx gdb.TX) error {
				return cleanupNotificationDeliveriesTx(ctx, tx, tenant)
			}))
		}
		return errors.Join(errs...)
	})
}

// deliveryRetentionDays 是投递记录的保留天数，从写入时算起。
const deliveryRetentionDays = 90

// cleanupNotificationDeliveriesTx 删除一批终态的、过了保留期的投递记录。
func cleanupNotificationDeliveriesTx(ctx context.Context, tx gdb.TX, tenant string) error {
	ids, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant}).WhereIn("status", []string{"sent", "failed", "unknown", "cancelled"}).WhereLT("created_at", gtime.New(time.Now().AddDate(0, 0, -deliveryRetentionDays))).Fields("id").Order("created_at,id").Limit(250).Array()
	if err != nil || len(ids) == 0 {
		return err
	}
	_, err = dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant}).WhereIn("id", ids).WhereIn("status", []string{"sent", "failed", "unknown", "cancelled"}).Delete()
	return err
}

func (s *NotificationCenterService) BatchRetry(ctx context.Context, ids []int64) error {
	return tenancy.Batch(ctx, ids, s.Retry)
}
