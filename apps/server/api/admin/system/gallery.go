package system

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// GalleryListReq 图库图片列表；source 为 platform 时列出平台内置图片，租户只能查看
type GalleryListReq struct {
	g.Meta     `path:"/list" method:"get" tags:"图库管理" summary:"获取图库图片列表" transaction:"service"`
	Source     string `json:"source" v:"in:tenant,platform#gallery.source_invalid"`
	Name       string `json:"name" v:"max-length:64#gallery.name_too_long"`
	Status     int    `json:"status" v:"in:0,1,2#common.status_invalid"`
	Page       int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize   int    `json:"pageSize" d:"20" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
	ExactTotal bool   `json:"exactTotal" dc:"为 true 时总数数全（最多 10 秒，数不完仍返回 totalCapped）：页面拿到 totalCapped 后用同样的条件再请求一次，显示真实总数"`
}

// GalleryItem 图库图片；url 是临时访问地址，expiresAt 是它的失效时间（秒级时间戳）
type GalleryItem struct {
	AuditInfo
	Id        int64  `json:"id,string"`
	Name      string `json:"name"`
	Status    int    `json:"status"`
	Sort      int    `json:"sort"`
	Source    string `json:"source" dc:"tenant 本租户图片，platform 平台内置图片"`
	Editable  bool   `json:"editable" dc:"false 表示平台内置图片，当前租户只能查看"`
	Url       string `json:"url"`
	ExpiresAt int64  `json:"expiresAt"`
}

// GalleryListRes 图库图片列表响应
type GalleryListRes struct {
	Items       []GalleryItem `json:"items"`
	Total       int           `json:"total"`
	TotalCapped bool          `json:"totalCapped" dc:"总数超过 10000 条时为 true：total 停在 10000，只能翻看前 10000 条"`
}

// GalleryCreateReq 上传一张图库图片：jpg、png、webp、gif，不超过 50 MB
type GalleryCreateReq struct {
	g.Meta `path:"/create" method:"post" tags:"图库管理" summary:"上传图库图片" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#gallery.upload_required" dc:"jpg、png、webp、gif 图片，不超过 50 MB"`
	Name   string            `json:"name" v:"required|max-length:64#gallery.name_required|gallery.name_too_long"`
	Sort   int               `json:"sort" d:"0" v:"between:0,9999#gallery.sort_out_of_range"`
	Status int               `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
}

// GalleryCreateRes 上传图库图片响应
type GalleryCreateRes struct {
	Id int64 `json:"id,string"`
}

// GalleryUpdateReq 修改本租户图片的名称、排序和状态
type GalleryUpdateReq struct {
	g.Meta `path:"/update" method:"post" tags:"图库管理" summary:"修改图库图片" transaction:"service"`
	Id     int64  `json:"id" v:"required|min:1#gallery.image_required|gallery.image_required"`
	Name   string `json:"name" v:"required|max-length:64#gallery.name_required|gallery.name_too_long"`
	Sort   int    `json:"sort" d:"0" v:"between:0,9999#gallery.sort_out_of_range"`
	Status int    `json:"status" d:"1" v:"in:1,2#common.status_invalid"`
}

// GalleryUpdateRes 修改图库图片响应
type GalleryUpdateRes struct{}

// GalleryDeleteReq 从图库移除本租户的图片，图片文件仍保留在文件管理中
type GalleryDeleteReq struct {
	g.Meta `path:"/delete" method:"post" tags:"图库管理" summary:"删除图库图片" transaction:"service"`
	Ids    []int64 `json:"ids" v:"required|max-length:100#gallery.delete_required|common.batch_limit"`
}

// GalleryDeleteRes 删除图库图片响应
type GalleryDeleteRes struct{}
