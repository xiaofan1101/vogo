package agentmanager

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

// DiagnosticList 是 Agent 诊断采样的页面列表。采样是流水表（每个节点按采集间隔一直写），总数先数到上限，真实总数由页面再请求一次。
// 先只在 agent_diagnostic_sample 上按条件取出这一页的编号，再连环境表和节点表取这一页的显示字段：直接连表分页时，
// 跳过的每一条也要读出整行再连两张表，翻到深页要读上万行。
func (s *Service) DiagnosticList(ctx context.Context, input agentmodel.DiagnosticListInput) (*agentmodel.DiagnosticListOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	ctx = pgmodel.WithCappedListTotal(ctx)
	page, pageSize := normalizePage(input.Page, input.PageSize)
	tenantID := tenantIDFromContext(ctx)
	model, err := diagnosticSampleModel(ctx, tenantID, input)
	if err != nil {
		return nil, err
	}
	total, totalCapped, err := pgmodel.ListTotal(ctx, model)
	if err != nil {
		return nil, err
	}
	order := listfilter.Order(ctx, "taskDiagnostic", "d.", diagnosticListOrder)
	keys, err := pgmodel.LargePageKeys(model, "d.id", order, pgmodel.ListPage{Page: page, Size: pageSize, Total: total, TotalCapped: totalCapped})
	if err != nil {
		return nil, err
	}
	pageIDs, err := keys.Array()
	if err != nil {
		return nil, err
	}
	if len(pageIDs) == 0 {
		return &agentmodel.DiagnosticListOutput{Items: []agentmodel.DiagnosticItem{}, Total: total, TotalCapped: totalCapped}, nil
	}
	ids := make([]int64, 0, len(pageIDs))
	for _, id := range pageIDs {
		ids = append(ids, id.Int64())
	}
	items, err := diagnosticItems(ctx, tenantID, ids, order)
	if err != nil {
		return nil, err
	}
	return &agentmodel.DiagnosticListOutput{Items: items, Total: total, TotalCapped: totalCapped}, nil
}

// diagnosticSampleModel 按条件筛诊断采样（别名 d）。所属环境或节点已删除的采样不算（环境、节点不存在的照常算）：
// NOT EXISTS 只找已删除的那一行，与连表后要求「环境、节点未删除」筛出的是同一批采样。
func diagnosticSampleModel(ctx context.Context, tenantID string, input agentmodel.DiagnosticListInput) (*gdb.Model, error) {
	model := dao.AgentDiagnosticSample.Ctx(ctx).As("d").
		Where("d.tenant_id", tenantID).
		Where("NOT EXISTS (SELECT 1 FROM " + dao.AgentRuntimeEnvironment.Table() + " e WHERE e.tenant_id=d.tenant_id AND e.id=d.runtime_environment_id AND e.deleted_at IS NOT NULL)").
		Where("NOT EXISTS (SELECT 1 FROM " + dao.AgentNode.Table() + " n WHERE n.tenant_id=d.tenant_id AND n.id=d.node_id AND n.deleted_at IS NOT NULL)")
	if input.RuntimeEnvironmentId > 0 {
		model = model.Where("d.runtime_environment_id", input.RuntimeEnvironmentId)
	}
	if input.NodeId > 0 {
		model = model.Where("d.node_id", input.NodeId)
	}
	if value := strings.TrimSpace(input.AgentType); value != "" {
		model = model.Where("d.agent_type", value)
	}
	from, err := parseDiagnosticTime(input.CollectedFrom, "agent.diagnostic_from_invalid")
	if err != nil {
		return nil, err
	}
	if !from.IsZero() {
		model = model.WhereGTE("d.collected_at", from)
	}
	to, err := parseDiagnosticTime(input.CollectedTo, "agent.diagnostic_to_invalid")
	if err != nil {
		return nil, err
	}
	if !to.IsZero() {
		model = model.WhereLTE("d.collected_at", to)
	}
	return model, nil
}

// parseDiagnosticTime 解析筛选时间；没填时返回零值，格式不对时用 invalidCode 报错。
func parseDiagnosticTime(value, invalidCode string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, adminInputError(invalidCode)
	}
	return parsed, nil
}

