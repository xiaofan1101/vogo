package devtool

import (
	"context"
	"encoding/json"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/hack/cli/generator"
	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

type sGen struct{}

type genTreeOptions struct {
	TitleColumn *string `json:"titleColumn"`
	StyleType   *int    `json:"styleType"`
}

type genMenuOptions struct {
	Pid  *string `json:"pid"`
	Icon *string `json:"icon"`
	Name *string `json:"name"`
	Sort *int    `json:"sort"`
}

type genPresetStepOptions struct {
	FormGridCols *int `json:"formGridCols"`
}

var genService = &sGen{}

func Gen() *sGen {
	return genService
}

// GetTableList 获取数据库中未导入的表列表
func (s *sGen) GetTableList(ctx context.Context, in model.GenTableListInput) ([]model.GenTableItem, error) {
	tenantId := bizctx.TenantID(ctx)

	// 查询所有数据库表
	query := `
		SELECT t.table_name, COALESCE(obj_description(c.oid), '') AS table_comment
		FROM information_schema.tables t
		LEFT JOIN pg_class c ON c.relname = t.table_name
		LEFT JOIN pg_namespace n ON c.relnamespace = n.oid AND n.nspname = t.table_schema
		WHERE t.table_schema = 'shared' AND t.table_type = 'BASE TABLE'
		ORDER BY t.table_name
	`
	type tableRow struct {
		TableName    string `json:"table_name"`
		TableComment string `json:"table_comment"`
	}
	var tables []tableRow
	err := g.DB().Ctx(ctx).Raw(query).Scan(&tables)
	if err != nil {
		return nil, err
	}

	// 查询已导入的表名
	importedVals, err := dao.GenCodes.Ctx(ctx).
		Fields("table_name").
		Where(do.GenCodes{TenantId: tenantId}).
		Array()
	if err != nil {
		return nil, err
	}
	importedMap := make(map[string]bool, len(importedVals))
	for _, name := range importedVals {
		importedMap[name.String()] = true
	}

	// 过滤
	var result []model.GenTableItem
	for _, t := range tables {
		if importedMap[t.TableName] {
			continue
		}
		if in.TableName != "" {
			if !contains(t.TableName, in.TableName) {
				continue
			}
		}
		result = append(result, model.GenTableItem{
			TableName:    t.TableName,
			TableComment: t.TableComment,
		})
	}
	if result == nil {
		result = []model.GenTableItem{}
	}
	return result, nil
}

// GetSchemaList 获取当前数据库可用于代码生成的 Schema 列表。
func (s *sGen) GetSchemaList(ctx context.Context) ([]model.GenSchemaItem, error) {
	query := `
		SELECT schema_name
		FROM information_schema.schemata
		WHERE schema_name <> 'information_schema'
		  AND schema_name NOT LIKE 'pg_%'
		ORDER BY
		  CASE
		    WHEN schema_name = 'shared' THEN 0
		    WHEN schema_name = 'public' THEN 1
		    ELSE 2
		  END,
		  schema_name
	`
	type schemaRow struct {
		SchemaName string `json:"schema_name"`
	}
	var rows []schemaRow
	if err := g.DB().Ctx(ctx).Raw(query).Scan(&rows); err != nil {
		return nil, err
	}

	result := make([]model.GenSchemaItem, 0, len(rows))
	for _, row := range rows {
		result = append(result, model.GenSchemaItem{SchemaName: row.SchemaName})
	}
	return result, nil
}

// GetColumnList 获取表的列信息
func (s *sGen) GetColumnList(ctx context.Context, in model.GenColumnListInput) ([]model.GenColumnItem, error) {
	tableInfo, err := genTableColumns(ctx, in.Schema, in.TableName)
	if err != nil {
		return nil, err
	}

	var result []model.GenColumnItem
	for _, col := range tableInfo.Columns {
		result = append(result, model.GenColumnItem{
			Name:       col.Name,
			Type:       col.Type,
			SqlType:    col.SqlType,
			Length:     col.Length,
			GoType:     col.GoType,
			TsType:     col.TsType,
			Comment:    col.Comment,
			IsNullable: col.IsNullable,
			IsPrimary:  col.IsPrimary,
			Index:      col.Index,
		})
	}
	if result == nil {
		result = []model.GenColumnItem{}
	}
	return result, nil
}

// List 获取生成配置分页列表
func (s *sGen) List(ctx context.Context, in model.GenCodesListInput) (*model.GenCodesListOutput, error) {
	tenantId := bizctx.TenantID(ctx)

	buildModel := func() *gdb.Model {
		model := dao.GenCodes.Ctx(ctx).Where(do.GenCodes{TenantId: tenantId})
		if in.GenType > 0 {
			model = model.Where("gen_type", in.GenType)
		}
		if in.VarName != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "var_name ILIKE ?"), "%"+in.VarName+"%")
		}
		if in.GenStatus >= 0 {
			model = model.Where("gen_status", in.GenStatus)
		}
		return model
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (in.Page - 1) * in.PageSize
	var result []model.GenCodesItem
	if err = buildModel().
		Fields("id, gen_type, gen_template, var_name, db_name, table_name, table_comment, module_name, business_name, gen_status, created_at").
		Order("id DESC").
		Limit(offset, in.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.GenCodesItem{}
	}

	return &model.GenCodesListOutput{Items: result, Total: total}, nil
}

