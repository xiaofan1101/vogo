package dictdata

import (
	"context"
	"strings"

	"vogo/api/admin/system/dictdata/v1"
)

// Options 获取字典选项
func (c *ControllerV1) Options(ctx context.Context, req *v1.OptionsReq) (res *v1.OptionsRes, err error) {
	options, err := c.dictDataSvc.Options(ctx, strings.Split(req.Types, ","))
	if err != nil {
		return nil, err
	}
	items := make(map[string][]v1.DictOption, len(options))
	for dictType, values := range options {
		mapped := make([]v1.DictOption, 0, len(values))
		for _, value := range values {
			mapped = append(mapped, v1.DictOption{Label: value.Label, Value: value.Value, ListClass: value.ListClass, CssClass: value.CssClass, IsDefault: value.IsDefault})
		}
		items[dictType] = mapped
	}
	return &v1.OptionsRes{Items: items}, nil
}
