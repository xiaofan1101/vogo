package agentmanager

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/agentsecret"
	"vogo/utility"
)

func (s *Service) DiagnosticList(ctx context.Context, input agentmodel.DiagnosticListInput) (*agentmodel.DiagnosticListOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	tenantID := tenantIDFromContext(ctx)
	page, pageSize := normalizePage(input.Page, input.PageSize)
	model := dao.AgentDiagnosticSample.Ctx(ctx).As("d").
		LeftJoin(dao.AgentRuntimeEnvironment.Table()+" e", "e.tenant_id=d.tenant_id AND e.id=d.runtime_environment_id").
		LeftJoin(dao.AgentNode.Table()+" n", "n.tenant_id=d.tenant_id AND n.id=d.node_id").
		Where("d.tenant_id", tenantID)
	if input.RuntimeEnvironmentId > 0 {
		model = model.Where("d.runtime_environment_id", input.RuntimeEnvironmentId)
	}
	if input.NodeId > 0 {
		model = model.Where("d.node_id", input.NodeId)
	}
	if value := strings.TrimSpace(input.AgentType); value != "" {
		model = model.Where("d.agent_type", value)
	}
	if value := strings.TrimSpace(input.CollectedFrom); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return nil, adminInputError("诊断开始时间格式无效")
		}
		model = model.WhereGTE("d.collected_at", parsed)
	}
	if value := strings.TrimSpace(input.CollectedTo); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return nil, adminInputError("诊断结束时间格式无效")
		}
		model = model.WhereLTE("d.collected_at", parsed)
	}
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		entity.AgentDiagnosticSample
		EnvironmentName string `json:"environment_name"`
		AgentId         string `json:"agent_id"`
		AgentName       string `json:"agent_name"`
	}
	model = model.Fields("d.*,e.name AS environment_name,n.agent_id,n.name AS agent_name")
	if err = model.Order("d.collected_at DESC").Page(page, pageSize).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.DiagnosticItem, 0, len(rows))
	for _, row := range rows {
		metrics, err := jsonObject(row.HandlerMetrics)
		if err != nil {
			return nil, err
		}
		items = append(items, agentmodel.DiagnosticItem{
			Id: row.Id, RuntimeEnvironmentId: row.RuntimeEnvironmentId, EnvironmentName: row.EnvironmentName,
			NodeId: row.NodeId, AgentId: row.AgentId, AgentName: row.AgentName, AgentType: row.AgentType,
			CollectedAt: formatDBTime(row.CollectedAt), CpuPercent: row.CpuPercent, MemoryBytes: row.MemoryBytes,
			HeapBytes: row.HeapBytes, DiskFreeBytes: row.DiskFreeBytes, Goroutines: row.Goroutines,
			GcPauseNs: row.GcPauseNs, OpenFds: row.OpenFds, RunningTasks: row.RunningTasks,
			QueueDepth: row.QueueDepth, SpoolBytes: row.SpoolBytes, OutboxItems: row.OutboxItems,
			DeadLetterItems: row.DeadLetterItems, ReconnectCount: row.ReconnectCount,
			WebsocketRttMs: row.WebsocketRttMs, HandlerMetrics: metrics,
		})
	}
	return &agentmodel.DiagnosticListOutput{Items: items, Total: total}, nil
}

func (s *Service) AgentConfiguration(ctx context.Context, identity agentmodel.Identity, request agentmodel.ConfigGetRequest) (*agentmodel.ConfigGetResponse, error) {
	var row entity.AgentConfiguration
	var acknowledged bool
	err := s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		if err := normalizeOptionalScan(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{TenantId: identity.TenantId, RuntimeEnvironmentId: identity.RuntimeEnvironmentId,
				AgentType: identity.AgentType, Status: "enabled"}).Where("deleted_at IS NULL").Scan(&row)); err != nil {
			return err
		}
		if row.Id > 0 && request.KnownRevision == row.Revision {
			acknowledged = true
			_, err := tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
				Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId,
					RuntimeEnvironmentId: identity.RuntimeEnvironmentId, AgentType: identity.AgentType}).
				Data(do.AgentNode{ConfigRevision: row.Revision}).Update()
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if row.Id == 0 {
		return nil, publicAuthError("Agent 配置不存在或未启用")
	}
	if acknowledged {
		return &agentmodel.ConfigGetResponse{Revision: row.Revision, Changed: false}, nil
	}
	settings, err := jsonObject(row.Settings)
	if err != nil {
		return nil, err
	}
	storedSecrets, err := parseStoredSecretSettings(settings)
	if err != nil {
		return nil, err
	}
	settings, _, _, err = splitEnrollmentSettings(settings)
	if err != nil {
		return nil, err
	}
	if storedSecrets != nil {
		masterKey, keyErr := s.encryptionKey(ctx)
		if keyErr != nil {
			return nil, keyErr
		}
		resolved, resolveErr := resolveSecretSettings(ctx, masterKey, identity.TenantId, row.Id, storedSecrets, agentsecret.DecryptKMS)
		if resolveErr != nil {
			return nil, resolveErr
		}
		for key, value := range resolved {
			settings[key] = value
		}
	}
	if raw, marshalErr := json.Marshal(settings); marshalErr != nil || len(raw) > maxResolvedSettingsBytes {
		return nil, fmt.Errorf("resolved Agent configuration exceeds 512 KiB")
	}
	return &agentmodel.ConfigGetResponse{Revision: row.Revision, Changed: true, Settings: settings}, nil
}

