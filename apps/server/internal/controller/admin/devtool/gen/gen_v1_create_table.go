package gen

import (
	"context"

	"vogo/api/admin/devtool/gen/v1"
	"vogo/internal/model"
)

// CreateTable 可视化建表
func (c *ControllerV1) CreateTable(ctx context.Context, req *v1.CreateTableReq) (res *v1.CreateTableRes, err error) {
	columns := make([]model.GenCreateTableColumn, 0, len(req.Columns))
	for _, column := range req.Columns {
		columns = append(columns, model.GenCreateTableColumn{
			Name: column.Name, SqlType: column.SqlType, Comment: column.Comment,
			IsMultiValue: column.IsMultiValue, IsPrimary: column.IsPrimary, Nullable: column.Nullable, DefaultValue: column.DefaultValue,
		})
	}
	output, err := c.genSvc.CreateTable(ctx, model.GenCreateTableInput{
		TableName: req.TableName, TableComment: req.TableComment, Columns: columns,
	})
	if err != nil {
		return nil, err
	}
	return &v1.CreateTableRes{TableName: output.TableName}, nil
}
