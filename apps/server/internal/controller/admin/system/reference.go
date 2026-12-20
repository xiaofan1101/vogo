package system

import (
	"context"

	api "vogo/api/admin/system"
	"vogo/internal/model"
	"vogo/internal/service/system/recycle"
)

var Reference = cReference{}

type cReference struct{}

func (c *cReference) Options(ctx context.Context, req *api.ReferenceOptionsReq) (*api.ReferenceOptionsRes, error) {
	rows, err := recycle.ReferenceOptions(ctx, &model.ReferenceOptionsInput{Table: req.Table, Keyword: req.Keyword, Ids: req.Ids, Pid: req.Pid, AfterId: req.AfterId, IncludePath: req.IncludePath})
	if err != nil {
		return nil, err
	}
	items := make([]api.ReferenceOption, 0, len(rows))
	for _, row := range rows {
		item := api.ReferenceOption{Id: row.Id, Fields: row.Fields}
		for _, node := range row.Path {
			item.Path = append(item.Path, api.ReferencePathNode{Id: node.Id, Fields: node.Fields})
		}
		items = append(items, item)
	}
	return &api.ReferenceOptionsRes{Items: items}, nil
}
