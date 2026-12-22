package encryption

import (
	"context"

	"vogo/api/admin/servercenter/encryption/v1"
	"vogo/internal/library/envelope"
	encryptionservice "vogo/internal/service/encryption"
)

// Update 保存加密主密钥
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	err := encryptionservice.Update(ctx, encryptionservice.UpdateInput{
		Master: envelope.MasterKeyConfig{Mode: req.Mode, Provider: req.Provider, Region: req.Region, KeyID: req.KeyId,
			KeyVersion: req.KeyVersion, Endpoint: req.Endpoint, Fingerprint: req.Fingerprint},
		ReuseSeconds: req.ReuseSeconds, MaxUses: req.MaxUses, CacheInitialSeconds: req.CacheInitialSeconds,
		CacheExtendSeconds: req.CacheExtendSeconds, CacheMaxAgeSeconds: req.CacheMaxAgeSeconds, CacheMaxEntries: req.CacheMaxEntries,
		ResetSigningKey: req.ResetSigningKey, Password: req.Password, Code: req.Code,
	})
	return &v1.UpdateRes{}, err
}
