package devtool

import (
	"context"
	"database/sql/driver"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/service/devtool/parser"
)

// 查询方式要适用于列的类型：文字不能用区间和大小比较，时间只能用区间，JSON 不能查询。不适用的组合在预览和执行生成都经过的
// buildGenerationData 里拒绝（保存配置时也按真实表结构检查），报错带列名、所选方式和这一列支持的方式；不生成
// 查询不起作用或编译不过的代码。
func TestGenerationRejectsQueryModesTheColumnTypeCannotUse(t *testing.T) {
	structure := append([][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"},
		{"name", "character varying", int64(64), "varchar(64)", "", false, "名称", false, ""},
		{"valid_from", "timestamp with time zone", int64(0), "timestamptz", "", true, "生效时间", false, ""},
		{"extra", "jsonb", int64(0), "jsonb", "", true, "扩展", false, ""},
	}, auditColumnRows()...)
	for _, tc := range []struct {
		name, columns, wantKey string
		wantParams             map[string]any
	}{
		{"text range", `{"name":"name","dc":"名称","formMode":"Input","isQuery":true,"queryWhere":"BETWEEN"}`, "devtool.query_mode_unsupported",
			map[string]any{"name": "name", "mode": "BETWEEN", "modes": "=, !=, IN, NOT IN, LIKE, LIKE %...%"}},
		{"time comparison", `{"name":"valid_from","dc":"生效时间","formMode":"DateTime","isQuery":true,"queryWhere":">="}`, "devtool.query_mode_unsupported",
			map[string]any{"name": "valid_from", "mode": ">=", "modes": "BETWEEN"}},
		{"time without a mode", `{"name":"valid_from","dc":"生效时间","formMode":"DateTime","isQuery":true}`, "devtool.query_mode_unsupported",
			map[string]any{"name": "valid_from", "mode": "="}},
		{"json", `{"name":"extra","dc":"扩展","formMode":"Json","isQuery":true,"queryWhere":"="}`, "devtool.query_column_unsupported",
			map[string]any{"name": "extra"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := primaryKeyTestConfig()
			cfg.MasterColumns = gjson.New(`[{"name":"id","dc":"ID","isList":true,"isPrimary":true},` + tc.columns + `]`)
			data, err := buildGenerationData(context.Background(), cfg, fakeTableReader(t, structure))
			message, ok := inputerror.Message(err)
			if !ok || message.Key != tc.wantKey {
				t.Fatalf("generation must be rejected with %s, got %v", tc.wantKey, err)
			}
			for key, want := range tc.wantParams {
				if message.Params[key] != want {
					t.Errorf("param %s = %v, want %v", key, message.Params[key], want)
				}
			}
			if data.Table != "" {
				t.Errorf("a rejected configuration must not produce template data, got %+v", data)
			}
		})
	}
}

func TestSyncColumnsKeepsOrderAndOnlyReplacesUnsupportedQueries(t *testing.T) {
	existing := []map[string]any{
		{"name": "removed"},
		{"name": "amount", "isQuery": true, "queryWhere": consts.WhereModeLikeAll},
		{"name": "metadata", "isQuery": true, "queryWhere": consts.WhereModeEq},
		{"name": "name", "isQuery": false, "queryWhere": consts.WhereModeIn},
	}
	columns := []parser.Column{
		{Name: "id", GoType: "int64", IsPrimary: true},
		{Name: "name", GoType: "string"},
		{Name: "amount", GoType: "int"},
		{Name: "metadata", GoType: "*gjson.Json"},
		{Name: "created_at", GoType: "*gtime.Time"},
	}
	synced := SyncColumns("demo_order", existing, columns, consts.GenTypeCrud)
	if len(synced) != len(columns) {
		t.Fatalf("unexpected columns: %v", synced)
	}
	for i, name := range []string{"amount", "metadata", "name", "id", "created_at"} {
		if synced[i]["name"] != name || synced[i]["id"] != i+1 {
			t.Fatalf("unexpected column %d: %v", i, synced[i])
		}
	}
	if synced[0]["queryWhere"] != consts.WhereModeEq || synced[0]["isQuery"] != true ||
		synced[1]["queryWhere"] != "" || synced[1]["isQuery"] != false ||
		synced[2]["queryWhere"] != consts.WhereModeIn || synced[2]["isQuery"] != false {
		t.Fatalf("unexpected query settings: %v", synced[:3])
	}
}

// 自动推断字段配置时按列名选的查询方式不适用于列的类型就换成这类列的默认方式（数字等于、时间区间、文字包含），
// JSON 列不勾选查询：新建配置不改任何字段就能通过上面的检查。
func TestInferredQueryModesFitTheColumnType(t *testing.T) {
	columns := InferColumns("demo_order", []parser.Column{
		{Name: "sort", GoType: "int", Type: "integer"},
		{Name: "amount", GoType: "float64", Type: "numeric"},
		{Name: "enabled", GoType: "bool", Type: "boolean"},
		{Name: "content", GoType: "*gjson.Json", Type: "jsonb"},
		{Name: "title", GoType: "string", Type: "character varying"},
		{Name: "birthday", GoType: "*gtime.Time", Type: "date"},
	}, consts.GenTypeCrud)
	want := map[string][2]any{
		"sort":     {true, consts.WhereModeEq},
		"amount":   {true, consts.WhereModeEq},
		"enabled":  {true, consts.WhereModeEq},
		"content":  {false, ""},
		"title":    {true, consts.WhereModeLikeAll},
		"birthday": {true, consts.WhereModeBetween},
	}
	for _, column := range columns {
		name := column["name"].(string)
		if got := [2]any{column["isQuery"], column["queryWhere"]}; got != want[name] {
			t.Errorf("%s: isQuery, queryWhere = %v, want %v", name, got, want[name])
		}
	}
}

func TestSyncKeepsImplicitEqualityOnText(t *testing.T) {
	for _, old := range []map[string]any{{"name": "code", "isQuery": true}, {"name": "code", "isQuery": true, "queryWhere": ""}} {
		got := SyncColumns("shop_order", []map[string]any{old}, []parser.Column{{Name: "code", GoType: "string"}}, consts.GenTypeCrud)
		if got[0]["queryWhere"] != consts.WhereModeEq || got[0]["isQuery"] != true {
			t.Errorf("sync changed exact text query: %v", got)
		}
	}
}
