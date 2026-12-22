// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package options

import (
	"context"

	"vogo/api/admin/flowcenter/options/v1"
)

type IOptionsV1 interface {
	Options(ctx context.Context, req *v1.OptionsReq) (res *v1.OptionsRes, err error)
}
