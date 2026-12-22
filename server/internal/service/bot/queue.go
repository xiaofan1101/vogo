package bot

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/cleanupcatalog"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
	"vogo/utility/tenantdispatch"
)

// PayloadPurpose 是发送队列内容密文（bot_message.payload）绑定的用途，对象编号是消息编号。
const PayloadPurpose = "bot_message.payload"

const (
	statusQueued  = "queued"
	statusSending = "sending"

	// 调度参数与通知投递一致：每秒扫描，全站同时 8 个租户，每个租户一次最多 20 条、30 秒。
	dispatchConcurrency = 8
	dispatchInterval    = time.Second
	tenantBatch         = 20
	tenantBudget        = 30 * time.Second
	// deliveryTimeout 是单条消息领取、查人、发送、收尾的上限；sendingLease 要比它长，过期说明进程中途退出。
	deliveryTimeout = 45 * time.Second
	sendingLease    = 2 * time.Minute
	// maxAttempts、baseRetryDelay 与系统监控告警一致：最多 5 次，间隔 10、20、40、80 秒。
	maxAttempts    = 5
	baseRetryDelay = 10 * time.Second
	// retentionDays、cleanupBatch：终态保留 90 天，每批清理 250 条，与通知投递一致。
	retentionDays = 90
	cleanupBatch  = 250
)

// Source 是消息的来源事件。同一来源、同一 Key 对同一目的地只入队一次。
type Source struct {
	Kind string
	Key  string
}

type queuedPayload struct {
	Content    string `json:"content"`
	OccurredAt string `json:"occurredAt"`
	LinkText   string `json:"linkText,omitempty"`
	LinkURL    string `json:"linkUrl,omitempty"`
	// UserID 用文字存：大整数经 JSON 对象转换会丢精度。
	UserID int64 `json:"userId,string"`
}

func init() {
	envelope.RegisterField(envelope.Field{Table: "shared.bot_message", Column: "payload", JSON: true})
	cleanupcatalog.Register("bot:messages", cleanupAllTenants)
}

// EnqueueTx 在业务事务里把一条消息放进发送队列，每个目的地一条；事务提交后由后台发送、限速、重试和记录。
// 给自己没有投递队列的模块用。同一事件重复入队时忽略。
func EnqueueTx(ctx context.Context, tx gdb.TX, tenant string, ref ConfigRef, destinations []Destination, message Message, source Source) error {
	if len(destinations) == 0 {
		return nil
	}
	config, enabled, err := loadConfigTx(ctx, tx, tenant, ref)
	if err != nil || !enabled {
		return err
	}
	for _, destination := range UniqueDestinations(destinations) {
		id := snowflake.GenID()
		payload, err := encryptPayload(ctx, tenant, id, queuedPayload{Content: message.Content, OccurredAt: message.OccurredAt.Format(time.RFC3339),
			LinkText: message.Link.Text, LinkURL: message.Link.URL, UserID: destination.UserID})
		if err != nil {
			return err
		}
		if _, err = dao.BotMessage.Ctx(ctx).TX(tx).Data(do.BotMessage{Id: id, TenantId: tenant, SourceKind: source.Kind, SourceKey: source.Key,
			ConfigOwner: ref.Owner, ConfigId: ref.ID, Platform: config.Platform, TargetKind: destination.Kind, TargetKey: destination.Key,
			ReceiverName: destination.Name, Title: message.Title, Payload: payload, Status: statusQueued, ScheduledAt: gtime.Now(),
			CreatedBy: bizctx.UserID(ctx)}).InsertIgnore(); err != nil {
			return err
		}
	}
	return nil
}

// CancelTx 取消一个模块某条配置还没发出的消息，停用或删除配置时调用。
func CancelTx(ctx context.Context, tx gdb.TX, tenant string, ref ConfigRef) error {
	_, err := dao.BotMessage.Ctx(ctx).TX(tx).Where(do.BotMessage{TenantId: tenant, ConfigOwner: ref.Owner, ConfigId: ref.ID, Status: statusQueued}).
		Data(do.BotMessage{Status: StatusCancelled, Error: "bot.reason_config_disabled", TextParams: i18n.ParamsJSON(nil)}).Update()
	return err
}

func encryptPayload(ctx context.Context, tenant string, id int64, payload queuedPayload) (*gjson.Json, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, gerror.Wrap(err, "机器人消息序列化失败")
	}
	var fields map[string]any
	if err = json.Unmarshal(raw, &fields); err != nil {
		return nil, gerror.Wrap(err, "机器人消息序列化失败")
	}
	encrypted, err := envelope.EncryptJSONObject(ctx, tenant, id, PayloadPurpose, fields)
	if err != nil {
		return nil, err
	}
	return gjson.New(encrypted), nil
}

