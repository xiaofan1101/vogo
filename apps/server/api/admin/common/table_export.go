package common

import "github.com/gogf/gf/v2/frame/g"

// TableExportFileReq 把列表当前页或勾选的行生成导出文件：内容由前端从页面上取，文件格式按系统配置
// 「导出 → 列表导出格式」（CSV 或 XLSX）。所有登录用户都能用，只做格式转换，不读业务数据。
type TableExportFileReq struct {
	g.Meta `path:"/file" method:"post" tags:"列表导出" summary:"把列表内容生成导出文件"`
	Rows   [][]string `json:"rows" v:"required|max-length:5001#table_export.rows_required|table_export.too_many_rows" dc:"第一行是表头，其余每行一条数据；最多 5001 行（含表头）、200 列，每格不超过 32767 个字符"`
}

// TableExportFileRes 直接写出文件，没有 JSON 响应体。
type TableExportFileRes struct{}
