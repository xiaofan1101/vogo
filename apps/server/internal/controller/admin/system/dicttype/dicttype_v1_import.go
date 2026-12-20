package dicttype

import (
	"context"

	"vogo/api/admin/system/dicttype/v1"
)

// Import 导入字典及字典项
func (c *ControllerV1) Import(ctx context.Context, req *v1.ImportReq) (res *v1.ImportRes, err error) {
	result, err := c.dictTypeSvc.Import(ctx, mapDictTransferInput(req.Dictionaries))
	if err != nil {
		return nil, err
	}
	return &v1.ImportRes{Types: result.Types, Items: result.Items}, nil
}
