package encryption

import (
	encryptionv1 "vogo/api/admin/servercenter/encryption/v1"
	"vogo/internal/library/envelope"
)

func masterKeyItem(config envelope.MasterKeyConfig) encryptionv1.MasterKeyItem {
	return encryptionv1.MasterKeyItem{Mode: config.Mode, Provider: config.Provider, Region: config.Region, KeyId: config.KeyID,
		KeyVersion: config.KeyVersion, Endpoint: config.Endpoint, Fingerprint: config.Fingerprint, Ref: config.Ref().String(), AddedAt: config.AddedAt, RetiredAt: config.RetiredAt}
}
