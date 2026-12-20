package menu

import (
	"context"

	"vogo/api/admin/member/menu/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.memberSvc.MenuUpdate(ctx, &model.MemberMenuUpdateInput{Id: req.Id, MemberMenuCreateInput: model.MemberMenuCreateInput{Pid: req.Pid, Name: req.Name, Path: req.Path, Icon: req.Icon, MenuType: req.MenuType, External: req.External, Status: req.Status, Remark: req.Remark}})
	if err != nil {
		return nil, err
	}
	return &v1.UpdateRes{Id: id}, nil
}
