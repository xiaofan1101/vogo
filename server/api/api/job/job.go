// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package job

import (
	"context"

	"vogo/api/api/job/v1"
)

type IJobV1 interface {
	Trigger(ctx context.Context, req *v1.TriggerReq) (res *v1.TriggerRes, err error)
}
