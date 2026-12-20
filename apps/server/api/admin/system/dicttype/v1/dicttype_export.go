package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ExportReq 导出字典请求
type ExportReq struct {
	g.Meta `path:"/export" method:"post" tags:"字典类型管理" summary:"导出字典及字典项"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#dict.export_required|common.batch_limit"`
}

// ExportRes 导出字典响应，内容可直接作为导入文件
type ExportRes struct {
	Dictionaries []DictTransferType `json:"dictionaries"`
}
