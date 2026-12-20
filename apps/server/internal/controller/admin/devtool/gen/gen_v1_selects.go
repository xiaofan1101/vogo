package gen

import (
	"context"

	"vogo/api/admin/devtool/gen/v1"
)

// Selects 获取选项数据
func (c *ControllerV1) Selects(ctx context.Context, req *v1.SelectsReq) (res *v1.SelectsRes, err error) {
	output, err := c.genSvc.Selects(ctx)
	if err != nil {
		return nil, err
	}
	tables := make([]v1.ReferenceTableOption, 0, len(output.RefTables))
	for _, item := range output.RefTables {
		tables = append(tables, v1.ReferenceTableOption{Value: item.Value, Label: item.Label, IsTree: item.IsTree})
	}
	return &v1.SelectsRes{
		GenTypes: toGenSelectOptions(output.GenTypes), FormModes: toGenSelectOptions(output.FormModes),
		FormRoles: toGenSelectOptions(output.FormRoles), QueryWheres: toGenSelectOptions(output.QueryWheres),
		TableAligns: toGenSelectOptions(output.TableAligns), DictTypes: toGenSelectOptions(output.DictTypes),
		RefTables: tables,
	}, nil
}
