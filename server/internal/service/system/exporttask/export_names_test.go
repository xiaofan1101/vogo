package exporttask

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"vogo/internal/library/i18n"
	systemaccess "vogo/internal/service/system/access"
	systemcsvio "vogo/internal/service/system/csvio"
)

// 每种内置导出的每一列都有名称，同一份文件里不重名；取值类别都登记了名称。新增导出或加列时在 export_column、export_value 里补。
func TestEveryBuiltInExportColumnHasAName(t *testing.T) {
	columns := maps.Clone(systemaccess.ExportFieldColumns)
	for kind, source := range listSources {
		if source.generated {
			continue
		}
		columns[kind] = strings.Fields(source.columns)
		for column, set := range source.values {
			if !slices.Contains(columns[kind], column) {
				t.Errorf("%s: %s is not an exported column", kind, column)
			}
			if !systemcsvio.HasValueNames(set) {
				t.Errorf("%s.%s: no names are registered for %s", kind, column, set)
			}
		}
	}
	for kind := range exportTypePermissions {
		if strings.HasPrefix(kind, "gen_") {
			continue
		}
		if len(columns[kind]) == 0 {
			t.Errorf("%s: no columns", kind)
		}
		for _, lang := range i18n.Languages {
			seen := map[string]string{}
			for _, column := range columns[kind] {
				key := systemcsvio.ColumnNameKey(kind, column)
				if key == "" {
					t.Errorf("%s.%s has no name", kind, column)
					continue
				}
				name := i18n.Text(lang, key, nil)
				if other, exists := seen[name]; exists {
					t.Errorf("%s: %s and %s are both named %q in %s", kind, other, column, name, lang)
				}
				seen[name] = column
			}
		}
	}
}
