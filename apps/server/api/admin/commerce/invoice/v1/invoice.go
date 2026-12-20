package v1

// Item 发票列表项
type Item struct {
	Id           string `json:"id"`
	TenantId     string `json:"tenantId"`
	TenantName   string `json:"tenantName"`
	OrderId      string `json:"orderId"`
	OrderNo      string `json:"orderNo"`
	Title        string `json:"title"`
	TaxNo        string `json:"taxNo"`
	InvoiceNo    string `json:"invoiceNo"`
	AmountCents  int64  `json:"amountCents"`
	Status       string `json:"status"`
	Remark       string `json:"remark"`
	AttachmentId int64  `json:"attachmentId,string"`
	FileUrl      string `json:"fileUrl"`
	IssuedAt     string `json:"issuedAt"`
	CreatedAt    string `json:"createdAt"`
}
