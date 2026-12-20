package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ImportReq 导入字典请求
type ImportReq struct {
	g.Meta       `path:"/import" method:"post" tags:"字典类型管理" summary:"导入字典及字典项" transaction:"service"`
	Dictionaries []DictTransferType `json:"dictionaries" v:"required|max-length:100#dict.import_empty|dict.import_types_too_many"`
}

// ImportRes 导入字典响应
type ImportRes struct {
	Types int `json:"types"`
	Items int `json:"items"`
}
