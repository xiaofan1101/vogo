package devtool

import (
	"database/sql/driver"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

// renderReferenceSampleSpecs 生成借用 admin_user 表（有 dao）的示例模块：avatar_attachment_id、dept_id 沿用手写模块的登记
// （sys_attachment、admin_dept），password_change_request_id 在手写模块里是改密要求编号、没有登记引用，这里在生成配置里
// 把它指向 admin_notice，演示只由生成的模块登记的引用；remark 是不引用别的表的普通列。表约束要求开启本地登录时必须有密码，
// 样例带上 local_login_enabled，连库测试新建时关掉本地登录。
func renderReferenceSampleSpecs(t *testing.T) []renderedGenerationArtifact {
	t.Helper()
	return renderSample(t, "admin_user", "gencheck", [][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"},
		{"avatar_attachment_id", "bigint", int64(0), "bigint", "", false, "头像", false, ""},
		{"dept_id", "bigint", int64(0), "bigint", "0", false, "部门", false, ""},
		{"username", "character varying", int64(64), "varchar(64)", "", false, "用户名", false, ""},
		{"local_login_enabled", "boolean", int64(0), "boolean", "true", false, "本地登录", false, ""},
		{"password_change_request_id", "bigint", int64(0), "bigint", "", false, "通知", false, ""},
		{"remark", "text", int64(0), "text", "", false, "备注", false, ""},
	}, []generator.GenColumn{
		{Name: "id", Dc: "ID", IsList: true, IsPrimary: true},
		{Name: "avatar_attachment_id", Dc: "头像", IsEdit: true, IsList: true, Required: true, FormMode: consts.FormModeReference, RefTable: "sys_attachment"},
		{Name: "dept_id", Dc: "部门", IsEdit: true, IsList: true, Required: true, FormMode: consts.FormModeReference, RefTable: "admin_dept"},
		{Name: "username", Dc: "用户名", IsEdit: true, IsList: true, Required: true, FormMode: consts.FormModeInput},
		{Name: "local_login_enabled", Dc: "本地登录", IsEdit: true, FormMode: consts.FormModeSwitch},
		{Name: "password_change_request_id", Dc: "通知", IsEdit: true, IsList: true, FormMode: consts.FormModeReference, RefTable: "admin_notice"},
		{Name: "remark", Dc: "备注", IsEdit: true, FormMode: consts.FormModeInputTextarea},
	})
}

func genParamErrorKey(err error) string {
	message, ok := inputerror.Message(err)
	if !ok {
		return ""
	}
	return message.Key
}

// 引用候选列是名字以 _id 结尾或叫 pid 的 bigint 列；主键、租户、删除批次号和审计人列不是引用。
func TestReferenceCandidatesAreBigintIdColumns(t *testing.T) {
	for _, test := range []struct {
		col  generator.GenColumn
		want bool
	}{
		{generator.GenColumn{Name: "dept_id", GoType: "int64"}, true},
		{generator.GenColumn{Name: "pid", GoType: "int64"}, true},
		{generator.GenColumn{Name: "dept_id", GoType: "int"}, false},
		{generator.GenColumn{Name: "open_id", GoType: "string"}, false},
		{generator.GenColumn{Name: "id", GoType: "int64"}, false},
		{generator.GenColumn{Name: "tenant_id", GoType: "int64"}, false},
		{generator.GenColumn{Name: "delete_batch_id", GoType: "int64"}, false},
		{generator.GenColumn{Name: "created_by", GoType: "int64"}, false},
		{generator.GenColumn{Name: "valid", GoType: "int64"}, false},
	} {
		if got := generator.IsReferenceCandidate(test.col); got != test.want {
			t.Errorf("%s %s candidate = %v, want %v", test.col.Name, test.col.GoType, got, test.want)
		}
	}
}

// 推断依次看：已有登记、父级、同名表和同前缀的表、别的表的同名列登记；父表只能是支持回收站的租户业务表或本表，
// 有歧义时不猜。
func TestReferenceInferenceFollowsRegistrationsAndNaming(t *testing.T) {
	parents := genReferenceParents()
	for _, test := range []struct{ table, column, want string }{
		{"cms_article", "category_id", "cms_category"},            // 手写模块已登记的列
		{"demo_order", "pid", "demo_order"},                       // 父级
		{"demo_order", "parent_id", "demo_order"},                 // 父级
		{"demo_order", "demo_order_id", "demo_order"},             // 同名表（本表）
		{"demo_order", "admin_post_id", "admin_post"},             // 同名表
		{"tenant_member_demo", "level_id", "tenant_member_level"}, // 同前缀的表
		{"cms_demo", "category_id", "cms_category"},               // 同前缀的表
		{"demo_order", "dept_id", "admin_dept"},                   // 别的表的同名列都指向部门
		{"demo_order", "user_id", "admin_user"},                   // 别的表的同名列都指向用户
		{"demo_order", "menu_id", ""},                             // admin_menu、tenant_member_menu 两种登记，不猜
		{"demo_item", "order_id", ""},                             // 只登记过平台表 tenant_order，不能引用
		{"demo_order", "sys_log_id", ""},                          // 日志表按保留期清理，不能引用
		{"demo_order", "vendor_id", ""},                           // 没有线索
	} {
		if got := inferGenReference(test.table, test.column, parents); got != test.want {
			t.Errorf("%s.%s infers %q, want %q", test.table, test.column, got, test.want)
		}
	}
}

// 保存配置和生成前确定引用列：没指定的按推断补上，推断不出的一次全部报出（含表里有、字段配置里没有的候选列）；
// 「不是引用」和本表可以选；父表不在允许范围、与已有登记不同的拒绝。不改传入的字段列表。
func TestResolveReferencesRejectsUnresolvedAndDisallowedParents(t *testing.T) {
	columns := []generator.GenColumn{
		{Name: "id", GoType: "int64"},
		{Name: "dept_id", GoType: "int64"},
		{Name: "vendor_id", GoType: "int64"},
		{Name: "pid", GoType: "int64", RefTable: generator.RefTableNone},
		{Name: "title", GoType: "string", RefTable: "admin_user"},
		{Name: "store_id", GoType: "int64"},
	}
	_, err := resolveGenReferences("demo_order", columns, nil)
	if message, ok := inputerror.Message(err); !ok || message.Key != "devtool.reference_unresolved" || message.Params["columns"] != "vendor_id, store_id" {
		t.Fatalf("unresolved columns must be reported together, got %v", err)
	}
	if columns[1].RefTable != "" {
		t.Fatal("resolving must not change the caller's columns")
	}

	columns[2].RefTable, columns[5].RefTable = "demo_order", generator.RefTableNone
	resolved, err := resolveGenReferences("demo_order", columns, []parser.Column{{Name: "dept_id", GoType: "int64"}})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, col := range resolved {
		got[col.Name] = col.RefTable
	}
	want := map[string]string{"id": "", "dept_id": "admin_dept", "vendor_id": "demo_order", "pid": "-", "title": "admin_user", "store_id": "-"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("resolved references = %v, want %v", got, want)
	}
	if _, err := resolveGenReferences("demo_order", resolved, []parser.Column{{Name: "warehouse_id", GoType: "int64"}}); genParamErrorKey(err) != "devtool.reference_unresolved" {
		t.Errorf("a reference column missing from the field settings must be reported, got %v", err)
	}

	for _, test := range []struct {
		table, column, refTable, key string
	}{
		{"demo_order", "log_id", "sys_log", "devtool.reference_table_invalid"},
		{"demo_order", "order_id", "tenant_order", "devtool.reference_table_invalid"},
		{"demo_order", "app_id", "demo_missing_table", "devtool.reference_table_invalid"},
		{"cms_article", "category_id", "admin_post", "devtool.reference_conflict"},
		{"cms_article", "category_id", generator.RefTableNone, "devtool.reference_conflict"},
	} {
		_, err := resolveGenReferences(test.table, []generator.GenColumn{{Name: test.column, GoType: "int64", RefTable: test.refTable}}, nil)
		if key := genParamErrorKey(err); key != test.key {
			t.Errorf("%s.%s -> %s got %v, want %s", test.table, test.column, test.refTable, err, test.key)
		}
	}
	if _, err := resolveGenReferences("cms_article", []generator.GenColumn{{Name: "category_id", GoType: "int64", RefTable: "cms_category"}}, nil); err != nil {
		t.Errorf("the registered parent must be accepted: %v", err)
	}
}

// 编辑器用 id 作为行键，保存时写回推断出的引用不能丢失列配置。
func TestReferenceTablesAreWrittenBackWithoutLosingSettings(t *testing.T) {
	raw := `[{"id":7,"name":"dept_id","goType":"int64","index":"UNI","width":150},{"id":2,"name":"title","goType":"string","isSort":true}]`
	cols, err := parseGenColumns(raw)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveGenReferences("demo_order", cols, nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(resolved)
	if err != nil {
		t.Fatal(err)
	}
	var items []map[string]any
	if err = json.Unmarshal(encoded, &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0]["id"] != float64(7) || items[0]["refTable"] != "admin_dept" || items[0]["width"] != float64(150) || items[0]["index"] != "UNI" || items[1]["isSort"] != true {
		t.Fatalf("written back settings = %v", items)
	}
}

// 导入表时推断「引用的表」；同步字段时保留已指定的，补上没指定的，不再是引用候选列的清空。
func TestInferAndSyncColumnsFillReferenceTables(t *testing.T) {
	columns := []parser.Column{
		{Name: "id", GoType: "int64", Type: "bigint", IsPrimary: true},
		{Name: "dept_id", GoType: "int64", Type: "bigint"},
		{Name: "vendor_id", GoType: "int64", Type: "bigint"},
		{Name: "title", GoType: "string", Type: "character varying"},
	}
	refTables := func(items []map[string]interface{}) map[string]any {
		result := map[string]any{}
		for _, item := range items {
			result[item["name"].(string)] = item["refTable"]
		}
		return result
	}
	inferred := InferColumns("demo_order", columns, consts.GenTypeCrud)
	if got, want := refTables(inferred), map[string]any{"id": "", "dept_id": "admin_dept", "vendor_id": "", "title": ""}; !reflect.DeepEqual(got, want) {
		t.Fatalf("inferred references = %v, want %v", got, want)
	}

	existing := []map[string]interface{}{
		{"name": "dept_id", "refTable": generator.RefTableNone},
		{"name": "vendor_id"},
		{"name": "title", "refTable": "admin_user"},
	}
	columns = append(columns[1:], parser.Column{Name: "pid", GoType: "int64", Type: "bigint"})
	synced := SyncColumns("demo_order", existing, columns, consts.GenTypeCrud)
	if got, want := refTables(synced), map[string]any{"dept_id": "-", "vendor_id": "", "title": "", "pid": "demo_order"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("synced references = %v, want %v", got, want)
	}
}

// 生成的 service 在 init 里按「引用的表」登记引用（不登记「不是引用」和普通列）和这张表在删除被拦的提示里的名称，保存前锁住
// 编辑表单里引用列的父记录，父记录不在时的提示按字段登记进模块的翻译表；没有引用列的模块不调用这几个入口。
func TestGeneratedServiceRegistersAndChecksReferences(t *testing.T) {
	contents := map[string]string{}
	for _, artifact := range renderReferenceSampleSpecs(t) {
		contents[artifact.spec.Name] = string(artifact.content)
	}
	service := contents["service.go"]
	for _, want := range []string{
		`relations.RegisterGeneratedReference("admin_user", "avatar_attachment_id", "sys_attachment")`,
		`relations.RegisterGeneratedReference("admin_user", "dept_id", "admin_dept")`,
		`relations.RegisterGeneratedReference("admin_user", "password_change_request_id", "admin_notice")`,
		`relations.ReferenceValue{Column: "password_change_request_id", Value: input.PasswordChangeRequestId, MissingKey: "gencheck.generated.admin_user.password_change_request_id_reference_missing"}`,
		`relations.RegisterGeneratedTableName("admin_user", "gencheck.generated.admin_user.table_name")`,
	} {
		if !strings.Contains(service, want) {
			t.Errorf("the generated service must contain %s:\n%s", want, service)
		}
	}
	if strings.Contains(service, `RegisterGeneratedReference("admin_user", "remark"`) {
		t.Error("a plain column must not be registered as a reference")
	}
	if strings.Index(service, "LockReferenceParentsTx") > strings.Index(service, "return persist(") {
		t.Error("the parents must be locked before the record is written")
	}
	var zh map[string]string
	if err := json.Unmarshal([]byte(contents["server/"+string(i18n.ZhCN)+"/gencheck.json"]), &zh); err != nil {
		t.Fatal(err)
	}
	if got := zh["gencheck.generated.admin_user.password_change_request_id_reference_missing"]; got != "通知：引用的记录不存在或已删除，请重新选择" {
		t.Errorf("reference message = %q", got)
	}

	for _, artifact := range renderSampleSpecs(t, []driver.Value{"status", "integer", int64(0), "integer", "1", false, "状态", false, ""}) {
		if artifact.spec.Name == "service.go" && (strings.Contains(string(artifact.content), "RegisterGeneratedReference") || strings.Contains(string(artifact.content), "LockReferenceParentsTx") || strings.Contains(string(artifact.content), "RegisterGeneratedTableName")) {
			t.Errorf("a module without reference columns must not register or check references:\n%s", artifact.content)
		}
	}
}
