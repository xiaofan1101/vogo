package devtool

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/service/devtool/generator"
)

// 建表请求里的主键标志只标记业务主键，数据库函数把 tenant_id 放到主键第一位。
// 按同一张表模拟数据库目录，即使不把违规列选入表单，生成前也要拦下。
func TestCreateAndGenerateAgreeOnTableStructure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		valid  bool
		change func(*model.GenCreateTableInput)
	}{
		{"standard", true, func(in *model.GenCreateTableInput) {}},
		{"lowercase table", false, func(in *model.GenCreateTableInput) { in.TableName = "Demo_shop" }},
		{"leading underscore", false, func(in *model.GenCreateTableInput) { in.Columns[2].Name = "_draft" }},
		{"upper column", false, func(in *model.GenCreateTableInput) { in.Columns[2].Name = "Name" }},
		{"table length", false, func(in *model.GenCreateTableInput) { in.TableName = strings.Repeat("x", 47) }},
		{"missing audit", false, func(in *model.GenCreateTableInput) { in.Columns = in.Columns[:len(in.Columns)-1] }},
		{"wrong audit type", false, func(in *model.GenCreateTableInput) { in.Columns[6].SqlType = "text" }},
		{"invalid manual order type", false, func(in *model.GenCreateTableInput) {
			in.Columns = append(in.Columns, model.GenCreateTableColumn{Name: "sort", SqlType: "boolean"})
		}},
		{"small manual order", true, func(in *model.GenCreateTableInput) {
			in.Columns = append(in.Columns, model.GenCreateTableColumn{Name: "sort", SqlType: "smallint"})
		}},
		{"wrong tenant type", false, func(in *model.GenCreateTableInput) { in.Columns[1].SqlType = "text" }},
		{"no key", false, func(in *model.GenCreateTableInput) { in.Columns[0].IsPrimary = false }},
		{"different key", false, func(in *model.GenCreateTableInput) { in.Columns[0].Name = "other" }},
		{"wrong id type", false, func(in *model.GenCreateTableInput) { in.Columns[0].SqlType = "integer" }},
		{"id default", false, func(in *model.GenCreateTableInput) { in.Columns[0].DefaultValue = "1" }},
		{"serial", false, func(in *model.GenCreateTableInput) { in.Columns[0].SqlType = "bigserial" }},
		{"custom type", false, func(in *model.GenCreateTableInput) { in.Columns[3].SqlType = "uuid" }},
		{"unbounded numeric", false, func(in *model.GenCreateTableInput) { in.Columns[3].SqlType = "numeric" }},
		{"max precision", true, func(in *model.GenCreateTableInput) { in.Columns[3].SqlType = "numeric(1000,4)" }},
		{"excess precision", false, func(in *model.GenCreateTableInput) { in.Columns[3].SqlType = "numeric(1001,2)" }},
		{"bad scale", false, func(in *model.GenCreateTableInput) { in.Columns[3].SqlType = "numeric(5,6)" }},
		{"all types", true, func(in *model.GenCreateTableInput) {
			for i, kind := range []string{"bigint", "smallint", "integer", "boolean", "varchar", "varchar(128)", "text", "numeric(18,3)", "jsonb", "date", "timestamp", "timestamptz"} {
				in.Columns = append(in.Columns, model.GenCreateTableColumn{Name: "sample_" + string(rune('a'+i)), SqlType: kind, Nullable: true})
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := visualTableInput("admin_sample")
			tc.change(&in)
			_, _, createErr := normalizeGenCreateTableInput(in)
			var rows [][]driver.Value
			for _, c := range in.Columns {
				kind, length, _ := generator.ColumnType(c.SqlType)
				isKey := c.IsPrimary || c.Name == "tenant_id"
				constraint := ""
				if isKey {
					constraint = "PRIMARY KEY"
				}
				rows = append(rows, []driver.Value{c.Name, kind, int64(length), c.SqlType, c.DefaultValue, c.Nullable, c.Comment, isKey, constraint})
			}
			cfg := primaryKeyTestConfig()
			cfg.TableName = in.TableName
			for _, c := range in.Columns {
				if c.Name == "sort" {
					if err := cfg.MasterColumns.Set("2", generator.GenColumn{Name: "sort", Dc: "排序", FormMode: "InputNumber", IsEdit: true}); err != nil {
						t.Fatal(err)
					}
				}
			}
			_, generateErr := buildGenerationData(context.Background(), cfg, fakeTableReader(t, rows))
			if (createErr == nil) != tc.valid || (generateErr == nil) != tc.valid {
				t.Fatalf("valid=%v, create=%v, generate=%v", tc.valid, createErr, generateErr)
			}
		})
	}
}

