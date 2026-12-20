package devtool

import (
	"context"

	v1 "vogo/api/admin/devtool"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
	devtoolservice "vogo/internal/service/devtool"
	"vogo/utility/viewtime"
)

var Gen = cGen{}

type cGen struct{}

// TableList 获取数据库表列表
func (c *cGen) TableList(ctx context.Context, req *v1.GenTableListReq) (res v1.GenTableListRes, err error) {
	items, err := devtoolservice.Gen().GetTableList(ctx, model.GenTableListInput{TableName: req.TableName})
	if err != nil {
		return nil, err
	}
	res = make(v1.GenTableListRes, 0, len(items))
	for _, item := range items {
		res = append(res, v1.GenTableItem{TableName: item.TableName, TableComment: item.TableComment})
	}
	return res, nil
}

// ColumnList 获取表列信息
func (c *cGen) ColumnList(ctx context.Context, req *v1.GenColumnListReq) (res v1.GenColumnListRes, err error) {
	items, err := devtoolservice.Gen().GetColumnList(ctx, model.GenColumnListInput{TableName: req.TableName, Schema: req.Schema})
	if err != nil {
		return nil, err
	}
	res = make(v1.GenColumnListRes, 0, len(items))
	for _, item := range items {
		res = append(res, v1.GenColumnItem{
			RefTable: item.RefTable, Name: item.Name, Type: item.Type, SqlType: item.SqlType, Length: item.Length,
			GoType: item.GoType, TsType: item.TsType, Comment: item.Comment,
			HasDefault: item.HasDefault, IsNullable: item.IsNullable, IsPrimary: item.IsPrimary, Index: item.Index,
		})
	}
	return res, nil
}

// CreateTable 可视化建表
func (c *cGen) CreateTable(ctx context.Context, req *v1.GenCreateTableReq) (res *v1.GenCreateTableRes, err error) {
	columns := make([]model.GenCreateTableColumn, 0, len(req.Columns))
	for _, column := range req.Columns {
		columns = append(columns, model.GenCreateTableColumn{
			Name: column.Name, SqlType: column.SqlType, Comment: column.Comment,
			IsMultiValue: column.IsMultiValue, IsPrimary: column.IsPrimary, Nullable: column.Nullable, DefaultValue: column.DefaultValue,
		})
	}
	output, err := devtoolservice.Gen().CreateTable(ctx, model.GenCreateTableInput{
		TableName: req.TableName, TableComment: req.TableComment, Columns: columns,
	})
	if err != nil {
		return nil, err
	}
	return &v1.GenCreateTableRes{TableName: output.TableName}, nil
}

// List 获取生成配置列表
func (c *cGen) List(ctx context.Context, req *v1.GenCodesListReq) (res *v1.GenCodesListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "gen", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := devtoolservice.Gen().List(ctx, model.GenCodesListInput{
		Page: req.Page, PageSize: req.PageSize, GenType: req.GenType, VarName: req.VarName, GenStatus: req.GenStatus,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.GenCodesItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, v1.GenCodesItem{
			Id: item.Id, GenType: item.GenType, GenTemplate: item.GenTemplate, VarName: item.VarName,
			DbName: item.DbName, TableName: item.TableName, TableComment: item.TableComment,
			ModuleName: item.ModuleName, BusinessName: item.BusinessName, GenStatus: item.GenStatus, CreatedAt: viewtime.Format(item.CreatedAt),
		})
	}
	return &v1.GenCodesListRes{Items: items, Total: output.Total}, nil
}

