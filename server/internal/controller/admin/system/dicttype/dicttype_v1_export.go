package dicttype

import (
	"context"

	"vogo/api/admin/system/dicttype/v1"
)

// Export 导出字典及字典项
func (c *ControllerV1) Export(ctx context.Context, req *v1.ExportReq) (res *v1.ExportRes, err error) {
	data, err := c.dictTypeSvc.Export(ctx, req.Ids)
	if err != nil {
		return nil, err
	}
	return &v1.ExportRes{Dictionaries: mapDictTransferTypes(data.Dictionaries)}, nil
}