// diagnosticItems 按编号取诊断采样的显示字段，order 是带别名 d 的排序。
func diagnosticItems(ctx context.Context, tenantID string, ids []int64, order string) ([]agentmodel.DiagnosticItem, error) {
	var rows []struct {
		entity.AgentDiagnosticSample
		EnvironmentName string `json:"environment_name"`
		AgentId         string `json:"agent_id"`
		AgentName       string `json:"agent_name"`
	}
	if err := dao.AgentDiagnosticSample.Ctx(ctx).As("d").
		LeftJoin(dao.AgentRuntimeEnvironment.Table()+" e", "e.tenant_id=d.tenant_id AND e.id=d.runtime_environment_id").
		LeftJoin(dao.AgentNode.Table()+" n", "n.tenant_id=d.tenant_id AND n.id=d.node_id").
		Where("d.tenant_id", tenantID).WhereIn("d.id", ids).
		Fields("d.*,e.name AS environment_name,n.agent_id,n.name AS agent_name").
		Order(order).Scan(&rows); err != nil {
		return nil, err
	}
	items := make([]agentmodel.DiagnosticItem, 0, len(rows))
	for _, row := range rows {
		metrics, err := jsonObject(row.HandlerMetrics)
		if err != nil {
			return nil, err
		}
		unavailable := diagnosticUnavailableMetrics(metrics)
		unavailableSet := make(map[string]struct{}, len(unavailable))
		for _, name := range unavailable {
			unavailableSet[name] = struct{}{}
		}
		items = append(items, agentmodel.DiagnosticItem{
			Id: row.Id, RuntimeEnvironmentId: row.RuntimeEnvironmentId, EnvironmentName: row.EnvironmentName,
			NodeId: row.NodeId, AgentId: row.AgentId, AgentName: row.AgentName, AgentType: row.AgentType,
			CollectedAt: formatDBTime(row.CollectedAt), CpuPercent: optionalFloat64(row.CpuPercent, unavailableSet, "cpuPercent"),
			MemoryBytes: optionalInt64(row.MemoryBytes, unavailableSet, "memoryBytes"), HeapBytes: row.HeapBytes,
			DiskFreeBytes: optionalInt64(row.DiskFreeBytes, unavailableSet, "diskFreeBytes"), Goroutines: row.Goroutines,
			GcPauseNs: row.GcPauseNs, OpenFds: optionalInt(row.OpenFds, unavailableSet, "openFds"), RunningTasks: row.RunningTasks,
			QueueDepth: row.QueueDepth, SpoolBytes: row.SpoolBytes, OutboxItems: row.OutboxItems,
			DeadLetterItems: row.DeadLetterItems, ReconnectCount: row.ReconnectCount,
			WebsocketRttMs:     optionalInt64(row.WebsocketRttMs, unavailableSet, "websocketRttMs"),
			UnavailableMetrics: unavailable, HandlerMetrics: metrics,
			HostCpuPercent:  optionalFloat64(row.HostCpuPercent, unavailableSet, "hostCpuPercent"),
			HostMemoryTotal: optionalInt64(row.HostMemoryTotal, unavailableSet, "hostMemory"),
			HostMemoryUsed:  optionalInt64(row.HostMemoryUsed, unavailableSet, "hostMemory"),
		})
	}
	return items, nil
}

// diagnosticListOrder 是诊断采样列表的顺序，走 idx_agent_diagnostic_sample_time (tenant_id, collected_at DESC, id DESC)；
// 同一时间的采样按编号倒序，翻页不重不漏。
const diagnosticListOrder = "d.collected_at DESC,d.id DESC"

func (s *Service) AgentConfiguration(ctx context.Context, identity agentmodel.Identity, request agentmodel.ConfigGetRequest) (*agentmodel.ConfigGetResponse, error) {
	var row entity.AgentConfiguration
	var acknowledged bool
	err := s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		// 只读已提交的配置版本，不锁配置行：取任务时先锁节点、再锁配置，这里先锁配置再改节点会和同一 Agent 的任务通道互相等待而死锁。
		if err := normalizeOptionalScan(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).
			Where(do.AgentConfiguration{TenantId: identity.TenantId, RuntimeEnvironmentId: identity.RuntimeEnvironmentId,
				AgentType: identity.AgentType, Status: "enabled"}).Scan(&row)); err != nil {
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
		return nil, publicAuthError("agent.configuration_unavailable")
	}
	if acknowledged {
		return &agentmodel.ConfigGetResponse{Revision: row.Revision, Changed: false}, nil
	}
	if !allowNodeInterval(ctx, configurationResolveScope, identity.AgentRecordId, configurationResolveMinInterval) {
		return nil, publicAdmissionError("agent.configuration_pull_too_frequent")
	}
	settings, err := jsonObject(row.Settings)
	if err != nil {
		return nil, err
	}
	settings, _, _, err = splitEnrollmentSettings(settings)
	if err != nil {
		return nil, err
	}
	injectServerManagedTaskSettings(settings, row.MaxConcurrency)
	if raw, marshalErr := json.Marshal(settings); marshalErr != nil || len(raw) > maxResolvedSettingsBytes {
		return nil, gerror.New("resolved Agent configuration exceeds 512 KiB")
	}
	return &agentmodel.ConfigGetResponse{Revision: row.Revision, Changed: true, Settings: settings}, nil
}

