// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package backup

import (
	"context"

	"vogo/api/admin/tenant/backup/v1"
)

type IBackupV1 interface {
	Download(ctx context.Context, req *v1.DownloadReq) (res *v1.DownloadRes, err error)
	Export(ctx context.Context, req *v1.ExportReq) (res *v1.ExportRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Restore(ctx context.Context, req *v1.RestoreReq) (res *v1.RestoreRes, err error)
}
