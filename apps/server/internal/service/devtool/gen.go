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

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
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
		JOIN pg_namespace n ON n.nspname = t.table_schema
		JOIN pg_class c ON c.relnamespace = n.oid AND c.relname = t.table_name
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
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "var_name ILIKE ?"), pgmodel.LikeContains(in.VarName))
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
		Order(listfilter.Order(ctx, "gen", "", "id DESC")).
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
	if err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if result.Id == 0 {
		return nil, newGenParamError("devtool.config_not_found")
	}
	if result.Options == nil {
		return nil, newGenParamError("devtool.options_incomplete")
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
	if err := validateGenDisplayText("devtool.label_table_comment", in.TableComment); err != nil {
		return nil, err
	}
	// 新建时如果没有提供字段配置，自动推断
	if in.Id == 0 && (in.MasterColumns == "" || in.MasterColumns == "[]") {
		tableInfo, err := genTableColumns(ctx, in.SchemaName, in.TableName)
		if err == nil && len(tableInfo.Columns) > 0 {
			columns := InferColumns(in.TableName, tableInfo.Columns, in.GenType)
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
	// 引用候选列没指定「引用的表」时按推断补上并存进配置，推断不出或父表不允许时拒绝，报出列名。
	if columns, err = resolveGenReferences(in.TableName, columns, nil); err != nil {
		return nil, err
	}
	if in.MasterColumns, err = withGenReferenceTables(in.MasterColumns, columns); err != nil {
		return nil, err
	}
	// 生成的菜单和按钮要写进 admin_menu：名称由表名拼成，标题是菜单名称（没填时是表注释）加按钮文字，保存时就按请求语言检查长度。
	menuData, err := generator.BuildTplData(in.TableName, in.ModuleName, in.TableComment, in.SchemaName, in.GenType, options.String(), in.MasterColumns)
	if err != nil {
		return nil, err
	}
	if err := validateGeneratedMenu(ctx, menuData); err != nil {
		return nil, err
	}
	if err := validateGenQueryModes(menuData); err != nil {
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

	id := snowflake.GenID()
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
	if err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if cfg.TableName == "" {
		return newGenParamError("devtool.record_not_found")
	}

	// 解析数据库表结构
	tableInfo, err := genTableColumns(ctx, cfg.SchemaName, cfg.TableName)
	if err != nil {
		return fmt.Errorf("解析表结构失败: %w", err)
	}

	var newColumns []map[string]interface{}
	if in.Reset {
		// 重置模式：全部重新推断
		newColumns = InferColumns(cfg.TableName, tableInfo.Columns, cfg.GenType)
	} else {
		// 合并模式：保留用户配置，更新数据库元数据
		var existing []map[string]interface{}
		if cfg.MasterColumns != nil {
			_ = cfg.MasterColumns.Scan(&existing)
		}
		newColumns = SyncColumns(cfg.TableName, existing, tableInfo.Columns, cfg.GenType)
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
	// Language 不为空时是模块在这种语言下的翻译表：不按模板渲染，合并进已有文件，不整个覆盖。Web 为 false 时是后端翻译表
	// （生成的接口用到的字段提示），为 true 时是前端语言包（生成的页面用到的表名和字段名）。
	Language i18n.Lang
	Web      bool
	// Registry 不为空时是多个模块共用的登记表（见 gen_registries.go），同样合并写入、只替换这个模块的那一项。
	Registry generationRegistry
}

// merged 报告这个文件是否合并写入已有文件：翻译表、前端语言包和共用登记表都只替换本模块的内容，不整个覆盖，也不带生成标记。
func (a generationArtifact) merged() bool {
	return a.Language != "" || a.Registry != ""
}

type renderedGenerationArtifact struct {
	spec    generationArtifact
	content []byte
}

func (s *sGen) loadGenerationData(ctx context.Context, id int64) (genConfigRow, generator.TplData, error) {
	var cfg genConfigRow
	tenantId := bizctx.TenantIDOrDefault(ctx)
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.GenCodes.Ctx(ctx).TX(tx).
			Fields("menu_id, table_name, table_comment, module_name, business_name, schema_name, gen_type, options, master_columns").
			Where(do.GenCodes{Id: id, TenantId: tenantId}).
			Scan(&cfg); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		return nil
	})
	if err != nil {
		return cfg, generator.TplData{}, err
	}
	if cfg.TableName == "" {
		return cfg, generator.TplData{}, newGenParamError("devtool.config_not_found")
	}
	data, err := buildGenerationData(ctx, cfg, genTableColumns)
	if err != nil {
		return cfg, generator.TplData{}, err
	}
	// 表本身（建表语句、RLS、租户隔离策略、索引）生成器写不了，按初始化 SQL 和数据库目录核对，不合规就不预览、不生成。
	if err := validateGenTableSetup(ctx, cfg.SchemaName, cfg.TableName); err != nil {
		return cfg, generator.TplData{}, err
	}
	return cfg, data, nil
}

// genTableReader 读一张表的结构；生成时是 genTableColumns（应用的连接池），测试换成假连接。
type genTableReader func(ctx context.Context, schema, table string) (*parser.TableInfo, error)

// buildGenerationData 校验生成配置、按真实表结构重算字段，得到渲染模板的数据；预览和执行生成都经过这里，出错时不渲染、不写文件。
func buildGenerationData(ctx context.Context, cfg genConfigRow, readTable genTableReader) (generator.TplData, error) {
	if err := validateGenerationType(cfg.GenType); err != nil {
		return generator.TplData{}, err
	}
	if cfg.Options == nil {
		return generator.TplData{}, newGenParamError("devtool.options_incomplete")
	}
	parsedOptions, err := parseGenOptions(cfg.Options.String())
	if err != nil {
		return generator.TplData{}, err
	}
	// 回收站恢复或早期保存的配置也要在生成前按同样的规则校验，再按真实表结构重算字段标识符和类型。
	if err := validateGenNames(cfg.ModuleName, cfg.TableName); err != nil {
		return generator.TplData{}, err
	}
	if err := validateGenDisplayText("devtool.label_table_comment", cfg.TableComment); err != nil {
		return generator.TplData{}, err
	}
	if err := validateGenOptionsText(parsedOptions); err != nil {
		return generator.TplData{}, err
	}
	rawColumns := "[]"
	if cfg.MasterColumns != nil {
		rawColumns = cfg.MasterColumns.String()
	}
	configured, err := parseGenColumns(rawColumns)
	if err != nil {
		return generator.TplData{}, err
	}
	tableInfo, err := readTable(ctx, cfg.SchemaName, cfg.TableName)
	if err != nil {
		return generator.TplData{}, err
	}
	if err := validateGenPrimaryKey(cfg.TableName, tableInfo.Columns); err != nil {
		return generator.TplData{}, err
	}
	if err := validateGenStandardColumns(cfg.TableName, tableInfo.Columns); err != nil {
		return generator.TplData{}, err
	}
	reconciled, err := reconcileGenColumns(configured, tableInfo.Columns)
	if err != nil {
		return generator.TplData{}, err
	}
	// 按真实表结构再确定一次引用列：类型或列名可能在保存配置后改过，表里新加的引用候选列不在配置里时也拒绝。
	if reconciled, err = resolveGenReferences(cfg.TableName, reconciled, tableInfo.Columns); err != nil {
		return generator.TplData{}, err
	}
	columns, err := json.Marshal(reconciled)
	if err != nil {
		return generator.TplData{}, err
	}
	data, err := generator.BuildTplData(
		cfg.TableName,
		cfg.ModuleName,
		cfg.TableComment,
		cfg.SchemaName,
		cfg.GenType,
		parsedOptions.String(),
		string(columns),
	)
	if err != nil {
		return generator.TplData{}, err
	}
	if err := validateGenQueryModes(data); err != nil {
		return generator.TplData{}, err
	}
	return data, nil
}

func parseGenOptions(raw string) (*gjson.Json, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &fields); err != nil || fields == nil {
		return nil, newGenParamError("devtool.options_not_object")
	}
	var tree genTreeOptions
	if value, ok := fields["tree"]; !ok || json.Unmarshal(value, &tree) != nil || tree.TitleColumn == nil || tree.StyleType == nil || (*tree.StyleType != 1 && *tree.StyleType != 2) {
		return nil, newGenParamError("devtool.options_tree_incomplete")
	}
	for _, name := range []string{"headOps", "columnOps", "autoOps"} {
		value, ok := fields[name]
		var items []string
		if !ok || json.Unmarshal(value, &items) != nil || items == nil {
			return nil, newGenParamError("devtool.option_string_array", i18n.Params{"name": name})
		}
	}
	var menu genMenuOptions
	if value, ok := fields["menu"]; !ok || json.Unmarshal(value, &menu) != nil || menu.Pid == nil || menu.Icon == nil || menu.Name == nil {
		return nil, newGenParamError("devtool.options_menu_incomplete")
	}
	var preset genPresetStepOptions
	if value, ok := fields["presetStep"]; !ok || json.Unmarshal(value, &preset) != nil || preset.FormGridCols == nil || *preset.FormGridCols < 1 || *preset.FormGridCols > 4 {
		return nil, newGenParamError("devtool.options_preset_step_incomplete")
	}
	return gjson.New(raw), nil
}

func validateGenerationType(genType int) error {
	if genType != consts.GenTypeCrud {
		return newGenParamError("devtool.only_crud_supported")
	}
	return nil
}

func generationArtifacts(data generator.TplData) []generationArtifact {
	serverRoot := generatorServerRoot()
	tplBase := filepath.Join(serverRoot, "internal", "service", "devtool", "tpl")
	frontendBase := filepath.Join(serverRoot, "..", "web-antd-vogo", "src")
	frontendDisplay := filepath.Join("apps", "web-antd-vogo", "src")
	artifacts := []generationArtifact{
		{Name: "api.go", Template: filepath.Join(tplBase, "go", "api.tpl"), DisplayPath: filepath.Join("apps", "server", "api", "admin", data.ModulePath, data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "api", "admin", data.ModulePath, data.ShortTable+".go")},
		{Name: "model.go", Template: filepath.Join(tplBase, "go", "model.tpl"), DisplayPath: filepath.Join("apps", "server", "internal", "model", "generated_"+data.ModulePath+"_"+data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "internal", "model", "generated_"+data.ModulePath+"_"+data.ShortTable+".go")},
		{Name: "service.go", Template: filepath.Join(tplBase, "go", "service.tpl"), DisplayPath: filepath.Join("apps", "server", "internal", "service", data.ModulePath, "generated_"+data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "internal", "service", data.ModulePath, "generated_"+data.ShortTable+".go")},
		{Name: "controller.go", Template: filepath.Join(tplBase, "go", "controller.tpl"), DisplayPath: filepath.Join("apps", "server", "internal", "controller", "admin", "generated_"+data.ModulePath+"_"+data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "internal", "controller", "admin", "generated_"+data.ModulePath+"_"+data.ShortTable+".go")},
		{Name: "api.ts", Template: filepath.Join(tplBase, "frontend", "api.ts.tpl"), DisplayPath: filepath.Join(frontendDisplay, "api", data.ModulePath, data.ShortTable+".ts"), OutputPath: filepath.Join(frontendBase, "api", data.ModulePath, data.ShortTable+".ts")},
		{Name: "index.vue", Template: filepath.Join(tplBase, "frontend", "index.vue.tpl"), DisplayPath: filepath.Join(frontendDisplay, "views", data.ModulePath, data.ShortTable, "index.vue"), OutputPath: filepath.Join(frontendBase, "views", data.ModulePath, data.ShortTable, "index.vue")},
		{Name: "edit.vue", Template: filepath.Join(tplBase, "frontend", "edit.vue.tpl"), DisplayPath: filepath.Join(frontendDisplay, "views", data.ModulePath, data.ShortTable, "edit.vue"), OutputPath: filepath.Join(frontendBase, "views", data.ModulePath, data.ShortTable, "edit.vue")},
	}
	// 生成的接口校验提示写编码，文案登记在模块的翻译表（领域名即模块名）；生成的页面用 $t，表名和字段名登记在模块的
	// 前端语言包（命名空间即模块名）。
	for _, lang := range i18n.Languages {
		file := filepath.Join(string(lang), data.ModulePath+".json")
		artifacts = append(artifacts, generationArtifact{
			Name:        "server/" + filepath.ToSlash(file),
			DisplayPath: filepath.Join("apps", "server", "internal", "library", "i18n", "locales", file),
			OutputPath:  filepath.Join(generatorLocaleRoot(serverRoot), file),
			Language:    lang,
		})
	}
	for _, lang := range i18n.Languages {
		file := filepath.Join(string(lang), data.ModulePath+".json")
		artifacts = append(artifacts, generationArtifact{
			Name:        "web/" + filepath.ToSlash(file),
			DisplayPath: filepath.Join(frontendDisplay, "locales", "langs", file),
			OutputPath:  filepath.Join(generatorWebLocaleRoot(serverRoot), file),
			Language:    lang,
			Web:         true,
		})
	}
	return append(artifacts, registryArtifacts(serverRoot)...)
}

// generatorLocaleRoot 是后端翻译表目录，生成的模块在这里登记字段提示的中英文文案。
func generatorLocaleRoot(serverRoot string) string {
	return filepath.Join(serverRoot, "internal", "library", "i18n", "locales")
}

func generatorServerRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func renderGenerationArtifacts(data generator.TplData) ([]renderedGenerationArtifact, error) {
	specs := generationArtifacts(data)
	if err := validateArtifactPaths(specs); err != nil {
		return nil, err
	}
	result := make([]renderedGenerationArtifact, 0, len(specs))
	for _, spec := range specs {
		if spec.merged() {
			merged, err := mergeGeneratedCatalog(spec, data)
			if err != nil {
				return nil, err
			}
			if merged != nil {
				result = append(result, renderedGenerationArtifact{spec: spec, content: merged})
			}
			continue
		}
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

// mergeGeneratedCatalog 返回合并了这张表内容的翻译表、前端语言包或共用登记表；文件不存在且没有要登记的内容时返回 nil。
func mergeGeneratedCatalog(spec generationArtifact, data generator.TplData) ([]byte, error) {
	if spec.Registry != "" {
		return mergeGeneratedRegistry(spec, data)
	}
	if spec.Web {
		return mergeGeneratedWebTexts(spec.OutputPath, generator.WebTextPrefix(data.ShortTable), generator.WebTexts(data)[spec.Language])
	}
	return mergeGeneratedTexts(spec.OutputPath, generator.TextKeyPrefix(data.ModulePath, data.ShortTable), generator.FieldTexts(data)[spec.Language])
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
	// 写文件之前检查菜单和按钮的长度：按钮标题按这次请求的语言生成，保存时的语言可能不同。
	if err := validateGeneratedMenu(ctx, data); err != nil {
		return nil, err
	}
	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		return nil, err
	}
	forcedCover := generationOptionEnabled(data.Options, "forcedCover")
	for _, artifact := range artifacts {
		if artifact.spec.merged() {
			// 翻译表、前端语言包和共用登记表是合并写入，已有文件里其他表、手写的内容都保留。
			continue
		}
		if _, err := os.Stat(artifact.spec.OutputPath); err == nil {
			if !forcedCover {
				return nil, newGenParamError("devtool.target_exists", i18n.Params{"path": artifact.spec.DisplayPath})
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

func (s *sGen) finalizeGenerationInNewTenantTransaction(ctx context.Context, id, menuId int64, data generator.TplData) error {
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
func ensureGeneratedMenuTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, data generator.TplData, menuId int64) (int64, error) {
	menuOptions, _ := data.Options["menu"].(map[string]interface{})
	pid := gconv.Int64(menuOptions["pid"])
	title := generatedMenuTitle(data)
	icon := strings.TrimSpace(gconv.String(menuOptions["icon"]))
	if err := pgmodel.LockTreeChange(ctx, tx, tenantId, "admin_menu"); err != nil {
		return 0, err
	}
	name := generatedMenuName(data)
	path := "/" + data.ModulePath + "/" + data.ShortTable
	component := "#/views/" + data.ModulePath + "/" + data.ShortTable + "/index.vue"

	// 新菜单或调整上级时追加到目标组末尾。重新生成不能覆盖在菜单管理里调整过的顺序。
	appendMenu := menuId == 0
	if menuId > 0 {
		row, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{Id: menuId, TenantId: tenantId}).Fields("pid").One()
		if err != nil && !pgmodel.IsNoRows(err) {
			return 0, err
		}
		if len(row) == 0 {
			menuId = 0
		}
		appendMenu = menuId == 0 || row["pid"].Int64() != pid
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
			Scan(&parent); err != nil && !pgmodel.IsNoRows(err) {
			return 0, err
		}
		if parent.Id == 0 {
			return 0, newGenParamError("devtool.parent_menu_not_found")
		}
		if parent.Type == generatedMenuTypeButton {
			return 0, newGenParamError("devtool.parent_menu_is_button")
		}
		if menuId > 0 && (pid == menuId || strings.Contains("/"+parent.TreePath, fmt.Sprintf("/%d/", menuId))) {
			return 0, newGenParamError("devtool.parent_menu_cycle")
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
		return 0, newGenParamError("devtool.menu_conflict", i18n.Params{"name": name, "path": path})
	}
	permissions := generatedMenuButtons(ctx, data, title)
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
			Scan(&existing); err != nil && !pgmodel.IsNoRows(err) {
			return 0, err
		}
		if existing.Id > 0 && (menuId == 0 || existing.Pid != menuId) {
			return 0, newGenParamError("devtool.permission_conflict", i18n.Params{"code": permission.Code})
		}
		existingButtons[permission.Code] = existing.Id
	}
	position, err := pgmodel.ManualOrder(dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId, Pid: pid}), nil, appendMenu, 0)
	if err != nil {
		return 0, err
	}
	menuData := do.AdminMenu{
		Pid: pid, Level: level, TreePath: treePath, Name: name, Title: title,
		Path: path, Component: component, Icon: icon, Type: 2, Status: 1, Sort: position,
	}
	if menuId == 0 {
		menuId = snowflake.GenID()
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
			Title: permission.Title, Type: generatedMenuTypeButton, AuthCode: permission.Code, Status: 1,
		}
		if buttonId == 0 {
			buttonId = snowflake.GenID()
			buttonData.Id = buttonId
			buttonData.Sort = permission.Sort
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
				Id: snowflake.GenID(), TenantId: tenantId, RoleId: roleValue.Int64(), MenuId: id,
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
		res.GenTypes = append(res.GenTypes, model.GenSelectOption{Value: k, Label: i18n.T(ctx, v, nil)})
	}

	// 表单组件
	for k, v := range consts.FormModeMap {
		res.FormModes = append(res.FormModes, model.GenSelectOption{Value: k, Label: i18n.T(ctx, v, nil)})
	}

	// 表单验证
	for k, v := range consts.FormRoleMap {
		res.FormRoles = append(res.FormRoles, model.GenSelectOption{Value: k, Label: i18n.T(ctx, v, nil)})
	}

	// 查询方式
	for k, v := range consts.WhereModeMap {
		res.QueryWheres = append(res.QueryWheres, model.GenSelectOption{Value: k, Label: v})
	}

	// 表格对齐
	for k, v := range consts.TableAlignMap {
		res.TableAligns = append(res.TableAligns, model.GenSelectOption{Value: k, Label: i18n.T(ctx, v, nil)})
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

	// 引用的表（字段配置的「引用的表」）
	refTables, err := genReferenceTableOptions(ctx)
	if err != nil {
		return nil, err
	}
	res.RefTables = refTables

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
