package devtool

import (
	"context"
	"encoding/json"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

// 代码生成把模块名、表名拼进输出路径和源码，把表注释原样拼进 Go 源码（text/template 不转义），字段说明、表注释写进
// 后端翻译表和前端语言包，菜单名写进菜单，所以这些值在保存和生成时都要校验：名字只允许小写字母、数字（表名另允许
// 下划线），显示文字拒绝能打破字符串、结构体标签或插值的字符；字段的标识符和类型按真实表结构重算，不采用客户端提交的值。
var (
	genModulePattern     = regexp.MustCompile(`^[a-z][a-z0-9]{0,31}$`)
	genColumnPattern     = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	genMenuIconPattern   = regexp.MustCompile(`^[A-Za-z0-9:_-]{0,64}$`)
	genColumnAlignValues = map[string]bool{"": true, "left": true, "center": true, "right": true}
)

// genDisplayTextForbidden 是显示文字里不允许的字符：引号与反引号会结束 Go/JS 字符串和结构体标签，反斜杠会转义，
// 尖括号、花括号和 $ 会进入 HTML、Vue 插值或模板字符串。
const genDisplayTextForbidden = "`'\"\\<>{}$"

// generatedFileMarker 写在每个生成文件的开头；强制覆盖只能覆盖带这个标记的文件。
const (
	generatedFileMarker     = "vogo:generated"
	generatedFileMarkerGo   = "// " + generatedFileMarker
	generatedFileMarkerScan = 512
)

func validateGenNames(moduleName, tableName string) error {
	if !genModulePattern.MatchString(moduleName) || token.Lookup(moduleName).IsKeyword() || moduleName == "main" {
		return newGenParamError("devtool.module_name_invalid")
	}
	sub := strings.TrimPrefix(tableName, moduleName+"_")
	if !genColumnPattern.MatchString(sub) || token.Lookup(sub).IsKeyword() || sub == "main" || strings.HasSuffix(sub, "_test") {
		return newGenParamError("devtool.table_name_rule")
	}
	return validateGenTableName(tableName)
}

func validateGenTableName(tableName string) error {
	if !genColumnPattern.MatchString(tableName) || len(tableName) > maxGenTenantTableNameLength {
		return newGenParamError("devtool.table_name_rule")
	}
	return nil
}

// validateGenDisplayText 校验会原样写进源码的显示文字；labelKey 是字段名称的编码（如 devtool.label_table_comment）。
func validateGenDisplayText(labelKey, value string) error {
	for _, char := range value {
		if unicode.IsControl(char) || unicode.Is(unicode.Cf, char) || strings.ContainsRune(genDisplayTextForbidden, char) {
			return newGenParamError("devtool.display_text_invalid", i18n.Params{"label": i18n.M(labelKey), "chars": "` ' \" \\ < > { } $"})
		}
	}
	return nil
}

// sanitizeGenDisplayText 去掉自动推断出的说明（来自数据库注释）里不允许的字符，让新建配置能直接保存。
func sanitizeGenDisplayText(value string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsControl(char) || unicode.Is(unicode.Cf, char) || strings.ContainsRune(genDisplayTextForbidden, char) {
			return -1
		}
		return char
	}, value)
}

// validateGenOptionsText 校验生成选项里会写进菜单和源码的文字：菜单名按显示文字校验，图标名只允许图标标识符的字符。
func validateGenOptionsText(options *gjson.Json) error {
	if err := validateGenDisplayText("devtool.label_menu_name", options.Get("menu.name").String()); err != nil {
		return err
	}
	if !genMenuIconPattern.MatchString(options.Get("menu.icon").String()) {
		return newGenParamError("devtool.menu_icon_invalid")
	}
	return nil
}

// 数据库列名不同也可能生成同一个 Go/TS 字段，例如 title2 和 title_2 都会生成 Title2。
type genColumnNames map[string]string

func (names genColumnNames) add(name string) error {
	field := generator.SnakeToPascal(name)
	if previous, ok := names[field]; ok {
		if previous != name {
			name = field + " (" + previous + " / " + name + ")"
		}
		return newGenParamError("devtool.column_name_duplicate", i18n.Params{"name": name})
	}
	names[field] = name
	return nil
}

