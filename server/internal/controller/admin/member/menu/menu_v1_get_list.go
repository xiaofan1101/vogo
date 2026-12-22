package menu

import (
	"context"

	"vogo/api/admin/member/menu/v1"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	output, err := c.memberSvc.MenuList(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output))
	for _, item := range output {
		items = append(items, mapMemberMenu(item))
	}
	return &v1.GetListRes{Items: items}, nil
}
