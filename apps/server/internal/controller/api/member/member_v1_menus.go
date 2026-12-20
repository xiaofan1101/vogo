package member

import (
	"context"

	"vogo/api/api/member/v1"
)

func (c *ControllerV1) Menus(ctx context.Context, req *v1.MenusReq) (*v1.MenusRes, error) {
	ctx, auth, err := c.memberAuthInput(ctx)
	if err != nil {
		return nil, err
	}
	output, err := c.memberSvc.PortalMenus(ctx, auth)
	if err != nil {
		return nil, err
	}
	items := make([]v1.MenuItem, 0, len(output))
	for _, item := range output {
		items = append(items, v1.MenuItem{Id: item.Id, Pid: item.Pid, Name: item.Name, Path: item.Path, Icon: item.Icon,
			MenuType: item.MenuType, External: item.External, Sort: item.Sort})
	}
	return &v1.MenusRes{Items: items}, nil
}
