package reference

import (
	"context"

	"vogo/api/admin/system/reference/v1"
	"vogo/internal/model"
	"vogo/internal/service/system/recycle"
)

func (c *ControllerV1) Options(ctx context.Context, req *v1.OptionsReq) (*v1.OptionsRes, error) {
	rows, err := recycle.ReferenceOptions(ctx, &model.ReferenceOptionsInput{Table: req.Table, Keyword: req.Keyword, Ids: req.Ids, Pid: req.Pid, AfterId: req.AfterId, IncludePath: req.IncludePath})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Option, 0, len(rows))
	for _, row := range rows {
		item := v1.Option{Id: row.Id, Fields: row.Fields}
		for _, node := range row.Path {
			item.Path = append(item.Path, v1.PathNode{Id: node.Id, Fields: node.Fields})
		}
		items = append(items, item)
	}
	return &v1.OptionsRes{Items: items}, nil
}
