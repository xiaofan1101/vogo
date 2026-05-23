package agent

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

type sAgent struct{}

var agentService = &sAgent{}

func Agent() *sAgent {
	return agentService
}

func (s *sAgent) List(ctx context.Context, in model.AgentListInput) (*model.AgentListOutput, error) {
	items, err := listComputeAgents(ctx, in)
	if err != nil {
		return nil, err
	}
	return &model.AgentListOutput{Items: items, Total: len(items)}, nil
}

func (s *sAgent) Approve(ctx context.Context, in model.AgentStatusInput) error {
	result, err := dao.SysComputeAgent.Ctx(ctx).
		Where(do.SysComputeAgent{AgentId: in.AgentId}).
		Data(do.SysComputeAgent{
			RegisterStatus: "approved",
			DispatchStatus: "enabled",
			ApprovedAt:     gtime.Now(),
			Remark:         in.Remark,
		}).
		Update()
	if err != nil {
		return err
	}
	return ensureComputeAgentAffected(result, in.AgentId)
}

func (s *sAgent) Dispatch(ctx context.Context, in model.AgentDispatchInput) error {
	status := strings.TrimSpace(in.DispatchStatus)
	if status != "enabled" && status != "disabled" {
		return gerror.New("调度状态只能是 enabled 或 disabled")
	}
	result, err := dao.SysComputeAgent.Ctx(ctx).
		Where(do.SysComputeAgent{AgentId: in.AgentId, RegisterStatus: "approved"}).
		Data(do.SysComputeAgent{DispatchStatus: status, Remark: in.Remark}).
		Update()
	if err != nil {
		return err
	}
	return ensureComputeAgentAffected(result, in.AgentId)
}

func (s *sAgent) Reject(ctx context.Context, in model.AgentRejectInput) error {
	status := strings.TrimSpace(in.RegisterStatus)
	if status != "rejected" && status != "revoked" {
		return gerror.New("注册状态只能是 rejected 或 revoked")
	}
	result, err := dao.SysComputeAgent.Ctx(ctx).
		Where(do.SysComputeAgent{AgentId: in.AgentId}).
		Data(do.SysComputeAgent{
			RegisterStatus: status,
			DispatchStatus: "disabled",
			DisabledAt:     gtime.Now(),
			Remark:         in.Remark,
		}).
		Update()
	if err != nil {
		return err
	}
	return ensureComputeAgentAffected(result, in.AgentId)
}

func (s *sAgent) FieldList(ctx context.Context, in model.AgentFieldListInput) (*model.AgentFieldListOutput, error) {
	tenantId := tenantIdFromContext(ctx)
	items, err := listPersistedComputeAgentFields(ctx, tenantId, in.TaskId)
	if err != nil {
		return nil, err
	}
	return &model.AgentFieldListOutput{Items: items, Total: len(items)}, nil
}

func (s *sAgent) TaskList(ctx context.Context, in model.AgentTaskListInput) (*model.AgentTaskListOutput, error) {
	tenantId := tenantIdFromContext(ctx)
	items, err := listPersistedComputeAgentTasks(ctx, tenantId, in.AgentId, in.TaskId)
	if err != nil {
		return nil, err
	}
	return &model.AgentTaskListOutput{Items: items, Total: len(items)}, nil
}

func (s *sAgent) ShardList(ctx context.Context, in model.AgentShardListInput) (*model.AgentShardListOutput, error) {
	tenantId := tenantIdFromContext(ctx)
	items, err := listPersistedComputeAgentShards(ctx, tenantId, in.AgentId, in.TaskId)
	if err != nil {
		return nil, err
	}
	return &model.AgentShardListOutput{Items: items, Total: len(items)}, nil
}