func TestGenerationChecksFinalFieldNames(t *testing.T) {
	query := func(name string) generator.GenColumn {
		return generator.GenColumn{Name: name, FormMode: "Input", IsQuery: true}
	}
	listed := func(name string) generator.GenColumn {
		return generator.GenColumn{Name: name, FormMode: "Input", IsList: true}
	}
	price := generator.GenColumn{Name: "price", FormMode: "InputNumber", QueryWhere: "BETWEEN", IsQuery: true}
	type collision struct {
		name, first, second string
		columns             []generator.GenColumn
	}
	cases := []collision{
		{"query meta", "g.Meta", "meta", []generator.GenColumn{query("meta")}},
		{"edit meta", "g.Meta", "meta", []generator.GenColumn{{Name: "meta", FormMode: "Input", IsEdit: true}}},
		{"audit embed", "AuditInfo", "audit_info", []generator.GenColumn{listed("audit_info")}},
		{"creator", "CreatedByName", "created_by_name", []generator.GenColumn{listed("created_by_name")}},
		{"modifier", "UpdatedByName", "updated_by_name", []generator.GenColumn{listed("updated_by_name")}},
		{"range lower", "price", "price_from", []generator.GenColumn{price, query("price_from")}},
		{"range upper reversed", "price_to", "price", []generator.GenColumn{query("price_to"), price}},
		{"range vs IN", "price", "price_to", []generator.GenColumn{price, {Name: "price_to", FormMode: "Input", IsQuery: true, QueryWhere: "IN"}}},
		{"range vs created", "CreatedFrom", "created", []generator.GenColumn{{Name: "created", FormMode: "InputNumber", QueryWhere: "BETWEEN", IsQuery: true}}},
		{"attachment name", "avatar", "avatar_name", []generator.GenColumn{{Name: "avatar", FormMode: "UploadImage", IsList: true}, listed("avatar_name")}},
		{"attachment URL", "avatar", "avatar_url", []generator.GenColumn{{Name: "avatar", FormMode: "UploadImage", IsList: true}, listed("avatar_url")}},
		{"detail attachment URLs", "files", "files_urls", []generator.GenColumn{{Name: "files", FormMode: "UploadFiles", IsEdit: true}, {Name: "files_urls", FormMode: "Input", IsEdit: true}}},
		{"multi attachment URL", "files_url", "files", []generator.GenColumn{listed("files_url"), {Name: "files", FormMode: "UploadFiles", IsList: true}}},
	}
	for _, name := range []string{"page", "page_size", "sort_by", "sort_direction", "filters", "created_from", "created_to"} {
		cases = append(cases, collision{name, generator.SnakeToPascal(name), name, []generator.GenColumn{query(name)}})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			info := [][]driver.Value{
				{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
				{"tenant_id", "character varying", int64(32), "varchar(32)", "", false, "Tenant", true, "PRIMARY KEY"},
			}
			for _, col := range tc.columns {
				kind := "text"
				switch col.FormMode {
				case "InputNumber":
					kind = "integer"
				case "UploadImage":
					kind = "bigint"
				case "UploadFiles":
					kind = "jsonb"
				}
				info = append(info, []driver.Value{col.Name, kind, int64(0), kind, "", true, "", false, ""})
			}
			cfg := primaryKeyTestConfig()
			encoded, err := json.Marshal(tc.columns)
			if err != nil {
				t.Fatal(err)
			}
			cfg.MasterColumns = gjson.New(encoded)
			data, err := buildGenerationData(context.Background(), cfg, fakeTableReader(t, append(info, auditColumnRows()...)))
			msg, ok := inputerror.Message(err)
			if !ok || msg.Key != "devtool.identifier_conflict" || data.Table != "" {
				t.Fatalf("conflict should stop generation: %v", err)
			}
			a, _ := msg.Params["first"].(string)
			b, _ := msg.Params["second"].(string)
			if !strings.Contains(a, tc.first) || !strings.Contains(b, tc.second) {
				t.Fatalf("wrong sources: %s, %s", a, b)
			}
			// 不同结构体之间允许同名，列表/查询关闭后不再占用对应标识符。
			for i := range tc.columns {
				tc.columns[i].IsQuery = false
				tc.columns[i].IsList = tc.columns[i].Name == "meta"
				tc.columns[i].IsEdit = !tc.columns[i].IsList && !tc.columns[i].IsAttachment()
			}
			encoded, err = json.Marshal(tc.columns)
			if err != nil {
				t.Fatal(err)
			}
			cfg.MasterColumns = gjson.New(encoded)
			if _, err = buildGenerationData(context.Background(), cfg, fakeTableReader(t, append(info, auditColumnRows()...))); err != nil {
				t.Fatalf("collision in a disabled field: %v", err)
			}
		})
	}
}

// 直接用模板上下文构造独立的 TS 属性名。Go 和 TS 名称通常仅首字母大小写不同，
// 仅测物理列会被 Go 重名检查提前拦下，无法证明请求参数和列表项的检查也有效。
func TestGeneratedTSPropertiesAreCheckedIndependently(t *testing.T) {
	col := generator.GenColumn{Name: "external", GoName: "External", TsName: "id"}
	for name, data := range map[string]generator.TplData{
		"edit":         {EditColumns: []generator.GenColumn{col}},
		"item":         {ItemColumns: []generator.GenColumn{col}},
		"audit":        {ItemColumns: []generator.GenColumn{{Name: "author", GoName: "Author", TsName: "createdByName"}}},
		"searchForm":   {QueryFields: []generator.QueryField{{Col: col, GoName: col.GoName, Param: "page"}}},
		"search range": {QueryFields: []generator.QueryField{{Col: col, Range: true, FromGoName: "Since", FromParam: "createdFrom", ToGoName: "Until", ToParam: "until"}}},
	} {
		t.Run(name, func(t *testing.T) {
			msg, ok := inputerror.Message(validateGenIdentifiers(data))
			if !ok || msg.Key != "devtool.identifier_conflict" {
				t.Fatal("TS property collision accepted")
			}
		})
	}
}

func TestVisualTableRejectsUnusableStructure(t *testing.T) {
	for _, name := range []string{"deleted_at", "page", "filters", "meta", "comment"} {
		in := visualTableInput("gen_invalid")
		in.TableComment = "测试"
		switch name {
		case "deleted_at":
			in.Columns[len(in.Columns)-1].Nullable = false
		case "comment":
			in.TableComment = "Owner's test"
		default:
			in.Columns[2].Name = name
		}
		if _, _, err := normalizeGenCreateTableInput(in); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
