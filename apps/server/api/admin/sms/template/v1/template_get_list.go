package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type GetListReq struct {
	Filters            string `json:"filters" v:"max-length:8192#common.filters_too_long" dc:"额外筛选条件 JSON；仅接受对应列表支持的字段，条件之间为 AND"`
	SortBy             string `json:"sortBy" v:"max-length:64#list_filter.order_invalid"`
	SortDirection      string `json:"sortDirection" v:"max-length:4#list_filter.order_invalid"`
	Signature          string `json:"signature" v:"max-length:200#sms.signature_filter_too_long"`
	ProviderTemplateId string `json:"providerTemplateId" v:"max-length:200#sms.provider_template_id_filter_too_long"`
	CreatedFrom        string `json:"createdFrom" v:"max-length:40#common.created_from_invalid"`
	CreatedTo          string `json:"createdTo" v:"max-length:40#common.created_to_invalid"`

	g.Meta   `path:"/template/list" method:"get" tags:"通知中心-短信" summary:"获取短信模板列表"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	Keyword  string `json:"keyword" v:"max-length:100#common.keyword_too_long"`
	Status   int    `json:"status"`
}

type GetListRes struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
}
