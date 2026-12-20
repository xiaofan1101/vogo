package encryption

import (
	"context"

	"vogo/api/admin/servercenter/encryption/v1"
	encryptionservice "vogo/internal/service/encryption"
)

// GenerateKey 生成本地主密钥
func (c *ControllerV1) GenerateKey(ctx context.Context, _ *v1.GenerateKeyReq) (*v1.GenerateKeyRes, error) {
	generated, err := encryptionservice.GenerateLocalKey(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.GenerateKeyRes{Fingerprint: generated.Fingerprint, FileName: generated.FileName, Dir: generated.Dir}, nil
}
