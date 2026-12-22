package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetOneReq 租户详情请求
type GetOneReq struct {
	g.Meta `path:"/detail" method:"get" tags:"租户管理" summary:"获取租户详情"`
	Id     string `json:"id" v:"required|max-length:32#common.tenant_id_required|common.tenant_id_too_long"`
}

// GetOneRes 租户详情响应
type GetOneRes struct {
	Id           string `json:"id"`
	Name         string `json:"name"`
	PackageId    string `json:"packageId"`
	PackageName  string `json:"packageName"`
	ContactName  string `json:"contactName"`
	ContactPhone string `json:"contactPhone"`
	ContactEmail string `json:"contactEmail"`
	Domain       string `json:"domain"`
	ExpireAt     string `json:"expireAt"`
	GraceDays    int    `json:"graceDays"`
	Status       int    `json:"status"`
	Remark       string `json:"remark"`
	CreatedAt    string `json:"createdAt"`
	// 配额信息
	Quotas []QuotaInfo `json:"quotas"`
}
