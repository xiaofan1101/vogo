package nodes

import (
	"context"

	"vogo/api/admin/servercenter/nodes/v1"
	adminservercenterctrl "vogo/internal/controller/admin/servercenter"
	servercenterservice "vogo/internal/service/servercenter"
)

// GetList Server 节点列表
func (c *ControllerV1) GetList(ctx context.Context, _ *v1.GetListReq) (*v1.GetListRes, error) {
	data, err := servercenterservice.ListNodes(ctx)
	if err != nil {
		return nil, err
	}
	res := &v1.GetListRes{Items: make([]v1.Item, 0, len(data.Nodes)), MasterKeyMode: data.Keys.Mode,
		MasterKeys: make([]v1.MasterKeyItem, 0, len(data.Keys.Keys))}
	probes := make(map[int64]*v1.ProbeItem, len(data.Keys.Probes))
	for _, probe := range data.Keys.Probes {
		probes[probe.NodeID] = &v1.ProbeItem{ProbedAt: adminservercenterctrl.FormatTime(probe.At), ProbeStatus: probe.Status,
			ProbeCheck: probe.Check, ProbeReason: probe.Reason}
	}
	for _, node := range data.Nodes {
		item := v1.Item{NodeId: node.NodeID, Name: node.Name(), Hostname: node.Hostname, PodName: node.PodName,
			InstanceId: node.InstanceID, Ip: node.IP, Version: node.Version, Commit: node.Commit,
			StartedAt: adminservercenterctrl.FormatTime(node.StartedAt), LastRenewAt: adminservercenterctrl.FormatTime(node.LastRenewAt), Online: node.Online,
			Current: node.IsCurrent(), Probe: probes[node.NodeID], MasterKeys: make([]string, 0, len(node.MasterKeys))}
		for _, key := range node.MasterKeys {
			item.MasterKeys = append(item.MasterKeys, key.Fingerprint)
		}
		if node.BuiltAt != nil {
			item.BuiltAt = adminservercenterctrl.FormatTime(*node.BuiltAt)
		}
		if node.MasterKeysReportedAt != nil {
			item.MasterKeysReportedAt = adminservercenterctrl.FormatTime(*node.MasterKeysReportedAt)
		}
		if gateway, reported := data.Gateways[node.NodeID]; reported {
			item.Gateway = &v1.GatewayItem{Running: gateway.Running, Reason: gateway.Reason, Address: gateway.Address, Agents: gateway.Agents}
		}
		res.Items = append(res.Items, item)
	}
	for _, key := range data.Keys.Keys {
		res.MasterKeys = append(res.MasterKeys, v1.MasterKeyItem{Fingerprint: key.Fingerprint, GeneratedAt: key.GeneratedAt, Role: key.Role})
	}
	return res, nil
}
