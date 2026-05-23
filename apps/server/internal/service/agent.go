package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/v1"
)

type sAgent struct{}

var agentService = &sAgent{}

func Agent() *sAgent {
	return agentService
}

func (s *sAgent) List(ctx context.Context, req *v1.AgentListReq) (*v1.AgentListRes, error) {
	items, err := listComputeAgents(ctx, req)
	if err != nil {
		return nil, err
	}
	return &v1.AgentListRes{Items: items, Total: len(items)}, nil
}

func (s *sAgent) Approve(ctx context.Context, req *v1.AgentApproveReq) error {
	result, err := g.DB().Ctx(ctx).Exec(ctx, buildComputeAgentApproveSQL(), req.AgentId, req.Remark, time.Now())
	if err != nil {
		return err
	}
	return ensureComputeAgentAffected(result, req.AgentId)
}

func (s *sAgent) Dispatch(ctx context.Context, req *v1.AgentDispatchReq) error {
	status := strings.TrimSpace(req.DispatchStatus)
	if status != "enabled" && status != "disabled" {
		return gerror.New("调度状态只能是 enabled 或 disabled")
	}
	result, err := g.DB().Ctx(ctx).Exec(ctx, buildComputeAgentDispatchSQL(), req.AgentId, status, req.Remark, time.Now())
	if err != nil {
		return err
	}
	return ensureComputeAgentAffected(result, req.AgentId)
}

func (s *sAgent) Reject(ctx context.Context, req *v1.AgentRejectReq) error {
	status := strings.TrimSpace(req.RegisterStatus)
	if status != "rejected" && status != "revoked" {
		return gerror.New("注册状态只能是 rejected 或 revoked")
	}
	result, err := g.DB().Ctx(ctx).Exec(ctx, buildComputeAgentRejectSQL(), req.AgentId, status, req.Remark, time.Now())
	if err != nil {
		return err
	}
	return ensureComputeAgentAffected(result, req.AgentId)
}

func (s *sAgent) FieldList(ctx context.Context, req *v1.AgentFieldListReq) (*v1.AgentFieldListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	items, err := listPersistedComputeAgentFields(ctx, tenantId, req.TaskId)
	if err != nil {
		return nil, err
	}
	return &v1.AgentFieldListRes{Items: items, Total: len(items)}, nil
}

func (s *sAgent) TaskList(ctx context.Context, req *v1.AgentTaskListReq) (*v1.AgentTaskListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	items, err := listPersistedComputeAgentTasks(ctx, tenantId, req.AgentId, req.TaskId)
	if err != nil {
		return nil, err
	}
	return &v1.AgentTaskListRes{Items: items, Total: len(items)}, nil
}

func (s *sAgent) ShardList(ctx context.Context, req *v1.AgentShardListReq) (*v1.AgentShardListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	items, err := listPersistedComputeAgentShards(ctx, tenantId, req.AgentId, req.TaskId)
	if err != nil {
		return nil, err
	}
	return &v1.AgentShardListRes{Items: items, Total: len(items)}, nil
}

func buildComputeAgentApproveSQL() string {
	return `
		UPDATE public.sys_compute_agent
		   SET register_status = 'approved',
		       dispatch_status = 'enabled',
		       approved_at = $3,
		       remark = $2,
		       updated_at = $3
		 WHERE agent_id = $1`
}

func buildComputeAgentDispatchSQL() string {
	return `
		UPDATE public.sys_compute_agent
		   SET dispatch_status = $2,
		       remark = $3,
		       updated_at = $4
		 WHERE agent_id = $1
		   AND register_status = 'approved'`
}

func buildComputeAgentRejectSQL() string {
	return `
		UPDATE public.sys_compute_agent
		   SET register_status = $2,
		       dispatch_status = 'disabled',
		       remark = $3,
		       disabled_at = $4,
		       updated_at = $4
		 WHERE agent_id = $1`
}