func listComputeAgents(ctx context.Context, in model.AgentListInput) ([]model.AgentItem, error) {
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

	dbModel := dao.SysComputeAgent.Ctx(ctx)
	if strings.TrimSpace(in.AgentId) != "" {
		dbModel = dbModel.Where("agent_id ILIKE ?", "%"+strings.TrimSpace(in.AgentId)+"%")
	}
	if strings.TrimSpace(in.RegisterStatus) != "" {
		dbModel = dbModel.Where("register_status", strings.TrimSpace(in.RegisterStatus))
	}
	if strings.TrimSpace(in.DispatchStatus) != "" {
		dbModel = dbModel.Where("dispatch_status", strings.TrimSpace(in.DispatchStatus))
	}
	if strings.TrimSpace(in.OnlineStatus) != "" {
		dbModel = dbModel.Where("online_status", strings.TrimSpace(in.OnlineStatus))
	}
	if strings.TrimSpace(in.Capability) != "" {
		raw, _ := json.Marshal([]string{strings.TrimSpace(in.Capability)})
		dbModel = dbModel.Where("capabilities @> ?::jsonb", string(raw))
	}

	var rows []agentRow
	if err := dbModel.
		Fields(`agent_id, hostname, version, capabilities::text AS capabilities,
			certificate_fingerprint, register_status, dispatch_status,
			CASE WHEN last_seen_at >= NOW() - INTERVAL '2 minutes' THEN 'online' ELSE 'offline' END AS online_status,
			last_seen_at >= NOW() - INTERVAL '2 minutes' AS online,
			total_slots, available_slots, last_seen_at, registered_at, approved_at, remark`).
		Order("online DESC, dispatch_status ASC, agent_id ASC").
		Scan(&rows); err != nil {
		return nil, err
	}

	items := make([]model.AgentItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.AgentItem{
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

func listPersistedComputeAgentFields(ctx context.Context, tenantId string, taskId int64) ([]model.AgentFieldItem, error) {
	type fieldRow struct {
		TaskId       int64     `json:"task_id"`
		FieldPath    string    `json:"field_path"`
		FieldType    string    `json:"field_type"`
		TypeStats    string    `json:"type_stats"`
		SampleValues string    `json:"sample_values"`
		Count        int64     `json:"count"`
		NullCount    int64     `json:"null_count"`
		AgentIds     string    `json:"agent_ids"`
		FirstSeenAt  time.Time `json:"first_seen_at"`
		LastSeenAt   time.Time `json:"last_seen_at"`
	}

	var rows []fieldRow
	if err := dao.SysComputeAgentFieldProfile.Ctx(ctx).
		Fields("task_id, field_path, field_type, type_stats::text AS type_stats, sample_values::text AS sample_values, count, null_count, agent_ids::text AS agent_ids, first_seen_at, last_seen_at").
		Where(do.SysComputeAgentFieldProfile{TenantId: tenantId, TaskId: taskId}).
		Order("field_path ASC").
		Scan(&rows); err != nil {
		return nil, err
	}

	items := make([]model.AgentFieldItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.AgentFieldItem{
			TaskId:       row.TaskId,
			FieldPath:    row.FieldPath,
			FieldType:    row.FieldType,
			TypeStats:    parseJSONInt64Map(row.TypeStats),
			SampleValues: parseJSONStrings(row.SampleValues),
			Count:        row.Count,
			NullCount:    row.NullCount,
			AgentIds:     parseJSONStrings(row.AgentIds),
			FirstSeenAt:  formatDataIntegrationAgentTime(row.FirstSeenAt),
			LastSeenAt:   formatDataIntegrationAgentTime(row.LastSeenAt),
		})
	}
	return items, nil
}

func listPersistedComputeAgentTasks(ctx context.Context, tenantId, agentId string, taskId int64) ([]model.AgentTaskItem, error) {
	type taskRow struct {
		TenantId      string    `json:"tenant_id"`
		AgentId       string    `json:"agent_id"`
		TaskId        int64     `json:"task_id"`
		TaskCode      string    `json:"task_code"`
		SourceType    string    `json:"source_type"`
		Status        string    `json:"status"`
		ShardCount    int       `json:"shard_count"`
		ConfigVersion int64     `json:"config_version"`
		ReadTps       float64   `json:"read_tps"`
		CleanTps      float64   `json:"clean_tps"`
		OutputTps     float64   `json:"output_tps"`
		LastSeenAt    time.Time `json:"last_seen_at"`
	}

	dbModel := dao.SysComputeAgentTaskStatus.Ctx(ctx).Where(do.SysComputeAgentTaskStatus{TenantId: tenantId})
	if agentId != "" {
		dbModel = dbModel.Where("agent_id", agentId)
	}
	if taskId > 0 {
		dbModel = dbModel.Where("task_id", taskId)
	}

	var rows []taskRow
	if err := dbModel.
		Fields("tenant_id, agent_id, task_id, task_code, source_type, status, shard_count, config_version, read_tps, clean_tps, output_tps, last_seen_at").
		Order("agent_id ASC, task_id ASC").
		Scan(&rows); err != nil {
		return nil, err
	}

	items := make([]model.AgentTaskItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.AgentTaskItem{
			TenantId:      row.TenantId,
			AgentId:       row.AgentId,
			TaskId:        row.TaskId,
			TaskCode:      row.TaskCode,
			SourceType:    row.SourceType,
			Status:        row.Status,
			ShardCount:    row.ShardCount,
			ConfigVersion: row.ConfigVersion,
			ReadTps:       row.ReadTps,
			CleanTps:      row.CleanTps,
			OutputTps:     row.OutputTps,
			LastSeenAt:    formatDataIntegrationAgentTime(row.LastSeenAt),
		})
	}
	return items, nil
}

func listPersistedComputeAgentShards(ctx context.Context, tenantId, agentId string, taskId int64) ([]model.AgentShardItem, error) {
	type shardRow struct {
		TenantId      string    `json:"tenant_id"`
		AgentId       string    `json:"agent_id"`
		TaskId        int64     `json:"task_id"`
		ShardKey      string    `json:"shard_key"`
		Status        string    `json:"status"`
		ConfigVersion int64     `json:"config_version"`
		Checkpoint    string    `json:"checkpoint"`
		LastSeenAt    time.Time `json:"last_seen_at"`
	}

	dbModel := dao.SysComputeAgentShardStatus.Ctx(ctx).Where(do.SysComputeAgentShardStatus{TenantId: tenantId})
	if agentId != "" {
		dbModel = dbModel.Where("agent_id", agentId)
	}
	if taskId > 0 {
		dbModel = dbModel.Where("task_id", taskId)
	}

	var rows []shardRow
	if err := dbModel.
		Fields("tenant_id, agent_id, task_id, shard_key, status, config_version, checkpoint, last_seen_at").
		Order("task_id ASC, shard_key ASC").
		Scan(&rows); err != nil {
		return nil, err
	}

	items := make([]model.AgentShardItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.AgentShardItem{
			TenantId:      row.TenantId,
			AgentId:       row.AgentId,
			TaskId:        row.TaskId,
			ShardKey:      row.ShardKey,
			Status:        row.Status,
			ConfigVersion: row.ConfigVersion,
			Checkpoint:    row.Checkpoint,
			LastSeenAt:    formatDataIntegrationAgentTime(row.LastSeenAt),
		})
	}
	return items, nil
}

func tenantIdFromContext(ctx context.Context) string {
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		if v := r.GetCtxVar(consts.CtxKeyTenantId); !v.IsEmpty() {
			return v.String()
		}
	}
	return "default"
}

func parseJSONStrings(raw string) []string {
	var result []string
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return []string{}
	}
	if result == nil {
		return []string{}
	}
	return result
}

func parseJSONInt64Map(raw string) map[string]int64 {
	var result map[string]int64
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return map[string]int64{}
	}
	if result == nil {
		return map[string]int64{}
	}
	return result
}

func formatDataIntegrationAgentTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339)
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