// maxResolvedSettingsBytes 是下发给 Agent 的远程配置的上限。
const maxResolvedSettingsBytes = 512 * 1024

func injectServerManagedTaskSettings(settings map[string]any, maxConcurrency int) {
	delete(settings, "diagnosticRetentionDays")
	settings["maxConcurrency"] = maxConcurrency
}

func (s *Service) AgentDiagnostic(ctx context.Context, identity agentmodel.Identity, report agentmodel.DiagnosticReport) error {
	metrics, err := diagnosticMetricsForStorage(report)
	if err != nil {
		return err
	}
	collectedAt := time.Now().UTC()
	if value := strings.TrimSpace(report.CollectedAt); value != "" {
		parsed, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			return publicInputError("agent.diagnostic_collected_at_invalid")
		}
		if parsed.Before(time.Now().Add(-10*time.Minute)) || parsed.After(time.Now().Add(5*time.Minute)) {
			return publicInputError("agent.diagnostic_collected_at_out_of_range")
		}
		collectedAt = parsed.UTC()
	}
	return s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		var node entity.AgentNode
		if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Where(do.AgentNode{Id: identity.AgentRecordId, TenantId: identity.TenantId,
				RuntimeEnvironmentId: identity.RuntimeEnvironmentId, AgentType: identity.AgentType}).
			Scan(&node)); err != nil {
			return err
		}
		if node.Id == 0 || node.Status == "disabled" || node.Status == "revoked" {
			return publicAuthError("agent.node_unavailable")
		}
		var configuration entity.AgentConfiguration
		if err := normalizeOptionalScan(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Fields("settings").
			Where(do.AgentConfiguration{TenantId: identity.TenantId, RuntimeEnvironmentId: identity.RuntimeEnvironmentId,
				AgentType: identity.AgentType, Status: "enabled"}).
			Scan(&configuration)); err != nil {
			return err
		}
		if !allowNodeInterval(txCtx, diagnosticReportScope, node.Id, diagnosticMinimumGap(configuration.Settings)) {
			return publicAdmissionError("agent.diagnostic_report_too_frequent")
		}
		_, err := tx.Model(dao.AgentDiagnosticSample.Table()).Ctx(txCtx).Data(do.AgentDiagnosticSample{
			Id: snowflake.GenID(), TenantId: identity.TenantId, RuntimeEnvironmentId: identity.RuntimeEnvironmentId,
			NodeId: identity.AgentRecordId, AgentType: identity.AgentType, CollectedAt: gtime.New(collectedAt),
			CpuPercent: diagnosticFloat64(report.CpuPercent), MemoryBytes: diagnosticInt64(report.MemoryBytes), HeapBytes: report.HeapBytes,
			DiskFreeBytes: diagnosticInt64(report.DiskFreeBytes), Goroutines: report.Goroutines, GcPauseNs: report.GcPauseNs,
			OpenFds: diagnosticInt(report.OpenFds), RunningTasks: report.RunningTasks, QueueDepth: report.QueueDepth,
			SpoolBytes: report.SpoolBytes, OutboxItems: report.OutboxItems, DeadLetterItems: report.DeadLetterItems,
			ReconnectCount: report.ReconnectCount, WebsocketRttMs: diagnosticInt64(report.WebsocketRttMs),
			HandlerMetrics: gjson.New(metrics), HostCpuPercent: diagnosticFloat64(report.HostCpuPercent),
			HostMemoryTotal: diagnosticInt64(report.HostMemoryTotal), HostMemoryUsed: diagnosticInt64(report.HostMemoryUsed),
			HostDiskPercent: ownDiskPercent(report.HostDisks),
		}).Insert()
		if err != nil || len(report.HostDisks) == 0 {
			return err
		}
		// 磁盘分区只留最近一次；这次没采到时保留上一次的，页面按采集时间显示。
		_, err = tx.Model(dao.AgentNode.Table()).Ctx(txCtx).Where(do.AgentNode{Id: node.Id, TenantId: identity.TenantId}).
			Data(do.AgentNode{HostDisks: gjson.New(report.HostDisks), HostDisksAt: gtime.New(collectedAt)}).Update()
		return err
	})
}

const diagnosticUnavailableMetricsKey = "__vogoUnavailableMetrics"

