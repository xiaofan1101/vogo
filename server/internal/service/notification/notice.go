package notification

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	notificationinbox "vogo/internal/service/notification/inbox"
	systemaccess "vogo/internal/service/system/access"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type NoticeService struct{}

// noticeSourceAnnouncement 是公告管理唯一能查看和操作的来源。系统提醒、任务告警与公告同表，
// 只发给个人，由收件人在自己的收件箱处理，公告管理按「公告不存在」处理它们的 ID。
const noticeSourceAnnouncement = "announcement"

func noticeNotFoundError() error {
	return inputerror.Invalid("notification.notice_not_found")
}

func NewNoticeService() *NoticeService { return &NoticeService{} }

func (s *NoticeService) List(ctx context.Context, req *model.NoticeListInput) (*model.NoticeListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "notice", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.AdminNotice.Ctx(ctx).Where(do.AdminNotice{TenantId: bizctx.TenantIDOrDefault(ctx), SourceKind: noticeSourceAnnouncement})
		if req.Title != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "title ILIKE ?"), pgmodel.LikeContains(req.Title))
		}
		if req.Type > 0 {
			model = model.Where("type", req.Type)
		}
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		model = createdRange.Apply(model, "created_at")
		if req.TargetType != "" {
			model = model.Where("target_type = ?", req.TargetType)
		}
		return model
	}

	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	result := make([]model.NoticeItem, 0)
	if err := buildModel().
		Fields("id,title,content,type,target_type,target_ids,status,remark,created_by,updated_by,created_at,updated_at,source_kind,delivery_settings").
		Order("id DESC").
		Limit((req.Page-1)*req.PageSize, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if err := audituser.Fill(ctx, bizctx.TenantIDOrDefault(ctx), result, func(item *model.NoticeItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &model.NoticeListOutput{Items: result, Total: total}, nil
}

func (s *NoticeService) Create(ctx context.Context, req *model.NoticeCreateInput) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	targetType, targetIds, err := normalizeNoticeTargets(req.TargetType, req.TargetIds)
	if err != nil {
		return err
	}
	deliverySettings, err := normalizeNoticeSMSSettings(req.DeliverySettings)
	if err != nil {
		return err
	}

	noticeId := int64(0)
	var notifyUserIds []int64
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		settings, err := prepareNoticeDeliverySettingsTx(ctx, tx, tenantId, noticeId, deliverySettings)
		if err != nil {
			return err
		}
		if err := ensureNoticeStatusChangeAllowedTx(ctx, tx, tenantId, noticeId, req.Status); err != nil {
			return err
		}

		noticeId = snowflake.GenID()
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{
			Id:               noticeId,
			TenantId:         tenantId,
			SourceKind:       noticeSourceAnnouncement,
			DeliverySettings: gjson.New(settings),
			Title:            req.Title,
			Content:          req.Content,
			Type:             req.Type,
			TargetType:       targetType,
			TargetIds:        gjson.New(targetIds),
			Status:           req.Status,
			Remark:           req.Remark,
			CreatedBy:        userId,
		}).Insert(); err != nil {
			return err
		}

		if req.Status == 1 {
			resolved, err := notificationinbox.SyncNoticeRecipients(ctx, tx, tenantId, noticeId, targetType, targetIds)
			if err != nil {
				return err
			}
			notifyUserIds = resolved
			if err := enqueueNoticeDeliveriesTx(ctx, tx, tenantId, noticeId, resolved); err != nil {
				return err
			}
			_, err = dao.AdminNotice.Ctx(ctx).TX(tx).
				Where(do.AdminNotice{Id: noticeId, TenantId: tenantId}).
				WhereNull("published_at").
				Data(do.AdminNotice{PublishedAt: gtime.Now()}).
				Update()
			return err
		}
		return cancelNoticeDeliveriesTx(ctx, tx, tenantId, []int64{noticeId})
	})
	if err == nil && len(notifyUserIds) > 0 {
		inboxNoticeHub.publish(tenantId, notifyUserIds)
	}
	return err
}

