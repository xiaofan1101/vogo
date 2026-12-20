package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 合同状态流转请求
type StatusReq struct {
	g.Meta `path:"/contract/status" method:"post" tags:"商业化" summary:"流转合同状态"`
	Id     string `json:"id" v:"required|max-length:32#commerce.contract_id_required|commerce.contract_id_too_long"`
	Status string `json:"status" v:"required|max-length:16#commerce.contract_status_required|commerce.contract_status_too_long"`
	Remark string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// StatusRes 合同状态流转响应
type StatusRes struct {
	Id     string `json:"id"`
	Status string `json:"status"`
}
