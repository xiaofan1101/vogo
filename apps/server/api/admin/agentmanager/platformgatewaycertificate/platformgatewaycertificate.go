// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package platformgatewaycertificate

import (
	"context"

	"vogo/api/admin/agentmanager/platformgatewaycertificate/v1"
)

type IPlatformgatewaycertificateV1 interface {
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
