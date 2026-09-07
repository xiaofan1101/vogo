package service

import (
	"context"
	"strings"
	"vogo/internal/fieldpolicy"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/listfilter"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

type sNotice struct{}

var noticeService = &sNotice{}

func Notice() *sNotice {
	return noticeService
}

func (s *sNotice) List(ctx context.Context, req *model.NoticeListInput) (*model.NoticeListOutput, error) {
	createdRange, err := parseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	filters, err := listfilter.Prepare(ctx, nil, tenantIdFromContext(ctx), "notice", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.AdminNotice.Ctx(ctx).Where(do.AdminNotice{TenantId: tenantIdFromContext(ctx)})
		if req.Title != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "title ILIKE ?"), "%"+req.Title+"%")
		}
		if req.Type > 0 {
			model = model.Where("type", req.Type)
		}
		if req.Status > 0 {
			model = model.Where("status", req.Status)
		}
		model = createdRange.apply(model, "created_at")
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
		Fields("id,title,content,type,target_type,target_ids,status,sort,remark,created_by,updated_by,created_at,updated_at,source_kind,delivery_settings").
		Order("sort ASC, id DESC").
		Limit((req.Page-1)*req.PageSize, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if err := audituser.Fill(ctx, tenantIdFromContext(ctx), result, func(item *model.NoticeItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &model.NoticeListOutput{Items: result, Total: total}, nil
}

func (s *sNotice) Edit(ctx context.Context, req *model.NoticeEditInput) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	targetType := strings.TrimSpace(req.TargetType)
	if targetType == "" {
		targetType = "all"
	}
	targetIds := uniqueInt64s(req.TargetIds)
	if targetType == "users" && len(targetIds) == 0 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "请选择接收用户")
	}

	noticeId := req.Id
	var notifyUserIds []int64
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		settings, err := prepareNoticeDeliverySettingsTx(ctx, tx, tenantId, noticeId, req.DeliverySettings)
		if err != nil {
			return err
		}
		if noticeId > 0 {
			result, err := dao.AdminNotice.Ctx(ctx).TX(tx).
				Where(do.AdminNotice{Id: noticeId, TenantId: tenantId}).
				Data(do.AdminNotice{
					DeliverySettings: gjson.New(settings),
					Title:            req.Title,
					Content:          req.Content,
					Type:             req.Type,
					TargetType:       targetType,
					TargetIds:        gjson.New(targetIds),
					Status:           req.Status,
					Sort:             req.Sort,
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
				return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "通知公告不存在")
			}
		} else {
			noticeId = utility.GenID()
			if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{
				Id:               noticeId,
				TenantId:         tenantId,
				DeliverySettings: gjson.New(settings),
				Title:            req.Title,
				Content:          req.Content,
				Type:             req.Type,
				TargetType:       targetType,
				TargetIds:        gjson.New(targetIds),
				Status:           req.Status,
				Sort:             req.Sort,
				Remark:           req.Remark,
				CreatedBy:        userId,
			}).Insert(); err != nil {
				return err
			}
		}

		if req.Status == 1 {
			resolved, err := syncNoticeRecipients(ctx, tx, tenantId, noticeId, targetType, targetIds)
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

func (s *sNotice) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			root, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: tenantId, Id: id}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if root.IsEmpty() {
				return deletedDataInputError("通知不存在")
			}
			if err := cancelNoticeDeliveriesTx(ctx, tx, tenantId, []int64{id}); err != nil {
				return err
			}
			batch := utility.GenID()
			if err := softDeletePermissionRelationsTx(ctx, tx, tenantId, "admin_notice", id, userId, batch); err != nil {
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

func (s *sNotice) SetStatus(ctx context.Context, id int64, status int) error {
	tenantId := tenantIdFromContext(ctx)
	var notifyUserIds []int64
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		var notice struct {
			Id         int64       `json:"id"`
			TargetType string      `json:"target_type"`
			TargetIds  *gjson.Json `json:"target_ids"`
		}
		if err := dao.AdminNotice.Ctx(ctx).TX(tx).
			Fields("id, target_type, target_ids").
			Where(do.AdminNotice{Id: id, TenantId: tenantId}).
			LockUpdate().Scan(&notice); err != nil && !isNoRowsError(err) {
			return err
		}
		if notice.Id == 0 {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "通知公告不存在")
		}
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).
			Where(do.AdminNotice{Id: id, TenantId: tenantId}).
			Data(do.AdminNotice{Status: status, UpdatedBy: userIdFromContext(ctx)}).
			Update(); err != nil {
			return err
		}
		if status != 1 {
			return cancelNoticeDeliveriesTx(ctx, tx, tenantId, []int64{id})
		}
		resolved, err := syncNoticeRecipients(ctx, tx, tenantId, id, notice.TargetType, int64sFromJSON(notice.TargetIds))
		if err != nil {
			return err
		}
		notifyUserIds = resolved
		if err := enqueueNoticeDeliveriesTx(ctx, tx, tenantId, id, resolved); err != nil {
			return err
		}
		_, err = dao.AdminNotice.Ctx(ctx).TX(tx).
			Where(do.AdminNotice{Id: id, TenantId: tenantId}).
			WhereNull("published_at").
			Data(do.AdminNotice{PublishedAt: gtime.Now()}).
			Update()
		return err
	})
	if err == nil && len(notifyUserIds) > 0 {
		inboxNoticeHub.publish(tenantId, notifyUserIds)
	}
	return err
}

