package service

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/hack/cli/generator"
	"vogo/hack/cli/parser"
	"vogo/internal/consts"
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
	var imported []string
	err = g.DB().Ctx(ctx).Raw(
		"SELECT table_name FROM gen_codes WHERE tenant_id = $1 AND deleted_at IS NULL",
		tenantId,
	).Scan(&imported)
	if err != nil {
		return nil, err
	}
	importedMap := make(map[string]bool, len(imported))
	for _, name := range imported {
		importedMap[name] = true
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

	where := "tenant_id = $1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.GenType > 0 {
		where += fmt.Sprintf(" AND gen_type = $%d", argIdx)
		args = append(args, req.GenType)
		argIdx++
	}

	if req.VarName != "" {
		where += fmt.Sprintf(" AND var_name ILIKE $%d", argIdx)
		args = append(args, "%"+req.VarName+"%")
		argIdx++
	}

	if req.GenStatus >= 0 {
		where += fmt.Sprintf(" AND gen_status = $%d", argIdx)
		args = append(args, req.GenStatus)
		argIdx++
	}

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM gen_codes WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(
		"SELECT id, gen_type, gen_template, var_name, db_name, table_name, table_comment, module_name, business_name, gen_status, created_at FROM gen_codes WHERE %s ORDER BY id DESC LIMIT $%d OFFSET $%d",
		where, argIdx, argIdx+1,
	)
	args = append(args, req.PageSize, offset)

	var result []v1.GenCodesItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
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
	err := g.DB().Ctx(ctx).Raw(
		"SELECT id, gen_type, gen_template, var_name, options, db_name, table_name, table_comment, module_name, business_name, schema_name, master_columns, gen_status, created_at FROM gen_codes WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL",
		req.Id, tenantId,
	).Scan(&result)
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
	now := time.Now().Format("2006-01-02 15:04:05")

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
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE gen_codes SET gen_type=$1, gen_template=$2, var_name=$3, db_name=$4, table_name=$5, table_comment=$6, module_name=$7, business_name=$8, schema_name=$9, options=$10, master_columns=$11, remark=$12, updated_by=$13, updated_at=$14 WHERE id=$15 AND tenant_id=$16 AND deleted_at IS NULL`,
			req.GenType, req.GenTemplate, req.VarName, req.DbName, req.TableName, req.TableComment, req.ModuleName, req.BusinessName, req.SchemaName, req.Options, req.MasterColumns, req.Remark, userId, now, req.Id, tenantId,
		)
		if err != nil {
			return nil, err
		}
		return &v1.GenCodesEditRes{Id: req.Id}, nil
	}

	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO gen_codes (id, tenant_id, gen_type, gen_template, var_name, db_name, table_name, table_comment, module_name, business_name, schema_name, options, master_columns, remark, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
		id, tenantId, req.GenType, req.GenTemplate, req.VarName, req.DbName, req.TableName, req.TableComment, req.ModuleName, req.BusinessName, req.SchemaName, req.Options, req.MasterColumns, req.Remark, userId, now,
	)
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
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE gen_codes SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		)
		if err != nil {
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
	err := g.DB().Ctx(ctx).Raw(
		"SELECT table_name, schema_name, gen_type, master_columns FROM gen_codes WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL",
		req.Id, tenantId,
	).Scan(&cfg)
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

	_, err = g.DB().Ctx(ctx).Exec(ctx,
		"UPDATE gen_codes SET master_columns = $1, updated_at = NOW() WHERE id = $2 AND tenant_id = $3 AND deleted_at IS NULL",
		string(columnsJson), req.Id, tenantId,
	)
	return err
}

// Preview 预览生成代码
func (s *sGen) Preview(ctx context.Context, req *v1.GenPreviewReq) (*v1.GenPreviewRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	// 从配置中获取表信息
	type genConfig struct {
		TableName    string `json:"table_name"`
		TableComment string `json:"table_comment"`
		ModuleName   string `json:"module_name"`
		SchemaName   string `json:"schema_name"`
	}
	var cfg genConfig
	err := g.DB().Ctx(ctx).Raw(
		"SELECT table_name, table_comment, module_name, schema_name FROM gen_codes WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL",
		req.Id, tenantId,
	).Scan(&cfg)
	if err != nil {
		return nil, err
	}

	dsn := s.getDSN(ctx)
	tableInfo, err := parser.ParseTable(dsn, cfg.SchemaName, cfg.TableName)
	if err != nil {
		return nil, err
	}

	if cfg.TableComment == "" {
		cfg.TableComment = tableInfo.Comment
	}

	genCfg := generator.Config{
		Table:     cfg.TableName,
		Module:    cfg.ModuleName,
		Comment:   cfg.TableComment,
		Schema:    cfg.SchemaName,
		TableInfo: tableInfo,
	}
	data := generator.BuildTplData(genCfg)
	tplBase := filepath.Join("hack", "cli", "tpl")

	// 定义所有模板及其输出路径
	templates := []struct {
		name    string
		tplPath string
		outPath string
	}{
		{
			name:    "api.go",
			tplPath: filepath.Join(tplBase, "go", "api.tpl"),
			outPath: filepath.Join("api", "admin", "v1", cfg.TableName+".go"),
		},
		{
			name:    "service.go",
			tplPath: filepath.Join(tplBase, "go", "service.tpl"),
			outPath: filepath.Join("internal", "service", cfg.TableName+".go"),
		},
		{
			name:    "api.ts",
			tplPath: filepath.Join(tplBase, "frontend", "antd", "api.ts.tpl"),
			outPath: filepath.Join("apps", "web-antd", "src", "api", cfg.ModuleName, data.ShortTable+".ts"),
		},
		{
			name:    "index.vue",
			tplPath: filepath.Join(tplBase, "frontend", "antd", "index.vue.tpl"),
			outPath: filepath.Join("apps", "web-antd", "src", "views", cfg.ModuleName, data.ShortTable, "index.vue"),
		},
		{
			name:    "edit.vue",
			tplPath: filepath.Join(tplBase, "frontend", "antd", "edit.vue.tpl"),
			outPath: filepath.Join("apps", "web-antd", "src", "views", cfg.ModuleName, data.ShortTable, "edit.vue"),
		},
	}

	var files []v1.GenPreviewFile
	for _, t := range templates {
		content, err := generator.RenderTemplateToString(t.tplPath, data)
		if err != nil {
			// 跳过读取失败的模板
			continue
		}
		files = append(files, v1.GenPreviewFile{
			Name:    t.name,
			Path:    t.outPath,
			Content: content,
		})
	}

	return &v1.GenPreviewRes{Files: files}, nil
}

// Execute 执行代码生成（写入文件）
func (s *sGen) Execute(ctx context.Context, req *v1.GenExecuteReq) (*v1.GenExecuteRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	// 从配置中获取表信息
	type genConfig struct {
		TableName    string `json:"table_name"`
		TableComment string `json:"table_comment"`
		ModuleName   string `json:"module_name"`
		SchemaName   string `json:"schema_name"`
	}
	var cfg genConfig
	err := g.DB().Ctx(ctx).Raw(
		"SELECT table_name, table_comment, module_name, schema_name FROM gen_codes WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL",
		req.Id, tenantId,
	).Scan(&cfg)
	if err != nil {
		return nil, err
	}

	dsn := s.getDSN(ctx)
	tableInfo, err := parser.ParseTable(dsn, cfg.SchemaName, cfg.TableName)
	if err != nil {
		return nil, err
	}

	if cfg.TableComment == "" {
		cfg.TableComment = tableInfo.Comment
	}

	genCfg := generator.Config{
		Table:     cfg.TableName,
		Module:    cfg.ModuleName,
		Comment:   cfg.TableComment,
		Schema:    cfg.SchemaName,
		TableInfo: tableInfo,
	}
	data := generator.BuildTplData(genCfg)
	tplBase := filepath.Join("hack", "cli", "tpl")

	// 后端模板
	templates := []struct {
		tplPath string
		outPath string
	}{
		{
			tplPath: filepath.Join(tplBase, "go", "api.tpl"),
			outPath: filepath.Join("api", "admin", "v1", cfg.TableName+".go"),
		},
		{
			tplPath: filepath.Join(tplBase, "go", "service.tpl"),
			outPath: filepath.Join("internal", "service", cfg.TableName+".go"),
		},
	}

	// 前端模板（4 个变体）
	variants := []string{"antd", "ele", "naive", "tdesign"}
	for _, variant := range variants {
		appDir := filepath.Join("..", "..", "apps", "web-"+variant, "src")
		templates = append(templates,
			struct{ tplPath, outPath string }{
				tplPath: filepath.Join(tplBase, "frontend", variant, "api.ts.tpl"),
				outPath: filepath.Join(appDir, "api", cfg.ModuleName, data.ShortTable+".ts"),
			},
			struct{ tplPath, outPath string }{
				tplPath: filepath.Join(tplBase, "frontend", variant, "index.vue.tpl"),
				outPath: filepath.Join(appDir, "views", cfg.ModuleName, data.ShortTable, "index.vue"),
			},
			struct{ tplPath, outPath string }{
				tplPath: filepath.Join(tplBase, "frontend", variant, "edit.vue.tpl"),
				outPath: filepath.Join(appDir, "views", cfg.ModuleName, data.ShortTable, "edit.vue"),
			},
		)
	}

	var generatedFiles []string
	for _, t := range templates {
		if err := generator.RenderTemplate(t.tplPath, t.outPath, data); err != nil {
			// 跳过渲染失败的模板（模板文件可能不存在）
			continue
		}
		generatedFiles = append(generatedFiles, t.outPath)
	}

	// 更新生成状态
	_, _ = g.DB().Ctx(ctx).Exec(ctx,
		"UPDATE gen_codes SET gen_status = 1, updated_at = NOW() WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL",
		req.Id, tenantId,
	)

	return &v1.GenExecuteRes{Files: generatedFiles}, nil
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
	_ = g.DB().Ctx(ctx).Raw(
		"SELECT type AS dict_type, name AS dict_name FROM sys_dict_type WHERE deleted_at IS NULL AND status = 1 ORDER BY id",
	).Scan(&dicts)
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
