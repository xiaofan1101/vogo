package devtool

import (
	"context"
	"encoding/json"
	"vogo/internal/library/inputerror"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/devtool/generator"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type Service struct{}

type genTreeOptions struct {
	TitleColumn *string `json:"titleColumn"`
	PidColumn   *string `json:"pidColumn"`
}

type genMenuOptions struct {
	Pid  *string `json:"pid"`
	Icon *string `json:"icon"`
	Name *string `json:"name"`
}

type genPresetStepOptions struct {
	FormGridCols *int `json:"formGridCols"`
}

func New() *Service { return &Service{} }

// GetTableList 获取数据库中未导入的表列表
func (s *Service) GetTableList(ctx context.Context, in model.GenTableListInput) ([]model.GenTableItem, error) {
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
func (s *Service) GetColumnList(ctx context.Context, in model.GenColumnListInput) ([]model.GenColumnItem, error) {
	tableInfo, err := genTableColumns(ctx, in.Schema, in.TableName)
	if err != nil {
		return nil, err
	}

	parents := genReferenceParents()
	var result []model.GenColumnItem
	for _, col := range tableInfo.Columns {
		result = append(result, model.GenColumnItem{
			RefTable:   genColumnReference(in.TableName, col, parents),
			Name:       col.Name,
			Type:       col.Type,
			SqlType:    col.SqlType,
			Length:     col.Length,
			GoType:     col.GoType,
			TsType:     col.TsType,
			Comment:    sanitizeGenDisplayText(col.Comment),
			HasDefault: col.Default != "",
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
func (s *Service) List(ctx context.Context, in model.GenCodesListInput) (*model.GenCodesListOutput, error) {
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
func (s *Service) Detail(ctx context.Context, id int64) (*model.GenDetailOutput, error) {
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

// Create 新增生成配置
func (s *Service) Create(ctx context.Context, in model.GenCodesCreateInput) (*model.GenCodesWriteOutput, error) {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	if err := validateGenNames(in.ModuleName, in.TableName); err != nil {
		return nil, err
	}
	if err := validateGenDisplayText("devtool.label_table_comment", in.TableComment); err != nil {
		return nil, err
	}
	// GoFrame DAO 的实体名由物理表名唯一确定。
	entityName := generator.SnakeToPascal(in.TableName)
	options, err := parseGenOptions(in.Options)
	if err != nil {
		return nil, err
	}
	if err := validateGenOptionsText(options); err != nil {
		return nil, err
	}
	// 保存与生成使用同一份列约束，字段库和控件设置都不能改变已有表的物理结构。
	tableInfo, err := genTableColumns(ctx, in.SchemaName, in.TableName)
	if err != nil {
		return nil, err
	}
	if err = validateGenStructure(in.TableName, tableInfo.Columns); err != nil {
		return nil, err
	}
	columns, err := parseGenColumns(in.MasterColumns)
	if err != nil {
		return nil, err
	}
	if len(columns) == 0 {
		inferred, err := json.Marshal(InferColumns(in.TableName, tableInfo.Columns, in.GenType))
		if err != nil {
			return nil, err
		}
		if columns, err = parseGenColumns(string(inferred)); err != nil {
			return nil, err
		}
		if err = initializeGenLayout(in.GenType, options, columns); err != nil {
			return nil, err
		}
	}
	if len(columns) == 0 {
		return nil, newGenParamError("devtool.columns_required")
	}
	if columns, err = prepareGenColumns(in.TableName, in.GenType, options, columns, tableInfo.Columns); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(columns)
	if err != nil {
		return nil, err
	}
	in.MasterColumns = string(raw)
	// 生成的菜单和按钮要写进 admin_menu：名称由表名拼成，标题是菜单名称（没填时是表注释）加按钮文字，保存时就按请求语言检查长度。
	menuData, err := generator.BuildTplData(in.TableName, in.ModuleName, in.TableComment, in.SchemaName, in.GenType, options.String(), in.MasterColumns)
	if err != nil {
		return nil, err
	}
	if err := validateGeneratedMenu(ctx, menuData); err != nil {
		return nil, err
	}
	if err := validateGenTemplate(menuData); err != nil {
		return nil, err
	}

	id := snowflake.GenID()
	_, err = dao.GenCodes.Ctx(ctx).Data(do.GenCodes{
		Id:            id,
		TenantId:      tenantId,
		GenType:       in.GenType,
		GenTemplate:   in.GenTemplate,
		VarName:       entityName,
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
	return &model.GenCodesWriteOutput{Id: id}, nil
}

// Update 修改生成配置
func (s *Service) Update(ctx context.Context, in model.GenCodesUpdateInput) (*model.GenCodesWriteOutput, error) {
	if in.Id <= 0 {
		return nil, inputerror.Invalid("common.id_required")
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	if err := validateGenNames(in.ModuleName, in.TableName); err != nil {
		return nil, err
	}
	if err := validateGenDisplayText("devtool.label_table_comment", in.TableComment); err != nil {
		return nil, err
	}
	// GoFrame DAO 的实体名由物理表名唯一确定。
	entityName := generator.SnakeToPascal(in.TableName)
	options, err := parseGenOptions(in.Options)
	if err != nil {
		return nil, err
	}
	if err := validateGenOptionsText(options); err != nil {
		return nil, err
	}
	// 保存与生成使用同一份列约束，字段库和控件设置都不能改变已有表的物理结构。
	tableInfo, err := genTableColumns(ctx, in.SchemaName, in.TableName)
	if err != nil {
		return nil, err
	}
	if err = validateGenStructure(in.TableName, tableInfo.Columns); err != nil {
		return nil, err
	}
	columns, err := parseGenColumns(in.MasterColumns)
	if err != nil {
		return nil, err
	}

	if len(columns) == 0 {
		return nil, newGenParamError("devtool.columns_required")
	}
	if columns, err = prepareGenColumns(in.TableName, in.GenType, options, columns, tableInfo.Columns); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(columns)
	if err != nil {
		return nil, err
	}
	in.MasterColumns = string(raw)
	// 生成的菜单和按钮要写进 admin_menu：名称由表名拼成，标题是菜单名称（没填时是表注释）加按钮文字，保存时就按请求语言检查长度。
	menuData, err := generator.BuildTplData(in.TableName, in.ModuleName, in.TableComment, in.SchemaName, in.GenType, options.String(), in.MasterColumns)
	if err != nil {
		return nil, err
	}
	if err := validateGeneratedMenu(ctx, menuData); err != nil {
		return nil, err
	}
	if err := validateGenTemplate(menuData); err != nil {
		return nil, err
	}

	result, err := dao.GenCodes.Ctx(ctx).
		Where(do.GenCodes{Id: in.Id, TenantId: tenantId}).
		Data(do.GenCodes{
			GenType:       in.GenType,
			GenTemplate:   in.GenTemplate,
			VarName:       entityName,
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
	if err = pgmodel.RequireAffected(result, err, 1, "devtool.config_not_found"); err != nil {
		return nil, err
	}
	return &model.GenCodesWriteOutput{Id: in.Id}, nil
}

// Delete 删除生成配置
func (s *Service) Delete(ctx context.Context, ids []int64) error {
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
func (s *Service) SyncColumns(ctx context.Context, in model.GenSyncColumnsInput) error {
	tenantId := bizctx.TenantID(ctx)

	// 查询配置记录
	type configRow struct {
		TableName     string      `json:"table_name"`
		SchemaName    string      `json:"schema_name"`
		GenType       int         `json:"gen_type"`
		Options       *gjson.Json `json:"options"`
		MasterColumns *gjson.Json `json:"master_columns"`
	}
	var cfg configRow
	err := dao.GenCodes.Ctx(ctx).
		Fields("table_name, schema_name, gen_type, options, master_columns").
		LockUpdate().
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
		return gerror.Wrap(err, "解析表结构失败")
	}

	if len(tableInfo.Columns) == 0 {
		return newGenParamError("devtool.columns_required")
	}
	if err := validateGenStructure(cfg.TableName, tableInfo.Columns); err != nil {
		return err
	}
	var newColumns []map[string]interface{}
	if in.Reset {
		// 重置模式：全部重新推断
		newColumns = InferColumns(cfg.TableName, tableInfo.Columns, cfg.GenType)
	} else {
		// 合并模式：保留用户配置，更新数据库元数据
		var existing []map[string]interface{}
		if cfg.MasterColumns != nil {
			if err = cfg.MasterColumns.Scan(&existing); err != nil {
				return newGenParamError("devtool.columns_not_array")
			}
		}
		newColumns = SyncColumns(cfg.TableName, existing, tableInfo.Columns, cfg.GenType)
	}

	// 新增或重置的宽字段不能超过当前表单列数。两种父级候选同时存在时，只保留选定的那一列。
	if cfg.Options != nil {
		grid := cfg.Options.Get("presetStep.formGridCols").Int()
		pid := cfg.Options.Get("tree.pidColumn").String()
		for _, col := range newColumns {
			if grid > 0 && gconv.Int(col["formGridSpan"]) > grid {
				col["formGridSpan"] = grid
			}
			if cfg.GenType == consts.GenTypeTree && col["formMode"] == consts.FormModePidTreeSelect && col["name"] != pid {
				col["formMode"] = consts.FormModeReference
			}
		}
	}
	columnsJson, err := json.Marshal(newColumns)
	if err != nil {
		return gerror.Wrap(err, "序列化字段配置失败")
	}

	// 设计区的拖拽顺序随列同步，重置时恢复数据库列顺序。
	update := do.GenCodes{MasterColumns: gjson.New(string(columnsJson))}
	if cfg.Options != nil && cfg.Options.Contains("visualFields") {
		if err = syncVisualFields(cfg.Options, newColumns, in.Reset); err != nil {
			return err
		}
		update.Options = cfg.Options
	}
	result, err := dao.GenCodes.Ctx(ctx).
		Where(do.GenCodes{Id: in.Id, TenantId: tenantId}).
		Data(update).
		Update()
	return pgmodel.RequireAffected(result, err, 1, "devtool.config_not_found")
}

func syncVisualFields(options *gjson.Json, columns []map[string]any, reset bool) error {
	if reset {
		return options.Remove("visualFields")
	}
	fields := make([]string, 0, len(columns))
	for _, column := range columns {
		fields = append(fields, column["name"].(string))
	}
	return options.Set("visualFields", fields)
}

// Selects 获取选项数据
func (s *Service) Selects(ctx context.Context) (*model.GenSelectsOutput, error) {
	res := &model.GenSelectsOutput{}

	// 生成类型
	for _, k := range []int{consts.GenTypeCrud, consts.GenTypeTree} {
		v := consts.GenTypeNameMap[k]
		res.GenTypes = append(res.GenTypes, model.GenSelectOption{Value: k, Label: i18n.T(ctx, v, nil)})
	}

	// 表单组件
	for k := range generator.Controls {
		v := consts.FormModeMap[k]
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
	if err := dao.SysDictType.Ctx(ctx).
		Fields("type AS dict_type, name AS dict_name").
		Where(do.SysDictType{TenantId: bizctx.TenantID(ctx), Status: 1}).
		Order("id ASC").
		Scan(&dicts); err != nil {
		return nil, err
	}
	for _, d := range dicts {
		res.DictTypes = append(res.DictTypes, model.GenSelectOption{Value: d.DictType, Label: i18n.Stored(ctx, d.DictName, "")})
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
