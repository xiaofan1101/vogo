package cmd

import (
	"fmt"
	"path/filepath"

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

	genCmd.AddCommand(genApiCmd, genServiceCmd, genFrontendCmd, genAllCmd)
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
	outputPath := filepath.Join("api", "admin", flagModule, flagTable+".go")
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
	outputPath := filepath.Join("internal", "service", flagModule, flagTable+".go")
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

		fmt.Println("\n=== 代码生成完成 ===")
		fmt.Println("后续步骤:")
		fmt.Println("  1. 手动同步 manifest/sql/public.sql 或 manifest/sql/shared.sql 当前态初始化脚本")
		fmt.Println("  2. cd apps/server && gf gen dao  # 生成 DAO")
		fmt.Println("  3. 将路由注册到 internal/router/admin/<模块>.go（新模块新建文件，并在 admin.go 的 Bind 里调用）")
		fmt.Println("  4. 根据业务需求修改生成的 Service 代码")
		return nil
	},
}
