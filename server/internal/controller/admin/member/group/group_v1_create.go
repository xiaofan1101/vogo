package group

import (
	"context"

	"vogo/api/admin/member/group/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.memberSvc.GroupCreate(ctx, &model.MemberGroupCreateInput{Name: req.Name, Code: req.Code, Status: req.Status,
		Sort: req.Sort, Remark: req.Remark, MenuIds: req.MenuIds})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: id}, nil
}