// Detail 获取生成配置详情
func (s *sGen) Detail(ctx context.Context, id int64) (*model.GenDetailOutput, error) {
	tenantId := bizctx.TenantID(ctx)

	var result model.GenDetailOutput
	err := dao.GenCodes.Ctx(ctx).
		Fields("id, gen_type, gen_template, var_name, options, db_name, table_name, table_comment, module_name, business_name, schema_name, master_columns, gen_status, created_at").
		Where(do.GenCodes{Id: id, TenantId: tenantId}).
		Scan(&result)
	if err != nil && !dbmodel.IsNoRows(err) {
		return nil, err
	}
	if result.Id == 0 {
		return nil, newGenParamErrorf("生成配置不存在")
	}
	if result.Options == nil {
		return nil, newGenParamErrorf("生成选项不完整")
	}
	if _, err = parseGenOptions(result.Options.String()); err != nil {
		return nil, err
	}
	return &result, nil
}

// Edit 创建或更新生成配置
func (s *sGen) Edit(ctx context.Context, in model.GenCodesEditInput) (*model.GenCodesEditOutput, error) {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	if err := validateGenNames(in.ModuleName, in.TableName); err != nil {
		return nil, err
	}
	if err := validateGenDisplayText("表注释", in.TableComment); err != nil {
		return nil, err
	}
	// 新建时如果没有提供字段配置，自动推断
	if in.Id == 0 && (in.MasterColumns == "" || in.MasterColumns == "[]") {
		tableInfo, err := genTableColumns(ctx, in.SchemaName, in.TableName)
		if err == nil && len(tableInfo.Columns) > 0 {
			columns := InferColumns(tableInfo.Columns, in.GenType)
			columnsJson, _ := json.Marshal(columns)
			in.MasterColumns = string(columnsJson)
		}
	}
	// VarName 兜底
	if in.VarName == "" {
		in.VarName = generator.SnakeToPascal(in.TableName)
	}
	options, err := parseGenOptions(in.Options)
	if err != nil {
		return nil, err
	}
	if err := validateGenOptionsText(options); err != nil {
		return nil, err
	}
	if in.MasterColumns == "" {
		in.MasterColumns = "[]"
	}
	columns, err := parseGenColumns(in.MasterColumns)
	if err != nil {
		return nil, err
	}
	if err := validateGenColumnsText(columns); err != nil {
		return nil, err
	}

	if in.Id > 0 {
		_, err := dao.GenCodes.Ctx(ctx).
			Where(do.GenCodes{Id: in.Id, TenantId: tenantId}).
			Data(do.GenCodes{
				GenType:       in.GenType,
				GenTemplate:   in.GenTemplate,
				VarName:       in.VarName,
				DbName:        in.DbName,
				TableName:     in.TableName,
				TableComment:  in.TableComment,
				ModuleName:    in.ModuleName,
				BusinessName:  in.BusinessName,
				SchemaName:    in.SchemaName,
				Options:       options,
				MasterColumns: gjson.New(in.MasterColumns),
				Remark:        in.Remark,
				UpdatedBy:     userId,
			}).
			Update()
		if err != nil {
			return nil, err
		}
		return &model.GenCodesEditOutput{Id: in.Id}, nil
	}

	id := utility.GenID()
	_, err = dao.GenCodes.Ctx(ctx).Data(do.GenCodes{
		Id:            id,
		TenantId:      tenantId,
		GenType:       in.GenType,
		GenTemplate:   in.GenTemplate,
		VarName:       in.VarName,
		DbName:        in.DbName,
		TableName:     in.TableName,
		TableComment:  in.TableComment,
		ModuleName:    in.ModuleName,
		BusinessName:  in.BusinessName,
		SchemaName:    in.SchemaName,
		Options:       options,
		MasterColumns: gjson.New(in.MasterColumns),
		Remark:        in.Remark,
		CreatedBy:     userId,
	}).Insert()
	if err != nil {
		return nil, err
	}
	return &model.GenCodesEditOutput{Id: id}, nil
}

