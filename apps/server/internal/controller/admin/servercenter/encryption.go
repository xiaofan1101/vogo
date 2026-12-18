package servercenter

import (
	"context"
	"time"

	v1 "vogo/api/admin/servercenter"
	"vogo/internal/library/envelope"
	encryptionservice "vogo/internal/service/encryption"
)

var Encryption = cEncryption{}

type cEncryption struct{}

// Status 获取加密主密钥状态
func (c *cEncryption) Status(ctx context.Context, _ *v1.EncryptionStatusReq) (*v1.EncryptionStatusRes, error) {
	status, err := encryptionservice.GetStatus(ctx)
	if err != nil {
		return nil, err
	}
	settings := status.Settings
	res := &v1.EncryptionStatusRes{
		Configured: status.Configured, SigningKeyState: status.SigningKeyState, ReuseSeconds: settings.ReuseSeconds, MaxUses: settings.MaxUses,
		CacheInitialSeconds: settings.CacheInitialSeconds, CacheExtendSeconds: settings.CacheExtendSeconds,
		CacheMaxAgeSeconds: settings.CacheMaxAgeSeconds, CacheMaxEntries: settings.CacheMaxEntries,
		History:     make([]v1.EncryptionMasterKeyItem, 0, len(settings.History)),
		NodeProbes:  make([]v1.EncryptionNodeProbe, 0, len(status.NodeProbes)),
		OnlineNodes: status.OnlineNodes, MasterKeys: make([]v1.EncryptionLocalKeyHoldingItem, 0, len(status.MasterKeys)),
		LocalKeys: make([]v1.EncryptionLocalKeyItem, 0, len(status.LocalKeys)), LocalKeyDir: status.LocalKeyDir,
	}
	for _, p := range status.NodeProbes {
		res.NodeProbes = append(res.NodeProbes, v1.EncryptionNodeProbe{NodeId: p.NodeID, Name: p.Name, ProbedAt: formatTime(p.At), ProbeStatus: p.Status, ProbeCheck: p.Check, ProbeReason: p.Reason})
	}
	for _, key := range status.MasterKeys {
		res.MasterKeys = append(res.MasterKeys, v1.EncryptionLocalKeyHoldingItem{Fingerprint: key.Fingerprint, GeneratedAt: key.GeneratedAt,
			Role: key.Role, Held: key.Held, MissingNodes: key.Missing})
	}
	if settings.Current != nil {
		item := masterKeyItem(*settings.Current)
		res.Current = &item
	}
	for _, config := range settings.History {
		res.History = append(res.History, masterKeyItem(config))
	}
	for _, key := range status.LocalKeys {
		item := v1.EncryptionLocalKeyItem{Fingerprint: key.Fingerprint}
		if !key.GeneratedAt.IsZero() {
			item.GeneratedAt = key.GeneratedAt.UTC().Format(time.RFC3339)
		}
		res.LocalKeys = append(res.LocalKeys, item)
	}
	if rewrap, err := encryptionservice.GetRewrapStatus(ctx); err != nil {
		return nil, err
	} else if rewrap != nil {
		res.Rewrap = &v1.EncryptionRewrapItem{State: rewrap.State, StartedAt: rewrap.StartedAt, FinishedAt: rewrap.FinishedAt,
			StartedBy: rewrap.StartedBy, Fields: rewrap.Fields, Done: rewrap.Done, Rows: rewrap.Rows, Rewrapped: rewrap.Rewrapped,
			Failed: rewrap.Failed, LastError: rewrap.LastError, Remaining: rewrap.Remaining}
	}
	return res, nil
}

// Rewrap 启动重新加密
func (c *cEncryption) Rewrap(ctx context.Context, _ *v1.EncryptionRewrapReq) (*v1.EncryptionRewrapRes, error) {
	return &v1.EncryptionRewrapRes{}, encryptionservice.StartRewrap(ctx)
}

// HistoryRemove 删除历史主密钥
func (c *cEncryption) HistoryRemove(ctx context.Context, req *v1.EncryptionHistoryRemoveReq) (*v1.EncryptionHistoryRemoveRes, error) {
	return &v1.EncryptionHistoryRemoveRes{}, encryptionservice.RemoveHistory(ctx, req.Ref, req.Password, req.Code)
}

// Save 保存加密主密钥
func (c *cEncryption) Save(ctx context.Context, req *v1.EncryptionSaveReq) (*v1.EncryptionSaveRes, error) {
	err := encryptionservice.Save(ctx, encryptionservice.SaveInput{
		Master: envelope.MasterKeyConfig{Mode: req.Mode, Provider: req.Provider, Region: req.Region, KeyID: req.KeyId,
			KeyVersion: req.KeyVersion, Endpoint: req.Endpoint, Fingerprint: req.Fingerprint},
		ReuseSeconds: req.ReuseSeconds, MaxUses: req.MaxUses, CacheInitialSeconds: req.CacheInitialSeconds,
		CacheExtendSeconds: req.CacheExtendSeconds, CacheMaxAgeSeconds: req.CacheMaxAgeSeconds, CacheMaxEntries: req.CacheMaxEntries,
		ResetSigningKey: req.ResetSigningKey, Password: req.Password, Code: req.Code,
	})
	return &v1.EncryptionSaveRes{}, err
}

// GenerateLocalKey 生成本地主密钥
func (c *cEncryption) GenerateLocalKey(ctx context.Context, _ *v1.EncryptionGenerateKeyReq) (*v1.EncryptionGenerateKeyRes, error) {
	generated, err := encryptionservice.GenerateLocalKey(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.EncryptionGenerateKeyRes{Fingerprint: generated.Fingerprint, FileName: generated.FileName, Dir: generated.Dir}, nil
}

func masterKeyItem(config envelope.MasterKeyConfig) v1.EncryptionMasterKeyItem {
	return v1.EncryptionMasterKeyItem{Mode: config.Mode, Provider: config.Provider, Region: config.Region, KeyId: config.KeyID,
		KeyVersion: config.KeyVersion, Endpoint: config.Endpoint, Fingerprint: config.Fingerprint, Ref: config.Ref().String(), AddedAt: config.AddedAt, RetiredAt: config.RetiredAt}
}
