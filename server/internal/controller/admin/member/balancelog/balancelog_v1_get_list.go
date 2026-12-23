package balancelog

import (
	"context"

	"vogo/api/admin/member/balancelog/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberBalanceLog", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	output, err := c.memberSvc.BalanceLogList(ctx, &model.MemberBalanceLogListInput{Filters: req.Filters, Username: req.Username, BizNo: req.BizNo, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize,
		MemberId: req.MemberId, ChangeType: req.ChangeType})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.Item{Id: item.Id, MemberId: item.MemberId, Username: item.Username,
			ChangeType: item.ChangeType, Amount: item.Amount, BeforeBalance: item.BeforeBalance, AfterBalance: item.AfterBalance,
			BizNo: item.BizNo, Reason: item.Reason, CreatedBy: item.CreatedBy, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.GetListRes{Items: items, Total: output.Total, TotalCapped: output.TotalCapped}, nil
}
