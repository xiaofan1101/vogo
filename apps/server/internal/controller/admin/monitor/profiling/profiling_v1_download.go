package profiling

import (
	"context"

	"vogo/api/admin/monitor/profiling/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// Download 下载 Server 实例的采集 zip
func (c *ControllerV1) Download(ctx context.Context, req *v1.DownloadReq) (*v1.DownloadRes, error) {
	download, err := diagnosticservice.Open(ctx, diagnostics.TargetServer, req.Id)
	if err != nil {
		return nil, err
	}
	return nil, commonController.WriteProfilingDownload(ctx, download)
}
