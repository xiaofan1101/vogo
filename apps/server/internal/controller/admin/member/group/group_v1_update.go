package group

import (
	"context"

	"vogo/api/admin/member/group/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.memberSvc.GroupUpdate(ctx, &model.MemberGroupUpdateInput{Id: req.Id, MemberGroupCreateInput: model.MemberGroupCreateInput{Name: req.Name, Code: req.Code, Status: req.Status, Sort: req.Sort, Remark: req.Remark, MenuIds: req.MenuIds}})
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Id: id}, nil
}
