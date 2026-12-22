// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package environment

import (
	"context"

	"vogo/api/admin/jobcenter/environment/v1"
)

type IEnvironmentV1 interface {
	Options(ctx context.Context, req *v1.OptionsReq) (res *v1.OptionsRes, err error)
}
