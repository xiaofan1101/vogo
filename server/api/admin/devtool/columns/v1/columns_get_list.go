package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 获取表的列信息
type GetListReq struct {
	g.Meta    `path:"/column/list" method:"get" tags:"代码生成" summary:"获取表列信息"`
	TableName string `json:"tableName" v:"required|max-length:46#devtool.table_name_required|devtool.table_name_rule"`
	Schema    string `json:"schema" v:"max-length:64#devtool.schema_too_long" d:"shared"`
}

type GetListRes []Item
