package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// CreateTableReq 可视化建表
type CreateTableReq struct {
	g.Meta       `path:"/create-table" method:"post" tags:"代码生成" summary:"可视化建表"`
	TableName    string              `json:"tableName" v:"required|max-length:46#devtool.table_name_required|devtool.table_name_rule"`
	TableComment string              `json:"tableComment" v:"max-length:4096#devtool.table_comment_max_4096"`
	Columns      []CreateTableColumn `json:"columns" v:"required|max-length:128#devtool.columns_required|devtool.columns_too_many"`
}

type CreateTableRes struct {
	TableName string `json:"tableName"`
}