// Delete 删除生成配置
func (s *sGen) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	for _, id := range ids {
		if _, err := dao.GenCodes.Ctx(ctx).
			Where(do.GenCodes{Id: id, TenantId: tenantId}).
			Data(do.GenCodes{DeletedBy: userId}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.GenCodes.Ctx(ctx).
			Where(do.GenCodes{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

// SyncColumns 同步表字段
func (s *sGen) SyncColumns(ctx context.Context, in model.GenSyncColumnsInput) error {
	tenantId := bizctx.TenantID(ctx)

	// 查询配置记录
	type configRow struct {
		TableName     string      `json:"table_name"`
		SchemaName    string      `json:"schema_name"`
		GenType       int         `json:"gen_type"`
		MasterColumns *gjson.Json `json:"master_columns"`
	}
	var cfg configRow
	err := dao.GenCodes.Ctx(ctx).
		Fields("table_name, schema_name, gen_type, master_columns").
		Where(do.GenCodes{Id: in.Id, TenantId: tenantId}).
		Scan(&cfg)
	if err != nil && !dbmodel.IsNoRows(err) {
		return err
	}
	if cfg.TableName == "" {
		return newGenParamErrorf("配置记录不存在")
	}

	// 解析数据库表结构
	tableInfo, err := genTableColumns(ctx, cfg.SchemaName, cfg.TableName)
	if err != nil {
		return fmt.Errorf("解析表结构失败: %w", err)
	}

	var newColumns []map[string]interface{}
	if in.Reset {
		// 重置模式：全部重新推断
		newColumns = InferColumns(tableInfo.Columns, cfg.GenType)
	} else {
		// 合并模式：保留用户配置，更新数据库元数据
		var existing []map[string]interface{}
		if cfg.MasterColumns != nil {
			_ = cfg.MasterColumns.Scan(&existing)
		}
		newColumns = SyncColumns(existing, tableInfo.Columns, cfg.GenType)
	}

	// 序列化并保存
	columnsJson, err := json.Marshal(newColumns)
	if err != nil {
		return fmt.Errorf("序列化字段配置失败: %w", err)
	}

	_, err = dao.GenCodes.Ctx(ctx).
		Where(do.GenCodes{Id: in.Id, TenantId: tenantId}).
		Data(do.GenCodes{MasterColumns: gjson.New(string(columnsJson))}).
		Update()
	return err
}

type genConfigRow struct {
	MenuId        int64       `json:"menu_id"`
	TableName     string      `json:"table_name"`
	TableComment  string      `json:"table_comment"`
	ModuleName    string      `json:"module_name"`
	BusinessName  string      `json:"business_name"`
	SchemaName    string      `json:"schema_name"`
	GenType       int         `json:"gen_type"`
	Options       *gjson.Json `json:"options"`
	MasterColumns *gjson.Json `json:"master_columns"`
}

type generationArtifact struct {
	Name        string
	Template    string
	DisplayPath string
	OutputPath  string
}

type renderedGenerationArtifact struct {
	spec    generationArtifact
	content []byte
}

func (s *sGen) loadGenerationData(ctx context.Context, id int64) (genConfigRow, generator.TplDataV2, error) {
	var cfg genConfigRow
	tenantId := bizctx.TenantIDOrDefault(ctx)
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.GenCodes.Ctx(ctx).TX(tx).
			Fields("menu_id, table_name, table_comment, module_name, business_name, schema_name, gen_type, options, master_columns").
			Where(do.GenCodes{Id: id, TenantId: tenantId}).
			Scan(&cfg); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		return nil
	})
	if err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	if cfg.TableName == "" {
		return cfg, generator.TplDataV2{}, fmt.Errorf("生成配置不存在")
	}
	if err := validateGenerationType(cfg.GenType); err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	if cfg.Options == nil {
		return cfg, generator.TplDataV2{}, newGenParamErrorf("生成选项不完整")
	}
	parsedOptions, err := parseGenOptions(cfg.Options.String())
	if err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	// 回收站恢复或早期保存的配置也要在生成前按同样的规则校验，再按真实表结构重算字段标识符和类型。
	if err := validateGenNames(cfg.ModuleName, cfg.TableName); err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	if err := validateGenDisplayText("表注释", cfg.TableComment); err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	if err := validateGenOptionsText(parsedOptions); err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	rawColumns := "[]"
	if cfg.MasterColumns != nil {
		rawColumns = cfg.MasterColumns.String()
	}
	configured, err := parseGenColumns(rawColumns)
	if err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	tableInfo, err := genTableColumns(ctx, cfg.SchemaName, cfg.TableName)
	if err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	reconciled, err := reconcileGenColumns(configured, tableInfo.Columns)
	if err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	columns, err := json.Marshal(reconciled)
	if err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	data, err := generator.BuildTplDataV2(
		cfg.TableName,
		cfg.ModuleName,
		cfg.TableComment,
		cfg.SchemaName,
		cfg.GenType,
		parsedOptions.String(),
		string(columns),
	)
	return cfg, data, err
}

func parseGenOptions(raw string) (*gjson.Json, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &fields); err != nil || fields == nil {
		return nil, newGenParamErrorf("生成选项必须是 JSON 对象")
	}
	var tree genTreeOptions
	if value, ok := fields["tree"]; !ok || json.Unmarshal(value, &tree) != nil || tree.TitleColumn == nil || tree.StyleType == nil || (*tree.StyleType != 1 && *tree.StyleType != 2) {
		return nil, newGenParamErrorf("生成选项 tree 不完整")
	}
	for _, name := range []string{"headOps", "columnOps", "autoOps"} {
		value, ok := fields[name]
		var items []string
		if !ok || json.Unmarshal(value, &items) != nil || items == nil {
			return nil, newGenParamErrorf("生成选项 %s 必须是字符串数组", name)
		}
	}
	var menu genMenuOptions
	if value, ok := fields["menu"]; !ok || json.Unmarshal(value, &menu) != nil || menu.Pid == nil || menu.Icon == nil || menu.Name == nil || menu.Sort == nil {
		return nil, newGenParamErrorf("生成选项 menu 不完整")
	}
	var preset genPresetStepOptions
	if value, ok := fields["presetStep"]; !ok || json.Unmarshal(value, &preset) != nil || preset.FormGridCols == nil || *preset.FormGridCols < 1 || *preset.FormGridCols > 4 {
		return nil, newGenParamErrorf("生成选项 presetStep 不完整")
	}
	return gjson.New(raw), nil
}

func validateGenerationType(genType int) error {
	if genType != consts.GenTypeCrud {
		return newGenParamErrorf("当前仅支持增删改查列表代码生成")
	}
	return nil
}

func generationArtifacts(data generator.TplDataV2) []generationArtifact {
	serverRoot := generatorServerRoot()
	tplBase := filepath.Join(serverRoot, "hack", "cli", "tpl")
	frontendBase := filepath.Join(serverRoot, "..", "web-antd-vogo", "src")
	frontendDisplay := filepath.Join("apps", "web-antd-vogo", "src")
	return []generationArtifact{
		{Name: "api.go", Template: filepath.Join(tplBase, "go", "api.tpl"), DisplayPath: filepath.Join("apps", "server", "api", "admin", data.ModulePath, data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "api", "admin", data.ModulePath, data.ShortTable+".go")},
		{Name: "model.go", Template: filepath.Join(tplBase, "go", "model.tpl"), DisplayPath: filepath.Join("apps", "server", "internal", "model", "generated_"+data.ModulePath+"_"+data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "internal", "model", "generated_"+data.ModulePath+"_"+data.ShortTable+".go")},
		{Name: "service.go", Template: filepath.Join(tplBase, "go", "service.tpl"), DisplayPath: filepath.Join("apps", "server", "internal", "service", data.ModulePath, "generated_"+data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "internal", "service", data.ModulePath, "generated_"+data.ShortTable+".go")},
		{Name: "controller.go", Template: filepath.Join(tplBase, "go", "controller.tpl"), DisplayPath: filepath.Join("apps", "server", "internal", "controller", "admin", "generated_"+data.ModulePath+"_"+data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "internal", "controller", "admin", "generated_"+data.ModulePath+"_"+data.ShortTable+".go")},
		{Name: "api.ts", Template: filepath.Join(tplBase, "frontend", "antd", "api.ts.tpl"), DisplayPath: filepath.Join(frontendDisplay, "api", data.ModulePath, data.ShortTable+".ts"), OutputPath: filepath.Join(frontendBase, "api", data.ModulePath, data.ShortTable+".ts")},
		{Name: "index.vue", Template: filepath.Join(tplBase, "frontend", "antd", "index.vue.tpl"), DisplayPath: filepath.Join(frontendDisplay, "views", data.ModulePath, data.ShortTable, "index.vue"), OutputPath: filepath.Join(frontendBase, "views", data.ModulePath, data.ShortTable, "index.vue")},
		{Name: "edit.vue", Template: filepath.Join(tplBase, "frontend", "antd", "edit.vue.tpl"), DisplayPath: filepath.Join(frontendDisplay, "views", data.ModulePath, data.ShortTable, "edit.vue"), OutputPath: filepath.Join(frontendBase, "views", data.ModulePath, data.ShortTable, "edit.vue")},
	}
}

func generatorServerRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func renderGenerationArtifacts(data generator.TplDataV2) ([]renderedGenerationArtifact, error) {
	specs := generationArtifacts(data)
	if err := validateArtifactPaths(specs); err != nil {
		return nil, err
	}
	result := make([]renderedGenerationArtifact, 0, len(specs))
	for _, spec := range specs {
		content, err := generator.RenderTemplateToString(spec.Template, data)
		if err != nil {
			return nil, err
		}
		bytes := []byte(content)
		if filepath.Ext(spec.OutputPath) == ".go" {
			bytes, err = format.Source(bytes)
			if err != nil {
				return nil, fmt.Errorf("格式化生成文件 %s 失败: %w", spec.DisplayPath, err)
			}
		}
		result = append(result, renderedGenerationArtifact{spec: spec, content: bytes})
	}
	return result, nil
}

func (s *sGen) Preview(ctx context.Context, id int64) (*model.GenPreviewOutput, error) {
	_, data, err := s.loadGenerationData(ctx, id)
	if err != nil {
		return nil, err
	}
	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		return nil, err
	}
	files := make([]model.GenPreviewFile, 0, len(artifacts))
	for _, artifact := range artifacts {
		files = append(files, model.GenPreviewFile{
			Name:    artifact.spec.Name,
			Path:    artifact.spec.DisplayPath,
			Content: string(artifact.content),
		})
	}
	return &model.GenPreviewOutput{Files: files}, nil
}

