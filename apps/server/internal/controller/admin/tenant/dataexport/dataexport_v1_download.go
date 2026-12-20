package dataexport

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/api/admin/tenant/dataexport/v1"
)

// Download 下载本租户的数据导出文件：本地文件直接返回，对象存储返回临时签名地址
func (c *ControllerV1) Download(ctx context.Context, req *v1.DownloadReq) (res *v1.DownloadRes, err error) {
	file, err := c.tenantDataExportSvc.Download(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	// 对象存储里的文件返回签名地址，由前端在浏览器里直接打开：后台用 XHR 下载，跳转到其他域名需要存储桶配置 CORS。
	if file.Url != "" {
		return &v1.DownloadRes{Url: file.Url, FileName: file.FileName}, nil
	}
	ghttp.RequestFromCtx(ctx).Response.ServeFileDownload(file.Path, file.FileName)
	return nil, nil
}