func (s *Service) AgentDiagnostic(ctx context.Context, identity agentmodel.Identity, report agentmodel.DiagnosticReport) error {
	if err := validateDiagnosticReport(report); err != nil {
		return err
	}
	collectedAt := time.Now().UTC()
	if value := strings.TrimSpace(report.CollectedAt); value != "" {
		parsed, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			return publicInputError("诊断采集时间格式无效")
		}
		if parsed.Before(time.Now().Add(-10*time.Minute)) || parsed.After(time.Now().Add(5*time.Minute)) {
			return publicInputError("诊断采集时间超出允许范围")
		}
		collectedAt = parsed.UTC()
	}
	return s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		var node entity.AgentNode
		if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId,
				RuntimeEnvironmentId: identity.RuntimeEnvironmentId, AgentType: identity.AgentType}).
			Where("deleted_at IS NULL").Scan(&node)); err != nil {
			return err
		}
		if node.Id == 0 || node.Status == "disabled" || node.Status == "revoked" {
			return publicAuthError("Agent 节点不可用")
		}
		_, err := tx.Model(dao.AgentDiagnosticSample.Table()).Ctx(txCtx).Data(do.AgentDiagnosticSample{
			Id: utility.GenID(), TenantId: identity.TenantId, RuntimeEnvironmentId: identity.RuntimeEnvironmentId,
			NodeId: identity.AgentRecordId, AgentType: identity.AgentType, CollectedAt: gtime.New(collectedAt),
			CpuPercent: report.CpuPercent, MemoryBytes: report.MemoryBytes, HeapBytes: report.HeapBytes,
			DiskFreeBytes: report.DiskFreeBytes, Goroutines: report.Goroutines, GcPauseNs: report.GcPauseNs,
			OpenFds: report.OpenFds, RunningTasks: report.RunningTasks, QueueDepth: report.QueueDepth,
			SpoolBytes: report.SpoolBytes, OutboxItems: report.OutboxItems, DeadLetterItems: report.DeadLetterItems,
			ReconnectCount: report.ReconnectCount, WebsocketRttMs: report.WebsocketRttMs,
			HandlerMetrics: gjson.New(report.HandlerMetrics),
		}).Insert()
		return err
	})
}

func validateDiagnosticReport(report agentmodel.DiagnosticReport) error {
	if report.CpuPercent < 0 || report.CpuPercent > 100 || report.MemoryBytes < 0 || report.HeapBytes < 0 ||
		report.DiskFreeBytes < 0 || report.Goroutines < 0 || report.GcPauseNs < 0 || report.OpenFds < 0 ||
		report.RunningTasks < 0 || report.QueueDepth < 0 || report.SpoolBytes < 0 || report.OutboxItems < 0 ||
		report.DeadLetterItems < 0 || report.ReconnectCount < 0 || report.WebsocketRttMs < 0 {
		return publicInputError("诊断指标不能为负数，CPU 使用率不能超过 100")
	}
	if report.HandlerMetrics == nil {
		report.HandlerMetrics = map[string]any{}
	}
	raw, err := json.Marshal(report.HandlerMetrics)
	if err != nil || len(raw) > 64*1024 {
		return publicInputError("处理器诊断指标必须是不超过 64 KiB 的 JSON 对象")
	}
	return nil
}
