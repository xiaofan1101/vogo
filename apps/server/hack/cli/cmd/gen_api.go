package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"vogo/hack/cli/generator"
	"vogo/hack/cli/parser"
)

var (
	flagTable   string
	flagModule  string
	flagComment string
	flagSchema  string
	flagDsn     string
)

var variants = []string{"antd", "ele", "naive", "tdesign"}

func init() {
	genCmd.PersistentFlags().StringVar(&flagTable, "table", "", "表名")
	genCmd.PersistentFlags().StringVar(&flagModule, "module", "", "模块名")
	genCmd.PersistentFlags().StringVar(&flagComment, "comment", "", "中文注释")
	genCmd.PersistentFlags().StringVar(&flagSchema, "schema", "shared", "schema 名")
	genCmd.PersistentFlags().StringVar(&flagDsn, "dsn", "host=127.0.0.1 port=5432 user=vogo password=vogo_password dbname=vogo sslmode=disable", "数据库连接")

	genCmd.AddCommand(genApiCmd, genServiceCmd, genFrontendCmd, genSqlCmd, genAllCmd)
}

func parseTableInfo() (*parser.TableInfo, error) {
	return parser.ParseTable(flagDsn, flagSchema, flagTable)
}

func buildConfig(tableInfo *parser.TableInfo) generator.Config {
	return generator.Config{
		Table:     flagTable,
		Module:    flagModule,
		Comment:   flagComment,
		Schema:    flagSchema,
		TableInfo: tableInfo,
	}
}

// === gen api ===
var genApiCmd = &cobra.Command{
	Use:   "api",
	Short: "生成 API 定义",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runGenApi()
	},
}

func runGenApi() error {
	tableInfo, err := parseTableInfo()
	if err != nil {
		return err
	}
	data := generator.BuildTplData(buildConfig(tableInfo))
	outputPath := filepath.Join("api", "admin", "v1", flagTable+".go")
	tplPath := filepath.Join("hack", "cli", "tpl", "go", "api.tpl")
	fmt.Printf("生成 API: %s\n", outputPath)
	return generator.RenderTemplate(tplPath, outputPath, data)
}

// === gen service ===
var genServiceCmd = &cobra.Command{
	Use:   "service",
	Short: "生成 Service",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runGenService()
	},
}

func runGenService() error {
	tableInfo, err := parseTableInfo()
	if err != nil {
		return err
	}
	data := generator.BuildTplData(buildConfig(tableInfo))
	outputPath := filepath.Join("internal", "service", flagTable+".go")
	tplPath := filepath.Join("hack", "cli", "tpl", "go", "service.tpl")
	fmt.Printf("生成 Service: %s\n", outputPath)
	return generator.RenderTemplate(tplPath, outputPath, data)
}

// === gen frontend ===
var genFrontendCmd = &cobra.Command{
	Use:   "frontend",
	Short: "生成前端代码（4 个 UI 变体）",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runGenFrontend()
	},
}

func runGenFrontend() error {
	tableInfo, err := parseTableInfo()
	if err != nil {
		return err
	}
	data := generator.BuildTplData(buildConfig(tableInfo))
	tplBase := filepath.Join("hack", "cli", "tpl", "frontend")

	for _, variant := range variants {
		appDir := filepath.Join("..", "..", "apps", "web-"+variant, "src")

		templates := []struct {
			tpl    string
			output string
		}{
			{
				tpl:    filepath.Join(tplBase, variant, "api.ts.tpl"),
				output: filepath.Join(appDir, "api", flagModule, data.ShortTable+".ts"),
			},
			{
				tpl:    filepath.Join(tplBase, variant, "index.vue.tpl"),
				output: filepath.Join(appDir, "views", flagModule, data.ShortTable, "index.vue"),
			},
			{
				tpl:    filepath.Join(tplBase, variant, "edit.vue.tpl"),
				output: filepath.Join(appDir, "views", flagModule, data.ShortTable, "edit.vue"),
			},
		}

		for _, t := range templates {
			fmt.Printf("生成 [%s]: %s\n", variant, t.output)
			if err := generator.RenderTemplate(t.tpl, t.output, data); err != nil {
				fmt.Printf("  跳过: %v\n", err)
			}
		}
	}
	return nil
}

// === gen sql ===
var genSqlCmd = &cobra.Command{
	Use:   "sql",
	Short: "生成 SQL 迁移文件",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runGenSql()
	},
}

func runGenSql() error {
	tableInfo, err := parseTableInfo()
	if err != nil {
		tableInfo = &parser.TableInfo{Name: flagTable}
	}
	data := generator.BuildTplData(buildConfig(tableInfo))

	nextNum := getNextMigrationNumber()
	upPath := filepath.Join("manifest", "migrations", fmt.Sprintf("%06d_%s.up.sql", nextNum, flagTable))
	downPath := filepath.Join("manifest", "migrations", fmt.Sprintf("%06d_%s.down.sql", nextNum, flagTable))
	tplPath := filepath.Join("hack", "cli", "tpl", "sql", "create_table.sql.tpl")

	fmt.Printf("生成 SQL: %s\n", upPath)
	if err := generator.RenderTemplate(tplPath, upPath, data); err != nil {
		return err
	}

	downContent := fmt.Sprintf("DROP POLICY IF EXISTS tenant_isolation_%s ON %s.%s;\nDROP TABLE IF EXISTS %s.%s;\n",
		flagTable, flagSchema, flagTable, flagSchema, flagTable)
	if err := os.MkdirAll(filepath.Dir(downPath), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(downPath, []byte(downContent), 0644); err != nil {
		return err
	}
	fmt.Printf("生成 SQL: %s\n", downPath)

	return nil
}

func getNextMigrationNumber() int {
	entries, err := os.ReadDir(filepath.Join("manifest", "migrations"))
	if err != nil {
		return 2
	}
	maxNum := 1
	for _, e := range entries {
		name := e.Name()
		parts := strings.SplitN(name, "_", 2)
		if len(parts) >= 1 {
			if num, err := strconv.Atoi(parts[0]); err == nil && num > maxNum {
				maxNum = num
			}
		}
	}
	return maxNum + 1
}

// === gen all ===
var genAllCmd = &cobra.Command{
	Use:   "all",
	Short: "一键生成所有代码",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("=== 开始生成代码 ===")
		fmt.Printf("表: %s, 模块: %s, 注释: %s, Schema: %s\n", flagTable, flagModule, flagComment, flagSchema)

		fmt.Println("\n--- 生成 API ---")
		if err := runGenApi(); err != nil {
			return fmt.Errorf("生成 API 失败: %w", err)
		}

		fmt.Println("\n--- 生成 Service ---")
		if err := runGenService(); err != nil {
			return fmt.Errorf("生成 Service 失败: %w", err)
		}

		fmt.Println("\n--- 生成前端代码 ---")
		if err := runGenFrontend(); err != nil {
			return fmt.Errorf("生成前端代码失败: %w", err)
		}

		fmt.Println("\n--- 生成 SQL ---")
		if err := runGenSql(); err != nil {
			return fmt.Errorf("生成 SQL 失败: %w", err)
		}

		fmt.Println("\n=== 代码生成完成 ===")
		fmt.Println("后续步骤:")
		fmt.Println("  1. cd apps/server && gf gen dao  # 生成 DAO")
		fmt.Println("  2. 将路由注册到 internal/cmd/cmd.go")
		fmt.Println("  3. 根据业务需求修改生成的 Service 代码")
		return nil
	},
}
