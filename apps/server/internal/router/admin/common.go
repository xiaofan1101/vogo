package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin/common"
	"vogo/internal/controller/admin/system"
)

// commonRoutes 注册登录后各页面共用（controller/admin/common）的接口：权限码与解锁、列表导出、附件。
func commonRoutes(group *ghttp.RouterGroup) {
	group.Group("/auth", func(group *ghttp.RouterGroup) {
		group.Bind(common.Auth.GetAccessCodes)
		group.Bind(common.Auth.UnlockScreen)
		group.Bind(system.Role.FieldAccess)
	})

	// 列表导出：把当前页或勾选的行生成 CSV、XLSX 文件，所有登录用户都能用
	group.Group("/table-export", func(group *ghttp.RouterGroup) {
		group.Bind(common.TableExport.File)
	})

	// 文件管理
	group.Group("/attachment", func(group *ghttp.RouterGroup) {
		group.Bind(common.Attachment.List)
		group.Bind(common.Attachment.Usage)
		group.Bind(common.Attachment.SignUrl)
		group.Bind(common.Attachment.References)
		group.Bind(common.Attachment.Delete)
		group.Bind(common.Attachment.Upload)
		group.Bind(common.Attachment.ChunkBegin)
		group.Bind(common.Attachment.ChunkUpload)
		group.Bind(common.Attachment.ChunkMerge)
		group.Bind(common.Attachment.ChunkProgress)
		group.Bind(common.Attachment.ChunkCancel)
		group.Bind(common.Attachment.Rename)
		group.Bind(common.Attachment.DownloadArchive)
	})
}
