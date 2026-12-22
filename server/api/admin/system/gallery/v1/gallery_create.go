package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// CreateReq 上传一张图库图片：jpg、png、webp、gif，不超过 50 MB
type CreateReq struct {
	g.Meta `path:"/create" method:"post" tags:"图库管理" summary:"上传图库图片" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#gallery.upload_required" dc:"jpg、png、webp、gif 图片，不超过 50 MB"`
	Name   string            `json:"name" v:"required|max-length:64#gallery.name_required|gallery.name_too_long"`
	Sort   *int              `json:"sort" v:"between:0,9999#gallery.sort_out_of_range"`
	Status int               `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
}

// CreateRes 上传图库图片响应
type CreateRes struct {
	Id int64 `json:"id,string"`
}