func syncNoticeRecipients(ctx context.Context, tx gdb.TX, tenantId string, noticeId int64, targetType string, targetIds []int64) ([]int64, error) {
	users := dao.AdminUser.Ctx(ctx).TX(tx).
		Fields("id").
		Where(do.AdminUser{TenantId: tenantId, Status: 1})
	if targetType == "users" {
		targetIds = uniqueInt64s(targetIds)
		users = users.WhereIn("id", targetIds)
	}
	values, err := users.Array()
	if err != nil {
		return nil, err
	}
	resolved := make([]int64, 0, len(values))
	for _, value := range values {
		resolved = append(resolved, value.Int64())
	}
	if targetType == "users" && len(resolved) != len(targetIds) {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "接收用户不存在或已禁用")
	}

	existingValues, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).
		Fields("user_id").
		Where(do.AdminNoticeRecipient{TenantId: tenantId, NoticeId: noticeId}).
		Array()
	if err != nil {
		return nil, err
	}
	existing := make(map[int64]struct{}, len(existingValues))
	for _, value := range existingValues {
		existing[value.Int64()] = struct{}{}
	}

	stale := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).
		Where(do.AdminNoticeRecipient{TenantId: tenantId, NoticeId: noticeId})
	if len(resolved) == 0 {
		if _, err := stale.Delete(); err != nil {
			return nil, err
		}
	} else if _, err := stale.WhereNotIn("user_id", resolved).Delete(); err != nil {
		return nil, err
	}

	for _, userId := range resolved {
		if _, ok := existing[userId]; ok {
			continue
		}
		if _, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Data(do.AdminNoticeRecipient{
			Id:       utility.GenID(),
			TenantId: tenantId,
			NoticeId: noticeId,
			UserId:   userId,
			IsRead:   false,
		}).InsertIgnore(); err != nil {
			return nil, err
		}
	}
	return resolved, nil
}

func int64sFromJSON(value *gjson.Json) []int64 {
	if value == nil {
		return []int64{}
	}
	result := make([]int64, 0)
	for _, item := range value.Array() {
		if id := gconv.Int64(item); id > 0 {
			result = append(result, id)
		}
	}
	return uniqueInt64s(result)
}

func (s *sNotice) InboxList(ctx context.Context, input model.NoticeInboxListInput) (*model.NoticeInboxListOutput, error) {
	span, err := parseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	if input.Page < 1 {
		input.Page = 1
	}
	if input.PageSize < 1 || input.PageSize > 100 {
		input.PageSize = 20
	}
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	buildModel := func() *gdb.Model {
		query := dao.AdminNoticeRecipient.Ctx(ctx).
			As("r").
			InnerJoin("admin_notice n", "n.id = r.notice_id AND n.tenant_id = r.tenant_id").
			Where("r.tenant_id", tenantId).
			Where("r.user_id", userId).
			Where("r.dismissed_at IS NULL").
			Where("n.status", 1).
			Where("n.deleted_at IS NULL")
		if input.UnreadOnly {
			query = query.Where("r.is_read", false)
		}
		if input.Category != "" {
			query = query.Where("n.source_kind", input.Category)
		}
		if input.Keyword != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "(n.title ILIKE ? OR n.content ILIKE ?)"), "%"+input.Keyword+"%", "%"+input.Keyword+"%")
		}
		query = span.apply(query, "COALESCE(n.published_at,n.created_at)")
		return query
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	items := make([]model.NoticeInboxItem, 0)
	if err := buildModel().
		Fields("r.id, r.notice_id, n.title, n.content, n.type, n.source_kind, r.is_read, COALESCE(n.published_at, n.created_at) AS created_at").
		Order("COALESCE(n.published_at, n.created_at) DESC, r.id DESC").
		Limit((input.Page-1)*input.PageSize, input.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	unreadCount, err := dao.AdminNoticeRecipient.Ctx(ctx).
		As("r").
		InnerJoin("admin_notice n", "n.id = r.notice_id AND n.tenant_id = r.tenant_id").
		Where("r.tenant_id", tenantId).
		Where("r.user_id", userId).
		Where("r.is_read", false).
		Where("r.dismissed_at IS NULL").
		Where("n.status", 1).
		Where("n.deleted_at IS NULL").
		Count()
	if err != nil {
		return nil, err
	}
	return &model.NoticeInboxListOutput{Items: items, Total: total, UnreadCount: unreadCount}, nil
}

