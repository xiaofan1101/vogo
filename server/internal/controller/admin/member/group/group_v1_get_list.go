package group

import (
	"context"
	"strconv"

	"vogo/api/admin/member/group/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberGroup", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := c.memberSvc.GroupList(ctx, &model.MemberGroupListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Keyword: req.Keyword, Status: req.Status})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		menuIds := make([]string, 0, len(item.MenuIds))
		for _, id := range item.MenuIds {
			menuIds = append(menuIds, strconv.FormatInt(id, 10))
		}
		items = append(items, v1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Code: item.Code, Status: item.Status,
			Sort: item.Sort, Remark: item.Remark, MenuIds: menuIds})
	}
	return &v1.GetListRes{Items: items, Total: output.Total}, nil
}
