package member

import (
	"context"

	"vogo/api/api/member/v1"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) BalanceLogs(ctx context.Context, req *v1.BalanceLogsReq) (*v1.BalanceLogsRes, error) {
	ctx, auth, err := c.memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := c.memberSvc.PortalBalanceLogs(ctx, auth, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	items := make([]v1.BalanceLogItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.BalanceLogItem{Id: item.Id, ChangeType: item.ChangeType, Amount: item.Amount,
			BeforeBalance: item.BeforeBalance, AfterBalance: item.AfterBalance, BizNo: item.BizNo, Reason: item.Reason, CreatedAt: viewtime.Format(item.CreatedAt)})
	}
	return &v1.BalanceLogsRes{Balance: output.Balance, Items: items, Total: output.Total}, nil
}