var diagnosticOptionalMetrics = []string{
	"cpuPercent", "diskFreeBytes", "hostCpuPercent", "hostDisks", "hostMemory", "memoryBytes", "openFds", "websocketRttMs",
}

func diagnosticMetricsForStorage(report agentmodel.DiagnosticReport) (map[string]any, error) {
	if (report.CpuPercent != nil && (*report.CpuPercent < 0 || *report.CpuPercent > 100)) ||
		(report.MemoryBytes != nil && *report.MemoryBytes < 0) || report.HeapBytes < 0 ||
		(report.DiskFreeBytes != nil && *report.DiskFreeBytes < 0) || report.Goroutines < 0 || report.GcPauseNs < 0 ||
		(report.OpenFds != nil && *report.OpenFds < 0) ||
		report.RunningTasks < 0 || report.QueueDepth < 0 || report.SpoolBytes < 0 || report.OutboxItems < 0 ||
		report.DeadLetterItems < 0 || report.ReconnectCount < 0 || (report.WebsocketRttMs != nil && *report.WebsocketRttMs < 0) ||
		!validHostFigures(report) {
		return nil, publicInputError("agent.diagnostic_metrics_out_of_range")
	}
	unavailable := make(map[string]struct{}, len(report.UnavailableMetrics))
	for _, name := range report.UnavailableMetrics {
		name = strings.TrimSpace(name)
		if !containsDiagnosticMetric(diagnosticOptionalMetrics, name) {
			return nil, publicInputError("agent.diagnostic_unavailable_metric_invalid")
		}
		if _, duplicated := unavailable[name]; duplicated {
			return nil, publicInputError("agent.diagnostic_unavailable_metric_duplicate")
		}
		unavailable[name] = struct{}{}
	}
	availability := map[string]bool{
		"cpuPercent": report.CpuPercent != nil, "memoryBytes": report.MemoryBytes != nil,
		"diskFreeBytes": report.DiskFreeBytes != nil, "openFds": report.OpenFds != nil,
		"websocketRttMs": report.WebsocketRttMs != nil, "hostCpuPercent": report.HostCpuPercent != nil,
		"hostMemory": report.HostMemoryTotal != nil, "hostDisks": len(report.HostDisks) > 0,
	}
	for _, name := range diagnosticOptionalMetrics {
		_, markedUnavailable := unavailable[name]
		if availability[name] == markedUnavailable {
			return nil, publicInputError("agent.diagnostic_optional_metric_conflict")
		}
	}
	metrics := make(map[string]any, len(report.HandlerMetrics)+1)
	for key, value := range report.HandlerMetrics {
		if key == diagnosticUnavailableMetricsKey {
			return nil, publicInputError("agent.diagnostic_processor_reserved_field")
		}
		metrics[key] = value
	}
	names := make([]string, 0, len(unavailable))
	for name := range unavailable {
		names = append(names, name)
	}
	sort.Strings(names)
	metrics[diagnosticUnavailableMetricsKey] = names
	raw, err := json.Marshal(metrics)
	if err != nil || len(raw) > 64*1024 {
		return nil, publicInputError("agent.diagnostic_processor_metrics_invalid")
	}
	return metrics, nil
}

func diagnosticUnavailableMetrics(metrics map[string]any) []string {
	raw, exists := metrics[diagnosticUnavailableMetricsKey]
	delete(metrics, diagnosticUnavailableMetricsKey)
	if !exists {
		return []string{}
	}
	items, ok := raw.([]any)
	if !ok {
		if stringsItems, valid := raw.([]string); valid {
			result := append([]string(nil), stringsItems...)
			sort.Strings(result)
			return result
		}
		return []string{}
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if name, valid := item.(string); valid && containsDiagnosticMetric(diagnosticOptionalMetrics, name) {
			result = append(result, name)
		}
	}
	sort.Strings(result)
	return result
}

func containsDiagnosticMetric(items []string, name string) bool {
	for _, item := range items {
		if item == name {
			return true
		}
	}
	return false
}

func diagnosticFloat64(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}
func diagnosticInt64(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}
func diagnosticInt(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func optionalFloat64(value float64, unavailable map[string]struct{}, name string) *float64 {
	if _, missing := unavailable[name]; missing {
		return nil
	}
	return &value
}

func optionalInt64(value int64, unavailable map[string]struct{}, name string) *int64 {
	if _, missing := unavailable[name]; missing {
		return nil
	}
	return &value
}

func optionalInt(value int, unavailable map[string]struct{}, name string) *int {
	if _, missing := unavailable[name]; missing {
		return nil
	}
	return &value
}
