package attachment

import (
	"context"
	"strconv"

	"vogo/api/admin/common/attachment/v1"
)

// References 查看附件被哪些业务记录引用
func (c *ControllerV1) References(ctx context.Context, req *v1.ReferencesReq) (res *v1.ReferencesRes, err error) {
	references, err := c.attachmentSvc.References(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	items := make([]v1.Reference, 0, len(references))
	for _, reference := range references {
		ids := make([]string, 0, len(reference.RecordIds))
		for _, id := range reference.RecordIds {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
		items = append(items, v1.Reference{Table: reference.Table, Column: reference.Column, Count: reference.Count, RecordIds: ids})
	}
	return &v1.ReferencesRes{Items: items}, nil
}
