package agentmanager

import (
	"context"
	"encoding/json"
	"strconv"

	agentmodel "vogo/internal/model/agentmanager"
)

// gatewayReportKeyPrefix 后面是 Server 节点号（server_node.node_id），值是这个节点上报的网关状态（JSON），
// 和连接目录同一个循环写、同样的过期时间。
const gatewayReportKeyPrefix = "vogo:agent-manager:gateway:"

func gatewayReportKey(serverNodeID int64) string {
	return gatewayReportKeyPrefix + strconv.FormatInt(serverNodeID, 10)
}

// gatewayReport 是本节点 Agent 网关此刻的状态。
func (s *Service) gatewayReport() agentmodel.GatewayReport {
	state := s.gatewayRuntimeStatus()
	report := agentmodel.GatewayReport{Running: state.Running, Address: state.Address, Agents: s.registry.AgentCount()}
	if !state.Running {
		report.Reason = state.Reason
	}
	return report
}

func writeGatewayReport(ctx context.Context, serverNodeID int64, report agentmodel.GatewayReport) error {
	client, err := directoryRedis()
	if err != nil {
		return err
	}
	value, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return client.SetEX(ctx, gatewayReportKey(serverNodeID), string(value), int64(connectionDirectoryTTL.Seconds()))
}

func clearGatewayReport(ctx context.Context, serverNodeID int64) error {
	client, err := directoryRedis()
	if err != nil {
		return err
	}
	_, err = client.Del(ctx, gatewayReportKey(serverNodeID))
	return err
}

// GatewayReports 返回几个 Server 节点最近上报的 Agent 网关状态，键是节点号；没上报或已过期的节点不在结果里。
func (s *Service) GatewayReports(ctx context.Context, serverNodeIDs []int64) (map[int64]agentmodel.GatewayReport, error) {
	reports := make(map[int64]agentmodel.GatewayReport, len(serverNodeIDs))
	if len(serverNodeIDs) == 0 {
		return reports, nil
	}
	client, err := directoryRedis()
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(serverNodeIDs))
	for _, id := range serverNodeIDs {
		keys = append(keys, gatewayReportKey(id))
	}
	values, err := client.MGet(ctx, keys...)
	if err != nil {
		return nil, err
	}
	for _, id := range serverNodeIDs {
		value := values[gatewayReportKey(id)]
		var report agentmodel.GatewayReport
		if value.IsNil() || json.Unmarshal(value.Bytes(), &report) != nil {
			continue
		}
		reports[id] = report
	}
	return reports, nil
}
