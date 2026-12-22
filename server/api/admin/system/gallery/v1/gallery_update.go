package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// UpdateReq 修改本租户图片的名称、排序和状态
type UpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"图库管理" summary:"修改图库图片" transaction:"service"`
	Id     int64  `json:"id" v:"required|min:1#gallery.image_required|gallery.image_required"`
	Name   string `json:"name" v:"required|max-length:64#gallery.name_required|gallery.name_too_long"`
	Sort   *int   `json:"sort" v:"between:0,9999#gallery.sort_out_of_range"`
	Status int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
}

// UpdateRes 修改图库图片响应
type UpdateRes struct{}
