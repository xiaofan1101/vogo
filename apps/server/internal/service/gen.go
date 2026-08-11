package service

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
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gconv"

	v1 "vogo/api/admin/devtool"
	"vogo/hack/cli/generator"
	"vogo/hack/cli/parser"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sGen struct{}

var genService = &sGen{}

func Gen() *sGen {
	return genService
}

// getDSN 从配置文件构建数据库连接字符串
func (s *sGen) getDSN(ctx context.Context) string {
	cfg := g.Cfg()
	host, _ := cfg.Get(ctx, "database.default.host", "127.0.0.1")
	port, _ := cfg.Get(ctx, "database.default.port", "5432")
	user, _ := cfg.Get(ctx, "database.default.user", "root")
	pass, _ := cfg.Get(ctx, "database.default.pass", "123456")
	name, _ := cfg.Get(ctx, "database.default.name", "vogo")
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		host.String(), port.String(), user.String(), pass.String(), name.String())
}

// GetTableList 获取数据库中未导入的表列表
func (s *sGen) GetTableList(ctx context.Context, req *v1.GenTableListReq) (v1.GenTableListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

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
	var result v1.GenTableListRes
	for _, t := range tables {
		if importedMap[t.TableName] {
			continue
		}
		if req.TableName != "" {
			if !contains(t.TableName, req.TableName) {
				continue
			}
		}
		result = append(result, v1.GenTableItem{
			TableName:    t.TableName,
			TableComment: t.TableComment,
		})
	}
	if result == nil {
		result = v1.GenTableListRes{}
	}
	return result, nil
}

// GetSchemaList 获取当前数据库可用于代码生成的 Schema 列表。
func (s *sGen) GetSchemaList(ctx context.Context, req *v1.GenSchemaListReq) (v1.GenSchemaListRes, error) {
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

	result := make(v1.GenSchemaListRes, 0, len(rows))
	for _, row := range rows {
		result = append(result, v1.GenSchemaItem{SchemaName: row.SchemaName})
	}
	return result, nil
}

