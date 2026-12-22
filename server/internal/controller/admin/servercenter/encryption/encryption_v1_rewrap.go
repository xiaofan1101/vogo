package encryption

import (
	"context"

	"vogo/api/admin/servercenter/encryption/v1"
	encryptionservice "vogo/internal/service/encryption"
)

// Rewrap 启动重新加密
func (c *ControllerV1) Rewrap(ctx context.Context, _ *v1.RewrapReq) (*v1.RewrapRes, error) {
	return &v1.RewrapRes{}, encryptionservice.StartRewrap(ctx)
}
