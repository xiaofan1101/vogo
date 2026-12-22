package admin

import (
	"github.com/gogf/gf/v2/net/ghttp"

	commonattachment "vogo/internal/controller/admin/common/attachment"
	commonsession "vogo/internal/controller/admin/common/session"
	commontableexport "vogo/internal/controller/admin/common/tableexport"
)

// commonRoutes 注册登录后各页面共用（controller/admin/common）的接口：权限码与解锁、列表导出、附件。
func commonRoutes(group *ghttp.RouterGroup) {
	group.Group("/auth", func(group *ghttp.RouterGroup) {
		group.Bind(commonsession.NewV1())
	})

	// 列表导出：把当前页或勾选的行生成 CSV、XLSX 文件，所有登录用户都能用
	group.Group("/table-export", func(group *ghttp.RouterGroup) {
		group.Bind(commontableexport.NewV1())
	})

	// 文件管理
	group.Group("/attachment", func(group *ghttp.RouterGroup) {
		group.Bind(commonattachment.NewV1())
	})
}
