package menu

import (
	"context"

	"vogo/api/admin/member/menu/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	id, err := c.memberSvc.MenuCreate(ctx, &model.MemberMenuCreateInput{Pid: req.Pid, Name: req.Name, Path: req.Path,
		Icon: req.Icon, MenuType: req.MenuType, External: req.External, Status: req.Status, Remark: req.Remark})
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: id}, nil
}
