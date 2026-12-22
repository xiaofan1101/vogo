package bot

import (
	"context"

	"vogo/api/admin/alert/bot/v1"
	botcontroller "vogo/internal/controller/admin/bot"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/service/alertbot"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	rows, err := alertbot.List(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.Item{AuditInfo: commonController.MapAuditInfo(row.AuditInfo), Id: row.ID, Name: row.Name, Status: row.Status,
			Remark: row.Remark, Config: botcontroller.ViewFromConfig(row.Config)})
	}
	return &v1.GetListRes{Items: items, Total: len(items)}, nil
}
