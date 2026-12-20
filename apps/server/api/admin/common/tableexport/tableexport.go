// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package tableexport

import (
	"context"

	"vogo/api/admin/common/tableexport/v1"
)

type ITableexportV1 interface {
	File(ctx context.Context, req *v1.FileReq) (res *v1.FileRes, err error)
}