// DAO 按整张表生成，即使某列不在页面配置里也不能和其他列重名。
func validateGenTableColumns(columns []parser.Column) error {
	names := make(genColumnNames, len(columns))
	for _, column := range columns {
		if !genColumnPattern.MatchString(column.Name) {
			return newGenParamError("devtool.column_name_not_lowercase", i18n.Params{"name": column.Name})
		}
		if err := names.add(column.Name); err != nil {
			return err
		}
	}
	return nil
}

// validateGenColumnsText 保存和生成前检查字段名称的唯一性和会写入源码的设置。
func validateGenColumnsText(columns []generator.GenColumn) error {
	names := make(genColumnNames, len(columns))
	for _, column := range columns {
		if err := names.add(column.Name); err != nil {
			return err
		}
		if err := validateGenDisplayText("devtool.label_column_comment", column.Dc); err != nil {
			return err
		}
		if !genColumnAlignValues[column.Align] {
			return newGenParamError("devtool.column_align_invalid", i18n.Params{"name": column.Name})
		}
	}
	return nil
}

func parseGenColumns(raw string) ([]generator.GenColumn, error) {
	columns := []generator.GenColumn{}
	if strings.TrimSpace(raw) == "" {
		return columns, nil
	}
	if err := json.Unmarshal([]byte(raw), &columns); err != nil {
		return nil, newGenParamError("devtool.columns_not_array")
	}
	return columns, nil
}

// reconcileGenColumns 用真实表结构重算每个配置字段的标识符和类型：名字、Go/TS 字段名和类型、SQL 类型与长度都来自数据库，
// 客户端只能决定说明、是否编辑/列表/查询、表单与查询方式等展示配置；不在表里的字段拒绝。
func reconcileGenColumns(configured []generator.GenColumn, actual []parser.Column) ([]generator.GenColumn, error) {
	if err := validateGenTableColumns(actual); err != nil {
		return nil, err
	}
	if err := validateGenColumnsText(configured); err != nil {
		return nil, err
	}
	structure := make(map[string]parser.Column, len(actual))
	for _, column := range actual {
		structure[column.Name] = column
	}
	result := make([]generator.GenColumn, 0, len(configured))
	for _, column := range configured {
		source, ok := structure[column.Name]
		if !ok {
			return nil, newGenParamError("devtool.column_not_in_table", i18n.Params{"name": column.Name})
		}
		column.Index, column.Extra, column.IsPrimary = source.Index, source.Extra, source.IsPrimary
		column.IsAllowNull, column.DefaultValue = boolToYesNo(source.IsNullable), source.Default
		if generator.IsManagedColumn(column.Name) {
			column.IsEdit = false
		}
		column.GoName = generator.SnakeToPascal(source.Name)
		column.TsName = generator.PascalToCamel(column.GoName)
		column.GoType, column.TsType = source.GoType, source.TsType
		// JSONB 多值引用和附件也有父表。整数控件的显式引用留给统一校验拒绝，不能静默丢掉。
		control := generator.Controls[column.FormMode]
		if !generator.IsReferenceCandidate(column) && control.Source != "reference" && control.Source != "attachment" && column.FormMode != consts.FormModeInputNumber {
			column.RefTable = ""
		}
		column.DataType, column.SqlType, column.Length = source.Type, source.SqlType, source.Length
		result = append(result, column)
	}
	return result, nil
}

