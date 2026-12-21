package devtool

import (
	"context"
	"encoding/json"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/service/devtool/parser"
)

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

func (s *Service) loadGenerationData(ctx context.Context, id int64) (genConfigRow, generator.TplData, error) {
	var cfg genConfigRow
	tenantId := bizctx.TenantIDOrDefault(ctx)
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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
	if err := validateGenStructure(cfg.TableName, tableInfo.Columns); err != nil {
		return generator.TplData{}, err
	}
	reconciled, err := prepareGenColumns(cfg.TableName, cfg.GenType, parsedOptions, configured, tableInfo.Columns)
	if err != nil {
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
	if err := bindUniqueIndexes(&data, tableInfo.Columns); err != nil {
		return generator.TplData{}, err
	}
	if err := validateGenTemplate(data); err != nil {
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
	if value, ok := fields["tree"]; !ok || json.Unmarshal(value, &tree) != nil || tree.TitleColumn == nil || tree.PidColumn == nil {
		return nil, newGenParamError("devtool.options_tree_incomplete")
	}
	var ops []string
	if json.Unmarshal(fields["autoOps"], &ops) != nil || ops == nil {
		return nil, newGenParamError("devtool.option_string_array", i18n.Params{"name": "autoOps"})
	}
	for _, op := range ops {
		if op != "runDao" && op != "forcedCover" {
			return nil, newGenParamError("devtool.options_incomplete")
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
	type config struct {
		Tree         genTreeOptions       `json:"tree"`
		Menu         genMenuOptions       `json:"menu"`
		Preset       genPresetStepOptions `json:"presetStep"`
		AutoOps      []string             `json:"autoOps"`
		VisualFields []string             `json:"visualFields,omitempty"`
	}
	var parsed config
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&parsed) != nil || string(fields["visualFields"]) == "null" {
		return nil, newGenParamError("devtool.options_incomplete")
	}
	return gjson.New(raw), nil
}

func validateGenerationType(genType int) error {
	if genType != consts.GenTypeCrud && genType != consts.GenTypeTree {
		return newGenParamError("devtool.options_incomplete")
	}
	return nil
}

func generationArtifacts(data generator.TplData) []generationArtifact {
	serverRoot := generatorServerRoot()
	tplBase := filepath.Join(serverRoot, "internal", "service", "devtool", "tpl")
	frontendBase := filepath.Join(serverRoot, "..", "web-antd-vogo", "src")
	frontendDisplay := filepath.Join("apps", "web-antd-vogo", "src")
	artifacts := []generationArtifact{

		{Name: "model.go", Template: filepath.Join(tplBase, "go", "model.tpl"), DisplayPath: filepath.Join("apps", "server", "internal", "model", "generated_"+data.ModulePath+"_"+data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "internal", "model", "generated_"+data.ModulePath+"_"+data.ShortTable+".go")},
		{Name: "service.go", Template: filepath.Join(tplBase, "go", "service.tpl"), DisplayPath: filepath.Join("apps", "server", "internal", "service", data.ModulePath, "generated_"+data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "internal", "service", data.ModulePath, "generated_"+data.ShortTable+".go")},

		{Name: "api.ts", Template: filepath.Join(tplBase, "frontend", "api.ts.tpl"), DisplayPath: filepath.Join(frontendDisplay, "api", data.ModulePath, data.ShortTable+".ts"), OutputPath: filepath.Join(frontendBase, "api", data.ModulePath, data.ShortTable+".ts")},
		{Name: "index.vue", Template: filepath.Join(tplBase, "frontend", "index.vue.tpl"), DisplayPath: filepath.Join(frontendDisplay, "views", data.ModulePath, data.ShortTable, "index.vue"), OutputPath: filepath.Join(frontendBase, "views", data.ModulePath, data.ShortTable, "index.vue")},
		{Name: "edit.vue", Template: filepath.Join(tplBase, "frontend", "edit.vue.tpl"), DisplayPath: filepath.Join(frontendDisplay, "views", data.ModulePath, data.ShortTable, "edit.vue"), OutputPath: filepath.Join(frontendBase, "views", data.ModulePath, data.ShortTable, "edit.vue")},
	}

	apiDir := filepath.Join("api", "admin", data.ModulePath, data.ShortTable)
	ctrlDir := filepath.Join("internal", "controller", "admin", data.ModulePath, data.ShortTable)
	add := func(template, dir, file string) {
		rel := filepath.Join(dir, file+".go")
		artifacts = append(artifacts, generationArtifact{Name: template + ".go", Template: filepath.Join(tplBase, "go", template+".tpl"), DisplayPath: filepath.Join("apps", "server", rel), OutputPath: filepath.Join(serverRoot, rel)})
	}
	add("interface", apiDir, data.ShortTable)
	add("controller_new", ctrlDir, data.ShortTable+"_new")
	add("controller", ctrlDir, data.ShortTable)
	v1 := filepath.Join(apiDir, "v1")
	add("api", v1, data.ShortTable)
	for _, method := range []string{"create", "delete", "get_list", "get_one", "status", "update"} {
		if method == "status" && !data.HasStatus {
			continue
		}
		add("api_"+method, v1, data.ShortTable+"_"+method)
		add("controller_"+method, ctrlDir, data.ShortTable+"_v1_"+method)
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
				return nil, gerror.Wrapf(err, "格式化生成文件 %s 失败", spec.DisplayPath)
			}
		}
		result = append(result, renderedGenerationArtifact{spec: spec, content: bytes})
	}
	return result, nil
}

// mergeGeneratedCatalog 返回合并了这张表内容的翻译表、前端语言包或共用登记表；文件不存在且没有要登记的内容时返回 nil。
func mergeGeneratedCatalog(spec generationArtifact, data generator.TplData) ([]byte, error) {
	if spec.Registry == routerRegistry {
		return renderGeneratedRoutes(spec.OutputPath, data)
	}
	if spec.Registry != "" {
		return mergeGeneratedRegistry(spec, data)
	}
	if spec.Web {
		return mergeGeneratedWebTexts(spec.OutputPath, generator.WebTextPrefix(data.ShortTable), generator.WebTexts(data)[spec.Language])
	}
	return mergeGeneratedTexts(spec.OutputPath, generator.TextKeyPrefix(data.ModulePath, data.ShortTable), generator.FieldTexts(data)[spec.Language])
}

func (s *Service) Preview(ctx context.Context, id int64) (*model.GenPreviewOutput, error) {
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

// executeMu 让同一进程里的代码生成一次只跑一个：路由表、筛选目录、字段目录、导出权限、各语言文案这些共用的登记文件
// 都是先读出、合并后整体写回，两次生成同时执行时，后写的会把先写的那个模块的登记冲掉。代码生成只在开发环境用，
// 改的是本机源码目录，一个进程内串行就够了。
var executeMu sync.Mutex

func (s *Service) Execute(ctx context.Context, id int64) (*model.GenExecuteOutput, error) {
	executeMu.Lock()
	defer executeMu.Unlock()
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
			// GoFrame 接口文件必须逐字匹配 CLI，使用同目录下的生成标记确认归属。
			marker := artifact.spec.OutputPath
			if artifact.spec.Name == "interface.go" {
				marker = filepath.Join(filepath.Dir(marker), "v1", data.ShortTable+".go")
				if err := ensureGeneratedFileOverwritable(artifact.spec.OutputPath, artifact.spec.DisplayPath); err != nil {
					content, readErr := os.ReadFile(artifact.spec.OutputPath)
					if readErr != nil || !strings.HasPrefix(string(content), goFrameInterfaceHeader) {
						return nil, err
					}
				}
			}
			if err := ensureGeneratedFileOverwritable(marker, artifact.spec.DisplayPath); err != nil {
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
			return nil, gerror.Wrap(err, "执行 gf gen dao 失败")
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

func (s *Service) finalizeGenerationInNewTenantTransaction(ctx context.Context, id, menuId int64, data generator.TplData) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.WithNewTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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
