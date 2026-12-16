package backup

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"vogo/internal/library/i18n"
)

// renderDataExportReadme 按导出语言（发起导出的人的界面语言）生成导出包里的说明：租户、导出时间、各表行数、
// 剔除的字段及原因、附件统计和未能导出的附件，并说明这不是可恢复的备份。
func renderDataExportReadme(summary dataExportSummary) string {
	text := func(key string, params ...i18n.Params) string {
		return i18n.Text(summary.Language, key, i18n.Merge(params...))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", text("backup.export_readme_title"))
	fmt.Fprintf(&b, "- %s\n", text("backup.export_readme_tenant", i18n.Params{"name": markdownText(summary.TenantName), "id": summary.TenantId}))
	fmt.Fprintf(&b, "- %s\n", text("backup.export_readme_exported_at", i18n.Params{"time": summary.ExportedAt.UTC().Format(time.DateTime)}))
	fmt.Fprintf(&b, "- %s\n\n", text("backup.export_readme_not_backup"))

	fmt.Fprintf(&b, "## %s\n\n", text("backup.export_readme_structure_title"))
	fmt.Fprintf(&b, "- %s\n", text("backup.export_readme_structure_tables"))
	fmt.Fprintf(&b, "- %s\n", text("backup.export_readme_structure_attachments"))
	fmt.Fprintf(&b, "- %s\n\n", text("backup.export_readme_structure_readme"))

	fmt.Fprintf(&b, "## %s\n\n", text("backup.export_readme_rows_title"))
	writeMarkdownTableHeader(&b, []string{text("backup.export_readme_column_file"), text("backup.export_readme_column_rows")}, "| --- | ---: |")
	for _, table := range summary.Tables {
		fmt.Fprintf(&b, "| `tables/%s.jsonl` | %d |\n", table.Name, table.Rows)
	}

	fmt.Fprintf(&b, "\n## %s\n\n%s\n\n", text("backup.export_readme_stripped_title"), text("backup.export_readme_stripped_intro"))
	writeMarkdownTableHeader(&b, []string{text("backup.export_readme_column_table"), text("backup.export_readme_column_field"), text("backup.export_readme_column_reason")}, "| --- | --- | --- |")
	for _, line := range dataExportStrippedColumnLines(summary.Language) {
		b.WriteString(line)
	}
	fmt.Fprintf(&b, "\n%s\n\n", text("backup.export_readme_secret_config"))

	attachments := summary.Attachments
	fmt.Fprintf(&b, "## %s\n\n", text("backup.export_readme_attachments_title"))
	fmt.Fprintf(&b, "- %s\n", text("backup.export_readme_attachments_summary", i18n.Params{
		"total": attachments.Total, "count": attachments.Count, "size": humanDataSize(attachments.Bytes), "bytes": attachments.Bytes,
	}))
	if len(attachments.Issues) == 0 {
		fmt.Fprintf(&b, "- %s\n", text("backup.export_readme_attachments_complete"))
		return b.String()
	}
	fmt.Fprintf(&b, "- %s\n\n", text("backup.export_readme_attachments_issues", i18n.Params{"count": len(attachments.Issues)}))
	writeMarkdownTableHeader(&b, []string{text("backup.export_readme_column_attachment_id"), text("backup.export_readme_column_file_name"), text("backup.export_readme_column_reason")}, "| --- | --- | --- |")
	for _, issue := range attachments.Issues {
		fmt.Fprintf(&b, "| %d | %s | %s |\n", issue.Id, markdownText(issue.Name), text(issue.Reason))
	}
	return b.String()
}

func writeMarkdownTableHeader(b *strings.Builder, columns []string, separator string) {
	fmt.Fprintf(b, "| %s |\n%s\n", strings.Join(columns, " | "), separator)
}

// dataExportStrippedColumnLines 列出剔除的字段：原因按导出语言渲染，按表名、列名排序。
func dataExportStrippedColumnLines(lang i18n.Lang) []string {
	lines := []string{}
	for table, columns := range tenantDataExportStrippedColumns {
		for column, reason := range columns {
			lines = append(lines, fmt.Sprintf("| `%s` | `%s` | %s |\n", table, column, i18n.Text(lang, reason, nil)))
		}
	}
	sort.Strings(lines)
	return lines
}

// markdownText 去掉会破坏表格的竖线和换行。
func markdownText(value string) string {
	return strings.NewReplacer("|", "｜", "\r", " ", "\n", " ", "`", "'").Replace(value)
}

func humanDataSize(size int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value, unit := float64(size), 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", size)
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}