// Detail 获取生成配置详情
func (c *cGen) Detail(ctx context.Context, req *v1.GenDetailReq) (res *v1.GenDetailRes, err error) {
	output, err := devtoolservice.Gen().Detail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GenDetailRes{
		Id: output.Id, GenType: output.GenType, GenTemplate: output.GenTemplate, VarName: output.VarName,
		Options: output.Options, DbName: output.DbName, TableName: output.TableName, TableComment: output.TableComment,
		ModuleName: output.ModuleName, BusinessName: output.BusinessName, SchemaName: output.SchemaName,
		MasterColumns: output.MasterColumns, GenStatus: output.GenStatus, CreatedAt: viewtime.Format(output.CreatedAt),
	}, nil
}

// Edit 保存或更新生成配置
func (c *cGen) Edit(ctx context.Context, req *v1.GenCodesEditReq) (res *v1.GenCodesEditRes, err error) {
	output, err := devtoolservice.Gen().Edit(ctx, model.GenCodesEditInput{
		Id: req.Id, GenType: req.GenType, GenTemplate: req.GenTemplate,
		DbName: req.DbName, TableName: req.TableName, TableComment: req.TableComment,
		ModuleName: req.ModuleName, BusinessName: req.BusinessName, SchemaName: req.SchemaName,
		Options: req.Options, MasterColumns: req.MasterColumns, Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return &v1.GenCodesEditRes{Id: output.Id}, nil
}

// Delete 删除生成配置
func (c *cGen) Delete(ctx context.Context, req *v1.GenCodesDeleteReq) (res *v1.GenCodesDeleteRes, err error) {
	err = devtoolservice.Gen().Delete(ctx, req.Ids)
	return &v1.GenCodesDeleteRes{}, err
}

// SyncColumns 同步表字段
func (c *cGen) SyncColumns(ctx context.Context, req *v1.GenSyncColumnsReq) (res *v1.GenSyncColumnsRes, err error) {
	err = devtoolservice.Gen().SyncColumns(ctx, model.GenSyncColumnsInput{Id: req.Id, Reset: req.Reset})
	return &v1.GenSyncColumnsRes{}, err
}

// Preview 预览生成代码
func (c *cGen) Preview(ctx context.Context, req *v1.GenPreviewReq) (res *v1.GenPreviewRes, err error) {
	output, err := devtoolservice.Gen().Preview(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	files := make([]v1.GenPreviewFile, 0, len(output.Files))
	for _, file := range output.Files {
		files = append(files, v1.GenPreviewFile{Name: file.Name, Path: file.Path, Content: file.Content})
	}
	return &v1.GenPreviewRes{Files: files}, nil
}

// Execute 执行代码生成
func (c *cGen) Execute(ctx context.Context, req *v1.GenExecuteReq) (res *v1.GenExecuteRes, err error) {
	output, err := devtoolservice.Gen().Execute(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &v1.GenExecuteRes{Files: output.Files}, nil
}

// Selects 获取选项数据
func (c *cGen) Selects(ctx context.Context, req *v1.GenSelectsReq) (res *v1.GenSelectsRes, err error) {
	output, err := devtoolservice.Gen().Selects(ctx)
	if err != nil {
		return nil, err
	}
	tables := make([]v1.GenReferenceTableOption, 0, len(output.RefTables))
	for _, item := range output.RefTables {
		tables = append(tables, v1.GenReferenceTableOption{Value: item.Value, Label: item.Label, IsTree: item.IsTree})
	}
	return &v1.GenSelectsRes{
		GenTypes: toGenSelectOptions(output.GenTypes), FormModes: toGenSelectOptions(output.FormModes),
		FormRoles: toGenSelectOptions(output.FormRoles), QueryWheres: toGenSelectOptions(output.QueryWheres),
		TableAligns: toGenSelectOptions(output.TableAligns), DictTypes: toGenSelectOptions(output.DictTypes),
		RefTables: tables,
	}, nil
}

func toGenSelectOptions(items []model.GenSelectOption) []v1.GenSelectOption {
	result := make([]v1.GenSelectOption, 0, len(items))
	for _, item := range items {
		result = append(result, v1.GenSelectOption{Value: item.Value, Label: item.Label})
	}
	return result
}