func (s *NoticeService) Update(ctx context.Context, req *model.NoticeUpdateInput) error {
	if req.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	targetType, targetIds, err := normalizeNoticeTargets(req.TargetType, req.TargetIds)
	if err != nil {
		return err
	}
	deliverySettings, err := normalizeNoticeSMSSettings(req.DeliverySettings)
	if err != nil {
		return err
	}

	noticeId := req.Id
	var notifyUserIds []int64
	err = g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		settings, err := prepareNoticeDeliverySettingsTx(ctx, tx, tenantId, noticeId, deliverySettings)
		if err != nil {
			return err
		}
		if err := ensureNoticeStatusChangeAllowedTx(ctx, tx, tenantId, noticeId, req.Status); err != nil {
			return err
		}

		result, err := dao.AdminNotice.Ctx(ctx).TX(tx).
			Where(do.AdminNotice{Id: noticeId, TenantId: tenantId, SourceKind: noticeSourceAnnouncement}).
			Data(do.AdminNotice{
				DeliverySettings: gjson.New(settings),
				Title:            req.Title,
				Content:          req.Content,
				Type:             req.Type,
				TargetType:       targetType,
				TargetIds:        gjson.New(targetIds),
				Status:           req.Status,
				Remark:           req.Remark,
				UpdatedBy:        userId,
			}).
			Update()
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return noticeNotFoundError()
		}

		if req.Status == 1 {
			resolved, err := notificationinbox.SyncNoticeRecipients(ctx, tx, tenantId, noticeId, targetType, targetIds)
			if err != nil {
				return err
			}
			notifyUserIds = resolved
			if err := enqueueNoticeDeliveriesTx(ctx, tx, tenantId, noticeId, resolved); err != nil {
				return err
			}
			_, err = dao.AdminNotice.Ctx(ctx).TX(tx).
				Where(do.AdminNotice{Id: noticeId, TenantId: tenantId}).
				WhereNull("published_at").
				Data(do.AdminNotice{PublishedAt: gtime.Now()}).
				Update()
			return err
		}
		return cancelNoticeDeliveriesTx(ctx, tx, tenantId, []int64{noticeId})
	})
	if err == nil && len(notifyUserIds) > 0 {
		inboxNoticeHub.publish(tenantId, notifyUserIds)
	}
	return err
}

func (s *NoticeService) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			root, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: tenantId, Id: id, SourceKind: noticeSourceAnnouncement}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if root.IsEmpty() {
				return noticeNotFoundError()
			}
			// 收件记录随公告一起删除、一起恢复，投递记录是历史，都不算引用；拦的是代码生成的模块等以强关系引用公告的数据。
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "admin_notice", id, true); err != nil {
				return err
			}
			if err := cancelNoticeDeliveriesTx(ctx, tx, tenantId, []int64{id}); err != nil {
				return err
			}
			batch := snowflake.GenID()
			if err := relations.SoftDeletePermissionRelationsTx(ctx, tx, tenantId, "admin_notice", id, userId, batch); err != nil {
				return err
			}
			if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).
				Where(do.AdminNotice{Id: id, TenantId: tenantId}).
				Data(do.AdminNotice{DeletedBy: userId, DeleteBatchId: batch}).
				Update(); err != nil {
				return err
			}
			if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).
				Where(do.AdminNotice{Id: id, TenantId: tenantId}).
				Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

// noticeDisabled 是通知公告的停用状态，新建时只能存成这个状态。
const noticeDisabled = 2

// noticeActive 是通知公告的启用状态。
const noticeActive = 1

// ensureNoticeStatusChangeAllowedTx：启用、停用和改已启用的公告都要求“启停通知公告”权限，与状态接口一致——
// 启用会发布并投递，已启用的公告再保存会同步收件人并实时推送。只有新增或编辑权限时，新建只能存停用，
// 修改只能改停用的公告且保持原状态。
func ensureNoticeStatusChangeAllowedTx(ctx context.Context, tx gdb.TX, tenantId string, id int64, status int) error {
	current := noticeDisabled
	if id > 0 {
		value, err := dao.AdminNotice.Ctx(ctx).TX(tx).
			Where(do.AdminNotice{Id: id, TenantId: tenantId, SourceKind: noticeSourceAnnouncement}).LockUpdate().Value("status")
		if err != nil {
			return err
		}
		if value.IsEmpty() {
			return noticeNotFoundError()
		}
		current = value.Int()
	}
	if status == current && current != noticeActive {
		return nil
	}
	return systemaccess.RequireAccessCode(ctx, "system:notice:status", "notification.notice_status_forbidden")
}

