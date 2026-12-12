// Package servercenter 是后台「Server 中心」的控制器，只给平台用（路由组挂 PlatformOnly）。
package servercenter

import (
	"context"
	"time"

	v1 "vogo/api/admin/servercenter"
	servercenterservice "vogo/internal/service/servercenter"
)

var ServerCenter = cServerCenter{}

type cServerCenter struct{}

// ServerNodeList Server 节点列表
func (c *cServerCenter) ServerNodeList(ctx context.Context, _ *v1.ServerNodeListReq) (*v1.ServerNodeListRes, error) {
	data, err := servercenterservice.ListNodes(ctx)
	if err != nil {
		return nil, err
	}
	res := &v1.ServerNodeListRes{Items: make([]v1.ServerNodeItem, 0, len(data.Nodes)), MasterKeyMode: data.MasterKeyMode,
		MasterKeys: make([]v1.ServerNodeMasterKeyItem, 0, len(data.MasterKeys))}
	for _, node := range data.Nodes {
		item := v1.ServerNodeItem{NodeId: node.NodeID, Name: node.Name(), Hostname: node.Hostname, PodName: node.PodName,
			InstanceId: node.InstanceID, Ip: node.IP, Version: node.Version, Commit: node.Commit,
			StartedAt: formatTime(node.StartedAt), LastRenewAt: formatTime(node.LastRenewAt), Online: node.Online,
			Current: node.IsCurrent(), MasterKeys: make([]string, 0, len(node.MasterKeys))}
		for _, key := range node.MasterKeys {
			item.MasterKeys = append(item.MasterKeys, key.Fingerprint)
		}
		if node.BuiltAt != nil {
			item.BuiltAt = formatTime(*node.BuiltAt)
		}
		if node.MasterKeysReportedAt != nil {
			item.MasterKeysReportedAt = formatTime(*node.MasterKeysReportedAt)
		}
		res.Items = append(res.Items, item)
	}
	for _, key := range data.MasterKeys {
		res.MasterKeys = append(res.MasterKeys, v1.ServerNodeMasterKeyItem{Fingerprint: key.Fingerprint, GeneratedAt: key.GeneratedAt, Role: key.Role})
	}
	return res, nil
}

// ServerNodeSyncMasterKey 同步本地主密钥到其他 Server 节点
func (c *cServerCenter) ServerNodeSyncMasterKey(ctx context.Context, req *v1.ServerNodeSyncMasterKeyReq) (*v1.ServerNodeSyncMasterKeyRes, error) {
	results, err := servercenterservice.SyncMasterKey(ctx, req.Fingerprint, req.Password, req.Code)
	if err != nil {
		return nil, err
	}
	res := &v1.ServerNodeSyncMasterKeyRes{Results: make([]v1.ServerNodeSyncResultItem, 0, len(results))}
	for _, result := range results {
		res.Results = append(res.Results, v1.ServerNodeSyncResultItem{NodeId: result.NodeID, Name: result.Name, Status: result.Status, Message: result.Message})
	}
	return res, nil
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
