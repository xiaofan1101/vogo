package agentmanager

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	adminapi "vogo/api/admin/agentmanager"
	"vogo/internal/consts"
	agentmodel "vogo/internal/model/agentmanager"
	agentmanagerService "vogo/internal/service/agentmanager"
)

var AgentManager = cAgentManager{}

type cAgentManager struct{}

func (c *cAgentManager) ConnectionList(ctx context.Context, req *adminapi.ConnectionListReq) (*adminapi.ConnectionListRes, error) {
	_ = req
	request := g.RequestFromCtx(ctx)
	if request == nil {
		return nil, missingTenantContextError()
	}
	tenantID := strings.TrimSpace(request.GetCtxVar(consts.CtxKeyTenantId).String())
	if tenantID == "" {
		return nil, missingTenantContextError()
	}
	snapshots, err := agentmanagerService.AgentManager().ConnectionSnapshots(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	items := make([]adminapi.ConnectionItem, 0, len(snapshots))
	for _, snapshot := range snapshots {
		items = append(items, toAPIConnection(snapshot))
	}
	return &adminapi.ConnectionListRes{Items: items}, nil
}

func toAPIConnection(snapshot agentmodel.ConnectionSnapshot) adminapi.ConnectionItem {
	channels := make([]adminapi.ChannelItem, 0, len(snapshot.Channels))
	for _, channel := range snapshot.Channels {
		channels = append(channels, adminapi.ChannelItem{
			Channel: string(channel.Channel), Connected: channel.Connected,
			ConnectedAt: formatTime(channel.ConnectedAt), LastSeenAt: formatTime(channel.LastSeenAt),
			RemoteAddress: channel.RemoteAddress,
		})
	}
	return adminapi.ConnectionItem{
		AgentId: snapshot.AgentId, MachineId: snapshot.MachineId, AgentType: snapshot.AgentType,
		EnvironmentId: snapshot.RuntimeEnvironmentId, EnvironmentCode: snapshot.EnvironmentCode,
		ProtocolVersion: snapshot.ProtocolVersion, ServerNode: snapshot.ServerNode,
		CertificateFingerprint: snapshot.CertificateFingerprint, Channels: channels,
	}
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func missingTenantContextError() error {
	return gerror.NewCode(gcode.New(consts.CodeInvalidToken, "", nil), "租户上下文缺失")
}
