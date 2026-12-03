package backup

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// renderDataExportReadme 生成导出包里的中文说明：租户、导出时间、各表行数、剔除的字段及原因、附件统计和
// 未能导出的附件，并说明这不是可恢复的备份。
func renderDataExportReadme(summary dataExportSummary) string {
	var b strings.Builder
	b.WriteString("# 数据导出说明\n\n")
	fmt.Fprintf(&b, "- 租户：%s（%s）\n", markdownText(summary.TenantName), summary.TenantId)
	fmt.Fprintf(&b, "- 导出时间：%s（UTC）\n", summary.ExportedAt.UTC().Format(time.DateTime))
	b.WriteString("- 这是数据导出，不是备份，不能用于恢复：导出时剔除了登录凭据、密钥和密文，平台也不提供导入入口。需要找回数据请联系平台管理员。\n\n")

	b.WriteString("## 文件结构\n\n")
	b.WriteString("- `tables/<schema>.<表名>.json`：每张表一个 JSON 数组，每个元素是一行，字段名与数据库列名一致。所有表读取自同一个数据库快照，相互一致。\n")
	b.WriteString("- `attachments/<附件ID>_<文件名>`：未删除附件的原文件；附件 ID 对应 `tables/shared.sys_attachment.json` 里的 `id`。\n")
	b.WriteString("- `README.md`：本说明。\n\n")

	b.WriteString("## 各表行数\n\n| 文件 | 行数 |\n| --- | ---: |\n")
	for _, table := range summary.Tables {
		fmt.Fprintf(&b, "| `tables/%s.json` | %d |\n", table.Name, table.Rows)
	}

	b.WriteString("\n## 剔除的字段\n\n下列字段是登录凭据、密钥、密文或只用于防伪造、防重放的校验值，导出时整列删除：\n\n| 表 | 字段 | 原因 |\n| --- | --- | --- |\n")
	for _, line := range dataExportStrippedColumnLines() {
		b.WriteString(line)
	}
	b.WriteString("\n另外，配置中心的密文配置项（`shared.config_item` 中 `is_secret` 为 true 的行）的 `value`，以及配置发布快照（`shared.config_release` 的 `snapshot`）里密文配置项的 `value`，导出为空字符串。\n\n")

	attachments := summary.Attachments
	b.WriteString("## 附件\n\n")
	fmt.Fprintf(&b, "- 未删除的附件共 %d 个，完整导出 %d 个，合计 %s（%d 字节）。\n", attachments.Total, attachments.Count, humanDataSize(attachments.Bytes), attachments.Bytes)
	if len(attachments.Issues) == 0 {
		b.WriteString("- 全部附件都已完整导出。\n")
		return b.String()
	}
	fmt.Fprintf(&b, "- 以下 %d 个附件未能完整导出（文件丢失、读取失败或大小与记录不一致）：\n\n| 附件 ID | 文件名 | 原因 |\n| --- | --- | --- |\n", len(attachments.Issues))
	for _, issue := range attachments.Issues {
		fmt.Fprintf(&b, "| %d | %s | %s |\n", issue.Id, markdownText(issue.Name), issue.Reason)
	}
	return b.String()
}

func dataExportStrippedColumnLines() []string {
	lines := []string{}
	for table, columns := range tenantDataExportStrippedColumns {
		for column, reason := range columns {
			lines = append(lines, fmt.Sprintf("| `%s` | `%s` | %s |\n", table, column, reason))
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
