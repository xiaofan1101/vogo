package checkin

import (
	"context"

	"vogo/api/admin/member/checkin/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberCheckin", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	output, err := c.memberSvc.CheckinList(ctx, &model.MemberCheckinListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize,
		MemberId: req.MemberId, BeginDate: req.BeginDate, EndDate: req.EndDate})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.Item{Id: item.Id, MemberId: item.MemberId, Username: item.Username,
			CheckinDate: item.CheckinDate, RewardPoints: item.RewardPoints, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}
