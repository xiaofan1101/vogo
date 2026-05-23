package devtool

import (
	"context"

	v1 "vogo/api/admin/devtool"
	"vogo/internal/service"
)

var Gen = cGen{}

type cGen struct{}

// TableList 获取数据库表列表
func (c *cGen) TableList(ctx context.Context, req *v1.GenTableListReq) (res v1.GenTableListRes, err error) {
	return service.Gen().GetTableList(ctx, req)
}

// SchemaList 获取数据库 Schema 列表
func (c *cGen) SchemaList(ctx context.Context, req *v1.GenSchemaListReq) (res v1.GenSchemaListRes, err error) {
	return service.Gen().GetSchemaList(ctx, req)
}

// ColumnList 获取表列信息
func (c *cGen) ColumnList(ctx context.Context, req *v1.GenColumnListReq) (res v1.GenColumnListRes, err error) {
	return service.Gen().GetColumnList(ctx, req)
}

// CreateTable 可视化建表
func (c *cGen) CreateTable(ctx context.Context, req *v1.GenCreateTableReq) (res *v1.GenCreateTableRes, err error) {
	return service.Gen().CreateTable(ctx, req)
}

// List 获取生成配置列表
func (c *cGen) List(ctx context.Context, req *v1.GenCodesListReq) (res *v1.GenCodesListRes, err error) {
	return service.Gen().List(ctx, req)
}

// Detail 获取生成配置详情
func (c *cGen) Detail(ctx context.Context, req *v1.GenDetailReq) (res *v1.GenDetailRes, err error) {
	return service.Gen().Detail(ctx, req)
}

// Edit 保存或更新生成配置
func (c *cGen) Edit(ctx context.Context, req *v1.GenCodesEditReq) (res *v1.GenCodesEditRes, err error) {
	return service.Gen().Edit(ctx, req)
}

// Delete 删除生成配置
func (c *cGen) Delete(ctx context.Context, req *v1.GenCodesDeleteReq) (res *v1.GenCodesDeleteRes, err error) {
	err = service.Gen().Delete(ctx, req.Ids)
	return &v1.GenCodesDeleteRes{}, err
}

// SyncColumns 同步表字段
func (c *cGen) SyncColumns(ctx context.Context, req *v1.GenSyncColumnsReq) (res *v1.GenSyncColumnsRes, err error) {
	err = service.Gen().SyncColumns(ctx, req)
	return &v1.GenSyncColumnsRes{}, err
}

// Preview 预览生成代码
func (c *cGen) Preview(ctx context.Context, req *v1.GenPreviewReq) (res *v1.GenPreviewRes, err error) {
	return service.Gen().Preview(ctx, req)
}

// Execute 执行代码生成
func (c *cGen) Execute(ctx context.Context, req *v1.GenExecuteReq) (res *v1.GenExecuteRes, err error) {
	return service.Gen().Execute(ctx, req)
}

// Selects 获取选项数据
func (c *cGen) Selects(ctx context.Context, req *v1.GenSelectsReq) (res *v1.GenSelectsRes, err error) {
	return service.Gen().Selects(ctx, req)
}
