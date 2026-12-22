package notification

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationchannel "vogo/internal/service/notification/channel"
	notificationreceiver "vogo/internal/service/notification/receiver"
	smsservice "vogo/internal/service/sms"
	phonevalidation "vogo/utility/phone"
	"vogo/utility/snowflake"
)

// noticeDeliveryBatch 是一条语句写入或更新的投递记录数。一行约 15 个参数，离 PostgreSQL 单条语句 65535 个参数的上限很远；
// 每行还带一份加密的正文，一批太大会让单条语句过长。
const noticeDeliveryBatch = 500

// noticeDelivery 是一条公告在一个外部渠道要发到的一个地方。
type noticeDelivery struct {
	Channel   string
	UserID    int64  // 发到群或 Webhook 时为 0
	TargetKey string // 机器人目的地标识，其他渠道为空
	Kind      string // 机器人目的地的种类
	Name      string // 投递记录里显示的接收人、群或 Webhook 名称
	Receiver  string // 邮箱或手机号，完整值只写进加密载荷
	Problem   string // 发不了的原因编码；有值时投递直接记为失败
}

// noticeDeliveryKey 与唯一约束 notification_delivery_once_key 一致：一条公告对同一渠道的同一个地方只有一条投递。
type noticeDeliveryKey struct {
	channel   string
	userID    int64
	targetKey string
}

func (d noticeDelivery) key() noticeDeliveryKey {
	return noticeDeliveryKey{d.Channel, d.UserID, d.TargetKey}
}

// noticeOutbox 把一条公告写进外部渠道的投递队列：展开要发到的地方，按渠道拼内容、加密，分批写入。
type noticeOutbox struct {
	tenant   string
	notice   entity.AdminNotice
	settings model.NoticeDeliverySettings
	// webhook 是此刻的 Webhook 配置，随投递一起加密保存：之后改了配置，已经排队的消息不会改发到别处。
	webhook model.NotificationChannelInput
	now     time.Time
}

// newNoticeOutboxTx 核对操作人的外部发送权限和各渠道的配置。公告只发站内信时返回 nil。
func newNoticeOutboxTx(ctx context.Context, tx gdb.TX, tenant string, notice entity.AdminNotice) (*noticeOutbox, error) {
	settings := noticeDeliverySettings(notice.DeliverySettings)
	if len(settings.Channels) <= 1 {
		return nil, nil
	}
	if err := requireNotificationPermission(ctx, "notification:send"); err != nil {
		return nil, err
	}
	if err := validateNoticeExternalSettingsTx(ctx, tx, tenant, settings); err != nil {
		return nil, err
	}
	outbox := &noticeOutbox{tenant: tenant, notice: notice, settings: settings, now: time.Now()}
	if slices.Contains(settings.Channels, "webhook") {
		var err error
		if _, outbox.webhook, err = notificationchannel.NotificationChannelTx(ctx, tx, tenant, "webhook"); err != nil {
			return nil, err
		}
	}
	return outbox, nil
}

// deliveriesTx 展开这条公告此刻要发到的全部地方：先是群和 Webhook，再是给每个接收人的邮件和短信。
func (o *noticeOutbox) deliveriesTx(ctx context.Context, tx gdb.TX, users []int64) ([]noticeDelivery, error) {
	var shared, personal []noticeDelivery
	var personalChannels []string
	for _, channel := range o.settings.Channels {
		switch {
		case isBotChannel(channel):
			deliveries, err := botDeliveriesTx(ctx, tx, o.tenant, channel, users)
			if err != nil {
				return nil, err
			}
			shared = append(shared, deliveries...)
		case channel == "webhook":
			shared = append(shared, noticeDelivery{Channel: channel, Name: o.webhook.TargetName})
		case channel == "email" || channel == "sms":
			personalChannels = append(personalChannels, channel)
		}
	}
	if len(personalChannels) > 0 {
		contacts, err := noticeContactsTx(ctx, tx, o.tenant, users)
		if err != nil {
			return nil, err
		}
		personal = make([]noticeDelivery, 0, len(contacts)*len(personalChannels))
		for _, contact := range contacts {
			for _, channel := range personalChannels {
				personal = append(personal, contact.delivery(channel))
			}
		}
	}
	return append(shared, personal...), nil
}

// botDeliveriesTx 展开一个企业聊天软件渠道要发到的群，渠道开了私信时加上每个接收人。
func botDeliveriesTx(ctx context.Context, tx gdb.TX, tenant, channel string, users []int64) ([]noticeDelivery, error) {
	destinations, err := botDestinationsTx(ctx, tx, tenant, channel, users)
	if err != nil {
		return nil, err
	}
	if len(destinations) == 0 {
		return nil, inputerror.Invalid("notification.bot_target_required", i18n.Params{"channel": botChannelNames[channel]})
	}
	deliveries := make([]noticeDelivery, 0, len(destinations))
	for _, destination := range destinations {
		deliveries = append(deliveries, noticeDelivery{Channel: channel, UserID: destination.UserID, TargetKey: destination.Key, Kind: destination.Kind, Name: destination.Name})
	}
	return deliveries, nil
}