// 建表时传入即将创建的列，保存配置和生成时传入数据库实际列，包含未选入表单的列。
func validateGenStructure(table string, columns []parser.Column) error {
	if err := validateGenTableName(table); err != nil {
		return err
	}
	if len(columns) > maxGenVisualTableColumns {
		return newGenParamError("devtool.column_count_invalid", i18n.Params{"max": maxGenVisualTableColumns})
	}
	if err := validateGenTableColumns(columns); err != nil {
		return err
	}
	if err := validateGenPrimaryKey(table, columns); err != nil {
		return err
	}
	if err := validateGenStandardColumns(table, columns); err != nil {
		return err
	}
	for _, col := range columns {
		sqlType, err := normalizeGenColumnType(col.SqlType)
		if err != nil {
			return err
		}
		if col.Identity || strings.HasPrefix(col.Default, "nextval(") {
			return newGenParamError("devtool.column_type_unsupported", i18n.Params{"type": col.Name + " (IDENTITY / SERIAL)"})
		}
		switch col.Name {
		case generator.PrimaryKeyName:
			if col.Default != "" || col.IsNullable {
				return newGenParamError("devtool.standard_column_invalid", i18n.Params{"name": col.Name, "expected": "bigint NOT NULL"})
			}
		case "sort":
			if sqlType != "smallint" && sqlType != "integer" {
				return newGenParamError("devtool.standard_column_invalid", i18n.Params{"name": col.Name, "expected": "integer / smallint"})
			}
		case "tenant_id":
			if sqlType != "varchar(32)" || col.IsNullable {
				return newGenParamError("devtool.standard_column_invalid", i18n.Params{"name": "tenant_id", "expected": "varchar(32) NOT NULL"})
			}
		case "created_by", "updated_by", "deleted_by":
			if sqlType != "bigint" {
				return newGenParamError("devtool.standard_column_invalid", i18n.Params{"name": col.Name, "expected": "bigint"})
			}
		case "created_at", "updated_at", "deleted_at":
			if col.Name == "deleted_at" && (!col.IsNullable || col.Default != "" && !strings.EqualFold(col.Default, "NULL")) {
				return newGenParamError("devtool.standard_column_invalid", i18n.Params{"name": col.Name, "expected": "timestamptz DEFAULT NULL"})
			}
			if sqlType != "timestamptz" {
				return newGenParamError("devtool.standard_column_invalid", i18n.Params{"name": col.Name, "expected": "timestamptz"})
			}
		}
	}
	return nil
}

// 主键顺序来自约束的列位置，与 CREATE TABLE 中的字段排列无关。
func validateGenPrimaryKey(tableName string, columns []parser.Column) error {
	var primary []parser.Column
	for _, column := range columns {
		if column.IsPrimary {
			primary = append(primary, column)
		}
	}
	if len(primary) == 0 {
		return newGenParamError("devtool.primary_key_missing", i18n.Params{"table": tableName})
	}
	slices.SortFunc(primary, func(a, b parser.Column) int { return a.PrimaryPosition - b.PrimaryPosition })
	if len(primary) == 2 && primary[0].Name == "tenant_id" && primary[1].Name == generator.PrimaryKeyName && primary[1].SqlType == "bigint" {
		return nil
	}
	described := make([]string, 0, len(primary))
	for _, column := range primary {
		described = append(described, column.Name+" "+column.SqlType)
	}
	return newGenParamError("devtool.primary_key_not_tenant_and_id",
		i18n.Params{"table": tableName, "primaryKey": strings.Join(described, ", ")})
}

// genStandardColumns 是生成的模块要求表里有的标准列（数据库规范的标准建表模板）：租户条件用 tenant_id；新增、编辑、删除
// 写 created_by、updated_by、deleted_by；列表的审计信息和创建时间区间用 created_at、updated_at；deleted_at 让删除成为
// 软删除，回收站按 deleted_at、deleted_by 列出、恢复和永久删除。生成的删除不级联别的表，不需要 delete_batch_id。
var genStandardColumns = []string{"tenant_id", "created_by", "updated_by", "deleted_by", "created_at", "updated_at", "deleted_at"}

