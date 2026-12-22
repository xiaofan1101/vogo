// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package publicconfig

import (
	"context"

	"vogo/api/admin/tenant/publicconfig/v1"
)

type IPublicconfigV1 interface {
	Config(ctx context.Context, req *v1.ConfigReq) (res *v1.ConfigRes, err error)
}
