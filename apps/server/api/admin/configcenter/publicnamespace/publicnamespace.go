// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package publicnamespace

import (
	"context"

	"vogo/api/admin/configcenter/publicnamespace/v1"
)

type IPublicnamespaceV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
}
