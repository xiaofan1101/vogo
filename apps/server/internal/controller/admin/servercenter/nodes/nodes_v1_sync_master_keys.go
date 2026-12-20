package nodes

import (
	"context"

	"vogo/api/admin/servercenter/nodes/v1"
	servercenterservice "vogo/internal/service/servercenter"
)

// SyncMasterKeys 同步本地主密钥到缺少的 Server 节点
func (c *ControllerV1) SyncMasterKeys(ctx context.Context, req *v1.SyncMasterKeysReq) (*v1.SyncMasterKeysRes, error) {
	results, err := servercenterservice.SyncMasterKeys(ctx, req.NodeId, req.All, req.Password, req.Code)
	if err != nil {
		return nil, err
	}
	res := &v1.SyncMasterKeysRes{Results: make([]v1.SyncResultItem, 0, len(results))}
	for _, result := range results {
		res.Results = append(res.Results, v1.SyncResultItem{NodeId: result.NodeID, Name: result.Name,
			Fingerprint: result.Fingerprint, Status: result.Status, Message: result.Message})
	}
	return res, nil
}
