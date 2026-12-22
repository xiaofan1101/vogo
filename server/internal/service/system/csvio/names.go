package csvio

import (
	"strings"

	"vogo/internal/library/i18n"
)

const (
	// 列名的译文：先找「导出类型.列名」，没有时用各种导出共用的「列名」。
	columnNamePrefix = "export_column."
	valueNamePrefix  = "export_value."
)

// valueNameFamilies 是名称登记在业务自己的编码下的取值；其余取值的名称在 export_value.<取值类别>.<代码>。
var valueNameFamilies = map[string]string{
	"alert_channel":    "queue_ops.channel_",
	"alert_metric":     "monitor.metric_name_",
	"payment_provider": "commerce.providers.",
}

// ColumnNameKey 返回一种导出里一列的表头编码，没有登记时返回空串。
func ColumnNameKey(kind, column string) string {
	for _, key := range []string{columnNamePrefix + kind + "." + column, columnNamePrefix + column} {
		if i18n.Has(key) {
			return key
		}
	}
	return ""
}

func columnName(lang i18n.Lang, kind, column string) string {
	if key := ColumnNameKey(kind, column); key != "" {
		return i18n.Text(lang, key, nil)
	}
	return column
}

// WriteHeader 按导出文件的语言写表头：先按列名去掉没有权限的列，再把留下的列名换成名称。
func (w *CsvDownloadWriter) WriteHeader(kind string, columns []string) error {
	return w.writeRow(columns, func(column string) string { return columnName(w.lang, kind, column) })
}

func valueNameKeyPrefix(set string) string {
	if prefix, ok := valueNameFamilies[set]; ok {
		return prefix
	}
	return valueNamePrefix + set + "."
}

// HasValueNames 返回取值类别有没有登记名称。
func HasValueNames(set string) bool { return len(i18n.KeysWithPrefix(valueNameKeyPrefix(set))) > 0 }

// ValueName 按导出文件的语言返回代码的名称，set 是取值类别；没有登记名称的原样返回。
func (w *CsvDownloadWriter) ValueName(set, code string) string {
	// 编码里的点是分段符，指标这类带点的代码登记时换成下划线。
	if key := valueNameKeyPrefix(set) + strings.ReplaceAll(code, ".", "_"); code != "" && i18n.Has(key) {
		return i18n.Text(w.lang, key, nil)
	}
	return code
}

// ImportColumns 是一种导入认得的表头：列名本身，以及同类导出文件在各语言下的表头。导出的文件填好密码就能直接导入，
// 不要求导入人和导出人用同一种界面语言。
type ImportColumns map[string]string

// NewImportColumns 列出 kind 这种导出的 columns 各列认得的表头。
func NewImportColumns(kind string, columns []string) ImportColumns {
	names := ImportColumns{}
	for _, column := range columns {
		for _, lang := range i18n.Languages {
			names[strings.ToLower(columnName(lang, kind, column))] = column
		}
	}
	return names
}

func (c ImportColumns) column(header string) string {
	if column, ok := c[strings.ToLower(header)]; ok {
		return column
	}
	return header
}

// ImportValueCode 把导出文件里的名称（任一语言）换回代码；不是名称的原样返回，由调用方校验。
func ImportValueCode(set, value string) string {
	value = strings.TrimSpace(value)
	prefix := valueNameKeyPrefix(set)
	for _, key := range i18n.KeysWithPrefix(prefix) {
		for _, lang := range i18n.Languages {
			if strings.EqualFold(i18n.Text(lang, key, nil), value) {
				return strings.TrimPrefix(key, prefix)
			}
		}
	}
	return value
}