// noticeContact 是一个接收人此刻的联系方式。
type noticeContact struct {
	Id       int64
	Username string
	Email    string
	Phone    string
}

// noticeContactsTx 读接收人的联系方式，有人已停用就拒绝。不锁账号：发送前还会再核对账号是否有效，
// 而锁住全部账号会挡住这期间所有人的登录。
func noticeContactsTx(ctx context.Context, tx gdb.TX, tenant string, users []int64) ([]noticeContact, error) {
	contacts := make([]noticeContact, 0, len(users))
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Status: consts.StatusEnabled}).
		Where("id = ANY(?::bigint[])", pgmodel.Int64ArrayLiteral(users)).Fields("id,username,email,phone").Order("id").Scan(&contacts); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if len(contacts) != len(users) {
		return nil, inputerror.Invalid("notification.recipient_inactive")
	}
	return contacts, nil
}

// delivery 返回给这个人的一条邮件或短信；没有可用的地址时写明原因。
func (c noticeContact) delivery(channel string) noticeDelivery {
	result := noticeDelivery{Channel: channel, UserID: c.Id, Name: c.Username, Receiver: strings.TrimSpace(c.Email)}
	if channel == "sms" {
		result.Receiver = strings.TrimSpace(c.Phone)
	}
	switch {
	case result.Receiver == "":
		result.Problem = deliveryReasonAddressMissing
	case channel == "email" && notification.ValidateReceiver("email", result.Receiver) != nil:
		result.Problem = deliveryReasonEmailInvalid
	case channel == "sms" && phonevalidation.ValidateOptionalPhone(result.Receiver) != nil:
		result.Problem = deliveryReasonPhoneInvalid
	}
	return result
}

// masked 是投递记录里显示的收件地址。
func (d noticeDelivery) masked() string {
	switch d.Channel {
	case "email":
		return notificationreceiver.MaskMonitorReceiver(d.Receiver)
	case "sms":
		return smsservice.MaskSMSPhone(d.Receiver)
	}
	return d.Name
}

// encryptedPayload 按渠道拼好发送内容并加密，密文绑定投递编号。
func (o *noticeOutbox) encryptedPayload(ctx context.Context, id int64, d noticeDelivery) (map[string]any, error) {
	payload := map[string]any{"content": o.notice.Content}
	switch {
	case isBotChannel(d.Channel):
		payload["occurredAt"] = o.now.Format(time.RFC3339)
	case d.Channel == "webhook":
		payload["webhook"] = gconv.Map(o.webhook)
	default:
		payload["receiver"], payload["smsTemplateId"], payload["smsVariables"] = d.Receiver, o.settings.SMSTemplateId, o.settings.SMSVariables
	}
	return envelope.EncryptJSONObject(ctx, o.tenant, id, notificationchannel.NotificationPayloadPurpose, payload)
}

// insertTx 分批新增投递；没有可用地址的直接记为失败并写明原因。
func (o *noticeOutbox) insertTx(ctx context.Context, tx gdb.TX, deliveries []noticeDelivery) error {
	if err := validateNoticeContent(o.notice, o.now, deliveries); err != nil {
		return err
	}
	for batch := range slices.Chunk(deliveries, noticeDeliveryBatch) {
		rows := make([]do.NotificationDelivery, 0, len(batch))
		for _, d := range batch {
			id := snowflake.GenID()
			payload, err := o.encryptedPayload(ctx, id, d)
			if err != nil {
				return err
			}
			status := "queued"
			if d.Problem != "" {
				status = "failed"
			}
			rows = append(rows, do.NotificationDelivery{Id: id, TenantId: o.tenant, NoticeId: o.notice.Id, UserId: d.UserID, Title: o.notice.Title,
				UserName: d.Name, Channel: d.Channel, ReceiverMasked: d.masked(), TargetKey: d.TargetKey, Payload: gjson.New(payload),
				Status: status, Error: d.Problem, CreatedBy: bizctx.UserID(ctx)})
		}
		if _, err := dao.NotificationDelivery.Ctx(ctx).TX(tx).Data(rows).Batch(noticeDeliveryBatch).InsertIgnore(); err != nil {
			return err
		}
	}
	return nil
}

