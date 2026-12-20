package balance

import (
	"context"

	"vogo/api/admin/member/balance/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Adjust(ctx context.Context, req *v1.AdjustReq) (*v1.AdjustRes, error) {
	return &v1.AdjustRes{}, c.memberSvc.AdjustBalance(ctx, &model.MemberBalanceAdjustInput{MemberId: req.MemberId,
		Amount: req.Amount, BizNo: req.BizNo, Reason: req.Reason})
}
