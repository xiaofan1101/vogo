package tenant

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/library/listfilter"
	"vogo/internal/model"
	tenantbackup "vogo/internal/service/tenant/backup"
)

// TenantDataExport 是「数据导出」：租户导出自己的全部数据（剔除凭据和密文）及附件原文件。
var TenantDataExport = cTenantDataExport{}

type cTenantDataExport struct{}

// List 查看本租户的数据导出记录
func (c *cTenantDataExport) List(ctx context.Context, req *v1.TenantDataExportListReq) (res *v1.TenantDataExportListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "dataExport", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := tenantbackup.TenantDataExport().List(ctx, &model.TenantDataExportListInput{Page: req.Page, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return tenantDataExportListResponse(output), nil
}

// Create 排队导出本租户的全部数据
func (c *cTenantDataExport) Create(ctx context.Context, req *v1.TenantDataExportCreateReq) (res *v1.TenantDataExportCreateRes, err error) {
	output, err := tenantbackup.TenantDataExport().Create(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.TenantDataExportCreateRes{Id: output.Id, Status: output.Status}, nil
}

// Download 下载本租户的数据导出文件：本地文件直接返回，对象存储返回临时签名地址
func (c *cTenantDataExport) Download(ctx context.Context, req *v1.TenantDataExportDownloadReq) (res *v1.TenantDataExportDownloadRes, err error) {
	file, err := tenantbackup.TenantDataExport().Download(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	// 对象存储里的文件返回签名地址，由前端在浏览器里直接打开：后台用 XHR 下载，跳转到其他域名需要存储桶配置 CORS。
	if file.Url != "" {
		return &v1.TenantDataExportDownloadRes{Url: file.Url, FileName: file.FileName}, nil
	}
	ghttp.RequestFromCtx(ctx).Response.ServeFileDownload(file.Path, file.FileName)
	return nil, nil
}

func tenantDataExportListResponse(output *model.TenantDataExportListOutput) *v1.TenantDataExportListRes {
	items := make([]v1.TenantDataExportItem, len(output.Items))
	for i, item := range output.Items {
		items[i] = v1.TenantDataExportItem{
			Id: item.Id, Status: item.Status, Size: item.Size, Error: item.Error,
			CreatedBy: item.CreatedBy, CreatedByName: item.CreatedByName, CreatedAt: item.CreatedAt,
			FinishedAt: item.FinishedAt, ExpiresAt: item.ExpiresAt, Downloadable: item.Downloadable,
		}
	}
	return &v1.TenantDataExportListRes{Items: items, Total: output.Total, RetentionDays: output.RetentionDays}
}
