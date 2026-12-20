package v1

// Item 合同列表项
type Item struct {
	Id            string `json:"id"`
	TenantId      string `json:"tenantId"`
	TenantName    string `json:"tenantName"`
	OrderId       string `json:"orderId"`
	OrderNo       string `json:"orderNo"`
	Name          string `json:"name"`
	AttachmentId  int64  `json:"attachmentId,string"`
	AttachmentUrl string `json:"attachmentUrl"`
	Status        string `json:"status"`
	Remark        string `json:"remark"`
	ReviewedAt    string `json:"reviewedAt"`
	ArchivedAt    string `json:"archivedAt"`
	CreatedAt     string `json:"createdAt"`
}

type Fields struct {
	OrderId       string `json:"orderId" v:"required|max-length:32#commerce.order_id_required|commerce.order_id_too_long"`
	Name          string `json:"name" v:"required|max-length:200#commerce.contract_name_required|commerce.contract_name_too_long"`
	AttachmentId  string `json:"attachmentId" v:"max-length:20#commerce.attachment_id_invalid"`
	AttachmentUrl string `json:"attachmentUrl" v:"max-length:512#commerce.contract_attachment_url_too_long"`
	Status        string `json:"status" v:"max-length:16#commerce.contract_status_too_long" d:"draft"`
	Remark        string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
