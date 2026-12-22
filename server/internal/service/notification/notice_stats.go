package notification

import (
	"context"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
)

// ListWithStats 在公告列表上补这一页公告的接收、已读人数和外部渠道的投递结果。导出用 List，不算统计。
func (s *NoticeService) ListWithStats(ctx context.Context, req *model.NoticeListInput) (*model.NoticeListOutput, error) {
	output, err := s.List(ctx, req)
	if err != nil {
		return nil, err
	}
	return output, fillNoticeStats(ctx, output.Items)
}

// fillNoticeStats 对发布过的公告各做一次按公告分组的聚合，查询次数与条数无关。
// 投递结果只给能看投递记录的人，其余人的 DeliveryCounts 为 nil。
func fillNoticeStats(ctx context.Context, items []model.NoticeItem) error {
	byID := make(map[int64]*model.NoticeItem, len(items))
	ids := make([]int64, 0, len(items))
	for index := range items {
		if items[index].PublishedAt != nil {
			byID[items[index].Id] = &items[index]
			ids = append(ids, items[index].Id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	var recipients []struct {
		NoticeId       int64
		RecipientCount int
		ReadCount      int
	}
	if err := dao.AdminNoticeRecipient.Ctx(ctx).Where(do.AdminNoticeRecipient{TenantId: tenant}).WhereIn("notice_id", ids).
		Fields("notice_id, COUNT(*) AS recipient_count, COUNT(*) FILTER (WHERE is_read) AS read_count").Group("notice_id").
		Scan(&recipients); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	for _, row := range recipients {
		byID[row.NoticeId].RecipientCount, byID[row.NoticeId].ReadCount = row.RecipientCount, row.ReadCount
	}
	allowed, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{"notification:delivery:list"})
	if err != nil || !allowed {
		return err
	}
	var deliveries []struct {
		NoticeId int64
		Status   string
		Total    int
	}
	if err := dao.NotificationDelivery.Ctx(ctx).Where(do.NotificationDelivery{TenantId: tenant}).WhereIn("notice_id", ids).
		Fields("notice_id, status, COUNT(*) AS total").Group("notice_id, status").Scan(&deliveries); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	for _, item := range byID {
		item.DeliveryCounts = map[string]int{}
	}
	for _, row := range deliveries {
		byID[row.NoticeId].DeliveryCounts[row.Status] = row.Total
	}
	return nil
}
