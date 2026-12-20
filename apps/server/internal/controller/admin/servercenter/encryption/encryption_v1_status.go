package encryption

import (
	"context"
	"time"

	"vogo/api/admin/servercenter/encryption/v1"
	adminservercenterctrl "vogo/internal/controller/admin/servercenter"
	encryptionservice "vogo/internal/service/encryption"
)

// Status 获取加密主密钥状态
func (c *ControllerV1) Status(ctx context.Context, _ *v1.StatusReq) (*v1.StatusRes, error) {
	status, err := encryptionservice.GetStatus(ctx)
	if err != nil {
		return nil, err
	}
	settings := status.Settings
	res := &v1.StatusRes{
		Configured: status.Configured, SigningKeyState: status.SigningKeyState, ReuseSeconds: settings.ReuseSeconds, MaxUses: settings.MaxUses,
		CacheInitialSeconds: settings.CacheInitialSeconds, CacheExtendSeconds: settings.CacheExtendSeconds,
		CacheMaxAgeSeconds: settings.CacheMaxAgeSeconds, CacheMaxEntries: settings.CacheMaxEntries,
		History:     make([]v1.MasterKeyItem, 0, len(settings.History)),
		NodeProbes:  make([]v1.NodeProbe, 0, len(status.NodeProbes)),
		OnlineNodes: status.OnlineNodes, MasterKeys: make([]v1.LocalKeyHoldingItem, 0, len(status.MasterKeys)),
		LocalKeys: make([]v1.LocalKeyItem, 0, len(status.LocalKeys)), LocalKeyDir: status.LocalKeyDir,
	}
	for _, p := range status.NodeProbes {
		res.NodeProbes = append(res.NodeProbes, v1.NodeProbe{NodeId: p.NodeID, Name: p.Name, ProbedAt: adminservercenterctrl.FormatTime(p.At), ProbeStatus: p.Status, ProbeCheck: p.Check, ProbeReason: p.Reason})
	}
	for _, key := range status.MasterKeys {
		res.MasterKeys = append(res.MasterKeys, v1.LocalKeyHoldingItem{Fingerprint: key.Fingerprint, GeneratedAt: key.GeneratedAt,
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
		item := v1.LocalKeyItem{Fingerprint: key.Fingerprint}
		if !key.GeneratedAt.IsZero() {
			item.GeneratedAt = key.GeneratedAt.UTC().Format(time.RFC3339)
		}
		res.LocalKeys = append(res.LocalKeys, item)
	}
	if rewrap, err := encryptionservice.GetRewrapStatus(ctx); err != nil {
		return nil, err
	} else if rewrap != nil {
		res.Rewrap = &v1.RewrapItem{State: rewrap.State, StartedAt: rewrap.StartedAt, FinishedAt: rewrap.FinishedAt,
			StartedBy: rewrap.StartedBy, Fields: rewrap.Fields, Done: rewrap.Done, Rows: rewrap.Rows, Rewrapped: rewrap.Rewrapped,
			Failed: rewrap.Failed, LastError: rewrap.LastError, Remaining: rewrap.Remaining}
	}
	return res, nil
}
