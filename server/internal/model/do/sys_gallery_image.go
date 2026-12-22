// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysGalleryImage is the golang structure of table sys_gallery_image for DAO operations like Where/Data.
type SysGalleryImage struct {
	g.Meta       `orm:"table:sys_gallery_image, do:true"`
	Id           any         // 主键
	TenantId     any         // 租户标识，default 为平台内置图片
	Name         any         // 图片名称
	AttachmentId any         // 同租户附件 ID
	Status       any         // 状态：1 启用，2 停用
	Sort         any         // 排序，越小越靠前
	CreatedBy    any         // 创建人
	UpdatedBy    any         // 最后操作人
	CreatedAt    *gtime.Time // 创建时间
	UpdatedAt    *gtime.Time // 更新时间
}