func (s *NoticeService) SetStatus(ctx context.Context, ids []int64, status int) error {
	if status != noticeActive && status != noticeDisabled {
		return inputerror.Invalid("common.status_invalid")
	}
	// 启用会发布并投递公告，每次只接受一条。
	if status == noticeActive && len(ids) != 1 {
		return inputerror.Invalid("notification.notice_enable_single_only")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var notifyUserIDs []int64
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var notices []struct {
			Id         int64       `json:"id"`
			Status     int         `json:"status"`
			TargetType string      `json:"target_type"`
			TargetIds  *gjson.Json `json:"target_ids"`
		}
		query := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: tenantId, SourceKind: noticeSourceAnnouncement}).WhereIn("id", ids)
		if err := query.Clone().Fields("id,status,target_type,target_ids").OrderAsc("id").LockUpdate().Scan(&notices); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if len(notices) != len(ids) {
			return noticeNotFoundError()
		}
		for _, notice := range notices {
			if status == noticeDisabled && notice.Status != noticeActive {
				return inputerror.Invalid("data.changed")
			}
		}
		result, err := query.Data(do.AdminNotice{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()
		if err := pgmodel.RequireAffected(result, err, len(ids), "data.changed"); err != nil {
			return err
		}
		if status == noticeDisabled {
			return cancelNoticeDeliveriesTx(ctx, tx, tenantId, ids)
		}
		notice := notices[0]
		id := notice.Id
		resolved, err := notificationinbox.SyncNoticeRecipients(ctx, tx, tenantId, id, notice.TargetType, notificationinbox.Int64sFromJSON(notice.TargetIds))
		if err != nil {
			return err
		}

		if err := enqueueNoticeDeliveriesTx(ctx, tx, tenantId, id, resolved); err != nil {
			return err
		}
		_, err = dao.AdminNotice.Ctx(ctx).TX(tx).
			Where(do.AdminNotice{Id: id, TenantId: tenantId}).
			WhereNull("published_at").
			Data(do.AdminNotice{PublishedAt: gtime.Now()}).
			Update()
		notifyUserIDs = resolved
		return err
	})
	if err == nil && len(notifyUserIDs) > 0 {
		tenancy.AfterCommit(ctx, func(context.Context) { inboxNoticeHub.publish(tenantId, notifyUserIDs) })
	}
	return err
}