func (s *sGen) Execute(ctx context.Context, id int64) (*model.GenExecuteOutput, error) {
	cfg, data, err := s.loadGenerationData(ctx, id)
	if err != nil {
		return nil, err
	}
	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		return nil, err
	}
	forcedCover := generationOptionEnabled(data.Options, "forcedCover")
	for _, artifact := range artifacts {
		if _, err := os.Stat(artifact.spec.OutputPath); err == nil {
			if !forcedCover {
				return nil, newGenParamErrorf("目标文件已存在: %s；勾选强制覆盖后重试", artifact.spec.DisplayPath)
			}
			if err := ensureGeneratedFileOverwritable(artifact.spec.OutputPath, artifact.spec.DisplayPath); err != nil {
				return nil, err
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}

	if generationOptionEnabled(data.Options, "runDao") {
		cmd := exec.CommandContext(ctx, "gf", "gen", "dao")
		cmd.Dir = generatorServerRoot()
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("执行 gf gen dao 失败: %w", err)
		}
	}
	daoPath := filepath.Join(generatorServerRoot(), "internal", "dao", cfg.TableName+".go")
	if _, err := os.Stat(daoPath); err != nil {
		if os.IsNotExist(err) {
			return nil, missingDAOError(cfg.TableName)
		}
		return nil, err
	}

	generatedFiles := make([]string, 0, len(artifacts))
	for _, artifact := range artifacts {
		if err := os.MkdirAll(filepath.Dir(artifact.spec.OutputPath), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(artifact.spec.OutputPath, artifact.content, 0o644); err != nil {
			return nil, err
		}
		generatedFiles = append(generatedFiles, artifact.spec.DisplayPath)
	}
	if err := s.finalizeGenerationInNewTenantTransaction(ctx, id, cfg.MenuId, data); err != nil {
		return nil, err
	}
	return &model.GenExecuteOutput{Files: generatedFiles}, nil
}

func (s *sGen) finalizeGenerationInNewTenantTransaction(ctx context.Context, id, menuId int64, data generator.TplDataV2) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithNewTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		generatedMenuId, err := ensureGeneratedMenuTx(ctx, tx, tenantId, userId, data, menuId)
		if err != nil {
			return err
		}
		_, err = dao.GenCodes.Ctx(ctx).TX(tx).
			Where(do.GenCodes{Id: id, TenantId: tenantId}).
			Data(do.GenCodes{GenStatus: 1, MenuId: generatedMenuId}).
			Update()
		return err
	})
}