func decryptPayload(ctx context.Context, row entity.BotMessage) (queuedPayload, error) {
	var payload queuedPayload
	plain, err := envelope.DecryptJSONObject(ctx, row.TenantId, row.Id, PayloadPurpose, row.Payload.Map())
	if err != nil {
		return payload, err
	}
	raw, err := json.Marshal(plain)
	if err == nil {
		err = json.Unmarshal(raw, &payload)
	}
	return payload, gerror.Wrap(err, "机器人消息内容格式无效")
}

var dispatcher = tenantdispatch.New("bot message", dispatchConcurrency)

// Start 启动发送队列的后台循环，ctx 结束时停止。
func (s *Service) Start(ctx context.Context) {
	s.start.Do(func() { go s.run(ctx) })
}

func (s *Service) run(ctx context.Context) {
	ticker := time.NewTicker(dispatchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tenants, err := writableTenants(ctx)
			if err != nil {
				g.Log().Warningf(ctx, "机器人发送队列读取租户失败 error=%s", safelog.DiagnosticError(err))
				continue
			}
			dispatcher.Start(ctx, tenants, func(ctx context.Context, tenant string) {
				if err := s.drain(ctx, tenant); err != nil && ctx.Err() == nil {
					g.Log().Errorf(ctx, "机器人消息发送失败 tenant=%s error=%s", tenant, safelog.DiagnosticError(err))
				}
			})
		}
	}
}

func writableTenants(ctx context.Context) ([]string, error) {
	scopes, err := tenancy.ListWritableTenantScopes(ctx, true)
	if err != nil {
		return nil, err
	}
	tenants := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		tenants = append(tenants, scope.Id)
	}
	return tenants, nil
}

// drain 串行发送一个租户到期的消息，到批量上限或时间预算后返回，剩下的由下一轮继续。
func (s *Service) drain(ctx context.Context, tenant string) error {
	deadline := time.Now().Add(tenantBudget)
	for range tenantBatch {
		if !time.Now().Before(deadline) {
			return nil
		}
		child, cancel := context.WithTimeout(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant}), deliveryTimeout)
		found, err := s.processOne(child, tenant)
		cancel()
		if err != nil || !found {
			return err
		}
	}
	return nil
}

func (s *Service) processOne(ctx context.Context, tenant string) (bool, error) {
	var row entity.BotMessage
	if err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		row, err = claimTx(ctx, tx, tenant)
		return err
	}); err != nil || row.Id == 0 {
		return false, err
	}
	result, err := s.sendQueued(ctx, row)
	if err != nil {
		// 没配主密钥、KMS 连不上、查库失败：恢复后就能发，放回队列，这一轮先停下。
		return false, errors.Join(err, s.finish(ctx, row, Result{Status: StatusRetry, Reason: i18n.M("bot.reason_config_unavailable"), RetryAfter: time.Minute}))
	}
	return true, s.finish(ctx, row, result)
}

// claimTx 领取一条到期的消息并改成发送中；先把上次发送途中进程退出、租约过期的放回队列。队列空时顺带清理过期记录。
func claimTx(ctx context.Context, tx gdb.TX, tenant string) (entity.BotMessage, error) {
	var row entity.BotMessage
	if _, err := tx.ExecContext(ctx, `UPDATE bot_message SET status=CASE WHEN attempts>=$2 THEN 'failed' ELSE 'queued' END,
		error='bot.reason_unconfirmed',text_params='{}'::jsonb,updated_at=NOW()
		WHERE tenant_id=$1 AND status='sending' AND lease_until<NOW()`, tenant, maxAttempts); err != nil {
		return row, err
	}
	// 状态写成字面值，数据库在规划时才看得出能用部分索引 idx_bot_message_claim。
	err := dao.BotMessage.Ctx(ctx).TX(tx).Where(do.BotMessage{TenantId: tenant}).Where("status='queued'").WhereLTE("scheduled_at", gtime.Now()).
		Order("scheduled_at,id").Limit(1).LockUpdateSkipLocked().Scan(&row)
	if err != nil && !pgmodel.IsNoRows(err) {
		return row, err
	}
	if row.Id == 0 {
		return row, cleanupTx(ctx, tx, tenant)
	}
	row.Attempts++
	return row, pgmodel.RequireOne(dao.BotMessage.Ctx(ctx).TX(tx).Where(do.BotMessage{TenantId: tenant, Id: row.Id, Status: statusQueued}).
		Data(do.BotMessage{Status: statusSending, Attempts: row.Attempts, LeaseUntil: gtime.New(time.Now().Add(sendingLease))}).Update())
}

