package diagnostic

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"vogo/internal/dao"
	"vogo/internal/library/diagnostics"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy/validation"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

// Target 是可以采集的对象。
type Target struct {
	Type    diagnostics.TargetType
	ID      string
	Name    string
	Detail  string
	Online  bool
	Current bool
}

// agentOnlineStatuses 是能接收命令的 Agent 状态：排空中的 Agent 仍连着网关，只是不再领新任务。
var agentOnlineStatuses = []string{"online", "draining"}

// Targets 返回可以采集的对象：Server 是租约有效的实例（仅平台）；Agent 是本租户的任务 Agent（停用、吊销的不列）。
func Targets(ctx context.Context, targetType diagnostics.TargetType) ([]Target, error) {
	tenantID, err := requireAccess(ctx, targetType)
	if err != nil {
		return nil, err
	}
	if targetType == diagnostics.TargetServer {
		return serverTargets(ctx, nil)
	}
	return agentTargets(ctx, tenantID, 0)
}

// findTarget 查找一个对象：Server 实例只有平台能采，Agent 必须属于本租户。
func findTarget(ctx context.Context, tenantID string, targetType diagnostics.TargetType, targetID string) (Target, error) {
	id, err := strconv.ParseInt(targetID, 10, 64)
	if err != nil || id < 0 {
		return Target{}, inputerror.Invalid("diagnostics.target_not_found")
	}
	var targets []Target
	switch targetType {
	case diagnostics.TargetServer:
		if !validation.IsPlatformTenant(tenantID) {
			return Target{}, inputerror.Invalid("diagnostics.target_not_found")
		}
		targets, err = serverTargets(ctx, &id)
	case diagnostics.TargetAgent:
		if id == 0 {
			return Target{}, inputerror.Invalid("diagnostics.target_not_found")
		}
		targets, err = agentTargets(ctx, tenantID, id)
	default:
		return Target{}, inputerror.Invalid("diagnostics.target_type_invalid")
	}
	if err != nil {
		return Target{}, err
	}
	if len(targets) == 0 {
		return Target{}, inputerror.Invalid("diagnostics.target_not_found")
	}
	return targets[0], nil
}

// serverTargets 返回租约有效的 Server 实例；nodeID 不为空时只查这一个（0 也是有效的节点编号）。
func serverTargets(ctx context.Context, nodeID *int64) ([]Target, error) {
	columns := dao.ServerNodeLease.Columns()
	model := pgmodel.Public(ctx, dao.ServerNodeLease).Where(columns.LeaseUntil + " > NOW()").OrderAsc(columns.NodeId)
	if nodeID != nil {
		model = model.Where(do.ServerNodeLease{NodeId: *nodeID})
	}
	var rows []entity.ServerNodeLease
	if err := model.Scan(&rows); err != nil {
		return nil, err
	}
	current := snowflake.NodeID()
	targets := make([]Target, 0, len(rows))
	for _, row := range rows {
		name := firstNonEmpty(row.PodName, row.Hostname, row.InstanceId)
		targets = append(targets, Target{
			Type: diagnostics.TargetServer, ID: strconv.Itoa(row.NodeId),
			Name: fmt.Sprintf("%s #%d", name, row.NodeId), Detail: row.Ip, Online: true,
			Current: int64(row.NodeId) == current,
		})
	}
	return targets, nil
}

// agentTargets 返回本租户的任务 Agent；agentID 大于 0 时只查这一台。
func agentTargets(ctx context.Context, tenantID string, agentID int64) ([]Target, error) {
	columns := dao.AgentNode.Columns()
	model := dao.AgentNode.Ctx(ctx).
		Where(do.AgentNode{TenantId: tenantID, AgentType: agentmodel.AgentTypeTask}).
		WhereNotIn(columns.Status, []string{"disabled", "revoked"}).
		OrderAsc(columns.Name).OrderAsc(columns.Id)
	if agentID > 0 {
		model = model.Where(do.AgentNode{Id: agentID})
	}
	var rows []entity.AgentNode
	if err := model.Scan(&rows); err != nil {
		return nil, err
	}
	targets := make([]Target, 0, len(rows))
	for _, row := range rows {
		details := make([]string, 0, 3)
		for _, value := range []string{row.Hostname, row.Ip, row.Version} {
			if value != "" {
				details = append(details, value)
			}
		}
		targets = append(targets, Target{
			Type: diagnostics.TargetAgent, ID: strconv.FormatInt(row.Id, 10),
			Name: firstNonEmpty(row.Name, row.AgentId), Detail: strings.Join(details, " "),
			Online: containsString(agentOnlineStatuses, row.Status),
		})
	}
	return targets, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