func generationOptionEnabled(options map[string]interface{}, name string) bool {
	values, ok := options["autoOps"].([]interface{})
	if !ok {
		if typed, typedOK := options["autoOps"].([]string); typedOK {
			for _, value := range typed {
				if value == name {
					return true
				}
			}
		}
		return false
	}
	for _, value := range values {
		if gconv.String(value) == name {
			return true
		}
	}
	return false
}

// generatedMenuTypeButton 是 admin_menu 的按钮类型；生成的页面挂在目录或页面下，不能挂在按钮下。
const generatedMenuTypeButton = 3

// ensureGeneratedMenuTx 登记生成的页面菜单和按钮，返回页面菜单 ID。只更新这份配置以前登记的菜单（menuId）和它下面的按钮：
// 名称、路由或权限码已被其他菜单占用时拒绝，不能借生成改写、移动或重新启用别的菜单和权限码；上级菜单不能是按钮，
// 也不能是本菜单或它的下级。
func ensureGeneratedMenuTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, data generator.TplDataV2, menuId int64) (int64, error) {
	menuOptions, _ := data.Options["menu"].(map[string]interface{})
	pid := gconv.Int64(menuOptions["pid"])
	title := strings.TrimSpace(gconv.String(menuOptions["name"]))
	if title == "" {
		title = data.Comment
	}
	if title == "" {
		title = data.EntityName
	}
	icon := strings.TrimSpace(gconv.String(menuOptions["icon"]))
	sort := gconv.Int(menuOptions["sort"])
	name := data.EntityName + "Management"
	path := "/" + data.ModulePath + "/" + data.ShortTable
	component := "#/views/" + data.ModulePath + "/" + data.ShortTable + "/index.vue"

	if menuId > 0 {
		count, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{Id: menuId, TenantId: tenantId}).Count()
		if err != nil {
			return 0, err
		}
		if count == 0 {
			menuId = 0
		}
	}

	level := 1
	treePath := "0/"
	if pid > 0 {
		var parent struct {
			Id       int64  `json:"id"`
			Type     int    `json:"type"`
			Level    int    `json:"level"`
			TreePath string `json:"tree_path"`
		}
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Fields("id, type, level, tree_path").
			Where(do.AdminMenu{Id: pid, TenantId: tenantId}).
			Scan(&parent); err != nil && !dbmodel.IsNoRows(err) {
			return 0, err
		}
		if parent.Id == 0 {
			return 0, newGenParamErrorf("生成菜单的上级菜单不存在")
		}
		if parent.Type == generatedMenuTypeButton {
			return 0, newGenParamErrorf("生成菜单的上级菜单不能是按钮")
		}
		if menuId > 0 && (pid == menuId || strings.Contains("/"+parent.TreePath, fmt.Sprintf("/%d/", menuId))) {
			return 0, newGenParamErrorf("生成菜单不能挂在它自己或它的下级菜单下")
		}
		level = parent.Level + 1
		treePath = fmt.Sprintf("%s%d/", parent.TreePath, pid)
	}

	conflict, err := dao.AdminMenu.Ctx(ctx).TX(tx).
		Fields("id").
		Where(do.AdminMenu{TenantId: tenantId}).
		Where("name = ? OR path = ?", name, path).
		WhereNot("id", menuId).
		Value()
	if err != nil {
		return 0, err
	}
	if conflict.Int64() > 0 {
		return 0, newGenParamErrorf("菜单名称 %s 或路由 %s 已被其他菜单使用", name, path)
	}
	permissions := []struct {
		Name  string
		Title string
		Code  string
		Sort  int
	}{
		{Name: data.EntityName + "List", Title: "查看" + title, Code: data.ModulePath + ":" + data.ShortTable + ":list", Sort: 0},
		{Name: data.EntityName + "Add", Title: "新增" + title, Code: data.ModulePath + ":" + data.ShortTable + ":add", Sort: 1},
		{Name: data.EntityName + "Edit", Title: "编辑" + title, Code: data.ModulePath + ":" + data.ShortTable + ":edit", Sort: 2},
		{Name: data.EntityName + "Delete", Title: "删除" + title, Code: data.ModulePath + ":" + data.ShortTable + ":delete", Sort: 3},
	}
	if data.HasStatus {
		permissions = append(permissions, struct {
			Name  string
			Title string
			Code  string
			Sort  int
		}{Name: data.EntityName + "Status", Title: "修改" + title + "状态", Code: data.ModulePath + ":" + data.ShortTable + ":status", Sort: 4})
	}
	// 先检查全部按钮的权限码，再写入任何菜单：已被其他菜单使用的权限码一律拒绝。
	existingButtons := make(map[string]int64, len(permissions))
	for _, permission := range permissions {
		var existing struct {
			Id  int64 `json:"id"`
			Pid int64 `json:"pid"`
		}
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Fields("id, pid").
			Where(do.AdminMenu{TenantId: tenantId}).
			Where("auth_code", permission.Code).
			Scan(&existing); err != nil && !dbmodel.IsNoRows(err) {
			return 0, err
		}
		if existing.Id > 0 && (menuId == 0 || existing.Pid != menuId) {
			return 0, newGenParamErrorf("权限码 %s 已被其他菜单使用", permission.Code)
		}
		existingButtons[permission.Code] = existing.Id
	}
	menuData := do.AdminMenu{
		Pid: pid, Level: level, TreePath: treePath, Name: name, Title: title,
		Path: path, Component: component, Icon: icon, Type: 2, Status: 1, Sort: sort,
	}
	if menuId == 0 {
		menuId = utility.GenID()
		menuData.Id = menuId
		menuData.TenantId = tenantId
		menuData.CreatedBy = userId
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(menuData).Insert(); err != nil {
			return 0, err
		}
	} else {
		menuData.UpdatedBy = userId
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Where(do.AdminMenu{Id: menuId, TenantId: tenantId}).
			Data(menuData).
			Update(); err != nil {
			return 0, err
		}
	}

	buttonTreePath := fmt.Sprintf("%s%d/", treePath, menuId)
	menuIds := []int64{menuId}
	for _, permission := range permissions {
		buttonId := existingButtons[permission.Code]
		buttonData := do.AdminMenu{
			Pid: menuId, Level: level + 1, TreePath: buttonTreePath, Name: permission.Name,
			Title: permission.Title, Type: generatedMenuTypeButton, AuthCode: permission.Code, Status: 1, Sort: permission.Sort,
		}
		if buttonId == 0 {
			buttonId = utility.GenID()
			buttonData.Id = buttonId
			buttonData.TenantId = tenantId
			buttonData.CreatedBy = userId
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(buttonData).Insert(); err != nil {
				return 0, err
			}
		} else {
			buttonData.UpdatedBy = userId
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).
				Where(do.AdminMenu{Id: buttonId, TenantId: tenantId}).
				Data(buttonData).
				Update(); err != nil {
				return 0, err
			}
		}
		menuIds = append(menuIds, buttonId)
	}

	roleValues, err := dao.AdminRole.Ctx(ctx).TX(tx).
		Fields("id").
		Where(do.AdminRole{TenantId: tenantId, Code: consts.RoleCodePlatformSuperAdmin}).
		Array()
	if err != nil {
		return 0, err
	}
	for _, roleValue := range roleValues {
		for _, id := range menuIds {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{
				Id: utility.GenID(), TenantId: tenantId, RoleId: roleValue.Int64(), MenuId: id,
			}).InsertIgnore(); err != nil {
				return 0, err
			}
		}
	}
	return menuId, nil
}

