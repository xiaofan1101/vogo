// Package servercenter 是后台「Server中心 → 节点管理」：列出在运行的 Server 进程和它们持有的本地主密钥，并把主密钥同步到缺少的节点。
// 节点身份和上报在 internal/library/servernode，主密钥同步在 internal/service/encryption。
package servercenter

import (
	"context"

	"vogo/internal/library/servernode"
	agentmodel "vogo/internal/model/agentmanager"
	agentmanagerservice "vogo/internal/service/agentmanager"
	encryptionservice "vogo/internal/service/encryption"
)

// NodeList 是「Server中心 → 节点管理」页的数据：全部 Server 节点、主密钥来源和要列出的本地主密钥。
type NodeList struct {
	Nodes []servernode.Node
	// Gateways 是在线节点上报的 Agent 网关状态，键是节点号；离线和还没上报的节点不在里面。
	Gateways      map[int64]agentmodel.GatewayReport
	MasterKeyMode string
	MasterKeys    []encryptionservice.KnownLocalKey
}

// ListNodes 读 Server 节点表、各节点上报的 Agent 网关状态和加密配置。
func ListNodes(ctx context.Context) (NodeList, error) {
	nodes, err := servernode.List(ctx)
	if err != nil {
		return NodeList{}, err
	}
	mode, keys, err := encryptionservice.MasterKeyOverview(ctx, nodes)
	if err != nil {
		return NodeList{}, err
	}
	online := make([]int64, 0, len(nodes))
	for _, node := range nodes {
		if node.Online {
			online = append(online, node.NodeID)
		}
	}
	gateways, err := agentmanagerservice.Default().GatewayReports(ctx, online)
	if err != nil {
		return NodeList{}, err
	}
	return NodeList{Nodes: nodes, Gateways: gateways, MasterKeyMode: mode, MasterKeys: keys}, nil
}

// SyncMasterKeys 把本地主密钥同步到缺少的在线 Server 节点：all 为 true 时补齐每台在线节点，否则只补 nodeID 这一台，
// 见 encryption.SyncLocalKeys。
func SyncMasterKeys(ctx context.Context, nodeID int64, all bool, password, code string) ([]encryptionservice.SyncResult, error) {
	return encryptionservice.SyncLocalKeys(ctx, encryptionservice.SyncInput{NodeID: nodeID, All: all, Password: password, Code: code})
}