func (s *NoticeService) InboxList(ctx context.Context, input model.NoticeInboxListInput) (*model.NoticeInboxListOutput, error) {
	span, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	if input.Page < 1 {
		input.Page = 1
	}
	if input.PageSize < 1 || input.PageSize > 100 {
		input.PageSize = 20
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	clearedAt, err := inboxClearedAt(dao.AdminUser.Ctx(ctx), tenantId, userId)
	if err != nil {
		return nil, err
	}
	buildModel := func() *gdb.Model {
		query := dao.AdminNoticeRecipient.Ctx(ctx).
			As("r").
			InnerJoin("admin_notice n", "n.id = r.notice_id AND n.tenant_id = r.tenant_id").
			Where("r.tenant_id", tenantId).
			Where("r.user_id", userId).
			Where("r.dismissed_at IS NULL").
			Where("n.status", 1).
			Where("n.deleted_at IS NULL")
		query = whereNoticeAfterInboxClear(query, clearedAt)
		if input.UnreadOnly {
			query = query.Where("r.is_read", false)
		}
		if input.Category != "" {
			query = query.Where("n.source_kind", input.Category)
		}
		query = applyInboxKeywordFilter(ctx, query, input.Keyword)
		query = span.Apply(query, "COALESCE(n.published_at,n.created_at)")
		return query
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	items := make([]model.NoticeInboxItem, 0)
	if err := buildModel().
		Fields("r.id, r.notice_id, n.title, n.content, n.text_params, n.type, n.source_kind, n.source_key, r.is_read, COALESCE(n.published_at, n.created_at) AS created_at").
		Order("COALESCE(n.published_at, n.created_at) DESC, r.id DESC").
		Limit((input.Page-1)*input.PageSize, input.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	for index := range items {
		localizeInboxItem(ctx, &items[index])
	}
	unreadCount, err := whereNoticeAfterInboxClear(dao.AdminNoticeRecipient.Ctx(ctx).
		As("r").
		InnerJoin("admin_notice n", "n.id = r.notice_id AND n.tenant_id = r.tenant_id").
		Where("r.tenant_id", tenantId).
		Where("r.user_id", userId).
		Where("r.is_read", false).
		Where("r.dismissed_at IS NULL").
		Where("n.status", 1).
		Where("n.deleted_at IS NULL"), clearedAt).
		Count()
	if err != nil {
		return nil, err
	}
	return &model.NoticeInboxListOutput{Items: items, Total: total, UnreadCount: unreadCount}, nil
}

// MarkInboxRead 把收件箱里的一条消息标记已读；已移除、已清空的消息不改。
func (s *NoticeService) MarkInboxRead(ctx context.Context, id int64) error {
	clearedAt, err := currentInboxClearedAt(ctx)
	if err != nil {
		return err
	}
	_, err = whereRecipientAfterInboxClear(dao.AdminNoticeRecipient.Ctx(ctx).
		Where(do.AdminNoticeRecipient{Id: id, TenantId: bizctx.TenantIDOrDefault(ctx), UserId: bizctx.UserID(ctx)}).
		Where("dismissed_at IS NULL"), clearedAt).
		Data(do.AdminNoticeRecipient{IsRead: true, ReadAt: gtime.Now()}).
		Update()
	return err
}

func (s *NoticeService) MarkAllInboxRead(ctx context.Context) error {
	clearedAt, err := currentInboxClearedAt(ctx)
	if err != nil {
		return err
	}
	_, err = whereRecipientAfterInboxClear(dao.AdminNoticeRecipient.Ctx(ctx).
		Where(do.AdminNoticeRecipient{TenantId: bizctx.TenantIDOrDefault(ctx), UserId: bizctx.UserID(ctx), IsRead: false}).
		Where("dismissed_at IS NULL"), clearedAt).
		Data(do.AdminNoticeRecipient{IsRead: true, ReadAt: gtime.Now()}).
		Update()
	return err
}

func (s *NoticeService) DismissInboxItem(ctx context.Context, ids []int64) error {
	return updateInboxItems(ctx, ids, do.AdminNoticeRecipient{DismissedAt: gtime.Now()})
}

// SubscribeInbox 登记当前账号的收件箱推送连接；账号、租户或本进程的连接数到上限时返回错误。
func (s *NoticeService) SubscribeInbox(ctx context.Context) (<-chan struct{}, func(), error) {
	return inboxNoticeHub.subscribe(bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx))
}

// ValidateInboxStream 收件箱推送是长连接，鉴权中间件只在建立时检查一次；心跳时按后台长连接的统一规则复核会话，
// 见 systemservice.ValidateAdminStreamSession。
func (s *NoticeService) ValidateInboxStream(ctx context.Context, sessionId string, sessionVersion int64) error {
	return systemsession.ValidateAdminStreamSession(ctx, sessionId, sessionVersion)
}

func (s *NoticeService) InboxDetail(ctx context.Context, id int64) (*model.NoticeInboxItem, error) {
	clearedAt, err := currentInboxClearedAt(ctx)
	if err != nil {
		return nil, err
	}
	var item model.NoticeInboxItem
	query := dao.AdminNoticeRecipient.Ctx(ctx).As("r").InnerJoin("admin_notice n", "n.id=r.notice_id AND n.tenant_id=r.tenant_id").
		Where("r.tenant_id", bizctx.TenantIDOrDefault(ctx)).Where("r.user_id", bizctx.UserID(ctx)).Where("r.id", id).
		WhereNull("r.dismissed_at").Where("n.status", 1).WhereNull("n.deleted_at")
	err = whereNoticeAfterInboxClear(query, clearedAt).
		Fields("r.id,r.notice_id,n.title,n.content,n.text_params,n.type,n.source_kind,n.source_key,r.is_read,COALESCE(n.published_at,n.created_at) AS created_at").
		Scan(&item)
	if err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if item.Id == 0 {
		return nil, inputerror.Invalid("notification.inbox_item_not_found")
	}
	localizeInboxItem(ctx, &item)
	return &item, nil
}
func (s *NoticeService) MarkInboxReadBatch(ctx context.Context, ids []int64) error {
	return updateInboxItems(ctx, ids, do.AdminNoticeRecipient{IsRead: true, ReadAt: gtime.Now()})
}

func updateInboxItems(ctx context.Context, ids []int64, data do.AdminNoticeRecipient) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenant, user := bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx)
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		clearedAt, err := inboxClearedAt(dao.AdminUser.Ctx(ctx).TX(tx), tenant, user)
		if err != nil {
			return err
		}
		visible := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenant, UserId: user}).WhereIn("id", ids).WhereNull("dismissed_at")
		visible = visible.Where("EXISTS (SELECT 1 FROM admin_notice n WHERE n.tenant_id=admin_notice_recipient.tenant_id AND n.id=admin_notice_recipient.notice_id AND n.status=1 AND n.deleted_at IS NULL)")
		records, err := whereRecipientAfterInboxClear(visible, clearedAt).Fields("id").Order("id").LockUpdate().Array()
		if err != nil {
			return err
		}
		if len(records) != len(ids) {
			return inputerror.Invalid("notification.inbox_items_invalid")
		}
		result, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenant, UserId: user}).WhereIn("id", ids).Data(data).Update()
		return pgmodel.RequireAffected(result, err, len(ids), "notification.inbox_items_invalid")
	})
}
