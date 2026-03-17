package generator

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"unicode"

	"vogo/hack/cli/parser"
)

// Config 生成器配置
type Config struct {
	Table     string
	Module    string
	Comment   string
	Schema    string
	TableInfo *parser.TableInfo
}

// TplData 模板数据
type TplData struct {
	Config
	EntityName string
	VarName    string
	ModulePath string
	ShortTable string
	Columns    []parser.Column
	BizColumns []parser.Column
}

var commonFields = map[string]bool{
	"id": true, "tenant_id": true, "status": true, "sort": true,
	"remark": true, "created_by": true, "updated_by": true, "deleted_by": true,
	"created_at": true, "updated_at": true, "deleted_at": true,
}

var treeFields = map[string]bool{
	"pid": true, "level": true, "tree_path": true,
}

// BuildTplData 构建模板数据
func BuildTplData(cfg Config) TplData {
	entityName := SnakeToPascal(cfg.Table)
	shortTable := cfg.Table
	if strings.HasPrefix(cfg.Table, cfg.Module+"_") {
		shortTable = strings.TrimPrefix(cfg.Table, cfg.Module+"_")
	}

	var bizColumns []parser.Column
	if cfg.TableInfo != nil {
		for _, col := range cfg.TableInfo.Columns {
			if !commonFields[col.Name] && !treeFields[col.Name] {
				bizColumns = append(bizColumns, col)
			}
		}
	}

	var columns []parser.Column
	if cfg.TableInfo != nil {
		columns = cfg.TableInfo.Columns
	}

	return TplData{
		Config:     cfg,
		EntityName: entityName,
		VarName:    PascalToCamel(entityName),
		ModulePath: cfg.Module,
		ShortTable: shortTable,
		Columns:    columns,
		BizColumns: bizColumns,
	}
}

// RenderTemplate 渲染模板到文件
func RenderTemplate(tplPath, outputPath string, data interface{}) error {
	tplContent, err := os.ReadFile(tplPath)
	if err != nil {
		return fmt.Errorf("读取模板失败 %s: %w", tplPath, err)
	}

	funcMap := template.FuncMap{
		"toPascal": SnakeToPascal,
		"toCamel":  func(s string) string { return PascalToCamel(SnakeToPascal(s)) },
		"toSnake":  func(s string) string { return s },
		"lower":    strings.ToLower,
		"upper":    strings.ToUpper,
	}

	tmpl, err := template.New(filepath.Base(tplPath)).Funcs(funcMap).Parse(string(tplContent))
	if err != nil {
		return fmt.Errorf("解析模板失败: %w", err)
	}

	var buf bytes.Buffer
	if err = tmpl.Execute(&buf, data); err != nil {
		return fmt.Errorf("渲染模板失败: %w", err)
	}

	if err = os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return err
	}

	return os.WriteFile(outputPath, buf.Bytes(), 0644)
}

// RenderTemplateToString 渲染模板为字符串（不写入文件）
func RenderTemplateToString(tplPath string, data interface{}) (string, error) {
	tplContent, err := os.ReadFile(tplPath)
	if err != nil {
		return "", fmt.Errorf("读取模板失败 %s: %w", tplPath, err)
	}

	funcMap := template.FuncMap{
		"toPascal": SnakeToPascal,
		"toCamel":  func(s string) string { return PascalToCamel(SnakeToPascal(s)) },
		"toSnake":  func(s string) string { return s },
		"lower":    strings.ToLower,
		"upper":    strings.ToUpper,
	}

	tmpl, err := template.New(filepath.Base(tplPath)).Funcs(funcMap).Parse(string(tplContent))
	if err != nil {
		return "", fmt.Errorf("解析模板失败: %w", err)
	}

	var buf bytes.Buffer
	if err = tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("渲染模板失败: %w", err)
	}

	return buf.String(), nil
}

// SnakeToPascal admin_user -> AdminUser
func SnakeToPascal(s string) string {
	parts := strings.Split(s, "_")
	for i, part := range parts {
		if len(part) > 0 {
			runes := []rune(part)
			runes[0] = unicode.ToUpper(runes[0])
			parts[i] = string(runes)
		}
	}
	return strings.Join(parts, "")
}

// PascalToCamel AdminUser -> adminUser
func PascalToCamel(s string) string {
	if len(s) == 0 {
		return s
	}
	runes := []rune(s)
	runes[0] = unicode.ToLower(runes[0])
	return string(runes)
}
