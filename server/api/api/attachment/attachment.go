// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package attachment

import (
	"context"

	"vogo/api/api/attachment/v1"
)

type IAttachmentV1 interface {
	Download(ctx context.Context, req *v1.DownloadReq) (res *v1.DownloadRes, err error)
}
