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
	rows, err := recycle.ReferenceOptions(ctx, &model.ReferenceOptionsInput{Table: req.Table, Keyword: req.Keyword, Ids: req.Ids, Pid: req.Pid})
	if err != nil {
		return nil, err
	}
	items := make([]api.ReferenceOption, 0, len(rows))
	for _, row := range rows {
		items = append(items, api.ReferenceOption{Id: row.Id, Fields: row.Fields})
	}
	return &api.ReferenceOptionsRes{Items: items}, nil
}