// validateGenStandardColumns 在生成前按真实表结构检查标准列，缺任何一列都拒绝生成（不生成不完整的模块，也不悄悄去掉回收站），
// 报错列出缺的列。
func validateGenStandardColumns(tableName string, columns []parser.Column) error {
	present := make(map[string]bool, len(columns))
	for _, column := range columns {
		present[column.Name] = true
	}
	var missing []string
	for _, name := range genStandardColumns {
		if !present[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return newGenParamError("devtool.standard_columns_missing", i18n.Params{"table": tableName, "columns": strings.Join(missing, ", ")})
}

// 每个生成的结构体独立占用 Go 字段名和 JSON/TS 属性名，同名列跨结构体互不影响。
type genFields struct {
	goNames map[string]string
	tsNames map[string]string
}

func newGenFields() genFields {
	return genFields{goNames: map[string]string{}, tsNames: map[string]string{}}
}

func (fields genFields) add(goName, tsName, source string) error {
	for _, target := range []struct {
		name  string
		names map[string]string
	}{{goName, fields.goNames}, {tsName, fields.tsNames}} {
		if first, exists := target.names[target.name]; exists {
			return newGenParamError("devtool.identifier_conflict", i18n.Params{"name": target.name, "first": first, "second": source})
		}
		target.names[target.name] = source
	}
	return nil
}

// ListReq 与 ListInput 共用查询字段，ListParams 与 searchForm 使用它们的 JSON 名。
// Fields 与 GetOneRes 使用相同的业务字段，额外的 g.Meta 只占用请求的 Go 字段名。
func validateGenIdentifiers(data generator.TplData) error {
	list, item, edit := newGenFields(), newGenFields(), newGenFields()
	list.goNames["Meta"] = "ListReq.g.Meta"
	edit.goNames["Meta"] = "CreateReq.g.Meta"
	for _, key := range []string{"Page", "PageSize", "SortBy", "SortDirection", "Filters", "CreatedFrom", "CreatedTo"} {
		if err := list.add(key, generator.PascalToCamel(key), "ListReq."+key); err != nil {
			return err
		}
	}
	if data.HasExport() {
		if err := list.add("SelectedIds", "selectedIds", "export.selectedIds"); err != nil {
			return err
		}
	}
	if data.IsTree() {
		for _, key := range []string{"Pid", "ExcludeId", "NodeId"} {
			if err := list.add(key, generator.PascalToCamel(key), "ListReq."+key); err != nil {
				return err
			}
		}
		for _, key := range []string{"HasChildren", "TreePath", "TreeParentName"} {
			if err := item.add(key, generator.PascalToCamel(key), "Item."+key); err != nil {
				return err
			}
		}
	}
	for _, q := range data.QueryFields {
		if q.Range {
			if err := list.add(q.FromGoName, q.FromParam, q.Col.Name+" (BETWEEN From)"); err != nil {
				return err
			}
			if err := list.add(q.ToGoName, q.ToParam, q.Col.Name+" (BETWEEN To)"); err != nil {
				return err
			}
		} else if err := list.add(q.GoName, q.Param, q.Col.Name); err != nil {
			return err
		}
	}
	item.goNames["AuditInfo"] = "Item.AuditInfo"
	audit := reflect.TypeFor[model.AuditInfo]()
	for i := 0; i < audit.NumField(); i++ {
		name := audit.Field(i).Name
		if err := item.add(name, generator.PascalToCamel(name), "AuditInfo."+name); err != nil {
			return err
		}
	}
	if err := item.add("Id", "id", "Item.Id"); err != nil {
		return err
	}
	for _, c := range data.ItemColumns {
		if err := item.add(c.GoName, c.TsName, c.Name); err != nil {
			return err
		}
		if generator.Controls[c.FormMode].Source == "attachment" {
			if err := item.add(c.GoName+"Name", c.TsName+"Name", c.Name+" ("+c.FormMode+" Name)"); err != nil {
				return err
			}
			if err := item.add(c.GoName+"Url", c.TsName+"Url", c.Name+" ("+c.FormMode+" Url)"); err != nil {
				return err
			}
		}
	}
	if err := edit.add("Id", "id", "UpdateReq.Id"); err != nil {
		return err
	}
	for _, c := range data.EditColumns {
		if err := edit.add(c.GoName, c.TsName, c.Name); err != nil {
			return err
		}
		if c.IsAttachment() {
			suffix := c.DetailURLSuffix()
			if err := edit.add(c.GoName+suffix, c.TsName+suffix, c.Name+" ("+c.FormMode+" "+suffix+")"); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateGenTemplate(data generator.TplData) error {
	if err := validateGenQueryModes(data); err != nil {
		return err
	}
	return validateGenIdentifiers(data)
}

// validateGenQueryModes 保存配置和生成时都按真实列类型检查查询方式（见 generator/query.go）。
// 审计列不进搜索栏（创建时间区间在「更多筛选」里），不检查。
func validateGenQueryModes(data generator.TplData) error {
	for _, col := range data.QueryColumns {
		modes := generator.SupportedQueryModes(col)
		if len(modes) == 0 {
			return newGenParamError("devtool.query_column_unsupported", i18n.Params{"name": col.Name})
		}
		if mode := generator.QueryModeOf(col); !slices.Contains(modes, mode) {
			return newGenParamError("devtool.query_mode_unsupported", i18n.Params{"name": col.Name, "mode": mode, "modes": strings.Join(modes, ", ")})
		}
	}
	return nil
}

// genTableColumns 用应用的数据库连接池读表结构，与请求使用同一个库和连接配置。
func genTableColumns(ctx context.Context, schema, table string) (*parser.TableInfo, error) {
	db, err := g.DB().Master()
	if err != nil {
		return nil, err
	}
	return parser.ParseTableWithDB(db, schema, table)
}

// validateArtifactPaths 确认每个输出文件都落在它的生成目录内；名字已按白名单校验，这里再按路径兜底。
func validateArtifactPaths(artifacts []generationArtifact) error {
	serverRoot := generatorServerRoot()
	frontendBase := filepath.Join(serverRoot, "..", "web", "apps", "web-antd-vogo", "src")
	roots := []string{
		filepath.Join(serverRoot, "api", "admin"),
		filepath.Join(serverRoot, "internal", "model"),
		filepath.Join(serverRoot, "internal", "service"),
		filepath.Join(serverRoot, "internal", "controller", "admin"),
		filepath.Join(frontendBase, "api"),
		filepath.Join(frontendBase, "views"),
		generatorLocaleRoot(serverRoot),
		generatorWebLocaleRoot(serverRoot),
	}
	// 共用登记表只允许指定的文件本身，不放开它们所在的目录。
	registries := map[string]bool{
		generatedRouterPath(serverRoot):                      true,
		filepath.Clean(listFilterCatalogPath(serverRoot)):    true,
		filepath.Clean(fieldCatalogRegistryPath(serverRoot)): true,
		filepath.Clean(exportPermissionPath(serverRoot)):     true,
	}
	for _, artifact := range artifacts {
		if artifact.Registry != "" {
			if !registries[filepath.Clean(artifact.OutputPath)] {
				return newGenParamError("devtool.file_outside_output", i18n.Params{"path": artifact.DisplayPath})
			}
			continue
		}
		contained := false
		for _, root := range roots {
			relative, err := filepath.Rel(root, artifact.OutputPath)
			if err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative) {
				contained = true
				break
			}
		}
		if !contained {
			return newGenParamError("devtool.file_outside_output", i18n.Params{"path": artifact.DisplayPath})
		}
	}
	return nil
}

// ensureGeneratedFileOverwritable 只允许强制覆盖带生成标记的文件，手写源码和配置不会被覆盖。
func ensureGeneratedFileOverwritable(path, displayPath string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	head := make([]byte, generatedFileMarkerScan)
	n, err := io.ReadFull(file, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return err
	}
	if !strings.Contains(string(head[:n]), generatedFileMarker) {
		return newGenParamError("devtool.target_not_generated", i18n.Params{"path": displayPath})
	}
	return nil
}

// missingDAOError 提示缺少表的 DAO，只带仓库内的相对路径，不带服务端源码的绝对路径。
func missingDAOError(tableName string) error {
	return newGenParamError("devtool.dao_missing",
		i18n.Params{"path": filepath.Join("server", "internal", "dao", tableName+".go")})
}

// ensureVisualTableNameAvailable 拒绝与 public、pg_catalog 中任何关系同名的可视化建表：请求事务的 search_path 是
// “shared, public”，同名表会遮蔽平台表（审计日志、备份记录等）。数据库建表函数里有同样的检查。
func ensureVisualTableNameAvailable(ctx context.Context, tableName string) error {
	value, err := g.DB().GetValue(ctx, `SELECT COUNT(*) FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname IN ('public', 'pg_catalog') AND c.relname = $1`, tableName)
	if err != nil {
		return gerror.Wrap(err, "检查可视化建表表名失败")
	}
	if value.Int() > 0 {
		return newGenParamError("devtool.table_name_reserved", i18n.Params{"table": tableName})
	}
	return nil
}
