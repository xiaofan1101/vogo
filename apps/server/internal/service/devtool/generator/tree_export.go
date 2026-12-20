package generator

import "vogo/internal/consts"

func (data TplData) IsTree() bool {
	return data.GenType == consts.GenTypeTree
}

func (data TplData) treeColumn(key string) GenColumn {
	if data.IsTree() {
		options, _ := data.Options["tree"].(map[string]any)
		for _, column := range data.AllColumns {
			if column.Name == options[key] {
				return column
			}
		}
	}
	return GenColumn{}
}

func (data TplData) TreeCycleKey() string { return "devtool.tree_cycle" }

func (data TplData) TreePID() GenColumn   { return data.treeColumn("pidColumn") }
func (data TplData) TreeTitle() GenColumn { return data.treeColumn("titleColumn") }

// ExportColumns 按配置顺序导出。导出列与列表显示列相互独立。
func (data TplData) ExportColumns() []GenColumn {
	var columns []GenColumn
	for _, col := range data.AllColumns {
		if col.IsExport {
			columns = append(columns, col)
		}
	}
	return columns
}

func (data TplData) HasExport() bool        { return len(data.ExportColumns()) > 0 }
func (data TplData) ExportTaskType() string { return "gen_" + data.Table }
