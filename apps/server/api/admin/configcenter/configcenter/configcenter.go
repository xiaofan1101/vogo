// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package configcenter

import (
	"context"

	"vogo/api/admin/configcenter/configcenter/v1"
)

type IConfigcenterV1 interface {
	Search(ctx context.Context, req *v1.SearchReq) (res *v1.SearchRes, err error)
}
