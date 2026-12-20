package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetListReq 获取数据库表列表（未导入的）
type GetListReq struct {
	g.Meta    `path:"/table/list" method:"get" tags:"代码生成" summary:"获取数据库表列表"`
	TableName string `json:"tableName" v:"max-length:255#devtool.table_name_too_long"`
}

type GetListRes []Item
