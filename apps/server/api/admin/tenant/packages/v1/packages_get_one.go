package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// GetOneReq 套餐详情请求
type GetOneReq struct {
	g.Meta `path:"/detail" method:"get" tags:"套餐管理" summary:"获取套餐详情"`
	Id     string `json:"id" v:"required|max-length:32#tenant.package_id_required|tenant.package_id_too_long"`
}

// GetOneRes 套餐详情响应
type GetOneRes struct {
	Id                string  `json:"id"`
	Name              string  `json:"name"`
	Code              string  `json:"code"`
	Version           int     `json:"version"`
	MaxUsers          int     `json:"maxUsers"`
	MaxStorage        int64   `json:"maxStorage"`
	MonthlyPriceCents int64   `json:"monthlyPriceCents"`
	AllowCustomBrand  bool    `json:"allowCustomBrand" dc:"是否允许租户自定义品牌"`
	MenuIds           []int64 `json:"menuIds"`
	Status            int     `json:"status"`
	Sort              int     `json:"sort"`
	Remark            string  `json:"remark"`
	CreatedAt         string  `json:"createdAt"`
}
