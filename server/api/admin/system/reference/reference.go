// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package reference

import (
	"context"

	"vogo/api/admin/system/reference/v1"
)

type IReferenceV1 interface {
	Options(ctx context.Context, req *v1.OptionsReq) (res *v1.OptionsRes, err error)
}
