package devtool

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/hack/cli/generator"
	"vogo/hack/cli/parser"
)

// 代码生成把模块名、表名拼进输出路径和源码，把字段说明、表注释、菜单名原样拼进 Go 与 Vue 源码（text/template 不转义），
// 所以这些值在保存和生成时都要校验：名字只允许小写字母、数字（表名另允许下划线），显示文字拒绝能打破字符串、结构体标签
// 或 Vue 插值的字符；字段的标识符和类型按真实表结构重算，不采用客户端提交的值。
var (
	genModulePattern     = regexp.MustCompile(`^[a-z][a-z0-9]{0,31}$`)
	genTablePattern      = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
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
	if !genModulePattern.MatchString(moduleName) {
		return newGenParamErrorf("模块名只能使用小写字母和数字，以字母开头，最多 32 个字符")
	}
	if !genTablePattern.MatchString(tableName) {
		return newGenParamErrorf("表名只能使用小写字母、数字和下划线，以字母开头，最多 63 个字符")
	}
	return nil
}

func validateGenDisplayText(label, value string) error {
	for _, char := range value {
		if unicode.IsControl(char) || unicode.Is(unicode.Cf, char) || strings.ContainsRune(genDisplayTextForbidden, char) {
			return newGenParamErrorf("%s不能包含换行、控制字符或 %s 这些字符", label, "` ' \" \\ < > { } $")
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
	if err := validateGenDisplayText("菜单名称", options.Get("menu.name").String()); err != nil {
		return err
	}
	if !genMenuIconPattern.MatchString(options.Get("menu.icon").String()) {
		return newGenParamErrorf("菜单图标只能使用字母、数字、冒号、下划线和短横线，最多 64 个字符")
	}
	return nil
}

// validateGenColumnsText 在保存时检查字段配置里由用户填写、会原样进入源码的值；标识符和类型在生成时按表结构重算。
func validateGenColumnsText(columns []generator.GenColumn) error {
	for _, column := range columns {
		if err := validateGenDisplayText("字段说明", column.Dc); err != nil {
			return err
		}
		if !genColumnAlignValues[column.Align] {
			return newGenParamErrorf("字段对齐方式无效：%s", column.Name)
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
		return nil, newGenParamErrorf("字段配置必须是 JSON 数组")
	}
	return columns, nil
}

// reconcileGenColumns 用真实表结构重算每个配置字段的标识符和类型：名字、Go/TS 字段名和类型、SQL 类型与长度都来自数据库，
// 客户端只能决定说明、是否编辑/列表/查询、表单与查询方式等展示配置；不在表里的字段拒绝。
func reconcileGenColumns(configured []generator.GenColumn, actual []parser.Column) ([]generator.GenColumn, error) {
	structure := make(map[string]parser.Column, len(actual))
	for _, column := range actual {
		if !genColumnPattern.MatchString(column.Name) {
			return nil, newGenParamErrorf("表结构里的字段名 %s 不是小写标识符，不能生成代码", column.Name)
		}
		structure[column.Name] = column
	}
	if err := validateGenColumnsText(configured); err != nil {
		return nil, err
	}
	result := make([]generator.GenColumn, 0, len(configured))
	for _, column := range configured {
		source, ok := structure[column.Name]
		if !ok {
			return nil, newGenParamErrorf("字段 %s 不在表结构中，请先同步字段", column.Name)
		}
		column.GoName = generator.SnakeToPascal(source.Name)
		column.TsName = generator.PascalToCamel(column.GoName)
		column.GoType, column.TsType = source.GoType, source.TsType
		column.DataType, column.SqlType, column.Length = source.Type, source.SqlType, source.Length
		result = append(result, column)
	}
	return result, nil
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
	frontendBase := filepath.Join(serverRoot, "..", "web-antd-vogo", "src")
	roots := []string{
		filepath.Join(serverRoot, "api", "admin"),
		filepath.Join(serverRoot, "internal", "model"),
		filepath.Join(serverRoot, "internal", "service"),
		filepath.Join(serverRoot, "internal", "controller", "admin"),
		filepath.Join(frontendBase, "api"),
		filepath.Join(frontendBase, "views"),
	}
	for _, artifact := range artifacts {
		contained := false
		for _, root := range roots {
			relative, err := filepath.Rel(root, artifact.OutputPath)
			if err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative) {
				contained = true
				break
			}
		}
		if !contained {
			return newGenParamErrorf("生成文件 %s 不在生成目录内", artifact.DisplayPath)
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
		return newGenParamErrorf("目标文件 %s 不是代码生成写出的文件，不能覆盖", displayPath)
	}
	return nil
}

// missingDAOError 提示缺少表的 DAO，只带仓库内的相对路径，不带服务端源码的绝对路径。
func missingDAOError(tableName string) error {
	return newGenParamErrorf("缺少生成 DAO %s，请勾选“生成前运行 gf gen dao”或手动执行 gf gen dao",
		filepath.Join("apps", "server", "internal", "dao", tableName+".go"))
}

// ensureVisualTableNameAvailable 拒绝与 public、pg_catalog 中任何关系同名的可视化建表：请求事务的 search_path 是
// “租户 schema, public”，同名表会遮蔽平台表（审计日志、备份记录等）。数据库建表函数里有同样的检查。
func ensureVisualTableNameAvailable(ctx context.Context, tableName string) error {
	value, err := g.DB().GetValue(ctx, `SELECT COUNT(*) FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname IN ('public', 'pg_catalog') AND c.relname = $1`, tableName)
	if err != nil {
		return gerror.Wrap(err, "检查可视化建表表名失败")
	}
	if value.Int() > 0 {
		return newGenParamErrorf("表名 %s 与平台表重名，请换一个表名", tableName)
	}
	return nil
}