func (s *Service) sendQueued(ctx context.Context, row entity.BotMessage) (Result, error) {
	payload, err := decryptPayload(ctx, row)
	if errors.Is(err, envelope.ErrMalformed) || errors.Is(err, envelope.ErrUnsupported) {
		g.Log().Errorf(ctx, "机器人消息解不开，已标为失败 tenant=%s id=%d error=%s", row.TenantId, row.Id, safelog.DiagnosticError(err))
		return Result{Status: StatusCancelled, Reason: i18n.M("bot.reason_payload_unreadable")}, nil
	}
	if err != nil {
		return Result{}, err
	}
	occurredAt, _ := time.Parse(time.RFC3339, payload.OccurredAt)
	return s.Send(ctx, row.TenantId, ConfigRef{Owner: row.ConfigOwner, ID: row.ConfigId},
		Destination{Kind: row.TargetKind, Key: row.TargetKey, Name: row.ReceiverName, UserID: payload.UserID},
		Message{Title: row.Title, Content: payload.Content, OccurredAt: occurredAt.Local(), Link: Link{Text: payload.LinkText, URL: payload.LinkURL}},
		SendKey("queue", row.Id))
}

// SendKey 是一条投递的发送标识：同一条投递重试时不变，飞书用它去重（最长 50 个字符）。
func SendKey(kind string, id int64) string { return "vogo-" + kind + "-" + int64Text(id) }

// finish 记录结果。被限速时放回队列且不计次数；失败和结果不确定按间隔重试，次数用完或再发也一样会失败时为失败。
func (s *Service) finish(ctx context.Context, row entity.BotMessage, result Result) error {
	data := do.BotMessage{Status: result.Status, Error: result.Reason.Key, TextParams: i18n.ParamsJSON(result.Reason.Params)}
	switch result.Status {
	case StatusSent:
		data.SentAt = gtime.Now()
	case StatusRetry:
		data.Status, data.Attempts, data.ScheduledAt = statusQueued, row.Attempts-1, gtime.New(time.Now().Add(result.RetryAfter))
	case StatusFailed, StatusUnknown:
		data.Status = StatusFailed
		if row.Attempts < maxAttempts && !result.Permanent {
			data.Status, data.ScheduledAt = statusQueued, gtime.New(time.Now().Add(baseRetryDelay<<(row.Attempts-1)))
		}
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return tenancy.WithTenantContext(finishCtx, row.TenantId, func(ctx context.Context, tx gdb.TX) error {
		return pgmodel.RequireOne(dao.BotMessage.Ctx(ctx).TX(tx).
			Where(do.BotMessage{TenantId: row.TenantId, Id: row.Id, Status: statusSending, Attempts: row.Attempts}).Data(data).Update())
	})
}

// cleanupTx 分批删除满保留期的记录：终态的消息，以及到了重新查找时间的账号对应。
func cleanupTx(ctx context.Context, tx gdb.TX, tenant string) error {
	expired := gtime.New(time.Now().AddDate(0, 0, -retentionDays))
	links, err := dao.BotUserLink.Ctx(ctx).TX(tx).Where(do.BotUserLink{TenantId: tenant}).WhereLT("checked_at", expired).Fields("id").Limit(cleanupBatch).Array()
	if err != nil {
		return err
	}
	if len(links) > 0 {
		if _, err = dao.BotUserLink.Ctx(ctx).TX(tx).Where(do.BotUserLink{TenantId: tenant}).WhereIn("id", links).WhereLT("checked_at", expired).Delete(); err != nil {
			return err
		}
	}
	finished := []string{StatusSent, StatusFailed, StatusCancelled}
	ids, err := dao.BotMessage.Ctx(ctx).TX(tx).Where(do.BotMessage{TenantId: tenant}).WhereIn("status", finished).
		WhereLT("created_at", expired).Fields("id").Order("created_at,id").Limit(cleanupBatch).Array()
	if err != nil || len(ids) == 0 {
		return err
	}
	_, err = dao.BotMessage.Ctx(ctx).TX(tx).Where(do.BotMessage{TenantId: tenant}).WhereIn("id", ids).WhereIn("status", finished).Delete()
	return err
}

func cleanupAllTenants(ctx context.Context) error {
	tenants, err := writableTenants(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, tenant := range tenants {
		errs = append(errs, tenancy.WithTenantContext(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant}), tenant, func(ctx context.Context, tx gdb.TX) error {
			return cleanupTx(ctx, tx, tenant)
		}))
	}
	return errors.Join(errs...)
}