func (s *sNotice) MarkInboxRead(ctx context.Context, id int64) error {
	_, err := dao.AdminNoticeRecipient.Ctx(ctx).
		Where(do.AdminNoticeRecipient{Id: id, TenantId: tenantIdFromContext(ctx), UserId: userIdFromContext(ctx)}).
		Data(do.AdminNoticeRecipient{IsRead: true, ReadAt: gtime.Now()}).
		Update()
	return err
}

func (s *sNotice) MarkAllInboxRead(ctx context.Context) error {
	_, err := dao.AdminNoticeRecipient.Ctx(ctx).
		Where(do.AdminNoticeRecipient{TenantId: tenantIdFromContext(ctx), UserId: userIdFromContext(ctx), IsRead: false}).
		Where("dismissed_at IS NULL").
		Data(do.AdminNoticeRecipient{IsRead: true, ReadAt: gtime.Now()}).
		Update()
	return err
}

func (s *sNotice) DismissInboxItem(ctx context.Context, id int64) error {
	_, err := dao.AdminNoticeRecipient.Ctx(ctx).
		Where(do.AdminNoticeRecipient{Id: id, TenantId: tenantIdFromContext(ctx), UserId: userIdFromContext(ctx)}).
		Data(do.AdminNoticeRecipient{DismissedAt: gtime.Now()}).
		Update()
	return err
}

func (s *sNotice) ClearInbox(ctx context.Context) error {
	_, err := dao.AdminNoticeRecipient.Ctx(ctx).
		Where(do.AdminNoticeRecipient{TenantId: tenantIdFromContext(ctx), UserId: userIdFromContext(ctx)}).
		Where("dismissed_at IS NULL").
		Data(do.AdminNoticeRecipient{DismissedAt: gtime.Now()}).
		Update()
	return err
}

func (s *sNotice) SubscribeInbox(ctx context.Context) (<-chan struct{}, func()) {
	return inboxNoticeHub.subscribe(tenantIdFromContext(ctx), userIdFromContext(ctx))
}

func (s *sNotice) InboxDetail(ctx context.Context, id int64) (*model.NoticeInboxItem, error) {
	var item model.NoticeInboxItem
	err := dao.AdminNoticeRecipient.Ctx(ctx).As("r").InnerJoin("admin_notice n", "n.id=r.notice_id AND n.tenant_id=r.tenant_id").Where("r.tenant_id", tenantIdFromContext(ctx)).Where("r.user_id", userIdFromContext(ctx)).Where("r.id", id).WhereNull("r.dismissed_at").Where("n.status", 1).WhereNull("n.deleted_at").Fields("r.id,r.notice_id,n.title,n.content,n.type,n.source_kind,r.is_read,COALESCE(n.published_at,n.created_at) AS created_at").Scan(&item)
	if err != nil && !isNoRowsError(err) {
		return nil, err
	}
	if item.Id == 0 {
		return nil, deletedDataInputError("通知不存在或已移除")
	}
	return &item, nil
}
func (s *sNotice) MarkInboxReadBatch(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	if len(ids) > 500 {
		return deletedDataInputError("一次最多处理500条通知")
	}
	tenant, user := tenantIdFromContext(ctx), userIdFromContext(ctx)
	return Tenant().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		records, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenant, UserId: user}).WhereIn("id", ids).WhereNull("dismissed_at").Fields("id").Order("id").LockUpdate().Array()
		if err != nil {
			return err
		}
		if len(records) != len(ids) {
			return deletedDataInputError("部分通知不存在或不属于当前收件箱")
		}
		_, err = dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: tenant, UserId: user}).WhereIn("id", ids).Data(do.AdminNoticeRecipient{IsRead: true, ReadAt: gtime.Now()}).Update()
		return err
	})
}