func listComputeAgents(ctx context.Context, req *v1.AgentListReq) ([]v1.DataIntegrationAgentItem, error) {
	type agentRow struct {
		AgentId                string    `json:"agent_id"`
		Hostname               string    `json:"hostname"`
		Version                string    `json:"version"`
		Capabilities           string    `json:"capabilities"`
		CertificateFingerprint string    `json:"certificate_fingerprint"`
		RegisterStatus         string    `json:"register_status"`
		DispatchStatus         string    `json:"dispatch_status"`
		OnlineStatus           string    `json:"online_status"`
		Online                 bool      `json:"online"`
		TotalSlots             int       `json:"total_slots"`
		AvailableSlots         int       `json:"available_slots"`
		LastSeenAt             time.Time `json:"last_seen_at"`
		RegisteredAt           time.Time `json:"registered_at"`
		ApprovedAt             time.Time `json:"approved_at"`
		Remark                 string    `json:"remark"`
	}

	where := "1=1"
	args := []any{}
	argIdx := 1
	if strings.TrimSpace(req.AgentId) != "" {
		where += fmt.Sprintf(" AND agent_id ILIKE $%d", argIdx)
		args = append(args, "%"+strings.TrimSpace(req.AgentId)+"%")
		argIdx++
	}
	if strings.TrimSpace(req.RegisterStatus) != "" {
		where += fmt.Sprintf(" AND register_status = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.RegisterStatus))
		argIdx++
	}
	if strings.TrimSpace(req.DispatchStatus) != "" {
		where += fmt.Sprintf(" AND dispatch_status = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.DispatchStatus))
		argIdx++
	}
	if strings.TrimSpace(req.OnlineStatus) != "" {
		where += fmt.Sprintf(" AND online_status = $%d", argIdx)
		args = append(args, strings.TrimSpace(req.OnlineStatus))
		argIdx++
	}
	if strings.TrimSpace(req.Capability) != "" {
		where += fmt.Sprintf(" AND capabilities ? $%d", argIdx)
		args = append(args, strings.TrimSpace(req.Capability))
	}

	var rows []agentRow
	if err := g.DB().Ctx(ctx).Raw(fmt.Sprintf(`
		SELECT agent_id, hostname, version, capabilities::text AS capabilities,
		       certificate_fingerprint, register_status, dispatch_status,
		       CASE
		         WHEN last_seen_at >= NOW() - INTERVAL '2 minutes' THEN 'online'
		         ELSE 'offline'
		       END AS online_status,
		       last_seen_at >= NOW() - INTERVAL '2 minutes' AS online,
		       total_slots, available_slots, last_seen_at, registered_at,
		       approved_at, remark
		  FROM public.sys_compute_agent
		 WHERE %s
		 ORDER BY online DESC, dispatch_status ASC, agent_id ASC
	`, where), args...).Scan(&rows); err != nil {
		return nil, err
	}

	items := make([]v1.DataIntegrationAgentItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, v1.DataIntegrationAgentItem{
			AgentId:                row.AgentId,
			Hostname:               row.Hostname,
			Version:                row.Version,
			Capabilities:           parseJSONStrings(row.Capabilities),
			CertificateFingerprint: row.CertificateFingerprint,
			RegisterStatus:         row.RegisterStatus,
			DispatchStatus:         row.DispatchStatus,
			DispatchAllowed:        row.RegisterStatus == "approved" && row.DispatchStatus == "enabled",
			OnlineStatus:           row.OnlineStatus,
			Online:                 row.Online,
			TotalSlots:             row.TotalSlots,
			AvailableSlots:         row.AvailableSlots,
			LastSeenAt:             formatDataIntegrationAgentTime(row.LastSeenAt),
			RegisteredAt:           formatDataIntegrationAgentTime(row.RegisteredAt),
			ApprovedAt:             formatDataIntegrationAgentTime(row.ApprovedAt),
			Remark:                 row.Remark,
		})
	}
	return items, nil
}

func ensureComputeAgentAffected(result any, agentId string) error {
	if sqlResult, ok := result.(interface{ RowsAffected() (int64, error) }); ok {
		affected, err := sqlResult.RowsAffected()
		if err == nil && affected == 0 {
			return gerror.Newf("Agent 不存在或状态不允许操作: %s", agentId)
		}
	}
	return nil
}
