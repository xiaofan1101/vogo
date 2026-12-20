package devtool

import (
	"database/sql/driver"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/service/devtool/generator"
)

// renderQuerySampleSpecs 按 admin_role 的表结构渲染模块 gencheck 的生成文件，搜索栏覆盖每一类查询：
// 文字前缀、文字 IN、文字 !=、bigint NOT IN、整数区间、整数 >=、字典单选、布尔、时间区间。withFakeColumns 时再加两个
// admin_role 里没有的列（日期区间、绑定字典的整数 IN），只用于编译和页面检查，不能连库查询。
func renderQuerySampleSpecs(t *testing.T, withFakeColumns bool) []renderedGenerationArtifact {
	t.Helper()
	structure := [][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"},
		{"name", "character varying", int64(64), "varchar(64)", "", false, "名称", false, ""},
		{"code", "character varying", int64(64), "varchar(64)", "", false, "编码", false, ""},
		{"data_scope", "smallint", int64(0), "smallint", "3", true, "数据范围", false, ""},
		{"valid_from", "timestamp with time zone", int64(0), "timestamptz", "", true, "生效时间", false, ""},
		{"status", "smallint", int64(0), "smallint", "1", true, "状态", false, ""},
		{"sort", "integer", int64(0), "integer", "0", true, "排序", false, ""},
		{"remark", "text", int64(0), "text", "", true, "备注", false, ""},
		{"is_builtin", "boolean", int64(0), "boolean", "false", false, "内置", false, ""},
	}
	configured := []generator.GenColumn{
		{Name: "id", Dc: "ID", IsList: true, IsPrimary: true, IsQuery: true, QueryWhere: consts.WhereModeNotIn},
		{Name: "name", Dc: "名称", IsEdit: true, IsList: true, Required: true, IsQuery: true, QueryWhere: consts.WhereModeLike, FormMode: consts.FormModeInput},
		{Name: "code", Dc: "编码", IsEdit: true, IsList: true, Required: true, IsQuery: true, QueryWhere: consts.WhereModeIn, FormMode: consts.FormModeInput},
		{Name: "data_scope", Dc: "数据范围", IsQuery: true, QueryWhere: consts.WhereModeGte},
		{Name: "valid_from", Dc: "生效时间", IsQuery: true, QueryWhere: consts.WhereModeBetween},
		{Name: "status", Dc: "状态", IsList: true, IsQuery: true, QueryWhere: consts.WhereModeEq, DictType: "sys_common_status"},
		{Name: "sort", Dc: "排序", IsEdit: true, IsList: true, IsSort: true, IsQuery: true, QueryWhere: consts.WhereModeBetween, FormMode: consts.FormModeInputNumber},
		{Name: "remark", Dc: "备注", IsEdit: true, IsQuery: true, QueryWhere: consts.WhereModeNeq, FormMode: consts.FormModeInputTextarea},
		{Name: "is_builtin", Dc: "内置", IsQuery: true, QueryWhere: consts.WhereModeEq},
	}
	if withFakeColumns {
		for index := range configured {
			if configured[index].Name == "sort" {
				configured[index].FormGridSpan = 2
				configured[index].Props = map[string]any{"min": 1, "max": 20, "placeholder": "指定排序值", "disabled": true}
			}
		}
		structure = append(structure,
			[]driver.Value{"birthday", "date", int64(0), "date", "", true, "生日", false, ""},
			[]driver.Value{"level", "integer", int64(0), "integer", "1", true, "等级", false, ""},
		)
		configured = append(configured,
			generator.GenColumn{Name: "birthday", Dc: "生日", IsQuery: true, QueryWhere: consts.WhereModeBetween},
			generator.GenColumn{Name: "level", Dc: "等级", IsQuery: true, QueryWhere: consts.WhereModeIn, DictType: "sys_common_status"},
		)
	}
	return renderSample(t, "admin_role", "gencheck", structure, configured)
}
