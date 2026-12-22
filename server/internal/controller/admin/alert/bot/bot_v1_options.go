package bot

import (
	"context"

	"vogo/api/admin/alert/bot/v1"
	"vogo/internal/service/alertbot"
)

func (c *ControllerV1) Options(ctx context.Context, req *v1.OptionsReq) (*v1.OptionsRes, error) {
	rows, err := alertbot.Options(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Option, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.Option{Id: row.ID, Name: row.Name, Platform: row.Platform, Status: row.Status, HasApp: row.HasApp})
	}
	return &v1.OptionsRes{Items: items}, nil
}