// Selects 获取选项数据
func (s *sGen) Selects(ctx context.Context) (*model.GenSelectsOutput, error) {
	res := &model.GenSelectsOutput{}

	// 生成类型
	for k, v := range consts.GenTypeNameMap {
		res.GenTypes = append(res.GenTypes, model.GenSelectOption{Value: k, Label: v})
	}

	// 表单组件
	for k, v := range consts.FormModeMap {
		res.FormModes = append(res.FormModes, model.GenSelectOption{Value: k, Label: v})
	}

	// 表单验证
	for k, v := range consts.FormRoleMap {
		res.FormRoles = append(res.FormRoles, model.GenSelectOption{Value: k, Label: v})
	}

	// 查询方式
	for k, v := range consts.WhereModeMap {
		res.QueryWheres = append(res.QueryWheres, model.GenSelectOption{Value: k, Label: v})
	}

	// 表格对齐
	for k, v := range consts.TableAlignMap {
		res.TableAligns = append(res.TableAligns, model.GenSelectOption{Value: k, Label: v})
	}

	// 字典类型（从数据库查询）
	type dictRow struct {
		DictType string `json:"dict_type"`
		DictName string `json:"dict_name"`
	}
	var dicts []dictRow
	_ = dao.SysDictType.Ctx(ctx).
		Fields("type AS dict_type, name AS dict_name").
		Where(do.SysDictType{Status: 1}).
		Order("id ASC").
		Scan(&dicts)
	for _, d := range dicts {
		res.DictTypes = append(res.DictTypes, model.GenSelectOption{Value: d.DictType, Label: d.DictName})
	}
	if res.DictTypes == nil {
		res.DictTypes = []model.GenSelectOption{}
	}

	return res, nil
}

// contains 简单的字符串包含检查（不区分大小写）
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr ||
		len(substr) == 0 ||
		(func() bool {
			for i := 0; i <= len(s)-len(substr); i++ {
				if equalFold(s[i:i+len(substr)], substr) {
					return true
				}
			}
			return false
		})())
}

// equalFold 简单的大小写不敏感比较
func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 32
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 32
		}
		if ca != cb {
			return false
		}
	}
	return true
}
