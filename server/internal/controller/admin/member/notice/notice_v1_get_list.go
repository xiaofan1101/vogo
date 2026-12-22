package notice

import (
	"context"
	"strconv"

	"vogo/api/admin/member/notice/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberNotice", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.memberSvc.NoticeList(ctx, &model.MemberNoticeListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize,
		Keyword: req.Keyword, Status: req.Status, TargetType: req.TargetType})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		targetIds := make([]string, 0, len(item.TargetIds))
		for _, id := range item.TargetIds {
			targetIds = append(targetIds, strconv.FormatInt(id, 10))
		}
		items = append(items, v1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Title: item.Title, Content: item.Content, TargetType: item.TargetType,
			TargetIds: targetIds, Status: item.Status, PublishedAt: item.PublishedAt, Remark: item.Remark,
			RecipientCount: item.RecipientCount, ReadCount: item.ReadCount})
	}
	return &v1.GetListRes{Items: items, Total: output.Total}, nil
}