// validateNoticeContent 核对公告内容没有超出要用到的各渠道的限制：超出时拒绝，不截断、不拆分。
func validateNoticeContent(notice entity.AdminNotice, occurredAt time.Time, deliveries []noticeDelivery) error {
	type destination struct{ channel, kind string }
	checked := map[destination]bool{}
	for _, d := range deliveries {
		target := destination{d.Channel, d.Kind}
		if checked[target] {
			continue
		}
		checked[target] = true
		var err error
		if isBotChannel(d.Channel) {
			err = botplatform.ValidateContent(d.Channel, d.Kind, botplatform.Message{Title: notice.Title, Content: notice.Content, OccurredAt: occurredAt})
		} else if d.Channel == "webhook" {
			err = notification.ValidateEventContent(notice.Title, notice.Content)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// deliveryRewrite 是一条投递记录要改成的内容。
type deliveryRewrite struct {
	Id      int64          `json:"id,string"`
	Name    string         `json:"name"`
	Masked  string         `json:"masked"`
	Payload map[string]any `json:"payload"`
}

// rewriteDeliveriesTx 用一条语句改写一批投递记录，assignments 和 condition 是固定的 SQL 片段。每一行都要改到，
// 有一行的状态已经变了就整体报错回滚。
func rewriteDeliveriesTx(ctx context.Context, tx gdb.TX, tenant, title, assignments, condition string, rows []deliveryRewrite) error {
	if len(rows) == 0 {
		return nil
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return gerror.Wrap(err, "encode delivery rewrite")
	}
	result, err := tx.Ctx(ctx).Exec(`UPDATE notification_delivery d SET title=?, payload=v.payload, updated_at=now()`+assignments+`
		FROM jsonb_to_recordset(?::jsonb) AS v(id bigint, name text, masked text, payload jsonb)
		WHERE d.tenant_id=? AND d.id=v.id AND `+condition, title, string(raw), tenant)
	return pgmodel.RequireAffected(result, err, len(rows), "notification.delivery_changed")
}

// requeueTx 把失败和已取消的投递用此刻的标题、正文和地址重新排队。沿用原来的发送次数：
// 服务商的幂等键带发送次数，重新发送用的是新的键。
func (o *noticeOutbox) requeueTx(ctx context.Context, tx gdb.TX, deliveries map[int64]noticeDelivery) error {
	ids := make([]int64, 0, len(deliveries))
	list := make([]noticeDelivery, 0, len(deliveries))
	for id, d := range deliveries {
		ids, list = append(ids, id), append(list, d)
	}
	if err := validateNoticeContent(o.notice, o.now, list); err != nil {
		return err
	}
	slices.SortFunc(ids, cmp.Compare[int64])
	for batch := range slices.Chunk(ids, noticeDeliveryBatch) {
		rows := make([]deliveryRewrite, 0, len(batch))
		for _, id := range batch {
			d := deliveries[id]
			payload, err := o.encryptedPayload(ctx, id, d)
			if err != nil {
				return err
			}
			rows = append(rows, deliveryRewrite{Id: id, Name: d.Name, Masked: d.masked(), Payload: payload})
		}
		if err := rewriteDeliveriesTx(ctx, tx, o.tenant, o.notice.Title,
			`, status='queued', error='', text_params='{}'::jsonb, scheduled_at=now(), user_name=v.name, receiver_masked=v.masked`,
			`d.status IN ('failed','cancelled')`, rows); err != nil {
			return err
		}
	}
	return nil
}

// syncQueuedDeliveriesTx 把公告的新标题和正文写进还在排队的投递；已经被领取的不动。
func syncQueuedDeliveriesTx(ctx context.Context, tx gdb.TX, tenant string, notice entity.AdminNotice) error {
	queued := func() *gdb.Model {
		return dao.NotificationDelivery.Ctx(ctx).TX(tx).Where(do.NotificationDelivery{TenantId: tenant, NoticeId: notice.Id, Status: "queued"})
	}
	ids, err := queued().Fields("id").Order("id").Array()
	if err != nil {
		return err
	}
	for batch := range slices.Chunk(gconv.Int64s(ids), noticeDeliveryBatch) {
		var rows []entity.NotificationDelivery
		// 加锁后再核对一次状态：正在被领取的等它提交，领走的不再出现在结果里。
		if err := queued().WhereIn("id", batch).Fields("id,channel,target_key,payload").Order("id").LockUpdate().Scan(&rows); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if err := rewriteQueuedContentTx(ctx, tx, tenant, notice, rows); err != nil {
			return err
		}
	}
	return nil
}

func rewriteQueuedContentTx(ctx context.Context, tx gdb.TX, tenant string, notice entity.AdminNotice, rows []entity.NotificationDelivery) error {
	rewrites := make([]deliveryRewrite, 0, len(rows))
	deliveries := make([]noticeDelivery, 0, len(rows))
	for _, row := range rows {
		payload, err := envelope.DecryptJSONObject(ctx, tenant, row.Id, notificationchannel.NotificationPayloadPurpose, row.Payload.Map())
		if deliveryContentUnreadable(err) {
			// 这一条确定解不开，领取时会标成失败；不能因为它改不了错字。
			continue
		}
		if err != nil {
			return err
		}
		payload["content"] = notice.Content
		encrypted, err := envelope.EncryptJSONObject(ctx, tenant, row.Id, notificationchannel.NotificationPayloadPurpose, payload)
		if err != nil {
			return err
		}
		kind, _, _ := strings.Cut(row.TargetKey, ":")
		deliveries = append(deliveries, noticeDelivery{Channel: row.Channel, Kind: kind})
		rewrites = append(rewrites, deliveryRewrite{Id: row.Id, Payload: encrypted})
	}
	if err := validateNoticeContent(notice, time.Now(), deliveries); err != nil {
		return err
	}
	return rewriteDeliveriesTx(ctx, tx, tenant, notice.Title, "", `d.status='queued'`, rewrites)
}
