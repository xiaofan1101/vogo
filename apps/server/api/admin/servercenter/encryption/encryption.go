// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package encryption

import (
	"context"

	"vogo/api/admin/servercenter/encryption/v1"
)

type IEncryptionV1 interface {
	GenerateKey(ctx context.Context, req *v1.GenerateKeyReq) (res *v1.GenerateKeyRes, err error)
	HistoryRemove(ctx context.Context, req *v1.HistoryRemoveReq) (res *v1.HistoryRemoveRes, err error)
	Rewrap(ctx context.Context, req *v1.RewrapReq) (res *v1.RewrapRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
