package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// StatusReq 发票状态流转请求
type StatusReq struct {
	g.Meta       `path:"/invoice/status" method:"post" tags:"商业化" summary:"流转发票状态"`
	Id           string `json:"id" v:"required|max-length:32#commerce.invoice_id_required|commerce.invoice_id_too_long"`
	Status       string `json:"status" v:"required|max-length:16#commerce.invoice_status_required|commerce.invoice_status_too_long"`
	InvoiceNo    string `json:"invoiceNo" v:"max-length:64#commerce.invoice_no_too_long"`
	AttachmentId string `json:"attachmentId" v:"max-length:20#commerce.attachment_id_invalid"`
	FileUrl      string `json:"fileUrl" v:"max-length:512#commerce.invoice_file_url_too_long"`
	Remark       string `json:"remark" v:"max-length:500#common.remark_too_long"`
}

// StatusRes 发票状态流转响应
type StatusRes struct {
	Id     string `json:"id"`
	Status string `json:"status"`
}
