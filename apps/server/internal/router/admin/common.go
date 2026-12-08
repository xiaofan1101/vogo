package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/controller/admin"
)

// commonRoutes 注册登录后各页面共用（controller/admin/common）的接口：权限码与解锁、列表导出、附件。
func commonRoutes(group *ghttp.RouterGroup) {
	group.Group("/auth", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Auth.GetAccessCodes)
		group.Bind(admin.Auth.UnlockScreen)
		group.Bind(admin.Role.FieldAccess)
	})

	// 列表导出：把当前页或勾选的行生成 CSV、XLSX 文件，所有登录用户都能用
	group.Group("/table-export", func(group *ghttp.RouterGroup) {
		group.Bind(admin.TableExport.File)
	})

	// 文件管理
	group.Group("/attachment", func(group *ghttp.RouterGroup) {
		group.Bind(admin.Attachment.List)
		group.Bind(admin.Attachment.Usage)
		group.Bind(admin.Attachment.SignUrl)
		group.Bind(admin.Attachment.References)
		group.Bind(admin.Attachment.Delete)
		group.Bind(admin.Attachment.Upload)
		group.Bind(admin.Attachment.ChunkBegin)
		group.Bind(admin.Attachment.ChunkUpload)
		group.Bind(admin.Attachment.ChunkMerge)
		group.Bind(admin.Attachment.ChunkProgress)
		group.Bind(admin.Attachment.ChunkCancel)
		group.Bind(admin.Attachment.Rename)
		group.Bind(admin.Attachment.DownloadArchive)
	})
}
