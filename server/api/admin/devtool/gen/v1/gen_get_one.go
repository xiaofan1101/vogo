package v1

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
)

// GetOneReq 获取生成配置详情
type GetOneReq struct {
	g.Meta `path:"/detail" method:"get" tags:"代码生成" summary:"获取生成配置详情"`
	Id     int64 `json:"id" v:"required#devtool.id_required"`
}

type GetOneRes struct {
	Id            int64       `json:"id,string"`
	GenType       int         `json:"genType"`
	GenTemplate   int         `json:"genTemplate"`
	VarName       string      `json:"varName"`
	Options       *gjson.Json `json:"options"`
	DbName        string      `json:"dbName"`
	TableName     string      `json:"tableName"`
	TableComment  string      `json:"tableComment"`
	ModuleName    string      `json:"moduleName"`
	BusinessName  string      `json:"businessName"`
	SchemaName    string      `json:"schemaName"`
	MasterColumns *gjson.Json `json:"masterColumns"`
	GenStatus     int         `json:"genStatus"`
	CreatedAt     string      `json:"createdAt"`
}
