package agentmanager

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/clusterevent"
	agentmodel "vogo/internal/model/agentmanager"
)

// agentDisconnectChannel 是「立即断开某个 Agent」的节点间通知：停用、删除 Agent 或换证后，处理请求的节点断开本机连接，
// 再通知其他 Server 节点断开它们那里的连接。通知丢了由心跳时的鉴权复核兜底（最长一个心跳间隔）。
const agentDisconnectChannel = "vogo:agent-manager:disconnect"

type agentDisconnectEvent struct {
	TenantId             string `json:"tenantId"`
	RuntimeEnvironmentId int64  `json:"runtimeEnvironmentId"`
	AgentType            string `json:"agentType"`
	AgentId              string `json:"agentId"`
}

// disconnectAgents 断开这些 Agent 在全部 Server 节点上的连接：先断本节点的，再通知其他节点。调用方要在改状态的事务
// 提交之后调用：提交前断开的话，Agent 立刻重连时鉴权读到的还是旧状态。
func (s *Service) disconnectAgents(ctx context.Context, identities []agentmodel.Identity) {
	for _, identity := range identities {
		s.registry.Disconnect(identity.TenantId, identity.RuntimeEnvironmentId, identity.AgentType, identity.AgentId)
		event := agentDisconnectEvent{
			TenantId: identity.TenantId, RuntimeEnvironmentId: identity.RuntimeEnvironmentId,
			AgentType: identity.AgentType, AgentId: identity.AgentId,
		}
		if err := clusterevent.Publish(ctx, agentDisconnectChannel, event); err != nil {
			g.Log().Warningf(ctx, "通知其他节点断开 Agent 失败，等心跳复核时断开 tenant=%s environment=%d type=%s agent=%s error=%s",
				safeLogValue(identity.TenantId), identity.RuntimeEnvironmentId, safeLogValue(identity.AgentType),
				safeLogValue(identity.AgentId), agentManagerLogDetail(err))
		}
	}
}

// handleDisconnectEvent 断开其他节点通知的 Agent 在本节点上的连接。
func (s *Service) handleDisconnectEvent(ctx context.Context, payload json.RawMessage) {
	var event agentDisconnectEvent
	if err := json.Unmarshal(payload, &event); err != nil || event.TenantId == "" || event.AgentId == "" {
		g.Log().Warningf(ctx, "Agent 断开通知格式不正确，已忽略")
		return
	}
	s.registry.Disconnect(event.TenantId, event.RuntimeEnvironmentId, event.AgentType, event.AgentId)
}
