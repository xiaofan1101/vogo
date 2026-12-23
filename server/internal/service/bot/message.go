package bot

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/batchids"
)

// MessageListInput 是发送队列记录的查询条件。
type MessageListInput struct {
	Page, PageSize                           int
	Platform, Status, CreatedFrom, CreatedTo string
}

const messageListFields = "id,source_kind,platform,target_kind,receiver_name,title,status,attempts,error,text_params,scheduled_at,sent_at,created_at"

// Messages 分页返回发送队列记录、总数和总数是否到了上限。
func (s *Service) Messages(ctx context.Context, input MessageListInput) ([]entity.BotMessage, int, bool, error) {
	span, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, 0, false, err
	}
	ctx = pgmodel.WithCappedListTotal(ctx)
	rows, total, capped := []entity.BotMessage{}, 0, false
	tenant := bizctx.TenantIDOrDefault(ctx)
	err = tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		query := dao.BotMessage.Ctx(ctx).TX(tx).Where(do.BotMessage{TenantId: tenant})
		if input.Platform != "" {
			query = query.Where(do.BotMessage{Platform: input.Platform})
		}
		if input.Status != "" {
			query = query.Where(do.BotMessage{Status: input.Status})
		}
		query = span.Apply(query, "created_at")
		var err error
		if total, capped, err = pgmodel.ListTotal(ctx, query); err != nil {
			return err
		}
		page, err := pgmodel.LargePage(query, "id", "created_at DESC, id DESC", pgmodel.ListPage{Page: input.Page, Size: input.PageSize, Total: total, TotalCapped: capped})
		if err != nil {
			return err
		}
		return page.Fields(messageListFields).Scan(&rows)
	})
	return rows, total, capped, err
}

// RetryMessages 把失败的消息重新排队，次数从头算。部分记录已不是失败状态时整批拒绝。
func (s *Service) RetryMessages(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.BotMessage.Ctx(ctx).TX(tx).Where(do.BotMessage{TenantId: tenant, Status: StatusFailed}).WhereIn("id", ids).
			Data(do.BotMessage{Status: statusQueued, Attempts: 0, Error: "", TextParams: i18n.ParamsJSON(nil), ScheduledAt: gtime.Now()}).Update()
		return pgmodel.RequireAffected(result, err, len(ids), "bot.retry_only_failed")
	})
}
