package config

import "context"

const (
	// ExportFormatKey 是列表「导出」生成的文件格式：csv 或 xlsx（与 tablefile 的格式名一致）。
	// 租户可以改成自己的，没改时沿用平台设置。
	ExportFormatKey = "export.format"

	ExportFormatCSV  = "csv"
	ExportFormatXLSX = "xlsx"
)

// ExportFormat 返回当前租户的列表导出格式；读取失败或取值不认识时用 csv。
func (s *sConfig) ExportFormat(ctx context.Context) string {
	if value := s.RuntimeString(ctx, ExportFormatKey, ExportFormatCSV); value == ExportFormatXLSX {
		return ExportFormatXLSX
	}
	return ExportFormatCSV
}
