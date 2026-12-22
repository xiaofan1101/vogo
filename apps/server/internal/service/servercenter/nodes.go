// Package servercenter 是后台「Server中心 → 节点管理」：列出在运行的 Server 进程和它们持有的本地主密钥，查看单台节点的资源情况，
// 并把主密钥同步到缺少的节点。节点身份和上报在 internal/library/servernode，主密钥同步在 internal/service/encryption，
// 资源样本在 internal/service/monitor。
package servercenter

import (
	"context"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/servernode"
	"vogo/internal/model"
	agentmodel "vogo/internal/model/agentmanager"
	agentmanagerservice "vogo/internal/service/agentmanager"
	encryptionservice "vogo/internal/service/encryption"
	monitorservice "vogo/internal/service/monitor"
)

// NodeList 是「Server中心 → 节点管理」页的数据：全部 Server 节点、主密钥来源和要列出的本地主密钥。
type NodeList struct {
	Nodes []servernode.Node
	// Gateways 是在线节点上报的 Agent 网关状态，键是节点号；离线和还没上报的节点不在里面。
	Gateways map[int64]agentmodel.GatewayReport
	Keys     encryptionservice.MasterKeySummary
}

// ListNodes 读 Server 节点表、各节点上报的 Agent 网关状态和加密配置。
func ListNodes(ctx context.Context) (NodeList, error) {
	nodes, err := servernode.List(ctx)
	if err != nil {
		return NodeList{}, err
	}
	keys, err := encryptionservice.MasterKeyOverview(ctx, nodes)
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
	return NodeList{Nodes: nodes, Gateways: gateways, Keys: keys}, nil
}

// NodeMetrics 返回一台节点的资源情况。实例标识对不上（节点号已被新进程接手）时报错，不把别的进程的数据当成它的。
func NodeMetrics(ctx context.Context, nodeID int64, instanceID, rangeName string) (*model.MonitorNodeMetricsOutput, error) {
	nodes, err := servernode.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, node := range nodes {
		if node.NodeID == nodeID && node.InstanceID == instanceID {
			return monitorservice.Default().NodeMetrics(ctx, &model.MonitorNodeMetricsInput{NodeId: nodeID, Hostname: node.Hostname, Range: rangeName})
		}
	}
	return nil, inputerror.Invalid("monitor.server_node_not_found")
}

// SyncMasterKeys 把本地主密钥同步到缺少的在线 Server 节点：all 为 true 时补齐每台在线节点，否则只补 nodeID 这一台，
// 见 encryption.SyncLocalKeys。
func SyncMasterKeys(ctx context.Context, nodeID int64, all bool, password, code string) ([]encryptionservice.SyncResult, error) {
	return encryptionservice.SyncLocalKeys(ctx, encryptionservice.SyncInput{NodeID: nodeID, All: all, Password: password, Code: code})
}