// GetColumnList 获取表的列信息
func (s *sGen) GetColumnList(ctx context.Context, req *v1.GenColumnListReq) (v1.GenColumnListRes, error) {
	dsn := s.getDSN(ctx)
	tableInfo, err := parser.ParseTable(dsn, req.Schema, req.TableName)
	if err != nil {
		return nil, err
	}

	var result v1.GenColumnListRes
	for _, col := range tableInfo.Columns {
		result = append(result, v1.GenColumnItem{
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
		result = v1.GenColumnListRes{}
	}
	return result, nil
}

// List 获取生成配置分页列表
func (s *sGen) List(ctx context.Context, req *v1.GenCodesListReq) (*v1.GenCodesListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	buildModel := func() *gdb.Model {
		model := dao.GenCodes.Ctx(ctx).Where(do.GenCodes{TenantId: tenantId})
		if req.GenType > 0 {
			model = model.Where("gen_type", req.GenType)
		}
		if req.VarName != "" {
			model = model.Where("var_name ILIKE ?", "%"+req.VarName+"%")
		}
		if req.GenStatus >= 0 {
			model = model.Where("gen_status", req.GenStatus)
		}
		return model
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var result []v1.GenCodesItem
	if err = buildModel().
		Fields("id, gen_type, gen_template, var_name, db_name, table_name, table_comment, module_name, business_name, gen_status, created_at").
		Order("id DESC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.GenCodesItem{}
	}

	return &v1.GenCodesListRes{Items: result, Total: total}, nil
}

// Detail 获取生成配置详情
func (s *sGen) Detail(ctx context.Context, req *v1.GenDetailReq) (*v1.GenDetailRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	var result v1.GenDetailRes
	err := dao.GenCodes.Ctx(ctx).
		Fields("id, gen_type, gen_template, var_name, options, db_name, table_name, table_comment, module_name, business_name, schema_name, master_columns, gen_status, created_at").
		Where(do.GenCodes{Id: req.Id, TenantId: tenantId}).
		Scan(&result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// Edit 创建或更新生成配置
func (s *sGen) Edit(ctx context.Context, req *v1.GenCodesEditReq) (*v1.GenCodesEditRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()

	// 新建时如果没有提供字段配置，自动推断
	if req.Id == 0 && (req.MasterColumns == "" || req.MasterColumns == "[]") {
		dsn := s.getDSN(ctx)
		tableInfo, err := parser.ParseTable(dsn, req.SchemaName, req.TableName)
		if err == nil && len(tableInfo.Columns) > 0 {
			columns := InferColumns(tableInfo.Columns, req.GenType)
			columnsJson, _ := json.Marshal(columns)
			req.MasterColumns = string(columnsJson)
		}
	}
	// VarName 兜底
	if req.VarName == "" {
		req.VarName = generator.SnakeToPascal(req.TableName)
	}
	// JSONB 字段不能为空字符串，需要合法的 JSON
	if req.Options == "" {
		req.Options = "{}"
	}
	if req.MasterColumns == "" {
		req.MasterColumns = "[]"
	}

	if req.Id > 0 {
		_, err := dao.GenCodes.Ctx(ctx).
			Where(do.GenCodes{Id: req.Id, TenantId: tenantId}).
			Data(do.GenCodes{
				GenType:       req.GenType,
				GenTemplate:   req.GenTemplate,
				VarName:       req.VarName,
				DbName:        req.DbName,
				TableName:     req.TableName,
				TableComment:  req.TableComment,
				ModuleName:    req.ModuleName,
				BusinessName:  req.BusinessName,
				SchemaName:    req.SchemaName,
				Options:       gjson.New(req.Options),
				MasterColumns: gjson.New(req.MasterColumns),
				Remark:        req.Remark,
				UpdatedBy:     userId,
			}).
			Update()
		if err != nil {
			return nil, err
		}
		return &v1.GenCodesEditRes{Id: req.Id}, nil
	}

	id := utility.GenID()
	_, err := dao.GenCodes.Ctx(ctx).Data(do.GenCodes{
		Id:            id,
		TenantId:      tenantId,
		GenType:       req.GenType,
		GenTemplate:   req.GenTemplate,
		VarName:       req.VarName,
		DbName:        req.DbName,
		TableName:     req.TableName,
		TableComment:  req.TableComment,
		ModuleName:    req.ModuleName,
		BusinessName:  req.BusinessName,
		SchemaName:    req.SchemaName,
		Options:       gjson.New(req.Options),
		MasterColumns: gjson.New(req.MasterColumns),
		Remark:        req.Remark,
		CreatedBy:     userId,
	}).Insert()
	if err != nil {
		return nil, err
	}
	return &v1.GenCodesEditRes{Id: id}, nil
}

// Delete 删除生成配置
func (s *sGen) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()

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
func (s *sGen) SyncColumns(ctx context.Context, req *v1.GenSyncColumnsReq) error {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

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
		Where(do.GenCodes{Id: req.Id, TenantId: tenantId}).
		Scan(&cfg)
	if err != nil {
		return err
	}
	if cfg.TableName == "" {
		return fmt.Errorf("配置记录不存在")
	}

	// 解析数据库表结构
	dsn := s.getDSN(ctx)
	tableInfo, err := parser.ParseTable(dsn, cfg.SchemaName, cfg.TableName)
	if err != nil {
		return fmt.Errorf("解析表结构失败: %w", err)
	}

	var newColumns []map[string]interface{}
	if req.Reset {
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
		Where(do.GenCodes{Id: req.Id, TenantId: tenantId}).
		Data(do.GenCodes{MasterColumns: gjson.New(string(columnsJson))}).
		Update()
	return err
}

type genConfigRow struct {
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
	err := dao.GenCodes.Ctx(ctx).
		Fields("table_name, table_comment, module_name, business_name, schema_name, gen_type, options, master_columns").
		Where(do.GenCodes{Id: id, TenantId: tenantIdFromContext(ctx)}).
		Scan(&cfg)
	if err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	if cfg.TableName == "" {
		return cfg, generator.TplDataV2{}, fmt.Errorf("生成配置不存在")
	}
	if err := validateGenerationType(cfg.GenType); err != nil {
		return cfg, generator.TplDataV2{}, err
	}
	options := "{}"
	if cfg.Options != nil {
		options = cfg.Options.String()
	}
	columns := "[]"
	if cfg.MasterColumns != nil {
		columns = cfg.MasterColumns.String()
	}
	data, err := generator.BuildTplDataV2(
		cfg.TableName,
		cfg.ModuleName,
		cfg.TableComment,
		cfg.SchemaName,
		cfg.GenType,
		options,
		columns,
	)
	return cfg, data, err
}

func validateGenerationType(genType int) error {
	if genType != consts.GenTypeCrud {
		return fmt.Errorf("当前仅支持增删改查列表代码生成")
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
		{Name: "service.go", Template: filepath.Join(tplBase, "go", "service.tpl"), DisplayPath: filepath.Join("apps", "server", "internal", "service", "generated_"+data.ModulePath+"_"+data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "internal", "service", "generated_"+data.ModulePath+"_"+data.ShortTable+".go")},
		{Name: "controller.go", Template: filepath.Join(tplBase, "go", "controller.tpl"), DisplayPath: filepath.Join("apps", "server", "internal", "controller", "admin", "generated_"+data.ModulePath+"_"+data.ShortTable+".go"), OutputPath: filepath.Join(serverRoot, "internal", "controller", "admin", "generated_"+data.ModulePath+"_"+data.ShortTable+".go")},
		{Name: "api.ts", Template: filepath.Join(tplBase, "frontend", "antd", "api.ts.tpl"), DisplayPath: filepath.Join(frontendDisplay, "api", data.ModulePath, data.ShortTable+".ts"), OutputPath: filepath.Join(frontendBase, "api", data.ModulePath, data.ShortTable+".ts")},
		{Name: "index.vue", Template: filepath.Join(tplBase, "frontend", "antd", "index.vue.tpl"), DisplayPath: filepath.Join(frontendDisplay, "views", data.ModulePath, data.ShortTable, "index.vue"), OutputPath: filepath.Join(frontendBase, "views", data.ModulePath, data.ShortTable, "index.vue")},
		{Name: "edit.vue", Template: filepath.Join(tplBase, "frontend", "antd", "edit.vue.tpl"), DisplayPath: filepath.Join(frontendDisplay, "views", data.ModulePath, data.ShortTable, "edit.vue"), OutputPath: filepath.Join(frontendBase, "views", data.ModulePath, data.ShortTable, "edit.vue")},
	}
}

func generatorServerRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func renderGenerationArtifacts(data generator.TplDataV2) ([]renderedGenerationArtifact, error) {
	specs := generationArtifacts(data)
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

func (s *sGen) Preview(ctx context.Context, req *v1.GenPreviewReq) (*v1.GenPreviewRes, error) {
	_, data, err := s.loadGenerationData(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		return nil, err
	}
	files := make([]v1.GenPreviewFile, 0, len(artifacts))
	for _, artifact := range artifacts {
		files = append(files, v1.GenPreviewFile{
			Name:    artifact.spec.Name,
			Path:    artifact.spec.DisplayPath,
			Content: string(artifact.content),
		})
	}
	return &v1.GenPreviewRes{Files: files}, nil
}

func (s *sGen) Execute(ctx context.Context, req *v1.GenExecuteReq) (*v1.GenExecuteRes, error) {
	cfg, data, err := s.loadGenerationData(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	artifacts, err := renderGenerationArtifacts(data)
	if err != nil {
		return nil, err
	}
	forcedCover := generationOptionEnabled(data.Options, "forcedCover")
	for _, artifact := range artifacts {
		if _, err := os.Stat(artifact.spec.OutputPath); err == nil && !forcedCover {
			return nil, fmt.Errorf("目标文件已存在: %s；勾选强制覆盖后重试", artifact.spec.DisplayPath)
		} else if err != nil && !os.IsNotExist(err) {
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
			return nil, fmt.Errorf("缺少生成 DAO %s，请勾选“生成前运行 gf gen dao”或手动执行 gf gen dao", daoPath)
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
	if err := ensureGeneratedMenu(ctx, data); err != nil {
		return nil, err
	}
	if _, err := dao.GenCodes.Ctx(ctx).
		Where(do.GenCodes{Id: req.Id, TenantId: tenantIdFromContext(ctx)}).
		Data(do.GenCodes{GenStatus: 1}).
		Update(); err != nil {
		return nil, err
	}
	return &v1.GenExecuteRes{Files: generatedFiles}, nil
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

func ensureGeneratedMenu(ctx context.Context, data generator.TplDataV2) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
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

	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		level := 1
		treePath := "0/"
		if pid > 0 {
			var parent struct {
				Id       int64  `json:"id"`
				Level    int    `json:"level"`
				TreePath string `json:"tree_path"`
			}
			if err := dao.AdminMenu.Ctx(ctx).TX(tx).
				Fields("id, level, tree_path").
				Where(do.AdminMenu{Id: pid, TenantId: tenantId}).
				Scan(&parent); err != nil {
				return err
			}
			if parent.Id == 0 {
				return fmt.Errorf("生成菜单的上级菜单不存在")
			}
			level = parent.Level + 1
			treePath = fmt.Sprintf("%s%d/", parent.TreePath, pid)
		}

		var menuId int64
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).
			Fields("id").
			Where(do.AdminMenu{TenantId: tenantId}).
			Where("name = ? OR path = ?", name, path).
			Scan(&menuId); err != nil {
			return err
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
				return err
			}
		} else {
			menuData.UpdatedBy = userId
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).
				Where(do.AdminMenu{Id: menuId, TenantId: tenantId}).
				Data(menuData).
				Update(); err != nil {
				return err
			}
		}

		buttonTreePath := fmt.Sprintf("%s%d/", treePath, menuId)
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
		menuIds := []int64{menuId}
		for _, permission := range permissions {
			var buttonId int64
			if err := dao.AdminMenu.Ctx(ctx).TX(tx).
				Fields("id").
				Where(do.AdminMenu{TenantId: tenantId}).
				Where("auth_code", permission.Code).
				Scan(&buttonId); err != nil {
				return err
			}
			buttonData := do.AdminMenu{
				Pid: menuId, Level: level + 1, TreePath: buttonTreePath, Name: permission.Name,
				Title: permission.Title, Type: 3, AuthCode: permission.Code, Status: 1, Sort: permission.Sort,
			}
			if buttonId == 0 {
				buttonId = utility.GenID()
				buttonData.Id = buttonId
				buttonData.TenantId = tenantId
				buttonData.CreatedBy = userId
				if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(buttonData).Insert(); err != nil {
					return err
				}
			} else {
				buttonData.UpdatedBy = userId
				if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).
					Where(do.AdminMenu{Id: buttonId, TenantId: tenantId}).
					Data(buttonData).
					Update(); err != nil {
					return err
				}
			}
			menuIds = append(menuIds, buttonId)
		}

		roleValues, err := dao.AdminRole.Ctx(ctx).TX(tx).
			Fields("id").
			Where(do.AdminRole{TenantId: tenantId, Code: consts.RoleCodePlatformSuperAdmin}).
			Array()
		if err != nil {
			return err
		}
		for _, roleValue := range roleValues {
			for _, id := range menuIds {
				if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{
					Id: utility.GenID(), TenantId: tenantId, RoleId: roleValue.Int64(), MenuId: id,
				}).InsertIgnore(); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// Selects 获取选项数据
func (s *sGen) Selects(ctx context.Context, req *v1.GenSelectsReq) (*v1.GenSelectsRes, error) {
	res := &v1.GenSelectsRes{}

	// 生成类型
	for k, v := range consts.GenTypeNameMap {
		res.GenTypes = append(res.GenTypes, v1.GenSelectOption{Value: k, Label: v})
	}

	// 表单组件
	for k, v := range consts.FormModeMap {
		res.FormModes = append(res.FormModes, v1.GenSelectOption{Value: k, Label: v})
	}

	// 表单验证
	for k, v := range consts.FormRoleMap {
		res.FormRoles = append(res.FormRoles, v1.GenSelectOption{Value: k, Label: v})
	}

	// 查询方式
	for k, v := range consts.WhereModeMap {
		res.QueryWheres = append(res.QueryWheres, v1.GenSelectOption{Value: k, Label: v})
	}

	// 表格对齐
	for k, v := range consts.TableAlignMap {
		res.TableAligns = append(res.TableAligns, v1.GenSelectOption{Value: k, Label: v})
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
		res.DictTypes = append(res.DictTypes, v1.GenSelectOption{Value: d.DictType, Label: d.DictName})
	}
	if res.DictTypes == nil {
		res.DictTypes = []v1.GenSelectOption{}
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
