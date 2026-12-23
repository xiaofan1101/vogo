// Package servercenter 是后台「Server中心 → Server节点」：列出在运行的 Server 进程和它们持有的本地主密钥，查看单台节点的资源情况，
// 并把主密钥同步到缺少的节点。节点身份和上报在 internal/library/servernode，主密钥同步在 internal/service/encryption，
// 资源样本在 internal/service/monitor。
package servercenter

import (
	"context"
	"time"

	"vogo-agent-hostdisk"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/servernode"
	"vogo/internal/model"
	agentmodel "vogo/internal/model/agentmanager"
	agentmanagerservice "vogo/internal/service/agentmanager"
	encryptionservice "vogo/internal/service/encryption"
	monitorservice "vogo/internal/service/monitor"
	cronservice "vogo/internal/service/monitor/cron"
)

// NodeList 是「Server中心 → Server节点」页的数据：全部 Server 节点、主密钥来源和要列出的本地主密钥。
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

// nodeSampleFreshFor 是一条样本多久以内算「现在」的数字；每台节点每分钟采一次，和监控大盘的「采样已过期」同一个标准。
const nodeSampleFreshFor = 5 * time.Minute

// NodeResources 是一台节点的资源情况。
type NodeResources struct {
	*model.MonitorNodeMetricsOutput
	// Stale 为 true 表示节点不在线，或者最近一条样本已经过去太久，数字不代表现在。
	Stale bool
	// Disks 是所在机器最近一次采集的磁盘分区；DisksAt 为空表示还没采到过。
	Disks   []hostdisk.Disk
	DisksAt *time.Time
}

// NodeMetrics 返回一台节点的资源情况。
func NodeMetrics(ctx context.Context, nodeID int64, instanceID, rangeName string) (*NodeResources, error) {
	node, err := findNode(ctx, nodeID, instanceID)
	if err != nil {
		return nil, err
	}
	metrics, err := monitorservice.Default().NodeMetrics(ctx, &model.MonitorNodeMetricsInput{NodeId: nodeID, Hostname: node.Hostname, Range: rangeName})
	if err != nil {
		return nil, err
	}
	resources := &NodeResources{MonitorNodeMetricsOutput: metrics, Disks: node.HostDisks, DisksAt: node.HostDisksAt}
	if metrics.Latest != nil {
		sampledAt, err := time.Parse(time.RFC3339, metrics.Latest.At)
		if err != nil {
			return nil, err
		}
		resources.Stale = !node.Online || time.Since(sampledAt) > nodeSampleFreshFor
	}
	return resources, nil
}

// RunningTasks 返回正在一台节点上执行的定时任务。Server 不执行任务中心的任务，那些由 Agent 执行。
func RunningTasks(ctx context.Context, nodeID int64, instanceID string) ([]model.CronRunningItem, error) {
	node, err := findNode(ctx, nodeID, instanceID)
	if err != nil {
		return nil, err
	}
	return cronservice.RunningOnNode(ctx, bizctx.TenantIDOrDefault(ctx), nodeID, node.StartedAt)
}

// findNode 按节点号和实例标识找节点。实例标识对不上（节点号已被新进程接手）时报错，不把别的进程的数据当成它的。
func findNode(ctx context.Context, nodeID int64, instanceID string) (servernode.Node, error) {
	nodes, err := servernode.List(ctx)
	if err != nil {
		return servernode.Node{}, err
	}
	for _, node := range nodes {
		if node.NodeID == nodeID && node.InstanceID == instanceID {
			return node, nil
		}
	}
	return servernode.Node{}, inputerror.Invalid("monitor.server_node_not_found")
}

// SyncMasterKeys 把本地主密钥同步到缺少的在线 Server 节点：all 为 true 时补齐每台在线节点，否则只补 nodeID 这一台，
// 见 encryption.SyncLocalKeys。
func SyncMasterKeys(ctx context.Context, nodeID int64, all bool, password, code string) ([]encryptionservice.SyncResult, error) {
	return encryptionservice.SyncLocalKeys(ctx, encryptionservice.SyncInput{NodeID: nodeID, All: all, Password: password, Code: code})
}
