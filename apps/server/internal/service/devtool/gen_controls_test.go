package devtool

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

func TestControlInferenceRespectsStorage(t *testing.T) {
	for _, c := range []struct{ name, sql, goType, mode string }{
		{"logo", "character varying", "string", "Input"}, {"content", "jsonb", "*gjson.Json", "Json"},
		{"content", "text", "string", "InputEditor"}, {"status", "bigint", "int64", "InputNumber"},
		{"status", "smallint", "int", "Select"}, {"avatar_id", "bigint", "int64", "UploadImage"},
		{"dept_id", "bigint", "int64", "Reference"}, {"birthday", "date", "*gtime.Time", "Date"},
		{"amount", "numeric(18,2)", "string", "InputDecimal"}, {"starts", "timestamp with time zone", "*gtime.Time", "DateTime"},
	} {
		col := parser.Column{Name: c.name, Type: c.sql, SqlType: c.sql, GoType: c.goType}
		got := InferColumns("demo_product", []parser.Column{col}, consts.GenTypeCrud)[0]
		if got["formMode"] != c.mode {
			t.Errorf("%s %s: got %v, want %s", c.name, c.sql, got["formMode"], c.mode)
		}
	}
}

func TestGenerationRejectsInvalidControlConfiguration(t *testing.T) {
	for _, tc := range []struct{ sql, settings string }{
		{"varchar(64)", `"formMode":"UploadImage"`},
		{"varchar(6)", `"formMode":"Color"`},
		{"text", `"formMode":"Input","props":{"rows":2}`},
		{"text", `"formMode":"Input","formRole":"password"`},
		{"integer", `"formMode":"InputNumber","formRole":"phone"`},
		{"numeric(10,2)", `"formMode":"InputDecimal","formRole":"num"`},
		{"text", `"formMode":"InputEditor","formRole":"email"`},
		{"integer", `"formMode":"Select"`},
		{"integer", `"formMode":"Switch","props":{"checked-value":1}`},
		{"smallint", `"formMode":"Switch","props":{"checked-value":0,"unchecked-value":0}`},
		{"jsonb", `"formMode":"UploadImages","props":{"limit":21}`},
		{"jsonb", `"formMode":"Json","isList":true`},
		{"jsonb", `"formMode":"ReferenceMultiple"`},
		{"bigint", `"formMode":"Reference"`},
		{"bigint", `"formMode":"InputNumber","refTable":"admin_dept"`},
		{"bigint", `"formMode":"TreeSelect","refTable":"admin_user"`},
		{"timestamp", `"formMode":"TimeRange"`},
	} {
		cfg := primaryKeyTestConfig()
		cfg.MasterColumns = gjson.New(`[{"name":"target","isEdit":true,` + tc.settings + `}]`)
		rows := append([][]driver.Value{
			{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
			{"tenant_id", "character varying", int64(32), "varchar(32)", "", false, "Tenant", true, "PRIMARY KEY"},
			{"target", tc.sql, int64(0), tc.sql, "", false, "Target", false, ""},
		}, auditColumnRows()...)
		_, err := buildGenerationData(context.Background(), cfg, fakeTableReader(t, rows))
		if m, ok := inputerror.Message(err); !ok || m.Params["name"] != "target" {
			t.Errorf("expected column-specific rejection for %s %s, got %v", tc.sql, tc.settings, err)
		}
	}
}

// VOGO_UPDATE_GOLDEN=1 go test ./internal/service/devtool -run TestControlCatalogGoldenIsCurrent
// 前端对照这份实际推断结果，覆盖每种物理类型、控件及其候选范围，避免两端各自维护预期。
func TestControlCatalogGoldenIsCurrent(t *testing.T) {
	var samples []map[string]any
	for _, tc := range []struct{ name, sql, goType, tsType string }{
		{"id", "bigint", "int64", "string"}, {"name", "varchar(32)", "string", "string"},
		{"color", "varchar(6)", "string", "string"}, {"color", "varchar(7)", "string", "string"},
		{"icon", "character varying", "string", "string"}, {"avatar", "varchar(120)", "string", "string"},
		{"body", "text", "string", "string"}, {"remark", "varchar(512)", "string", "string"},
		{"status", "smallint", "int", "number"}, {"sort", "integer", "int", "number"},
		{"status", "bigint", "int64", "string"}, {"price", "numeric(18,2)", "string", "string"},
		{"enabled", "boolean", "bool", "boolean"}, {"day", "date", "*gtime.Time", "string"},
		{"starts", "timestamp without time zone", "*gtime.Time", "string"}, {"created_at", "timestamp with time zone", "*gtime.Time", "string"},
		{"dept_id", "bigint", "int64", "string"}, {"avatar_id", "bigint", "int64", "string"},
		{"file", "bigint", "int64", "string"}, {"files", "jsonb", "*gjson.Json", "unknown"},
		{"images", "jsonb", "*gjson.Json", "unknown"}, {"config", "jsonb", "*gjson.Json", "unknown"},
		{"parent_id", "bigint", "int64", "string"}, {"pid", "bigint", "int64", "string"},
	} {
		genType := consts.GenTypeCrud
		if tc.name == "pid" {
			genType = consts.GenTypeTree
		}
		col := parser.Column{Name: tc.name, Type: tc.sql, SqlType: tc.sql, GoType: tc.goType, TsType: tc.tsType, IsPrimary: tc.name == "id"}
		inferred := InferColumns("demo_product", []parser.Column{col}, genType)[0]
		typed := generator.GenColumn{Name: tc.name, SqlType: tc.sql, GoType: tc.goType, TsType: tc.tsType}
		modes := map[string]any{}
		for name := range generator.Controls {
			if consts.FormModeMap[name] == "" {
				t.Fatalf("missing control label: %s", name)
			}
			if !typed.AllowsControl(name, genType) {
				continue
			}
			variant := typed
			variant.FormMode = name
			variant.SetControlTypes()
			modes[name] = map[string]any{"go": variant.GoType, "ts": variant.TsType, "props": variant.DefaultProps()}
		}
		if modes[inferred["formMode"].(string)] == nil {
			t.Fatalf("invalid inference %v", inferred)
		}
		samples = append(samples, map[string]any{
			"name": tc.name, "sqlType": tc.sql, "genType": genType, "refTable": genColumnReference("demo_product", col, genReferenceParents()),
			"mode": inferred["formMode"], "modes": modes, "query": inferred["queryWhere"], "dict": inferred["dictType"],
		})
	}
	path := filepath.Join(generatedListGoldenDir(), "..", "control-catalog.json")
	expected, err := json.MarshalIndent(map[string]any{"controls": generator.Controls, "samples": samples}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("VOGO_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, append(expected, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
		return
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if json.Unmarshal(content, &got) != nil || json.Unmarshal(expected, &want) != nil || !reflect.DeepEqual(want, got) {
		t.Fatal("stale control catalog: rerun with VOGO_UPDATE_GOLDEN=1")
	}
}

// 逐个物理类型走保存时的重算、序列化、回读和再次校验。控件决定 JSONB 的业务类型，客户端自报的 Go/TS 类型无效。
func TestCatalogControlsSaveAndReload(t *testing.T) {
	for mode, spec := range generator.Controls {
		for _, kind := range spec.Types {
			t.Run(mode+"/"+kind, func(t *testing.T) {
				genType := consts.GenTypeCrud
				opts := gjson.New(primaryKeyTestOptions)
				col := generator.GenColumn{Name: "sample", FormMode: mode, IsEdit: true, GoType: "untrusted", TsType: "untrusted"}
				switch spec.Source {
				case "dict":
					col.DictType = "sys_common_status"
				case "reference", "tree":
					col.RefTable = "admin_dept"
				case "parent":
					col.Name = "pid"
					genType = consts.GenTypeTree
				}
				sqlType := kind
				if kind == "varchar" {
					sqlType = "varchar(64)"
				}
				if kind == "numeric" {
					sqlType = "numeric(20,4)"
				}
				if mode == "Switch" && kind != "boolean" {
					col.Props = map[string]any{"checked-value": float64(1), "unchecked-value": float64(0)}
				}
				if mode == "InputNumber" && kind == "bigint" {
					col.Props = map[string]any{"min": "9007199254740993", "max": "9223372036854775807"}
				}
				if mode == "InputDecimal" {
					col.Props = map[string]any{"min": "-0.0010", "max": "9007199254740993.1234"}
				}
				if len(spec.Queries) > 0 {
					col.IsQuery = true
					col.QueryWhere = spec.Queries[0]
				}
				info, err := fakeTableReader(t, [][]driver.Value{
					{col.Name, kind, int64(0), sqlType, "", true, "Sample", false, ""},
					{"title", "text", int64(0), "text", "", true, "Title", false, ""},
				})(context.Background(), "shared", "demo_product")
				if err != nil {
					t.Fatal(err)
				}
				columns := []generator.GenColumn{col, {Name: "title", FormMode: "Input", SqlType: "text"}}
				if err = initializeGenLayout(genType, opts, columns); err != nil {
					t.Fatal(err)
				}
				first, err := prepareGenColumns("demo_product", genType, opts, columns, info.Columns)
				if err != nil {
					t.Fatal(err)
				}
				if first[0].GoType == "untrusted" || first[0].TsType == "untrusted" || first[0].FormMode != mode {
					t.Fatalf("invalid column: %+v", first[0])
				}
				if mode == "InputDecimal" && (first[0].GoType != "string" || first[0].TsType != "string" || first[0].Props["precision"] != 4) {
					t.Errorf("decimal lost precision: %+v", first[0])
				}
				if spec.Source == "attachment" && first[0].RefTable != "sys_attachment" {
					t.Error("attachment without a target")
				}
				if kind == "jsonb" && mode != "Json" && (first[0].GoType != "[]string" || first[0].TsType != "string[]") {
					t.Errorf("array type lost: %+v", first[0])
				}
				if mode == "Json" && (first[0].GoType != "*gjson.Json" || first[0].TsType != "unknown") {
					t.Errorf("JSON type lost: %+v", first[0])
				}
				encoded, err := json.Marshal(first)
				if err != nil {
					t.Fatal(err)
				}
				restored, err := parseGenColumns(string(encoded))
				if err != nil {
					t.Fatal(err)
				}
				second, err := prepareGenColumns("demo_product", genType, opts, restored, info.Columns)
				if err != nil {
					t.Fatal(err)
				}
				again, err := json.Marshal(second)
				if err != nil || string(again) != string(encoded) {
					t.Fatalf("settings changed after save: %s -> %s (%v)", encoded, again, err)
				}
				if second[0].IsQuery {
					if err = validateGenQueryModes(generator.TplData{QueryColumns: []generator.GenColumn{second[0]}}); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

func TestSyncControlsAcrossStorageChanges(t *testing.T) {
	existing := []map[string]any{
		{"name": "enabled", "sqlType": "boolean", "formMode": "Switch", "props": map[string]any{"checked-value": true, "unchecked-value": false, "fixed": "right"}},
		{"name": "active", "sqlType": "integer", "formMode": "Switch", "props": map[string]any{"checked-value": 2, "unchecked-value": 0, "disabled": true}},
		{"name": "status", "sqlType": "text", "formMode": "InputTextarea", "props": map[string]any{"rows": 8}},
		{"name": "rank", "sqlType": "integer", "formMode": "InputNumber", "props": map[string]any{"min": 2, "max": 12}},
	}
	columns := []parser.Column{
		{Name: "enabled", SqlType: "integer", GoType: "int"},
		{Name: "active", SqlType: "boolean", GoType: "bool"},
		{Name: "status", SqlType: "smallint", GoType: "int"},
		{Name: "rank", SqlType: "bigint", GoType: "int64"},
	}
	got := SyncColumns("demo_product", existing, columns, consts.GenTypeCrud)
	if !reflect.DeepEqual(got[0]["props"], map[string]any{"fixed": "right"}) ||
		!reflect.DeepEqual(got[1]["props"], map[string]any{"checked-value": true, "unchecked-value": false, "disabled": true}) ||
		got[2]["formMode"] != "Select" || got[2]["dictType"] != "sys_common_status" ||
		!reflect.DeepEqual(got[3]["props"], map[string]any{"min": "2", "max": "12"}) {
		t.Fatalf("synced controls: %+v", got)
	}
}

func TestSwitchValuesPreserveIntegerRange(t *testing.T) {
	var columns []generator.GenColumn
	if err := json.Unmarshal([]byte(`[{"name":"status","formMode":"Switch","sqlType":"integer","goType":"int","props":{"checked-value":2147483647,"unchecked-value":0}}]`), &columns); err != nil {
		t.Fatal(err)
	}
	col := columns[0]
	if col.InvalidProp() != "" || col.SwitchValue(true) != 2147483647 || col.SwitchValue(false) != 0 {
		t.Fatal("switch configuration lost its boundary values")
	}
}

func TestGenerationRequiresSourceForNonNullBusinessColumns(t *testing.T) {
	actual := []parser.Column{{Name: "id", Type: "bigint", SqlType: "bigint", IsPrimary: true, GoType: "int64"}, {Name: "status", Type: "integer", SqlType: "integer", GoType: "int"}}
	configured := []generator.GenColumn{{Name: "id"}, {Name: "status", FormMode: consts.FormModeSelect, DictType: "sys_common_status"}}
	prepare := func(columns []generator.GenColumn) error {
		_, err := prepareGenColumns("demo_status", consts.GenTypeCrud, gjson.New(matrixOptions), columns, actual)
		return err
	}
	for _, cols := range [][]generator.GenColumn{configured, configured[:1]} {
		if prepare(cols) == nil {
			t.Fatal("accepted an insert without required status")
		}
	}
	configured[1].IsEdit = true
	if err := prepare(configured); err != nil {
		t.Fatal(err)
	}
	actual[1].Default = "1"
	if err := prepare(configured[:1]); err != nil {
		t.Fatal(err)
	}
}
