package devtool

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

const matrixTable = "gen_control_matrix"
const matrixOptions = `{"autoOps":[],"presetStep":{"formGridCols":3}}`

// 可视化建表、服务往返与前端 golden 共用这份配置。PidTreeSelect 使用独立的自引用树样例。
func controlMatrixColumns() []generator.GenColumn {
	var columns []generator.GenColumn
	add := func(name, typ, mode, label string) *generator.GenColumn {
		col := generator.GenColumn{Name: name, SqlType: typ, FormMode: mode, Dc: label, IsEdit: true, IsList: mode != "Json", FormGridSpan: 1}
		spec := generator.Controls[mode]
		if spec.Source == "dict" {
			col.DictType = "sys_common_status"
		}
		if len(spec.Queries) > 0 {
			col.IsQuery = true
			col.QueryWhere = spec.Queries[0]
		}
		columns = append(columns, col)
		return &columns[len(columns)-1]
	}
	id := add("id", "bigint", "InputNumber", "编号")
	id.IsEdit, id.IsQuery, id.IsPrimary = false, false, true
	name := add("name", "varchar(64)", "Input", "名称")
	name.Required, name.Unique, name.IsExport, name.FormGridSpan = true, true, true, 2
	name.Props = map[string]any{"placeholder": "请输入名称", "fixed": "left"}
	add("small_value", "smallint", "InputNumber", "小整数").Props = map[string]any{"min": -12, "max": 30}
	add("quantity", "integer", "InputNumber", "数量").FormRole = consts.FormRoleNum
	add("big_value", "bigint", "InputNumber", "大整数").IsExport = true
	price := add("price", "numeric(20,4)", "InputDecimal", "单价")
	price.IsExport, price.QueryWhere = true, "BETWEEN"
	add("memo", "text", "InputTextarea", "说明").Props = map[string]any{"rows": 6}
	add("body", "text", "InputEditor", "正文")
	add("icon", "varchar(80)", "Icon", "图标")
	add("color", "varchar(7)", "Color", "颜色")
	add("enabled", "boolean", "Switch", "启用")
	add("active", "integer", "Switch", "生效").Props = map[string]any{"checked-value": 1, "unchecked-value": 0}
	add("rating", "smallint", "Rate", "评分").Props = map[string]any{"count": 7}
	add("day", "date", "Date", "日期")
	add("started_at", "timestamp", "DateTime", "开始时间")
	add("zoned_at", "timestamptz", "DateTime", "时刻")
	add("state", "varchar(16)", "Select", "状态")
	add("choice", "integer", "Radio", "单选")
	add("states", "jsonb", "SelectMultiple", "多选")
	add("choices", "jsonb", "Checkbox", "多选框")
	add("user_id", "bigint", "Reference", "用户").RefTable = "admin_user"
	add("users", "jsonb", "ReferenceMultiple", "用户组").RefTable = "admin_user"
	add("dept_id", "bigint", "TreeSelect", "部门").RefTable = "admin_dept"
	add("area_id", "bigint", "Cascader", "路径").RefTable = "admin_dept"
	add("photo", "bigint", "UploadImage", "照片")
	add("photos", "jsonb", "UploadImages", "相册").Props = map[string]any{"accept": "image/*", "limit": 3}
	add("file_id", "bigint", "UploadFile", "文件")
	add("files", "jsonb", "UploadFiles", "附件")
	add("payload", "jsonb", "Json", "内容")
	add("phone", "varchar(32)", "Input", "手机").FormRole = "phone"
	add("email", "varchar(128)", "Input", "邮箱").FormRole = "email"
	add("ip", "varchar(64)", "Input", "地址").FormRole = "ip"
	add("identity_card", "varchar(32)", "Input", "证件").FormRole = "idCard"
	add("digits", "varchar(32)", "Input", "正整数").FormRole = "num"
	add("amount", "varchar(64)", "Input", "金额").FormRole = "amount"
	// 同一控件的不同列类型也进入编译、数据库往返和页面挂载。保留关键字列验证 SQL 引用。
	order := add("order", "text", "Input", "顺序说明")
	order.IsSort, order.QueryWhere = true, consts.WhereModeLikeAll
	add("keyword", "varchar(128)", "InputTextarea", "短备注")
	add("small_switch", "smallint", "Switch", "小整数开关").Props = map[string]any{"checked-value": 1, "unchecked-value": 0}
	add("version", "integer", "Rate", "版本评分").Props = map[string]any{"count": 5}
	add("small_state", "smallint", "Select", "小整数状态")
	add("int_state", "integer", "Select", "整数状态")
	add("text_choice", "varchar(16)", "Radio", "文本单选")
	add("small_choice", "smallint", "Radio", "小整数单选")
	return columns
}

func matrixData(t *testing.T, actual []parser.Column) generator.TplData {
	t.Helper()
	cols, err := prepareGenColumns(matrixTable, consts.GenTypeCrud, gjson.New(matrixOptions), controlMatrixColumns(), actual)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(cols)
	if err != nil {
		t.Fatal(err)
	}
	data, err := generator.BuildTplData(matrixTable, "gencheck", "控件示例", "shared", consts.GenTypeCrud, matrixOptions, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err := bindUniqueIndexes(&data, actual); err != nil {
		t.Fatal(err)
	}
	return data
}

func renderControlsSample(t *testing.T) []renderedGenerationArtifact {
	t.Helper()
	rows := [][]driver.Value{{"tenant_id", "varchar", int64(32), "varchar(32)", "", false, "租户", true, "PRIMARY KEY"}}
	for _, col := range controlMatrixColumns() {
		kind, n, _ := col.Storage()
		if kind != "varchar" {
			n = 0
		}
		rows = append(rows, []driver.Value{col.Name, kind, int64(n), col.SqlType, "", !col.Required && !col.IsPrimary, col.Dc, col.IsPrimary, ""})
	}
	db := sql.OpenDB(tableStructureConnector{columns: rows})
	defer db.Close()
	info, err := parser.ParseTableWithDB(db, "shared", matrixTable)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range info.Columns {
		if c.Name == "name" {
			info.Columns[i].UniqueIndexes = []string{"uk_gen_control_matrix_name"}
		}
	}
	artifacts, err := renderGenerationArtifacts(matrixData(t, info.Columns))
	if err != nil {
		t.Fatal(err)
	}
	return artifacts
}

// 直接使用一次性库在建表后由 gf gen dao 输出的 DAO 和 DO，仅通过 overlay 编译。
func withMatrixDAO(t *testing.T, artifacts []renderedGenerationArtifact) []renderedGenerationArtifact {
	t.Helper()
	for _, folder := range []string{"dao", "dao/internal", "model/do", "model/entity"} {
		path := filepath.Join("internal", folder, matrixTable+".go")
		raw, err := os.ReadFile(filepath.Join("testdata/controls", path))
		if err != nil {
			t.Fatal(err)
		}
		artifacts = append(artifacts, renderedGenerationArtifact{spec: generationArtifact{OutputPath: filepath.Join(generatorServerRoot(), path)}, content: raw})
	}
	return artifacts
}

func TestMatrixCoversEveryControlStoragePair(t *testing.T) {
	seen := map[string]bool{}
	for _, col := range append(controlMatrixColumns(), treeSampleData(t).TreePID()) {
		kind, _, _ := col.Storage()
		seen[col.FormMode+"/"+kind] = true
	}
	for mode, spec := range generator.Controls {
		for _, kind := range spec.Types {
			if !seen[mode+"/"+kind] {
				t.Errorf("missing generated round trip for %s on %s", mode, kind)
			}
		}
	}
}
